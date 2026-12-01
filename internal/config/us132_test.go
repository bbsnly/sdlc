package config

// US-132 AC-2(c) and AC-2(e), the configuration's share. freeze.max_corrections
// caps how many corrections a story takes without a person: absent it is 3,
// 0 turns corrections off, and a negative value is refused (D-11, THREATS
// T-8). paths.tests.name_pattern is the regular expression a test's name is
// read by (D-4), so it has to compile. The cap is asked through the method set
// so that this package compiles before it is written; the test plan names it:
// func (f Freeze) CorrectionsAllowed() int.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

func u132Body(freeze, tests string) string {
	return `{"version":1,"freeze":` + freeze + `,"paths":{"tests":` + tests + `}}`
}

// u132Allowed is cfg.Freeze.CorrectionsAllowed(), asked through the method set.
func u132Allowed(t *testing.T, f Freeze) int {
	t.Helper()
	m := reflect.ValueOf(f).MethodByName("CorrectionsAllowed")
	if !m.IsValid() {
		t.Fatal("AC-2 Freeze has no CorrectionsAllowed method: the cap is read with func (f Freeze) CorrectionsAllowed() int")
	}
	got, ok := reflect.TypeAssert[func() int](m)
	if !ok {
		t.Fatalf("AC-2 Freeze.CorrectionsAllowed is %s, want func() int", m.Type())
	}
	return got()
}

// AC-2: both settings are ones this version knows, so doctor names neither.
func TestAC2FreezeMaxCorrectionsAndTheTestNamePatternAreKnownSettings(t *testing.T) {
	t.Parallel()
	raw := u132Body(`{"allow_new_test_files":false,"max_corrections":2}`,
		`{"dirs":["test/"],"file_globs":["*_test.go"],"name_pattern":"(?m)^func (Test\\w*)\\("}`)
	if unknown := UnknownKeysIn([]byte(raw)); len(unknown) != 0 {
		t.Errorf("AC-2 the settings are reported unknown: %v", unknown)
	}
}

// AC-2(e) with D-11: absent is 3, 0 is off and not absent, a number is itself.
func TestAC2EMaxCorrectionsIsThreeWhenAbsentAndZeroTurnsCorrectionsOff(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		freeze string
		want   int
	}{
		{"AC-2e absent", `{"allow_new_test_files":false}`, 3},
		{"AC-2e zero", `{"max_corrections":0}`, 0},
		{"AC-2e five", `{"max_corrections":5}`, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := Parse([]byte(u132Body(tc.freeze, `{"dirs":["test/"]}`)))
			if err != nil {
				t.Fatalf("AC-2 %s does not read: %v", tc.freeze, err)
			}
			if got := u132Allowed(t, cfg.Freeze); got != tc.want {
				t.Errorf("AC-2(e) freeze %s allows %d corrections, want %d", tc.freeze, got, tc.want)
			}
		})
	}
}

// AC-2(e) and AC-2(c): a negative cap and a name pattern that is not a
// regular expression are refused, naming the setting.
func TestAC2ANegativeCapAndANamePatternThatDoesNotCompileAreRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, raw, setting string
	}{
		{"AC-2e a negative cap", u132Body(`{"max_corrections":-1}`, `{"dirs":["test/"]}`), "freeze.max_corrections"},
		{"AC-2c a pattern that does not compile", u132Body(`{}`, `{"dirs":["test/"],"name_pattern":"func (Test"}`), "paths.tests.name_pattern"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse([]byte(tc.raw))
			if err == nil {
				t.Fatalf("AC-2 %s was read without a word", tc.raw)
			}
			said := err.Error()
			if coded, ok := errors.AsType[*sdlcerr.Error](err); ok {
				said = coded.Render()
			}
			if !strings.Contains(said, tc.setting) {
				t.Errorf("AC-2 the refusal does not name %s:\n%s", tc.setting, said)
			}
		})
	}
}
