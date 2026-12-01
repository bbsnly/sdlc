package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture pairs one rule with a request it must refuse and a request it must
// let through. Both halves matter: a rule with only a positive case can be
// satisfied by refusing everything.
type fixture struct {
	denies  Request
	permits Request
}

// fixtures is keyed by rule id, and a test asserts that this set and the rule
// set are the same. Adding a rule without a fixture fails; removing a rule and
// leaving its fixture fails too.
var fixtures = map[string]fixture{
	"write-outside-repository": {
		denies:  Request{Tool: "Write", Path: "/etc/hosts", Outside: true, Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc-sdet", Path: "internal/x_test.go", Story: "A-1", Tests: Tests{IsTest: true}},
	},
	// US-108 AC-7: a write to the person's Claude Code configuration under
	// ~/.claude. The caller has resolved the path and set ClaudeConfig; the
	// path is outside the repository, so this rule runs ahead of
	// write-outside-repository to name it for what it is.
	"claude-config-is-the-persons": {
		denies:  Request{Tool: "Write", Path: "home/.claude/settings.json", Outside: true, ClaudeConfig: true, Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc:implementer", Path: "internal/x.go", Story: "A-1"},
	},
	// US-023 AC-11: a write under the person's ~/.agents, which other agent
	// tools load skills from. agWithAgentsConfig sets the field the story adds.
	"agents-config-is-the-persons": {
		denies:  agWithAgentsConfig(Request{Tool: "Write", Path: "home/.agents/skills/x/SKILL.md", Outside: true, Story: "A-1"}),
		permits: Request{Tool: "Write", Agent: "sdlc:implementer", Path: "internal/x.go", Story: "A-1"},
	},
	// US-023 AC-13: a write to an instruction file in a directory above the
	// project, which Claude Code loads in every session started below it.
	// agWithAboveProject sets the field the story adds.
	"instructions-above-the-project": {
		denies:  agWithAboveProject(Request{Tool: "Write", Path: "/home/dev/CLAUDE.md", Outside: true, Story: "A-1"}),
		permits: Request{Tool: "Write", Agent: "sdlc:implementer", Path: "internal/x.go", Story: "A-1"},
	},
	"write-protected-path": {
		denies:  Request{Tool: "Edit", Agent: "sdlc-researcher", Path: ".sdlc/state/active", Story: "A-1"},
		permits: Request{Tool: "Edit", Agent: "sdlc-researcher", Path: ".sdlc/stories/A-1/notes.md", Story: "A-1"},
	},
	"backlog-is-not-edited": {
		denies:  Request{Tool: "Edit", Agent: "sdlc-implementer", Path: "user_stories.json", Story: "A-1", Backlog: "user_stories.json"},
		permits: Request{Tool: "Edit", Agent: "sdlc-implementer", Path: "internal/user_stories.go", Story: "A-1", Backlog: "user_stories.json"},
	},
	// US-115 Q1: the review policy, a configured path as the backlog is.
	"review-policy-is-not-edited": {
		denies:  Request{Tool: "Edit", Agent: "sdlc-implementer", Path: "REVIEW.md", Story: "A-1", ReviewPolicy: "REVIEW.md"},
		permits: Request{Tool: "Edit", Agent: "sdlc-implementer", Path: "internal/review.go", Story: "A-1", ReviewPolicy: "REVIEW.md"},
	},
	"frozen-test-is-not-edited": {
		denies: Request{Tool: "Edit", Agent: "sdlc-implementer", Path: "internal/x_test.go", Story: "A-1",
			Tests: Tests{IsTest: true, Frozen: true, Locked: true}},
		permits: Request{Tool: "Edit", Agent: "sdlc-implementer", Path: "internal/x.go", Story: "A-1",
			Tests: Tests{Frozen: true}},
	},
	// US-132 decision D-2 lets the SDET through whatever the setting, to write
	// a correction that only `sdlc refreeze` or a person's unfreeze can make
	// stick, so the refused fixture is the main conversation's. No other agent
	// writes a test file with the file tools at all, so the permitted one
	// stays the SDET's.
	"no-new-test-after-the-freeze": {
		denies: Request{Tool: "Write", Agent: "", Path: "internal/new_test.go", Story: "A-1",
			Tests: Tests{IsTest: true, Frozen: true}},
		permits: Request{Tool: "Write", Agent: "sdlc-sdet", Path: "internal/new_test.go", Story: "A-1",
			Tests: Tests{IsTest: true, Frozen: true, AllowNew: true}},
	},
	"implementer-does-not-write-tests": {
		denies: Request{Tool: "Write", Agent: "sdlc-implementer", Path: "internal/x_test.go", Story: "A-1",
			Tests: Tests{IsTest: true}},
		permits: Request{Tool: "Write", Agent: "sdlc-implementer", Path: "internal/x.go", Story: "A-1"},
	},
	"sdet-writes-tests-only": {
		denies:  Request{Tool: "Write", Agent: "sdlc-sdet", Path: "internal/billing/invoice.go", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc-sdet", Path: "internal/billing/invoice_test.go", Story: "A-1", Tests: Tests{IsTest: true}},
	},
	"researcher-writes-analysis-only": {
		denies:  Request{Tool: "Write", Agent: "sdlc-researcher", Path: "internal/billing/invoice.go", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc-researcher", Path: "CODEMAP.md", Story: "A-1"},
	},
	"gate-record-is-written-by-the-tool": {
		denies:  Request{Tool: "Edit", Agent: "", Path: ".sdlc/stories/A-1/gate-record.json", Story: "A-1"},
		permits: Request{Tool: "Edit", Agent: "", Path: ".sdlc/stories/A-1/scratch/gate-record.json", Story: "A-1"},
	},
	// US-112 AC-17: a story's trace, which only sdlc writes, under a rule of
	// its own.
	"trace-is-written-by-the-tool": {
		denies:  Request{Tool: "Write", Agent: "sdlc:researcher", Path: ".sdlc/stories/A-1/trace.jsonl", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc:researcher", Path: ".sdlc/stories/A-1/notes.jsonl", Story: "A-1"},
	},
	// US-131 T-4: a story's DECISIONS.md, which only `sdlc decide` writes, under a
	// rule of its own, as the trace has.
	"decisions-are-written-by-the-tool": {
		denies:  Request{Tool: "Write", Agent: "sdlc:researcher", Path: ".sdlc/stories/A-1/DECISIONS.md", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc:researcher", Path: ".sdlc/stories/A-1/decisions-notes.md", Story: "A-1"},
	},
	"review-is-written-by-the-tool": {
		denies:  Request{Tool: "Write", Agent: "sdlc:architect", Path: ".sdlc/stories/A-1/reviews/design_review-architect-1.md", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc:architect", Path: ".sdlc/stories/A-1/notes.md", Story: "A-1"},
	},
	"reviewer-reviews": {
		denies:  Request{Tool: "Write", Agent: "sdlc:architect", Path: "internal/billing/invoice.go", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc:architect", Path: ".sdlc/stories/A-1/notes.md", Story: "A-1"},
	},
	"bookkeeper-writes-the-retro-and-the-map": {
		denies:  Request{Tool: "Write", Agent: "sdlc:bookkeeper", Path: "internal/billing/invoice.go", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc:bookkeeper", Path: "CODEMAP.md", Story: "A-1"},
	},
	"gate-artifact-is-written-by-the-tool": {
		denies:  Request{Tool: "Write", Agent: "sdlc:researcher", Path: ".sdlc/stories/A-1/ANALYSIS.md", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "sdlc:researcher", Path: ".sdlc/stories/A-1/notes.md", Story: "A-1"},
	},
	"orchestrator-delegates": {
		denies:  Request{Tool: "Write", Agent: "", Path: "internal/billing/invoice.go", Story: "A-1"},
		permits: Request{Tool: "Write", Agent: "", Path: ".sdlc/stories/A-1/notes.md", Story: "A-1"},
	},
}

// The backlog is wherever the configuration puts it, and nobody edits it while
// a story is being worked on: the commit gate reads a story's risk tier there,
// so lowering it took away the person who approves the commit.
func TestTheBacklogIsNotEditedByAnyone(t *testing.T) {
	for _, agent := range []string{"", "sdlc:researcher", "sdlc:sdet", "sdlc:implementer", "sdlc:bookkeeper"} {
		for _, path := range []string{"planning/backlog.json", "Planning/BACKLOG.json"} {
			got := Evaluate(Request{Tool: "Edit", Agent: agent, Path: path, Story: "A-1", Backlog: "planning/backlog.json"})
			if got.Rule != "backlog-is-not-edited" {
				t.Errorf("%s editing %s: rule %q, allowed %v", agent, path, got.Rule, got.Allowed)
			}
		}
	}
	// Moved, the old name is an ordinary file, and no backlog is no rule.
	for _, r := range []Request{
		{Tool: "Write", Agent: "sdlc:sdet", Path: "user_stories.json", Story: "A-1", Backlog: "planning/backlog.json",
			Tests: Tests{IsTest: true}},
		{Tool: "Write", Agent: "sdlc:sdet", Path: "user_stories.json", Story: "A-1", Tests: Tests{IsTest: true}},
	} {
		if got := Evaluate(r); !got.Allowed {
			t.Errorf("%s with the backlog at %q was refused by %s", r.Path, r.Backlog, got.Rule)
		}
	}
}

// US-108 AC-7: a write to the person's Claude Code configuration under
// ~/.claude is refused, through any writing tool, for each of the kinds the
// criterion names: the settings files, and the skills, agents, commands,
// hooks and plugins. The caller resolves ~ and sets ClaudeConfig; the rule
// reads that flag, not the path, so it is blind to where the home is.
//
// The rule is ahead of write-outside-repository so that the person reads why
// this outside path in particular is refused. A write to any other outside
// path, with ClaudeConfig unset, is write-outside-repository as before; a
// write inside the repository is untouched.
func TestAC7AWriteToThePersonsClaudeConfigIsRefused(t *testing.T) {
	const rule = "claude-config-is-the-persons"
	for _, under := range []string{
		"home/.claude/settings.json",
		"home/.claude/settings.local.json",
		"home/.claude/skills/x/SKILL.md",
		"home/.claude/agents/reviewer.md",
		"home/.claude/commands/approve.md",
		"home/.claude/hooks/hooks.json",
		"home/.claude/plugins/sdlc/bin/sdlc-hook",
	} {
		for _, tool := range []string{"Write", "Edit", "MultiEdit", "NotebookEdit"} {
			got := Evaluate(Request{Tool: tool, Path: under, Outside: true, ClaudeConfig: true, Story: "A-1"})
			if got.Allowed || got.Rule != rule {
				t.Errorf("%s to %s: rule %q, allowed %v; want %s", tool, under, got.Rule, got.Allowed, rule)
			}
			if got.Route == "" {
				t.Errorf("%s to %s: the refusal says nothing to do next", tool, under)
			}
		}
	}
	// Any other outside write stays write-outside-repository, so the new rule
	// has not started refusing every outside path.
	other := Evaluate(Request{Tool: "Write", Path: "/etc/hosts", Outside: true, Story: "A-1"})
	if other.Rule != "write-outside-repository" {
		t.Errorf("an outside write that is not the claude config was refused by %q, want write-outside-repository", other.Rule)
	}
	// Reading it is nobody's rule to make here.
	if r := Evaluate(Request{Tool: "Read", Path: "home/.claude/settings.json", Outside: true, ClaudeConfig: true, Story: "A-1"}); !r.Allowed {
		t.Errorf("reading the claude config was refused by %s", r.Rule)
	}
}

func TestEveryRuleHasBothFixtures(t *testing.T) {
	ids := map[string]bool{}
	for _, r := range Rules {
		if ids[r.ID] {
			t.Errorf("%s is registered twice", r.ID)
		}
		ids[r.ID] = true
		if _, ok := fixtures[r.ID]; !ok {
			t.Errorf("%s has no fixture; a rule nobody tested is a rule nobody trusts", r.ID)
		}
	}
	for id := range fixtures {
		if !ids[id] {
			t.Errorf("there is a fixture for %s but no such rule", id)
		}
	}
}

// A denial that explains nothing makes an assistant retry, work around the
// hook, or give up. The route is what prevents that, so it is not optional.
func TestEveryRuleNamesASanctionedRoute(t *testing.T) {
	for _, r := range Rules {
		if strings.TrimSpace(r.Route) == "" {
			t.Errorf("%s has no route; a rule that cannot say what to do instead "+
				"will be worked around", r.ID)
		}
	}
}

// The backlog's history is evidence, and evidence a later story can rewrite is
// not evidence. While A-1 was the active story, every one of these was allowed
// -- to the implementer, the one role that must never touch loop state at all.
func TestAFinishedStorysLoopStateIsNotWritable(t *testing.T) {
	for path, rule := range map[string]string{
		".sdlc/stories/OLD-9/gate-record.json":                       "gate-record-is-written-by-the-tool",
		".sdlc/stories/OLD-9/ANALYSIS.md":                            "gate-artifact-is-written-by-the-tool",
		".sdlc/stories/OLD-9/PLAN.md":                                "gate-artifact-is-written-by-the-tool",
		".sdlc/stories/OLD-9/RETRO.md":                               "gate-artifact-is-written-by-the-tool",
		".sdlc/stories/OLD-9/reviews/code_review-code-reviewer-1.md": "review-is-written-by-the-tool",
		// Spelled the way APFS folds them. Every one of these was allowed.
		".ſdlc/stories/OLD-9/gate-record.json": "gate-record-is-written-by-the-tool",
		".sdlc/ſtories/OLD-9/gate-record.json": "gate-record-is-written-by-the-tool",
		".sdlc/stories/A-1/reviewſ/x.md":       "review-is-written-by-the-tool",
		".ſdlc/state/active":                   "write-protected-path",
		".sdlc/ﬆories/OLD-9/gate-record.json":  "gate-record-is-written-by-the-tool",
		".sdlc/stories/OLD-9/GATE-RECORD.JSON": "gate-record-is-written-by-the-tool",
		".sdlc/conﬁg.json":                     "write-protected-path",
	} {
		v := Evaluate(Request{Tool: "Write", Agent: "sdlc:implementer", Path: path, Story: "A-1"})
		// The rule, not just the refusal: a write refused for the wrong reason
		// passes a test that only asks whether it was refused, and the right
		// rule is the one that says what to do instead.
		if v.Rule != rule {
			t.Errorf("%s: refused by %q, want %q", path, v.Rule, rule)
		}
	}
}

func TestEachFixtureDeniesAndPermitsWhatItSays(t *testing.T) {
	for id, f := range fixtures {
		t.Run(id, func(t *testing.T) {
			got := Evaluate(f.denies)
			if got.Allowed {
				t.Fatalf("the denying fixture was allowed: %+v", f.denies)
			}
			if got.Rule != id {
				t.Errorf("refused by %s, want %s (%s)", got.Rule, id, got.Reason)
			}
			if got.Reason == "" || got.Route == "" {
				t.Errorf("verdict = %+v", got)
			}

			if permitted := Evaluate(f.permits); !permitted.Allowed {
				t.Errorf("the permitting fixture was refused by %s: %s",
					permitted.Rule, permitted.Reason)
			}
		})
	}
}

func TestMessageCarriesTheRuleTheRouteAndTheID(t *testing.T) {
	v := Evaluate(Request{Tool: "Write", Path: "internal/x.go", Story: "A-1"})
	msg := v.Message()
	if !strings.Contains(msg, "Instead:") {
		t.Errorf("message does not offer a route: %q", msg)
	}
	if !strings.Contains(msg, "[orchestrator-delegates]") {
		t.Errorf("message does not name the rule: %q", msg)
	}
	if Allowed.Message() != "" {
		t.Error("an allowed verdict produced a message")
	}
}

// The loop governs writing. Reading, running and everything else is somebody
// else's rule to make.
func TestOnlyWritingToolsAreGoverned(t *testing.T) {
	for _, tool := range []string{"Read", "Bash", "Grep", "Glob", "WebFetch", ""} {
		got := Evaluate(Request{Tool: tool, Path: ".sdlc/state/active", Story: "A-1"})
		if !got.Allowed {
			t.Errorf("%s was governed by %s", tool, got.Rule)
		}
	}
	for _, tool := range []string{"Write", "Edit", "MultiEdit", "NotebookEdit"} {
		if Evaluate(Request{Tool: tool, Path: ".sdlc/state/active", Story: "A-1"}).Allowed {
			t.Errorf("%s was not governed", tool)
		}
	}
}

// protectedPathRows are paths nobody writes during an iteration. US-023 asks
// the same of each with AGENTS.md and .agents for CLAUDE.md and .claude.
var protectedPathRows = []string{
	".git/config", ".git/hooks/pre-commit",
	".claude/settings.json",
	"CLAUDE.md",
	".sdlc/config.json",
	".sdlc/state/active", ".sdlc/state/tests.lock",
	".sdlc/claude-progress.json",
}

// prefixRows only start with a protected name.
var prefixRows = []string{".gitignore", ".claude-code-version", "CLAUDE.md.bak", ".sdlc-notes"}

// caseRows are protected paths in another case.
var caseRows = []string{
	".SDLC/state/active",
	".Sdlc/state/Active",
	".sdlc/Config.json",
	"claude.md",
	"Claude.MD",
	".GIT/config",
	".Claude/settings.json",
}

func TestProtectedPathsAreProtectedFromEveryone(t *testing.T) {
	for _, path := range protectedPathRows {
		for _, agent := range []string{"", "sdlc-researcher", "sdlc-implementer", "sdlc-sdet"} {
			got := Evaluate(Request{Tool: "Write", Agent: agent, Path: path, Story: "A-1"})
			if got.Allowed {
				t.Errorf("%s was writable by %q", path, agent)
			}
		}
	}
}

// A path that merely starts with the same letters is a different path.
func TestProtectionIsDirectoryAwareNotPrefixAware(t *testing.T) {
	for _, path := range prefixRows {
		got := Evaluate(Request{Tool: "Write", Agent: "sdlc-implementer", Path: path, Story: "A-1"})
		if !got.Allowed {
			t.Errorf("%s was refused by %s, but it is not a protected path", path, got.Rule)
		}
	}
}

func TestAnAgentWithNoRuleOfItsOwnIsNotGoverned(t *testing.T) {
	got := Evaluate(Request{Tool: "Write", Agent: "sdlc-implementer", Path: "internal/billing/invoice.go", Story: "A-1"})
	if !got.Allowed {
		t.Errorf("sdlc-implementer was refused by %s: %s", got.Rule, got.Reason)
	}
}

// Refused in the main conversation, the next move is Claude Code's own
// general-purpose subagent. Every rule keyed on a role name missed it, and the
// code was written by an agent the loop never heard of.
func TestAnAgentOutsideTheLoopIsHeldToTheMainConversationsRules(t *testing.T) {
	for _, agent := range []string{"general-purpose", "Explore", "my-helper", "other:implementer", "sdlc:"} {
		got := Evaluate(Request{Tool: "Write", Agent: agent, Path: "internal/billing/invoice.go", Story: "A-1"})
		if got.Rule != "orchestrator-delegates" {
			t.Errorf("%q writing code was refused by %q, want orchestrator-delegates", agent, got.Rule)
		}
		if notes := Evaluate(Request{Tool: "Write", Agent: agent, Path: ".sdlc/stories/A-1/notes.md", Story: "A-1"}); !notes.Allowed {
			t.Errorf("%q writing notes was refused by %s", agent, notes.Rule)
		}
	}
}

// Every agent the plugin ships is one the loop knows. One that was not would be
// refused every write as though it were the main conversation.
//
// That is what the project manager is meant to be (US-026 AC-12): it writes no
// file, only the staffing through `sdlc staffing set` and `amend`, and being
// refused every Write and Edit as the main conversation is, is the rule it is
// held to. It is the one agent left out here, by name; any other agent that is
// not a loop role still fails.
func TestEveryAgentThePluginShipsIsALoopRole(t *testing.T) {
	const writesNoFile = "project-manager"
	if IsLoopRole("sdlc:" + writesNoFile) {
		t.Errorf("%s is a loop role, so the file rules let it write: it is left out below because it must not be", writesNoFile)
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "plugin", "agents", "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no agents found: %v", err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := ""
		for line := range strings.Lines(string(raw)) {
			if rest, ok := strings.CutPrefix(line, "name:"); ok {
				name = strings.TrimSpace(rest)
				break
			}
		}
		if name == "" {
			t.Errorf("%s has no name", f)
			continue
		}
		if name == writesNoFile {
			continue
		}
		if !IsLoopRole("sdlc:" + name) {
			t.Errorf("%s ships agent %q, which the rules do not know", f, name)
		}
	}
}

// The story directory is per story, so a researcher on A-1 must not write into
// another story's analysis.
func TestResearcherIsScopedToItsOwnStory(t *testing.T) {
	got := Evaluate(Request{
		Tool: "Write", Agent: "sdlc-researcher",
		Path: ".sdlc/stories/B-2/ANALYSIS.md", Story: "A-1",
	})
	if got.Allowed {
		t.Error("the researcher wrote into another story's directory")
	}
}

// With no active story, there is no single story directory to scope a role
// to, so the rule falls back to every story's directory rather than opening
// up the whole repository.
func TestWithNoActiveStoryTheScopeIsAnyStorysDirectory(t *testing.T) {
	if got := Evaluate(Request{Tool: "Write", Agent: "sdlc-researcher", Path: "internal/x.go"}); got.Allowed {
		t.Error("with no active story, the researcher could still write outside every story's directory")
	}
	if got := Evaluate(Request{
		Tool: "Write", Agent: "sdlc-researcher", Path: ".sdlc/stories/OLD-9/notes.md",
	}); !got.Allowed {
		t.Errorf("with no active story, the researcher could not write into a story's own directory: %+v", got)
	}
}

// The same agent arrives under a different name depending on how it was
// installed. A rule that matched only one spelling would stop enforcing the
// moment the install method changed.
func TestTheResearcherIsRecognisedUnderEverySpelling(t *testing.T) {
	for _, name := range []string{"sdlc:researcher", "sdlc-researcher", "researcher"} {
		got := Evaluate(Request{Tool: "Write", Agent: name, Path: "internal/x.go", Story: "A-1"})
		if got.Allowed {
			t.Errorf("%q was not recognised as the analysis agent", name)
		}
		if got.Rule != "researcher-writes-analysis-only" {
			t.Errorf("%q was refused by %s", name, got.Rule)
		}
	}
}

// "sdlc:" alone must not be read as the main conversation, and an agent whose
// name merely starts with the same letters is a different agent.
func TestNormalizeAgentDoesNotOverreach(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "",
		"sdlc:sdet":         "sdet",
		"sdlc-implementer":  "implementer",
		"sdlcsomething":     "sdlcsomething",
		"other:researcher":  "other:researcher",
		"  sdlc:verifier  ": "verifier",
	} {
		if got := NormalizeAgent(in); got != want {
			t.Errorf("NormalizeAgent(%q) = %q, want %q", in, got, want)
		}
	}
}

// The hole this closes was found by running the loop for real: the main
// conversation wrote the analysis itself and every rule allowed it, because the
// orchestrator may write under .sdlc/ and the analysis lives under .sdlc/.
//
// The rule refuses the researcher too. That is deliberate and it is not a
// weaker rule: a gate artifact is loop state, and loop state goes through the
// tool. It also happens to be the only shape that works, because Claude Code
// refuses a subagent's Write when the filename reads like a report.
func TestAGateArtifactIsWrittenByTheToolAndNobodyElse(t *testing.T) {
	for _, artifact := range []string{"ANALYSIS.md", "THREATS.md"} {
		path := ".sdlc/stories/A-1/" + artifact

		for _, agent := range []string{"", "sdlc:researcher", "sdlc:sdet", "sdlc-implementer", "somebody-else"} {
			got := Evaluate(Request{Tool: "Write", Agent: agent, Path: path, Story: "A-1"})
			if got.Allowed {
				t.Errorf("%s was written in place by %q", artifact, agent)
			}
			if got.Rule != "gate-artifact-is-written-by-the-tool" {
				t.Errorf("%q writing %s was refused by %s, want the artifact rule",
					agent, artifact, got.Rule)
			}
			if !strings.Contains(got.Route, "sdlc artifact write") {
				t.Errorf("the denial does not name the sanctioned route: %q", got.Route)
			}
		}
	}
}

// The gate record is what every later gate reads to find out what happened. An
// assistant that can edit it can make it say something that did not.
func TestTheGateRecordIsNobodysToEdit(t *testing.T) {
	for _, agent := range []string{"", "sdlc:researcher", "sdlc-implementer", "sdlc:verifier"} {
		got := Evaluate(Request{
			Tool: "Write", Agent: agent,
			Path: ".sdlc/stories/A-1/gate-record.json", Story: "A-1",
		})
		if got.Allowed {
			t.Errorf("%q edited the gate record", agent)
			continue
		}
		if !strings.Contains(got.Route, "sdlc gate") {
			t.Errorf("the denial does not name the route: %q", got.Route)
		}
	}
}

// The rule is about the story's own artifacts, not about the directory. Other
// bookkeeping under it stays open, and a file of the same name somewhere else
// is a different file.
func TestTheArtifactRuleIsNarrow(t *testing.T) {
	for _, path := range []string{
		".sdlc/stories/A-1/notes.md",
		".sdlc/lessons.md",
	} {
		if got := Evaluate(Request{Tool: "Write", Agent: "", Path: path, Story: "A-1"}); !got.Allowed {
			t.Errorf("%s was refused by %s: %s", path, got.Rule, got.Reason)
		}
	}
	// A file of the same name outside the story directory is a different file.
	// It is still governed -- by the rule that governs code, not this one.
	got := Evaluate(Request{Tool: "Write", Agent: "sdlc-implementer", Path: "docs/ANALYSIS.md", Story: "A-1"})
	if !got.Allowed {
		t.Errorf("docs/ANALYSIS.md was refused by %s", got.Rule)
	}
}

func TestAnEmptyPathIsNotADecision(t *testing.T) {
	if !Evaluate(Request{Tool: "Write", Path: "", Story: "A-1"}).Allowed {
		t.Error("a tool call with no path was refused")
	}
}

// ------------------------------------------------------------------ the freeze

// The freeze is the loop's central claim, so it holds against every agent but
// one. US-132 decision D-2 lets the SDET write a correction, which only
// `sdlc refreeze`, under checks the binary makes, or a person's unfreeze can
// make stick; internal/policy/us132_test.go holds that, and this row holds
// everyone else.
func TestAFrozenTestIsFrozenForEverybody(t *testing.T) {
	frozen := Tests{IsTest: true, Frozen: true, Locked: true}
	for _, agent := range []string{"", "sdlc:test-reviewer", "sdlc:implementer", "sdlc:verifier", "somebody"} {
		got := Evaluate(Request{
			Tool: "Edit", Agent: agent, Path: "internal/x_test.go", Story: "A-1", Tests: frozen,
		})
		if got.Allowed {
			t.Errorf("%q edited a frozen test", agent)
			continue
		}
		if !strings.Contains(got.Route, "sdlc unfreeze") {
			t.Errorf("the denial does not name the way out: %q", got.Route)
		}
	}
}

// Before the freeze, writing tests is the whole job of the gate that writes
// them. A rule that fired early would make the loop impossible to run.
func TestBeforeTheFreezeTheTestAuthorWritesTests(t *testing.T) {
	got := Evaluate(Request{
		Tool: "Write", Agent: "sdlc:sdet", Path: "internal/x_test.go", Story: "A-1",
		Tests: Tests{IsTest: true},
	})
	if !got.Allowed {
		t.Errorf("the test author was refused by %s: %s", got.Rule, got.Reason)
	}
}

// Production code is untouched by any of this. The freeze is about tests, and a
// rule that reached past them would stop the implementation gate dead.
func TestTheFreezeDoesNotReachProductionCode(t *testing.T) {
	got := Evaluate(Request{
		Tool: "Edit", Agent: "sdlc:implementer", Path: "internal/billing/invoice.go", Story: "A-1",
		Tests: Tests{Frozen: true},
	})
	if !got.Allowed {
		t.Errorf("the implementer was refused by %s: %s", got.Rule, got.Reason)
	}
}

// A project can decide that new test files are allowed after the freeze. It is
// a real loosening -- a test written now can be written to pass -- so the rule
// has to actually read the setting rather than assume the strict answer.
//
// The setting is about the agent that writes tests. It does not let the
// implementer write one: that rule is not a setting, and a test asserting it
// here is how it stays that way.
func TestANewTestAfterTheFreezeFollowsTheProjectsSetting(t *testing.T) {
	// The rule reads the setting for everyone, as the hook's shell path does.
	// Every agent but the SDET and the implementer is refused a test file by
	// a rule of its own as well, so with the setting on the row holds that
	// this rule is not the one refusing.
	for _, agent := range []string{"", "sdlc:test-reviewer", "sdlc:verifier", "somebody"} {
		req := Request{Tool: "Write", Agent: agent, Path: "internal/extra_test.go",
			Story: "A-1", Tests: Tests{IsTest: true, Frozen: true}}
		if got := Evaluate(req); got.Rule != "no-new-test-after-the-freeze" {
			t.Errorf("%q: a new test file after the freeze was refused by %q, want no-new-test-after-the-freeze", agent, got.Rule)
		}
		req.Tests.AllowNew = true
		if got := Evaluate(req); got.Rule == "no-new-test-after-the-freeze" {
			t.Errorf("%q: the project allows new test files, but %s refused: %s", agent, got.Rule, got.Reason)
		}
	}

	// US-132 decision D-2 lets the SDET write a new test under the freeze
	// whatever the setting: nothing sticks until `sdlc refreeze` or a
	// person's unfreeze holds the file.
	req := Request{Tool: "Write", Agent: "sdlc:sdet", Path: "internal/extra_test.go",
		Story: "A-1", Tests: Tests{IsTest: true, Frozen: true}}
	for _, allow := range []bool{false, true} {
		req.Tests.AllowNew = allow
		if got := Evaluate(req); !got.Allowed {
			t.Errorf("AC-4 with D-2, allow_new_test_files %v: the SDET was refused a new test by %s: %s", allow, got.Rule, got.Reason)
		}
	}

	req.Agent = "sdlc:implementer"
	if got := Evaluate(req); got.Allowed {
		t.Error("the setting let the implementer write a test")
	} else if got.Rule != "implementer-does-not-write-tests" {
		t.Errorf("refused by %s, want implementer-does-not-write-tests", got.Rule)
	}
}

// macOS and Windows are case-insensitive, and every protection here was one
// capital letter from being off. The implementer -- which writes widely by
// design -- was allowed `.SDLC/state/active`, `.sdlc/Config.json`,
// `claude.md` and `.GIT/config`, all of which are the same files the rule
// above refuses.
func TestAProtectedPathIsProtectedWhateverTheCase(t *testing.T) {
	for _, path := range caseRows {
		t.Run(path, func(t *testing.T) {
			v := Evaluate(Request{Tool: "Write", Agent: "implementer", Story: "US-1", Path: path})
			if v.Allowed {
				t.Errorf("%s was writable; it is the same file as the protected one", path)
			}
			if v.Rule != "write-protected-path" {
				t.Errorf("refused by %q, want write-protected-path", v.Rule)
			}
		})
	}
}
