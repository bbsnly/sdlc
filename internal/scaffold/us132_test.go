package scaffold

// US-132 AC-2(c) with D-4: a frozen test function is found by a regular
// expression the project sets, paths.tests.name_pattern, so that the core
// stays language-neutral; `sdlc init` writes one for each stack it knows,
// and an empty one where it found none, which fails the condition closed. A
// name is the pattern's first group, or the whole match where it has none.

import (
	"encoding/json"
	"regexp"
	"slices"
	"testing"

	"github.com/bbsnly/sdlc/internal/config"
)

// u132Samples is a test file of each stack, the names its tests have, and a
// function in it that is not a test.
var u132Samples = map[string]struct {
	body   string
	names  []string
	helper string
}{
	"Go": {"package billing\n\nimport \"testing\"\n\nfunc TestAC1RefusesAZeroTotal(t *testing.T) {}\n\n" +
		"func TestAC2RefundsTheWholeTotal(t *testing.T) {\n}\n\nfunc helper() {}\n",
		[]string{"TestAC1RefusesAZeroTotal", "TestAC2RefundsTheWholeTotal"}, "helper"},
	"Rust": {"#[cfg(test)]\nmod tests {\n    #[test]\n    fn ac1_refuses_a_zero_total() {}\n\n" +
		"    #[test]\n    fn ac2_refunds_the_whole_total() {}\n\n    fn helper() {}\n}\n",
		[]string{"ac1_refuses_a_zero_total", "ac2_refunds_the_whole_total"}, "helper"},
	"Node": {"import { test, it } from 'vitest'\n\ntest('AC-1 refuses a zero total', () => {})\n\n" +
		"it(\"AC-2 refunds the whole total\", () => {})\n\nfunction helper() {}\n",
		[]string{"AC-1 refuses a zero total", "AC-2 refunds the whole total"}, "helper"},
	"Python": {"def test_ac1_refuses_a_zero_total():\n    pass\n\n\nclass TestRefund:\n" +
		"    def test_ac2_refunds_the_whole_total(self):\n        pass\n\n\ndef helper():\n    pass\n",
		[]string{"test_ac1_refuses_a_zero_total", "test_ac2_refunds_the_whole_total"}, "helper"},
}

// u132Names is every name pattern finds in body.
func u132Names(pattern *regexp.Regexp, body string) []string {
	var names []string
	for _, m := range pattern.FindAllStringSubmatch(body, -1) {
		name := m[0]
		if len(m) > 1 {
			name = m[1]
		}
		names = append(names, name)
	}
	return names
}

func TestAC2InitWritesATestNamePatternForEveryStackAndAnEmptyOneForNone(t *testing.T) {
	for _, stack := range ccStacks {
		t.Run("AC-2c "+stack.name, func(t *testing.T) {
			_, raw := ccInit(t, stack.files)
			var doc struct {
				Paths struct {
					Tests map[string]json.RawMessage `json:"tests"`
				} `json:"paths"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			written, ok := doc.Paths.Tests["name_pattern"]
			if !ok {
				t.Fatalf("AC-2(c) init does not write paths.tests.name_pattern:\n%s", raw)
			}
			var pattern string
			if err := json.Unmarshal(written, &pattern); err != nil {
				t.Fatalf("AC-2(c) paths.tests.name_pattern is %s, not a string", written)
			}
			if _, err := config.Parse(raw); err != nil {
				t.Errorf("AC-2(c) the configuration init writes does not read back: %v", err)
			}
			sample, known := u132Samples[stack.name]
			if !known {
				if pattern != "" {
					t.Errorf("AC-2(c) with no stack found, init writes a name pattern, %q, for a language it does not know", pattern)
				}
				return
			}
			re, err := regexp.Compile(pattern)
			if err != nil || pattern == "" {
				t.Fatalf("AC-2(c) the %s name pattern %q does not compile: %v", stack.name, pattern, err)
			}
			got := u132Names(re, sample.body)
			for _, want := range sample.names {
				if !slices.Contains(got, want) {
					t.Errorf("AC-2(c) the %s name pattern %q does not find %q in a test file; it finds %q", stack.name, pattern, want, got)
				}
			}
			if slices.Contains(got, sample.helper) {
				t.Errorf("AC-2(c) the %s name pattern %q takes %q, which is not a test, for one", stack.name, pattern, sample.helper)
			}
		})
	}
}
