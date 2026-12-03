package cli

// US-141 AC-7: the configuration page and the commands page each describe the
// order of steps, team.effort_ceiling and the refusal of a skipped step.

import (
	"regexp"
	"strings"
	"testing"
)

// us141Order is the three steps, each in backticks, in their order, within one
// paragraph or list.
var us141Order = regexp.MustCompile("`check`.*`effort`.*`model`")

func TestUS141AC7TheConfigurationAndCommandsPagesDescribeTheOrderTheCeilingAndTheRefusal(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"configuration.md", "commands.md"} {
		t.Run("AC-7 "+name, func(t *testing.T) {
			t.Parallel()
			text := page(t, name)
			// effort_ceiling, as the configuration page's team table names its
			// keys without the section.
			for _, want := range []string{"effort_ceiling", "SDLC-E0099", "troubleshooting.md#sdlc-e0099"} {
				if !strings.Contains(text, want) {
					t.Errorf("AC-7 docs/%s does not say %q", name, want)
				}
			}
			ordered := false
			for _, block := range regexp.MustCompile(`\n[ \t]*\n`).Split(text, -1) {
				if us141Order.MatchString(strings.Join(strings.Fields(block), " ")) {
					ordered = true
					break
				}
			}
			if !ordered {
				t.Errorf("AC-7 docs/%s has no paragraph or list giving the steps `check`, `effort` and `model`, in that order", name)
			}
		})
	}
}
