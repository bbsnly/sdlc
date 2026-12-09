package shellpolicy

import (
	"path"
	"slices"
	"strings"

	"github.com/bbsnly/sdlc/internal/pathrules"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// A subagent's repository of its own (US-127 AC-5, D-15, D-16). Agents made a
// repository to prototype or reproduce in per role and per round, and on a
// machine whose git turns fsmonitor on, each one started a git
// fsmonitor--daemon that nothing ever stopped: hundreds of them filled the
// machine's memory. A subagent gets one sandbox for the story from `sdlc
// sandbox`, which turns fsmonitor off in it, and makes none of its own, inside
// its sandbox as anywhere else. The main conversation is not refused this.

// ruleOwnRepository is the rule's name.
const ruleOwnRepository = "repository-of-its-own"

// repositoryOfItsOwn is the refusal of one reading of a git command run from
// dir, where a subagent runs it and it makes a repository.
func (j *gitRules) repositoryOfItsOwn(g gitRead, r ran, dir string) (Finding, bool) {
	if !j.s.FromSubagent || !makesRepository(g) {
		return Finding{}, false
	}
	at, _ := ranIn(r, dir)
	return sandboxRequired(j.s.Agent, inSandbox(gitPlace(append([]string{"git"}, g.args...), at))), true
}

// makesRepository reports whether a reading of git makes a repository by one
// of git's own spellings, or has a subcommand the shell has yet to expand,
// which AC-5 counts as one.
func makesRepository(g gitRead) bool {
	if g.sub == "" {
		return false
	}
	if g.unread != "" || unexpanded(g.sub) {
		return true
	}
	rest := g.args[g.at+1:]
	// Folded: on a file system that ignores case, git runs `git INIT` as the
	// git-init in its exec path.
	switch strings.ToLower(g.sub) {
	case "init", "init-db", "clone", "submodule--helper", "cvsimport", "archimport":
		return true
	case "svn":
		return svnMakes(rest)
	case "p4":
		return importerMakes(rest, "clone")
	case "worktree":
		action, _ := worktreeAction(rest)
		return action == "add"
	case "submodule":
		return submoduleMakes(rest)
	}
	return false
}

// submoduleMakes reports whether `git submodule` with rest makes a
// repository: add clones one, init writes the URLs that a plain update then
// clones, and update with --init does both. An action the shell has yet to
// expand counts.
func submoduleMakes(rest []string) bool {
	for i, a := range rest {
		if strings.HasPrefix(a, "-") {
			continue
		}
		switch {
		case unexpanded(a), a == "add", a == "init":
			return true
		case a == "update":
			return updateInits(rest[i+1:])
		}
		return false
	}
	return false
}

// importerMakes reports whether git p4 given rest makes a repository: its
// action, the first word that is not an option, is one of makers, or one the
// shell has yet to expand. git cvsimport and git archimport make one whatever
// they are given, where there is none (code review, security F-4).
func importerMakes(rest []string, makers ...string) bool {
	for _, a := range rest {
		if strings.HasPrefix(a, "-") {
			continue
		}
		return unexpanded(a) || slices.Contains(makers, a)
	}
	return false
}

// svnMakes reports whether git svn given rest makes a repository. git-svn
// takes as its command the first of its words that names one, wherever it
// stands, so an option's value can come first: `git svn -r 1 clone URL`.
// init, clone and multi-init make one; a word the shell has yet to expand
// before any command could be one (verification, verifier-arbiter F-4).
func svnMakes(rest []string) bool {
	for _, a := range rest {
		switch {
		case a == "init" || a == "clone" || a == "multi-init" || unexpanded(a):
			return true
		case svnCommands[a]:
			return false
		}
	}
	return false
}

// svnCommands are git svn's commands that make no repository: each needs one
// already, and named first, it is the command whatever follows.
var svnCommands = map[string]bool{
	"fetch": true, "multi-fetch": true, "rebase": true, "dcommit": true, "branch": true, "tag": true,
	"log": true, "blame": true, "find-rev": true, "set-tree": true, "create-ignore": true,
	"show-ignore": true, "mkdirs": true, "commit-diff": true, "info": true, "proplist": true,
	"propget": true, "propset": true, "show-externals": true, "gc": true, "reset": true, "help": true,
}

// updateInits reports whether `git submodule update` with opts has --init,
// or an option the shell has yet to expand.
func updateInits(opts []string) bool {
	for _, opt := range opts {
		if opt == "--" {
			return false
		}
		// git takes a long option by any prefix that names it alone.
		if opt == "-i" || abbreviates(opt, "--init") || unexpanded(opt) {
			return true
		}
	}
	return false
}

// ownProgram is the refusal of a subagent's program that makes a repository
// and is not git by name: scalar's clone and register, and git's subcommand
// run as a program of its own, git-init or git-submodule, from git's exec
// path.
func (j *gitRules) ownProgram(words []string, r ran, dir string) (Finding, bool) {
	if !j.s.FromSubagent || len(words) == 0 {
		return Finding{}, false
	}
	program := base(words[0])
	if sub, ok := strings.CutPrefix(program, "git-"); ok && sub != "" {
		return j.repositoryOfItsOwn(gitRead{args: append([]string{sub}, words[1:]...), sub: sub}, r, dir)
	}
	if program != "scalar" {
		return Finding{}, false
	}
	for i := 1; i < len(words); i++ {
		switch a := words[i]; {
		case a == "-C" || a == "-c":
			i++
		case strings.HasPrefix(a, "-"):
		case a == "clone" || a == "register" || unexpanded(a):
			at, _ := ranIn(r, dir)
			return sandboxRequired(j.s.Agent, inSandbox(at)), true
		default:
			return Finding{}, false
		}
	}
	return Finding{}, false
}

// inSandbox reports whether dir lies, by its spelling, at or under an agent's
// sandbox: <git common dir>/sdlc/sandboxes/<ID>/<agent>. It only words the
// route; the refusal is the same either way.
func inSandbox(dir string) bool {
	parts := strings.Split(path.Clean(pathrules.Fold(clean(dir))), "/")
	for i := 0; i+3 < len(parts); i++ {
		if parts[i] == "sdlc" && parts[i+1] == "sandboxes" && parts[i+2] != "" && parts[i+3] != "" {
			return true
		}
	}
	return false
}

// sandboxRequired is the refusal of a subagent's repository of its own, for
// the agent named, from inside a sandbox or from anywhere else. The hook knows
// an agent's role, not the name its brief gave it, so the route says that a
// second run of a role, such as security-2, uses its own name: told the
// role's, it would share and reset the first run's sandbox (code review,
// code-reviewer F-2).
func sandboxRequired(agent string, inside bool) Finding {
	named := " (or the name your brief gives you, where it gives another)"
	if agent == "" {
		agent, named = "<your role>", " (with the name your brief gives you)"
	}
	f := Finding{
		Rule: ruleOwnRepository,
		Code: sdlcerr.SandboxRequired.String(),
		Reason: "a subagent makes no repository of its own: on a machine whose git turns fsmonitor on, each one " +
			"starts a git fsmonitor daemon that outlives the story",
		Route: "run `sdlc sandbox --agent " + agent + "`" + named + " once, from the story's worktree, and work " +
			"in the directory it prints; make no repository of your own",
	}
	if inside {
		f.Reason = "this is a sandbox already, and a repository made inside it has fsmonitor on where git's " +
			"configuration turns it on, so it starts a daemon of its own"
		f.Route = "you are already in a sandbox: work in it with git as it stands; running `sdlc sandbox --agent " +
			agent + "`" + named + " again from the story's worktree resets the sandbox and drops your work"
	}
	return f
}
