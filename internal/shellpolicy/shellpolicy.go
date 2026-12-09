// Package shellpolicy reads a shell command well enough to notice the two ways
// around everything else in this tool.
//
// Every other rule governs the file-writing tools. A shell command is not one
// of them, so `cat > .sdlc/stories/A-1/ANALYSIS.md` would walk straight past a
// rule that says only sdlc writes that file, and `git commit` would walk past
// the gate that exists to stand in front of it.
//
// This is pattern matching, not a shell. It is a discipline control, not a
// sandbox: it stops an assistant taking a shortcut, and it does not pretend to
// stop one that is determined to get out. Saying that plainly is better than
// implying a guarantee nobody can keep -- so the rules here are deliberately
// narrow, and each one names the sanctioned route rather than just refusing.
//
// It reads shell text four ways. The lexer behind programsAt (commands.go)
// follows quotes, so a `;` inside a quoted word is text to the program rules.
// The path rules split blind to quotes (splitSegments, spacedFields), so a
// separator a misread quote hides still cuts the line: a misreading costs a
// refusal and not an allow. scanLine (named.go) finds where a command only
// names a path, and plainScan (outside.go) where a word of a command read
// whole can be placed; both follow quotes, give up at what they do not
// follow, and neither reads what the other found. A word is let go as a
// mention or as outside the repository only where the readers agree, and
// every further reading of a command (readings.go) can only add refusals.
//
// It reads nothing from the disk or the environment itself. The hook hands it
// what it may know through State: Resolve, Shared, Outside, Checkouts and
// Carried. The lists that let a word go as a mention, TextFlags and gitReads
// (named.go) and readers (here, shared with the find rules), are each a
// security decision to widen. The tables of commands in this package's tests
// are the only evasion shapes the repository keeps; no test compares the
// classifier with an earlier release of itself.
package shellpolicy

import (
	"cmp"
	"iter"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/pathrules"
)

// Words the rules compare against in more than one place, named once so that
// two readers of the same option cannot drift apart by a typing slip.
const (
	// The two rules a refusal over the loop's own files or a frozen test names.
	ruleLoopState  = "loop-state-through-the-tool"
	ruleFrozenTest = "frozen-test-through-the-tool"

	// The loop's own paths, slash-separated as they are inside the loop.
	loopStateDir   = ".sdlc/state"
	loopConfigFile = ".sdlc/config.json"

	// git's global options that take a value, and the joined form of one.
	optGitDir       = "--git-dir"
	optGitDirEquals = "--git-dir="
	optWorkTree     = "--work-tree"
	optNamespace    = "--namespace"
	optConfigEnv    = "--config-env"
	optAttrSource   = "--attr-source"
	optForce        = "--force"

	// Names in the tables of what a git subcommand commits.
	subCherryPick      = "cherry-pick"
	longNoCommit       = "no-commit"
	longStrategyOption = "strategy-option"

	// aliasPrefix opens a configuration key that defines a git alias, and
	// theAlias opens the sentence that names one the rules could not read.
	aliasPrefix = "alias."
	theAlias    = "the alias "

	// findDelete is find's own action that removes what it matched.
	findDelete = "-delete"

	// destinationColon is PowerShell's -Destination joined to its value.
	destinationColon = "-Destination:"

	// unsettledChars are the characters that leave a path for the shell still
	// to settle: an expansion, a glob or a brace.
	unsettledChars = "$%~*?[{"
)

// commitReadiness is CommitReady and CommitWhy, asked of Readiness where the
// caller left them to it.
func (s State) commitReadiness() (bool, string) {
	if s.Readiness != nil {
		return s.Readiness()
	}
	return s.CommitReady, s.CommitWhy
}

// storyFinished and committed are StoryFinished and Committed, asked of
// Progress where the caller left them to it.
func (s State) storyFinished() bool {
	if s.Progress != nil {
		finished, _ := s.Progress()
		return finished
	}
	return s.StoryFinished
}

func (s State) committed() bool {
	if s.Progress != nil {
		_, committed := s.Progress()
		return committed
	}
	return s.Committed
}

// State is what the loop knows, worked out by the caller. Keeping it out here
// leaves this package a decision table that can be read and tested on its own.
type State struct {
	// CommitReady is whether the story has been through the gates that come
	// before committing. CommitWhy says what is missing when it has not.
	// Readiness, where set, answers both when a commit asks, in their place:
	// the hook reads the story's gate record for them, and a command that
	// commits nothing never needs it read (US-129, AC-8).
	CommitReady bool
	CommitWhy   string
	Readiness   func() (ready bool, why string)

	// StoryFinished is whether every gate on the story has passed, which is
	// when ending the iteration is the runbook's last step rather than the way
	// round every rule at once.
	StoryFinished bool

	// Committed is whether the story's commit gate has passed. After it, the
	// one rebase the session may run is its own branch onto trunk's, so that a
	// story trunk has moved past can still land.
	Committed bool

	// Progress, where set, answers StoryFinished and Committed in their place,
	// for the same reason as Readiness: both come from the story's gate record,
	// and only `sdlc stop` and a few git commands ask (US-129, AC-8).
	Progress func() (finished, committed bool)

	// Trunk, when set, is the name of trunk's branch, and IsTrunk reports
	// whether a name git reads in the session's own checkout is trunk's branch
	// ref: a tag or another ref with trunk's short name is not.
	Trunk   func() string
	IsTrunk func(name string) bool

	// Fresh, when set, reports whether the work a commit would record is the
	// work that was reviewed, and says what changed when it is not. It is asked
	// only for a commit whose gates have passed, because answering it means
	// measuring the working tree.
	Fresh func() (bool, string)

	// Commits, when set, is told about a commit this package allows in this
	// repository that commits now, so that the loop can write down the HEAD it
	// is made on. It is asked by the same classification the refusal is, never
	// by a second reading of "is this a commit" somewhere else.
	Commits func()

	// Nested, when set, reports whether a directory, repository-relative and
	// slash-separated, is inside a repository of its own within the project:
	// a submodule, or a fixture a test made. A commit there is that
	// repository's, and the recorder must not write down this one's HEAD for
	// it; the refusal holds it back all the same.
	Nested func(dir string) bool

	// Frozen is every acceptance test the freeze holds, repository-relative
	// and slash-separated. Empty before the freeze, and before then there is
	// nothing here to protect.
	Frozen []string

	// IsTest stands in for Frozen when a freeze exists and cannot be read.
	// Every file it calls a test then counts as frozen: a freeze nobody can
	// read is not no freeze, or breaking it would be the way round it.
	IsTest func(path string) bool

	// NewTest, when set, reports whether a path would be a test file added
	// after the freeze -- one the freeze does not hold, in a project that does
	// not allow new test files. The file tools refused adding one, and a
	// redirect or a `touch` did not.
	NewTest func(path string) bool

	// ImplementerTest, set only when the implementer is the one running the
	// command, reports whether a path is a test file at all. The implementer
	// does not write tests, frozen or not: the file tools refused it and a
	// redirect did not, before the freeze and whenever new test files were
	// allowed after it.
	ImplementerTest func(path string) bool

	// Dir is where the command starts, repository-relative and slash-separated,
	// or empty for the repository root. The Bash tool keeps its directory from
	// one call to the next, so `cd .sdlc/state` in one call and `rm tests.lock`
	// in the next named the freeze in a word that did not say so.
	Dir string

	// DirBound is the bound on links the walk to where the command starts
	// passed, nil where it passed none. Every command run there is refused for
	// it, and the refusal names the working directory: Dir is that walk's
	// answer, spelled past where it stopped, and names no path the person knows.
	DirBound error

	// Agent is the role running the command, as policy.NormalizeAgent gives
	// it: empty for the main conversation.
	Agent string

	// FromSubagent is whether the host says the call is a subagent's. Agent
	// alone cannot say it: a main session started with an agent of the
	// plugin carries one too (US-127, D-9).
	FromSubagent bool

	// Resolve, when set, gives the file a word of the command is on disk,
	// repository-relative and slash-separated, or "" when it cannot say. A
	// link to .sdlc, or on Windows a short name such as SDLC~1, names loop
	// state in letters no rule matches, and only the filesystem knows it.
	Resolve func(word string) string

	// Root is the checkout the session is held in, absolute and slash-separated
	// as the session opened it, for the refusals that say what a word was
	// measured against. Empty where the caller does not know it.
	Root string

	// Outside, when set, is the disk's own answer to whether a path Resolve
	// puts outside the repository is outside it: absolute and slash-separated,
	// with no link on the way to it and no other name that could be the
	// repository's, and, with below set, with no checkout of the repository
	// under it. Resolve answers "" for a path it could not look up as much as
	// for one it placed, which is no ground for letting a word go. Nil where
	// the caller has no disk to ask: Resolve's answer then stands for a path,
	// and nothing is known of what is below one.
	Outside func(path string, below bool) bool

	// PowerShell is whether the command is PowerShell's, where a backtick is an
	// escape rather than a command substitution: `Remove-Item CLAUDE`.md`
	// removes CLAUDE.md.
	PowerShell bool

	// Backlog is the backlog file, repository-relative and slash-separated, or
	// empty for none. It is protected as CLAUDE.md is, and is not in that list
	// only because the configuration says where it is.
	Backlog string

	// ReviewPolicy is the review policy, repository-relative, slash-separated and
	// cleaned, and held as the backlog is: the configuration says where it is.
	ReviewPolicy string

	// Shared, when set, says where a word of the command lands among the
	// repository's other checkouts: the main checkout, where the backlog and
	// the story records are kept, and every linked worktree. Nil where the
	// project is its repository's only checkout. A word landing in the project
	// itself lands nowhere here, and Resolve judges it.
	Shared func(word string) []Landing

	// Checkouts, when set, is where the repository's checkouts are on disk, for
	// the rule that refuses taking one away. It is asked once, and only by a
	// command that could take something away.
	Checkouts func() CheckoutSet

	// Carried, when set, is a variable of the environment the session started
	// with, or "" where it is not set. git reads GIT_DIR, GIT_WORK_TREE and
	// its configuration variables from there as well as from the command, and
	// a session that carries GIT_WORK_TREE commits there with a plain `git
	// commit`.
	Carried func(name string) string

	// ClaudeConfig, when set, reports whether a word, as the walk spells it, is
	// the person's Claude Code configuration or inside it: ~/.claude,
	// ~/.claude.json, or where Claude Code is told to keep them. Only the
	// caller knows where the home is. Nil means never.
	ClaudeConfig func(word string) bool

	// ClaudeConfigHeld, when set, reports whether a word is a directory that
	// holds the configuration: the home, or one above it. It is asked only of
	// a word a command takes away, extracts into, or copies a directory into,
	// so that `cp notes.txt ~` is not read as writing ~/.claude.
	ClaudeConfigHeld func(word string) bool

	// AgentsConfig, when set, reports whether a word, as the walk spells it, is
	// the person's ~/.agents or inside it: the twin of ClaudeConfig, for the
	// folder other agent tools load skills from. Nil means never.
	AgentsConfig func(word string) bool

	// AgentsConfigHeld, when set, reports whether a word is a directory that
	// holds ~/.agents: the twin of ClaudeConfigHeld. Nil means never.
	AgentsConfigHeld func(word string) bool

	// Bound, when set, says whether a word can be placed within the bounds on
	// the symbolic links one word and one command may follow, and within the
	// length of a path the system looks up: nil, or an error that is
	// pathrules.ErrTooManyLinks, ErrPathTooLong or ErrLinkBudget. It is
	// asked of every word before the disk is, and once more, with "", at the
	// end of the command; see linkbound.go. Nil means no bound.
	Bound func(word string) error

	// Considered, when set, is told each program the rules took up, by its
	// name in Candidates and never as the command spells it, and the reading
	// that brought it in: released, shell, decoded or braces. Each pair once
	// for a call of Inspect. It is for the debug log.
	Considered func(candidate, via string)

	// configOnly is set by ClaudeConfigWrites, for which no rule runs but the
	// ones for the person's Claude Code configuration and ~/.agents.
	configOnly bool

	// undecoded is set by Inspect for a reading that another decodes; see
	// pair.
	undecoded bool

	// via is the name of the reading being walked, set by Inspect; see pair.
	via string

	// seen is the call of Inspect or ClaudeConfigWrites this State is for,
	// shared by every copy of it: what it told Considered, and where a word
	// passed a bound.
	seen *inspection

	// hold is the branch rule's finding for this call of Inspect, set by it.
	hold *branchHold

	// led is the first refusal of git led into the project or another
	// checkout, which answers after the branch rule, where nothing else
	// refused: a commit or a branch move led there keeps the rule it had,
	// and `GIT_INDEX_FILE=<other> git add -A && git commit` is a commit in
	// another checkout.
	led *Finding

	// gitDirs are the git directories the line gives a writing git that no
	// rule places, noted by the program walk for the path walk, which places
	// each word where its own command runs (gitDirAsked).
	gitDirs *[]gitDirAsked

	// whole is the command as it was written, as the plain reader read it, or
	// nil; set by Inspect, and see plainCommand.
	whole []plainRun

	// disk is what the hook reads of the disk for the rules; see WithDisk.
	disk Disk
}

// Disk is the disk's answers that a word alone cannot give: the names in a
// directory, the member names of an archive, and whether a path is a
// directory. Each word is as the command spells it. A nil answer keeps the
// one the words give alone, and see Listing for what a cut-short read
// answers.
type Disk struct {
	Entries func(dir string) Listing
	Archive func(file string) Listing
	IsDir   func(word string) bool
	// Real is an absolute path with each link on the way to the deepest part
	// of it that exists followed, slash-separated, or "" where it cannot say:
	// what a git directory and a word naming a path in it are on disk.
	Real func(word string) string
	// Stories is the names in .sdlc/stories where the story records are
	// kept, the main checkout's: which names are stories is only on disk.
	Stories func() Listing
	// Formats are the archive formats Archive reads, for a refusal to name.
	Formats []string
}

// WithDisk is s with d to ask. Only the hook asks the disk: these are reads
// bounded by the hook's caps rather than answers about the session, so they
// are kept apart from the fields that describe it, which
// internal/tools/hooktime mirrors one by one.
func (s State) WithDisk(d Disk) State {
	s.disk = d
	return s
}

// A Landing is where a word of a command lands in another checkout of the
// project's repository.
type Landing struct {
	// Rel is the path relative to that checkout, slash-separated: "." for
	// the checkout itself, and under ".git" for the git directory it keeps.
	// It is absolute where the repository's checkouts could not be told
	// apart at all, and every word outside the project might be one of them.
	Rel string
	// Own is the project's own git directory, outside it, as a linked
	// worktree's is: this checkout's, but a place no command writes by hand.
	Own bool
	// SandboxGit is the git directory of the held story's own sandbox for an
	// agent (US-127, D-12): written by hand it is refused as any landing is,
	// and git working there works in neither this repository nor another
	// checkout, so an agent's commit, reset or checkout there goes through.
	SandboxGit bool
}

// Finding is a refusal. An empty Rule means nothing objected.
type Finding struct {
	Rule   string
	Reason string
	Route  string
	// Via is the reading the refusal was found in: released, shell, decoded
	// or braces.
	Via string
	// Code is the SDLC-E code a refusal has, where it has one: only those at
	// a bound on links do, and a subagent's repository of its own.
	Code string
}

// Message is what the assistant reads.
func (f Finding) Message() string {
	if f.Rule == "" {
		return ""
	}
	code := ""
	if f.Code != "" {
		code = " (" + f.Code + ")"
	}
	return f.Reason + ". Instead: " + f.Route + code + " [" + f.Rule + "]"
}

// Tools are the Claude Code tools that run a command line, each carrying it in
// tool_input.command. Bash is the obvious one and not the only one: Monitor
// runs a command in the background, and PowerShell is the shell on Windows. A
// rule that looked only at Bash was one tool name away from not applying.
var Tools = map[string]bool{
	"Bash":       true,
	"PowerShell": true,
	"Monitor":    true,
}

// mutating commands: the ones that exist to change a file. A command that only
// reads is nobody's business here, which is why this is a list of verbs rather
// than a list of everything.
var mutating = map[string]bool{
	"rm": true, "mv": true, "cp": true, "tee": true, "dd": true,
	"truncate": true, "install": true, "ln": true, "chmod": true,
	"chown": true, "touch": true, "shred": true, "unlink": true,
	"rmdir": true, "sponge": true,
	// What unpacks, copies or downloads into a path it is given: `tar -xf e.tar
	// -C .sdlc`, `unzip -d .git/hooks`, `curl -o CLAUDE.md`. Counted whatever
	// they are asked, like cp, since what they read is named the same way.
	"tar": true, "rsync": true, "unzip": true, "cpio": true, "scp": true, "pax": true, "jar": true,
	"unar": true, "expand-archive": true,
	"curl": true, "wget": true,
	// Editors that rewrite a file given on the command line. sed, perl, awk
	// and the interpreters are not here: what they write is decided by their
	// program and not by their arguments, so changesFiles counts them for the
	// loop's record whatever they are asked, and the freeze reads the program
	// instead. Asked of the tool rather than of its program, `-i` was the only
	// write the freeze could see, and `awk 'BEGIN{print "x" > "x_test.go"}'`
	// went through.
	"ed": true, "patch": true,
	// The vi family and emacs, which a batch mode makes writers: `vim -es -c
	// %d -c wq` and `emacs --batch` rewrote a held path with no refusal. view,
	// rvim and vimdiff are the same program, and each emptied a file so asked.
	// vim.tiny, vim.basic, vim.nox and vim.gtk3 are the vim Debian installs, nvi
	// the vi of the BSDs, red the ed restricted to its directory, and kak's -f
	// rewrites the files it is given. nano is not here: it is interactive, with
	// no batch mode. Asked only of a held path, so an ordinary file stays free.
	"ex": true, "vi": true, "vim": true, "nvim": true, "emacs": true,
	"view": true, "rvim": true, "rview": true, "vimdiff": true, "gvim": true,
	"vim.tiny": true, "vim.basic": true, "vim.nox": true, "vim.gtk3": true, "nvi": true,
	"red": true, "emacs-nox": true, "kak": true,
	// Windows spellings, because Bash on Windows is not always a POSIX shell.
	"del": true, "erase": true, "move": true, "copy": true, "ren": true, "rename": true,
	"rd": true,
	// A link to a protected directory is that directory under a name no rule
	// knows, and a junction needs no privilege to make. A hard link is a second
	// name for a file, which an append made through either name reaches, and
	// both of link's operands are names of it (US-112, security B2); fsutil's
	// `hardlink create` and `file createnew` write, and changesAFile lets its
	// verbs that only read through.
	"mklink": true, "link": true, "fsutil": true,
	// A named pipe made at a file's name is a file there: one at the trace's
	// name before its first record leaves nothing recorded, and a reader that
	// opens it waits on a writer that never comes (US-112, security N1).
	"mkfifo": true, "mknod": true,
	// PowerShell's cmdlets and their aliases, folded like every other name.
	"remove-item": true, "move-item": true, "copy-item": true, "rename-item": true,
	"new-item": true, "set-content": true, "add-content": true, "clear-content": true,
	"out-file": true, "tee-object": true, "ri": true, "mi": true, "cpi": true, "rni": true,
	"ni": true, "sc": true, "ac": true, "clc": true,
}

// interpreters run a program that can write any file it is given.
var interpreters = map[string]bool{
	"python": true, "python3": true, "py": true, "ruby": true, "node": true, "deno": true, "bun": true, "php": true,
}

// pair is one reading of a command: the text the rules are applied to, and the
// command the loop-state and freeze rules take their words from through m.words.
// The two travel together because they have to agree; see readings.
//
// Called pair and not reading, which is the word the comments and the tests
// use for it, because herestring_test.go declares `type reading int` and a
// frozen file cannot move. A tidy-up that renames this collides with it.
type pair struct {
	text    string
	command string
	// undecoded is a reading that takes `$'status'` for the variable
	// `$status`, where another reading decodes it. That reading has every
	// expansion this one has, so the git rules leave a word the shell has yet
	// to expand to it: read here, `git $'status'` was refused for a `$status`
	// that is not there.
	undecoded bool
	// via is the reading's name, for the debug log: released, shell, decoded
	// or braces. A text two readings share keeps the name of the first.
	via string
}

// readings is a command read as the released tool reads it, as the shell that
// will run it reads it, and, where a POSIX shell would decode `$'...'`, take a
// backslash out or expand a brace list, as it reads once it has. A marker
// nothing closes makes the shell's reading two texts of its own. A rule refuses
// the command when any reading refuses it, so the readings can only add
// refusals to one another. The released reading is not quite the released
// tool's: its lexer reads `\'` and `\"` outside quotes as the shell does, one
// character of the word, where the released lexer opened a string. That drops
// only refusals of text no shell runs, and `echo \'; git commit -m x; echo \'`,
// read as one echo, had hidden a commit.
//
// The released reading is kept because the shell's reading is a reading of
// PowerShell's grammar made without PowerShell. A header the strict test
// declines that PowerShell would accept leaves the raw marker in the text, and
// its quote swallows every command after it: a command refused before this would
// then be allowed. Taking the released reading out is a person's decision, not a
// clean-up, and TestTheShapesOnlyTheReleasedReadingRefusesStayRefused holds four
// shapes it is the only refusal for.
//
// It is asked FIRST. The pair of readings is monotone in whether a command is
// refused but not in which rule refuses it, and a rule name is what a person
// reads and what the hook puts in its JSON, so a command refused before this
// keeps the rule it was refused under.
//
// Each reading's text is made from that reading's own command and never from the
// other's: read the input as it arrived and the lexer meets a live backtick,
// which it reads as a substitution (commands.go:170-173), which is not what the
// released tool answers.
func readings(command string, powerShell bool, reading assignments) []pair {
	released, shell := command, command
	if powerShell {
		released = strings.ReplaceAll(command, "`", "")
		shell = withoutEscapes(command)
	}
	out := make([]pair, 0, 3)
	out = addReadings(out, withoutDocuments(released, powerShell, true, reading), released, false, viaReleased)
	out = addReadings(out, withoutDocuments(shell, powerShell, false, reading), shell, false, viaShell)
	if !powerShell {
		out = addDecodedReadings(out, shell, reading)
		out = addHandedReadings(out, shell, reading)
		out = addCommentReadings(out, shell, reading)
		out = addWordReadings(out, reading)
		// And each once more with its brace lists expanded, where it has one.
		for _, p := range slices.Clone(out) {
			if text := bracesExpanded(p.text); text != p.text {
				out = addReadings(out, []string{text}, bracesExpanded(p.command), p.undecoded, viaBraces)
			}
		}
	}
	return out
}

// addReadings adds a reading of the command spelled spelling for each of
// texts.
//
// A reading another has already made is not made again: the two differ only
// where the command holds a here-string marker or a backtick, and a document
// handed over as a bash heredoc is one reading for both.
func addReadings(out []pair, texts []string, spelling string, undecoded bool, via string) []pair {
	for _, text := range texts {
		if !slices.ContainsFunc(out, func(p pair) bool { return p.text == text && p.command == spelling }) {
			out = append(out, pair{text: text, command: spelling, undecoded: undecoded, via: via})
		}
	}
	return out
}

// addDecodedReadings adds a third reading, where a POSIX shell decodes
// `$'...'` or takes a backslash out, and only then: a command with neither
// pays nothing for it. Decoded after the documents are taken out, because a
// document is text and its quote -- the apostrophe of "don't" -- would
// otherwise open a string that hid every line after it.
func addDecodedReadings(out []pair, shell string, reading assignments) []pair {
	d := decoded(shell)
	if d == shell {
		return out
	}
	for i := range out {
		out[i].undecoded = true
	}
	// Each undecoded text is decoded, the released reading's too, so
	// that every reading that leaves a word to a decoded one has one.
	for _, released := range []bool{true, false} {
		texts := withoutDocuments(shell, false, released, reading)
		for i, text := range texts {
			texts[i] = decoded(text)
		}
		out = addReadings(out, texts, d, false, viaDecoded)
	}
	return out
}

// addHandedReadings adds a reading of the line once the shell has taken out
// the backslashes the other readings leave to the path rules as words. An
// escaped backslash is one backslash, which escapes nothing after it, and is
// read as the separator clean makes of one, so the character after it is read
// as itself: `echo \\; rm .sdlc/state/tests.lock` runs rm, which met no rule
// while every reading took `\;` for find's (escapedSeparators). And where the
// line may hand a string to eval, trap, emulate, mapfile or a shell's -c, an
// escaped `;`, `&` or `|` separates: the shell takes the backslash out before
// it hands the string over, and `eval true\;\ rm\ -f
// .sdlc/stories/US-1/trace.jsonl` runs rm (US-112, Gate 7). At the top level
// that escape is a word, so only such a line is read so. Added after the
// others, it keeps the rule and the reason a command was refused under, and
// it goes by the decoded reading's name: the names the log is told are four
// (US-035, D1), and this too is the line once the shell has taken a backslash
// out.
func addHandedReadings(out []pair, shell string, reading assignments) []pair {
	if !strings.Contains(shell, `\`) {
		return out
	}
	r := escapedBackslashes
	if mayHandAString(shell) {
		r = handedSeparators
	}
	if text := r.Replace(shell); text != shell {
		return addReadings(out, withoutDocuments(text, false, false, reading), text, false, viaDecoded)
	}
	return out
}

// addCommentReadings adds the readings of a line that holds a `#` and a
// backslash-newline. A comment ends at its newline whatever comes before it, so
// a backslash there continues nothing and the next line is a command of its
// own, while a backslash-newline anywhere else still joins two lines into one.
// So the line is read with every backslash-newline left a newline, and as the
// shell joins it (commentsEnded), once following its quotes and once with a
// comment opened inside them too, since a string the line hands a shell has
// comments of its own: a flag beside -c or an eval spelled with a quote in it
// hands one as surely as `sh -c` does. Any `#` will do, in a word or not: a
// reading can only add a refusal, and a line with no comment pays two Contains
// for it.
func addCommentReadings(out []pair, shell string, reading assignments) []pair {
	for _, line := range commentLines(shell) {
		for _, text := range commentReadings(line, reading) {
			out = addReadings(out, withoutDocuments(text, false, false, reading), text, false, viaDecoded)
		}
	}
	return out
}

// commentLines are the spellings of a line read for its comments: the line, and
// the line decoded where that is another, since a `$'...'` handed to a shell
// may spell its `#` and its backslash-newline as escapes, and has them only once
// decoded. Neither is read without a `#` and a backslash-newline.
func commentLines(shell string) []string {
	if !strings.Contains(shell, "#") && !strings.Contains(shell, "$'") {
		return nil
	}
	lines := make([]string, 0, 2)
	for _, line := range []string{shell, decoded(shell)} {
		if mayEndAComment(line) && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return lines
}

// commentReadings are the spellings addCommentReadings reads a line in. The
// shell's join is made with the documents taken out, since a document is not
// read for quotes: the apostrophe of "don't" in one opened a string that ran to
// the end, and the line after a comment was then read with nothing joined.
func commentReadings(line string, reading assignments) []string {
	texts := []string{commentLinesApart(line)}
	for _, text := range withoutDocuments(line, false, false, reading) {
		texts = append(texts, commentsEnded(text, false), commentsEnded(text, true))
	}
	return texts
}

// mayEndAComment reports a line with a `#` and a backslash at the end of a
// line, before a carriage return or not: the shell runs the next line in both.
func mayEndAComment(line string) bool {
	return strings.Contains(line, "#") && (strings.Contains(line, "\\\n") || strings.Contains(line, "\\\r\n"))
}

// commentLinesApart is the line with each backslash at the end of a line taken
// out and its line end left.
func commentLinesApart(line string) string {
	return strings.NewReplacer("\\\r\n", "\r\n", "\\\n", "\n").Replace(line)
}

// commentsEnded is the line as the shell joins it: each backslash-newline taken
// out, and each comment's text with it, up to the newline that ends the
// comment. Nothing in a comment runs, and the path rules join every
// backslash-newline they meet, an escaped backslash's too, so a comment's text
// left in would be joined to the next line by them. Before a carriage return the backslash escapes the carriage return, and the
// newline after it ends the command, so that is no join. Quotes are followed
// as withoutEscapes follows them: single, double and `$'...'`, where a
// backslash escapes the quote after it. In quotes, a `#` opens no comment and a
// backslash-newline inside single quotes is kept, as the shell keeps it; inQuotes
// opens a comment there too and reads no quote, for a string handed to a shell.
//
// The cases are in order: a comment, then single quotes, own every byte up to
// their end. dollar is whether the byte before was a `$` the shell reads as one,
// which the `$` of an escaped `\$` and the second of `$$` are not: only after
// one does a quote open `$'...'`.
func commentsEnded(line string, inQuotes bool) string {
	var b strings.Builder
	b.Grow(len(line))
	var single, ansi, double, comment, dollar bool
	for i := 0; i < len(line); i++ {
		c := line[i]
		wasDollar := dollar
		dollar = false
		switch {
		case comment && c != '\n':
			continue
		case comment:
			comment = false
		case single:
			single = c != '\''
		case c == '\\' && strings.HasPrefix(line[i+1:], "\n"):
			// To the newline, which the loop then steps past; the join keeps a
			// `$` before it.
			i++
			dollar = wasDollar
			continue
		case c == '\\' && i+1 < len(line):
			b.WriteString(line[i : i+2])
			i++
			continue
		case ansi:
			ansi = c != '\''
		case inQuotes:
			comment = commentOpens(line, i)
		case c == '\'' && !double:
			ansi = wasDollar
			single = !ansi
		case c == '"':
			double = !double
		case !double:
			comment = commentOpens(line, i)
		}
		b.WriteByte(c)
		dollar = c == '$' && !wasDollar
	}
	return b.String()
}

// commentOpens is opensAComment for the shell's join, which also opens one
// straight after a `)`: `(true)# x` is a subshell and a comment. opensAComment
// is left as it is, since its other callers read words, not lines.
func commentOpens(line string, i int) bool {
	return opensAComment(line, i) || line[i] == '#' && i > 0 && line[i-1] == ')'
}

// commentMayHideALine reports a line the rules do not read: with the documents
// out, a physical line holding a `#` that may open a comment ends in a
// backslash, and something other than blanks comes after it. Whether that
// backslash continues the line turns on whether the `#` opens a comment, which
// turns on quotes, and the readings above follow those only as far as they can:
// so the shape is refused whatever it writes, once no rule has refused it.
// Quotes are not followed, so a `#` in quotes counts, and a quoted string handed
// to a shell is read in the line's own physical lines; a `$'...'` one is read
// in the line as decoded (commentLines).
func commentMayHideALine(command string, reading assignments) bool {
	for _, text := range withoutDocuments(command, false, false, reading) {
		lines := strings.Split(text, "\n")
		for i, line := range lines[:len(lines)-1] {
			line = strings.TrimSuffix(line, "\r")
			odd := (len(line)-len(strings.TrimRight(line, "\\")))%2 == 1
			if odd && mayOpenAComment(line) && slices.ContainsFunc(lines[i+1:], func(later string) bool {
				return strings.TrimSpace(later) != ""
			}) {
				return true
			}
		}
	}
	return false
}

// mayOpenAComment reports a `#` in line at its start or after a blank or one of
// `;&|(){}=,<>`, quotes or none. That is more than the shell opens a comment
// after, and as much as any reading here takes for a comment.
func mayOpenAComment(line string) bool {
	for i := range len(line) {
		if line[i] == '#' && (i == 0 || strings.IndexByte(" \t\r;&|(){}=,<>", line[i-1]) >= 0) {
			return true
		}
	}
	return false
}

// commentHidesALine refuses what commentMayHideALine reports.
func commentHidesALine() Finding {
	return Finding{
		Rule: "command-too-deep-to-read",
		Reason: "a line holding a # that may start a comment ends in a backslash and more follows it, and " +
			"whether the # starts a comment depends on quotes this rule does not read, so where the " +
			"shell's lines start and end was not checked",
		Route: "write that part of the command on one line, or put the comment on a line of its own " +
			"with no backslash at its end",
	}
}

// escapedBackslashes and handedSeparators are addHandedReadings' two
// spellings: the second also takes the backslash off an escaped `;`, `&` or
// `|`.
var (
	escapedBackslashes = strings.NewReplacer(`\\`, "/")
	handedSeparators   = strings.NewReplacer(`\\`, "/", `\;`, ";", `\&`, "&", `\|`, "|")
)

// mayHandAString reports a line that names a builtin that hands the shell a
// string to read, or a -c: a cheap test on the text, which can only add a
// reading where none is needed.
func mayHandAString(line string) bool {
	for _, w := range []string{"eval", "trap", "emulate", "mapfile", "readarray", "-c"} {
		if strings.Contains(line, w) {
			return true
		}
	}
	return false
}

// Inspect reports the first rule that refuses this command.
//
// The rules do not depend on who is asking. A shell command that rewrites the
// loop's record is wrong from every role, including the one whose record it is,
// for the same reason the file-writing rules refuse it from everyone. Two
// exceptions are only wrong because of who is asking: the implementer creating
// a test file, as the file-writing rules have it, and a review recorded by
// anyone but the reviewer it names.
//
// A path that is only named is not refused: the quoted text of an sdlc flag
// that takes text, the path a git pathspec leaves out, and a command that only
// asks sdlc for help. nameOnly says where it is sure of one, and the command is
// let through when the rules allow it read with those taken out. Every refusal
// is the one the rules give the command as it was written, so a command that
// stays refused is refused under the rule that always named it, and a command
// the rules allow as written is never refused here: the reading with the
// mentions taken out can only let a command through.
//
// A word is placed outside the repository only in the command as it was
// written. The plain reader reads that once, here, and every reading the rules
// are asked about is compared with it: one with a mention taken out is not the
// command the shell runs, and with the plain reader given that line to read,
// taking out a quoted text with a space in it made a command plain that was
// not, and the refusal of a path it writes said the path might only be named.
func inspectOnce(command string, s State, reading assignments) (Finding, bool) {
	s.seen = newInspection()
	s.seen.line = command
	if f, refused := inspectNamed(command, s, reading); refused {
		return f, true
	}
	// After every rule a command was refused under before there was this one:
	// the Claude Code sessions checkNestedSession does not read as one, where
	// they would expand a person's command.
	// Every rule below walks the line's readings, made once: made again by
	// each, they tripled the time of a long here-string.
	read := func(command string, powerShell bool) []pair { return s.seen.readingsOf(command, powerShell, reading) }
	if f, refused := secondSession(command, s.PowerShell, read, reading); refused {
		return f, true
	}
	if f, refused := inspectAssigned(command, s, reading); refused {
		return f, true
	}
	if f, refused := checkRenamed(command, s, reading); refused {
		return f, true
	}
	if f, refused := tableChanged(true, command, s.PowerShell, reading, read, func(value string) (Finding, bool) {
		return inspectOnce(value, s, reading)
	}); refused {
		return f, true
	}
	if f, refused := unclosedLine(command, s.PowerShell, reading, read); refused {
		return f, true
	}
	// Last, so a line a rule reads keeps that rule's reason.
	if !s.PowerShell && slices.ContainsFunc(commentLines(command), func(line string) bool { return commentMayHideALine(line, reading) }) {
		return commentHidesALine(), true
	}
	return Finding{}, false
}

// inspectNamed is Inspect without the reading of a second session, with the
// paths a command only names let go of.
func inspectNamed(command string, s State, reading assignments) (Finding, bool) {
	if f, ok := inspectShellGlobs(command, s, reading); ok {
		return f, true
	}
	return inspectWritten(command, s, reading)
}

// inspectWritten is inspectNamed for the globs as the line spells them.
func inspectWritten(command string, s State, reading assignments) (Finding, bool) {
	s.whole = plainCommand(command, s)
	n := nameOnly(command, s, reading)
	if n.rewritten(command) {
		if _, refused := inspectAs(n.asked, n.named, s, reading); !refused {
			return Finding{}, false
		}
	}
	f, refused := inspectAs(command, command, s, reading)
	if !refused {
		return Finding{}, false
	}
	return n.told(f, command, s, reading), true
}

// inspectAs applies the rules to a command. The rules for what a command runs
// read asked and the rules for the paths it names read named: they are the
// same line except where nameOnly took a mention out, and the text of an sdlc
// flag is taken out of named alone, so a decision written inside a note is
// still read as it always was.
func inspectAs(asked, named string, s State, reading assignments) (Finding, bool) {
	m := &memo{checked: map[spellingKey]bool{}, resolved: map[string]string{}, landed: map[string][]Landing{},
		disk: &diskAnswers{}, whole: s.whole, tildes: namedDirectories(named, reading)}
	s.hold, s.led, s.gitDirs = &branchHold{}, &Finding{}, &[]gitDirAsked{}
	s = s.bounded()
	var f Finding
	var ok bool
	if asked == named {
		f, ok = inspectEach(asked, s, m, func(r pair, s State, m *memo) (Finding, bool) { return inspectReading(r, s, m, reading) }, reading)
	} else if f, ok = inspectEach(asked, s, m, func(r pair, s State, m *memo) (Finding, bool) { return inspectPrograms(r, s, m, reading) }, reading); !ok {
		f, ok = inspectEach(named, s, m, func(r pair, s State, m *memo) (Finding, bool) { return inspectPaths(r, s, m, reading) }, reading)
	}
	if ok {
		return f, true
	}
	// A word past a bound on links refuses the command only now, when every
	// rule has read all of it: a rule that refuses it anywhere keeps its name.
	// This is the one way out of inspectAs that allows, and ClaudeConfigWrites
	// ends here too, so a session with no story is bounded the same way.
	if f, ok := s.seen.linkFinding(s, named); ok {
		return f, true
	}
	// The branch rule answers last, where nothing else refused the command.
	if s.hold.found {
		return s.hold.finding, true
	}
	if s.led.Rule != "" {
		return *s.led, true
	}
	return Finding{}, false
}

// inspectEach puts every reading of a line to one set of rules, in the order
// readings gives them.
func inspectEach(line string, s State, m *memo, rules func(pair, State, *memo) (Finding, bool), reading assignments) (Finding, bool) {
	for _, r := range s.seen.readingsOf(line, s.PowerShell, reading) {
		// With a branch move found, a reading is started only within the
		// bound, and its text is charged to it before it is parsed.
		if s.hold.charge(len(r.text)) {
			return s.hold.finding, true
		}
		s.undecoded, s.via = r.undecoded, r.via
		s.seen.reading(r.via)
		if f, ok := rules(r, s, m); ok {
			if f.Via == "" {
				f.Via = r.via
			}
			return f, true
		}
		// What Resolve said of a word, and the folded freeze, are functions of
		// their input, so what one reading worked out the next may have. What a
		// rule has already looked at is not: m.first answers "this rule found
		// nothing in this spelling", which is true of one reading and not of
		// both, and m.line holds the words of a command the next reading spells
		// differently. wordsIn over a 50 KB command is 262 us, so a later reader
		// will see duplicated work here; sharing it is what would break the
		// guarantee above.
		m = &memo{checked: map[spellingKey]bool{}, resolved: m.resolved, landed: m.landed, folded: m.folded, disk: m.disk,
			whole: m.whole, tildes: m.tildes}
	}
	return Finding{}, false
}

func inspectReading(r pair, s State, m *memo, reading assignments) (Finding, bool) {
	if s.configOnly {
		return inspectPaths(r, s, m, reading)
	}
	if f, ok := inspectPrograms(r, s, m, reading); ok {
		return f, true
	}
	return inspectPaths(r, s, m, reading)
}

// inspectPrograms applies the rules for what a reading runs.
func inspectPrograms(r pair, s State, _ *memo, reading assignments) (Finding, bool) {
	if f, ok := checkAssignedEnforcement(r.text, s.PowerShell, reading); ok {
		return f, true
	}
	return checkPrograms(r.text, s, reading)
}

// inspectPaths applies the rules for the paths a reading names.
func inspectPaths(r pair, s State, m *memo, reading assignments) (Finding, bool) {
	text, command := r.text, r.command
	w := &pathWalk{command: command, text: text, s: s, m: m, dir: s.Dir, lost: false}
	w.unsure = movesInAScriptAs(text, s.PowerShell, reading)
	w.old = unknownDir
	// The find expression reader needs the command as it is spelled, with the
	// separators the shell hid from find left as markers. It is made once, the
	// first time a segment runs find; a command with no find pays nothing for it.
	w.plain = markedSegments(pathText(text, s.PowerShell))
	if strings.Contains(text, "$(") || strings.Contains(text, "`") {
		w.filled = markedSegments(pathTextIn(text, s.PowerShell, true))
	}
	w.alike = m.readAlike(w.plain, reading)
	w.unbalanced = quotesLeftOpen(w.plain, s.PowerShell)
	for idx, marked := range w.plain {
		if s.hold.charge(1) {
			return s.hold.finding, true
		}
		if f, ok := w.segment(idx, marked, reading); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// checkAssignedEnforcement refuses a command that assigns one of the
// variables the enforcement goes by, in any of its segments, or AI_AGENT as
// its text form reads it.
func checkAssignedEnforcement(text string, powerShell bool, reading assignments) (Finding, bool) {
	for _, segment := range segments(text) {
		if _, _, assigns := parse(segment, reading); len(assigns) > 0 {
			if f, ok := checkEnforcement(assigns); ok {
				return f, true
			}
		}
	}
	// PowerShell sets a variable as a statement of its own, which parse does not
	// read as an assignment: `$env:CLAUDE_CODE_SESSION_ID='x'; sdlc start`.
	if mayName(text, "CLAUDE_CODE_SESSION_ID") && setsSession().MatchString(text) {
		if f, ok := checkEnforcement([]string{"CLAUDE_CODE_SESSION_ID"}); ok {
			return f, true
		}
	}
	return protectedText(text, powerShell, reading)
}

// walkPlace is where the command was when a subshell opened: what a `cd`
// inside the subshell leaves as it was.
type walkPlace struct {
	dir  string
	lost bool
	old  string
	from string
	near lostPlace
	kept string
}

// pathWalk is the path rules part way through one reading of a command: the
// reading, and where the command is as each of its segments is read.
type pathWalk struct {
	command, text string
	s             State
	m             *memo
	// dir is where the command is, and lost whether that is somewhere the
	// words do not place.
	dir  string
	lost bool
	// unsure is whether a script handed to a shell moves and then writes.
	unsure bool
	// Where the command is, for each subshell open around the segment being
	// read. A `cd` in a subshell moves only that subshell: followed as a move
	// of the shell around it, `cd internal && (cd /tmp && ls) && cp e x_test.go`
	// wrote /tmp's x_test.go, and taken as leaving where the command is
	// unknown, `(cd web && npm run build) && cp config.example.json config.json`
	// wrote a frozen fixture's config.json. PowerShell's parentheses and $( )
	// run in the scope around them, so there a cd moves the command.
	//
	// old is where the command was before its last `cd`, which $OLDPWD and ~-
	// name: before the first, somewhere this command does not show.
	old string
	// from is where a lost walk is, as the command spells it, when that
	// spelling starts at ~ (movedFrom). Every rule but aboveDir reads the
	// walk after `cd ~/code` as lost, as before.
	from string
	// near is what is known of a lost walk: where it could be, and why it
	// is lost (lostPlace).
	near lostPlace
	// kept is where a placed walk is as its cds spelt it, each `..` kept
	// rather than cleaned against the name before it, which a link can make
	// another directory (linkedWalk); empty where that is dir.
	kept string
	// quote is the quote the command is inside where the segment read last
	// ends, and script the script handed to a shell the walk is in, which
	// leaving says the segment being read ends; unbalanced is whether the
	// command's quotes are left open at its end, when none of them is read.
	quote      byte
	script     *scriptScope
	leaving    bool
	unbalanced bool
	// unquoted is where the walk would be had it not read the quotes
	// (unquotedWalk), where that is somewhere else; cdpathOf is the CDPATH
	// command, the line and the session's environment give, read the first
	// time a cd asks.
	unquoted *unquotedWalk
	cdpathOf *searchPath
	outer    []walkPlace
	ticked   bool
	// plain is the command's segments as spelled, and scan the reader of
	// the finds among them, made the first time a segment runs find.
	plain []string
	scan  *findScan
	// filled is plain with `$SUB` left for each substitution inside a word,
	// where the command has one (pathTextIn); see cutWords.
	filled []string
	// alike is whether the plain reader read every one of those segments as
	// they are read here: see pathQuestion.certain.
	alike bool
}

// segment applies the path rules to one segment of the command, and then
// follows a `cd` it makes.
func (w *pathWalk) segment(idx int, marked string, reading assignments) (Finding, bool) {
	w.leaving = false
	f, ok := w.read(idx, marked, reading)
	if w.leaving {
		w.leaveScript()
	}
	return f, ok
}

// commandOfSegment is the words a segment is judged by. The shell takes a
// redirect with no command as this one.
func commandOfSegment(words, redirects []string) []string {
	if len(words) == 0 && len(redirects) > 0 {
		return []string{":"}
	}
	return words
}

// read is segment, before the walk leaves a script the segment ends.
func (w *pathWalk) read(idx int, marked string, reading assignments) (Finding, bool) {
	s := w.s
	segment, opens, closes := subshellMarks(marked, &w.ticked)
	if !s.PowerShell {
		w.subshells(opens, closes)
		w.unquoted.subshells(opens, closes)
	}
	quoted := w.quoting(segment)
	words, redirects, _ := parse(segment, reading)
	words = commandOfSegment(words, redirects)
	if len(words) == 0 {
		return Finding{}, false
	}
	run := programUnderEval(words, reading)
	if run.unread {
		// Past its cap the command's readings were cut short, so it is not
		// judged on those made before the cap; the program walk refuses the
		// same in Inspect and HumanDecisions, and this is the refusal
		// ClaudeConfigWrites, which runs this walk alone, gives.
		return tooManyReadings(words[0], false), true
	}
	evals := run.evals
	w.enters(run, quoted)
	run.cut = w.cutWords(idx, marked, reading)
	redirects = append(redirects, w.gitWrites(segment, quoted, run, reading)...)
	s.seen.tell(s, run.words)
	// A find's expression is read once, here, for every rule that asks.
	found := w.find(idx, segment, run, evals, reading)
	at, atLost, atFrom := w.runsAt(run)
	w.placeGitDirs(words, redirects, run, found, at, atLost)
	s.seen.parents(s, at, run.words)
	j := segmentRules{
		command: w.command, exp: &found.exp, redirects: redirects, dir: at, lost: atLost, from: atFrom, unsure: w.unsure,
		s: s, m: w.m,
		certain: w.alike && evals == 0 && !atLost && len(run.words) == len(words) && w.m.readFrom(idx, at),
		away:    takeAway{s: s, m: w.m, dir: at, lost: atLost, pwd: w.dir, pwdLost: w.lost, old: w.old, exp: &found.exp},
	}
	if f, ok := j.judge(segment, run, reading); ok {
		return withEditorRoute(f, run.words), true
	}
	if found.spent && !s.configOnly {
		// More finds the reader gave up on than it reads to the end. A command
		// can be written to come here, so nothing it says is asked: not where
		// the find starts, and not what it goes on to do.
		return spentFinding(found.exp), true
	}
	if found.more {
		// The find's own words run on past a separator inside one of its
		// quoted words, where the segment above ends; or the reader gave up
		// on the find, and its words are taken to run to the end of the
		// command. The rules are asked once more with all of them, from the
		// same directory; where the rest of the command is read from is left
		// as it is.
		whole := run
		whole.words = found.words
		// These are not the words the plain reader was compared with.
		j.certain = false
		if f, ok := j.judge(found.segment, whole, reading); ok {
			if found.toEnd && !changesFiles(run.words) {
				f = laterAction(f)
			}
			return f, true
		}
	}
	if f, ok := w.elsewhere(j, segment, quoted, run, found, reading); ok {
		return f, true
	}
	// A script handed to a shell runs in a process of its own: its cd moves
	// the rest of the script, and the walk goes back where the script ends
	// (scriptScope). With the eval builtin taken off, a string that opened a
	// subshell around a move was read as moving the shell, and a command that
	// is refused where it stands was read from a directory the shell was
	// never in, and allowed; so a cd under eval is one the hook cannot place.
	w.follow(run, evals, segment, quoted)
	return Finding{}, false
}

// elsewhere asks the rules of what the segment runs beyond its first reading's
// words: the scripts and finds behind them, its other readings, and a quoted
// word the walk's split cut that the shell keeps whole.
func (w *pathWalk) elsewhere(j segmentRules, segment string, quoted bool, run invocation, found foundFind, reading assignments) (Finding, bool) {
	if f, ok := w.beyondWords(j, segment, run, found, reading); ok {
		return f, true
	}
	if f, ok := w.otherReadings(j, segment, run.cut, run.others, reading); ok {
		return f, true
	}
	return w.asTheShellSplits(j, segment, quoted, run, reading)
}

// runsAt is where a reading of a segment runs, as the walk's dir, lost and
// from say it. env -C runs the command in the directory it names, as a cd in
// front of it would, and leaves the shell where it was. Read from where the
// shell was, `env -C .. rm -rf B-2` took another story's worktree away, and
// `env -C .sdlc rm -rf state` the loop's own record. After `--`, since what
// env -C names is a directory whatever it begins with.
func (w *pathWalk) runsAt(run invocation) (at string, lost bool, from string) {
	if run.chdir == "" {
		return w.dir, w.lost, w.from
	}
	at, _ = changedDir(w.dir, []string{"cd", "--", run.chdir})
	return at, w.movedTo(at), movedFrom(w.from, w.lost, []string{"cd", "--", run.chdir})
}

// otherReadings asks the path rules of readings of the segment's command
// besides its first (program), as they asked of the first, from where each
// runs and with the same redirects. Only the first moves the walk and has its
// find read: any other is not certain, and a find in it is one the reader
// gave up on, read as reaching everything below where it starts (unreadFind).
// In `strace -J 1 rm .sdlc/state/tests.lock` the first reading runs 1, and
// the second the rm.
func (w *pathWalk) otherReadings(j segmentRules, segment string, cut []string, readings []invocation, reading assignments) (Finding, bool) {
	for _, r := range readings {
		if len(r.words) == 0 {
			continue
		}
		r.cut = cut
		k := j
		k.dir, k.lost, k.from = w.runsAt(r)
		k.away.dir, k.away.lost = k.dir, k.lost
		k.certain = false
		found := foundFind{exp: unfollowed(causeDiffer, r.words[0], whyDiffer)}
		k.exp, k.away.exp = &found.exp, &found.exp
		if f, ok := k.judge(segment, r, reading); ok {
			return f, true
		}
		if f, ok := w.beyondWords(k, segment, r, found, reading); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// asTheShellSplits asks the path rules of the segment's command once more as
// the shell splits it into words, where that puts another program first. The
// path rules split a segment at white space, quotes and all (spacedFields),
// which reads more everywhere but past an option's value: a quoted value with
// a space in it is two words to them, the second was taken for the program,
// and `/usr/bin/time -f '%e %M' rm .sdlc/state/tests.lock` ran a program
// called %M (US-112, Gate 5). Only a segment that is one command, and opens
// and closes no quote it does not close and open, is split again.
func (w *pathWalk) asTheShellSplits(j segmentRules, segment string, quoted bool, run invocation, reading assignments) (Finding, bool) {
	words, ok := w.splitByShell(segment, quoted, reading)
	if !ok {
		return Finding{}, false
	}
	split := programUnderEval(words, reading)
	if len(split.words) == 0 || len(run.words) > 0 && split.words[0] == run.words[0] {
		return Finding{}, false
	}
	if split.unread {
		return tooManyReadings(words[0], false), true
	}
	return w.otherReadings(j, segment, run.cut, append([]invocation{split}, split.others...), reading)
}

// gitWrites are the files a git command in the segment writes by name, read
// from the path rules' words and from the words as the shell splits them.
// Split at the space in a quoted value, `git -c a.b='x y' config -f AGENTS.md
// c.d e` was a subcommand called y to the path rules, and wrote AGENTS.md
// unread (code review round 1, found on the way to security F-2).
func (w *pathWalk) gitWrites(segment string, quoted bool, run invocation, reading assignments) []string {
	written := gitRedirected(run.words)
	if split, ok := w.splitByShell(segment, quoted, reading); ok {
		written = append(written, gitRedirected(programUnderEval(split, reading).words)...)
	}
	return written
}

// splitByShell is the segment's command as the shell splits it into words,
// where the segment has a quote in it, is one command, and opens and closes
// no quote it does not close and open (see asTheShellSplits).
func (w *pathWalk) splitByShell(segment string, quoted bool, reading assignments) ([]string, bool) {
	if quoted || !strings.ContainsAny(segment, `'"`) {
		return nil, false
	}
	l := lexUnder(segment, w.s.PowerShell, reading)
	if l.unclosed || l.subshells.unread != nil || len(l.commands) != 1 {
		return nil, false
	}
	words := l.commands[0]
	for len(words) > 0 && reading.is(words[0]) {
		words = words[1:]
	}
	return words, true
}

// cutWords are the words of the segment at idx, as the path rules read them,
// that a substitution inside them was cut from: gluedIn drops one that does not
// start a word, so `cp -r /tmp/p/x$(echo y) ..` was read as copying the plain
// name /tmp/p/x, where the shell copies whatever the substitution names.
func (w *pathWalk) cutWords(idx int, marked string, reading assignments) []string {
	if idx >= len(w.filled) {
		return nil
	}
	read, _ := spelledFields(marked, reading)
	filled, _ := spelledFields(w.filled[idx], reading)
	var cut []string
	for i := range min(len(read), len(filled)) {
		if read[i] != filled[i] {
			cut = append(cut, read[i])
		}
	}
	return cut
}

// beyondWords asks what the segment's own words, judged where the walk is, do
// not show: the commands a find's -exec runs, then where a lost walk could be.
func (w *pathWalk) beyondWords(j segmentRules, segment string, run invocation, found foundFind, reading assignments) (Finding, bool) {
	if f, ok := judgeExecs(j, segment, run, found, reading); ok {
		return f, true
	}
	if f, ok := w.linkedWalk(j, segment, run, reading); ok {
		return f, true
	}
	if f, ok := w.scriptStart(j, segment, run, reading); ok {
		return f, true
	}
	if f, ok := w.lostWalk(j, segment, run, reading); ok {
		return f, true
	}
	return w.fromUnquoted(j, segment, run, reading)
}

// linkedWalk asks the path rules of a segment once more from where the
// walk's directory leads on disk, where that is another directory of the
// project. A word's `..` climbs from where the shell is, not from the name a
// cd gave it: with st a link to the loop's state, `cd st && touch
// ../config.json` wrote the loop's configuration, read as the project's own
// config.json (US-035, code review round 4).
func (w *pathWalk) linkedWalk(j segmentRules, segment string, run invocation, reading assignments) (Finding, bool) {
	// Only after a cd: where the command starts is placed by the hook as the
	// disk has it.
	if w.lost || w.kept == "" || w.dir == "" || run.chdir != "" || j.s.Resolve == nil {
		return Finding{}, false
	}
	at := j.m.resolve(j.s, w.kept)
	if at == "" || at == "." || at == clean(w.dir) {
		return Finding{}, false
	}
	k := j
	k.dir, k.certain = at, false
	k.away.dir = at
	return k.judge(segment, run, reading)
}

// judgeExecs asks the path rules of each command a find's -exec runs, as they
// ask of the command xargs runs: asked of find alone, `find q -exec cp -r {}
// .. \;` was allowed where its xargs twin was refused (verifier r4 gap 1). The
// find is judged first, so a refusal of it keeps its rule.
func judgeExecs(j segmentRules, segment string, run invocation, found foundFind, reading assignments) (Finding, bool) {
	words := run.words
	if found.more {
		words = found.words
	}
	if len(words) == 0 || base(words[0]) != "find" {
		return Finding{}, false
	}
	j.certain = false
	for _, command := range execCommands(words[1:], found.exp) {
		exec := program(command, reading)
		if exec.unread {
			// Its readings were cut short at the cap. ClaudeConfigWrites runs
			// this walk alone, with no program walk to count them first
			// (security, round 7, N4).
			return tooManyReadings(command[0], false), true
		}
		for _, e := range everyReading(exec) {
			if len(e.words) == 0 {
				continue
			}
			// Where the reader could not follow the find, the commands are cut
			// from the path rules' words, which lost a substitution inside a
			// word; the reader's own keep it as `$SUB`.
			e.cut = run.cut
			if f, ok := j.judge(segment, e, reading); ok {
				return f, true
			}
		}
	}
	return Finding{}, false
}

// execCommands are the commands a find's -exec kind of actions run: as the
// expression reader cut them at their terminators, or, where it could not
// follow the expression, each to the next -exec, a `;` or `+` still written,
// or the end. The path rules' words have lost the terminator (`\;` is a space
// to them), which only the reader saw. The spans do not overlap, so a long
// line of them is read once.
func execCommands(args []string, exp findExpression) [][]string {
	if exp.followed {
		return exp.execs
	}
	var out [][]string
	for i, w := range args {
		if !findRuns(w) {
			continue
		}
		rest := args[i+1:]
		if k := slices.IndexFunc(rest, findRuns); k >= 0 {
			rest = rest[:k]
		}
		out = append(out, execArguments(rest))
	}
	return out
}

// lostWalk is what is known of a lost walk asked of the segment
// (lostPlace.judge), where the segment runs where the walk is.
func (w *pathWalk) lostWalk(j segmentRules, segment string, run invocation, reading assignments) (Finding, bool) {
	if run.chdir != "" || !w.lost || w.s.configOnly {
		return Finding{}, false
	}
	return w.near.judge(j, segment, run, w.dir, reading)
}

// follow moves the walk to where a `cd` among the segment's words leaves the
// shell, and the unquoted walk to where it would be had the quotes not been
// read.
func (w *pathWalk) follow(run invocation, evals int, segment string, quoted bool) {
	_, ok := changedDir(w.dir, run.words)
	before := w.place()
	moved, unplaced := w.followed(run, evals, segment, quoted, ok)
	plain := ok && !run.shell && evals == 0
	w.keepUnquoted(before, run.words, segment, plain, unplaced || moved != plain)
}

// followed is follow for the walk itself: whether it moved by the cd, and
// whether it lost the walk at a cd the hook does not follow.
func (w *pathWalk) followed(run invocation, evals int, segment string, quoted, ok bool) (moved, unplaced bool) {
	switch {
	case !ok || w.unbalanced && run.shell:
		// No cd, or one in a command whose quotes do not close, where no
		// script is read: the walk stays, as the unquoted walk does.
		return false, false
	case quoted && w.script == nil:
		// A cd in a quoted word of a command that is no shell does not move
		// it. The unquoted walk is moved, and judged from as well, so that a
		// quote the tracker misread costs a refusal and not an allow.
		return false, false
	case evals > 0:
		w.unplaced(run.words, "it runs under eval, whose words the hook does not follow", "move the `cd` out of the eval")
		return false, true
	case w.script != nil && w.script.untracked:
		w.unplaced(run.words, "it is in a script handed to a shell inside another one, which the hook does not read",
			"move the `cd` out of the inner script")
		return false, true
	}
	w.setPlace(w.moved(w.place(), run.words, segment))
	return true, false
}

// moved is where the cd words make, in segment, leaves a walk at p.
func (w *pathWalk) moved(p walkPlace, words []string, segment string) walkPlace {
	next, _ := changedDir(p.dir, words)
	q := p
	q.old = p.dir
	if p.lost {
		q.old = unknownDir
	}
	q.from = movedFrom(p.from, p.lost, words)
	near, lost := p.near.after(p.dir, p.lost, words, w.cdpath(segment))
	q.kept = keptDir(cmp.Or(p.kept, p.dir), p.lost, words)
	q.dir, q.lost, q.near = next, lostAt(p.lost, next), near
	if lost {
		q.dir, q.lost = "", true
	}
	if q.lost {
		q.kept = ""
	}
	return q
}

// unplaced loses the walk at a cd the hook does not follow, for why, which
// fix says how to let the hook follow.
func (w *pathWalk) unplaced(words []string, why, fix string) {
	w.old = unknownDir
	w.dir, w.lost, w.from, w.kept = "", true, "", ""
	w.near = lostPlace{cd: strings.Join(words, " "), why: why, fix: fix, unplacing: true}
}

// keptDir is where a cd moves a placed walk from dir, as kept: dir and the
// directory the cd names joined, each `..` left in, or "" where the cd names
// none or the walk was lost.
func keptDir(dir string, lost bool, words []string) string {
	args := cdOperands(words[1:])
	if len(args) > 1 && strings.EqualFold(args[0], "/d") {
		args = args[1:]
	}
	if lost || len(args) == 0 {
		return ""
	}
	to := clean(args[0])
	switch {
	case to == "" || to == "-" || strings.HasPrefix(to, "~") || strings.HasPrefix(to, "$"):
		return ""
	case isAbsolute(to) || dir == "":
		return to
	}
	return dir + "/" + to
}

// subshells takes the walk out of the subshells a segment closes, back to
// where the command was when each opened, and into those it opens.
func (w *pathWalk) subshells(opens, closes int) {
	for ; closes > 0 && len(w.outer) > 0; closes-- {
		w.setPlace(w.outer[len(w.outer)-1])
		w.outer = w.outer[:len(w.outer)-1]
	}
	for ; opens > 0; opens-- {
		w.outer = append(w.outer, w.place())
	}
}

// find reads the expression of a segment that runs find, and is the zero
// answer for one that does not.
func (w *pathWalk) find(idx int, segment string, run invocation, evals int, reading assignments) foundFind {
	if len(run.words) == 0 || base(run.words[0]) != "find" {
		return foundFind{}
	}
	if w.scan == nil {
		w.scan = newFindScan(findSpelling(w.text, w.s.PowerShell), w.plain, reading)
	}
	return w.scan.read(idx, segment, run.words, evals, reading)
}

// movedTo reports whether a move to next leaves the command somewhere the
// words do not place.
//
// A relative `cd` from somewhere unknown leads somewhere unknown. So
// does a glob, which names whichever directory it matches; it is kept
// as written, so that the paths under it are matched as globs too:
// dropped, `cd .sdl? && rm state/active` was a file at the root.
func (w *pathWalk) movedTo(next string) bool {
	return lostAt(w.lost, next)
}

// lostAt is movedTo for a walk that is lost or not.
func lostAt(lost bool, next string) bool {
	return next == "" || strings.ContainsAny(next, "*?[") || lost && !isAbsolute(next)
}

// segmentRules is the path rules as one segment asks them: the command it
// is part of, what was read of it, and where it runs.
type segmentRules struct {
	command   string
	exp       *findExpression
	redirects []string
	dir       string
	// lost is whether dir is somewhere the words do not place, and unsure
	// whether a script moves and then writes, which the freeze counts as
	// lost.
	lost, unsure bool
	// from is the walk's from, for aboveDir alone.
	from string
	// certain is whether the plain reader read the command as it is read
	// here, and this segment from this directory: see pathQuestion.
	certain bool
	s       State
	m       *memo
	away    takeAway
}

// judge asks the path rules about a command of the segment, spelled segment.
func (j segmentRules) judge(segment string, run invocation, reading assignments) (Finding, bool) {
	f, ok := j.judgeRules(segment, run, reading)
	if ok && run.alias != "" {
		f = definingAlias(f, definedAlias{name: run.alias, value: aliasValueIn(segment, run.alias, j.s.PowerShell)})
	}
	return f, ok
}

// aliasValueIn is the value the alias name is given in segment, read as the
// shell reads its quotes, which the path rules' words do not follow.
func aliasValueIn(segment, name string, powerShell bool) string {
	for _, words := range lex(segment, powerShell).commands {
		for _, w := range words {
			if value, ok := strings.CutPrefix(w, name+"="); ok && value != "" {
				return value
			}
		}
	}
	return ""
}

// judgeRules is judge before the clause an alias's value is refused with.
func (j segmentRules) judgeRules(segment string, run invocation, reading assignments) (Finding, bool) {
	run.words = withEnvironmentOptions(run.words, j.command, j.s.Carried)
	q := pathQuestion{
		line: j.command, segment: segment, exp: j.exp, run: run, redirects: j.redirects,
		dir: j.dir, lost: j.lost, from: j.from, certain: j.certain, s: j.s, m: j.m,
	}
	if j.s.configOnly {
		return checkPersonsConfig(q, reading)
	}
	// A glob that can come back through `..` is refused for that first,
	// under the same rule: refused for the `.sdlc` it could match as well,
	// `rm -rf build/.*` was sent to `sdlc artifact write` when it had asked
	// to clear a directory.
	if backThroughDotDot(run.words) {
		if f, ok := checkTakesACheckout(j.command, segment, run, j.away, reading); ok {
			return f, true
		}
	}
	// Before the loop-state rule, whose name match refuses `../CLAUDE.md`
	// and `../CLAUDE.m?` today as the project's own CLAUDE.md.
	if f, ok := checkAboveProject(q); ok {
		return f, true
	}
	// Before the loop-state rule too, whose name match refuses a ~/.agents
	// word as the project's .agents.
	if f, ok := checkAgentsNamedWord(q, reading); ok {
		return f, true
	}
	if f, ok := checkLoopState(q, reading); ok {
		return f, true
	}
	// The freeze counts a script that moves and then writes as lost too.
	frozen := q
	frozen.lost = j.lost || j.unsure
	if f, ok := checkFrozenTests(frozen, reading); ok {
		return f, true
	}
	// After the rules a command was refused under before there was one, so
	// that it keeps the rule it was refused under.
	if f, ok := checkTakesACheckout(j.command, segment, run, j.away, reading); ok {
		return f, true
	}
	// Last for the same reason: a write the rules above refuse keeps their
	// name.
	if f, ok := checkPersonsConfig(q, reading); ok {
		return f, true
	}
	if f, ok := checkFromDisk(q); ok {
		return f, true
	}
	return checkFillsAbove(q, reading)
}

// movesInAScriptAs reports whether, under reading, a script handed to a
// shell changes directory and then writes a file. The path rules read a
// quoted script's commands as segments of the command around it, from the
// directory outside it, so where that write lands is not known to them:
// `sh -c 'cd internal && cp e x_test.go'`. A script that moves and writes
// nothing says nothing about the rest of the command.
func movesInAScriptAs(text string, powerShell bool, reading assignments) bool {
	runs, subshells := programsAt(text, powerShell, reading)
	moved := map[int]bool{}
	for _, r := range runs {
		if len(r.words) == 0 || r.extra {
			continue
		}
		script := subshells.scriptOf(r.group)
		if script == 0 {
			continue
		}
		if moved[script] && (r.redirects || changesAFile(r.words)) {
			return true
		}
		if _, ok := changedDir("", r.words); ok {
			moved[script] = true
		}
	}
	// A line the program walk stopped reading could hold any script, so it
	// counts as one that moves and writes. Only the freeze's rule reads this,
	// and it does not rest on the program walk having refused the line first
	// (architect, round 7, note 1).
	return subshells.unread != nil
}

// checkPrograms applies the rules that turn on which program a command runs,
// read with its quoting: the sdlc subcommands a person keeps, a review recorded
// by its reviewer, and the commit gate.
func checkPrograms(text string, s State, reading assignments) (Finding, bool) {
	// Where each subshell is. A `cd` moves only the subshell it runs in, and a
	// subshell starts where the one that opened it was. Followed as a move of
	// the shell around it, `(cd .. && ls) && git commit` was a commit in another
	// repository; not followed at all, `(cd /tmp/fixture && git commit)` was a
	// commit in this one.
	runs, subshells := programsAt(text, s.PowerShell, reading)
	if subshells.unread != nil {
		return *subshells.unread, true
	}
	w := &programWalk{s: s, text: text, subshells: subshells, dirs: map[int]string{0: s.Dir}}
	// GIT_DIR names the repository whatever the directory, and an assignment to
	// it can be anywhere in the command, or a statement of its own in
	// PowerShell: `$env:GIT_DIR='C:\project\.git'; cd \; git commit`. Asked once:
	// asked for every command in it, a long command took seconds. printf -v and
	// read set it too, in words no pattern tells from a mention.
	w.gitDirSet = mayName(text, "GIT_DIR") && setsGitDir().MatchString(text) ||
		slices.ContainsFunc(runs, func(r ran) bool {
			_, ok := assigned(r.sets, "GIT_DIR")
			return ok
		})
	if w.gitDirSet && !s.PowerShell && namesGitDirOnce(text) {
		w.onlyGitDir, w.gitDirOnce = onlyGitDir(runs, subshells)
	}
	// Where each subshell is, as far as the words place it. The refusal reads
	// a directory it cannot place as the project, which errs toward holding a
	// commit back; the recorder cannot err that way, because a commit made in
	// another repository then wrote down this one's HEAD: `cd "$HOME/other" &&
	// git commit` planted an observation a person's next commit here was
	// recorded on. So a directory reached by a guess is lost, and a commit
	// made from it is allowed as before and written down nowhere.
	w.lost = map[int]bool{0: w.gitDirSet}
	// CDPATH sends a relative `cd` through the directories it lists. Any
	// mention will do, since the cost of reading one wrongly is an observation.
	w.cdPath = strings.Contains(strings.ToLower(text), "cdpath")
	// What git will run, read with the variables each command runs with.
	w.env = newEnvironment(text, s, subshells)
	w.git = &gitRules{s: s, m: &memo{landed: map[string][]Landing{}}, text: text}
	for _, r := range runs {
		if f, ok := w.run(r, reading); ok {
			return inSubscript(f, r), true
		}
	}
	// Last, over the same runs, so that every rule above keeps its name.
	return checkConfiguredRun(runs, text, s, reading)
}

// inSubscript is f, the refusal of r, with what brought r to be read where it
// came from a substitution inside `[ ]` in a word, which no rule's own words
// say: a person who had quoted the text met a refusal of a command they had
// not run, with nothing that named the brackets (human advocate, Gate 7). An
// alias's value says so too (definingAlias).
func inSubscript(f Finding, r ran) Finding {
	f = definingAlias(f, r.alias)
	if r.subscript {
		f.Reason += "; it was read from a `$( )` or a backtick inside `[ ]` in a word, which bash and zsh run " +
			"where they read the word as a number or a name, quoted or not"
		f.Route += "; if it is only text, keep the substitution out of the brackets, or write the text to a file " +
			"with a file tool"
	}
	return f
}

// definingAlias is f, the refusal of what an alias's value runs, with a
// clause that says so where a is an alias: the value is read where the alias
// is defined, so the refusal stands on a line that runs nothing yet, and its
// own reason named a command the person never wrote out.
func definingAlias(f Finding, a definedAlias) Finding {
	switch {
	case a.name == "":
	case a.value == "":
		f.Reason += "; defining the alias `" + a.name + "` is refused: an alias is read as the command it runs"
	default:
		f.Reason += "; defining the alias `" + a.name + "` is refused: it runs `" + a.value +
			"`, and an alias is read as the command it runs"
	}
	return f
}

// programWalk is checkPrograms part way through a command: where each
// subshell is, in dirs, and whether that is somewhere the words do not
// place, in lost; and what the command as a whole says of GIT_DIR and CDPATH.
type programWalk struct {
	s                 State
	text              string
	subshells         *subshells
	dirs              map[int]string
	lost              map[int]bool
	gitDirSet, cdPath bool
	// gitDirOnce is whether the line sets GIT_DIR once, by its words and as
	// the walk read it, to onlyGitDir, a value that places it: git on the line
	// then runs with that value or with none.
	gitDirOnce bool
	onlyGitDir string
	env        *environment
	git        *gitRules
}

// run applies the program rules to one command, and then follows a move it
// makes.
// extraRun reads a script with its substitutions standing where they were.
func (w *programWalk) extraRun(r ran, dir string, reading assignments) (Finding, bool) {
	// Read without them, `sh -c "sdlc $(printf review) add …"` was a written
	// `sdlc add` and recorded the code reviewer's approval.
	if f, ok := checkReviewer(r.words, r.marked, r.substituted, w.s); ok {
		return f, true
	}
	if _, ok := checkUnread(r.words, r.marked, false, r.substituted, w.s.PowerShell, w.s.undecoded); ok {
		return madeFinding(madeInScript), true
	}
	if _, f, ok := w.git.check(r, dir, w.env, 0, false, reading); ok {
		return f, true
	}
	// Read without its substitutions, `sh plugin/bin/sdlc-hook
	// "$(echo UserPromptExpansion)"` ran the launcher on no event at all.
	if f, ok := checkHandRunHook(r, w.text); ok {
		return f, true
	}
	return checkProtectedEnv(r, w.text)
}

func (w *programWalk) run(r ran, reading assignments) (Finding, bool) {
	words := r.words
	dir, unplaced := w.place(r.group)
	w.env.record(r)
	w.git.lost = unplaced
	if r.extra {
		return w.extraRun(r, dir, reading)
	}
	if len(words) == 0 {
		// An assignment alone: `V=AI_AGENT`, kept for a later `unset "$V"`.
		return checkProtectedEnv(r, w.text)
	}
	w.s.seen.tell(w.s, words)
	// In a string a shell runs later, a made subcommand is refused as any
	// made word there is: only on the line is it checkUnread's, by name.
	if r.script && madeSubcommand(words, r.marked, w.s.PowerShell) {
		return madeFinding(madeInScript), true
	}
	if f, ok := checkSdlcCommands(words, r.marked, r.piped, r.substituted, w.s); ok {
		return f, true
	}
	// After the rules above, so that what any of them refused keeps its name.
	if f, ok := checkHandRunHook(r, w.text); ok {
		return f, true
	}
	// Asked before the commit gate and answered after it, so that a commit
	// the gate refused before git was read this way keeps the rule it was
	// refused under.
	commit, gitFinding, refused := w.git.check(r, dir, w.env, 0, false, reading)
	// env -C runs the command where it says, as a cd in front of it
	// would. Read from where the shell was, `env -C <main checkout> git
	// commit` was a commit in this one.
	at, placed := ranIn(r, dir)
	// A directory of "" is the project. A GIT_DIR the line gives in words that
	// place it is judged where it lands, as --git-dir is: read as the project,
	// `GIT_DIR=.git git commit` in a subagent's own sandbox was refused while
	// `git --git-dir=.git commit` there was not (US-127, test review round 26).
	if w.gitDirSet {
		dir = ""
		if gitDir, ok := w.givenGitDir(r); ok {
			commit.words = withGitDir(commitWords(r, commit), gitDir)
		} else {
			at = ""
		}
	}
	if f, ok := w.git.commit(r, at, commit, placed && !unplaced, false); ok {
		return f, true
	}
	if refused {
		return gitFinding, true
	}
	// After the git rules, so that a commit `env -i` runs elsewhere keeps the
	// rule it was refused under before. A variable env or xargs sets for the
	// program, which parse does not read: `xargs --process-slot-var=SDLC_ENFORCE`.
	if f, ok := checkEnforcement(assignedNames(r.env)); ok {
		return f, true
	}
	if f, ok := checkProtectedEnv(r, w.text); ok {
		return f, true
	}
	w.follow(r.group, dir, unplaced, words)
	return Finding{}, false
}

// place is where the subshell a command runs in is, and whether that is
// lost: its own place where it has moved, and otherwise that of the nearest
// subshell around it that has one, which it then has too.
func (w *programWalk) place(group int) (dir string, unplaced bool) {
	dir, ok := w.dirs[group]
	unplaced = w.lost[group]
	for g := group; !ok; {
		g = w.subshells.parent[g]
		dir, ok = w.dirs[g]
		unplaced = w.lost[g]
	}
	w.dirs[group], w.lost[group] = dir, unplaced
	return dir, unplaced
}

// checkSdlcCommands applies the rules for what a command hands sdlc, each
// under its own name and in this order. cut is set for a command a word of
// which held a substitution, where a help flag is not believed.
func checkSdlcCommands(words, marked []string, piped, cut bool, s State) (Finding, bool) {
	if f, ok := checkAssign(words, marked, piped, cut, s.PowerShell); ok {
		return f, true
	}
	if f, ok := checkRecorder(words, s); ok {
		return f, true
	}
	for _, check := range personsChecks() {
		if f, ok := check(words); ok {
			return f, true
		}
	}
	if f, ok := checkStop(words, s); ok {
		return f, true
	}
	if f, ok := checkRefreeze(words, marked, cut, s); ok {
		return f, true
	}
	if f, ok := checkReviewer(words, marked, cut, s); ok {
		return f, true
	}
	// After the rules above, so that what a person keeps and a review that is
	// not the project manager's are refused under their own names; and the
	// subcommand that cannot be read last, so that one from the project
	// manager is refused as everything else it may not run is.
	return checkManagerAndLast(words, marked, piped, cut, s)
}

// checkManagerAndLast applies the project manager's rule and the two after
// it.
func checkManagerAndLast(words, marked []string, piped, cut bool, s State) (Finding, bool) {
	f, ok := checkManager(words, s, cut, func(args []string) bool { return !cut && asksForHelp(args) })
	if !ok {
		return checkLast(words, marked, piped, cut, s.PowerShell, s.undecoded)
	}
	// A command with a help flag that sdlc would not read as help alone was
	// let past this rule before, and some were then refused by one after it.
	// Those keep the name they were refused under.
	if _, before := checkManager(words, s, cut, namesHelp); !before {
		if later, ok := checkLast(words, marked, piped, cut, s.PowerShell, s.undecoded); ok {
			return later, true
		}
	}
	return f, true
}

// checkLast applies the two rules that come after the project manager's.
func checkLast(words, marked []string, piped, cut, powerShell, undecoded bool) (Finding, bool) {
	if f, ok := checkUnread(words, marked, piped, cut, powerShell, undecoded); ok {
		return f, true
	}
	return checkNestedSession(words)
}

// follow moves the subshell a command ran in to where the command leaves
// it. dir is where it was, "" where GIT_DIR names the repository, and
// unplaced whether that was lost.
func (w *programWalk) follow(group int, dir string, unplaced bool, words []string) {
	if next, ok := changedDir(dir, words); ok {
		// A glob can match this repository as well as any other:
		// `cd /work/proj* && git commit`.
		glob := strings.ContainsAny(next, "*?[")
		if glob {
			next = ""
		}
		// Lost as the other loop is lost, and further: a word the shell
		// expands can be anywhere even when what is left of it looks
		// placed (`cd a/$X/../..` cleans to the root), a relative `cd` is
		// where CDPATH says, and `pushd +1` turns a stack the words do not
		// show.
		w.dirs[group] = next
		w.lost[group] = next == "" || glob || !placedWords(words[1:]) ||
			(unplaced || w.cdPath) && !isAbsolute(next)
	} else if len(words) > 0 && (runsHere[base(words[0])] || words[0] == "" || !placedWords(words[:1])) {
		// A script run by this shell can move it anywhere, and so can a
		// command the shell has yet to expand: `source ./env.sh && git
		// commit`, and `eval "$CD"`, which is read as the command `$CD`.
		w.lost[group] = true
	}
}

// tooDeep refuses a command that nests substitutions further than they are
// read, because what runs past that point was not checked.
var tooDeep = Finding{
	Rule: "command-too-deep-to-read",
	Reason: "the command nests $( ) or backticks deeper than the rules read, so what runs " +
		"inside was not checked",
	Route: "write it as separate commands; nothing a person writes nests this deep",
}

// scriptsTooDeep refuses a line that nests the strings it hands a shell, or
// a builtin that runs one, past what the program walk reads
// (programScan.nests). It is a value of its own because tooDeep's reason
// names `$( )` and backticks, which `eval eval eval eval eval git commit -m
// x` does not hold.
var scriptsTooDeep = Finding{
	Rule: "command-too-deep-to-read",
	Reason: "the command hands a string to a shell, `eval`, `trap`, `emulate -c` or `mapfile -C` that " +
		"itself holds another such string, more than four deep, so what runs inside was not checked; a " +
		"shell or an `eval` inside four such strings is refused even where it is handed no string, as in " +
		"`eval eval eval eval bash x.sh`",
	Route: "write it as separate commands, and run the inner command on its own, not inside another " +
		"`eval` or `bash -c`",
}

// tooManyReadings refuses a command, or with line set a line, read more ways
// than the readers make (maxReadings), since what the readings past the cap
// run was not checked. first is the command's first word as written, after
// its assignments, which the reason quotes cut short: for `strace -J 1 true`
// it is strace, where the first reading's program is 1 (red team, round 6,
// C2).
func tooManyReadings(first string, line bool) Finding {
	n := strconv.Itoa(maxReadings)
	why := "an option its program does not know may or may not take the word after it, and zsh's `]]`, " +
		"`}` and `{`, and `coproc`, start another command, so past " + n + " other readings what it runs " +
		"was not checked"
	reason := "the command " + shown(shortened(first)) + " can be read too many ways, more than " + n +
		" other readings: " + why
	if line {
		reason = "the commands on this line, with the scripts they hand a shell, can be read too many ways, " +
			"more than " + n + " other readings between them, and " + shown(shortened(first)) + " took them past " +
			n + ": " + why
	}
	// The rule's name is API, so it stays, though a count is not a depth;
	// the route names what a person can change (human advocate, Gate 7).
	return Finding{
		Rule:   "command-too-deep-to-read",
		Reason: reason,
		Route: "remove the options sdlc does not know, or split the line into separate commands, in separate " +
			"calls where it holds many, so that no command and no line has more than " + n + " other readings",
	}
}

// setsGitDir matches an assignment to GIT_DIR: `GIT_DIR=`, `export GIT_DIR=`,
// or PowerShell's environment drive, as in `$env:GIT_DIR = ` and `Set-Item
// env:GIT_DIR`, `Env:\GIT_DIR`, and .NET's
// `[Environment]::SetEnvironmentVariable('GIT_DIR', ...)`. A mention is not
// one: a commit message that said "unset GIT_DIR", or `grep 'GIT_DIR'`, was a
// commit in the project wherever it was made.
// Compiled on first use, so that init does no work.
var setsGitDir = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`(?i)\bgit_dir=|env:[\\/]?git_dir\b|setenvironmentvariable\(\s*['"]git_dir['"]`)
})

// namesGitDirOnce reports whether text names GIT_DIR once, as written and with
// its quotes and backslashes taken out, other than in a bare `export GIT_DIR`,
// which hands on the value it has and gives it none. A loop, a nameref,
// `read`, `unset` or `printf -v` sets it again only by naming it: `export
// GIT_DIR=.git; for GIT_DIR in <main checkout>/.git; do git commit; done` sets
// it twice, and only the first is a setting the walk reads.
func namesGitDirOnce(text string) bool {
	once := func(s string) bool {
		s = strings.ToUpper(s)
		return strings.Count(s, "GIT_DIR")-len(exportsGitDir().FindAllStringIndex(s, -1)) == 1
	}
	return once(text) && once(unescaped.Replace(text))
}

// exportsGitDir matches a bare `export GIT_DIR`, in upper case.
var exportsGitDir = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`\bEXPORT\s+GIT_DIR(?:[\s;&|)]|$)`)
})

// onlyGitDir is the value GIT_DIR is given, where every setting of it the
// walk read gives the same one, in front of a program, for the commands
// after, or to a script handed to a shell, and that value places it.
func onlyGitDir(runs []ran, t *subshells) (string, bool) {
	var values []string
	note := func(assigns []string) {
		if v, ok := assigned(assigns, "GIT_DIR"); ok && !slices.Contains(values, v) {
			values = append(values, v)
		}
	}
	for _, r := range runs {
		note(r.sets)
		note(r.env)
	}
	for _, env := range t.env {
		note(env)
	}
	if len(values) != 1 || !placesGitDir(values[0]) {
		return "", false
	}
	return values[0], true
}

// placesGitDir reports whether a value of GIT_DIR names a directory the words
// show: not empty, not one the shell has yet to expand, and not one the hook
// could not work out.
func placesGitDir(v string) bool {
	c := clean(v)
	return c != "" && v != unknownValue && !strings.ContainsAny(c, "$`%") && !shellDirectory(c)
}

// givenGitDir is the repository GIT_DIR gives r, where the line gives it in
// words that place it: in front of r, which is the one r runs with whatever
// came before, or set once on the line and carried to r by the walk, as an
// export and a shell handed it are. Anything else leaves the commit read as
// the project's: one the shell has yet to expand; one set more than once,
// where a function or a string run later may set it again; PowerShell's,
// which the walk does not read as a setting; and git in a function or an
// alias called with it, which the walk reads where it is written and not
// where it runs, so that neither its place nor its GIT_DIR is known.
func (w *programWalk) givenGitDir(r ran) (string, bool) {
	if v, ok := assigned(r.env, "GIT_DIR"); ok {
		return v, placesGitDir(v)
	}
	v, here, ok := w.env.get(r, "GIT_DIR")
	return v, w.gitDirOnce && ok && here && v == w.onlyGitDir
}

// commitWords are the words the commit rules read for r: the reading's
// where it gave some, and r's own otherwise.
func commitWords(r ran, c gitCommit) []string {
	if c.words != nil {
		return c.words
	}
	return r.words
}

// withGitDir is git's words given the repository gitDir by --git-dir, as
// GIT_DIR gives it; one of their own wins, as it does in git.
func withGitDir(words []string, gitDir string) []string {
	if !isGit(words) || gitDirOf(words[1:]) != "" {
		return words
	}
	return append([]string{words[0], optGitDirEquals + gitDir}, words[1:]...)
}

// runsHere are the commands that run a script in the shell that calls them,
// where a `cd` inside it moves the command line around it.
var runsHere = map[string]bool{
	"source": true, ".": true, "eval": true, "iex": true, "invoke-expression": true,
}

// placedWords reports whether none of words is one the shell expands into a
// directory the words do not show: a variable, a substitution, a glob, a
// brace list, the directory stack, or an option of pushd and popd that turns
// it.
func placedWords(words []string) bool {
	for _, w := range words {
		if strings.ContainsAny(w, "$%`*?[{") || shellDirectory(clean(w)) ||
			strings.HasPrefix(w, "+") || len(w) > 1 && w[0] == '-' && w[1] >= '0' && w[1] <= '9' {
			return false
		}
	}
	return true
}

// setsSession matches an assignment to CLAUDE_CODE_SESSION_ID: `NAME=`, and
// PowerShell's `$env:NAME = `, `${env:NAME} = `, Set-Item, New-Item,
// Set-Content and Add-Content on `env:NAME`, and
// `[Environment]::SetEnvironmentVariable('NAME', ...)`, the spellings
// powerShellSets reads. `sdlc start` records the
// session it finds there as the one the story holds, so setting it hands the
// story to a session that does not exist. Unlike setsGitDir it is a refusal, so
// a read is not one: `echo $env:CLAUDE_CODE_SESSION_ID` is allowed.
var setsSession = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(
		`(?i)\bclaude_code_session_id=|\$env:claude_code_session_id\s*=|\$\{env:claude_code_session_id\}\s*=|` +
			`\b(set-item|new-item|set-content|add-content|si|ni|sc|ac)\s+(-path\s+)?env:[\\/]?claude_code_session_id\b|` +
			`setenvironmentvariable\(\s*['"]claude_code_session_id['"]`)
})

// mayName reports whether text could name the variable name, an upper-case
// one, where setsSession or setsGitDir could match: upper-casing folds each of
// the letters of these names as their (?i) does, `ſ` to S included. Asked
// first, because either pattern takes milliseconds over a long command, and
// almost none names either variable: over 60 KB of rm, setsSession took 8 ms
// of every call once it read Set-Content as well.
func mayName(text, name string) bool {
	return strings.Contains(strings.ToUpper(text), name)
}

// HumanDecisions reports a command that makes one of the decisions the loop
// keeps for a person: approving work handed over, lifting the freeze, or
// acknowledging the log. The caller asks it where no story is held, because
// `sdlc escalate` ends the iteration and the approval always comes after it --
// which is where nothing else was being enforced, so no approval was ever
// refused -- and reading the log is not part of any story. A command nested too
// deep to read is reported with them, since any of them could be inside it.
//
// Acknowledging the log is always reported. Approving and lifting the freeze
// are decisions on a story, and are reported when storyWaits says a story waits
// for one where the command runs: dir, the directory it has moved to from where
// it started, "." when it has not moved. One that runs after a move this cannot
// follow -- `cd "$OLDPWD"`, `cd ../$name`, `popd` -- is reported without asking,
// because it could be anywhere. A decision on a story that is let through does
// not end the reading: `sdlc approve A-1; sdlc ack --through HEAD` is still an
// acknowledgement.
//
// A command that only asks sdlc for help decides nothing, and is not reported:
// the command is read with each of those taken out, as Inspect reads it, and
// what is reported is what the command as written is reported for.
func humanDecisionsOnce(command string, powerShell bool, storyWaits func(dir string) bool, reading assignments) (Finding, bool) {
	if f, reported := humanDecisionsNamed(command, powerShell, storyWaits, reading); reported {
		return f, true
	}
	// A Claude Code session started from here that would expand a person's
	// slash command makes the decision as surely as the command would, in a
	// session that holds no story as in the one that does. Asked after the
	// decisions, so that each keeps the name it was reported under.
	seen := newInspection()
	read := func(command string, powerShell bool) []pair { return seen.readingsOf(command, powerShell, reading) }
	if f, ok := secondSession(command, powerShell, read, reading); ok {
		return f, true
	}
	if f, ok := tableChanged(false, command, powerShell, reading, read, func(value string) (Finding, bool) {
		return humanDecisionsOnce(value, powerShell, storyWaits, reading)
	}); ok {
		return f, true
	}
	return unclosedLine(command, powerShell, reading, read)
}

// humanDecisionsNamed is HumanDecisions without the reading of a second
// session, with the commands that only ask for help let go of.
func humanDecisionsNamed(command string, powerShell bool, storyWaits func(dir string) bool, reading assignments) (Finding, bool) {
	n := nameOnly(command, State{PowerShell: powerShell}, reading)
	if n.asked != command {
		if _, reported := humanDecisionsAs(n.asked, powerShell, storyWaits, reading); !reported {
			return Finding{}, false
		}
	}
	return humanDecisionsAs(command, powerShell, storyWaits, reading)
}

func humanDecisionsAs(command string, powerShell bool, storyWaits func(dir string) bool, reading assignments) (Finding, bool) {
	// Both readings, as Inspect asks them and in the same order. This is the
	// entry point the hook uses when no story is being worked on (hook.go:229),
	// so it is where an approval, an unfreeze or an ack is reported at all: a
	// decision one reading throws away as a document has to meet the other, or
	// the shape the four rows of
	// TestTheShapesOnlyTheReleasedReadingRefusesStayRefused hold for Inspect
	// stops being reported here.
	for _, r := range readings(command, powerShell, reading) {
		if f, ok := humanDecisionsOn(r.text, powerShell, r.undecoded, storyWaits, reading); ok {
			f.Via = r.via
			return f, true
		}
	}
	return Finding{}, false
}

func humanDecisionsOn(text string, powerShell, undecoded bool, storyWaits func(dir string) bool, reading assignments) (Finding, bool) {
	return humanDecisionsAt(text, powerShell, undecoded, storyWaits, reading, 0)
}

// humanDecisionsAt is humanDecisionsOn for a git alias's command line depth
// aliases deep, read as the line it hands the shell.
func humanDecisionsAt(text string, powerShell, undecoded bool, storyWaits func(dir string) bool, reading assignments, depth int) (Finding, bool) {
	runs, subshells := programsAt(text, powerShell, reading)
	if subshells.unread != nil {
		return *subshells.unread, true
	}
	// Where each subshell is, followed as checkPrograms follows it, and whether
	// a move there was one that cannot be read.
	places := map[int]decisionPlace{0: {dir: "."}}
	for _, r := range runs {
		// A script read again with its substitutions in place is asked
		// whether it runs the hook, as the program walk asks it, and then
		// whether sdlc's program word or subcommand is made there; the
		// person's own rules read the script once, so their names hold.
		if len(r.words) == 0 || r.extra {
			if f, ok := wordlessDecision(r, text, powerShell, undecoded); ok {
				return inSubscript(f, r), true
			}
			continue
		}
		here := placeIn(places, subshells.parent, r.group)
		if f, ok := humanDecisionBy(r, here, text, powerShell, undecoded, storyWaits); ok {
			return inSubscript(f, r), true
		}
		if next, ok := changedDir(here.dir, r.words); ok {
			places[r.group] = here.moved(r, next)
		}
	}
	if f, ok := renamedDecisions(runs, places, subshells, text, powerShell, undecoded, storyWaits); ok {
		return f, true
	}
	if f, ok := gitAliasDecisions(text, runs, subshells, powerShell, storyWaits, reading, depth); ok {
		return f, true
	}
	// AI_AGENT as text, last, as Inspect reads it beside setsSession: a
	// session that holds no story can still forge a recorded event.
	return protectedText(text, powerShell, reading)
}

// renamedDecisions asks the runs a line's renames splice, where each run
// stands.
func renamedDecisions(runs []ran, places map[int]decisionPlace, t *subshells, text string, powerShell, undecoded bool,
	storyWaits func(dir string) bool) (Finding, bool) {
	spliced, _ := renamedRuns(runs)
	for _, r := range spliced {
		if f, ok := humanDecisionBy(r, placeIn(places, t.parent, r.group), text, powerShell, undecoded, storyWaits); ok {
			return renamedFinding(f, r), true
		}
	}
	return Finding{}, false
}

// gitAliasDecisions asks the command lines the line's git aliases hand the
// shell, to the depth the git rules read aliases to.
func gitAliasDecisions(text string, runs []ran, t *subshells, powerShell bool, storyWaits func(dir string) bool,
	reading assignments, depth int) (Finding, bool) {
	if depth >= maxGitDepth {
		return Finding{}, false
	}
	lines, unreadAlias := gitAliasLines(text, runs, t, powerShell)
	for _, line := range lines {
		if f, ok := humanDecisionsAt(line, false, false, storyWaits, reading, depth+1); ok {
			return gitAliasFinding(f, strings.HasSuffix(line, " "+cutMark)), true
		}
	}
	if unreadAlias {
		// A value the shell makes is a made word in what sdlc may be handed.
		f := unread(false)
		f.Reason = "a git alias on this line has a value the shell makes when the command runs, so the hook cannot " +
			"read the command line git hands the shell, and it could be a command only a person runs"
		f.Route = "write the alias's value out, with no variable or substitution in it"
		return f, true
	}
	return Finding{}, false
}

// wordlessDecision asks a command with no words, or a script read again with
// its substitutions in place, the questions such a command can answer:
// whether it runs the hook, whether it takes AI_AGENT away, and for the script
// whether sdlc's program word or subcommand is made there.
func wordlessDecision(r ran, text string, powerShell, undecoded bool) (Finding, bool) {
	if f, ok := checkHandRunHook(r, text); ok {
		return f, true
	}
	if f, ok := checkProtectedEnv(r, text); ok || !r.extra {
		return f, ok
	}
	return checkUnread(r.words, r.marked, r.piped, r.substituted, powerShell, undecoded)
}

// placeIn is where the subshell group is, from the nearest one followed
// around it, which it then holds.
func placeIn(places map[int]decisionPlace, parent []int, group int) decisionPlace {
	here, ok := places[group]
	for g := group; !ok; {
		g = parent[g]
		here, ok = places[g]
	}
	places[group] = here
	return here
}

// decisionPlace is where a subshell is as humanDecisionsOn follows it, and
// whether a move there was one that cannot be read.
type decisionPlace struct {
	dir  string
	lost bool
}

// moved is where the command r, run from here, leaves a shell it moves to
// next.
func (here decisionPlace) moved(r ran, next string) decisionPlace {
	unread := r.substituted || next == "" || strings.ContainsAny(next, "$`%(){}*?[")
	return decisionPlace{dir: next, lost: unread || here.lost && !isAbsolute(next)}
}

// The person's own commands, bar the assignment, whose check takes more than
// the words: every list that asks whether a command is a person's is built
// from these, so that a new one cannot be left out of one of them. promote
// was, from personOnly, and the made-word spellings let it through.

// onAStoryChecks are the person's checks whose refusal in humanDecisionBy turns
// on whether a story waits for the person.
func onAStoryChecks() []func([]string) (Finding, bool) {
	return []func([]string) (Finding, bool){checkUnfreeze}
}

// anywhereChecks are the person's checks refused whatever the project holds:
// an approval, an acknowledgement, the repair of a landed story's map, a
// promote and a release act on stories that are not waiting, so asking whether
// one waits would let every one of them through. Approve joined them with
// `--ran`, which records the real run of a landed story where nothing waits
// (US-137 D-2).
func anywhereChecks() []func([]string) (Finding, bool) {
	return []func([]string) (Finding, bool){checkApprove, checkAck, checkRemap, checkPromote, checkRelease}
}

// personsChecks is every one of the person's checks, in the order
// checkSdlcCommands asks them.
func personsChecks() []func([]string) (Finding, bool) {
	return append(onAStoryChecks(), anywhereChecks()...)
}

// humanDecisionBy refuses one command, run from here, that makes a decision
// a person keeps, or that takes AI_AGENT away. text is the reading. It asks
// the program rules below and no path rule: HumanDecisions is asked where no
// story is held, and a path rule there would refuse what no story protects.
func humanDecisionBy(r ran, here decisionPlace, text string, powerShell, undecoded bool, storyWaits func(dir string) bool) (Finding, bool) {
	// An assignment is refused whatever the project holds, as an
	// acknowledgement is: a person can assign to a story at any point after
	// it is started, so whether one waits is never asked.
	if f, ok := checkAssign(r.words, r.marked, r.piped, r.substituted, powerShell); ok {
		return f, true
	}
	for _, check := range anywhereChecks() {
		if f, ok := check(r.words); ok {
			return f, true
		}
	}
	var f Finding
	onAStory := false
	for _, check := range onAStoryChecks() {
		if f, onAStory = check(r.words); onAStory {
			break
		}
	}
	// Where env -C sends it, as a cd in front of it would.
	at := here
	if r.chdir != "" {
		next, _ := changedDir(here.dir, []string{"cd", "--", r.chdir})
		at = here.moved(r, next)
	}
	if onAStory && (at.lost || storyWaits(at.dir)) {
		return f, true
	}
	// After the decision above, so that an approval or an unfreeze handed
	// to sdlc on standard input keeps the name of its own rule.
	if f, ok := checkUnread(r.words, r.marked, r.piped, r.substituted, powerShell, undecoded); ok {
		return f, true
	}
	// Last but one, so that `echo UserPromptExpansion | xargs sdlc hook`
	// keeps the rule it was refused under before. Whatever the project holds,
	// as an acknowledgement is: a forged payload can name any of a person's
	// commands.
	if f, ok := checkHandRunHook(r, text); ok {
		return f, true
	}
	// Whatever the project holds too: a session that holds no story can run
	// the hook on a payload that names the one that does, and the six names
	// agentenv.go protects are what keep a person's typed command on the
	// slash route theirs.
	return checkProtectedEnv(r, text)
}

// Places is every path-shaped word a command names, each once, in the order
// they first appear: where the command may act, for a caller that has yet to
// find which project that is in.
func Places(command string, powerShell bool) []string {
	if powerShell {
		// Not withoutEscapes, on purpose: here a place a shell would not read is
		// harmless and a missed one is not, and taking an escaped quote off would
		// glue two words into a path that is neither.
		command = strings.ReplaceAll(command, "`", "")
	}
	seen := map[string]bool{}
	var out []string
	for _, word := range wordsIn(command) {
		if !seen[word] {
			seen[word] = true
			out = append(out, word)
		}
	}
	return out
}

// assignedNames are the names of assignments, NAME=value.
func assignedNames(assigns []string) []string {
	names := make([]string, 0, len(assigns))
	for _, a := range assigns {
		name, _, _ := strings.Cut(a, "=")
		if read, ok := readAssignment(a); ok {
			name = read.name
		}
		names = append(names, name)
	}
	return names
}

// checkEnforcement stops a session turning the loop off from the inside. The
// switch exists for the person who started the session, and a switch an
// assistant can reach is not a control.
func checkEnforcement(assigns []string) (Finding, bool) {
	for _, name := range assigns {
		// Folded, as the readers in agentenv.go compare them.
		if protectedNames.namesProtected(name) {
			return refusedFor(func(set protectedSet) bool { return set.namesProtected(name) }), true
		}
		switch name {
		case "SDLC_ENFORCE", "SDLC_BIN", "CLAUDE_PROJECT_DIR", "CLAUDE_CODE_SESSION_ID":
			return Finding{
				Rule: "enforcement-stays-on",
				Reason: name + " decides whether the loop is enforced at all, and it is " +
					"set by the person who started the session, not from inside it",
				Route: "if a rule is wrong, say which one and why, and stop",
			}, true
		}
	}
	return Finding{}, false
}

// checkNestedSession keeps the story in the session working it.
//
// A story holds only the Claude Code session that took it, and a session
// started from its shell has an id of its own, so `claude -p "..."` run from
// inside was a session no rule here held: it could lift the freeze, commit, or
// end the iteration.
func checkNestedSession(words []string) (Finding, bool) {
	if !startsClaudeCode(words) {
		return Finding{}, false
	}
	return Finding{
		Rule: "story-stays-in-its-session",
		Reason: "a Claude Code session started from here is a session of its own, and the story " +
			"holds only the session working it, so nothing here would hold what that one did",
		Route: "hand the work to this session's agents; a person who wants another session " +
			"opens one in their own terminal",
	}, true
}

// runsClaude reports whether a package runner's arguments run Claude Code: the
// first that is not a flag names its package, or its `claude` program.
func runsClaude(args []string) bool {
	for _, w := range args {
		if strings.HasPrefix(w, "-") {
			continue
		}
		return base(w) == "claude" || strings.Contains(pathrules.Fold(w), "@anthropic-ai/claude-code")
	}
	return false
}

// checkUnfreeze keeps lifting the freeze a person's decision.
//
// The runbook asked agents not to, and nothing else stood in the way: an agent
// with a shell could lift the freeze on the tests it was failing, which is the
// shortcut the freeze exists to take away. A person runs it in their own
// terminal, where this hook is not asked.
func checkUnfreeze(words []string) (Finding, bool) {
	if !runsSubcommand(words, "unfreeze") {
		return Finding{}, false
	}
	return Finding{
		Rule: "unfreeze-is-a-human-decision",
		Reason: "lifting the test freeze is the move an agent would make to reach green, " +
			"so it is not one an agent makes",
		Route: "say which frozen test is wrong and which acceptance criterion it gets " +
			"wrong, and stop there; the person running the session lifts the freeze with " +
			"`/sdlc:unfreeze`, or `!sdlc unfreeze --reason \"...\"` at the prompt in Claude Desktop, or " +
			"`sdlc unfreeze --reason \"...\"` in their own terminal",
	}, true
}

// checkRefreeze keeps a correction of the frozen tests out of the
// implementer's hands (US-132 D-13). refreeze runs the corrected tests at the
// commit the story was cut from, so an implementer that could run it would
// pick the moment, and the environment, of the run that judges the tests its
// code is measured against. It reads the parsed words, as checkUnfreeze does:
// a subcommand quoted apart is still refreeze, and a grep for the word runs
// no sdlc. Behind a program word the shell makes, refreeze is read as
// personOnly reads a person's command there, since such a word may be sdlc.
func checkRefreeze(words, marked []string, cut bool, s State) (Finding, bool) {
	if s.Agent != "implementer" {
		return Finding{}, false
	}
	lined, marks := linedUp(words, marked)
	m, _ := readMadeProgram(lined, marks, sdlcUses(lined), cut, s.PowerShell, s.undecoded)
	if first, _, _ := nextWord(m.args); first != "refreeze" && !runsSubcommand(words, "refreeze") {
		return Finding{}, false
	}
	return Finding{
		Rule: "implementer-does-not-refreeze",
		Reason: "a correction of the frozen tests is the test author's, judged by the test reviewer and by the " +
			"checks sdlc refreeze makes, and the agent whose code the tests measure takes no part in it",
		Route: "make the code pass the frozen tests; if one is wrong, say which test and which acceptance " +
			"criterion it gets wrong, and stop: the runbook has a fresh test author correct it, and " +
			"sdlc refreeze is run outside the implementer",
	}, true
}

// checkStop keeps ending a story part-way a person's decision.
//
// Every rule here holds only while a story is being worked on, so ending the
// iteration was the way round all of them at once. Refusals and the Stop hook
// kept naming it as the way out, and an agent that took it could commit work no
// gate had passed. Ending a story whose gates have all passed is the runbook's
// last step, and is not refused.
func checkStop(words []string, s State) (Finding, bool) {
	if !runsSubcommand(words, "stop") || s.storyFinished() {
		return Finding{}, false
	}
	return Finding{
		Rule: "stop-is-a-human-decision",
		Reason: "ending the iteration before the story's gates have passed turns every rule " +
			"here off, so it is not a step an agent takes",
		Route: "work the next gate -- `sdlc status` shows which; if the story cannot go on, " +
			"hand it to a person with `sdlc escalate <type> --message \"...\"` and stop; the " +
			"person running the session ends the iteration with `sdlc stop` in their own terminal, or with " +
			"`!sdlc stop` at the prompt in Claude Desktop",
	}, true
}

// checkApprove keeps a decision that was handed to a person with that person.
//
// `sdlc escalate` stops the loop to ask somebody a question, and an approval is
// their answer. An agent that could run it would be answering its own question
// -- approving its own work -- which is the one thing the escalation was for.
func checkApprove(words []string) (Finding, bool) {
	if !runsSubcommand(words, "approve") {
		return Finding{}, false
	}
	return Finding{
		Rule: "approval-is-a-human-decision",
		Reason: "an approval is a person's answer to a question the loop stopped to ask them, or their word that " +
			"they ran a landed story for real, and an agent that gave either would be vouching for its own work",
		Route: "say what the person must decide or run, and stop; the person runs `/sdlc:approve <ID>`, or " +
			"`sdlc approve <ID>` in their own terminal, with `--ran \"...\"` for a landed story's real run; where " +
			"the story you are working has a question for them not yet handed over, hand it over first with " +
			"`sdlc escalate <type> --message \"...\"`",
	}, true
}

// checkRelease keeps moving a story between checkouts with a person. An agent
// that could release a story could take another checkout's story from under
// it, or let go of the one it is held to and so of every rule holding it.
func checkRelease(words []string) (Finding, bool) {
	if !runsSubcommand(words, "release") {
		return Finding{}, false
	}
	return Finding{
		Rule: "release-is-a-human-decision",
		Reason: "releasing a story takes it from the checkout holding it, and an agent that did it " +
			"could take a story another checkout is working, or let go of the one it is held to",
		Route: "say which checkout holds the story and stop; a person runs " +
			"`/sdlc:release <ID> --reason \"...\"`, or `!sdlc release <ID> --reason \"...\"` at the prompt in " +
			"Claude Desktop, or `sdlc release <ID> --reason \"...\"` in their own terminal, if it is to move",
	}, true
}

// checkAck keeps acknowledging the log with the person who read it.
//
// `sdlc log` starts after the commit acknowledged, so moving it forward takes
// every story before it off the list somebody reads. An agent that could run
// it would be deciding which stories nobody needs to look at -- the ones it
// worked on among them.
func checkAck(words []string) (Finding, bool) {
	if !runsSubcommand(words, "ack") {
		return Finding{}, false
	}
	return Finding{
		Rule: "acknowledgement-is-a-human-decision",
		Reason: "acknowledging says a person has read what landed on trunk, and an agent that " +
			"gave it would be deciding which stories nobody needs to look at",
		Route: "say what `sdlc log` lists and stop; the person reads it and runs " +
			"`/sdlc:ack`, or `sdlc ack --through <commit>` in their own terminal",
	}, true
}

// runsRemap reports a command that runs `sdlc remap`, whatever follows the
// word. The rule and the help reading both ask this and nothing narrower, so
// that the two cannot disagree about a spelling.
func runsRemap(words []string) bool { return runsSubcommand(words, "remap") }

// checkRemap keeps the repair of a landed story's CODEMAP.md a person's.
//
// The repair commits text no reviewer read to trunk, and its two flags choose
// between a story's section and what trunk holds, or throw the story's change
// away. It keys on the subcommand alone: no flag, story id or state of the
// project makes it a session's, and a request for its help is refused with
// it, since nothing holds that spelling to doing nothing.
func checkRemap(words []string) (Finding, bool) {
	if !runsRemap(words) {
		return Finding{}, false
	}
	return Finding{
		Rule: "remap-is-a-human-decision",
		Reason: "putting a landed story's change into trunk's CODEMAP.md, over what trunk holds or not at all, " +
			"is a choice between two texts that nobody reviewed, and an agent that made it would be " +
			"deciding what trunk's map says",
		Route: "say what the stop or `sdlc status` printed and stop; the person runs `/sdlc:remap <story>`, or " +
			"`!sdlc remap <story>` at the prompt in Claude Desktop, or `sdlc remap <story>` in their own terminal. " +
			"To read what it does, run `sdlc help remap`",
	}, true
}

// checkPromote keeps raising a done story's maturity a person's (US-070 E-1).
// It raises the bar the story is held to and sends it back to the backlog, a
// product decision, and keys on the subcommand alone, as checkRemap does.
func checkPromote(words []string) (Finding, bool) {
	if !runsSubcommand(words, "promote") {
		return Finding{}, false
	}
	return Finding{
		Rule: "promote-is-a-human-decision",
		Reason: "raising a done story's maturity decides how hard it is tested and reviewed from then on, " +
			"and sends it back to the backlog: that is a person's decision about the product, not a session's",
		Route: "say which story you would raise, to which maturity, and why, and stop; the person runs " +
			"`/sdlc:promote <story> <maturity>`, or `!sdlc promote <story> <maturity>` at the prompt in Claude Desktop, " +
			"or `sdlc promote <story> <maturity>` in their own terminal. To read what it does, run `sdlc help promote`",
	}, true
}

// checkReviewer keeps a review the reviewer's own.
//
// The words are read on their marks, from sdlc to the gate and role pair: a
// word the shell makes there could hand sdlc another reviewer's gate and role
// than the words show, so it is refused to every agent, the reviewer it may
// name among them. Read on the words alone, `code-reviewer-$N`, `"$ROLE"` and
// a made value between the gate and the role passed as the agent's own.
//
// Every reviewer records its own verdict with `sdlc review add`, and nothing
// asked who was running it: the implementer could record the code reviewer's
// approval of its own work, and the gate passed on it. A person recording one
// in their own terminal is not asked. An instance's review is its role's to
// record, since the one agent of the role runs as each instance; the role of the
// name is what is compared, so an agent whose own name reads like an instance's
// is no reviewer.
func checkReviewer(words, marked []string, cut bool, s State) (Finding, bool) {
	words, marks := linedUp(words, marked)
	if f, ok := checkMadeProgram(words, marks, cut, s.PowerShell, s.undecoded); ok {
		return f, true
	}
	role := ""
	for _, u := range sdlcUses(words) {
		if u.way != ranSdlc {
			continue
		}
		read, f, refused := reviewUse(words, marks, len(words)-len(u.args), cut, s.PowerShell)
		if refused {
			return f, true
		}
		if role == "" {
			role = read
		}
	}
	// The released reading, which finds sdlc behind a program it does not
	// know as well, still answers where the closed reading found no pair.
	if role == "" {
		role, _ = reviewRole(words)
	}
	if role == "" || model.BaseRole(role) == s.Agent {
		return Finding{}, false
	}
	who := "the main conversation"
	if s.Agent != "" {
		who = s.Agent
	}
	return Finding{
		Rule: "review-is-recorded-by-its-reviewer",
		Reason: who + " is recording a review as " + role + ", and a review is only worth " +
			"having from the reviewer it names",
		Route: "delegate to sdlc:" + model.BaseRole(role) + ", which reads the work and records its own verdict " +
			"with `sdlc review add`",
	}, true
}

// reviewRole is the reviewer a `sdlc review add GATE ROLE VERDICT` command
// records a review for, if this is one. The gate and the role are found as a
// pair the loop knows, rather than by position, so a note given before them
// cannot move the role somewhere else.
func reviewRole(words []string) (string, bool) {
	args, ok := sdlcArgs(words)
	if !ok || subcommand(args) != "review" || !hasWord(args, "add") {
		return "", false
	}
	var positional []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			if ValueFlags[args[i]] {
				i++
			}
			continue
		}
		positional = append(positional, args[i])
	}
	for i := 0; i+1 < len(positional); i++ {
		if r, ok := model.FindReviewer(model.Gate(positional[i]), positional[i+1]); ok {
			return r.Role, true
		}
	}
	return "", false
}

// runsSubcommand reports whether a command -- one from programsAt -- runs sdlc
// with this subcommand, under any reading of its flags (subcommands).
func runsSubcommand(words []string, sub string) bool {
	args, ok := sdlcArgs(words)
	return ok && slices.Contains(subcommands(args), sub)
}

// flagReadBothWays is a flag that came to take a value after the rules that read
// sdlc's subcommand were written: the staffing commands', and the counts and
// the findings on `sdlc review add`. With the flag taken out the words are read
// as they were before there was one, so the word after it is read as the
// subcommand as well as the flag's value: read only as the value, a command only
// a person runs that was refused there stopped being refused. The flags of
// `sdlc decide` are read both ways for the same reason (US-131 T-8), so an
// option or a choice worded as a person's command is refused with it, and so is
// the --role of `sdlc finding list` (US-159), and the --agent and --at of `sdlc
// sandbox` (US-127).
func flagReadBothWays(word string) bool {
	switch word {
	case "--model", "--effort", "--important", "--nits", "--finding", "--needs-test-change",
		"--question", "--option", "--chosen", "--by", "--role", "--agent", "--at":
		return true
	}
	return false
}

// ValueFlags are the flags of sdlc that take the next word as their value. The
// command's own tests hold this to the flags it has. The help reader and
// named.go go by it too, to tell a flag's value from a flag.
var ValueFlags = map[string]bool{
	"--file": true, "--gate": true, "--message": true, "--note": true,
	"--reason": true, "--reject": true, "--since": true, "--story": true, "--through": true,
	"--usd": true, "--model": true, "--effort": true,
	"--important": true, "--nits": true, "--finding": true, "--needs-test-change": true,
	"--question": true, "--option": true, "--chosen": true, "--by": true, "--role": true,
	"--ran": true, "--real-run": true, "--agent": true, "--at": true,
}

// checkCommit puts the commit gate in front of the commit, for a commit in this
// repository: dir is where the command runs, and a commit made in another
// repository -- by `cd`, `git -C`, or a session opened elsewhere -- is not this
// story's to hold back.
//
// placed is whether the words put the command in dir rather than a guess did.
// A commit is written down only when they and its own -C and --git-dir place it
// in the project's own repository: the refusal takes the project as its guess,
// and the recorder taking the same guess wrote down this project's HEAD for a
// commit made in another repository, and a person's next commit here was
// recorded as the story's on that observation.
func checkCommit(words []string, dir string, placed bool, s State, away bool) (Finding, bool) {
	if !isGit(words) {
		return Finding{}, false
	}
	sub, _, _, alias := gitCall(words[1:])
	if !makesACommit(words, sub) {
		return Finding{}, false
	}
	ready, why := s.commitReadiness()
	// Once the gates have passed, a rebase is the branch rule's to judge, and
	// its freshness is not asked: the landing checks the change it makes.
	if ready && sub == "rebase" {
		return Finding{}, false
	}
	if f, ok := commitElsewhere(words, dir, s, away); ok {
		return f, true
	}
	if !inThisRepository(words, dir, s) {
		return Finding{}, false
	}
	// The gates having passed is not the same as the commit being the work
	// that passed them: code edited after the code review went through here
	// and was committed, and only `sdlc gate commit pass` noticed, afterwards.
	if ready && s.Fresh != nil {
		ready, why = s.Fresh()
	}
	if ready {
		// Only a commit this rule allows: the recorder writes down a head only
		// once the whole command has been allowed, and a refused one never
		// happened.
		if s.Commits != nil && placed && ownRepository(words, dir, s) && commitsNow(words[1:], sub, alias) {
			s.Commits()
		}
		return Finding{}, false
	}
	return Finding{
		Rule:   "commit-gate",
		Reason: "this story has not been through the gates that come before committing: " + why,
		// Not `sdlc stop`: ending the iteration turns this rule off, so naming
		// it here told the agent the way round a gate a person was waiting on.
		Route: "finish the gates -- `sdlc status` shows where this story stands; " +
			"committing without them is for the person running the session to decide",
	}, true
}

// pathQuestion is one command of a segment as the path rules ask about it:
// the whole command it is part of and the segment it is, as spelled; the
// expression of the find it runs, as the reader read it; the program and
// its redirects; and where it runs, with whether that is somewhere the
// words do not place.
type pathQuestion struct {
	line, segment string
	exp           *findExpression
	run           invocation
	redirects     []string
	dir           string
	lost          bool
	// from is where a lost walk is, spelt from ~; see pathWalk.
	from string
	// certain is whether the command is one the hook reads whole and the
	// plain reader read all of it as it was read here: the same segments, with
	// the same words sent to the same places, and this one from the same
	// directory. Only then is a word of it placed outside the repository. The
	// two readers split a command differently at a separator inside quotes,
	// and with the directory taken from this one, `echo 'a && cd /elsewhere'
	// && rm -f a_test.go` was read as a removal from /elsewhere, and let go.
	certain bool
	s       State
	m       *memo
	// reached are the frozen tests a find's names or operators pick.
	reached []string
}

// findChanges reports whether the words run a find that deletes what it
// finds or runs anything but a reader on it.
func findChanges(words []string) bool {
	return len(words) > 0 && base(words[0]) == "find" && (hasWord(words[1:], findDelete) || runsAWriter(words[1:]))
}

// checkLoopState stops the shell being the way around every other rule.
func checkLoopState(q pathQuestion, reading assignments) (Finding, bool) {
	segment, run := q.segment, q.run
	if q.findsOutside() {
		// find does not leave where it starts: only where its output is sent
		// is left to ask about.
		return q.namesLoopFiles(q.kept(q.redirects, false, eachWord), nil)
	}
	candidates := append([]string{}, q.redirects...)
	candidates = q.addWritten(candidates)
	// What a glob fills in from the disk, where the hook has read it.
	listed, _ := q.listedNames()
	candidates = append(candidates, listed...)
	if runsInlineCode(run.words, segment) {
		// The file a program opens is inside a string, as it is for the
		// freeze below.
		candidates = append(candidates, q.programWords()...)
	}
	// A word placed outside the repository names none of the loop's files: from
	// a directory outside it, `.sdlc/state/active` is that directory's.
	candidates = q.kept(candidates, false, byLanding)
	// What a find's expression picks once its operators are read, kept apart
	// from what the flat reading finds so that the refusal can say so.
	found, picked := q.loopFilesFound()
	candidates = append(candidates, found...)
	// What a command takes away is gone as much as what it writes: `git clean
	// -fdx .sdlc` writes nothing, and empties the loop's record.
	candidates = append(candidates, q.kept(takenAway(run.words), false, eachWord)...)
	if f, ok := q.takesTheRecord(); ok {
		return f, true
	}
	if f, ok := q.takesAnotherCheckout(); ok {
		return f, true
	}
	if f, ok := q.namesLoopFiles(optionsLast(candidates), picked); ok {
		return f, true
	}
	// A glob given to find that cannot be read could pick any of the loop's own
	// files, from a directory that can come to them; and so could an expression
	// the reader cannot follow at all.
	return q.unreadFind(ruleLoopState, nil, func(string) string { return "the loop's own files" }, reading)
}

// optionsLast is words with the options, those that start with `-` before a
// `--`, moved after the rest, each kept: an option word can still spell a
// file. Asked in the order given, the option of `cd .sdlc/stories && rm -rf
// x` was the first name there, any of which is a story's record, and the
// refusal named .sdlc/stories/-rf, not x (US-035, SDET, unfreeze #12); and
// with the files after `--` moved too, `rm -rf -- -x` named the f that -rf
// spells as a short option's value (US-035, verifier round 12).
func optionsLast(words []string) []string {
	out := make([]string, 0, len(words))
	for _, i := range optionsLastOrder(words) {
		out = append(out, words[i])
	}
	return out
}

// optionsLastOrder is optionsLast as the index of each word, so that a caller
// can pass over some of them where they stand: taken out first, a `--` among
// them would no longer end the options of the words after it.
func optionsLastOrder(words []string) []int {
	out := make([]int, 0, len(words))
	var options []int
	ended := false
	for i, w := range words {
		switch {
		case ended || !strings.HasPrefix(w, "-"):
			out = append(out, i)
		default:
			ended = w == "--"
			options = append(options, i)
		}
	}
	return append(out, options...)
}

// addWritten adds to candidates what a command that changes files is given
// to write, and for one fed on standard input every word of the line.
func (q pathQuestion) addWritten(candidates []string) []string {
	run := q.run
	if !changesFiles(run.words) {
		return candidates
	}
	q.noteMade()
	for _, w := range q.written() {
		// A whole directory given to an interpreter is a setting of the
		// program it runs, as in `python3 -m pytest --ignore .sdlc`, not a
		// file for it to write.
		if !interpreters[base(run.words[0])] || !bareDirectory(w) {
			candidates = append(candidates, w)
		}
	}
	if run.piped && q.m.first("loop state on a piped line", q.dir) {
		// `echo .sdlc/state/tests.lock | xargs rm` names the file in
		// another segment altogether. The line is read once from each
		// directory: every word of it was spelled again for each `xargs`
		// in it, and a hundred of them took most of a 60 KB command's time.
		candidates = append(candidates, q.m.handedWords(q.line)...)
	}
	return candidates
}

// programWords are the words of the whole line a program written on it is
// read for: what it opens is in its text as written, and where the line can
// feed it on standard input, through a pipe or a `<` anywhere on it, what it
// reads there is a word of the line as the shell hands it over. Read in its
// text alone, `echo .sd"lc"/state/active | python3 -c 'import os;
// os.remove(input())'` took the loop's record away. The whole line and not the
// segment, which ends at the `;` inside the program: `python3 -c 'import os;
// os.remove(input())' <<< .sd"lc"/state/active` is a segment with no `<`.
func (q pathQuestion) programWords() []string {
	if q.m.fedOn(q.line) {
		return q.m.handedWords(q.line)
	}
	return q.m.words(q.line)
}

// fedOn reports whether a line holds a pipe or a `<`, worked out once for the
// line.
func (m *memo) fedOn(line string) bool {
	if m.feeds == 0 {
		m.feeds = -1
		if strings.ContainsAny(line, "|<") {
			m.feeds = 1
		}
	}
	return m.feeds > 0
}

// loopFilesFound is the loop's own files and the protected paths a find that
// changes files picks: found by the flat reading of its names, and picked by
// its expression once the operators are read.
func (q pathQuestion) loopFilesFound() (found, picked []string) {
	run, s, exp := q.run, q.s, q.exp
	if !findChanges(run.words) {
		return nil, nil
	}
	// What find picks by a name, from a directory that can come to the
	// project's own files.
	roots, names, patterns := findArguments(run.words[1:])
	var from []string
	for _, r := range roots {
		if reaches(r, q.dir, s, q.m) {
			from = append(from, r)
		}
	}
	if len(from) > 0 && len(names)+len(patterns) > 0 {
		shapes := append(protectedShapes(s.Backlog, s.ReviewPolicy), stateFiles...)
		found = foundBy(from, names, patterns, shapes)
	}
	// Beside the flat reading, the shapes the expression picks once its
	// operators are read: a negated or alternated test leaves in files its
	// name does not say. Asked only of an expression the reader followed
	// that holds an operator, and only from a root that reaches the project.
	if exp.followed && exp.operated && len(from) > 0 {
		picked = exp.pickedShapes(from, append(protectedShapes(s.Backlog, s.ReviewPolicy), stateFiles...))
	}
	return found, picked
}

// takesTheRecord refuses a command that takes the loop's record away with
// the directory or the work tree that holds it.
func (q pathQuestion) takesTheRecord() (Finding, bool) {
	run := q.run
	// Taking the project's own directory away, or throwing away what its work
	// tree holds that is not committed, takes the loop's record with it.
	for _, w := range takenAway(run.words) {
		if path.Join(q.dir, clean(w)) == "." && !q.lost {
			return recordFinding(loopStateDir), true
		}
	}
	if discardsTheWorkTree(run.words) && (inThisRepository(run.words, q.dir, q.s) ||
		inAnotherCheckout(run.words, q.dir, q.s, q.m, gitVariables(q.segment, run, q.dir, q.s.PowerShell)...)) {
		return recordFinding(loopStateDir), true
	}
	return Finding{}, false
}

// takesAnotherCheckout refuses a command that takes another checkout away.
func (q pathQuestion) takesAnotherCheckout() (Finding, bool) {
	// Another checkout taken away takes its loop state with it.
	for _, w := range q.m.spell(q.s, q.dir, takenAway(q.run.words)) {
		for _, l := range q.m.shared(q.s, w) {
			if l.Rel == "." {
				return Finding{
					Rule: ruleLoopState,
					Reason: clean(w) + " is another checkout of this repository, and taking it away takes " +
						"its loop state and its uncommitted work with it",
					Route: "leave the other checkouts to the people and sessions working in them; " +
						"removing one is for a person to do, in their own terminal",
				}, true
			}
		}
	}
	return Finding{}, false
}

// namesLoopFiles refuses the first of the candidates, or of what a find's
// operators picked, that names one of the loop's own files or a protected
// path.
func (q pathQuestion) namesLoopFiles(candidates, picked []string) (Finding, bool) {
	s, m := q.s, q.m
	shapes := func() []string { return protectedShapes(s.Backlog, s.ReviewPolicy) }
	spelled := withGlobs(m.spell(s, q.dir, candidates), shapes)
	// The flat reading's candidates first, so that a command it refuses is
	// refused in the same words as ever; then what the operators leave in.
	flat := len(spelled)
	spelled = append(spelled, withGlobs(m.spell(s, q.dir, picked), shapes)...)
	for i, c := range spelled {
		if !m.first("loop state", c) {
			continue
		}
		if f, ok := loopFileFinding(c, s, m); ok {
			return leftIn(q.madeReason(m.byGlobRoute(f, c), c), i >= flat), true
		}
	}
	return Finding{}, false
}

// loopFileFinding is the refusal of a word that names one of the loop's own
// files or a protected path, in this checkout or another.
func loopFileFinding(c string, s State, m *memo) (Finding, bool) {
	if f, ok := sharedState(c, s, m); ok {
		return f, true
	}
	if m.outside(s, c) {
		return Finding{}, false
	}
	// An option's value given after `=`, a path outside the project, is
	// placed as that path, through the landings any other word gets: read as
	// a name in the project, `git --work-tree=<own sandbox> checkout -f -- .`
	// held a `.git` and was refused in the sandbox it works in, while
	// `--work-tree=<main>/.git/x` lands in the main repository's .git.
	if name, value, ok := strings.Cut(c, "="); ok && s.Shared != nil && !strings.Contains(name, "/") &&
		isAbsolute(clean(value)) && m.resolve(s, clean(value)) == "" {
		return loopFileFinding(value, s, m)
	}
	if hit, ok := protectedPath(c, s.Backlog, s.ReviewPolicy); ok {
		f := Finding{
			Rule: "protected-path-through-the-tool",
			Reason: hit + " is protected while a story is being worked on, and a shell " +
				"command is the one way around the rule that protects it" + heldEverywhere(hit),
			Route: protectedRoute(hit, s),
		}
		// A name held only because the disk may fold its case says so
		// (pathrules.CaseClause). The route is CLAUDE.md's, which the file
		// tools hold it to.
		f.Reason += pathrules.CaseClause(bounded(strings.TrimPrefix(clean(c), "./")), hit)
		return f, true
	}
	hit, ok := loopState(c)
	if !ok {
		return Finding{}, false
	}
	if hit == loopConfigFile {
		return Finding{
			Rule: ruleLoopState,
			Reason: hit + " is the loop's configuration, and a shell command is the one " +
				"way around every rule that protects it",
			Route: "configuration is changed by hand, by the person running the session, " +
				"outside a running iteration; say which setting is wrong and stop",
		}, true
	}
	return storyFileFinding(hit, c), true
}

// unreadFind refuses, under rule, a find that changes files and that the
// hook cannot read: one given a glob it cannot read, and then one whose
// expression the reader could not follow, from the first root that could
// come to what the rule protects. frozen is the frozen tests, or nil for the
// loop's own files alone, and what names what is protected, given the test
// the root holds.
func (q pathQuestion) unreadFind(rule string, frozen []string, what func(test string) string, reading assignments) (Finding, bool) {
	run := q.run
	if len(run.words) == 0 || base(run.words[0]) != "find" || !changesFiles(run.words) {
		return Finding{}, false
	}
	if glob, cause, ok := unreadGlob(q.segment, run.words, reading); ok {
		if r, test, ok := q.rootThatCouldHold(frozen); ok {
			return unreadFinding(rule, glob, r, cause, what(test), placedRoot(r, q.dir, q.lost, q.s, q.m)), true
		}
	}
	if !q.exp.followed {
		if r, test, ok := q.rootThatCouldHold(frozen); ok {
			return unfollowedFinding(rule, *q.exp, r, what(test), placedRoot(r, q.dir, q.lost, q.s, q.m)), true
		}
	}
	return Finding{}, false
}

// rootThatCouldHold is the first of the find's roots from which it could
// come to what the rule protects, and the frozen test it holds where it
// holds one.
func (q pathQuestion) rootThatCouldHold(frozen []string) (root, test string, ok bool) {
	roots, _ := findRoots(q.run.words[1:])
	for _, r := range roots {
		if test, ok := couldHold(r, q.dir, q.lost, frozen, q.s, q.m); ok {
			return r, test, true
		}
	}
	return "", "", false
}

// sharedState is checkLoopState for a word landing in another checkout of the
// repository. Another checkout's backlog, records, configuration and git
// directory are protected as the project's are: a session held in one
// checkout wrote the main checkout's records, where the story's evidence is,
// by naming them in full, and every rule stopped at its own checkout's edge.
func sharedState(word string, s State, m *memo) (Finding, bool) {
	for _, l := range m.shared(s, word) {
		protected, byName := protectedPath(l.Rel, s.Backlog, s.ReviewPolicy)
		hit, state := loopState(l.Rel)
		switch {
		case !byName && !state:
			continue
		case isAbsolute(l.Rel):
			return Finding{
				Rule: ruleLoopState,
				Reason: clean(word) + " could be this repository's own evidence: its main checkout could " +
					"not be found, so anything outside this checkout that might be it is refused",
				Route: "run `sdlc doctor` to see why the main checkout could not be found",
			}, true
		case byName:
			return Finding{
				Rule: "protected-path-through-the-tool",
				Reason: protected + " in another checkout of this repository is protected while a story is " +
					"being worked on, and a shell command is the one way around the rule that protects it",
				Route: protectedRoute(protected, s),
			}, true
		case hit == loopConfigFile:
			return Finding{
				Rule: ruleLoopState,
				Reason: clean(word) + " is the configuration of another checkout of this repository, and " +
					"a shell command is the one way around every rule that protects it",
				Route: "configuration is changed by hand, by the person running the session, " +
					"outside a running iteration; say which setting is wrong and stop",
			}, true
		}
		return storyFileFinding(hit, l.Rel), true
	}
	return Finding{}, false
}

// checkFrozenTests is the freeze, applied to the shell.
//
// Every other rule the freeze has is enforced against the file tools, and a
// shell command went straight past them: `Write` to `x_test.go` was refused as
// a frozen acceptance test, and `echo cheat > x_test.go` was allowed. One
// redirect was the whole way round the hinge the loop turns on.
func checkFrozenTests(q pathQuestion, reading assignments) (Finding, bool) {
	s, run := q.s, q.run
	// The SDET writes a correction through the shell as with the file tools
	// (US-132 D-2): the lock still holds the frozen bytes, so nothing it
	// writes sticks until sdlc refreeze or a person's unfreeze takes it in.
	if s.Agent == "sdet" || len(s.Frozen) == 0 && s.IsTest == nil && s.NewTest == nil && s.ImplementerTest == nil {
		return Finding{}, false
	}
	inline := runsInlineCode(run.words, q.segment)
	own := runsAProgramOfItsOwn(run.words)
	byName := q.frozenByName(inline)
	if q.findsOutside() {
		// Only where its output is sent is left to ask about.
		return q.namesFrozenTests(q.kept(q.redirects, false, eachWord), nil, nil, byName)
	}
	candidates := append([]string{}, q.redirects...)
	if inline || own {
		candidates = q.addProgramWords(candidates)
	}
	candidates, removed := q.addFrozenWritten(candidates)
	if listed, _ := q.listedNames(); len(listed) > 0 && removes(run.words) {
		removed = append(removed, listed...)
	} else {
		candidates = append(candidates, listed...)
	}
	// A word placed outside the repository is no test of its freeze, whatever
	// its name: the Write tool refuses it for being outside, and the shell has
	// nothing there to protect.
	candidates, removed = q.kept(candidates, false, byLandingOrRead), q.kept(removed, true, eachWord)
	// The frozen tests a find's expression picks once its operators are read,
	// kept apart from what the flat reading finds.
	found, picked := q.frozenTestsFound()
	candidates = append(candidates, found...)
	q.reached = append(append([]string{}, found...), picked...)
	if f, ok := q.takesFrozenTests(); ok {
		return f, true
	}
	if f, ok := q.namesFrozenTests(candidates, picked, removed, byName); ok {
		return f, true
	}
	// A glob given to find that cannot be read could pick any frozen test below
	// where find starts, and from a directory that can come to the project's
	// own files, any of them.
	if len(s.Frozen) == 0 {
		return Finding{}, false
	}
	return q.unreadFind(ruleFrozenTest, s.Frozen, func(test string) string {
		return "a frozen acceptance test (" + cmp.Or(test, s.Frozen[0]) + ")"
	}, reading)
}

// frozenByName is whether a bare name is read as the end of a frozen path.
//
// A bare name is the end of a frozen path only where the directory it is
// read from is not known: after a `cd` this cannot follow, and for the
// names find, xargs, `git -C` and a program's own code work with. Taken
// that way everywhere, a fixture's config.json made `cp config.example.json
// config.json` at the root a write to a frozen test.
func (q pathQuestion) frozenByName(inline bool) bool {
	run := q.run
	byName := q.lost || inline || run.piped
	if len(run.words) > 0 {
		switch base(run.words[0]) {
		case "find":
			byName = true
		case "git":
			_, moved := gitCommand(run.words[1:])
			byName = byName || moved != ""
		}
	}
	return byName
}

// addProgramWords adds to candidates the words of the whole line, for a
// command that runs a program written on it, but for those the program is
// only given to read.
func (q pathQuestion) addProgramWords(candidates []string) []string {
	// `python3 -c '...'` is a program, not a list of arguments, and the
	// file it opens is inside a string. There is no parsing this without
	// being an interpreter, so the whole of it is searched instead: a
	// frozen path appearing anywhere in code that runs is enough. The whole
	// command line, because a `;` inside the program splits it into
	// segments, and a here-document puts the program on lines of its own.
	// A plain argument is left out: it is a file the program is given to
	// read, as in `perl -ne 'print' x_test.go`, and reading a frozen test
	// that way is never refused. Only that way: named anywhere else on the
	// line, or beside a program that came from elsewhere, a read is refused
	// along with the writes, which is the cost the whole-line reading is
	// worth and what docs/enforcement.md is careful to say.
	//
	// awk's and sed's programs are the same case and arrive here without
	// runsInlineCode, which they are deliberately kept out of: they get the
	// whole-line reading without the bare-name matching byName would bring
	// with it. Asked only what their arguments say, this allowed
	// `awk 'BEGIN{print "x" > "internal/x_test.go"}'`, which was run
	// against a scratch file with the real tool and overwrote it.
	//
	// The words come from line, which is the reading's command with its
	// documents still in it, and not from the text the rules are applied
	// to. `awk -f - <<'EOF'` puts the program in a body withoutDocuments
	// takes out, and drawing the candidates from there would lose it with
	// no test to notice.
	plain := plainArguments(q.segment)
	if tookItsProgramElsewhere(q.run.words) {
		// Nothing on the line says which of the files is data, so none of
		// them is left out.
		plain = nil
	}
	for _, w := range q.programWords() {
		if !plain[w] {
			candidates = append(candidates, w)
		}
	}
	return candidates
}

// addFrozenWritten adds to candidates what a command that changes a file is
// given to write, and for one fed on standard input every word of the line;
// what a command only takes away is returned apart, as removed.
func (q pathQuestion) addFrozenWritten(candidates []string) (added, removed []string) {
	run := q.run
	if !changesAFile(run.words) {
		return candidates, nil
	}
	if removes(run.words) {
		removed = q.written()
	} else {
		candidates = append(candidates, q.written()...)
	}
	if run.piped {
		candidates = append(candidates, q.m.handedWords(q.line)...)
	}
	return candidates, removed
}

// frozenTestsFound is the frozen tests a find that changes files picks:
// found by the flat reading of its names, and picked by its expression once
// the operators are read.
func (q pathQuestion) frozenTestsFound() (found, picked []string) {
	run, s, exp := q.run, q.s, q.exp
	if !findChanges(run.words) || len(s.Frozen) == 0 {
		return nil, nil
	}
	// A name find is given with a glob in it, wherever it starts, as the
	// freeze reads find's names. Not one that is all wildcards: from
	// anywhere, that is every file, and `find build -name '*' -delete`
	// was a frozen test.
	roots, names, patterns := findArguments(run.words[1:])
	found = foundBy(roots, literals(names), literals(patterns), frozenShapes(s.Frozen))
	// The frozen tests the expression picks once its operators are read,
	// from each root that could hold one below it.
	if exp.followed && exp.operated {
		var could []string
		for _, r := range roots {
			if _, ok := couldHold(r, q.dir, q.lost, s.Frozen, s, q.m); ok {
				could = append(could, r)
			}
		}
		if len(could) > 0 {
			picked = exp.pickedShapes(could, frozenShapes(s.Frozen))
		}
	}
	return found, picked
}

// takesFrozenTests refuses a command that takes away a directory holding a
// frozen test.
func (q pathQuestion) takesFrozenTests() (Finding, bool) {
	run, s, m := q.run, q.s, q.m
	// A directory taken away takes the frozen tests in it along: `rm -rf
	// internal/calc` removed internal/calc/add_test.go without naming it.
	for _, c := range m.spell(s, q.dir, takenAway(run.words)) {
		// Outside the project, a directory ending in internal/calc is another
		// project's: `rm -rf /tmp/snap/internal` cleans up a scratch copy.
		if m.outside(s, c) {
			continue
		}
		if frozen, ok := holding(c, s.Frozen); ok {
			return m.byGlobRoute(frozenFinding(frozen), c), true
		}
	}
	// A glob is expanded where the command runs, so that has to be known. Read
	// as written as well, `cd dist && rm -rf *` was every frozen test. A word
	// with no glob in it matches here as itself.
	for _, w := range takenAway(run.words) {
		if !q.lost {
			if frozen, ok := globHolding(path.Join(q.dir, clean(w)), s.Frozen); ok {
				return frozenFinding(frozen), true
			}
		}
	}
	return Finding{}, false
}

// namesFrozenTests refuses the first word that names a frozen test or a
// test file the freeze does not let through: among the candidates, then what
// a find's operators picked, then what the command only takes away.
func (q pathQuestion) namesFrozenTests(candidates, picked, removed []string, byName bool) (Finding, bool) {
	s, m := q.s, q.m
	rule := "freeze"
	if byName {
		rule = "freeze by name"
	}
	shapes := func() []string { return frozenShapes(s.Frozen) }
	added := withGlobs(m.spell(s, q.dir, candidates), shapes)
	// What the flat reading finds first, in the words it has always been
	// refused in; then what a find's operators leave in.
	flat := len(added)
	added = append(added, withGlobs(m.spell(s, q.dir, picked), shapes)...)
	spelled := slices.Concat(added, withGlobs(m.spell(s, q.dir, removed), shapes))
	for i, c := range spelled {
		// A file taken away is no test added: removing the test files the freeze
		// does not hold is what SDLC-E0043 asks for. Remembered apart, or `rm
		// x_test.go; echo > x_test.go` read the second as already checked.
		taken := i >= len(added)
		key := rule
		if taken {
			key = rule + ", taken away"
		}
		if !m.first(key, c) {
			continue
		}
		if f, ok := q.frozenWord(c, byName, taken, i >= flat && !taken); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// frozenWord is the refusal of one word under the freeze: taken where the
// command only takes it away, and left where a find's operators picked it.
func (q pathQuestion) frozenWord(c string, byName, taken, left bool) (Finding, bool) {
	s := q.s
	frozen, ok := q.m.frozen(c, s.Frozen, byName)
	w := strings.TrimPrefix(clean(c), "./")
	if !ok && w != "" && s.IsTest != nil && s.IsTest(w) {
		frozen, ok = w, true
	}
	if !ok && w != "" && !taken && s.NewTest != nil && s.NewTest(w) {
		return q.unplacedWord(Finding{
			Rule: "no-new-test-after-the-freeze",
			Reason: w + " would be a new test file added after the freeze, which is the " +
				"freeze with extra steps: a test written now can be written to pass",
			Route: "say which case is missing and stop: the frozen files are frozen too, " +
				"and the person running the session can unfreeze and freeze again so the " +
				"new test is covered",
		}, c), true
	}
	if ok {
		return leftIn(q.explained(frozenFinding(frozen), c, frozen), left), true
	}
	if w != "" && s.ImplementerTest != nil && s.ImplementerTest(w) {
		return q.unplacedWord(Finding{
			Rule: "implementer-does-not-write-tests",
			Reason: w + " is a test file, and the implementer does not write tests -- through " +
				"the shell any more than through the file tools",
			Route: "make the existing tests pass; if they are wrong, say so rather than " +
				"changing them",
		}, c), true
	}
	return Finding{}, false
}

func frozenFinding(frozen string) Finding {
	return Finding{
		Rule: ruleFrozenTest,
		Reason: frozen + " is a frozen acceptance test, and a shell command is " +
			"the one way around every rule that protects it",
		Route: "leave it alone -- it was locked by content when the test gate " +
			"passed, and every gate after that is measured against it. If it " +
			"genuinely has to change, say which and why: the person running the " +
			"session lifts the freeze with `/sdlc:unfreeze`, or `sdlc unfreeze --reason ...`, which puts the " +
			"reason on the record",
	}
}

// storyFileFinding is the refusal of a word that names one of a story's own
// files, hit as loopState folded it and word as it was spelled: the trace
// under its own rule, and every other under the record's.
func storyFileFinding(hit, word string) Finding {
	switch path.Base(hit) {
	case model.TraceFile:
		return traceFinding(storyOf(word))
	case pathrules.Fold(model.DecisionsFile):
		return decisionsFinding(hit)
	case pathrules.Fold(model.HardeningFile):
		return hardeningFinding(hit)
	}
	return recordFinding(hit)
}

// hardeningFinding is the refusal of a write to a story's HARDENING.md, under
// the record's rule, since the records are its source (US-070 T-2): an entry a
// model could write or take out would decide what a person is told was
// declined for the story's maturity. policy's decisions rule says the same.
func hardeningFinding(hit string) Finding {
	return Finding{
		Rule: ruleLoopState,
		Reason: hit + " lists the findings declined for the story's maturity, written from its gate records, " +
			"and a shell command is the one way around every rule that protects it",
		Route: "decline the finding with `sdlc finding close <gate> <role> <F-n> --declined --reason \"maturity: <level>\"`, " +
			"which writes this file again from the records; read it as any other file",
	}
}

// decisionsFinding is the refusal of a write to a story's DECISIONS.md, under
// the record's rule, since the record is its source (US-131 T-4): a model that
// could rewrite it could unmake a decision it made. The generic route, which
// names `sdlc artifact write`, would be wrong advice.
func decisionsFinding(hit string) Finding {
	return Finding{
		Rule: ruleLoopState,
		Reason: hit + " is the loop's record of the decisions it made, written from the story's gate record, " +
			"and a shell command is the one way around every rule that protects it",
		Route: "record a decision with `sdlc decide <ID> --question ... --option ... --option ... --chosen ... " +
			"--reason ... --by <role>`, which writes this file again from the record; read it as any other file",
	}
}

// ruleTrace is the rule a write to a story's trace is refused under, by the
// shell here and by the file tools in policy. The two texts are written for
// each other: policy's trace rule says the same, and a change to one is made
// to both (US-112, AC-17).
const ruleTrace = "trace-is-written-by-the-tool"

// traceFinding is the refusal of a write to a story's trace. The generic
// route, which names `sdlc artifact write`, would be wrong advice: nothing
// writes the trace but sdlc itself.
func traceFinding(id string) Finding {
	of, reads := "story `"+id+"`", "`sdlc trace "+id+"`"
	if id == "" {
		of, reads = "this story", "`sdlc trace` and the story's id"
	}
	return Finding{
		Rule: ruleTrace,
		Reason: model.TraceFile + " is the loop's measurements of " + of + ", written by sdlc as it runs; " +
			"a measurement the assistant can write is not a measurement",
		Route: "there is nothing to record by hand: read it with " + reads + ", and put anything else you " +
			"want kept in your hand-back",
	}
}

// storyOf is the story a path into a story's directory names, as it is
// spelled, or "" where that is not a plain id: a glob names no one story.
func storyOf(word string) string {
	parts := strings.Split(clean(word), "/")
	for i := 1; i+1 < len(parts); i++ {
		if pathrules.Fold(parts[i-1]) == ".sdlc" && pathrules.Fold(parts[i]) == "stories" && plainID(parts[i+1]) {
			return parts[i+1]
		}
	}
	return ""
}

// plainID reports whether a word is a story id as the store takes one:
// letters, digits, dots, dashes and underscores, from a letter or a digit,
// not ending in a dot, and with no "..".
func plainID(id string) bool {
	if id == "" || len(id) > 64 || strings.Contains(id, "..") || strings.HasSuffix(id, ".") ||
		id[0] == '_' || id[0] == '.' || id[0] == '-' {
		return false
	}
	for _, r := range id {
		if !nameRune(r) && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

func recordFinding(hit string) Finding {
	return Finding{
		Rule: ruleLoopState,
		Reason: hit + " is the loop's own record, and a shell command is the one " +
			"way around every rule that protects it",
		Route: "the sdlc command owns this: `sdlc artifact write` for a gate's " +
			"documents, `sdlc review add` for a review, `sdlc gate` for an " +
			"outcome; the freeze is lifted by the person running the session",
	}
}

// changesAFile reports whether this command, as it is written, exists to
// change a file. One that only reads it is left alone: reading a frozen test is
// how the implementer knows what to implement, and `sed -n 1,20p x_test.go` has
// to go through.
//
// For sed, awk and gawk this is half of what the freeze asks. What their own
// program writes is in no argument of theirs, so checkFrozenTests reads the
// whole line for them as well through runsAProgramOfItsOwn; the read this keeps
// allowed is the one named as a plain argument.
func changesAFile(words []string) bool {
	if len(words) == 0 {
		return false
	}
	switch name := base(words[0]); name {
	case "sed", "perl":
		return editsInPlace(words[1:])
	case "awk", "gawk":
		// gawk rewrites what it reads with its inplace extension loaded;
		// otherwise it needs a redirect, which is already counted.
		for _, a := range words[1:] {
			if strings.Contains(a, "inplace") {
				return true
			}
		}
		return false
	case "find":
		return hasWord(words[1:], findDelete) || len(printedTo(words[1:])) > 0
	case "git":
		return gitChangesFiles(words[1:])
	case "fsutil":
		return fsutilWrites(words[1:])
	default:
		// A program that writes only a file it is given changes one where it
		// is given one: `sort -o CLAUDE.md x`, and not `sort CLAUDE.md`.
		if written, known := givenWrites(words); known {
			return len(written) > 0
		}
		return mutating[name]
	}
}

// fsutilWrites reports whether fsutil's verb writes: every verb does but
// `list` and those that start with `query`, `hardlink list` and `file
// queryfileid` among them. Read as a list of the verbs that write, a verb
// added in a later Windows would pass unread; read this way it is refused
// until it is read (US-112, the human advocate's round-2 note 4).
func fsutilWrites(args []string) bool {
	if len(args) < 2 {
		return true
	}
	verb := pathrules.Fold(args[1])
	return verb != "list" && !strings.HasPrefix(verb, "query")
}

// changesFiles is changesAFile for the loop's own record and the protected
// paths, which is broader: refusing a read of them costs little, since cat,
// grep, head and the file tools read them, and nothing downstream notices
// a record rewritten the way the gate notices a frozen test that changed.
//
// So a program that can write through what it is given counts whatever it
// is asked to do. Counted only when editing in place, sed wrote with its `w`
// command, awk with `print > FILENAME`, `python3 -m json.tool` with its second
// argument, and every interpreter with a script put in /tmp first.
func changesFiles(words []string) bool {
	if len(words) == 0 {
		return false
	}
	switch base(words[0]) {
	case "find":
		// What find runs is a write unless it is a program that only reads:
		// `-exec wc -l {} +` changes nothing, and `-exec ./tidy {} +` cannot be
		// seen to leave anything alone.
		return hasWord(words[1:], findDelete) || runsAWriter(words[1:]) || len(printedTo(words[1:])) > 0
	case "sed", "perl", "awk", "gawk", "fsutil":
		// fsutil's verbs that only read are let through for the freeze
		// (changesAFile); for the loop's record any verb may be one that
		// writes, as for sed.
		return true
	}
	if interpreters[base(words[0])] {
		return true
	}
	return changesAFile(words)
}

// runsAWriter reports whether find runs anything but a reader on what it finds.
func runsAWriter(args []string) bool {
	for i, a := range args {
		switch a {
		case "-exec", "-execdir", "-ok", "-okdir":
			if i+1 == len(args) || !readers[base(args[i+1])] {
				return true
			}
		}
	}
	return false
}

// readers are the programs that only read what they are given. Two rules go
// by it: what find may run on the files it finds, and, in named.go, what the
// output of a command may be piped to while a path in its text is still only
// named. A program added for the first is trusted by the second, so one goes
// in only if it cannot run what arrives on its standard input, whatever its
// options. ripgrep's `--pre` runs a program on a file named as an argument
// and not on what is piped in (seen with ripgrep 14.1.1), and a file named
// there is read by the rules as it always was.
var readers = map[string]bool{
	"cat": true, "head": true, "tail": true, "wc": true, "grep": true, "rg": true,
	"ls": true, "stat": true, "file": true, "du": true, "cksum": true,
	"md5sum": true, "sha1sum": true, "sha256sum": true, "shasum": true,
	"diff": true, "cmp": true, "basename": true, "dirname": true, "realpath": true,
}

// gitChangesFiles reports whether a git command rewrites or removes the files
// named after it: `git rm`, `git mv`, `git checkout -- path`, `git restore`.
func gitChangesFiles(args []string) bool {
	switch sub, _, rest, _ := gitCall(args); sub {
	case "mv", "checkout":
		return true
	case "stash":
		// A stash of named paths takes those paths away.
		return len(stashPaths(rest)) > 0
	case "rm":
		// --cached takes a path out of the index and leaves the file.
		return !gitOption(rest, "--cached")
	case "restore":
		// --staged alone puts back the index, and the file stays as it is.
		staged := gitOption(rest, "--staged") || shortFlag(rest, 'S')
		return !staged || gitOption(rest, "--worktree") || shortFlag(rest, 'W')
	}
	return false
}

// editsInPlace reports whether sed or perl was asked to rewrite the files it
// reads: -i on its own, bundled with other flags (`-Ei`, `-pi.bak`), or
// --in-place. Only a flag spelled `-i...` counted, and `sed -Ei` is common.
func editsInPlace(args []string) bool {
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		switch {
		case len(name) >= 3 && len(name) <= len("--in-place") && name == "--in-place"[:len(name)]:
			// GNU sed takes any start of a long option that names only one, and
			// no other option of sed's starts with --i: `sed --in-pl`.
			return true
		case strings.HasPrefix(a, "--") || !strings.HasPrefix(a, "-"):
			continue
		}
		for _, r := range a[1:] {
			if r == 'i' {
				return true
			}
			// What follows one of these is that option's argument, not more
			// flags: `perl -Mstrict`, `sed -e ...`. Not perl's -l, which takes a
			// number or nothing and then more flags: read as taking the rest,
			// `perl -lpi` hid its -i.
			if strings.ContainsRune("efIMmx", r) {
				break
			}
		}
	}
	return false
}

// runsInlineCode reports whether this is an interpreter being handed a program
// on the command line or on standard input, where the files it touches are not
// arguments at all.
//
// Only the interpreter's own options are read. Everything from the script or
// the module on belongs to it, so `python3 -m pytest -c setup.cfg` runs tests
// rather than a program called setup.cfg.
func runsInlineCode(words []string, segment string) bool {
	if len(words) == 0 {
		return false
	}
	var code string // the short options whose argument is a program
	name := base(words[0])
	switch name {
	case "python", "python3", "py":
		code = "c"
	case "perl", "ruby", "node", "bun":
		code = "eEp"
	case "php":
		code = "r"
	case "deno":
	default:
		return false
	}
	// A here-document is a program on standard input: `python3 - <<'EOF'`.
	if strings.Contains(segment, "<<") {
		return true
	}
	for _, a := range words[1:] {
		switch {
		case a == "-":
			return true
		case a == "--eval" || a == "--print" ||
			strings.HasPrefix(a, "--eval=") || strings.HasPrefix(a, "--print="):
			return true
		case strings.HasPrefix(a, "--"):
		case strings.HasPrefix(a, "-"):
			if inline, decided := shortOptionsRunCode(a, code); decided {
				return inline
			}
		default:
			return name == "deno" && a == "eval"
		}
	}
	return false
}

// shortOptionsRunCode reads one word of an interpreter's short options, a
// being a word that starts with a single dash and code the letters whose
// argument is a program. It decides where the word names a module, which is
// not inline code, or holds one of those letters; any other word leaves the
// question to the words after it.
func shortOptionsRunCode(a, code string) (inline, decided bool) {
	if strings.HasPrefix(a, "-m") && code == "c" {
		return false, true
	}
	if strings.ContainsAny(a[1:], code) && code != "" {
		return true, true
	}
	return false, false
}

// runsAProgramOfItsOwn reports whether this is awk, gawk or sed: a tool whose
// program writes files by means no argument of the command line shows. `print
// > FILE` is awk's own output and `w` is sed's, neither of them a shell
// redirect parse reads, and both were run against a scratch file with the real
// tools while the freeze allowed the command.
//
// The same idea as runsInlineCode, and deliberately a second function rather
// than three more names in that one. byName in checkFrozenTests is computed
// from inline, so folding them together would match a bare name against the end
// of every frozen path as well, and a fixture's main.go in another package was
// an ordinary edit read as a write to a frozen test. runsInlineCode's other
// caller is the loop-state rule, which this is not about.
//
// These three names are read at changesAFile and changesFiles too, both with
// perl beside them. A spelling none of the three knows is open at all of them.
func runsAProgramOfItsOwn(words []string) bool {
	if len(words) == 0 {
		return false
	}
	switch base(words[0]) {
	case "awk", "gawk", "sed":
		return true
	}
	return false
}

// tookItsProgramElsewhere reports whether awk, gawk or sed was given its
// program somewhere other than its first argument: from a file with -f or
// --file, or from -e/--source and gawk's -E/--exec. Then the first argument is
// a data file like every one after it, and nothing on the line says which of
// them the program only reads.
//
// Every word is read, and not only the first. Stopped at the first argument
// that is not a flag, `awk -F : -f w.awk other.txt x_test.go` and `awk -v q=1
// -f w.awk other.txt x_test.go` ended the scan on the option's own value, never
// saw the -f, and overwrote the frozen test.
func tookItsProgramElsewhere(words []string) bool {
	// The name first and the flags only after it. A set applied by flag rather
	// than by name puts perl's -e in it, and `perl -ne 'print' x_test.go` is a
	// read the freeze has always allowed.
	if !runsAProgramOfItsOwn(words) {
		return false
	}
	// sed is the only one of the three without --source and --exec. Its -e is a
	// program on the command line, which the freeze already reads where it
	// stands, and its -E is extended regular expressions: inverting either
	// would refuse `sed -e '1,5p' -n x_test.go` and `sed -E 's/a/b/' x_test.go`,
	// both of them reads.
	awk := base(words[0]) != "sed"
	inverts, valued := "f", "efli"
	if awk {
		inverts, valued = "feE", "vFfeilE"
	}
	for _, a := range words[1:] {
		switch {
		case strings.HasPrefix(a, "--"):
			name, _, _ := strings.Cut(a, "=")
			if namesAProgramSource(name, awk) {
				return true
			}
		case strings.HasPrefix(a, "-"):
			// What follows a letter in valued is that option's value and not
			// more flags. Read as flags, `awk -vf=1 '{print}' x_test.go` was a
			// program taken from a file and an ordinary read was refused.
			if bundleHolds(a[1:], inverts, valued) {
				return true
			}
		}
	}
	return false
}

// namesAProgramSource reports whether a long option, cut at its `=`, gives
// the tool its program: --file, and for awk and gawk --source and --exec.
func namesAProgramSource(name string, awk bool) bool {
	return abbreviates(name, "--file") ||
		awk && (abbreviates(name, "--source") || abbreviates(name, "--exec"))
}

// abbreviates reports whether name is a start of option that GNU accepts for
// it: `--fil` is --file, and so is `--f`, which names --follow-symlinks and
// --field-separator as well. Refusing the wider set is the direction this errs
// in.
//
// Both bounds are load-bearing, and editsInPlace carries the same pair for the
// same reasons. Without the first, the end-of-options `--` is a start of every
// option and `sed -n 1p -- x_test.go` is refused. Without the second the slice
// panics on `sed --line-length=80 -n l x_test.go`, and a panic in the hook
// answers {"continue":true}: a refusal lost without a word to anyone.
func abbreviates(name, option string) bool {
	return len(name) >= 3 && len(name) <= len(option) && name == option[:len(name)]
}

// plainArguments are the words of a segment written as bare arguments: not an
// option, and with no quote or bracket in them, so not a piece of a program.
func plainArguments(segment string) map[string]bool {
	plain := map[string]bool{}
	for _, f := range strings.Fields(segment)[1:] {
		if !strings.HasPrefix(f, "-") && !strings.ContainsAny(f, `'"()[]{};`) {
			plain[f] = true
		}
	}
	return plain
}

// invocation is the program a segment runs, once what only wraps it is taken
// off the front.
type invocation struct {
	words []string // the program and its arguments
	piped bool     // its arguments also arrive on standard input, through xargs
	shell bool     // a shell was taken off the front, so the words are a script it runs
	// assigns are the variables env sets for the program, NAME=value.
	assigns []string
	// chdir is where env -C runs the program, or "".
	chdir string
	// cut are the words a substitution inside them was cut from, as the path
	// walk read them (cutWords): the shell fills in what the words do not show.
	cut []string
	// replace is the word xargs puts each argument it reads in: -I, -J, -i or
	// --replace's string, which the shell makes as the command runs.
	replace string
	// cleared is set where the program is started with its environment
	// emptied (env -i, exec -c, arch -c), and unsets are the names env -u and
	// arch -d take out of it.
	cleared bool
	unsets  []string
	// evals counts the builtins programUnderEval took off the front of this
	// reading: eval, trap's action, emulate -c, mapfile's -C callback and an
	// alias's value; alias is the alias whose value it is, or "".
	evals int
	alias string
	// others are the command's readings besides this one, and unread is set
	// where it has more than maxReadings of them, past which none was made.
	// Only the first reading has either; everyReading gives them all.
	others []invocation
	unread bool
	// wrappers are the words of each wrapper unwrap took off the front, with
	// its options and their values, in order: `nice -n 5`, `sudo`, `exec -a
	// x`. The keywords and group closers it takes off are not wrappers. Only
	// commands-run-as-configured reads them, which allows a few words in front
	// of the call and no others (US-134, security F-11).
	wrappers []string
}

// unwrap takes one wrapper off the front of words, whose first word, with
// what opens a group taken off it, is first, and returns the words after it.
// It is done where first is the program itself, or a wrapper that runs
// nothing: run then has its words. A wrapper whose options are in a table
// (optionTables) is read by it, and an option the table does not know forks
// the reading into w.
func (w *worklist) unwrap(run *invocation, first string, words []string, reading assignments) ([]string, bool) {
	switch name := base(first); name {
	case "if", "then", "else", "elif", "do", "while", "until",
		// zsh's precommand modifiers run the command after them as it is:
		// read as the program, `noglob rm .sdlc/state/tests.lock` and
		// `- sdlc unfreeze --reason x` met no rule (US-112).
		"noglob", "nocorrect", "-",
		// zsh's block after a group, and a reading or a path segment that
		// starts at a `]]` or a `}`: ` ]] rm x` is the path rules' segment
		// after a substitution inside `[[ … ]]`, and `} always { rm x }`
		// another. A function's body is read at its `{` (startsAReading).
		"always", "]]", "}", "function":
		words = words[1:]
	case "repeat":
		// zsh's `repeat N command` runs it N times.
		words = afterFirst(words[1:])
	case "xargs":
		words = run.xargs(words[1:])
	case "arch":
		// macOS's arch runs a program as env does, and empties or trims its
		// environment with -c and -d (security, round 3, N2).
		words = run.arch(words[1:])
	case "env":
		words = run.env(words[1:], reading)
	case "command", "builtin", "nohup", "setsid", "unbuffer", "chronic", "firejail", "valgrind":
		// Their options are flags, or --name=value.
		words = skipOptions(words[1:])
	case "busybox", "toybox":
		// The applet after it is the program: `busybox rm -rf dir`.
		words = words[1:]
	case "exec":
		words = run.exec(words[1:])
	case "flock", "script":
		// With a command line of their own they are sh -c.
		var line bool
		words, line = flockedOrScripted(name, words[1:])
		run.shell = run.shell || line
	case "direnv":
		if len(words) < 3 || words[1] != "exec" {
			run.words = withFirst(first, words)
			return nil, true
		}
		words = words[3:]
	case "cmd":
		// cmd's switches start with a slash: `cmd /c del file`, `cmd /s /c`.
		// Git Bash turns an argument that starts with one slash into a
		// Windows path, so there they are written with two, `cmd //c`,
		// which was read as the command and let whatever followed through.
		run.shell = true
		words = afterCmdSwitches(words[1:])
	default:
		t := tableOf(name)
		if t == nil {
			run.words = withFirst(first, words)
			return nil, true
		}
		// What follows ssh's host, watch's options and a shell's is a command
		// line for a shell. GNU parallel runs its command through one, once
		// for each argument after :::, which are left among its words, and
		// takes them from standard input where there are none.
		run.shell = run.shell || t.shell
		run.piped = run.piped || t.piped
		words = w.options(run, t, place{owed: t.operands}, words[1:], reading)
	}
	return words, false
}

// withFirst is words with first in place of their first word. Where it is
// that word already they are the lexer's own, capped so that an append to
// the reading's words cannot write into the lexer's: the copy was one
// allocation for every command of a thousand-line here-string (US-129, AC-7).
func withFirst(first string, words []string) []string {
	if len(words) > 0 && words[0] == first {
		return slices.Clip(words)
	}
	return append([]string{first}, words[1:]...)
}

// afterFirst is words without the first of them, where there is one: the
// one word a wrapper takes before its command.
func afterFirst(words []string) []string {
	if len(words) > 0 {
		return words[1:]
	}
	return words
}

// flockedOrScripted is what flock or script, whichever name is, runs, and
// whether that is a command line.
func flockedOrScripted(name string, args []string) ([]string, bool) {
	if name == "flock" {
		return flocked(args)
	}
	return scripted(args)
}

// afterCmdSwitches is cmd's words after its switches, each a word that
// starts with one slash or two and holds no other.
func afterCmdSwitches(words []string) []string {
	for len(words) > 0 && strings.HasPrefix(words[0], "/") &&
		!strings.Contains(strings.TrimPrefix(words[0][1:], "/"), "/") {
		words = words[1:]
	}
	return words
}

// evaluated is what a builtin hands the shell to parse as a command line, in
// words as the path rules split a segment, quotes not followed: eval's words;
// trap's action, with the signals after it, which name no file; zsh
// emulate's -c; the callback mapfile and readarray run with -C; and the value
// of the first alias an alias command defines, which the shell runs where the
// name is used. Read as the program, `trap 'rm .sdlc/state/tests.lock' EXIT`
// wrote nothing, while the same under eval was refused (security, round 3,
// N1); and `alias r='rm -f .sdlc/state/tests.lock'; r` took the freeze away,
// since the program walk read the value but no path rule did. It is not ok for
// any other command, or where nothing is handed over: `eval --` alone hands
// over nothing, so no turn leaves a reading without words.
//
// first is words[0] with what opens a group taken off it, and from is where
// in words the first word handed on whole stands: 1 for eval, 2 past its
// `--`, the first after trap's options, emulate's command, mapfile's
// callback or the -C word that holds it glued, and the word that holds an
// alias's name and its value glued after `=`. The words before from are the
// builtin's own, which the reader scans for zsh's short forms (worklist.read).
// Each case but a glued callback hands on a slice of words, so a chain of
// these builtins is read without a copy at each (perf, round 7).
func evaluated(first string, words []string) (handed []string, from int, ok bool) {
	switch base(first) {
	case "eval":
		handed = endOfOptions(words[1:])
		return handed, len(words) - len(handed), len(handed) > 0
	case "trap":
		handed = trapOperands(words[1:])
		// One word alone resets that signal, and `-` resets them all.
		if len(handed) < 2 || handed[0] == "-" {
			return nil, 0, false
		}
		return withoutSignals(handed), len(words) - len(handed), true
	case "emulate":
		if j := emulateCommand(words); j > 0 {
			return words[j:], j, true
		}
	case "mapfile", "readarray":
		if v, at, found := mapfileCallback(words); found {
			if words[at] == v {
				return words[at:], at, true
			}
			return slices.Concat([]string{v}, words[at+1:]), at, true
		}
	case "alias":
		if at := aliasOperand(words, 1); at > 0 {
			handed, from = aliasHanded(words, at)
			return handed, from, len(handed) > 0
		}
	}
	return nil, 0, false
}

// aliasOperand is the index of the first word at or after i in an alias
// command's words that defines an alias, `name=value`, or -1 where none does.
// An option is no definition.
func aliasOperand(words []string, i int) int {
	for ; i < len(words); i++ {
		if name, _, ok := strings.Cut(words[i], "="); ok && name != "" && !strings.HasPrefix(name, "-") {
			return i
		}
	}
	return -1
}

// aliasName is the name of the alias words[at] defines.
func aliasName(words []string, at int) string {
	name, _, _ := strings.Cut(words[at], "=")
	return name
}

// aliasHanded is the command the alias words[at] defines runs, and where it
// starts in words. The quotes are not followed, so the words after the value's
// first run on into it: `alias r=' rm -f x'` is `r=`, then `rm`, and a value
// left empty there is read from the next word.
func aliasHanded(words []string, at int) (handed []string, from int) {
	if _, v, _ := strings.Cut(words[at], "="); v != "" {
		return slices.Concat([]string{v}, words[at+1:]), at
	}
	return words[at+1:], at + 1
}

// withoutSignals is trap's operands with the signals after its action taken
// off, all but the first word. Quotes are not followed, so the action's end is
// not known, and a signal read as a word of it was cp's or mv's destination:
// `trap 'cp x ~/.claude/settings.json' EXIT` copied to a file called EXIT
// (US-112, Gate 7). A signal's name holds no dot and no slash, and no path a
// rule protects is one.
func withoutSignals(operands []string) []string {
	end := len(operands)
	for end > 1 && isSignal(operands[end-1]) {
		end--
	}
	return operands[:end]
}

// isSignal reports a word trap reads as a signal: a number, or a name with or
// without SIG, in any case, as bash and zsh take them.
func isSignal(w string) bool {
	if w != "" && strings.Trim(w, "0123456789") == "" {
		return true
	}
	name := strings.TrimPrefix(strings.ToUpper(w), "SIG")
	for _, rt := range []string{"RTMIN", "RTMAX"} {
		if rest, ok := strings.CutPrefix(name, rt); ok && strings.TrimLeft(rest, "+-0123456789") == "" {
			return true
		}
	}
	switch name {
	case "EXIT", "ERR", "DEBUG", "RETURN", "ZERR", "HUP", "INT", "QUIT", "ILL", "TRAP", "ABRT", "IOT", "BUS",
		"EMT", "FPE", "KILL", "USR1", "SEGV", "USR2", "PIPE", "ALRM", "TERM", "STKFLT", "CHLD", "CLD", "CONT",
		"STOP", "TSTP", "TTIN", "TTOU", "URG", "XCPU", "XFSZ", "VTALRM", "PROF", "WINCH", "IO", "POLL", "PWR",
		"SYS", "INFO", "LOST", "THR":
		return true
	}
	return false
}

// emulateRuns reports zsh emulate's -c, alone or in a bundle with its flags:
// the word after it is a command line, run under the emulation.
func emulateRuns(w string) bool {
	return w == "-c" || len(w) > 2 && w[0] == '-' && strings.Trim(w[1:], "lLR") == "c"
}

// skipOptions drops the flags a wrapper takes before the command it runs, and
// the numbers some of them take (`nice -n 10`).
func skipOptions(words []string) []string {
	for len(words) > 0 {
		w := words[0]
		if !strings.HasPrefix(w, "-") && strings.Trim(w, "0123456789") != "" {
			break
		}
		words = words[1:]
	}
	return words
}

// cdOperands are the words of a `cd` after its options: the flags before the
// first word that is not one, where `--` ends them and the word after it is
// the directory whatever it begins with, and `-` alone is a directory, the
// one before. skipOptions dropped `--` and every dash-led word after it, and
// the directory a link named `-x` led to was read as one the walk could not
// follow, so a relative word after it was read by name (US-035). A word of
// digits is a directory too: cd takes no number, as nice does.
func cdOperands(words []string) []string {
	for len(words) > 0 {
		switch w := words[0]; {
		case w == "--":
			return words[1:]
		case w == "-" || !strings.HasPrefix(w, "-"):
			return words
		}
		words = words[1:]
	}
	return words
}

// changedDir follows a `cd`, so that a relative path after it is read from where
// the command actually is. A directory it cannot follow -- home, `-`, a
// variable, where popd goes back to -- is "", and from there on a bare name is
// read as the name a frozen path ends in.
func changedDir(dir string, words []string) (string, bool) {
	if len(words) == 0 {
		return dir, false
	}
	switch base(words[0]) {
	case "cd", "pushd", "chdir", "set-location", "sl", "push-location":
	case "popd", "pop-location":
		return "", true
	default:
		return dir, false
	}
	args := cdOperands(words[1:])
	if len(args) > 1 && strings.EqualFold(args[0], "/d") {
		// cmd's switch to change drive as well, not a directory called /d.
		args = args[1:]
	}
	if len(args) == 0 {
		return "", true
	}
	to := clean(args[0])
	switch {
	case to == "" || to == "-" || strings.HasPrefix(to, "~") || strings.HasPrefix(to, "$"):
		return "", true
	case isAbsolute(to):
		return to, true
	case climbsPastGlobstar(dir):
		// path.Join cleans `**/..` away as one name, which placed `cd
		// /work/project/internal/**/.. && cd ..` in the project.
		return dir + "/" + to, true
	}
	return path.Join(dir, to), true
}

// spellings are the ways the words of a command can name a file: as written;
// as the value given to an option, like `dd of=path` or `--output=path`; and
// relative to the directory the command is in.
func spellings(dir string, words []string) []string {
	var out []string
	for _, w := range words {
		named := namedBy(w)
		out = append(out, named...)
		if dir == "" || dir == "." {
			continue
		}
		for _, n := range named {
			if c := clean(n); c != "" && !isAbsolute(c) {
				out = append(out, path.Join(dir, c))
			}
		}
	}
	return out
}

// namedBy is the ways one word can name a file, the word as written first.
func namedBy(w string) []string {
	named := []string{w}
	// Outside PowerShell a backslash escapes the character after it, and the
	// shell takes it out: `.sd\lc` is .sdlc. Read as a separator as well, for
	// the Windows spelling.
	if strings.Contains(w, `\`) {
		named = append(named, strings.ReplaceAll(w, `\`, ""))
	}
	// A `**` can be no directories, so a `..` after it climbs from the
	// segment before it (climbedGlobstar).
	if climbsPastGlobstar(w) {
		named = append(named, climbedGlobstar(strings.ReplaceAll(w, `\`, "")))
	}
	if _, value, ok := strings.Cut(w, "="); ok && value != "" {
		named = append(named, value)
	}
	// PowerShell gives a parameter its value after a colon as well:
	// `Set-Content -Path:CLAUDE.md`.
	if strings.HasPrefix(w, "-") {
		if _, value, ok := strings.Cut(w, ":"); ok && value != "" {
			named = append(named, value)
		}
	}
	// A short option takes its value without a space, after it and any
	// flags bundled before it: `-C.sdlc`, `-oCLAUDE.md`, `-sSLo.sdlc/x`.
	// Only after letters, which options are: every spelling is looked up on
	// disk, and `curl -d{...}` is not thousands of paths.
	//
	// A value starts no more than maxName letters before the end of the run
	// of letters the word starts with. Every spelling further in begins with
	// more than maxName letters before its first separator, which is no name
	// a program can open, and a word of 8 KB of letters made 8,000 spellings
	// of 8 KB each: 100 MB handed to the rules, and 3 s, for one word (US-103).
	return append(named, shortOptionValues(w)...)
}

// shortOptionValues are the values a word of short options could give the
// last of them without a space: the rest of the word after each letter, from
// maxName letters before the end of the run of letters it starts with.
func shortOptionValues(w string) []string {
	if len(w) <= 2 || w[0] != '-' || w[1] == '-' {
		return nil
	}
	run := 1
	for run < len(w) && isLetter(w[run]) {
		run++
	}
	var values []string
	for i := max(2, run-maxName); i < len(w) && isLetter(w[i-1]); i++ {
		values = append(values, w[i:])
	}
	return values
}

// maxName is the longest name of one file or directory on every filesystem
// sdlc runs on: 255 bytes on ext4, XFS and Btrfs, 255 UTF-8 characters on
// APFS and 255 UTF-16 units on NTFS, and an ASCII letter is one of each. It is
// the limit itself and no less, so that `-vvv...vC.sdlc`, a value after any
// number of flags, is still read.
const maxName = 255

// isLetter reports whether b can be a short option: `-x`, not the `.` or `/`
// that starts a path.
func isLetter(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

// memo is what one Inspect has already worked out. A long command names the
// same words in segment after segment, and each was matched against the whole
// freeze and looked up on disk again for every segment it appeared in: a
// hundred `echo ... | xargs rm` took longer than Claude Code gives the hook,
// which then let the command through without a word.
type memo struct {
	checked  map[spellingKey]bool // a rule and a spelling it has found nothing in
	resolved map[string]string    // what Resolve said of a word
	landed   map[string][]Landing // what Shared said of a word
	folded   []string             // the freeze, folded
	line     []string             // the words of the whole command lineFor
	lineFor  string
	split    bool
	disk     *diskAnswers // what the hook said of the checkouts, for every reading
	whole    []plainRun   // the command as the plain reader read it, or nil; see plainCommand
	// handed is handedWords of the whole command handedFor, and handedOK
	// whether it was worked out.
	handed    []string
	handedFor string
	handedOK  bool
	// feeds is whether the line holds a pipe or a `<`: 0 not yet asked, 1 it
	// does, -1 it does not.
	feeds int8
	// claudeNamed is whether the line names the person's Claude Code
	// configuration: 0 not yet asked, 1 it does, -1 it does not.
	claudeNamed int8
	// claudeLiteral is the same, with no glob read as a name, and pipe
	// whether the line holds a pipe.
	claudeLiteral, pipe int8
	// agentsNamed and agentsLiteral are the same for the person's ~/.agents.
	agentsNamed, agentsLiteral int8
	// byGlob are the words outside placed in the project only because their
	// glob can reach it, and madeBy the clause of each word a segment's
	// command writes without spelling it, by segment, directory and
	// spelling, noted once for the segment and directory madeFor names.
	byGlob  map[string]bool
	madeBy  map[string]string
	madeFor string
	// instruction is whether each last name asked is an instruction file.
	instruction map[string]bool
	// dirs is what Disk.IsDir said of a word, asked once per command, and
	// listed what listedNames found for a segment, by its words.
	dirs   map[string]bool
	listed map[string]listedGlobs
	// tildes are the named directories the command makes: zsh reads `~c` as
	// the directory a variable c holds, or `hash -d c=...` names.
	tildes map[string]string
	// spelled is the segment being judged as the command spells it, and
	// unspelled each word of it unquoted, split once for that segment; and
	// globbed what expandsAGlobAs answered there, by the word it was asked.
	spelledFor         string
	spelled, unspelled []string
	globbed            map[string]bool
	// configNothing is the words configWordFrom found nothing in, by what
	// its answer turns on, for the line configFor.
	configNothing map[configAsk]bool
	configFor     string
	// namesWord is what wordNamesConfig said of a word.
	namesWord map[configName]bool
	// configLines is where writtenConfig found nothing in the words of the
	// line configFor, and lineClaude and lineAgents whether a word of it
	// names the one place or the other: 0 not yet asked, 1 yes, -1 no.
	configLines            map[configLineAsk]bool
	lineClaude, lineAgents int8
}

// diskAnswers is what State.Checkouts said, asked once for a command, and where
// each word it was asked about is.
type diskAnswers struct {
	asked  bool
	tree   *checkoutTree
	placed map[string][]string
}

// checkouts is the tree of the repository's checkouts, or nil where the hook
// gave none.
func (m *memo) checkouts(s State) *checkoutTree {
	if m.disk == nil {
		m.disk = &diskAnswers{}
	}
	if !m.disk.asked {
		m.disk.asked = true
		if s.Checkouts != nil {
			m.disk.tree = newCheckoutTree(s.Checkouts())
		}
	}
	return m.disk.tree
}

// place is where the tree's Place puts a word, asked once per command.
func (m *memo) place(t *checkoutTree, word string) []string {
	if t.place == nil {
		if isAbsolute(word) {
			return []string{word}
		}
		return nil
	}
	if m.disk.placed == nil {
		m.disk.placed = map[string][]string{}
	}
	p, ok := m.disk.placed[word]
	if !ok {
		p = t.place(word)
		m.disk.placed[word] = p
	}
	return p
}

// spellingKey is a rule and a spelling, as checked keys them: a struct rather
// than the two joined, which was one allocation for every look (US-129, AC-7).
type spellingKey struct{ rule, spelling string }

// first reports whether this is the first time a rule looks at a spelling in
// this command. A spelling that was looked at before found nothing, or the
// command would have been refused then.
func (m *memo) first(rule, spelling string) bool {
	key := spellingKey{rule, spelling}
	if m.checked[key] {
		return false
	}
	m.checked[key] = true
	return true
}

// words is wordsIn(line), worked out once for line, the whole command: the
// path-shaped words of a program's text, which a program opens as they are
// written. A memo is one reading's, and every rule asks it of that reading's
// command, but the words kept for another line are not trusted, as configAsked
// does not trust its set: kept from the first line asked, a second line would
// be answered with the first one's words.
//
// The whole line's words, and not only a command's own arguments, go to the
// rules from three places: an interpreter given inline code (runsInlineCode),
// a writer xargs or GNU parallel feeds (addWritten, addFrozenWritten), and,
// for the freeze alone, awk, gawk and sed (addProgramWords).
func (m *memo) words(line string) []string {
	if !m.split || m.lineFor != line {
		m.line, m.lineFor, m.split = wordsIn(line), line, true
	}
	return m.line
}

// handedWords is handedWords(line), worked out once for line as words is.
func (m *memo) handedWords(line string) []string {
	if !m.handedOK || m.handedFor != line {
		m.handed, m.handedFor, m.handedOK = handedWords(m.words(line), line), line, true
	}
	return m.handed
}

// handedWords are the words of a whole command a segment can be handed from
// elsewhere on it, through xargs or GNU parallel: words, wordsIn(line), and
// after them each word of each segment as parse reads it, unquoted, where it
// holds a character wordsIn ends a path at.
//
// words alone took the `~` and the `$` off the front of a word, and split it
// at a quote: `echo ~/.claude/settings.json | xargs rm` and `echo
// $HOME/.agents | xargs rm -rf` handed rm /.claude/settings.json and
// HOME/.agents, which no rule places in the person's home, and took their
// configuration away from any session; `echo .sd"lc"/state/active | xargs rm`
// named .sd, lc and /state/active, and took the loop's record away. Read as
// parse reads a segment's own words, the same spellings were always refused
// there. They come after words, so that a line refused before is refused at
// the same word.
//
// A program's text is not read this way: what it opens is in its text as
// written, and cut at its blanks, `open(os.path.expanduser("~/.agents/x"))`
// was a .agents inside the project.
//
// Each word is kept once, where it first stands, which can change no answer:
// a rule asks the same word the same question. A line that names the same
// paths in segment after segment handed every segment fed on standard input
// all of them again: a hundred `echo <20 paths> | xargs rm;` handed each rm
// 2000 words of which 20 differ, and with the shell's spellings added that
// took half as long again as it had. Kept once, it takes a tenth.
func handedWords(words []string, line string) []string {
	out := make([]string, 0, len(words))
	seen := make(map[string]bool, len(words))
	add := func(w string) {
		if w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	for _, w := range words {
		add(w)
	}
	for _, segment := range segments(line) {
		for _, f := range spacedFields(segment) {
			if !f.op && strings.ContainsFunc(f.text, endsAPath) {
				add(unquote(f.text))
			}
		}
	}
	return out
}

// endsAPath is whether wordsIn ends a path at r.
func endsAPath(r rune) bool { return !inAPath(r) }

// frozen matches a word from a command line against the frozen set, allowing
// for the spellings the same file arrives under: as written, with a ./ in
// front, or as an absolute path; and, byName, as the name a frozen path ends
// in. The freeze is folded once, not for every word.
func (m *memo) frozen(word string, frozen []string, byName bool) (string, bool) {
	word = strings.TrimPrefix(filepath.ToSlash(clean(word)), "./")
	if word == "" {
		return "", false
	}
	if m.folded == nil {
		m.folded = make([]string, len(frozen))
		for i, f := range frozen {
			m.folded[i] = pathrules.Fold(f)
		}
	}
	word = pathrules.Fold(word)
	for i, folded := range m.folded {
		switch {
		case word == folded,
			strings.HasSuffix(word, "/"+folded),
			byName && strings.HasSuffix(folded, "/"+word):
			return frozen[i], true
		}
	}
	return "", false
}

// spell is spellings, and then the file each spelling is on disk where that is
// another name: through a link, or a Windows short name. Each word is looked up
// once per command.
//
// A word that begins with a dash is looked up too. Whether it is an option is
// the program's to say, and it is a file wherever the shell hands it over as
// one: after `--`, as the target of a redirect, or spelled `./-x`, which
// cleans to `-x`. Passed over as an option, a link named `-x` to .sdlc was a
// name no rule knew. An option that names no link on disk is its own spelling,
// and adds nothing.
func (m *memo) spell(s State, dir string, words []string) []string {
	out := m.untilded(spellings(dir, words))
	if s.Resolve == nil {
		return out
	}
	for _, w := range slices.Clip(out) {
		c := strings.TrimPrefix(clean(w), "./")
		if c == "" {
			continue
		}
		if r := m.resolve(s, c); r != "" && r != c {
			out = append(out, r)
		}
	}
	return out
}

func (m *memo) resolve(s State, c string) string {
	r, ok := m.resolved[c]
	if !ok {
		r = s.Resolve(c)
		m.resolved[c] = r
	}
	return r
}

// shared is what Shared says of a word, asked once per command. A word the
// shell has yet to expand is somewhere this cannot know. A word that begins
// with a dash is asked too, as spell asks it.
func (m *memo) shared(s State, word string) []Landing {
	if s.Shared == nil {
		return nil
	}
	c := clean(word)
	if c == "" || shellDirectory(c) || strings.ContainsAny(c, "$%") {
		return nil
	}
	l, ok := m.landed[c]
	if !ok {
		l = s.Shared(c)
		m.landed[c] = l
	}
	return l
}

// outside reports whether a word names a path the lookup puts outside the
// project, where there is no loop state and nothing of the project's to
// protect: the user's own ~/.claude, or a plugin under it, is not the
// project's .claude.
func (m *memo) outside(s State, word string) bool {
	// Not ./~, which is a directory called ~ in the project.
	c := clean(word)
	if s.Resolve == nil || !isAbsolute(c) && !strings.HasPrefix(c, "~") {
		return false
	}
	// Put outside, `rm ~+/.sdlc/state/active` was nothing of the project's.
	if shellDirectory(c) {
		return false
	}
	if m.resolve(s, c) != "" {
		return false
	}
	// A glob Resolve reads as a literal name, which is nowhere; where it can
	// name a path in the project, the word is read by its names, as a
	// relative one is (AC-14).
	if strings.ContainsAny(c, "*?[") && m.reachesProject(s, c) {
		if m.byGlob == nil {
			m.byGlob = map[string]bool{}
		}
		m.byGlob[c] = true
		return false
	}
	return true
}

// shellDirectory reports whether a word starts at ~+, the directory the
// command runs in, ~- the one before it, or ~2 one on the stack. The shell
// knows where those are, and the lookup, which knows only the user's home,
// does not.
func shellDirectory(word string) bool {
	rest, ok := strings.CutPrefix(word, "~")
	if !ok {
		return false
	}
	name, _, _ := strings.Cut(rest, "/")
	switch strings.TrimRight(name, "0123456789") {
	case "+", "-":
		return true
	case "":
		return name != ""
	}
	return false
}

// bareDirectory reports whether a word is one of the protected directories
// themselves, with nothing inside named.
func bareDirectory(word string) bool {
	switch pathrules.Fold(strings.TrimPrefix(clean(word), "./")) {
	case ".git", ".sdlc", ".claude", ".agents":
		return true
	}
	return false
}

func isAbsolute(p string) bool {
	return strings.HasPrefix(p, "/") || (len(p) >= 2 && p[1] == ':')
}

// wordsIn pulls every path-shaped run of characters out of a piece of text, so
// that a filename quoted inside a program is still a filename. The colon of a
// drive, one letter and then `:/`, stays on its word: cut there, `ls C:/p/* |
// xargs cp -t .` handed xargs the sources `C` and `/p/`, a driveless path the
// hook joined onto the project, so on windows-latest the listing came back
// empty and the copy into the project was allowed.
func wordsIn(text string) []string {
	var words []string
	start := -1
	for i, r := range text {
		switch {
		case inAPath(r):
			if start < 0 {
				start = i
			}
		case r == ':' && start >= 0 && i == start+1 && isDriveLetter(text[start]) &&
			i+1 < len(text) && text[i+1] == '/':
			// The colon of a drive stays on its word.
		case start >= 0:
			words = append(words, text[start:i])
			start = -1
		}
	}
	if start >= 0 {
		words = append(words, text[start:])
	}
	return words
}

func isDriveLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// inAPath reports whether a rune can appear in a path this cares about.
func inAPath(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	case r == '.', r == '/', r == '_', r == '-':
		return true
	case r >= 0x80:
		// A name spelled with a ligature is still that name to the
		// filesystem, so a letter outside ASCII cannot end a path here.
		return true
	}
	return false
}

// withoutDocuments takes the bodies of here-documents out of a command line.
//
// A document is text handed to a command, and every agent hands its review or
// its plan to sdlc that way. Read as commands, a plan that said "commit with
// `git commit`" was refused by the commit gate, and a review that warned
// against `sdlc unfreeze` was refused as an unfreeze. A body that goes to a
// shell or an interpreter is kept: that text is what runs.
//
// released and the shell pick which reading this is; see readings. It answers
// one text, and two where a here-string marker nothing closes leaves the tail to
// be read in two ways that cannot be put in one text.
func withoutDocuments(command string, powerShell, released bool, reading assignments) []string {
	var scan documentScan
	texts := documentsOut(command, powerShell, released, &scan, reading)
	if scan.doubt {
		// Where the reader was in doubt, the command is read zsh's way
		// too. Read bash's alone, `cat <<EOF "${x:-'}"`, a line `'`, `EOF`
		// and `sdlc approve US-1` took the `'` for a quote that ran to the
		// end, so no body was taken out, and the line `'` hid the approve
		// zsh ran (US-112, Gate 7 round 7, verifier 1).
		texts = append(texts, documentsOut(command, powerShell, released, &documentScan{plain: true}, reading)...)
	}
	return texts
}

// documentsOut is withoutDocuments read with scan, which reads every line
// that is not a body, and carries from one to the next what a line leaves
// it inside: a string, a substitution, an array or arithmetic that runs over
// lines, in which a `<<` may open no document (documentScan).
func documentsOut(command string, powerShell, released bool, scan *documentScan, reading assignments) []string {
	lines := strings.Split(command, "\n")
	kept := make([]string, 0, len(lines))
	// bodies is the command from the first document the reader is unsure of
	// on, with every line left in: one nothing closes, or one whose end the
	// shells, or the reader and the shells, may read apart. It is a reading
	// of its own, so it can only
	// add refusals: where the reader took the wrong line for the end, the
	// commands after the real one are read there.
	var bodies []string
	for i := 0; i < len(lines); i++ {
		kept = append(kept, lines[i])
		// PowerShell's here-string, `@'` at the end of a line to `'@` at the
		// start of one, is a document too. What it goes to is on the closing
		// line, so that is where to look for something that runs it.
		//
		// The markers are taken off either way. Left in, `@'` opened a quoted
		// word that swallowed the body and the command on the closing line, so
		// a body that does run, and `'@ | sdlc approve`, were never read.
		if opener, quote, ok := header(lines[i], powerShell, released); ok {
			end := hereStringEnd(lines, i, quote)
			if end == len(lines) {
				if released {
					continue
				}
				return withBodies(unclosedHereString(kept, opener, lines[i+1:]), bodies)
			}
			kept = withoutHereString(kept, lines, i, end, opener, quote, reading)
			i = end
			continue
		}
		opening, last := scan.opening(lines, i, powerShell)
		kept = append(kept, lines[i+1:last+1]...)
		var sure bool
		if i, sure = pastDocuments(lines, last, opening, scan.delimiters(), powerShell, reading); !sure && bodies == nil {
			bodies = slices.Concat(kept, lines[last+1:])
		}
	}
	return withBodies([]string{strings.Join(kept, "\n")}, bodies)
}

// withBodies is texts, and bodies joined after them where there are any.
func withBodies(texts, bodies []string) []string {
	if bodies == nil {
		return texts
	}
	return append(texts, strings.Join(bodies, "\n"))
}

// joined is lines[i] with each line after it that a backslash at the end of
// the one before continues it onto, where joins is set, and the index of the
// last line it took. A tab that starts a continued line is kept, even under
// `<<-`, as bash, zsh and sh keep it.
func joined(lines []string, i int, joins bool) (string, int) {
	line := lines[i]
	for joins && continued(line) && i+1 < len(lines) {
		i++
		line = line[:len(line)-1] + lines[i]
	}
	return line, i
}

// continued reports whether a line ends in a backslash that escapes the
// newline after it: an odd number of them, since `\\` is a backslash.
func continued(line string) bool {
	return (len(line)-len(strings.TrimRight(line, `\`)))%2 == 1
}

// hereStringEnd is the index of the line that closes the here-string opened
// on lines[i] with quote, or len(lines) where none does.
func hereStringEnd(lines []string, i int, quote string) int {
	end := i + 1
	for end < len(lines) && !strings.HasPrefix(strings.TrimLeft(lines[end], " \t"), quote+"@") {
		end++
	}
	return end
}

// unclosedHereString is the two readings of a command whose here-string
// marker nothing closes: kept are the lines up to and with the one that
// holds the marker, opener that line before the marker, and rest the lines
// after it.
func unclosedHereString(kept []string, opener string, rest []string) []string {
	// Nothing closes it, and the marker left in opened a quote that
	// swallowed every line after it, so none was read. The marker
	// goes, and what follows is read twice: with its quotes taken
	// out, so a quote of its own cannot swallow the next line, and
	// as written, so a `#` or a `<#` that taking the quotes out
	// makes live cannot hide what comes after it. Only the tail
	// -- taking the quotes off everything kept would unbalance
	// the lines before the marker.
	//
	// The two are separate readings and not two halves of one text.
	// One after the other, the `<#` that taking the quotes off `echo
	// '<#'` makes live opened a block comment, which runs to `#>` or
	// to the end of the text (commands.go:183), and it swallowed the
	// copy written to expose the command; so did the `${` of `echo
	// '${'`, which runs to its `}`. Apart, neither can reach the
	// other, whatever a later arm of the lexer reads that way.
	//
	// The scan ends here: carried on, a thousand lines each ending
	// in an unclosed marker would append the rest again for every
	// one of them. That also leaves a `<<` document after an
	// unclosed marker read as commands, which refuses more than it
	// need, never less.
	kept[len(kept)-1] = opener
	before := strings.Join(kept, "\n") + "\n"
	tail := strings.Join(rest, "\n")
	bare := strings.ReplaceAll(strings.ReplaceAll(tail, "'", ""), `"`, "")
	return []string{before + bare, before + tail}
}

// withoutHereString is kept with a here-string taken out of it: one that
// opens on lines[i], the last line kept, and closes on lines[end]. The
// markers go, and the body with them unless something runs it.
func withoutHereString(kept, lines []string, i, end int, opener, quote string, reading assignments) []string {
	closer := strings.TrimPrefix(strings.TrimLeft(lines[end], " \t"), quote+"@")
	kept[len(kept)-1] = opener
	// A here-string is usually put in a variable and used on a later
	// line, so a later line that uses the variable is where it may be
	// run: `$s = @'...'@` and then `Invoke-Expression $s`. Only such a
	// line: a commit message in $msg was commands whenever the script
	// also ran `python -m pytest`.
	rest := []string{opener, closer}
	if name, _, ok := strings.Cut(opener, "="); ok && strings.HasPrefix(strings.TrimSpace(name), "$") {
		name = strings.ToLower(strings.TrimSpace(name))
		for _, later := range lines[end+1:] {
			if strings.Contains(strings.ToLower(later), name) {
				rest = append(rest, later)
			}
		}
	}
	if runsAScript(strings.Join(rest, "\n"), reading) {
		kept = append(kept, lines[i+1:end]...)
	}
	return append(kept, closer)
}

// pastDocuments is the index of the last line of the here-documents that
// opening, the line that ends at lines[i], opens with delimiters, whose
// bodies are then left out; or i itself where it opens none, or hands them
// to something that runs them. Outside PowerShell, a body line a backslash
// continues is compared joined to the next, as the shell reads it where the
// delimiter is not quoted: line by line, `EO\<LF>F` closed no document, and
// the commands after it were read as its text (US-112, Gate 7 round 4).
//
// It reports whether it is sure of the end: not where a document runs to
// the end of the command, nor where the delimiter is one it is not sure of.
// withoutDocuments then reads the command once more with this body and
// every later one left in.
func pastDocuments(lines []string, i int, opening string, delimiters []delimiter, powerShell bool, reading assignments) (int, bool) {
	if len(delimiters) == 0 || runsAScript(opening, reading) {
		return i, true
	}
	sure := true
	for _, d := range delimiters {
		closed := false
		for !closed && i+1 < len(lines) {
			var line string
			line, i = joined(lines, i+1, !powerShell && !d.quoted)
			// `<<-` lets the closing line be indented with tabs, and only
			// it: trimmed under `<<` too, a line `<TAB>EOF` closed a
			// document the shell left open, and an apostrophe on the line
			// after it opened a string that hid the commands after the
			// real end (US-112, Gate 7 round 5).
			closed = line == d.word || d.dash && strings.TrimLeft(line, "\t") == d.word
		}
		sure = sure && closed && !d.unsure
	}
	return i, sure
}

// delimiter is the word that ends a here-document, with its quoting taken
// off, and whether it was quoted, which leaves the body as it is written;
// whether it was opened by `<<-`; and whether the reader is unsure of it.
type delimiter struct {
	word   string
	quoted bool
	dash   bool
	unsure bool
}

// What a line can leave the here-document reader inside, besides a quote,
// ansiQuote, a backtick, `(` for a subshell, and `}` and `]` for a `${` and
// a `$[`: a `<<` in any of these but the backtick, a substitution and `(` is
// no document's. Read as one, `x=$((1<<2))` opened a document called 2,
// `echo ${x:-<<EOF}` one called EOF, and every line after it up to such a
// line was hidden from every rule (US-112, Gate 7 round 5); so did `a=(x
// <<EOF)`, which bash reads as no redirect, and runs the line after (round
// 6, code review B1).
const (
	inArithmetic = 'a' // `((`, to its `))`
	inSubArith   = 'b' // `$((`, to its `))`
	inParens     = 'p' // a parenthesis inside arithmetic
	inSub        = 's' // `$(`, `<(`, `>(` or zsh's `=(`, to its `)`
	inArray      = 'r' // an array's `(` after `=` or `+=`, to its `)`
)

// openedBy is what each of `$(`, `${`, `$[` and `$'` opens, in that order.
const openedBy = string(rune(inSub)) + "}]" + string(rune(ansiQuote))

// documentScan reads a command for the words that end the here-documents
// it opens. It follows the common forms, not the shell's whole grammar: a
// `<<` opens a document outside quotes, a `${...}`, an array, arithmetic and
// a comment, a substitution included, and it is not checked that a command
// can stand there. Inside quotes it is text, and taken for a document, `echo
// '<<EOF'` hid every line after it up to an EOF as that document's (US-112,
// Gate 7 round 4); so did `true;#<<EOF`, whose `#` starts a comment after
// the `;`, and a `<<` in a string nested in a substitution in another
// (round 5). Where the shells read a line apart, or the reader may read it
// apart from them, the delimiters are marked unsure (delimiters), and
// withoutDocuments reads the command once more with the bodies left in.
//
// PowerShell has no `<<`, and runs no command that holds one outside
// quotes, so in a `PowerShell` command nothing is a document but its
// here-string, which withoutDocuments reads, and every line is read.
type documentScan struct {
	// stack is what the line being read is inside, innermost last, carried
	// from line to line.
	stack []byte
	// out are the delimiters read on the command being read, and depth how
	// many frames were open at each one's `<<`. floor is the fewest open
	// since the first, or -1 before one: a frame at floor or above it was
	// opened after the `<<`.
	out   []delimiter
	depth []int
	floor int
	// ended is the index of the `)` that closed a substitution or an array
	// on the line, and closed which; a `#` just after it is no comment's.
	ended  int
	closed byte
	// doubt is set once the reader has read what it may read apart from the
	// shells, and marks every delimiter read after it unsure. plain reads a
	// `'` in a `${...}` within double quotes as zsh does (withoutDocuments).
	doubt bool
	plain bool
}

// opening reads the command that starts at lines[i], and returns it and the
// index of its last line.
//
// A line a backslash continues is one line with the next, and its lines are
// commands, kept as they are: compared line by line, `cat <<E\<LF>OF` named
// a delimiter E that no line closed, and every command after the document
// was read as its text (US-112, Gate 7 round 4). PowerShell continues
// nothing with a backslash.
//
// The shell starts a body after the line the command ends on, so where a
// `<<` is followed by a quote, a `${...}`, arithmetic or a substitution the
// line leaves open, the command runs on to the line that closes them. Taken
// to start on the next line, `cat <<EOF "a`, `b"`, `EOF`, `sdlc approve
// US-1` had `b"` for its body, and the quote left open hid the approve that
// bash, zsh and sh all ran (US-112, Gate 7 round 6, verifier 1).
func (s *documentScan) opening(lines []string, i int, powerShell bool) (string, int) {
	opening, last := joined(lines, i, !powerShell)
	s.out, s.depth, s.floor = nil, nil, -1
	if powerShell {
		return opening, last
	}
	s.read(opening)
	parts := []string{opening}
	for s.runsOn() && last+1 < len(lines) {
		next, end := joined(lines, last+1, true)
		parts, last = append(parts, next), end
		s.read(next)
	}
	return strings.Join(parts, "\n"), last
}

// read reads one line.
func (s *documentScan) read(line string) {
	s.ended = -2
	for i := 0; i < len(line); i++ {
		i = s.step(line, i)
	}
}

// runsOn reports whether the command read so far runs on to the next line
// before its documents' bodies start: whether a frame opened after its first
// `<<` is still open, other than a subshell or an array, in which a newline
// ends a command and the shells start the body after it.
func (s *documentScan) runsOn() bool {
	return len(s.out) > 0 && slices.ContainsFunc(s.stack[s.floor:], func(f byte) bool {
		return f != '(' && f != inArray
	})
}

// delimiters are the delimiters the command read, in order. Each is unsure
// where the reader is in doubt, and where an array opened after the `<<` is
// open at the end of the command: bash 5 starts the body after the array's
// `)`, and bash 3.2, zsh and sh on the next line.
func (s *documentScan) delimiters() []delimiter {
	if len(s.out) > 0 && (s.doubt || slices.Contains(s.stack[s.floor:], inArray)) {
		for k := range s.out {
			s.out[k].unsure = true
		}
	}
	return s.out
}

func (s *documentScan) top() byte {
	if len(s.stack) == 0 {
		return 0
	}
	return s.stack[len(s.stack)-1]
}

func (s *documentScan) push(c byte) { s.stack = append(s.stack, c) }

// pop leaves the innermost frame. A document opened in a substitution that
// closes on the line of its `<<` is one the shells end apart: bash 5 reads
// the lines after `echo $(cat <<EOF)` as its body, and bash 3.2, zsh and sh
// run them, so read as sure, a `git commit` there was hidden (US-112, Gate 7
// round 6, security B2).
func (s *documentScan) pop() {
	if t := s.top(); t == inSub || t == '`' {
		for k, d := range s.depth {
			if d >= len(s.stack) {
				s.out[k].unsure = true
			}
		}
	}
	s.stack = s.stack[:len(s.stack)-1]
	s.floor = min(s.floor, len(s.stack))
}

// step reads the character at i, and returns the index of the last
// character it read.
func (s *documentScan) step(line string, i int) int {
	c, top := line[i], s.top()
	var next byte
	if i+1 < len(line) {
		next = line[i+1]
	}
	switch {
	case top == '\'' || top == ansiQuote || top == '"' && c != '$' && c != '`':
		q, end, _ := quoteStep(line, i, top, false)
		if q == 0 {
			s.pop()
		}
		return end
	case c == '\\':
		return i + 1
	case c == '`' || c == '$' && strings.IndexByte("({['", next) >= 0 && (next != '\'' || top != '"'):
		return s.expansion(line, i, top)
	case c == '"' || c == '\'':
		s.quote(c, top)
	case top == '}' || top == ']':
		if c == top {
			s.pop()
		} else if c == "{["[strings.IndexByte("}]", top)] {
			s.push(top)
		}
	case top == inArithmetic || top == inSubArith || top == inParens:
		return s.arithmetic(c, next, top, i)
	default:
		// Where a command can stand: the line itself, a subshell, or a
		// command or process substitution.
		return s.command(line, i)
	}
	return i
}

// expansion reads a backtick, or a `$` that opens a substitution, a
// parameter, arithmetic or a `$'...'`, at i, and returns the index of the
// last character it read.
func (s *documentScan) expansion(line string, i int, top byte) int {
	switch {
	case line[i] == '`' && top == '`':
		s.pop()
	case line[i] == '`':
		s.push('`')
	case strings.HasPrefix(line[i:], "$(("):
		s.push(inSubArith)
		return i + 2
	default:
		s.push(openedBy[strings.IndexByte("({['", line[i+1])])
		return i + 1
	}
	return i
}

// arithmetic reads c inside `$((...))` or `((...))`.
func (s *documentScan) arithmetic(c, next, top byte, i int) int {
	switch c {
	case '(':
		s.push(inParens)
	case ')':
		if top != inParens && next != ')' {
			// The shells take `$((` and `((` for arithmetic only where `))`
			// ends them; otherwise they are `$(` or `(` and a `(` this `)`
			// closes. Popped whole, `echo $((true)<<EOF)` opened a document
			// the reader was sure of, and the commit after it ran in bash,
			// zsh and sh (US-112, Gate 7 round 7, security B1).
			s.stack[len(s.stack)-1], s.doubt = map[byte]byte{inArithmetic: '(', inSubArith: inSub}[top], true
			return i
		}
		s.pop()
		if top != inParens {
			if top == inSubArith {
				s.ended, s.closed = i+1, top
			}
			return i + 1
		}
	}
	return i
}

// quote reads a quote c that opens a string.
func (s *documentScan) quote(c, top byte) {
	// In a `${...}` within a double-quoted string, bash reads a `'` as a
	// quote and zsh as a character, so the two end the string apart: in
	// `echo "${x:-'}"'}"<<EOF'`, zsh opens no document and runs the lines
	// after it (US-112, Gate 7 round 6, security B3). The test is for any
	// double quote open below, which can only mark more lines unsure.
	if c == '\'' && top == '}' && slices.Contains(s.stack, '"') {
		s.doubt = true
		if s.plain {
			return
		}
	}
	s.push(c)
}

// command reads the character at i where a command can stand, or inside an
// array's words.
func (s *documentScan) command(line string, i int) int {
	top := s.top()
	switch c := line[i]; {
	case c == '(' || c == ')':
		return s.parenthesis(line, i, top)
	case c == '#' && (i == 0 || strings.IndexByte(wordStarts, line[i-1]) >= 0):
		// After the `)` that closes a substitution, the `#` is a character
		// of the word: read as a comment, the `'` after `echo $(true)#` was
		// not seen, and a `<<` in the string it opens hid the lines after
		// it from every rule (US-112, Gate 7 round 6, security B1). After
		// an array's, bash and sh read a character, `a=(x)#y` being the
		// string `(x)#y`, and zsh a comment.
		if s.ended != i-1 {
			return len(line)
		}
		s.doubt = s.doubt || s.closed == inArray
	case len(s.stack) > 0 && caseWord(line, i):
		// A `case` pattern's `)` closes the substitution or the subshell
		// here, and not in the shell; the frames after it are guesses.
		s.doubt = true
		return i + 3
	case top != inArray && strings.HasPrefix(line[i:], "<<"):
		d, n, ok := delimiterAfter(line[i+2:])
		if ok {
			s.out = append(s.out, d)
			s.depth = append(s.depth, len(s.stack))
			if s.floor < 0 {
				s.floor = len(s.stack)
			}
		}
		return i + 1 + n
	}
	return i
}

// parenthesis reads a `(` or a `)` at i where a command can stand, or inside
// an array's words, and returns the index of the last character it read.
func (s *documentScan) parenthesis(line string, i int, top byte) int {
	switch {
	case line[i] == ')':
		if top == '(' || top == inSub || top == inArray {
			if top != '(' {
				s.ended, s.closed = i, top
			}
			s.pop()
		}
	case top == inArray || i > 1 && line[i-1] == '=' && strings.IndexByte(wordStarts, line[i-2]) < 0:
		// `name=(` and `name+=(` open an array, whose parentheses are
		// counted; `=(` at a word's start is zsh's process substitution.
		s.push(inArray)
	case i > 0 && strings.IndexByte("<>=", line[i-1]) >= 0:
		s.push(inSub)
	case strings.HasPrefix(line[i:], "(("):
		s.push(inArithmetic)
		return i + 1
	default:
		s.push('(')
	}
	return i
}

// caseWord reports whether the word `case` starts at i.
func caseWord(line string, i int) bool {
	return strings.HasPrefix(line[i:], "case") && (i == 0 || strings.IndexByte(wordStarts, line[i-1]) >= 0) &&
		(i+4 == len(line) || line[i+4] == ' ' || line[i+4] == '\t')
}

// wordStarts are the characters a word starts after, where a `#` starts a
// comment: a blank, a newline, and each operator's. The shell starts one
// nowhere else: after `{`, `}` or a carriage return the `#` is a character
// of a word, and read as a comment, `echo {#;git commit -m x` and `echo
// x<CR>#;git commit -m x` hid a commit bash, zsh and sh all ran (US-112,
// Gate 7 round 5).
const wordStarts = " \t\n;&|()<>"

// delimiterAfter is the delimiter named by rest, the text after a `<<`, and
// how much of rest it read. The word is read as the shell reads it: to a
// blank or an operator outside quotes, with each quote and escape followed
// and then taken off, `\\` a backslash and `$'...'` decoded. Cut at the
// first blank or operator before the quotes were followed, `<<'E;F'` named
// a delimiter E, and a line E after the real end hid the commands between
// (US-112, Gate 7 round 5). A `<<<` here-string has no body, and names none:
// the word stops at its third `<` before it starts.
//
// A delimiter holding a `$` or a backtick is one the reader is not sure of:
// bash reads `<<$"EOF"` as EOF and zsh as $EOF, and the shells keep a
// `$(...)` whole, which this does not read.
func delimiterAfter(rest string) (delimiter, int, bool) {
	var d delimiter
	word, dash := strings.CutPrefix(rest, "-")
	word = strings.TrimLeft(word, " \t")
	start := len(rest) - len(word)
	var b strings.Builder
	var q byte
	i := start
	for ; i < len(rest) && (q != 0 || strings.IndexByte(" \t;&|<>()", rest[i]) < 0); i++ {
		switch c := rest[i]; {
		case c == q:
			q = 0
		case q == '\'':
			b.WriteByte(c)
		case c == '\\' && i+1 < len(rest) && (q == 0 || strings.IndexByte("\\\"$`", rest[i+1]) >= 0):
			i++
			b.WriteByte(rest[i])
		case q == 0 && (c == '\'' || c == '"'):
			q = c
		case q == 0 && strings.HasPrefix(rest[i:], "$'"):
			var value string
			value, i = ansiC(rest, i+2)
			b.WriteString(value)
		default:
			b.WriteByte(c)
		}
	}
	i = min(i, len(rest))
	raw := rest[start:i]
	d.word, d.dash = b.String(), dash
	d.quoted = strings.ContainsAny(raw, `'"\`)
	d.unsure = strings.ContainsAny(strings.ReplaceAll(raw, "$'", ""), "$`")
	return d, i, i > start
}

// hereString reports whether a line opens a PowerShell here-string, with the
// line before the marker and the quote that closes it.
//
// Left as it was, so the released reading calls what the released tool called;
// header is the strict test beside it.
func hereString(line string) (opener, quote string, ok bool) {
	trimmed := strings.TrimRight(line, " \t\r")
	for _, q := range []string{"'", `"`} {
		if before, ok0 := strings.CutSuffix(trimmed, "@"+q); ok0 {
			return before, q, true
		}
	}
	return "", "", false
}

// header reports whether a line opens a here-string in the shell that will run
// the command, with the line before the marker and the quote that closes it.
//
// Bash has no here-string: there `@'` is an `@` and an ordinary quote, and a
// command wrapped in two of them ran while the classifier read the whole of it
// as a document. PowerShell has one only where the marker starts a token, which
// startsAToken settles. Under released neither test applies and any line ending
// in the marker opens a document, in either shell, as it did before.
func header(line string, powerShell, released bool) (opener, quote string, ok bool) {
	opener, quote, ok = hereString(line)
	if released {
		return opener, quote, ok
	}
	if !ok || !powerShell || !startsAToken(line) {
		return "", "", false
	}
	return opener, quote, true
}

// startsAToken reports whether the `@` of the marker a line ends in begins a
// token, which is the only place PowerShell reads a here-string header.
//
// The last two characters are all the released test looks at, and five line
// endings are not a header to PowerShell. Four are settled here: the closing
// quote of an ordinary string, a marker inside a string, one inside a comment,
// and one glued to a bare word. The fifth, a marker whose quote a backtick
// escapes, is withoutEscapes's, which has taken it out before this is asked.
//
// The line is read for the lexer's quotes and for the comment opensAComment
// has -- a second definition of the lexer's and not that one, as the comment
// there says -- and no further. The lexer reads a line at commands.go:163-194;
// there is no arm here for the backtick, for `$(`, for `${` or for the block
// comment it opens at `<#` (:183). A marker after one of those is still taken
// for a header, and what follows it is still skipped as a document. Nothing
// before this line is read either: a string or a comment opened further up is
// not read yet, so such a marker is still taken for a header here, as it was
// before.
func startsAToken(line string) bool {
	trimmed := strings.TrimRight(line, " \t\r")
	at := len(trimmed) - 2
	var inSingle, inDouble bool
	for i := range at {
		switch c := trimmed[i]; {
		case inSingle:
			inSingle = c != '\''
		case inDouble:
			inDouble = c != '"'
		case c == '\'':
			inSingle = true
		case c == '"':
			inDouble = true
		case opensAComment(trimmed, i):
			return false
		}
	}
	if inSingle || inDouble {
		return false
	}
	// What may stand in front of the marker. Deliberately short: a character
	// left out only means the released reading answers for that line, where a
	// character wrongly let in would make a false header of a bare word.
	return at == 0 || strings.IndexByte(" \t=;|&({,", trimmed[at-1]) >= 0
}

// opensAComment reports whether the byte at i begins a comment, which a `#` does
// only where a token starts. Taken anywhere, `echo a#b @'` stopped being a
// header and the body its closing line pipes to iex was hidden behind the raw
// marker.
//
// A token starts after a line break or a space, and after the characters
// startsAToken already takes a marker to start after: read as white space only,
// `echo x;# @'` was not a comment, its apostrophe was counted as a delimiter,
// and withoutEscapes deleted a real quote further down.
//
// This is a second definition of the rule the lexer keeps in `started`
// (commands.go:192), not a reading of that one, and measured the two disagree
// both ways. The set below opens a comment after `,` and `=` where the lexer
// does not, so `echo a,# @'` and `$a =# @'` are declined as headers and
// the raw marker's quote swallows the tail: they are NOT closed, though `;#`,
// `|#`, `&#`, `(#` and `{#` are. It does not open one after `)` or `}` where
// the lexer does (endCommand clears `started`), so `echo (1)# @'` is taken for
// a header and its body skipped as a document.
//
// Matching the sets is not the fix, and not one line: adding `)` and `}` here
// gains refusals and gives some up. `echo ${x}# @'` over a commit is refused
// now and would stop being refused, because the lexer's `${` arm leaves a
// token started, so to it the `#` is no comment, and a header declined leaves
// the raw marker whose quote then swallows the tail. Over one corpus of 43,800
// shapes it turned 438 from allowed to refused and 144 the other way. The
// monotone fix is to give a declined header what the unclosed branch in
// withoutDocuments already does -- drop the marker and read the tail twice --
// so that declining one can never hide what follows. That is a change of its
// own.
func opensAComment(text string, i int) bool {
	return text[i] == '#' && (i == 0 || strings.IndexByte(" \t\r\n=;|&({,", text[i-1]) >= 0)
}

// withoutEscapes takes PowerShell's escape character out of a command, leaving
// what it escaped.
//
// A backtick escapes the character after it, so a quote behind one is a
// character of the word and not a delimiter: deleting the backtick alone left a
// live quote, and it swallowed the command on the next line. The two are read
// together, so a doubled backtick cannot reach the quote after it.
//
// Whether a backtick escapes at all turns on what the quotes before it opened,
// so the quotes counted are the ones that are delimiters. A quote inside a
// comment or inside a double-quoted string is a character like any other:
// counted, the apostrophe of a line `# @'` inverted every quote after it, and a
// backtick further down then deleted a delimiter that was real, which left the
// commit after it inside a quoted word and hid it.
func withoutEscapes(command string) string {
	if strings.IndexByte(command, '`') < 0 {
		return command
	}
	// PowerShell reads a carriage return and a newline as one end of line, so
	// a backtick before the two continues the line as one before a newline
	// does.
	command = strings.ReplaceAll(command, "`\r\n", "`\n")
	var b strings.Builder
	b.Grow(len(command))
	var inSingle, inDouble, inComment bool
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case inComment:
			// Nothing in a comment runs and nothing in one is escaped.
			inComment = c != '\n'
		case inSingle:
			// Inside a single-quoted string PowerShell escapes nothing, so there
			// the backtick goes and the quote after it still closes the string:
			// taking that quote off paired the quotes around a live command and
			// hid it.
			inSingle = c != '\''
		case c == '`':
			if i++; i < len(command) && strings.IndexByte("'\"`", command[i]) < 0 {
				b.WriteByte(escapedAs(command[i]))
			}
			continue
		case c == '\'' && !inDouble:
			inSingle = true
		case c == '"':
			inDouble = !inDouble
		case !inDouble && opensAComment(command, i):
			inComment = true
		}
		if c != '`' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// escapedAs is what withoutEscapes writes for a character a backtick escapes:
// the character, but for the end of a line. A backtick there continues the
// command on the next line, as a blank between its words: left as a newline,
// it ended the command, and these two lines committed unchecked (US-112,
// Gate 7 round 4, security note 6):
//
//	git `
//	commit -m x
//
// Inside a string the blank stands in its text, where it changes no command.
func escapedAs(c byte) byte {
	if c == '\n' || c == '\r' {
		return ' '
	}
	return c
}

// runsAScript reports whether a command on this line could run the text it is
// handed, so that a here-document going to it is a program and not a document.
// The programs are what count, read with their quoting: every word on the line
// counted, so a review whose note said "the error source is lost" handed its
// document to `source`, and a table row in it that said `git commit` was a
// commit.
func runsAScript(line string, reading assignments) bool {
	for _, words := range lexUnder(line, false, reading).commands {
		for len(words) > 0 && reading.is(words[0]) {
			words = words[1:]
		}
		// Every reading: in `strace -J 1 python3 <<'X'` the interpreter is
		// the program of the second (security, round 5, N3).
		for _, run := range everyReading(program(words, reading)) {
			if readsItsInput(run) {
				return true
			}
		}
	}
	return false
}

// readsItsInput reports whether a reading of a command could run what it is
// fed as a program.
func readsItsInput(run invocation) bool {
	if run.shell || run.piped {
		return true
	}
	if len(run.words) == 0 {
		return false
	}
	switch base(run.words[0]) {
	case "fish", "eval", "source", ".", "iex", "invoke-expression",
		"python", "python3", "perl", "ruby", "node", "deno", "bun", "php":
		return true
	case "awk", "gawk", "mawk", "nawk":
		// Its program from a file, as in `gawk -f /dev/stdin <<'EOF'`, which
		// ran the document; fed data, as in `awk '{print $1}' <<EOF`, the
		// document is one. Asked as awk, since the reader names only awk and
		// gawk of the family.
		return tookItsProgramElsewhere(slices.Concat([]string{"awk"}, run.words[1:]))
	}
	return namesAShell(run.words)
}

// namesAShell reports whether a word after the first of a command could be a
// shell it runs.
func namesAShell(words []string) bool {
	// Behind a wrapper program does not know, the shell is still a word of
	// its own: `firejail sh <<EOF`, `firejail /bin/sh <<EOF`. Only a word
	// that could be the program counts, not a flag's value, as in
	// `shellcheck -s bash`, and not a relative path: the security
	// reviewer's note "hooks exec via /bin/sh" is one word ending in sh,
	// and it ran the review as commands, as `tee completions/zsh` did.
	for i := 1; i < len(words); i++ {
		w := words[i]
		if strings.HasPrefix(words[i-1], "-") || strings.Contains(w, "/") && !isAbsolute(w) {
			continue
		}
		switch base(w) {
		case "sh", "bash", "zsh", "dash", "ksh", "fish", "pwsh", "powershell",
			// The interpreters readsItsInput names: `xyz python3 <<'X'` runs
			// the document as `firejail sh <<EOF` does (security, round 5, N3).
			"python", "python3", "perl", "ruby", "node", "deno", "bun", "php":
			return true
		}
	}
	return false
}

// segments splits a command line into the pieces that run on their own. It does
// not understand quoting well enough to be a shell, and does not need to: a
// separator hidden inside quotes makes one segment out of two, which can only
// make this notice more, never less.
func segments(command string) []string {
	return splitSegments(command, false)
}

// pathText is a command as the path rules split it. They split it by its text,
// not by the shell's grammar, so a `(`, `)` or `;` that is an argument, quoted
// or escaped as find's are, ended the command there: in `find . \( -name active
// \) -delete` the -delete was a command of its own, and nothing was deleted, as
// read. A line continued with a backslash is one line. PowerShell escapes with
// a backtick, which Inspect has already taken out.
func pathText(text string, powerShell bool) string {
	return pathTextIn(text, powerShell, false)
}

// pathTextIn is pathText, and, where inWords is set, with `$SUB` left for a
// substitution inside a word too (gluedIn). It adds no separator, so its
// segments and their words line up with pathText's one for one.
func pathTextIn(text string, powerShell, inWords bool) string {
	if !powerShell {
		text = escapedSeparators.Replace(text)
	} else {
		text = locationCalls.ReplaceAllString(text, "${1}$$PWD")
	}
	return gluedIn(shortMagic(text), inWords)
}

// locationCalls are PowerShell's names for where it is, in parentheses, which
// split as the path rules split a command were a word `(Get-Location` and a
// command `)`: `Remove-Item -Recurse (Get-Location)`. `$(Get-Location)` is
// gluedIn's.
var locationCalls = regexp.MustCompile(`(?i)(^|[^$])\((?:get-location|gl|pwd)\)(?:\.path)?`)

// shortMagic is a command with git's long pathspec magic written the short way,
// which has no parenthesis for the command to be split at: `git stash push --
// ':(exclude)build' src` was a stash of `:(exclude` alone, and src a command of
// its own. Only exclude is kept, as `!`; `:(top)` left as `:` is the top, as `:/`
// is.
func shortMagic(text string) string {
	var b strings.Builder
	for {
		i := strings.Index(text, ":(")
		if i < 0 {
			break
		}
		j := strings.IndexByte(text[i:], ')')
		if j < 0 {
			break
		}
		magic := text[i+2 : i+j]
		if strings.Trim(magic, "abcdefghijklmnopqrstuvwxyz,:=_-") != "" {
			// Not magic: what is between the parentheses stays as it is.
			b.WriteString(text[:i+2])
			text = text[i+2:]
			continue
		}
		exclude := false
		for name := range strings.SplitSeq(magic, ",") {
			exclude = exclude || name == "exclude"
		}
		b.WriteString(text[:i+1])
		if exclude {
			b.WriteByte('!')
		}
		text = text[i+j+1:]
	}
	b.WriteString(text)
	return b.String()
}

// gluedIn is a command with each substitution taken out of the word it is
// written in, and read after the command as a subshell of its own. Split where
// it stands, `rm $(pwd)/.sdlc/state/active` was a command called `rm` and one
// called `/.sdlc/state/active`. At the start of a word it leaves `$SUB`, which
// is somewhere, not the root of the disk; inside a word, nothing, or `$SUB` too
// where inWords is set. PowerShell's backticks are gone by now, so there only
// `$(` is one. The find expression reader sets inWords, so that a substitution
// partway through a word still reads as a word the shell fills in rather than
// vanishing; the path rules leave it as nothing, which is what they have
// always done, and ask the other reading only for a copy's sources (cutWords).
func gluedIn(text string, inWords bool) string {
	var b strings.Builder
	var inner []string
	for i := 0; i < len(text); {
		body, end := substitutionAt(text, i)
		if end < 0 {
			b.WriteByte(text[i])
			i++
			continue
		}
		if i == 0 || startsAWord(text[i-1]) || isQuote(text[i-1]) && (i == 1 || startsAWord(text[i-2])) {
			// `pwd` is where the command is, which the shell calls $PWD.
			if hereIs(body) {
				b.WriteString("$PWD")
			} else {
				b.WriteString("$SUB")
			}
		} else if inWords {
			b.WriteString("$SUB")
		}
		inner = append(inner, gluedIn(body, inWords))
		i = end
	}
	for _, in := range inner {
		b.WriteString("\n(" + in + ")")
	}
	return b.String()
}

// hereIs reports whether a substitution's command prints where the command is:
// `pwd`, `pwd -L` or `pwd -P`, and PowerShell's Get-Location and its aliases.
func hereIs(body string) bool {
	switch strings.ToLower(strings.Join(strings.Fields(body), " ")) {
	case "pwd", "pwd -l", "pwd -p", "get-location", "gl", "(get-location).path", "$pwd", "$pwd.path":
		return true
	}
	return false
}

// substitutionAt is the command inside a `$(...)` or a backquoted one that
// starts at i, and where the substitution ends; -1 when none starts there or it
// is never closed.
func substitutionAt(text string, i int) (string, int) {
	switch {
	case strings.HasPrefix(text[i:], "$("):
		depth := 0
		for j := i + 1; j < len(text); j++ {
			switch text[j] {
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					return text[i+2 : j], j + 1
				}
			}
		}
	case text[i] == '`':
		if j := strings.IndexByte(text[i+1:], '`'); j >= 0 {
			return text[i+1 : i+1+j], i + j + 2
		}
	}
	return "", -1
}

// startsAWord reports whether what follows c is the start of a word. An option's
// value glued to its name, as in `of=$(pwd)/x`, needs nothing of its own: the
// whole word is a spelling, and the path in it is found where it ends.
func startsAWord(c byte) bool {
	return strings.IndexByte(" \t\r\n;&|()<>", c) >= 0
}

func isQuote(c byte) bool {
	return c == '"' || c == '\''
}

// escapedSeparators are the characters splitSegments ends a command at, as an
// argument. A `(` is not one of them. Quotes are not followed, so `\\;` is read
// as it reaches a shell inside double quotes, find's `\;`; where it stands
// outside them, addHandedReadings reads the separator. A backslash before a
// carriage return and a newline is taken out with them, which reads `rm
// .sdlc/sta\<CR><LF>te/active` as the lock's directory; the shell reads an
// escaped carriage return and a newline there, which addWordReadings reads.
var escapedSeparators = strings.NewReplacer(
	"\\\r\n", "", "\\\n", "",
	`\)`, " ", `\;`, " ", `\|`, " ", `\&`, " ",
	`')'`, " ", `';'`, " ", `'|'`, " ", `'&'`, " ",
	`")"`, " ", `";"`, " ", `"|"`, " ", `"&"`, " ",
)

// findSeparators is escapedSeparators' sibling: it leaves each hidden separator
// as a marker instead of a space, so the find expression reader sees where a
// group or an -exec command ends. A closing parenthesis becomes markClose, an
// -exec terminator markSemi, and `|` and `&` their own markers. An escaped one
// is a word of its own; a quoted one keeps its quotes, because this replacer
// does not know whether they are quotes to the shell that reads them, and the
// reader's quote tracker has to see them to say.
// findSpelling, not pathText, uses it; see findSpelling.
var findSeparators = strings.NewReplacer(
	"\\\r\n", "", "\\\n", "",
	`\)`, " \x1c ", `\;`, " \x1d ", `\|`, " \x1e ", `\&`, " \x1f ",
	`')'`, "'\x1c'", `';'`, "'\x1d'", `'|'`, "'\x1e'", `'&'`, "'\x1f'",
	`")"`, "\"\x1c\"", `";"`, "\"\x1d\"", `"|"`, "\"\x1e\"", `"&"`, "\"\x1f\"",
)

// findSpelling is pathText's sibling for the find expression reader: the same
// pipeline, so that its text is cut into the commands pathText's is, but with
// each separator the shell hid from find left as a marker (findSeparators) and
// a substitution inside a word left as `$SUB` (gluedIn). A raw marker byte in
// the command is replaced by U+FFFD first, so a marker can only come from the
// replacer and never from the command. PowerShell has no escaped separators,
// so there this is pathText.
//
// pathText and findSpelling change together: a change to one not made to the
// other shows as the two texts not lining up command for command, which the
// reader answers with "cannot follow" for every find in the command.
func findSpelling(text string, powerShell bool) string {
	if powerShell {
		return pathText(text, powerShell)
	}
	text = strings.Map(func(r rune) rune {
		if r >= markClose && r <= markAmp {
			return '\uFFFD'
		}
		return r
	}, text)
	return gluedIn(shortMagic(findSeparators.Replace(text)), true)
}

// markedSegments is segments with where each subshell opens and closes left on
// the front of the segment after it: `(` for a subshell or a `$(`, `)` for its
// end, and a backtick for either end of a backtick substitution.
func markedSegments(command string) []string {
	return splitSegments(command, true)
}

// subshellMarks takes markedSegments' marks off the front of a segment, and
// counts the subshells they open and close before it. ticked is whether a
// backtick substitution is open.
func subshellMarks(marked string, ticked *bool) (segment string, opens, closes int) {
	for {
		marked = strings.TrimLeft(marked, " \t")
		if marked == "" {
			return "", opens, closes
		}
		switch c := marked[0]; {
		case c == '(' || c == '`' && !*ticked:
			*ticked = *ticked || c == '`'
			opens++
		case c == ')' || c == '`':
			*ticked = *ticked && c != '`'
			if opens > 0 {
				opens--
			} else {
				closes++
			}
		default:
			return marked, opens, closes
		}
		marked = marked[1:]
	}
}

func splitSegments(command string, marked bool) []string {
	sub, tick, end := "\n", "\n", "\n"
	if marked {
		sub, tick, end = "\n(", "\n`", "\n)"
	}
	// `>|` is a redirect that overwrites, not a pipe, and read as a pipe it
	// left the file it writes as a command of its own. `>&` and `&>` are
	// redirects too, and are taken as one before a lone `&` is.
	//
	// A lone `&` ends a command as `;` does: the shell's background operator,
	// and PowerShell's call operator in front of one. Neither split, `true &
	// git commit` was a command called `true`, and `& git commit` one called
	// `&`, and the commit gate knew neither.
	replacer := strings.NewReplacer(
		">|", ">", ">&", ">", "&>", ">",
		"&&", "\n", "||", "\n", ";", "\n", "|", "\n", "&", "\n", "`", tick, "$(", sub, ")", end,
	)
	var out []string
	for line := range strings.SplitSeq(replacer.Replace(command), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// parse splits one segment into its words, the targets of its redirections, and
// the names of any environment assignments in front of the command.
func parse(segment string, reading assignments) (words, redirects, assigns []string) {
	fields := spacedFields(segment)
	leading := true
	for i := 0; i < len(fields); i++ {
		f := unquote(fields[i].text)
		switch {
		case fields[i].op && f == ">":
			j, ok := targetOf(fields, i)
			if ok {
				redirects = append(redirects, unquote(fields[j].text))
			}
			i = j
		case fields[i].op:
			i, _ = targetOf(fields, i)
		case reading.is(f) && (leading || exporting(words)):
			name, _, _ := strings.Cut(f, "=")
			if a, ok := readAssignment(f); ok {
				name = a.name
			}
			assigns = append(assigns, name)
		default:
			leading = false
			words = append(words, f)
		}
	}
	return words, redirects, assigns
}

// targetOf is the index of the field the redirect at i names: the first after
// it with something left once its quotes are gone, or the one after it where
// none has. Quotes are not followed, so in `eval echo x '>'
// .sdlc/state/tests.lock`, which eval runs as the redirect it spells, the
// field after the `>` was the quote that closes it, and the lock was a word
// (US-112, Gate 7). wordFields and fieldWords skip the same fields.
//
// Another redirect is never the target: it is the end of this one, and ok is
// false, with the index of the field before it, so the caller reads it next as
// the redirect it is. Taken as the target, it consumed the real redirect after
// a quoted operator, and the file that redirect writes was read as a word: `:
// '>' >.sdlc/state/tests.lock` emptied the lock, met by no rule (security, US-112
// Gate 7, B2). ok is false too where the redirect is the last field.
func targetOf(fields []field, i int) (int, bool) {
	for j := i + 1; j < len(fields); j++ {
		switch {
		case fields[j].op:
			return j - 1, false
		case unquote(fields[j].text) != "":
			return j, true
		}
	}
	return i + 1, i+1 < len(fields)
}

// A field is one word of a segment as spacedFields splits it, and where in the
// segment it starts. op is set on a redirect operator, `>` or `<`.
type field struct {
	text string
	at   int
	op   bool
}

// spacedFields splits a segment at white space, with each redirect operator
// (`>>`, `>`, `<`) a field of its own, as `>` or `<`. A descriptor number
// written against the operator is part of the redirect and no word of the
// command: a run of digits that starts a word and is followed at once by the
// operator is dropped, wherever on the line the redirect stands.
//
// It reads more redirects and more blanks than the shell does, on purpose, so
// that a string a later eval or shell runs is read as that shell reads it: a
// `>` inside quotes or after a backslash is a redirect all the same, and a
// backslash before a blank is read as the blank, in an ordinary command too,
// where the shell keeps the blank in the word. Kept as a field of its own, that
// backslash stood between a `>` and its file, and `eval echo\ x\ \>\
// .sdlc/state/tests.lock`, which eval runs as the redirect it spells, wrote a
// file named `\` (US-112, Gate 7). Either can only add a redirect's target or
// split a word, and a word split is still read.
//
// A `<` the shell reads as a character is not a redirect here, and any other
// character after a backslash is one of the word, as the lexer reads them
// (readQuoting). A `<` is the one operator whose target is read by no rule, so
// read as a redirect, `rm '<' .sdlc/state/tests.lock` and `rm \<
// .sdlc/state/tests.lock` hid the lock from every rule while the shell
// removed it; and `\\` read as a backslash before whatever came next made the
// second backslash escape it (US-112, Gate 7). Quotes are followed for that
// alone: a blank inside them still ends a field.
func spacedFields(segment string) []field {
	var out []field
	start, afterSpace, skip := -1, true, false
	var quote rune
	flush := func(end int) {
		if start >= 0 {
			out = append(out, field{text: segment[start:end], at: start})
			start = -1
		}
	}
	for i, r := range segment {
		switch {
		case skip:
			// The second `>` of `>>`, which is one operator, or the character
			// a backslash makes one of the word.
			skip = false
		case r == '>' || r == '<' && quote == 0:
			if start >= 0 && afterSpace && strings.Trim(segment[start:i], "0123456789") == "" {
				start = -1
			}
			flush(i)
			out = append(out, field{text: string(r), at: i, op: true})
			skip = r == '>' && strings.HasPrefix(segment[i+1:], ">")
			afterSpace = false
		case unicode.IsSpace(r):
			flush(i)
			afterSpace = true
		case r == '\\' && i+1 < len(segment) && (segment[i+1] == ' ' || segment[i+1] == '\t'):
			flush(i)
		case start < 0:
			start = i
			quote, skip = fieldQuote(segment, i, r, quote)
		default:
			quote, skip = fieldQuote(segment, i, r, quote)
		}
	}
	flush(len(segment))
	return out
}

// fieldQuote is the quote left open after r, the character at i, where quote was
// open before it, and whether r is a backslash that makes the character after
// it one of the word: outside quotes any but a `>` or a newline, and inside
// double quotes `"`, `\`, `$` and a backtick.
func fieldQuote(segment string, i int, r, quote rune) (rune, bool) {
	switch {
	case r == '\\' && i+1 < len(segment):
		next := rune(segment[i+1])
		return quote, quote == 0 && !strings.ContainsRune(">\r\n", next) ||
			quote == '"' && strings.ContainsRune("\"\\$`", next)
	case r == quote:
		return 0, false
	case quote == 0 && (r == '\'' || r == '"'):
		return r, false
	}
	return quote, false
}

// nameRune is what a shell allows in an environment variable's name.
func nameRune(r rune) bool {
	return r == '_' ||
		r >= 'A' && r <= 'Z' ||
		r >= 'a' && r <= 'z' ||
		r >= '0' && r <= '9'
}

// exporting reports whether the words so far are a command that takes
// NAME=VALUE arguments, so that `export SDLC_ENFORCE=0` is read the same way as
// `SDLC_ENFORCE=0 something`.
func exporting(words []string) bool {
	if len(words) == 0 {
		return false
	}
	switch base(words[0]) {
	case "export", "set", "declare", "typeset", "env", "setenv":
		return true
	}
	return false
}

// isGit reports whether a command runs git, or hub, which hands git its words.
func isGit(words []string) bool {
	return len(words) > 0 && (base(words[0]) == "git" || base(words[0]) == "hub")
}

func hasWord(words []string, want string) bool {
	return slices.Contains(words, want)
}

// loopState reports whether a word names something the loop owns.
//
// It is matched by shape rather than by a list of exact paths, so that it
// covers every story rather than only the one being worked on, and so that an
// absolute path, a "./" prefix or a Windows separator lands in the same place.
// A scratch file inside a story's directory is not loop state: the file-writing
// rules already allow those, and a shell rule that disagreed with them would be
// a rule nobody could follow.
func loopState(word string) (string, bool) {
	// Folded, as the file-writing rules are: `.SDLC/state/active` and
	// `.sdlc/ﬆate/active` are the same file on macOS and Windows, and every
	// comparison below is against a lower-case name.
	p := pathrules.Fold(strings.TrimPrefix(clean(word), "./"))
	if p == "" {
		return "", false
	}
	for _, own := range []string{loopStateDir, loopConfigFile, ".sdlc/claude-progress.json"} {
		if at(p, own) {
			return own, true
		}
	}
	// The directory itself, taken wholesale. Every path inside it was covered
	// and this was not, so `rm -rf .sdlc/state` was refused while `rm -rf
	// .sdlc` -- which destroys the same thing and more -- went through.
	if p == ".sdlc" || strings.HasSuffix(p, "/.sdlc") {
		return ".sdlc", true
	}
	// Every place the stories directory sits in the path is read:
	// `.sdlc/stories/US-1/y/.sdlc/stories/US-1` is a whole story directory,
	// though the first place names only a scratch file's directory.
	for rest := range cutsAt(p, ".sdlc/stories") {
		if storyOwned(rest) {
			return p, true
		}
	}
	return "", false
}

// storyOwned reports whether rest, what follows .sdlc/stories in a path, is
// the stories directory, a whole story directory, a review, the record, the
// trace, the decisions, HARDENING.md, a record promote kept or a gate document.
func storyOwned(rest string) bool {
	if rest == "" || !strings.Contains(rest, "/") {
		return true
	}
	_, tail, _ := strings.Cut(rest, "/")
	if strings.HasPrefix(tail, "reviews/") || tail == "reviews" || tail == model.RecordFile || tail == model.TraceFile ||
		tail == pathrules.Fold(model.DecisionsFile) || tail == pathrules.Fold(model.HardeningFile) {
		return true
	}
	// A kept record's directory, bare or anything in it (security F-7).
	for _, level := range model.Maturities {
		if l := pathrules.Fold(string(level)); tail == l || strings.HasPrefix(tail, l+"/") {
			return true
		}
	}
	_, ok := model.ArtifactByFile(tail)
	return ok
}

// protectedShellPaths are the human-owned paths the file-writing rules protect
// and loopState does not cover. Between the two, the shell refuses every path
// in policy.ProtectedPaths, and a test holds it to that: `Write` to CLAUDE.md was
// refused and `echo > CLAUDE.md` was not, and a rewritten contract, or a
// settings file that turns the hooks off, takes every gate after it with it.
// The instruction paths come from model, as the file tools' do, so the two
// lists cannot drift apart.
var protectedShellPaths = append([]string{".git"}, model.InstructionPaths...)

// protectedPath reports whether a word names one of them, or a path the
// configuration holds (the backlog, the review policy), folded as the filesystem
// folds it.
func protectedPath(word string, configured ...string) (string, bool) {
	p := pathrules.Fold(strings.TrimPrefix(clean(word), "./"))
	if p == "" {
		return "", false
	}
	for _, own := range protectedShellPaths {
		// A directory the word climbs back out of is not where it lands:
		// `$D/.agents/../.sdlc` is the loop's, and was refused as .agents.
		if at(p, pathrules.Fold(own)) && !climbsOutOf(p, own) {
			return own, true
		}
	}
	for _, held := range configured {
		if held != "" && at(p, pathrules.Fold(held)) {
			return held, true
		}
	}
	return "", false
}

// editors are the programs of the writers table that a person also runs only to
// read. withEditorRoute says how to read the file instead.
var editors = map[string]bool{
	"ex": true, "vi": true, "vim": true, "nvim": true, "emacs": true,
	"view": true, "rvim": true, "rview": true, "vimdiff": true, "gvim": true,
	"vim.tiny": true, "vim.basic": true, "vim.nox": true, "vim.gtk3": true, "nvi": true,
	"red": true, "emacs-nox": true, "kak": true,
}

// withEditorRoute adds to a refusal of an editor what to do for a read: `view
// REVIEW.md`, asked only to read it, was told to change the file by hand.
func withEditorRoute(f Finding, words []string) Finding {
	if len(words) > 0 && editors[base(words[0])] {
		f.Route += "; an editor can write the file, so it is refused whatever it is asked: to read the file, use " +
			"`cat` or a file tool"
	}
	return f
}

// protectedRoute is what a refusal of a protected path says to do. A running
// story keeps the policy it was cut from and no story lands a change to it, so an
// edit "outside a running iteration" says too little of where it has to go.
func protectedRoute(hit string, s State) string {
	if s.ReviewPolicy != "" && pathrules.Fold(hit) == pathrules.Fold(s.ReviewPolicy) {
		return "a person changes the review policy by hand, on trunk between stories, and a running story keeps " +
			"the copy it was cut from; to apply a change to this story, end the story, commit it on trunk and start " +
			"again; if what it says is wrong, stop and say what rather than editing it"
	}
	return "change it by hand outside a running iteration; if what it says is " +
		"wrong, stop and say what rather than editing it"
}

// heldEverywhere is the clause a refusal of one of the newer instruction
// paths ends with, saying why it is held wherever it is. The older names keep
// their words, which the released refusals print.
func heldEverywhere(hit string) string {
	switch hit {
	case "AGENTS.md":
		return "; Claude Code and other agent tools read it as instructions wherever it is"
	case "CLAUDE.local.md":
		return "; Claude Code reads it as instructions wherever it is"
	case ".agents":
		return "; Codex, Cursor, Copilot, Gemini CLI and other agent tools load skills from a .agents directory wherever it is"
	}
	return ""
}

// at reports whether p is the named path or something inside it, wherever the
// named path sits in p.
func at(p, want string) bool {
	_, ok := cutAt(p, want)
	return ok
}

// cutAt finds want as a whole path segment run inside p and returns what
// follows its first such place, without a leading slash.
func cutAt(p, want string) (string, bool) {
	for rest := range cutsAt(p, want) {
		return rest, true
	}
	return "", false
}

// cutsAt yields what follows each place want sits in p as a whole run of
// segments, without a leading slash. Every place counts: one search that
// stopped at the first `/<want>` let `a/.claudex/.claude/s` through, because
// that first match was not whole.
//
// Each yield is checked, because cutAt stops at the first value: a loop that
// went on would panic, and the hook fails open on a panic.
func cutsAt(p, want string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := 0; i+len(want) <= len(p); {
			j := strings.Index(p[i:], want)
			if j < 0 {
				return
			}
			j += i
			if rest, ok := wholeAt(p, j, len(want)); ok && !yield(rest) {
				return
			}
			i = j + 1
		}
	}
}

// wholeAt is what follows the n bytes at j in p, without a leading slash,
// where they are whole segments.
func wholeAt(p string, j, n int) (string, bool) {
	end := j + n
	if j > 0 && p[j-1] != '/' || end < len(p) && p[end] != '/' {
		return "", false
	}
	if end == len(p) {
		return "", true
	}
	return p[end+1:], true
}

func clean(word string) string {
	p := strings.ReplaceAll(unquote(word), "\\", "/")
	// A leading `\\` is a network path, and `\\?\` or `\\.\` a Windows device
	// path. Collapsed, `\\?\C:\proj` would name a directory on the current drive,
	// and the project's own files in it would pass for files outside it.
	head := ""
	if rest, ok := strings.CutPrefix(p, "//"); ok {
		head, p = "//", rest
	}
	// A doubled separator, or a `.` between two, is the same path to every
	// filesystem: `.sdlc//config.json` and `.sdlc/./state/active` are the loop's
	// own files. Compared as they were spelled, they matched no rule.
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	for strings.Contains(p, "/./") {
		p = strings.ReplaceAll(p, "/./", "/")
	}
	return head + strings.TrimSuffix(p, "/")
}

// unquote is a word as the shell hands it over: without its quotes, wherever
// they are in it. Only the ends were taken off, so `'.sdlc'/state/active` and
// `.sd"lc"/state/active` were no path the rules knew. `$'...'` is quoted too.
//
// Every quote the replacer takes out has `'` or `"` in it, so a word with
// neither is returned as it is. The replacer copies the word however little
// it changes, and clean asks this of every spelling of every word: on a 45 KB
// command that was 87 MB of copies, two fifths of what one Inspect allocated.
func unquote(f string) string {
	if !strings.ContainsAny(f, `'"`) {
		return f
	}
	return quotes.Replace(f)
}

var quotes = strings.NewReplacer(`$'`, "", `$"`, "", `"`, "", "'", "")

// base is the command a word runs, folded: on macOS and Windows `RM` and
// `rm.exe` find the same program as `rm`.
func base(word string) string {
	if word == "{}" {
		return word
	}
	word = pathrules.Fold(clean(word))
	if i := strings.LastIndex(word, "/"); i >= 0 {
		word = word[i+1:]
	}
	// `(sdlc unfreeze)` runs sdlc, whatever the parenthesis is stuck to.
	word = strings.TrimSuffix(strings.TrimLeft(word, "({!"), ".exe")
	// GNU tar installed beside the system's, and libarchive's bsdtar, are
	// tar under another name: read by no rule, `cd .. && gtar -xf p.tar`
	// filled the directory above, and `bsdtar -xf p.tar -C .` laid a
	// member over a protected file.
	if word == "gtar" || word == "bsdtar" {
		return "tar"
	}
	return word
}
