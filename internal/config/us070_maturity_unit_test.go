package config

// US-070 AC-1 unit rows beside us070_test.go: a default_maturity that is not a
// string at all is refused as one outside the three is, and the maturity the
// model reads from the setting is production where nothing is set.

import (
	"errors"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// The file is valid JSON, so a refusal that calls it invalid, at the first
// byte of the value as if that were the file's, sends a person looking for a
// fault that is not there: the setting is named, as any other of the wrong
// type is.
func TestAC1ABacklogDefaultMaturityThatIsNotAStringIsRefusedAsASettingOfTheWrongType(t *testing.T) {
	t.Parallel()
	for _, value := range []string{`1`, `true`, `["poc"]`, `{"level":"poc"}`} {
		_, err := Parse([]byte(`{"version": 1, "backlog": {"path": "user_stories.json", "default_maturity": ` + value + `}}`))
		var e *sdlcerr.Error
		if !errors.As(err, &e) {
			t.Errorf("AC-1 backlog.default_maturity %s gives %v, not an sdlc error", value, err)
			continue
		}
		if e.Code != sdlcerr.ConfigUnreadable || e.What != File+" has a setting of the wrong type" ||
			!strings.Contains(e.Why, "backlog.default_maturity") {
			t.Errorf("AC-1 backlog.default_maturity %s is refused as %s %q (%q), want the setting of the wrong type named",
				value, e.Code, e.What, e.Why)
		}
	}
	// The control: a value of the wrong type in another setting is named so.
	_, err := Parse([]byte(`{"version": 1, "backlog": {"path": 1}}`))
	var e *sdlcerr.Error
	if !errors.As(err, &e) || e.What != File+" has a setting of the wrong type" || !strings.Contains(e.Why, "backlog.path") {
		t.Errorf("AC-1 the control: backlog.path 1 gives %v", err)
	}
}

func TestAC1TheMaturityABacklogSettingGivesIsProductionWhereNothingIsSet(t *testing.T) {
	t.Parallel()
	for setting, want := range map[MaturitySetting]model.Maturity{
		"": model.MaturityProduction, "poc": model.MaturityPoC, "mvp": model.MaturityMVP, "production": model.MaturityProduction,
	} {
		if got := (Backlog{DefaultMaturity: setting}).Maturity(); got != want {
			t.Errorf("AC-1 backlog.default_maturity %q gives the maturity %q, want %q", setting, got, want)
		}
	}
	if got := Default().Backlog.Maturity(); got != model.MaturityProduction {
		t.Errorf("AC-1 the default configuration gives the maturity %q, want production", got)
	}
}
