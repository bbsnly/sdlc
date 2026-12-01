// Package policy decides who may write where while a story is being worked on.
//
// This is the loop's separation of duties, and it is enforced here rather than
// asked for in a prompt. An instruction is advice; a rule is a rule.
//
// Every denial names the rule in one clause and then names the sanctioned route
// to the same end. "Denied" on its own makes an assistant retry, work around
// the hook, or give up -- all worse outcomes than the thing being prevented.
package policy

import (
	"strings"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/pathrules"
)

// codemapFile is the codebase map, which the agents that write beside a
// story's directory may also write.
const codemapFile = "CODEMAP.md"

// roleSDET is the test author, as NormalizeAgent names it.
const roleSDET = "sdet"

// Request is what is about to happen.
type Request struct {
	Tool    string // Write, Edit, MultiEdit, NotebookEdit
	Agent   string // the role asking; empty is the main conversation
	Path    string // repository-relative, slash-separated
	Outside bool   // the path resolves outside the repository
	// OtherCheckout is a path in another checkout of the repository nested in
	// this one, as a story's worktree is in the main checkout: its files are
	// that checkout's work, and no rule of this one's reaches them.
	OtherCheckout bool
	// ClaudeConfig is a path in the person's Claude Code configuration, as the
	// caller resolved it: ~/.claude, ~/.claude.json, or where Claude Code is
	// told to keep them instead.
	ClaudeConfig bool
	// AgentsConfig is a path in the person's ~/.agents, as the caller
	// resolved it: the folder other agent tools load skills from.
	AgentsConfig bool
	// AboveProject is a path in a directory above the project (the one it is
	// in, or one above that), or in the .claude directory of one, as the
	// caller resolved it. Which names there are instruction files is the
	// rule's to say.
	AboveProject bool
	Story        string // the story the iteration is on
	Tests        Tests  // what the freeze says about this path
	Backlog      string // the backlog file, as Path is; empty for none
	ReviewPolicy string // the review policy file, as Path is; empty for none
}

// Tests is the freeze, as it applies to one path. The caller works these out --
// from the project's configuration and the lock on disk -- so that the rules
// stay a decision table that can be read and tested on its own.
type Tests struct {
	IsTest   bool // the project's conventions say this path is a test
	Frozen   bool // this story's acceptance tests have been frozen
	Locked   bool // this exact file is part of the freeze
	AllowNew bool // configuration permits new test files after the freeze
}

// NormalizeAgent reduces an agent name to the bare role the rules are written
// against.
//
// The same agent arrives under three names depending on how it was installed:
// "sdlc:researcher" from the plugin, "sdlc-researcher" from a loose agent file,
// and "researcher" if someone renamed it. A rule that matched only one of them
// would silently stop enforcing when the install method changed, which is the
// worst way for a security control to fail.
func NormalizeAgent(name string) string {
	name = strings.TrimSpace(name)
	for _, prefix := range []string{"sdlc:", "sdlc-"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			return rest
		}
	}
	return name
}

// IsLoopRole reports whether an agent is one of the loop's own, under any of
// the names NormalizeAgent accepts. The main conversation is not.
func IsLoopRole(agent string) bool {
	switch role := NormalizeAgent(agent); role {
	case "researcher", roleSDET, "implementer", "bookkeeper":
		return true
	default:
		return model.IsReviewRole(role)
	}
}

// Verdict is the answer. An allowed verdict carries nothing else: there is
// nothing to say about a write that is fine.
type Verdict struct {
	Allowed bool
	Rule    string // the rule that refused, for the docs and the tests
	Reason  string // what the rule is, in one clause
	Route   string // the sanctioned way to achieve the same thing
	Code    string // the SDLC-E code, where the refusal has one
}

// Allowed is the verdict for the overwhelmingly common case.
var Allowed = Verdict{Allowed: true}

// Rule is one enforceable statement. Route is not optional: a rule that cannot
// say what to do instead is a rule that will be worked around.
type Rule struct {
	ID    string
	Route string
	// check returns the reason when the rule refuses, and "" when it does not.
	check func(Request) string
	// routeFor, where a rule has one, is the route for a request Route does
	// not fit, or "" for Route.
	routeFor func(Request) string
}

// ProtectedPaths are the paths nobody writes during an iteration. Configuration is the human's, and loop state is the CLI's:
// an assistant editing either can make the record say something that did not
// happen. The instruction paths are held at any depth (anyDepth); the rest at
// the root.
var ProtectedPaths = append([]string{
	".git",
	".sdlc/config.json",
	".sdlc/state",
	".sdlc/claude-progress.json",
}, model.InstructionPaths...)

// rootOnly is what write-protected-path held before the instruction paths
// were held at any depth; a refusal there keeps its words.
var rootOnly = []string{
	".git",
	".claude",
	"CLAUDE.md",
	".sdlc/config.json",
	".sdlc/state",
	".sdlc/claude-progress.json",
}

// Rules run in order, and the first refusal wins. The order is from the most
// general to the most specific, so that a message about who may write where
// never appears for a path nobody may write at all.
var Rules = []Rule{
	{
		// Ahead of write-outside-repository, so that the refusal says why this
		// outside path in particular is not written; and asked whether or not
		// the path reads as outside, because a link in the repository that
		// leads into ~/.claude is still the configuration.
		ID:    "claude-config-is-the-persons",
		Route: claudeConfigRoute,
		check: func(r Request) string {
			if !r.ClaudeConfig {
				return ""
			}
			return r.Path + " is the person's Claude Code configuration, which decides the hooks, plugins, " +
				"skills, agents and permissions every session runs under, so a session that wrote it could " +
				"change the rules it is held to"
		},
	},
	{
		// Asked, as the claude rule is, whether or not the path reads as
		// outside: a link in the repository that leads into ~/.agents is
		// still the person's.
		ID:    "agents-config-is-the-persons",
		Route: agentsConfigRoute,
		check: func(r Request) string {
			if !r.AgentsConfig {
				return ""
			}
			return r.Path + agentsConfigReason
		},
	},
	{
		// Ahead of write-outside-repository, so that the refusal says why
		// this outside file in particular is not written. Only while a story
		// is worked on: the person's own sessions write their instructions.
		ID:    "instructions-above-the-project",
		Route: aboveRoute,
		check: func(r Request) string {
			if !r.AboveProject || r.Story == "" || !instructionFile(r.Path) {
				return ""
			}
			return r.Path + aboveReason
		},
	},
	{
		ID:    "write-outside-repository",
		Route: "work inside the repository; if you need a file elsewhere, ask the user to create it",
		check: func(r Request) string {
			switch {
			case r.OtherCheckout:
				return "this path is in another checkout of this repository, nested in the one " +
					"this story is held in, and a file there is that checkout's work, not this story's"
			case r.Outside:
				return "this path is outside the repository, and the loop only governs " +
					"what it can review"
			}
			return ""
		},
		// The path is in the repository, so working inside it is not the answer:
		// the file is another story's.
		routeFor: func(r Request) string {
			if !r.OtherCheckout {
				return ""
			}
			return "the file belongs to another story's checkout; work in the checkout this session " +
				"holds, and leave that one to the session holding its story"
		},
	},
	{
		ID: "write-protected-path",
		Route: "configuration is yours to change by hand outside a running iteration, " +
			"and loop state changes through the sdlc command",
		check: func(r Request) string {
			name := anyDepth(r.Path)
			if pathrules.UnderAny(r.Path, rootOnly...) {
				return r.Path + " is protected while a story is being worked on: it is either " +
					"human-owned configuration or the loop's own record of what happened" +
					pathrules.CaseClause(r.Path, name)
			}
			if name == "" {
				return ""
			}
			return r.Path + " is protected while a story is being worked on: " + heldEverywhere(name) +
				pathrules.CaseClause(r.Path, name)
		},
	},
	{
		// The backlog is where the configuration says it is, so it cannot be in
		// ProtectedPaths. It says what the story must do and how much risk it
		// carries, and the commit gate reads its risk tier to decide whether a
		// person approves the commit: a story lowered to `low` mid-iteration
		// took that pause away.
		ID: "backlog-is-not-edited",
		Route: "if a story's acceptance criteria or risk tier are wrong, say which and stop; " +
			"the backlog is yours to change by hand outside a running iteration, and the " +
			"sdlc command records a story's status in it",
		check: func(r Request) string {
			if r.Backlog == "" || !pathrules.Under(r.Path, r.Backlog) {
				return ""
			}
			return r.Path + " is the backlog, which holds the acceptance criteria the tests are " +
				"held to and the risk tier that decides whether a person approves the commit"
		},
	},
	{
		// The reviewed party must not edit what its reviewers obey, so this is
		// ahead of the role rules and holds every agent.
		ID: "review-policy-is-not-edited",
		Route: "if the review policy is wrong, say what and stop; a person changes it by hand, on trunk between " +
			"stories, and a running story keeps the copy it was cut from; to apply a change to this story, end the " +
			"story, commit it on trunk and start again",
		check: func(r Request) string {
			if r.ReviewPolicy == "" || !pathrules.Under(r.Path, r.ReviewPolicy) {
				return ""
			}
			return r.Path + " is the review policy, which says what every reviewer of this story reports"
		},
	},
	{
		// Ahead of every role rule, so that every agent and the main
		// conversation meet the same rule for any story's trace (US-112,
		// AC-17). The words are shellpolicy's traceFinding's, which says the
		// same of a shell command; a change to one is made to both.
		ID: "trace-is-written-by-the-tool",
		Route: "there is nothing to record by hand: read it with `sdlc trace` and the story's id, and put " +
			"anything else you want kept in your hand-back",
		check: func(r Request) string {
			if !pathrules.SameName(fileAt(r.Path), model.TraceFile) {
				return ""
			}
			of := "this story"
			if story, _ := storySplit(r.Path); plainStory(story) {
				of = "story `" + story + "`"
			}
			return model.TraceFile + " is the loop's measurements of " + of + ", written by sdlc as it runs; " +
				"a measurement the assistant can write is not a measurement"
		},
	},
	{
		// Ahead of every role rule, as the trace's is: a story's decisions are
		// written from its record by `sdlc decide` alone, and a model that
		// could edit the file could unmake a decision it made (US-131 T-4).
		// shellpolicy's decisionsFinding says the same of a shell command.
		// A story's HARDENING.md is held by the same rule, with a route of its own:
		// it is written from the records by sdlc finding close, and an entry the
		// assistant could write or take out would decide what a person is told was
		// declined for the story's maturity (US-070 T-2).
		ID: "decisions-are-written-by-the-tool",
		Route: "record a decision with `sdlc decide <ID> --question ... --option ... --option ... --chosen ... " +
			"--reason ... --by <role>`, which writes this file again from the story's record",
		check: func(r Request) string {
			if pathrules.SameName(fileAt(r.Path), model.HardeningFile) {
				return r.Path + " lists the findings declined for the story's maturity, written from its gate records " +
					"by sdlc finding close, and an entry the assistant can write is not a record of a decline"
			}
			if !pathrules.SameName(fileAt(r.Path), model.DecisionsFile) {
				return ""
			}
			return r.Path + " is the loop's record of the decisions it made, written from the story's gate record " +
				"by sdlc decide, and a decision the assistant can rewrite is not a record of one"
		},
		routeFor: func(r Request) string {
			if pathrules.SameName(fileAt(r.Path), model.HardeningFile) {
				return "decline the finding with `sdlc finding close <gate> <role> <F-n> --declined --reason \"maturity: <level>\"`, " +
					"which writes this file again from the story's records"
			}
			return ""
		},
	},
	{
		ID: "frozen-test-is-not-edited",
		Route: "change the code until the test passes; if the test itself is wrong, " +
			"say which acceptance criterion it got wrong and stop: the person running " +
			"the session lifts the freeze with `/sdlc:unfreeze`, or `sdlc unfreeze --reason \"...\"`, which " +
			"puts the change on the record",
		check: func(r Request) string {
			// The SDET writes a correction (US-132 D-2): the lock still holds
			// the frozen bytes, so nothing it writes sticks until sdlc
			// refreeze, under checks the binary makes, or a person's unfreeze
			// takes it in.
			if !r.Tests.Locked || NormalizeAgent(r.Agent) == roleSDET {
				return ""
			}
			return r.Path + " is a frozen acceptance test. It was locked by content when " +
				"the test gate passed, and an agent that can edit its own tests will " +
				"eventually edit them -- which makes every gate after this one theatre"
		},
	},
	{
		ID: "no-new-test-after-the-freeze",
		Route: "say which case is missing and stop: the frozen files are frozen too, and " +
			"the person running the session can unfreeze and freeze again so the new " +
			"test is covered",
		check: func(r Request) string {
			// The SDET's new file is as its correction above, whatever the
			// setting, which still decides for every other agent.
			if !r.Tests.Frozen || !r.Tests.IsTest || r.Tests.Locked || r.Tests.AllowNew || NormalizeAgent(r.Agent) == roleSDET {
				return ""
			}
			return r.Path + " would be a new test file added after the freeze, which is " +
				"the freeze with extra steps: a test written now can be written to pass"
		},
	},
	{
		ID: "implementer-does-not-write-tests",
		Route: "make the existing tests pass; if they are wrong, say so rather than " +
			"changing them",
		check: func(r Request) string {
			if NormalizeAgent(r.Agent) != "implementer" || !r.Tests.IsTest {
				return ""
			}
			return "the agent that implements a story does not write its tests -- that " +
				"is the separation the loop is made of"
		},
	},
	{
		ID: "sdet-writes-tests-only",
		Route: "write the acceptance tests; the code that makes them pass comes next, " +
			"from sdlc:implementer. If this project keeps fixtures somewhere the " +
			"loop does not recognise, say which directory and stop: the person running " +
			"the session adds it to paths.tests in .sdlc/config.json, outside the iteration",
		check: func(r Request) string {
			if NormalizeAgent(r.Agent) != roleSDET || r.Tests.IsTest {
				return ""
			}
			if pathrules.UnderAny(r.Path, storyDir(r.Story), codemapFile) {
				return ""
			}
			return "the agent that writes the acceptance tests does not write the code " +
				"they are meant to fail against -- a test written beside its " +
				"implementation tests the implementation, not the criterion"
		},
	},
	{
		ID: "researcher-writes-analysis-only",
		Route: "keep to the story's own directory and CODEMAP.md, and persist the " +
			"analysis with `sdlc artifact write`; the tests come next, from " +
			"sdlc:sdet, and the code after that",
		check: func(r Request) string {
			if NormalizeAgent(r.Agent) != "researcher" {
				return ""
			}
			if pathrules.UnderAny(r.Path, storyDir(r.Story), codemapFile) {
				return ""
			}
			return "the analysis agent writes analysis, not code or tests"
		},
	},
	{
		ID: "reviewer-reviews",
		Route: "record the verdict with `sdlc review add <gate> <role> approve|block --important <n> --nits <n> --finding \"<important|nit> [path]: <text>\"`, " +
			"one --finding for each finding it counts, and say what is wrong rather than fixing it -- a reviewer that " +
			"changes the work is reviewing its own",
		check: func(r Request) string {
			role := NormalizeAgent(r.Agent)
			if !model.IsReviewRole(role) {
				return ""
			}
			// The story's own directory stays open, the way it is for every
			// other agent: a reviewer working something out on paper is not a
			// reviewer changing the work. The review itself still goes through
			// `sdlc review add`, which the rule below holds it to.
			if pathrules.UnderAny(r.Path, storyDir(r.Story)) {
				return ""
			}
			return "a reviewer does not write the work it is reviewing: " + role +
				" says what is wrong and somebody else changes it, which is the " +
				"separation that makes a review worth having"
		},
	},
	{
		ID: "bookkeeper-writes-the-retro-and-the-map",
		Route: "store the retro with `sdlc artifact write retro`; CODEMAP.md is the " +
			"only other thing this gate produces",
		check: func(r Request) string {
			if NormalizeAgent(r.Agent) != "bookkeeper" {
				return ""
			}
			if pathrules.UnderAny(r.Path, storyDir(r.Story), codemapFile) {
				return ""
			}
			return "the retro records what happened; it does not change it"
		},
	},
	{
		ID: "gate-record-is-written-by-the-tool",
		Route: "record outcomes with `sdlc gate <name> pass|fail --note \"...\"`; " +
			"the record is the loop's memory and every later gate reads it",
		check: func(r Request) string {
			// The record sdlc promote kept, everything kept beside it and the bare
			// directory too (security F-7): rewritten, it would change what the log
			// and the trace say the story was done with (US-070 T-3).
			if keptRecordPath(r.Path) {
				return r.Path + " is part of an earlier iteration's record, which sdlc promote kept when it raised " +
					"the story's maturity, and a record the assistant can rewrite is not a record"
			}
			if !pathrules.SameName(fileAt(r.Path), model.RecordFile) {
				return ""
			}
			return model.RecordFile + " is the loop's record of what happened, and a " +
				"record the assistant can edit is not a record"
		},
		routeFor: func(r Request) string {
			if keptRecordPath(r.Path) {
				return "leave it as it is: sdlc promote kept it, sdlc log and sdlc trace read it, and nothing else " +
					"writes there; put anything you want kept in your hand-back"
			}
			return ""
		},
	},
	{
		ID: "review-is-written-by-the-tool",
		Route: "run `sdlc review add <gate> <role> <verdict> --important <n> --nits <n> --finding \"<important|nit> [path]: <text>\"`, " +
			"one --finding for each finding it counts, and give it the review; " +
			"it records who reviewed what, and what they were looking at",
		check: func(r Request) string {
			if !inReviews(r.Path) {
				return ""
			}
			return "a review is part of a gate's record: it is written by sdlc, which " +
				"stamps it with the thing that was reviewed so that a later change " +
				"makes the approval stale instead of silently standing"
		},
	},
	{
		ID: "gate-artifact-is-written-by-the-tool",
		Route: "run `sdlc artifact write <name>` and give it the document -- " +
			"delegate to the agent whose gate it is rather than writing it yourself",
		check: func(r Request) string {
			artifact, ok := artifactAt(r.Path)
			if !ok {
				return ""
			}
			return artifact.File + " is a gate's own record and is written by sdlc, " +
				"not edited in place -- the same rule as every other piece of loop state"
		},
	},
	{
		ID: "orchestrator-delegates",
		// Not `sdlc stop`: ending the iteration turns every rule off, and
		// naming it here was the way round them all.
		//
		// A file that is not the story's work, a commit message or a note
		// for the person, is no agent's gate. Told only to delegate, the
		// conversation wrote it through the shell, which writes code as
		// readily; so the route names the one place such a file was always
		// allowed. Route is what is said where no story is named.
		Route: delegatesRoute(storiesDir + "/<ID>"),
		routeFor: func(r Request) string {
			if strings.TrimSpace(r.Story) == "" {
				return ""
			}
			return delegatesRoute(storyDir(r.Story))
		},
		check: func(r Request) string {
			// An agent that is not one of the loop's own is the main conversation
			// by other means. Keyed on the empty name alone, this rule sent the
			// conversation to Claude Code's general-purpose subagent, which no
			// rule here names, and the code got written anyway.
			if IsLoopRole(r.Agent) {
				return ""
			}
			if pathrules.UnderAny(r.Path, ".sdlc", codemapFile) {
				return ""
			}
			return "neither the main conversation nor an agent outside the loop writes " +
				"code or tests during an iteration; the gates exist so that each is done " +
				"by an agent that cannot see the others' reasoning"
		},
	},
}

// governedTools are the ones that write. Anything else is not this package's
// business, and saying so here keeps the rule from depending on how the hook
// happens to be configured.
var governedTools = map[string]bool{
	"Write":        true,
	"Edit":         true,
	"MultiEdit":    true,
	"NotebookEdit": true,
}

// Evaluate applies the rules in order.
func Evaluate(r Request) Verdict {
	if !governedTools[r.Tool] {
		return Allowed
	}
	if r.Path == "" && !r.Outside && !r.OtherCheckout {
		return Allowed
	}
	for _, rule := range Rules {
		if reason := rule.check(r); reason != "" {
			route := rule.Route
			if rule.routeFor != nil {
				if special := rule.routeFor(r); special != "" {
					route = special
				}
			}
			return Verdict{Rule: rule.ID, Reason: reason, Route: route}
		}
	}
	return Allowed
}

// Message is what the assistant reads when a write is refused: the rule, then
// the way to do what it was trying to do.
func (v Verdict) Message() string {
	if v.Allowed {
		return ""
	}
	code := ""
	if v.Code != "" {
		// Before the rule id, which every refusal ends with.
		code = " (" + v.Code + ")"
	}
	return v.Reason + ". Instead: " + v.Route + code + " [" + v.Rule + "]"
}

// artifactAt reports the gate artifact at this path, if there is one.
//
// Without this rule the loop has a hole exactly where it matters: the main
// conversation may write under .sdlc/ for its own bookkeeping, and the analysis
// lives under .sdlc/, so it could do Gate 2 itself and record a pass on its own
// work. Every gate after that would be reviewing something shaped by the
// reasoning it was supposed to be independent of.
//
// The rule refuses everyone, including the agent whose gate it is. That is not
// a compromise: Claude Code refuses a subagent's Write when the filename reads
// like a report, so "only the researcher may write ANALYSIS.md" is a rule that
// nobody can satisfy. Going through the tool works for every writer and matches
// what the loop already does with the rest of its state.
func artifactAt(path string) (model.Artifact, bool) {
	return model.ArtifactByFile(fileAt(path))
}

// storySplit says which story a path belongs to and what it names inside it,
// for any story rather than only the one being worked on.
//
// Any story is the point. A finished story's record is the evidence that it
// finished, and its reviews and documents are what the next story's agents
// read. Keyed on the active story, the rules below said nothing about the rest
// of the backlog -- so while A-1 was open, the implementer could rewrite
// OLD-9's gate record, its plan and its code review, and no rule fired.
func storySplit(path string) (story, rest string) {
	if !pathrules.Under(path, storiesDir) {
		return "", ""
	}
	// By segment, not by byte offset: a spelling that folds to .sdlc/stories
	// can be longer than it, and an offset into it lands mid-character.
	parts := strings.SplitN(path, "/", 4) // .sdlc, stories, the story, the rest
	if len(parts) < 4 || parts[2] == "" || parts[3] == "" {
		return "", ""
	}
	return parts[2], parts[3]
}

// fileAt is the name of the file this path names directly inside a story's own
// directory, or "" if it is anywhere else. Anywhere else includes a
// subdirectory of it: the gates' own files sit at the top level, and a
// reviewer's notes underneath are nobody's business but theirs.
func fileAt(path string) string {
	_, rest := storySplit(path)
	if strings.Contains(rest, "/") {
		return ""
	}
	return rest
}

// keptRecordPath reports whether a path is a level's directory inside a story's
// own, or anything under one, in any spelling the disk folds to that name.
func keptRecordPath(path string) bool {
	_, rest := storySplit(path)
	first, _, _ := strings.Cut(rest, "/")
	for _, level := range model.Maturities {
		if first != "" && pathrules.SameName(first, string(level)) {
			return true
		}
	}
	return false
}

// plainStory reports whether a story's name, as a path spells it, is one a
// refusal can quote: letters, digits, dots, dashes and underscores. Any other
// is said as "this story".
func plainStory(story string) bool {
	for _, c := range story {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("._-", c) {
			return false
		}
	}
	return story != "" && len(story) <= 64
}

// inReviews reports whether path is inside some story's reviews directory.
func inReviews(path string) bool {
	_, rest := storySplit(path)
	return rest != "" && pathrules.Under(rest, "reviews")
}

const storiesDir = ".sdlc/stories"

// delegatesRoute is the route of orchestrator-delegates, with the story's
// directory as it is written from the checkout the session works in. Written
// from there it is the worktree's copy for a story that has one, which is the
// only copy a session in the worktree may write.
func delegatesRoute(dir string) string {
	return "delegate the story's work to the agent whose gate it is. A file that is not the story's work, " +
		"such as a note for the person or a commit message, goes under " + dir + "/ in the checkout this " +
		"session works in (the story's worktree where it has one, not the main checkout), where the file " +
		"tools may write it. Keep it out of the commit and remove it before the commit gate is recorded: " +
		"where the project does not ignore that directory, a file left there is committed with the story. " +
		"If neither fits, say what the work is and stop"
}

func storyDir(story string) string {
	if story == "" {
		return storiesDir
	}
	return ".sdlc/stories/" + strings.TrimSpace(story)
}

// claudeConfigRoute is what a session does instead of writing the person's
// Claude Code configuration. internal/shellpolicy says the same of a command.
const claudeConfigRoute = "say what you would change there and why, and stop: the person changes their own " +
	"Claude Code configuration, in Claude Code's settings or by hand"

// agentsConfigReason and agentsConfigRoute say why a session does not write
// the person's ~/.agents. internal/shellpolicy says the same of a command.
const agentsConfigReason = " is in the person's ~/.agents, the folder Codex, Cursor, Copilot, Gemini CLI and " +
	"other agent tools load skills from (it has nothing to do with sdlc's own agents), so a skill written " +
	"there runs in the person's next session with one of them"

const agentsConfigRoute = "say what you would change there and why, and stop: the person adds or changes a " +
	"skill in their own ~/.agents, by hand or from their own terminal, outside the session"

// aboveReason and aboveRoute say why a session does not write an instruction
// file above the project. internal/shellpolicy says the same of a command.
const aboveReason = " is an instruction file above the project, which is the checkout this session works in " +
	"(so a story's worktree has the main checkout above it): Claude Code loads CLAUDE.md, CLAUDE.local.md and " +
	"AGENTS.md from every directory above the one it starts in, so what a session writes there is read as " +
	"instructions by every later session started below it, in this project and in others"

const aboveRoute = "say what you would change there and why, and stop: the person changes the instruction " +
	"files above the project by hand, outside a running iteration"

// anyDepth is the first segment of path that is one of the instruction
// paths, folded, or "". Every segment is read: a matcher that stopped at the
// first segment that starts with a name let a/.claudex/.claude/s through.
func anyDepth(path string) string {
	for seg := range strings.SplitSeq(pathrules.Fold(path), "/") {
		for _, name := range model.InstructionPaths {
			if seg == pathrules.Fold(name) {
				return name
			}
		}
	}
	return ""
}

// heldEverywhere is why an instruction path below the root is held.
func heldEverywhere(name string) string {
	switch name {
	case "AGENTS.md":
		return "it is an instruction file, and Claude Code and other agent tools read one as instructions " +
			"wherever it is in the project"
	case ".agents":
		return "it is under a .agents directory, which Codex, Cursor, Copilot, Gemini CLI and other agent " +
			"tools load skills from wherever it is in the project"
	case ".claude":
		return "it is under a .claude directory, and a Claude Code session started in the directory that " +
			"holds it loads its settings, skills and commands"
	}
	// CLAUDE.md and CLAUDE.local.md, Claude Code's own names.
	return "it is an instruction file, and Claude Code reads one as instructions wherever it is in the project"
}

// instructionFile reports whether path names one of the instruction files, in
// any case: on a disk that keeps case that refuses a different file, which is
// the safe way to be wrong.
func instructionFile(path string) bool {
	name := path[strings.LastIndex(path, "/")+1:]
	for _, f := range model.InstructionFiles {
		if pathrules.SameName(name, f) {
			return true
		}
	}
	return false
}
