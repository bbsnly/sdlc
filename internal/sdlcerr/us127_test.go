package sdlcerr

// US-127 AC-5: a subagent working a held story that runs `git init`,
// `git clone`, `git worktree add` or another of git's own ways of making a
// repository (D-16) is refused by the hook with a code of its own, the next
// after SDLC-E0100, whose fix says to run `sdlc sandbox --agent <its name>` and
// work there. The code is found by number, and its name read from the
// catalogue's source, so that this package keeps compiling until it is
// registered: the rows fail by rendering as nothing until then.

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

const us127SandboxCode = "SDLC-E0101"

func TestUS127AC5TheSandboxCodeIsNamedSandboxRequiredAndItsFixNamesSdlcSandbox(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("catalogue.go")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^\s*SandboxRequired\s*=\s*register\("` + us127SandboxCode + `"`).Match(raw) {
		t.Errorf("AC-5 catalogue.go does not register %s as SandboxRequired", us127SandboxCode)
	}
	c := registered(us127SandboxCode)
	if c.String() != us127SandboxCode {
		t.Fatalf("AC-5 the catalogue has no %s", us127SandboxCode)
	}
	fix := strings.Join(strings.Fields(fixFor(c)), " ")
	if !strings.Contains(fix, "sdlc sandbox --agent") {
		t.Errorf("AC-5 the fix of %s does not say to run `sdlc sandbox --agent <its name>`: %s", us127SandboxCode, fix)
	}
	if !regexp.MustCompile(`(?i)\bwork\b[^.;]*\bthere\b|\bin it\b|\binside it\b`).MatchString(fix) {
		t.Errorf("AC-5 the fix of %s does not say to work in the sandbox it gets: %s", us127SandboxCode, fix)
	}
	for _, other := range []Code{BadArgument, NothingToApprove} {
		if fixFor(c) == fixFor(other) {
			t.Errorf("AC-5 %s gives %s's fix", us127SandboxCode, other)
		}
	}
}
