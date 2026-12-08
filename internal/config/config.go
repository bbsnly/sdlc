// Package config finds the repository the loop is running in and reads the
// contract it works to.
//
// Two files make a project participate: .sdlc/config.json, which this package
// reads, and a "## SDLC Contract" section in the project's CLAUDE.md or
// AGENTS.md, which the assistant reads. Everything else about the loop is the same in every project,
// which is what lets one tool serve a Go service and a Rails app without knowing
// anything about either.
package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// Dir is the directory, relative to the repository root, that holds every file
// the loop owns.
const Dir = ".sdlc"

// File is the configuration file, relative to the repository root.
const File = Dir + "/config.json"

// FormatVersion is the version of the configuration format this release reads
// and writes.
const FormatVersion = 1

// Config is the machine-readable half of a project's contract. The human half
// lives in CLAUDE.md or AGENTS.md; nothing here describes a language or a framework, only
// the commands this project runs and the numbers it holds itself to.
type Config struct {
	Version     int               `json:"version"`
	Backlog     Backlog           `json:"backlog"`
	Git         Git               `json:"git"`
	Commands    map[string]string `json:"commands"`
	Thresholds  Thresholds        `json:"thresholds"`
	Paths       Paths             `json:"paths"`
	Spec        Spec              `json:"spec"`
	Loop        Loop              `json:"loop"`
	Reviews     Reviews           `json:"reviews"`
	Freeze      Freeze            `json:"freeze"`
	HumanGates  HumanGates        `json:"human_gates"`
	Budget      Budget            `json:"budget"`
	Consolidate Consolidate       `json:"consolidate"`
	// Staffing is the section the team replaced, kept only to refuse: the
	// decoder's own reading, any case and any value, null included, since a
	// RawMessage is handed even a null. omitempty, so a file written back from
	// a Config never gains a key it would then refuse.
	Staffing json.RawMessage `json:"staffing,omitempty"`
	Team     Team            `json:"team"`
}

// Lowest is the lowest model and effort one agent may be asked for. An empty
// one is not a limit.
type Lowest struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// Consolidate is when `sdlc status` and `sdlc stop` tell a person that stories
// have finished since the last /sdlc:consolidate.
type Consolidate struct {
	// NudgeAfter is how many stories must have finished since the last
	// consolidation before the line appears. 0 turns it off, and is kept as a
	// value: it is what a person chose, not the default.
	NudgeAfter int `json:"nudge_after"`
}

// Backlog names the file the stories live in. It is deliberately a plain JSON
// file in the repository: a backlog that is not in version control cannot be
// reviewed, and cannot be recovered.
type Backlog struct {
	Path string `json:"path"`
	// DefaultMaturity is the maturity a story without one of its own is
	// worked at (US-070 AC-1): production, unless a person chose lower. Left
	// out where empty, so that a configuration written from a Config made
	// without Default reads back rather than being refused for "".
	DefaultMaturity MaturitySetting `json:"default_maturity,omitempty"`
}

// MaturitySetting is a maturity as the configuration holds one. It decodes
// only as one of the three, and any other value is refused as a setting of
// the wrong type is, naming the setting, the value and the three: read as any
// string, a misspelt level would be a level the loop cannot rank.
type MaturitySetting model.Maturity

// UnmarshalJSON takes one of the three and refuses anything else.
func (m *MaturitySetting) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		// A number, true or false, a list or an object: refused as this
		// setting of the wrong type, as a misspelt level is. Returned as
		// decoding a string gave it, Parse called a valid file not valid JSON.
		if typ, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
			return &json.UnmarshalTypeError{Value: typ.Value, Type: reflect.TypeFor[MaturitySetting]()}
		}
		return err
	}
	if !model.Maturity(s).Valid() {
		return &json.UnmarshalTypeError{Value: strconv.Quote(s), Type: reflect.TypeFor[MaturitySetting]()}
	}
	*m = MaturitySetting(s)
	return nil
}

// Maturity is backlog.default_maturity as the model reads it, production where
// it is not set, which is how every story was worked before the setting.
func (b Backlog) Maturity() model.Maturity {
	return cmp.Or(model.Maturity(b.DefaultMaturity), model.MaturityProduction)
}

// Git describes the branching the project uses. The loop is trunk-only by
// design, so this records which branch trunk is rather than offering a choice.
type Git struct {
	TrunkBranch string `json:"trunk_branch"`
	Remote      bool   `json:"remote"`
	// Worktrees is whether `sdlc start` gives each new story a worktree of its
	// own. A pointer, because a key left out means on and is not the same as
	// one set to false: a project that never heard of the switch has it on.
	Worktrees *bool `json:"worktrees,omitempty"`
}

// WorktreesOn reports whether `sdlc start` gives each new story a worktree of
// its own: unless git.worktrees is false.
func (g Git) WorktreesOn() bool { return g.Worktrees == nil || *g.Worktrees }

// Thresholds are the numbers a gate compares against. A zero means the gate
// that reads it is not enforced.
type Thresholds struct {
	CoverageMin float64 `json:"coverage_min"`
	MutationMin float64 `json:"mutation_min"`
}

// Paths tells the loop which files are tests and which are source, so that it
// can freeze the first and measure the second without guessing.
type Paths struct {
	Tests TestPaths `json:"tests"`
	Src   []string  `json:"src"`

	// ConflictMarkersIntended lists the paths, or globs, where the lines of an
	// unresolved conflict are meant to be, so that a story may add them there:
	// a document that shows what a conflict looks like. Absent from Default(),
	// so that nothing is exempt until a person says so.
	ConflictMarkersIntended []string `json:"conflict_markers_intended,omitempty"`
}

// TestPaths matches a test file by the directory it is in or by its name.
type TestPaths struct {
	Dirs      []string `json:"dirs"`
	FileGlobs []string `json:"file_globs"`
	// NamePattern is the regular expression a test's name is read by: its
	// first group, or the whole match where it has none (US-132 D-4). A
	// correction is held to keep every frozen name, which keeps the core
	// language-neutral; an empty pattern refuses every correction.
	NamePattern string `json:"name_pattern,omitempty"`
}

// Spec is where the project's own documentation lives, for the analysis gate to
// read before it writes anything.
type Spec struct {
	Paths []string `json:"paths"`
}

// Loop bounds the iteration so that a story cannot spin forever.
type Loop struct {
	MaxReviewRounds int `json:"max_review_rounds"`
	MaxReworkRounds int `json:"max_rework_rounds"`
	MaxStopBlocks   int `json:"max_stop_blocks"`
}

// Reviews says where the review policy every reviewer reads is. Policy stays
// empty unless a person names a file, so doctor can tell a file they asked for
// from the default.
type Reviews struct {
	// Gate7Advisory is read only to refuse: true is what the released tool
	// acted on, and moved to team.agents.code-reviewer.can_block; false is a
	// leftover doctor reports.
	Gate7Advisory bool   `json:"gate7_advisory"`
	Policy        string `json:"policy,omitempty"`
}

// Freeze configures test freezing. Allowing new test files after the freeze is
// a real loosening: it lets a second `sdlc freeze` extend a standing freeze
// with a test written after the code, and lets an agent other than the test
// author write one. The test author writes one whatever it says (US-132 D-2),
// since only `sdlc refreeze` or a person's freeze takes it in, and the
// implementer never writes one.
//
// MaxCorrections caps the corrections `sdlc refreeze` takes in one story
// without a person; nil reads as 3, which Default spells out so that the
// configuration page can show it, and 0 turns corrections off.
type Freeze struct {
	AllowNewTestFiles bool `json:"allow_new_test_files"`
	MaxCorrections    *int `json:"max_corrections,omitempty"`
}

// defaultCorrections is how many corrections a story takes when
// freeze.max_corrections is absent: more than three in one story go to a
// person (D-11).
const defaultCorrections = 3

// CorrectionsAllowed is freeze.max_corrections, or 3 where it is absent.
func (f Freeze) CorrectionsAllowed() int {
	n := defaultCorrections
	if f.MaxCorrections != nil {
		n = *f.MaxCorrections
	}
	return n
}

// HumanGates names the points where a person, not the assistant, decides.
//
// PreCommitPausePaths is the paths, as globs from the root, whose change waits
// for a person's approval before it is committed, whatever the story's tier:
// a tier is a word somebody chose, and the files a change touches are what it
// does (US-133). PauseFor decides from both.
type HumanGates struct {
	PreCommitPauseTiers []string `json:"pre_commit_pause_tiers"`
	PreCommitPausePaths []string `json:"pre_commit_pause_paths"`
	DoRAdvocateCheck    bool     `json:"dor_advocate_check"`
}

// DefaultRiskTier is the risk tier of a story that does not name one.
const DefaultRiskTier = "low"

// notARepoMessage is the summary of every SDLC-E code for a directory outside
// a repository, whatever the cause.
const notARepoMessage = "this is not a Git repository"

// PausesBeforeCommit reports whether a story of this risk tier waits for a
// person's approval before it is committed. Tiers are words a person typed into
// two different files, so they compare without regard to case.
func (h HumanGates) PausesBeforeCommit(tier string) bool {
	tier = strings.TrimSpace(tier)
	if tier == "" {
		tier = DefaultRiskTier
	}
	for _, t := range h.PreCommitPauseTiers {
		if strings.EqualFold(strings.TrimSpace(t), tier) {
			return true
		}
	}
	return false
}

// Budget caps what one story may cost and when to say so.
//
// GateHours is the file's own text for gate_hours, a map of gate key to hours.
// A typed map would turn a value of the wrong type into SDLC-E0004 and a null
// into a 0, which is off, and a person who wrote either believed in a number
// that is not there. Kept as written, validate judges every entry and answers
// SDLC-E0045; GateHoursSet is the numbers it holds.
type Budget struct {
	PerStoryUSD    float64         `json:"per_story_usd"`
	AlertFractions []float64       `json:"alert_fractions"`
	GateHours      json.RawMessage `json:"gate_hours,omitempty"`
}

// GateHoursSet is the hours budget.gate_hours gives each gate key, and what is
// wrong with it, as much as a refusal keeps, in the order of the keys so that
// one file gets one message every time. validate refuses a file with any
// problem, so a caller that loaded the configuration reads only numbers the
// loader let through; an entry with a problem is not among the hours.
//
// Absent is the setting off. What is not an object, null included, is refused,
// as is a number that is negative or too large to hold: 0 is how a gate is
// turned off.
func (b Budget) GateHoursSet() (map[string]float64, []string) {
	var p problems
	hours := b.gateHours(&p)
	return hours, p.other
}

// gateHours is GateHoursSet adding its problems to p, so that past the size a
// refusal keeps they are only counted. Kept in a slice, every problem took the
// load of a gate_hours of 100,000 bad keys from 28 MB to 63 MB, and the hook
// loads the file on every tool call.
func (b Budget) gateHours(p *problems) map[string]float64 {
	raw := b.GateHours
	if len(raw) == 0 {
		return nil
	}
	before := p.otherFound
	var entries map[string]json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || entries == nil {
		p.addOther("budget.gate_hours is not an object of hours by gate key")
	}
	hours := map[string]float64{}
	for _, key := range slices.Sorted(maps.Keys(entries)) {
		if number, ok := gateHoursEntry(p, key, entries[key]); ok {
			hours[key] = number
		}
	}
	if p.otherFound > before {
		p.addOther("budget.gate_hours takes a gate key (" + model.GateNames() +
			") and a number of hours, 0 or more")
	}
	return hours
}

// gateHoursEntry is the hours one entry of budget.gate_hours gives its gate, or
// false, with what is wrong with it added to p.
func gateHoursEntry(p *problems, key string, raw json.RawMessage) (float64, bool) {
	gate := model.Gate(key)
	// Decoded as any, so that null is not read as 0; one too large to hold is
	// an error that leaves a 0 behind, and is not a number either.
	var value any
	err := json.Unmarshal(raw, &value)
	number, isNumber := value.(float64)
	isNumber = isNumber && err == nil
	bad := 0
	if !gate.Valid() {
		bad++
	}
	if !isNumber || number < 0 {
		bad++
	}
	switch {
	case bad == 0:
		return number, true
	case p.full():
		p.count(&p.otherFound, bad)
		return 0, false
	}
	// A key that is no gate is the file's own text, quoted and cut: written raw
	// after budget.gate_hours., "x\ny" put a line of the file's into the
	// refusal, and a key of a megabyte made a refusal of one.
	name := key
	if !gate.Valid() {
		name = quoted(key)
		p.addOther(fmt.Sprintf("budget.gate_hours has the key %s, which is not a gate key", name))
	}
	switch {
	case !isNumber:
		p.addOther(fmt.Sprintf("budget.gate_hours.%s is not a number of hours", name))
	case number < 0:
		p.addOther(fmt.Sprintf("budget.gate_hours.%s is %v, and 0 is how it is turned off", name, number))
	}
	return 0, false
}

// Default is the configuration a project gets before it changes anything. It is
// also the base every load starts from, so a field left out of a hand-edited
// file keeps its documented value rather than becoming zero.
func Default() Config {
	return Config{
		Version:    FormatVersion,
		Backlog:    Backlog{Path: "user_stories.json", DefaultMaturity: MaturitySetting(model.MaturityProduction)},
		Git:        Git{TrunkBranch: "main"},
		Commands:   map[string]string{},
		Thresholds: Thresholds{CoverageMin: 80, MutationMin: 70},
		Paths: Paths{
			Tests: TestPaths{
				Dirs: []string{"tests/", "test/"},
				FileGlobs: []string{
					"*_test.go", "*.test.ts", "*.spec.ts",
					"test_*.py", "*_test.py", "*Test.java", "*_spec.rb",
				},
			},
			Src: []string{"src/", "internal/", "pkg/", "cmd/", "lib/"},
		},
		Spec:       Spec{Paths: []string{"docs/", "spec/", "README.md"}},
		Loop:       Loop{MaxReviewRounds: 2, MaxReworkRounds: 3, MaxStopBlocks: 3},
		Freeze:     Freeze{AllowNewTestFiles: false, MaxCorrections: new(defaultCorrections)},
		HumanGates: HumanGates{PreCommitPauseTiers: []string{"high"}, PreCommitPausePaths: []string{}},
		Budget:     Budget{PerStoryUSD: 60, AlertFractions: []float64{0.5, 0.8, 1.0}},
		// What the default efforts give. A load does not start from it (decode).
		Team: Team{EffortCeiling: new(DefaultEffortCeiling)},
		// A project that sets nothing is nudged: two stories are the least a
		// pattern can stand on, and three keeps the line from nagging after each.
		Consolidate: Consolidate{NudgeAfter: 3},
	}
}

// BacklogPath is the backlog file as an absolute path under root.
func (c Config) BacklogPath(root string) string {
	p := c.Backlog.Path
	if p == "" {
		p = Default().Backlog.Path
	}
	return filepath.Join(root, filepath.FromSlash(p))
}

// FindRoot returns the root of the repository containing start.
//
// It walks up looking for .git rather than asking git, because the hooks call
// this on every tool use and a subprocess there costs more than the whole rest
// of the check. A worktree and a submodule both have .git as a file, so both
// are found the same way.
func FindRoot(start string) (string, error) {
	if wt := os.Getenv("GIT_WORK_TREE"); wt != "" {
		if abs, err := filepath.Abs(wt); err == nil {
			return abs, nil
		}
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", sdlcerr.New(sdlcerr.NotAGitRepo,
			notARepoMessage,
			"the current directory could not be resolved").WithCause(err)
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	ceilings := ceilingEntries(os.Getenv)
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", sdlcerr.New(sdlcerr.NotAGitRepo,
				notARepoMessage,
				"sdlc looked for .git in "+start+" and in every directory above it")
		}
		if i := slices.IndexFunc(ceilings, func(c ceiling) bool { return c.dir == parent }); i >= 0 {
			// The fix names the entry as it is written in the variable, which
			// is where it has to be taken out, not the directory it resolves to.
			return "", sdlcerr.New(sdlcerr.NotAGitRepo,
				notARepoMessage,
				"sdlc looked for .git in "+start+" and above it, as far as "+parent+
					", which GIT_CEILING_DIRECTORIES says not to look in").
				WithFix("take " + ceilings[i].written + " out of GIT_CEILING_DIRECTORIES, or unset it: this " +
					"directory may be inside a repository that the ceiling hides, and \"git init\" would start " +
					"another in it")
		}
		dir = parent
	}
}

// CeilingDirectories is GIT_CEILING_DIRECTORIES as git reads it: absolute
// paths, separated as PATH is, that the search for a repository does not climb
// into. An empty entry says the entries after it are not symlinks. Git stopped
// there while this went on up, and a repository git would not use was the one
// sdlc worked in.
func CeilingDirectories(getenv func(string) string) []string {
	entries := ceilingEntries(getenv)
	out := make([]string, 0, len(entries))
	for _, c := range entries {
		out = append(out, c.dir)
	}
	return out
}

// ceiling is one entry of GIT_CEILING_DIRECTORIES: as it is written, and the
// directory git takes it to name.
type ceiling struct{ written, dir string }

func ceilingEntries(getenv func(string) string) []ceiling {
	var out []ceiling
	resolve := true
	for _, entry := range filepath.SplitList(getenv("GIT_CEILING_DIRECTORIES")) {
		if entry == "" {
			resolve = false
			continue
		}
		dir := filepath.Clean(entry)
		if resolve {
			if resolved, err := filepath.EvalSymlinks(dir); err == nil {
				dir = resolved
			}
		}
		out = append(out, ceiling{written: entry, dir: dir})
	}
	return out
}

// Load reads root/.sdlc/config.json over the defaults.
func Load(root string) (Config, error) {
	raw, err := Read(root)
	if err != nil {
		return Config{}, err
	}
	return Parse(raw)
}

// Read is the bytes of the configuration file under root, with Load's
// refusals for one that is not there or cannot be opened: for a caller that
// parses them and walks the document too, reading the file once (US-129, AC-5).
func Read(root string) ([]byte, error) {
	path := filepath.Join(root, filepath.FromSlash(File))
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, sdlcerr.New(sdlcerr.NotInitialised,
			"this project has not been set up for the loop",
			"there is no "+File+" in "+root)
	case err != nil:
		return nil, sdlcerr.New(sdlcerr.ConfigUnreadable,
			File+" could not be read",
			"opening it failed").WithCause(err)
	}
	return raw, nil
}

// byteOrderMark is what Windows PowerShell 5 starts a file it saves with.
const byteOrderMark = "\ufeff"

// Parse is Load for the bytes of a configuration file, read from wherever they
// are: the landing reads the commands and thresholds trunk commits, from git's
// objects, and never the file on disk.
func Parse(raw []byte) (Config, error) {
	// Windows PowerShell 5 saves a file with a byte order mark, and the file is
	// otherwise fine.
	raw = bytes.TrimPrefix(raw, []byte(byteOrderMark))
	cfg, err := decode(raw)
	if err != nil {
		// A setting of the wrong type is valid JSON, and a JSON checker finds
		// nothing wrong with it, so the message names the setting instead.
		var typ *json.UnmarshalTypeError
		if errors.As(err, &typ) && typ.Type == reflect.TypeFor[MaturitySetting]() && typ.Field == "" {
			// encoding/json adds no field or offset to an error a type's own
			// UnmarshalJSON returns, and backlog.default_maturity is the one
			// setting of this type.
			typ.Field, typ.Offset = "backlog.default_maturity", int64(max(0, bytes.Index(raw, []byte(`"default_maturity"`))))
		}
		if errors.As(err, &typ) && typ.Field != "" {
			return Config{}, sdlcerr.New(sdlcerr.ConfigUnreadable,
				File+" has a setting of the wrong type",
				typ.Field+" should be "+kindOf(typ.Type)+", not "+valueOf(typ.Value)+
					", at "+position(raw, typ.Offset)).WithCause(err)
		}
		return Config{}, sdlcerr.New(sdlcerr.ConfigUnreadable,
			File+" is not valid JSON",
			describeJSONError(raw, err)).WithCause(err)
	}
	if err = cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// ForRules reads root/.sdlc/config.json for the hook's rules. A file refused
// only for a setting the team replaced, or for its team section, was read, and
// its values are the project's own: read as the defaults, a project that
// upgraded with a staffing section would have its test paths, backlog, trunk and
// limits dropped while a model works. So such a file answers with its values,
// and the refusal it set aside. Anything else, a file from a newer format among
// it, answers as Load does.
func ForRules(root string) (cfg Config, setAside, err error) {
	cfg, err = Load(root)
	if err == nil {
		return cfg, nil, nil
	}
	raw, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if readErr != nil {
		return Config{}, nil, err
	}
	read, decodeErr := decode(bytes.TrimPrefix(raw, []byte(byteOrderMark)))
	if decodeErr != nil {
		return Config{}, nil, err
	}
	var p problems
	read.check(&p)
	if p.otherFound > 0 || p.empty() {
		return Config{}, nil, err
	}
	return read, err, nil
}

// validate refuses the settings the loop cannot honour, every one of them in
// one message. Each was accepted once and quietly did something else: a file
// from a newer release had what this one did not know dropped, a backlog
// outside the repository was neither committed with the work nor protected
// while a story ran, and a negative limit was a limit turned off.
func (c Config) validate() error {
	p := problems{mapOld: true}
	c.check(&p)
	switch {
	case p.empty():
		return nil
	case p.oldFound > 0:
		return sdlcerr.New(sdlcerr.OldSettingReplaced,
			File+" holds settings the team section replaced", p.text())
	case p.teamFound > 0:
		return sdlcerr.New(sdlcerr.TeamUnusable,
			File+" has a team section sdlc cannot use", p.text())
	}
	return sdlcerr.New(sdlcerr.ConfigInvalid,
		File+" has settings sdlc cannot use", p.text())
}

// check adds every problem in the file. The settings a file holds once each go
// in first, so the version, backlog.path, reviews.policy and the limits that
// are one number each are always in the text; then the old keys, the team and
// the lists of entries, which a file can hold without bound, in the order of
// the code a person fixes first. Added before the rest, a large staffing or
// team section filled the refusal and left the version counted in "and N more".
// A list's problems, a negative gate_hours entry or a conflict-marker path
// outside the repository among them, can be counted there: added before the old
// keys, a long list leaves an E0087 naming none of the settings it is about,
// and one list still pushes out another.
func (c Config) check(p *problems) {
	switch {
	case c.Version > FormatVersion:
		p.addOther(fmt.Sprintf("version is %d, and this sdlc reads version %d: "+
			"a newer sdlc wrote the file, so upgrade sdlc", c.Version, FormatVersion))
	case c.Version < 1:
		p.addOther(fmt.Sprintf("version is %d, and the format is version %d",
			c.Version, FormatVersion))
	}
	if path := c.Backlog.Path; path != "" && !filepath.IsLocal(filepath.FromSlash(path)) {
		p.addOther(fmt.Sprintf("backlog.path is %s, which leaves the repository: "+
			"give it relative to the repository root", quoted(path)))
	}
	if path := c.Reviews.Policy; path != "" && !reviewPolicyPathOK(path) {
		p.addOther(fmt.Sprintf("reviews.policy is %s: give a file relative to the repository root, "+
			"with no `..` in it and none of the characters the shell rules cannot hold in a name: white space, "+
			"a control or format character, a quote, a backslash, a backtick, or any of $;&|<>()", quoted(path)))
	}
	for _, n := range []struct {
		name  string
		value float64
	}{
		{"thresholds.coverage_min", c.Thresholds.CoverageMin},
		{"thresholds.mutation_min", c.Thresholds.MutationMin},
		{"loop.max_review_rounds", float64(c.Loop.MaxReviewRounds)},
		{"loop.max_rework_rounds", float64(c.Loop.MaxReworkRounds)},
		{"loop.max_stop_blocks", float64(c.Loop.MaxStopBlocks)},
		{"budget.per_story_usd", c.Budget.PerStoryUSD},
	} {
		if n.value < 0 {
			p.addOther(fmt.Sprintf("%s is %v, and 0 is how it is turned off", n.name, n.value))
		}
	}
	if n := c.Consolidate.NudgeAfter; n < 0 {
		p.addOther(fmt.Sprintf("consolidate.nudge_after is %d, and it must be 0 or more: "+
			"0 turns the reminder to run /sdlc:consolidate off", n))
	}
	if n := c.Freeze.CorrectionsAllowed(); n < 0 {
		p.addOther(fmt.Sprintf("freeze.max_corrections is %d, and it must be 0 or more: "+
			"0 turns corrections by sdlc refreeze off", n))
	}
	// Compiled here and not in a package variable: init() is on the latency
	// path of every tool call.
	if _, err := regexp.Compile(c.Paths.Tests.NamePattern); err != nil {
		p.addOther(fmt.Sprintf("paths.tests.name_pattern is %s, which is not a regular expression: %v",
			quoted(c.Paths.Tests.NamePattern), err))
	}
	c.checkOld(p)
	c.Team.check(p)
	c.Budget.gateHours(p)
	c.Paths.checkConflictMarkers(p)
	c.HumanGates.checkPausePaths(p)
}

// reviewPolicyPathOK is whether a path can be the review policy. A `..` segment
// is refused even where it stays inside: `l/../secret.txt`, with l a link out,
// cleans to a name inside and a reader of the path as written gets the file
// outside. A name the shell rules read apart from how they hold it is refused
// too: with one of these in the path, `echo x > '<path>'` was allowed though the
// path was held, so the rule that holds the policy would not have held it.
func reviewPolicyPathOK(p string) bool {
	return filepath.IsLocal(filepath.FromSlash(p)) && path.Clean(p) != "." && !strings.HasSuffix(p, "/") &&
		!slices.Contains(strings.Split(p, "/"), "..") && !strings.ContainsFunc(p, unheldInAName)
}

// unheldInAName is a character the shell rules cannot hold in a name.
func unheldInAName(r rune) bool {
	return strings.ContainsRune("\"'\\`$;&|<>()", r) || unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Cf, r)
}

// ReviewPolicyPath is where the review policy is, relative to the repository
// root and as written. Whether a file is there is for the caller: no file means
// the project has no policy.
func (c Config) ReviewPolicyPath() string {
	if c.Reviews.Policy == "" {
		return defaultReviewPolicy
	}
	return c.Reviews.Policy
}

// defaultReviewPolicy is the review policy where reviews.policy names none.
const defaultReviewPolicy = "REVIEW.md"

func bringBackPathOK(p string) bool {
	at := strings.TrimSuffix(p, "/")
	return at != "" && at != "." && path.Clean(at) == at && filepath.IsLocal(filepath.FromSlash(at)) &&
		!strings.ContainsAny(p, `\*?[`)
}

// UnknownKeys names every setting in root/.sdlc/config.json that the
// configuration does not have, dotted as the documentation spells them. A
// misspelled setting is read as no setting at all and its default applies,
// with nothing said. A key starting with _ is a comment, and `commands` takes
// any name. A file that does not load names nothing: Load says why.
func UnknownKeys(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil {
		return nil
	}
	return UnknownKeysIn(raw)
}

// UnknownKeysIn is UnknownKeys for the file's bytes, already read.
func UnknownKeysIn(raw []byte) []string {
	var doc any
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte(byteOrderMark)), &doc) != nil {
		return nil
	}
	var unknown []string
	unknownIn(doc, reflect.TypeFor[Config](), "", &unknown)
	sort.Strings(unknown)
	return unknown
}

func unknownIn(v any, t reflect.Type, prefix string, unknown *[]string) {
	object, ok := v.(map[string]any)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// A map of entries, such as team.agents, is walked into each entry: a
	// misspelt key there was a floor a person believed in that was not there.
	if ok && t.Kind() == reflect.Map && t.Key().Kind() == reflect.String {
		for _, key := range slices.Sorted(maps.Keys(object)) {
			unknownIn(object[key], t.Elem(), prefix+key+".", unknown)
		}
		return
	}
	if !ok || t.Kind() != reflect.Struct {
		return
	}
	for key, value := range object {
		if strings.HasPrefix(key, "_") {
			continue
		}
		// encoding/json matches a field's name without regard to case, so a
		// key it reads is not one to report.
		field, found := t.FieldByNameFunc(func(name string) bool {
			f, _ := t.FieldByName(name)
			tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			return strings.EqualFold(tag, key)
		})
		if !found {
			*unknown = append(*unknown, prefix+key)
			continue
		}
		unknownIn(value, field.Type, prefix+key+".", unknown)
	}
}

// kindOf says what a setting takes, in the words of JSON rather than Go.
func kindOf(t reflect.Type) string {
	if t == reflect.TypeFor[MaturitySetting]() {
		return "one of " + model.MaturityNames()
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "a whole number"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Slice, reflect.Array:
		return "a list"
	default:
		return "an object"
	}
}

// valueOf says what was found instead. encoding/json names a number that does
// not fit with the number itself, "number 1.5".
func valueOf(v string) string {
	kind, number, _ := strings.Cut(v, " ")
	switch kind {
	case "number":
		if number != "" {
			return number
		}
		return "a number"
	case "string":
		return "a string"
	case "bool":
		return "true or false"
	case "array":
		return "a list"
	case "object":
		return "an object"
	default:
		return v
	}
}

// Project is a repository that takes part in the loop, already resolved.
type Project struct {
	Root   string
	Config Config
}

// Open finds the repository containing start and reads its configuration.
func Open(start string) (*Project, error) {
	root, err := FindRoot(start)
	if err != nil {
		return nil, err
	}
	cfg, err := Load(root)
	if err != nil {
		return nil, err
	}
	return &Project{Root: root, Config: cfg}, nil
}

// Path joins a repository-relative slash path onto the project root.
func (p *Project) Path(rel ...string) string {
	parts := append([]string{p.Root}, rel...)
	return filepath.Join(parts...)
}

// describeJSONError turns a byte offset into a line and column, because "invalid
// character '}' looking for beginning of object key string" is only useful once
// you know where to look.
func describeJSONError(raw []byte, err error) string {
	var offset int64 = -1
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syn):
		offset = syn.Offset
	case errors.As(err, &typ):
		offset = typ.Offset
	}
	if offset < 0 || offset > int64(len(raw)) {
		return err.Error()
	}
	return "the JSON stops making sense at " + position(raw, offset)
}

// position is a byte offset as a line and column.
func position(raw []byte, offset int64) string {
	offset = min(max(offset, 0), int64(len(raw)))
	before := string(raw[:offset])
	line := strings.Count(before, "\n") + 1
	col := offset - int64(strings.LastIndex(before, "\n"))
	return "line " + strconv.Itoa(line) + ", column " + strconv.FormatInt(col, 10)
}
