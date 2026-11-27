package config

// US-070 AC-1: `.sdlc/config.json` accepts `backlog.default_maturity`, one of
// poc, mvp and production, which defaults to production, so that a project
// that sets nothing is worked exactly as today. A value outside the three is
// refused as any setting the loop cannot use is, by Parse and so by Load and
// `sdlc doctor`. The Go field's name is the plan's: the setting is read here as
// JSON, by its key.

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// us070Config is a configuration with backlog.default_maturity set to value.
func us070Config(value string) []byte {
	return []byte(`{"version": 1, "backlog": {"path": "user_stories.json", "default_maturity": ` +
		string(must(json.Marshal(value))) + `}}`)
}

func must(raw []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return raw
}

func TestAC1BacklogDefaultMaturityIsASettingAndDefaultsToProduction(t *testing.T) {
	t.Parallel()
	if unknown := UnknownKeysIn(us070Config("poc")); slices.Contains(unknown, "backlog.default_maturity") {
		t.Errorf("AC-1 backlog.default_maturity is reported as a setting this sdlc does not know: %v", unknown)
	}
	var defaults struct {
		Backlog map[string]any `json:"backlog"`
	}
	if err := json.Unmarshal(must(json.Marshal(Default())), &defaults); err != nil {
		t.Fatal(err)
	}
	if got := defaults.Backlog["default_maturity"]; got != "production" {
		t.Errorf("AC-1 backlog.default_maturity defaults to %v, want production, so that a project that sets nothing is worked as today", got)
	}
	for _, level := range []string{"poc", "mvp", "production"} {
		cfg, err := Parse(us070Config(level))
		if err != nil {
			t.Errorf("AC-1 backlog.default_maturity %q is refused: %v", level, err)
			continue
		}
		var got struct {
			Backlog map[string]any `json:"backlog"`
		}
		if err := json.Unmarshal(must(json.Marshal(cfg)), &got); err != nil {
			t.Fatal(err)
		}
		if got.Backlog["default_maturity"] != level {
			t.Errorf("AC-1 backlog.default_maturity %q reads back as %v", level, got.Backlog["default_maturity"])
		}
	}
}

// A value outside the three is refused, and the refusal names the setting and
// the values it takes. A capital, a word of another loop, and an empty string
// are each outside.
func TestAC1ABacklogDefaultMaturityOutsideTheThreeIsRefused(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"spike", "POC", "Production", "prod", "", "poc "} {
		_, err := Parse(us070Config(value))
		if err == nil {
			t.Errorf("AC-1 backlog.default_maturity %q was accepted", value)
			continue
		}
		var e *sdlcerr.Error
		if !errors.As(err, &e) {
			t.Errorf("AC-1 backlog.default_maturity %q was refused with %v, not an sdlc error", value, err)
			continue
		}
		said := e.Render()
		for _, want := range []string{"default_maturity", "poc", "mvp", "production"} {
			if !strings.Contains(said, want) {
				t.Errorf("AC-1 the refusal of backlog.default_maturity %q does not say %q:\n%s", value, want, said)
			}
		}
	}
}
