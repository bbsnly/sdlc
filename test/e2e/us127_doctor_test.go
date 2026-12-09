// US-127 AC-3, from the verifier's second block at Gate 6 (verifier F-9):
// `sdlc doctor` reports each sandbox a story no checkout holds left behind,
// with the line that removes it beneath it. The fix lines were joined into
// one, with the assistant's line as another, so that with two leftovers both
// removal lines and the assistant's line sat under both sandboxes, each line
// after the first at the left margin. A person pastes these lines, so each
// sandbox's line is pinned whole, in the prose and in --json, through the
// built binary.

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// abDoctorIndent is where doctor starts every line of a check after its
// first: past the state and the check's name.
const abDoctorIndent = "                                "

// abLeftover is what doctor says of the sandbox at path, left for agent by
// US-002: the line describing it and the fix beneath it, as a person reads
// them. The removal is quoted for the shell of this system.
func abLeftover(agent, path string) (detail, fix string) {
	detail = "US-002, which no checkout holds, left a sandbox for " + agent + " at " +
		strconv.Quote(filepath.ToSlash(path))
	removal := "git -C " + abPosixWord(path) + " fsmonitor--daemon stop; rm -rf " + abPosixWord(path)
	if runtime.GOOS == "windows" {
		word := "'" + strings.ReplaceAll(path, "'", "''") + "'"
		removal = "git -C " + word + " fsmonitor--daemon stop; Remove-Item -Recurse -Force " + word
	}
	return detail, "an assistant stops and tells the person, and removes nothing; a person removes it with: " + removal
}

// abPosixWord is path as one word of a POSIX shell: as it is where every
// character is one no shell reads, and in single quotes otherwise.
func abPosixWord(path string) string {
	if strings.Trim(path, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._/+@") == "" {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// abSandboxesBlock is the lines doctor printed for its story sandboxes
// check: its first line and every line after it up to the next check, the
// blank line or the end.
func abSandboxesBlock(t *testing.T, prose string) []string {
	t.Helper()
	lines := strings.Split(prose, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "  warning  story sandboxes ") {
			continue
		}
		block := []string{line}
		for _, next := range lines[i+1:] {
			if next == "" || strings.HasPrefix(next, "  ") && !strings.HasPrefix(next, abDoctorIndent) {
				break
			}
			block = append(block, next)
		}
		return block
	}
	t.Fatalf("AC-3 sdlc doctor printed no story sandboxes warning:\n%s", prose)
	return nil
}

// abSandboxesCheck is doctor's story sandboxes check, from --json.
func abSandboxesCheck(t *testing.T, main checkout) (detail, fix string) {
	t.Helper()
	out, _, _ := main.outcome(t, "", "doctor", "--json")
	var doc struct {
		Checks []struct {
			Name   string `json:"name"`
			Detail string `json:"detail"`
			Fix    string `json:"fix"`
		} `json:"checks"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("sdlc doctor --json is not JSON: %v\n%s", err, out)
	}
	for _, c := range doc.Checks {
		if c.Name == "story sandboxes" {
			return c.Detail, c.Fix
		}
	}
	t.Fatalf("AC-3 sdlc doctor --json has no story sandboxes check:\n%s", out)
	return "", ""
}

func TestUS127AC3DoctorPairsEachLeftoverSandboxWithItsOwnFix(t *testing.T) {
	parallel(t)
	binary := build(t)
	main := storyRepository(t, binary, spec{id: "US-001", priority: 1}, spec{id: "US-002", priority: 2})
	boxes := abBoxes(t, main, "US-002")
	agents := []string{"sdet", "verifier"}
	for _, agent := range agents {
		writeFile(t, filepath.Join(boxes, agent, "README.md"), "left behind\n")
	}

	check := func(left []string) {
		t.Helper()
		var details, fixes, want []string
		for i, agent := range left {
			detail, fix := abLeftover(agent, filepath.Join(boxes, agent))
			details, fixes = append(details, detail), append(fixes, fix)
			if i == 0 {
				want = append(want, "  warning  story sandboxes      "+detail)
			} else {
				want = append(want, abDoctorIndent+detail)
			}
			want = append(want, abDoctorIndent+"fix: "+fix)
		}
		prose, _, _ := main.outcome(t, "", "doctor")
		for line := range strings.SplitSeq(prose, "\n") {
			if strings.Contains(line, "fsmonitor--daemon") && !strings.HasPrefix(line, abDoctorIndent+"fix: ") {
				t.Errorf("AC-3 with %d leftover sandboxes, doctor printed a removal line that is not a fix beneath "+
					"its sandbox, at the doctor's indent:\n%q", len(left), line)
			}
			if strings.HasPrefix(line, "an assistant stops") || strings.HasPrefix(line, "remove it with") {
				t.Errorf("AC-3 with %d leftover sandboxes, doctor printed a line of the fix at the left margin:\n%q",
					len(left), line)
			}
		}
		if got := abSandboxesBlock(t, prose); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("AC-3 with %d leftover sandboxes, doctor printed\n%s\nwant each sandbox's line with its own fix "+
				"beneath it:\n%s", len(left), strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		detail, fix := abSandboxesCheck(t, main)
		if got := strings.Split(detail, "\n"); strings.Join(got, "\n") != strings.Join(details, "\n") {
			t.Errorf("AC-3 doctor --json's story sandboxes detail is\n%s\nwant one line to each sandbox:\n%s",
				detail, strings.Join(details, "\n"))
		}
		if got := strings.Split(fix, "\n"); len(got) != len(left) || strings.Join(got, "\n") != strings.Join(fixes, "\n") {
			t.Errorf("AC-3 doctor --json's story sandboxes fix has %d lines:\n%s\nwant %d, one to each sandbox in "+
				"the order of the detail:\n%s", len(got), fix, len(left), strings.Join(fixes, "\n"))
		}
	}
	check(agents)
	if err := os.RemoveAll(filepath.Join(boxes, "verifier")); err != nil {
		t.Fatal(err)
	}
	check(agents[:1])
}
