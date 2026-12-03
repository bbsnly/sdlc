package store_test

// US-159 AC-3 at the store: a story's own bytes are found where the backlog is
// read, and not by the command. These drive the command from this package, so
// that the finding is held beside the code that does it, whatever the plan
// calls that code.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/cli"
)

func TestUS159AC3AStoryIsFoundInTheBacklogAsEncodingJSONReadsIt(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	git := exec.CommandContext(t.Context(), "git", "init", "--quiet")
	git.Dir = root
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	sdlc := func(args ...string) (string, string, int) {
		var out, errs bytes.Buffer
		code := cli.ExecuteIn(root, os.Getenv, args, strings.NewReader(""), &out, &errs)
		return out.String(), errs.String(), code
	}
	if _, errs, code := sdlc("init"); code != 0 {
		t.Fatalf("sdlc init: %d\n%s", code, errs)
	}
	const wanted = `{"x":"the one asked for","ID":"US-002","title":"Two","status":"todo"}`
	for _, c := range []struct{ name, backlog string }{
		{"on one line", `{"stories":[{"id":"US-001","title":"One","status":"ready"},` + wanted + `]}`},
		{"after a byte order mark, among other members", "\uFEFF" + `{"a":[1],"stories":[` + wanted + `],"z":{"stories":[]}}`},
		// The last member of a name is the one encoding/json keeps.
		{"under the later of two keys", `{"stories":[],"Stories":[` + wanted + `]}`},
	} {
		t.Run("AC-3 "+c.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(root, "user_stories.json"), []byte(c.backlog), 0o644); err != nil {
				t.Fatal(err)
			}
			out, errs, code := sdlc("story", "show", "US-002")
			if code != 0 || strings.TrimSpace(out) != wanted {
				t.Errorf("AC-3 story show: %d\n%s%s\nwant %s", code, out, errs, wanted)
			}
		})
	}
}
