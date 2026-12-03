package main

// US-167 AC-1 moved the end-to-end run of the report out of test/checklegs,
// whose row held the report to a list of US-129's events and commands kept
// apart from the tool. TestAC11TheReportTimesEveryNameAgainstABase... holds a
// row in the report for every name of names(), so the list has to be held
// against names() here, or a name taken out of names() would leave the report
// one row short and every test green.

import (
	"slices"
	"testing"
)

// us129Events are US-129 AC-8's hook events and us129Commands AC-3's
// commands, by the name the report gives each.
var (
	us129Events = []string{"PreToolUse Bash", "PreToolUse Write", "PreToolUse Edit", "PostToolUse",
		"SubagentStart", "SubagentStop", "Stop", "SessionStart"}
	us129Commands = []string{"start", "status", "story list", "staffing", "artifact write", "review add",
		"review list", "gate commit", "freeze", "cost", "trace", "stop", "release", "doctor"}
)

func TestAC1AC11TheReportNamesEveryEventAndCommandOfUS129sOwnList(t *testing.T) {
	t.Parallel()
	var got []string
	for _, n := range names(t.TempDir()) {
		got = append(got, n.name)
	}
	for _, want := range append(slices.Clone(us129Events), us129Commands...) {
		if !slices.Contains(got, want) {
			t.Errorf("AC-1 AC-11 the report has no row named %q; it has %q", want, got)
		}
	}
}
