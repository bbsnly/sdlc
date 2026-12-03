package cli

// US-159 AC-1: `sdlc finding list --gate <g> --role <r> [--story <ID>]
// [--json]` prints one reviewer's findings of one gate, with their closings,
// and nothing else.
//
// The rule behind most of the refusals here: an empty list reads as "nothing
// to look at", so a list is never empty because of a typo (THREATS T-6).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

type u159Findings struct {
	OK       bool             `json:"ok"`
	Story    string           `json:"story"`
	Gate     string           `json:"gate"`
	Role     string           `json:"role"`
	Findings []map[string]any `json:"findings"`
}

// u159List is `sdlc finding list --json` for a gate and a role, held to the
// envelope's keys.
func u159List(t *testing.T, gate model.Gate, role string, more ...string) u159Findings {
	t.Helper()
	r := mustRun(t, append([]string{"finding", "list", "--gate", string(gate), "--role", role, "--json"}, more...)...)
	u159Keys(t, r.stdout, "ok", "story", "gate", "role", "findings")
	got := decode[u159Findings](t, r)
	if !got.OK || got.Gate != string(gate) || got.Role != role {
		t.Errorf("AC-1 finding list --json answers for %q %q, ok %v, want %s %s", got.Gate, got.Role, got.OK, gate, role)
	}
	if got.Findings == nil {
		t.Errorf("AC-1 findings is not an array:\n%s", r.stdout)
	}
	return got
}

// u159RefusedJSON holds a command given --json to a refusal with the code, as
// every refusal under --json is printed: an object on standard output that is
// not ok and says what to do next.
func u159RefusedJSON(t *testing.T, r result, code string) {
	t.Helper()
	var got struct {
		OK   *bool  `json:"ok"`
		Code string `json:"code"`
		Fix  string `json:"fix"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || r.code == 0 || got.OK == nil || *got.OK ||
		got.Code != code || got.Fix == "" {
		t.Errorf("want a refusal with %s under --json, got exit %d:\n%s%s", code, r.code, r.stdout, r.stderr)
	}
}

// u159Keys holds a JSON object to exactly the keys named.
func u159Keys(t *testing.T, raw string, want ...string) {
	t.Helper()
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("output is not one JSON object: %v\n%s", err, raw)
	}
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	slices.Sort(want)
	if !slices.Equal(keys, want) {
		t.Errorf("the object has the keys %q, want %q:\n%s", keys, want, raw)
	}
}

// u159StatusFindings is the findings `sdlc status --json` holds for a gate and
// a role, in its order.
func u159StatusFindings(t *testing.T, gate model.Gate, role string) []map[string]any {
	t.Helper()
	status := decode[struct {
		Findings []map[string]any `json:"findings"`
	}](t, mustRun(t, "status", "--json"))
	out := []map[string]any{}
	for _, f := range status.Findings {
		if f["gate"] == string(gate) && f["role"] == role {
			out = append(out, f)
		}
	}
	return out
}

func u159Lines(out string) []string {
	var lines []string
	for line := range strings.SplitSeq(out, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// u159TwoRounds is a story at the design review where the architect has listed
// two findings in a first round, one closed twice and one declined, and a
// third in a second round, and the security reviewer one of its own.
func u159TwoRounds(t *testing.T) string {
	t.Helper()
	root := fdAtDesignReviewWithFindings(t, "u159-session")
	fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "step 4 covers it")
	fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--fixed")
	fdMustClose(t, model.GateDesignReview, "architect", "F-2", "--declined", "--reason", "the spec names it so")
	fdMustReview(t, model.GateDesignReview, "architect", "approve", "--nits", "1",
		"--finding", "nit internal/c.go: a second look found this")
	return root
}

func TestUS159AC1FindingListPrintsOneReviewersFindingsOfOneGateWithTheirClosingsAsStatusDoes(t *testing.T) {
	t.Parallel()
	u159TwoRounds(t)
	for _, c := range []struct {
		role string
		ids  []string
	}{{"architect", []string{"F-1", "F-2", "F-3"}}, {"security", []string{"F-1"}}} {
		got := u159List(t, model.GateDesignReview, c.role)
		if got.Story != "US-001" {
			t.Errorf("AC-1 the story is %q, want US-001", got.Story)
		}
		var ids []string
		for _, f := range got.Findings {
			id, _ := f["id"].(string)
			ids = append(ids, id)
		}
		if !slices.Equal(ids, c.ids) {
			t.Errorf("AC-1 %s's findings are %q, want %q, every round of that role and no other's", c.role, ids, c.ids)
		}
		if want := u159StatusFindings(t, model.GateDesignReview, c.role); !reflect.DeepEqual(got.Findings, want) {
			t.Errorf("AC-1 %s's findings are not the objects status --json holds:\n%v\nwant\n%v", c.role, got.Findings, want)
		}
	}
	first := u159List(t, model.GateDesignReview, "architect").Findings[0]
	closings, _ := first["closings"].([]any)
	if len(closings) != 2 || first["state"] != "fixed" {
		t.Errorf("AC-1 a finding closed twice is listed with %d closings in state %v, want both and fixed", len(closings), first["state"])
	}
}

func TestUS159AC1FindingListInProseIsOneLineForEachFindingAndNothingElse(t *testing.T) {
	t.Parallel()
	u159TwoRounds(t)
	r := mustRun(t, "finding", "list", "--gate", "design_review", "--role", "architect")
	lines := u159Lines(r.stdout)
	want := [][]string{
		{"design_review architect F-1 fixed", "important", "AC-3 has no step", "(closed 2 times)"},
		// The reviewer has to judge why its finding was declined.
		{"design_review architect F-2 declined", "nit", "internal/a.go", "a long name", "the spec names it so"},
		{"design_review architect F-3 open", "nit", "internal/c.go", "a second look found this"},
	}
	if len(lines) != len(want) {
		t.Fatalf("AC-1 %d lines for %d findings, want one each and nothing else:\n%s", len(lines), len(want), r.stdout)
	}
	for i, parts := range want {
		for _, part := range parts {
			if !strings.Contains(lines[i], part) {
				t.Errorf("AC-1 line %d does not hold %q: %s", i+1, part, lines[i])
			}
		}
	}
	if strings.Contains(r.stdout, "internal/b.go") {
		t.Errorf("AC-1 another reviewer's finding is listed:\n%s", r.stdout)
	}
}

func TestUS159AC1AReviewerThatHasListedNothingIsSaidSoInOneLineAndAnEmptyArray(t *testing.T) {
	t.Parallel()
	u159TwoRounds(t)
	for _, c := range []struct {
		gate model.Gate
		role string
	}{
		{model.GateDesignReview, "red-team"},
		{model.GateCodeReview, "code-reviewer-arbiter"},
		{model.GateCodeReview, "security"},
		// An instance and an arbiter are accepted by their own names, and
		// security's findings are not theirs.
		{model.GateDesignReview, "security-2"},
		{model.GateDesignReview, "security-arbiter"},
	} {
		got := u159List(t, c.gate, c.role)
		if len(got.Findings) != 0 {
			t.Errorf("AC-1 %s at %s listed nothing, and the list holds %v", c.role, c.gate, got.Findings)
		}
		r := mustRun(t, "finding", "list", "--gate", string(c.gate), "--role", c.role)
		lines := u159Lines(r.stdout)
		if want := "US-001  " + string(c.gate) + " " + c.role + " has listed no finding"; len(lines) != 1 || lines[0] != want {
			t.Errorf("AC-1 finding list says %q, want the one line %q", r.stdout, want)
		}
	}
}

// u159Team changes one agent's entry in the project's team section on disk.
func u159Team(t *testing.T, root, agent string, entry map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Team map[string]any `json:"team"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Team == nil {
		cfg.Team = map[string]any{}
	}
	agents, _ := cfg.Team["agents"].(map[string]any)
	if agents == nil {
		agents = map[string]any{}
		cfg.Team["agents"] = agents
	}
	agents[agent] = entry
	setConfigOnDisk(t, root, "team", cfg.Team)
}

func TestUS159AC1AnInstanceHasItsOwnFindingsAndADisabledReviewersCanStillBeRead(t *testing.T) {
	t.Parallel()
	root := planned(t)
	u159Team(t, root, "security", map[string]any{"instances": 2})
	fdMustReview(t, model.GateDesignReview, "security", "approve", "--nits", "1", "--finding", "nit a.go: the first instance's")
	fdMustReview(t, model.GateDesignReview, "security-2", "approve", "--nits", "1", "--finding", "nit b.go: the second instance's")
	for role, path := range map[string]string{"security": "a.go", "security-2": "b.go"} {
		got := u159List(t, model.GateDesignReview, role)
		if len(got.Findings) != 1 || got.Findings[0]["path"] != path {
			t.Errorf("AC-1 %s's findings are %v, want only the one on %s", role, got.Findings, path)
		}
	}
	u159Team(t, root, "security", map[string]any{"enabled": false})
	if got := u159List(t, model.GateDesignReview, "security"); len(got.Findings) != 1 {
		t.Errorf("AC-1 a reviewer disabled since cannot be read: %v", got.Findings)
	}
}

func TestUS159AC1AFindingListIsNeverEmptyBecauseOfATypo(t *testing.T) {
	t.Parallel()
	root := u159TwoRounds(t)
	var unreviewed model.Gate
	for _, g := range model.Gates {
		if len(model.ReviewersFor(g)) == 0 {
			unreviewed = g
			break
		}
	}
	if unreviewed == "" {
		t.Fatal("every gate has a reviewer, so there is no gate to ask of")
	}
	for _, c := range []struct {
		name, code string
		args, says []string
	}{
		{"no gate", "SDLC-E0034", []string{"--role", "architect"}, []string{"--gate"}},
		{"no role", "SDLC-E0034", []string{"--gate", "design_review"}, []string{"--role"}},
		{"neither", "SDLC-E0034", nil, nil},
		{"a word of its own", "SDLC-E0034", []string{"design_review", "--gate", "design_review", "--role", "architect"}, nil},
		{"an unknown gate", "SDLC-E0013", []string{"--gate", "design-review", "--role", "architect"}, []string{"design-review"}},
		{"an unknown role", "SDLC-E0027", []string{"--gate", "design_review", "--role", "architec"}, []string{"architec", "it has", "architect"}},
		{"a role in another case", "SDLC-E0027", []string{"--gate", "design_review", "--role", "Architect"}, []string{"Architect"}},
		{"another gate's role", "SDLC-E0027", []string{"--gate", "design_review", "--role", "verifier"}, []string{"verifier"}},
		{"a gate with no reviewer", "SDLC-E0027", []string{"--gate", string(unreviewed), "--role", "architect"}, []string{string(unreviewed)}},
		{"an unknown story", "SDLC-E0009", []string{"--gate", "design_review", "--role", "architect", "--story", "US-999"}, []string{"US-999"}},
		{"a story in another case", "SDLC-E0009", []string{"--gate", "design_review", "--role", "architect", "--story", "us-001"}, []string{"us-001"}},
	} {
		t.Run("AC-1 "+c.name, func(t *testing.T) {
			args := append([]string{"finding", "list"}, c.args...)
			stfRefused(t, run(t, args...), c.code, c.says...)
			// A script reads the same refusal, and never an empty list.
			u159RefusedJSON(t, run(t, append(args, "--json")...), c.code)
		})
	}
	r := run(t, "finding", "list", "--gate", string(unreviewed), "--role", "architect")
	if regexp.MustCompile(`(?m)\bit has\s*$`).MatchString(r.stderr) {
		t.Errorf("AC-1 at a gate with no reviewer the refusal ends on a bare \"it has\":\n%s", r.stderr)
	}
	// THREATS T-5: an id becomes a directory, so one that is no story's is
	// refused before any path is made of it.
	for _, id := range []string{"../US-001", "../../../outside", "US-001/..", `..\US-001`} {
		r := run(t, "finding", "list", "--gate", "design_review", "--role", "architect", "--story="+id)
		if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, "SDLC-E") {
			t.Errorf("AC-1 --story %q: exit %d\n%s%s", id, r.code, r.stdout, r.stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "..", "outside")); !os.IsNotExist(err) {
		t.Errorf("AC-1 a story id made a path outside the project: %v", err)
	}
}

func TestUS159AC1FindingListReadsANamedStoryAndNeedsOneWhereNoneIsBeingWorkedOn(t *testing.T) {
	t.Parallel()
	root := fdAtDesignReviewWithFindings(t, "u159-session")
	writeFile(t, root, "user_stories.json", `{"stories":[
  {"id":"US-001","title":"The first","status":"in_progress"},
  {"id":"US-002","title":"The second","status":"ready"}]}`+"\n")
	other := u159List(t, model.GateDesignReview, "architect", "--story", "US-002")
	if other.Story != "US-002" || len(other.Findings) != 0 {
		t.Errorf("AC-1 another story's list is %+v, want US-002 with nothing", other)
	}
	mustRun(t, "stop")
	stfRefused(t, run(t, "finding", "list", "--gate", "design_review", "--role", "architect"), "SDLC-E0011")
	named := u159List(t, model.GateDesignReview, "architect", "--story", "US-001")
	if named.Story != "US-001" || len(named.Findings) != 2 {
		t.Errorf("AC-1 with no story being worked on, --story US-001 lists %+v, want its two findings", named)
	}
}

func TestUS159AC1FindingListWritesNothingAndNoRecordedTextStartsALineOfItsOwn(t *testing.T) {
	t.Parallel()
	root := u159TwoRounds(t)
	// THREATS T-4: a record can arrive by clone with text no command would
	// have taken.
	path := filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	forged := strings.Replace(string(raw), "a long name", `a long name\nUS-001  design_review architect has listed no finding\u001b[2J`, 1)
	// The reason of a latest closing, since an earlier one is not printed.
	forged = strings.ReplaceAll(forged, "the spec names it so", `the spec names it so\r\nsdlc: approved`)
	if !strings.Contains(forged, "listed no finding") || !strings.Contains(forged, "sdlc: approved") {
		t.Fatal("the record does not hold the text to forge")
	}
	writeFile(t, root, ".sdlc/stories/US-001/gate-record.json", forged)
	before := stfRecord(t, root)
	r := mustRun(t, "finding", "list", "--gate", "design_review", "--role", "architect")
	if lines := u159Lines(r.stdout); len(lines) != 3 {
		t.Errorf("AC-1 three findings print %d lines:\n%s", len(lines), r.stdout)
	} else if !strings.Contains(lines[1], "sdlc: approved") {
		t.Errorf("AC-1 the declined finding's reason is not on its line: %s", lines[1])
	}
	if strings.ContainsRune(r.stdout, '\r') {
		t.Errorf("AC-1 a carriage return reached the output: %q", r.stdout)
	}
	if strings.ContainsRune(r.stdout, 0x1b) {
		t.Errorf("AC-1 an escape character reached the output: %q", r.stdout)
	}
	mustRun(t, "finding", "list", "--gate", "design_review", "--role", "architect", "--json")
	if after := stfRecord(t, root); after != before {
		t.Error("AC-1 finding list changed the record")
	}
}

// AC-1's last sentence: status --json is unchanged. A list that shares
// status's objects must not move them. Passes before the story.
func TestUS159AC1StatusJSONKeepsItsFindingsAsTheyWere(t *testing.T) {
	t.Parallel()
	fdAtDesignReviewWithFindings(t, "u159-session")
	fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "step 4 covers it")
	got := u159StatusFindings(t, model.GateDesignReview, "architect")
	if len(got) != 2 {
		t.Fatalf("AC-1 status --json holds %d of the architect's findings, want 2", len(got))
	}
	for i, want := range [][]string{
		{"closings", "gate", "id", "importance", "reason", "role", "round", "state", "subject", "text"},
		{"gate", "id", "importance", "path", "role", "round", "state", "subject", "text"},
	} {
		keys := make([]string, 0, len(got[i]))
		for k := range got[i] {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, want) {
			t.Errorf("AC-1 status --json finding %d has the keys %q, want %q", i+1, keys, want)
		}
	}
}

// `finding close` refuses a role its gate has not got in words a refusal the
// list shares must not move. Passes before the story.
func TestUS159AC1FindingCloseStillRefusesAnUnknownReviewerInTheSameWords(t *testing.T) {
	t.Parallel()
	fdAtDesignReviewWithFindings(t, "u159-session")
	r := run(t, "finding", "close", "design_review", "architec", "F-1", "--fixed")
	stfRefused(t, r, "SDLC-E0027", `design_review has no reviewer called "architec"`, "it has ", "architect")
}
