package shellpolicy

// US-127 AC-5 with D-16, from design review round 1 (security F-3): three
// more of git's own ways of making a repository, each seen to make one in
// bash and in zsh. AC-5 counts any spelling the classifier reads as one.
//
//   - `git submodule--helper clone` is the subcommand `submodule` runs to
//     clone a submodule, and git takes it from anybody.
//   - `git submodule init` writes the submodules' URLs, so that the plain
//     `git submodule update` a subagent may run, which makes no repository
//     on its own, clones each of them. Refusing the update would refuse every
//     update, so it is the init, alone or before an update, that is refused.
//   - `git-submodule` is git's subcommand as a program of its own in git's
//     exec path: its base name is not git. It runs only with the exec path on
//     PATH, where it finds git-sh-setup.

import (
	"strings"
	"testing"
)

var us127MoreSpellings = []string{
	"git submodule--helper clone --path vendor/main --name main --url /work/main",
	"git -C proto submodule--helper clone --path vendor/main --name main --url /work/main",
	"git submodule init",
	"git submodule init vendor/main",
	"git submodule init && git submodule update",
	"git submodule init; git submodule update --recursive",
	"PATH=/usr/libexec/git-core:$PATH git-submodule add /work/main vendor/main",
	"PATH=$(git --exec-path):$PATH git-submodule add /work/main vendor/main",
	"export PATH=\"$(git --exec-path):$PATH\"; git-submodule update --init",
}

func TestUS127AC5GitsSubmoduleHelperSubmoduleInitAndItsDashedProgramsAreRefusedWithTheSandboxCode(t *testing.T) {
	t.Parallel()
	s := us127Subagent(t, withShared(State{}, sharedLandings), "sdet")
	for _, command := range us127MoreSpellings {
		f, ok := Inspect(command, s)
		switch {
		case !ok:
			t.Errorf("AC-5 a subagent was let through: %s", command)
		case f.Code != us127Code:
			t.Errorf("AC-5 %s was refused with code %q by %s, want %s (%s)", command, f.Code, f.Rule, us127Code, f.Reason)
		case !strings.Contains(f.Route, "sdlc sandbox --agent sdet"):
			t.Errorf("AC-5 the refusal of %s does not say to run `sdlc sandbox --agent sdet`: %s", command, f.Route)
		}
	}
	// The main conversation is not refused them by this rule (D-10), and a
	// subagent's submodule commands that make nothing stay free.
	main := us127Subagent(t, withShared(State{}, sharedLandings), "")
	for _, command := range us127MoreSpellings {
		if f, ok := Inspect(command, main); ok && f.Code == us127Code {
			t.Errorf("AC-5 the main conversation was refused %s with %s", command, us127Code)
		}
	}
	for _, command := range []string{"git submodule status", "git submodule update", "git submodule foreach git status"} {
		if f, ok := Inspect(command, s); ok && f.Code == us127Code {
			t.Errorf("AC-5 a subagent was refused %s with %s, which makes no repository", command, us127Code)
		}
	}
}
