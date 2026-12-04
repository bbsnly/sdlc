package scaffold

// US-137 AC-8: `sdlc init` writes no commands.run, for any stack it supports
// or none. A command that drives the program as its user would is the
// project's own to write; the binary assumes nothing of what it builds, and a
// key init wrote would make `sdlc gate verification pass` ask for a `## Run`
// section from a project that never chose one. This row holds today and
// guards the clause: the rest of AC-8 is in internal/cli's docs rows.

import (
	"encoding/json"
	"testing"
)

func TestUS137AC8InitWritesNoRunCommandForAnyStack(t *testing.T) {
	for _, stack := range coverageStacks {
		t.Run("AC-8 "+stack.name, func(t *testing.T) {
			if command, ok := writtenCommands(t, stack.files)["run"]; ok {
				t.Errorf("AC-8 init wrote commands.run %q for a %s project", command, stack.name)
			}
		})
	}
	t.Run("AC-8 no stack", func(t *testing.T) {
		root := t.TempDir()
		if _, err := Init(root, false); err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Commands map[string]string `json:"commands"`
		}
		if err := json.Unmarshal([]byte(read(t, root, ".sdlc/config.json")), &cfg); err != nil {
			t.Fatal(err)
		}
		if command, ok := cfg.Commands["run"]; ok {
			t.Errorf("AC-8 init wrote commands.run %q for a project of no stack it knows", command)
		}
	})
}
