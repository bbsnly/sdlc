// Package model holds the loop's vocabulary: a story, the gates it passes
// through, and the record kept of each one.
//
// Nothing here touches the disk. The types are the shapes the JSON files on
// disk already have, so that a project set up by an earlier version of this
// tool -- or by the shell kit it replaces -- keeps working.
//
// cli and hook never import each other, so a rule both of them ask, such as
// which review stands (Record.StandingReview), lives here, where neither can
// keep a copy of its own that drifts.
package model

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bbsnly/sdlc/internal/pathrules"
)

// Status is where a story stands in the backlog.
type Status string

// The statuses a story can hold. A story moves forward through them; the loop
// never invents one that is not here.
const (
	StatusTodo          Status = "todo"
	StatusReady         Status = "ready"
	StatusInProgress    Status = "in_progress"
	StatusAwaitingHuman Status = "awaiting_human"
	StatusBlocked       Status = "blocked"
	StatusDone          Status = "done"
	StatusDropped       Status = "dropped"
)

// Statuses lists every valid status, in the order a story usually meets them.
var Statuses = []Status{
	StatusTodo, StatusReady, StatusInProgress,
	StatusAwaitingHuman, StatusBlocked, StatusDone, StatusDropped,
}

// Valid reports whether s is a status the loop knows.
func (s Status) Valid() bool { return slices.Contains(Statuses, s) }

// AcceptanceCriterion is one testable statement about the finished story,
// written in EARS form so that it can be read as a test without translation.
type AcceptanceCriterion struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Type string `json:"type,omitempty"`
}

// Decision records a human choice made about the story, so that the reasoning
// survives the session it was made in.
type Decision struct {
	At   string `json:"at,omitempty"`
	By   string `json:"by,omitempty"`
	Text string `json:"text,omitempty"`
}

// Story is one unit of work: small enough to finish in a single iteration, and
// described well enough that its tests can be written before its code.
type Story struct {
	ID                 string                `json:"id"`
	Title              string                `json:"title"`
	AsA                string                `json:"as_a,omitempty"`
	IWant              string                `json:"i_want,omitempty"`
	SoThat             string                `json:"so_that,omitempty"`
	Priority           *int                  `json:"priority,omitempty"`
	Status             Status                `json:"status"`
	RiskTier           string                `json:"risk_tier,omitempty"`
	Maturity           Maturity              `json:"maturity,omitempty"`
	DependsOn          []string              `json:"depends_on,omitempty"`
	AcceptanceCriteria []AcceptanceCriterion `json:"acceptance_criteria"`
	NonGoals           []string              `json:"non_goals,omitempty"`
	Decisions          []Decision            `json:"decisions,omitempty"`
	Notes              string                `json:"notes,omitempty"`
	Created            string                `json:"created,omitempty"`
	Updated            string                `json:"updated,omitempty"`
}

// CriteriaDigest is the hex SHA-256 of the story's acceptance criteria, in
// order: each criterion's id, type and text written as its byte length, a
// colon and its raw bytes. The freeze keeps it so that a correction can be
// refused once a criterion has moved (US-132 AC-2(a)). JSON is not used
// because encoding/json escapes some bytes and repairs invalid UTF-8, so two
// different criteria could share its digest (D-16).
func (s Story) CriteriaDigest() string {
	h := sha256.New()
	for _, c := range s.AcceptanceCriteria {
		for _, field := range []string{c.ID, c.Type, c.Text} {
			h.Write([]byte(strconv.Itoa(len(field)) + ":" + field))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Backlog is the ordered set of stories a project intends to build. It is a
// plain file in the repository on purpose: a backlog outside version control
// cannot be reviewed and cannot be recovered.
type Backlog struct {
	Schema  string  `json:"_schema,omitempty"`
	Stories []Story `json:"stories"`
}

// Find returns the story with the given id.
func (b *Backlog) Find(id string) (*Story, bool) {
	for i := range b.Stories {
		if b.Stories[i].ID == id {
			return &b.Stories[i], true
		}
	}
	return nil, false
}

// IDs returns every story id in backlog order.
func (b *Backlog) IDs() []string {
	out := make([]string, 0, len(b.Stories))
	for _, s := range b.Stories {
		out = append(out, s.ID)
	}
	return out
}

// Without is a copy of the backlog with the named stories left out: what
// another checkout of the repository holds, so that choosing from what is left
// is choosing as if they were not there. A story that depends on one of them is
// left waiting, as it is on any story the backlog does not have done.
func (b *Backlog) Without(ids ...string) *Backlog {
	out := &Backlog{Schema: b.Schema, Stories: make([]Story, 0, len(b.Stories))}
	for _, s := range b.Stories {
		if !slices.Contains(ids, s.ID) {
			out.Stories = append(out.Stories, s)
		}
	}
	return out
}

// Selection is the answer to "what should I work on now", with the reason
// attached so that a user who disagrees can see what drove it.
type Selection struct {
	Story  *Story
	Resume bool
}

// Next picks the story to work on.
//
// A story already under way wins, always: the loop finishes what it started
// rather than accumulating half-done work. Otherwise the highest-priority story
// marked ready whose dependencies are all done, with the id breaking ties so
// that the same backlog always yields the same choice. A to-do story is never
// picked: the person has not said its criteria are settled, and naming it is
// how they start one anyway.
func (b *Backlog) Next() (Selection, bool) {
	for i := range b.Stories {
		if s := &b.Stories[i]; s.Status == StatusInProgress || s.Status == StatusAwaitingHuman {
			return Selection{Story: s, Resume: true}, true
		}
	}

	runnable := b.startable(StatusReady)
	if len(runnable) == 0 {
		return Selection{}, false
	}
	return Selection{Story: runnable[0]}, true
}

// TodoToStart is the ids of the to-do stories that only their status keeps Next
// from picking: every dependency done. They are in the order Next would offer
// them were they ready, so that a refusal can name the first few.
func (b *Backlog) TodoToStart() []string {
	todo := b.startable(StatusTodo)
	ids := make([]string, 0, len(todo))
	for _, s := range todo {
		ids = append(ids, s.ID)
	}
	return ids
}

// startable is the stories in the given status that have every dependency
// done, by priority and then id.
func (b *Backlog) startable(status Status) []*Story {
	done := map[string]bool{}
	for i := range b.Stories {
		if b.Stories[i].Status == StatusDone {
			done[b.Stories[i].ID] = true
		}
	}

	var out []*Story
	for i := range b.Stories {
		s := &b.Stories[i]
		if s.Status != status || !b.dependenciesMet(s, done) {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := priorityOf(out[i]), priorityOf(out[j])
		if pi != pj {
			return pi < pj
		}
		return compareIDs(out[i].ID, out[j].ID) < 0
	})
	return out
}

// compareIDs orders story ids the way a person reads them: the numbers in them
// as numbers, so A-2 comes before A-10, and the rest as text. Ids that differ
// only in leading zeros fall back to plain text, so no two ids ever tie.
func compareIDs(a, b string) int {
	ca, cb := idChunks(a), idChunks(b)
	for k := 0; k < len(ca) && k < len(cb); k++ {
		x, y := ca[k], cb[k]
		if !isDigit(x[0]) || !isDigit(y[0]) {
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
			continue
		}
		nx, ny := strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
		if c := cmp.Compare(len(nx), len(ny)); c != 0 {
			return c
		}
		if c := strings.Compare(nx, ny); c != 0 {
			return c
		}
	}
	if c := cmp.Compare(len(ca), len(cb)); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// idChunks splits an id into runs of digits and runs of everything else.
func idChunks(id string) []string {
	var out []string
	for start := 0; start < len(id); {
		end := start + 1
		for end < len(id) && isDigit(id[end]) == isDigit(id[start]) {
			end++
		}
		out = append(out, id[start:end])
		start = end
	}
	return out
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// BlockedBy lists the dependencies of s that are not done yet, so that "nothing
// is runnable" can say why rather than just refusing.
func (b *Backlog) BlockedBy(s *Story) []string { return b.Blocked()(s) }

// Blocked is BlockedBy for every story of the backlog in turn: the set of
// what is done is built once, where BlockedBy builds it per story. Asked of
// each of 130 stories for `story list`, that set was the command's largest
// allocation (US-129, AC-9).
func (b *Backlog) Blocked() func(s *Story) []string {
	done := make(map[string]bool, len(b.Stories))
	for i := range b.Stories {
		if b.Stories[i].Status == StatusDone {
			done[b.Stories[i].ID] = true
		}
	}
	return func(s *Story) []string {
		var out []string
		for _, dep := range s.DependsOn {
			if !done[dep] {
				out = append(out, dep)
			}
		}
		return out
	}
}

// Waiting is BlockedBy for a reader: each dependency that is not done, with the
// reason when finishing it is not what would unblock s. A dropped story and an
// id the backlog does not have are never done, and "waiting on A-1" alone left
// a story blocked for good with nothing saying so.
func (b *Backlog) Waiting(s *Story) []string { return b.WaitingFor(b.BlockedBy(s)) }

// WaitingFor is Waiting for blocked, what BlockedBy or Blocked said of a story.
func (b *Backlog) WaitingFor(blocked []string) []string {
	var out []string
	for _, dep := range blocked {
		switch found, ok := b.Find(dep); {
		case !ok:
			out = append(out, dep+" (not in the backlog)")
		case found.Status == StatusDropped:
			out = append(out, dep+" (dropped)")
		default:
			out = append(out, dep)
		}
	}
	return out
}

// NeverDone reports whether a dependency of s is one that will never be done:
// dropped, or not in the backlog at all.
func (b *Backlog) NeverDone(s *Story) bool {
	for _, dep := range s.DependsOn {
		if found, ok := b.Find(dep); !ok || found.Status == StatusDropped {
			return true
		}
	}
	return false
}

func (b *Backlog) dependenciesMet(s *Story, done map[string]bool) bool {
	for _, dep := range s.DependsOn {
		if !done[dep] {
			return false
		}
	}
	return true
}

// priorityOf treats an unset priority as the lowest, so that a story nobody
// prioritised never jumps the queue.
//
// Priority is a pointer because the backlog schema gives 0 a meaning of its own
// -- fix-forward, ahead of everything -- so "absent" and "most urgent" must not
// collapse into the same value. They are the two ends of the queue.
func priorityOf(s *Story) int {
	if s.Priority == nil {
		return 999
	}
	return *s.Priority
}

// Gate is one of the checkpoints a story passes through. The names are the keys
// used in the gate record on disk, and they are API.
type Gate string

// The gates, in the order a story meets them. Gate 0 is preflight and keeps no
// record: it is about the repository, not the story.
const (
	GateDoR            Gate = "dor"             // 1. the story is ready to start
	GateAnalysis       Gate = "analysis"        // 2. analysis and threat assessment
	GateTestsFrozen    Gate = "tests_frozen"    // 3. acceptance tests, then hash-locked
	GatePlan           Gate = "plan"            // 4. the plan
	GateDesignReview   Gate = "design_review"   // 4. the plan, reviewed
	GateImplementation Gate = "implementation"  // 5. the code
	GateVerification   Gate = "verification"    // 6. independent verification
	GateVerifierReview Gate = "verifier_review" // 7. the verifier's findings, reviewed
	GateCodeReview     Gate = "code_review"     // 7. the diff, reviewed
	GateCommit         Gate = "commit"          // 8. committed to trunk
	GateRetro          Gate = "retro"           // 9. retro and close
)

// Gates lists every gate in order.
var Gates = []Gate{
	GateDoR, GateAnalysis, GateTestsFrozen, GatePlan, GateDesignReview,
	GateImplementation, GateVerification, GateVerifierReview, GateCodeReview,
	GateCommit, GateRetro,
}

// Valid reports whether g is a gate this version knows.
func (g Gate) Valid() bool { return slices.Contains(Gates, g) }

// GateNames returns every gate name, for a message that has to list them.
func GateNames() string {
	names := make([]string, 0, len(Gates))
	for _, g := range Gates {
		names = append(names, string(g))
	}
	return strings.Join(names, ", ")
}

// Artifact is a document a gate produces and later gates read.
//
// The loop writes these through the sdlc command rather than letting an agent
// write the file directly. That is not a preference: Claude Code refuses a
// subagent's Write when the filename reads like a report -- "ANALYSIS.md" is
// refused, "THREATS.md" is not -- so an agent writing its own artifacts works
// for one of them and silently fails for the other. Going through the tool is
// also what the loop already does with every other piece of its state.
type Artifact struct {
	Name string // what a person types: "analysis"
	File string // the file it becomes, inside the story's directory
	Gate Gate   // the gate that produces it
	Role string // the agent whose gate it is
}

// RecordFile is the gate record's name inside a story's directory. It is what
// the loop remembers: what happened at each gate, when, and why. It is named
// here rather than in the store because the rules that protect it need it too.
const RecordFile = "gate-record.json"

// TraceFile is the story's measurements beside its gate record: one line per
// thing the loop costs, appended by the hook and the commit gate and read back
// by "sdlc trace". The rules that keep it from being written by anything else
// need its name, which is why it sits here beside RecordFile.
const TraceFile = "trace.jsonl"

// The files the store keeps in the loop's state directory, by name. They are
// named here rather than in the store for the same reason: the rules that
// protect them need them before they exist. Held only as the disk listed the
// directory, a write after a `cd` the hook cannot place could make a state
// file that was not there yet (US-035, red team, design review round 3).
const (
	ActiveFile       = "active"
	SessionFile      = "session"
	FreezeFile       = "tests.lock"
	StopBlocksFile   = "stop-blocks.json"
	AcknowledgedFile = "acknowledged"
	// TraceMarkFile is where the hook keeps how far it has read each
	// transcript, so that a turn's counts start where the last turn's ended.
	TraceMarkFile = "trace-read.json"
)

// StateFiles are the files the store keeps in the loop's state directory, by
// name, in a slice of the caller's own.
func StateFiles() []string {
	return []string{ActiveFile, SessionFile, FreezeFile, StopBlocksFile, AcknowledgedFile, TraceMarkFile}
}

// InstructionFiles are the files Claude Code, and the agent tools that read
// AGENTS.md, load as instructions. Both rule packages hold them at any depth
// in the project, and the instructions-above-the-project rule holds them in
// every directory above it.
var InstructionFiles = []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md"}

// InstructionPaths adds the two directories those tools load settings and
// skills from, which the rules hold at any depth as well.
var InstructionPaths = append([]string{".claude", ".agents"}, InstructionFiles...)

// Artifacts is every document the loop knows how to store.
var Artifacts = []Artifact{
	{Name: "analysis", File: "ANALYSIS.md", Gate: GateAnalysis, Role: roleResearcher},
	{Name: "threats", File: "THREATS.md", Gate: GateAnalysis, Role: roleResearcher},
	{Name: "test_plan", File: "TEST-PLAN.md", Gate: GateTestsFrozen, Role: roleSDET},
	{Name: "plan", File: "PLAN.md", Gate: GatePlan, Role: roleImplementer},
	{Name: "verification", File: "VERIFICATION.md", Gate: GateVerification, Role: roleVerifier},
	{Name: "retro", File: "RETRO.md", Gate: GateRetro, Role: roleBookkeeper},
}

// ArtifactsFor lists the documents a gate is expected to produce.
func ArtifactsFor(g Gate) []Artifact {
	var out []Artifact
	for _, a := range Artifacts {
		if a.Gate == g {
			out = append(out, a)
		}
	}
	return out
}

// FindArtifact looks one up by the name a person types.
func FindArtifact(name string) (Artifact, bool) {
	for _, a := range Artifacts {
		if a.Name == strings.ToLower(strings.TrimSpace(name)) {
			return a, true
		}
	}
	return Artifact{}, false
}

// ArtifactByFile looks one up by its file name, for a rule that has a path.
func ArtifactByFile(file string) (Artifact, bool) {
	for _, a := range Artifacts {
		if pathrules.SameName(a.File, file) {
			return a, true
		}
	}
	return Artifact{}, false
}

// ArtifactNames lists what can be written, for a message that has to say.
func ArtifactNames() string {
	names := make([]string, 0, len(Artifacts))
	for _, a := range Artifacts {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

// LockSchema versions the freeze file, so that a future change to its shape can
// be recognised rather than guessed at.
const LockSchema = "sdlc/tests-lock/1"

// Lock is the freeze: the acceptance tests as they stood when the test gate
// passed, recorded by content.
//
// This is the hinge the whole loop turns on. An agent that can edit its own
// acceptance tests will eventually edit them -- not maliciously, just by taking
// the shortest path to green -- and every gate after that is theatre. Hashing
// the files is what makes a later change visible instead of arguable.
type Lock struct {
	Schema string            `json:"schema"`
	Story  string            `json:"story"`
	At     string            `json:"at"`
	Files  map[string]string `json:"files"` // repository-relative path -> sha256
	// Blobs is the git object holding each frozen file's bytes as they were
	// frozen (US-128 AC-3), so the frozen copy can be rebuilt after the
	// story's commits are rebased. A lock written before them has none, and is
	// judged by the rule that held then.
	Blobs map[string]string `json:"blobs,omitempty"`
	// Criteria is the story's CriteriaDigest when it was frozen (US-132
	// AC-2(a)). Only the freeze takes it, and a correction is refused once the
	// criteria no longer match it; a lock written before it has none, which a
	// correction refuses too.
	Criteria string `json:"criteria,omitempty"`
}

// NewLock records a freeze.
func NewLock(story string, files map[string]string, at time.Time) *Lock {
	return &Lock{Schema: LockSchema, Story: story, At: Timestamp(at), Files: files}
}

// Holds reports whether this repository-relative path is part of the freeze.
// The nil lock holds nothing, which is what "no freeze yet" means.
func (l *Lock) Holds(path string) bool {
	if l == nil {
		return false
	}
	if _, ok := l.Files[path]; ok {
		return true
	}
	// macOS and Windows are case-insensitive, so `Internal/Invoice_Test.go` is
	// the frozen `internal/invoice_test.go` under another spelling. Matching
	// only exactly meant the freeze -- the hinge the whole loop turns on --
	// came off for anyone who capitalised a letter.
	for frozen := range l.Files {
		if pathrules.SameName(frozen, path) {
			return true
		}
	}
	return false
}

// Paths lists the frozen files in a stable order, for a message that has to
// name them.
func (l *Lock) Paths() []string {
	if l == nil {
		return nil
	}
	out := make([]string, 0, len(l.Files))
	for p := range l.Files {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// Before reports the gates a story meets before this one. An earlier gate that
// has not passed means this one is being recorded out of order, which is how a
// loop stops being a loop.
func (g Gate) Before() []Gate {
	i := slices.Index(Gates, g)
	if i < 0 {
		return nil
	}
	return Gates[:i]
}

// ---------------------------------------------------------------- reviews

// Verdict is what a reviewer concluded.
type Verdict string

// The verdicts a reviewer can reach. A blocking reviewer's approve is what lets
// a gate pass; a note is a finding worth recording that does not stand in the
// way.
const (
	VerdictApprove Verdict = "approve"
	VerdictBlock   Verdict = "block"
	VerdictNote    Verdict = "note"
)

// Verdicts lists every valid verdict.
var Verdicts = []Verdict{VerdictApprove, VerdictBlock, VerdictNote}

// Valid reports whether v is a verdict the loop knows.
func (v Verdict) Valid() bool { return slices.Contains(Verdicts, v) }

// VerdictNames lists them, for a message that has to say.
func VerdictNames() string {
	names := make([]string, 0, len(Verdicts))
	for _, v := range Verdicts {
		names = append(names, string(v))
	}
	return strings.Join(names, ", ")
}

// Reviewer is one role that reads one gate's work.
//
// Blocking and advisory are both real. An advisory reviewer cannot stop a gate,
// but it still has to report: the point of it is that its findings are on the
// record, and a reviewer that can be skipped by not running it is not a
// reviewer at all.
type Reviewer struct {
	Role                  string
	Gate                  Gate
	Blocking              bool // always blocks
	WhenSecuritySensitive bool // blocks only when the story touches a trust boundary
	// WhenDoRAdvocate is a review the gate expects only when the project asks
	// for it, through human_gates.dor_advocate_check.
	WhenDoRAdvocate bool
	// BlocksOnBreach is an advisory reviewer whose block still stops the gate.
	// It never has to approve, and it blocks only on something the contract
	// states: perf, on a performance budget the change breaks.
	BlocksOnBreach bool
}

// ReviewPolicy is what decides, beyond the roster, whether a reviewer is
// expected and whether it blocks: the story's security sensitivity, and what
// the project chose.
type ReviewPolicy struct {
	SecuritySensitive bool
	DoRAdvocate       bool // human_gates.dor_advocate_check
	// CanBlock is team.agents.<agent>.can_block, keyed by the base role, for
	// each agent the project set it on; an agent not in it keeps the roster's
	// power. So an instance reviews with its role's power.
	CanBlock map[string]bool
}

// canBlock is the project's can_block for this reviewer, and whether it set one.
func (r Reviewer) canBlock(p ReviewPolicy) (can, set bool) {
	can, set = p.CanBlock[BaseRole(r.Role)]
	return can, set
}

// Expected reports whether the gate waits for this reviewer in this project.
func (r Reviewer) Expected(p ReviewPolicy) bool {
	return !r.WhenDoRAdvocate || p.DoRAdvocate
}

// Blocks reports whether this reviewer can refuse the gate for this story:
// whether the gate waits for its approval. can_block false makes any reviewer
// advisory; true gives a reviewer no more than the roster says, so security
// still blocks only a story that is sensitive.
func (r Reviewer) Blocks(p ReviewPolicy) bool {
	if can, set := r.canBlock(p); set && !can {
		return false
	}
	return r.Blocking || (r.WhenSecuritySensitive && p.SecuritySensitive)
}

// OnBreach reports whether a block from this reviewer stops the gate though the
// gate never waits for its approval: perf's, and an advisory reviewer's that
// the project set can_block true on, which reads as perf's does.
func (r Reviewer) OnBreach(p ReviewPolicy) bool {
	can, set := r.canBlock(p)
	if set && !can {
		return false
	}
	return r.BlocksOnBreach || set && !r.Blocking && !r.WhenSecuritySensitive
}

// Stops reports whether this verdict from this reviewer refuses the gate.
func (r Reviewer) Stops(p ReviewPolicy, v Verdict) bool {
	return v == VerdictBlock && (r.Blocks(p) || r.OnBreach(p))
}

// FindReviewerAnywhere is the agent's row of the roster, at whichever gate it
// first reviews, and whether it reviews at all.
func FindReviewerAnywhere(agent string) (Reviewer, bool) {
	for _, r := range Reviewers {
		if r.Role == agent {
			return r, true
		}
	}
	return Reviewer{}, false
}

// BlocksByDefault is the power the roster gives the reviewer, as can_block
// reads it: true for one whose block can stop a gate, a sensitive story's
// security and perf on a budget included.
func (r Reviewer) BlocksByDefault() bool {
	return r.Blocking || r.WhenSecuritySensitive || r.BlocksOnBreach
}

// CanStop reports whether a block from this reviewer can stop a gate in some
// story under this policy: max_rounds counts only such blocks. Security's
// depends on the story, so it can.
func (r Reviewer) CanStop(p ReviewPolicy) bool {
	if can, set := r.canBlock(p); set && !can {
		return false
	}
	return r.Blocks(p) || r.OnBreach(p) || r.WhenSecuritySensitive
}

// SaidWhenAdvisory reports whether every gate's output says so where the
// project sets can_block false on the agent: security, the verifier and the
// code reviewer, whose blocks a person would otherwise count on. It is a row
// and not a branch at each caller, so that another such agent is a case here.
func SaidWhenAdvisory(agent string) bool {
	switch agent {
	case roleSecurity, roleVerifier, roleCodeReviewer:
		return true
	}
	return false
}

// The agent names that the roster, the agent list and the staffing rules each
// spell.
const (
	roleHumanAdvocate = "human-advocate"
	roleCodeReviewer  = "code-reviewer"
	roleResearcher    = "researcher"
	roleSDET          = "sdet"
	roleImplementer   = "implementer"
	roleVerifier      = "verifier"
	roleBookkeeper    = "bookkeeper"
	roleSecurity      = "security"
	rolePerf          = "perf"
	roleTestReviewer  = "test-reviewer"
)

// Reviewers is every review the loop expects, by gate.
var Reviewers = []Reviewer{
	{Role: roleHumanAdvocate, Gate: GateDoR, WhenDoRAdvocate: true},

	{Role: roleTestReviewer, Gate: GateTestsFrozen, Blocking: true},

	{Role: "architect", Gate: GateDesignReview, Blocking: true},
	{Role: "red-team", Gate: GateDesignReview},
	{Role: roleSecurity, Gate: GateDesignReview, WhenSecuritySensitive: true},
	{Role: rolePerf, Gate: GateDesignReview, BlocksOnBreach: true},
	{Role: roleHumanAdvocate, Gate: GateDesignReview},

	{Role: roleVerifier, Gate: GateVerifierReview, Blocking: true},

	{Role: roleCodeReviewer, Gate: GateCodeReview, Blocking: true},
	{Role: roleSecurity, Gate: GateCodeReview, WhenSecuritySensitive: true},
	{Role: rolePerf, Gate: GateCodeReview, BlocksOnBreach: true},
	{Role: roleHumanAdvocate, Gate: GateCodeReview},
}

// IsReviewRole reports whether a role is one of the reviewers. Taken from the
// roster above, so a reviewer added there is governed without anyone having to
// remember a second list.
func IsReviewRole(role string) bool {
	for _, r := range Reviewers {
		if r.Role == role {
			return true
		}
	}
	return false
}

// ReviewersFor lists the reviews one gate expects.
func ReviewersFor(g Gate) []Reviewer {
	var out []Reviewer
	for _, r := range Reviewers {
		if r.Gate == g {
			out = append(out, r)
		}
	}
	return out
}

// FindReviewer looks one up by the gate and the role a person types. An
// instance's name, such as security-2, answers with its role's row carrying the
// instance's name in Role, so it blocks and is expected as its role is. Both
// `sdlc review add` and the shell rule that keeps a review its reviewer's own
// read names through here: a name one of them learnt alone would let a session
// record another reviewer's review with nothing refusing it.
func FindReviewer(g Gate, role string) (Reviewer, bool) {
	role = strings.ToLower(strings.TrimSpace(role))
	base := BaseRole(role)
	for _, r := range Reviewers {
		if r.Gate == g && r.Role == base {
			r.Role = role
			return r, true
		}
	}
	return Reviewer{}, false
}

// maxInstance bounds the number InstanceOf reads, far above any instances
// setting, so that a long run of digits is no name rather than an overflow.
const maxInstance = 1 << 20

// InstanceOf reads a reviewer instance's name: a roster role, a hyphen, and a
// whole number from 2 up in ASCII digits with no leading zero. The role itself
// is the first instance, so role-1 is no name, and neither is an instance of
// an agent that does not review, such as researcher-2. It is the closed
// reading: a looser one, read differently by the hook and by sdlc, would let a
// name through one of them.
func InstanceOf(name string) (role string, n int, ok bool) {
	i := strings.LastIndexByte(name, '-')
	if i <= 0 || i == len(name)-1 {
		return "", 0, false
	}
	digits := name[i+1:]
	if digits[0] == '0' {
		return "", 0, false
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return "", 0, false
		}
		n = n*10 + int(c-'0')
		if n > maxInstance {
			return "", 0, false
		}
	}
	role = name[:i]
	if n < 2 || !IsReviewRole(role) {
		return "", 0, false
	}
	return role, n, true
}

// BaseRole is the role a name stands for: an arbiter's or an instance's role,
// or the name itself.
func BaseRole(name string) string {
	if reviewer, ok := ArbiterOf(name); ok {
		name = reviewer
	}
	if role, _, ok := InstanceOf(name); ok {
		return role
	}
	return name
}

// ArbiterSuffix ends the name of an arbiter: a fresh instance of a reviewer's
// role that rules on the open findings once the reviewer has blocked its limit
// (US-131 AC-6), recorded under a name of its own so that its rounds and its
// review are told from the reviewer's.
const ArbiterSuffix = "-arbiter"

// ArbiterName is the name of a reviewer's arbiter.
func ArbiterName(reviewer string) string { return reviewer + ArbiterSuffix }

// ArbiterOf reads an arbiter's name: a roster review role or an instance
// InstanceOf reads, then ArbiterSuffix. It is the closed reading InstanceOf
// is, so an arbiter of an arbiter, of an agent that reviews nothing, or of a
// seat spelt otherwise is no name: the hook and sdlc read names through here,
// and a looser reading in one of them would let a review through it.
func ArbiterOf(name string) (reviewer string, ok bool) {
	reviewer, ok = strings.CutSuffix(name, ArbiterSuffix)
	if !ok {
		return "", false
	}
	if IsReviewRole(reviewer) {
		return reviewer, true
	}
	if _, _, ok := InstanceOf(reviewer); ok {
		return reviewer, true
	}
	return "", false
}

// ReviewerNames lists the roles one gate expects, for a message that has to say.
func ReviewerNames(g Gate) string {
	rs := ReviewersFor(g)
	names := make([]string, 0, len(rs))
	for _, r := range rs {
		names = append(names, r.Role)
	}
	if len(names) == 0 {
		return "no reviewers"
	}
	return strings.Join(names, ", ")
}

// Review is one reviewer's conclusion about one gate.
//
// Subject is what was reviewed, by content -- the plan's hash at the design
// gate, the tree's hash at the code gate. An approval of a plan that has since
// changed is not an approval, and without recording what was in front of the
// reviewer there is no way to tell the two apart.
type Review struct {
	At      string  `json:"at"`
	Gate    Gate    `json:"gate"`
	Role    string  `json:"role"`
	Verdict Verdict `json:"verdict"`
	Round   int     `json:"round"`
	Subject string  `json:"subject,omitempty"`
	File    string  `json:"file,omitempty"`
	Note    string  `json:"note,omitempty"`
	// Important and Nits are the reviewer's own counts: nil where none was given,
	// which an old review has too, and not the same as 0.
	Important *int `json:"important,omitempty"`
	Nits      *int `json:"nits,omitempty"`
	// Findings are what the review lists, each numbered F-n by AddReview.
	Findings []Finding `json:"findings,omitempty"`
	// Base is where HEAD met trunk when a review of the work was recorded,
	// with Subject the tree it read: together, the change it reviewed, which a
	// later rebase is measured against (US-128 AC-4). Empty on a review of
	// anything else, and on one an older sdlc recorded.
	Base string `json:"base,omitempty"`
}

// GateStatus is the outcome recorded for a gate.
type GateStatus string

// The outcomes a gate can record.
const (
	GatePass    GateStatus = "pass"
	GateFail    GateStatus = "fail"
	GatePending GateStatus = "pending"
)

// GateStatuses lists every valid outcome.
var GateStatuses = []GateStatus{GatePass, GateFail, GatePending}

// Valid reports whether s is an outcome the loop knows.
func (s GateStatus) Valid() bool { return slices.Contains(GateStatuses, s) }

// GateResult is what happened at one gate, and when.
type GateResult struct {
	Status   GateStatus `json:"status"`
	At       string     `json:"at"`
	Note     string     `json:"note,omitempty"`
	TreeHash string     `json:"tree_hash,omitempty"`
	// Commands is what sdlc ran at the implementation gate's pass, on the tree
	// TreeHash names. It belongs to that pass alone: every recording of the
	// gate clears it, so a result never stands for a fail recorded after it.
	Commands []CommandRun `json:"commands,omitempty"`
}

// CommandRun is one configured command sdlc ran, and how it ended. Digest is
// over the command and its threshold, never their text, because a command can
// hold a token and the record is committed.
type CommandRun struct {
	Name       string `json:"name"`
	Exit       int    `json:"exit"`
	DurationMS int64  `json:"duration_ms"`
	Digest     string `json:"digest,omitempty"`
}

// FreezeRun is the narrow run the first freeze made of the new tests, and the
// tree it ran on.
type FreezeRun struct {
	CommandRun
	TreeHash string `json:"tree_hash,omitempty"`
}

// CommandSetRun is the command set the landing ran, and the tree it ran on.
type CommandSetRun struct {
	TreeHash string       `json:"tree_hash,omitempty"`
	Commands []CommandRun `json:"commands,omitempty"`
}

// Event is one thing that happened during the iteration, in order. The record
// is append-only: it is the story's history, not its current state.
type Event struct {
	At      string `json:"at"`
	Type    string `json:"type"`
	Message string `json:"message"`
	// AgentType and AgentID name the subagent of an agent_start or agent_end
	// event. They are left out when empty, so every other event is written
	// byte for byte as it was before they existed.
	AgentType string `json:"agent_type,omitempty"`
	AgentID   string `json:"agent_id,omitempty"`
	// Reason is what an agent_failure event's session said went wrong. It is
	// kept out of Message, which SinceDecision counts by equality, since a
	// reason written by a model would make each failure a message of its own.
	Reason string `json:"reason,omitempty"`
	// Choice is what a decision event decided, kept out of Message for the
	// same reason. Read it through Decision, which also reads a decision an
	// older sdlc saved without it.
	Choice *Choice `json:"choice,omitempty"`
}

// EventDecision is an implementation decision the loop made and recorded with
// `sdlc decide` (US-131 AC-3). It is not a person's answer: nothing that counts
// from one, SinceDecision, DecisionFor or WaitsForApproval, reads it.
const EventDecision = "decision"

// AfterLastGate is the gate a decision is recorded at once every gate has
// passed. It is no gate of the nine, and is left untyped so that a switch over
// the nine gates need not name it.
const AfterLastGate = "done"

// DecisionsFile is a story's decisions, written from its record's decision
// events by `sdlc decide` alone. It is not one of Artifacts, which `sdlc
// artifact write` takes, so that nothing but the record is its source.
const DecisionsFile = "DECISIONS.md"

// MaxDecisionBytes and MaxDecisionOptions bound a decision, since every hook
// call reads the record that holds it (US-131 T-6).
const (
	MaxDecisionBytes   = 1000
	MaxDecisionOptions = 10
)

// Choice is one decision: the question, the options weighed, the one chosen and
// why, the agent whose recommendation or ruling was applied, and the gate the
// story was at.
type Choice struct {
	Gate     Gate     `json:"gate"`
	By       string   `json:"by"`
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Chosen   string   `json:"chosen"`
	Reason   string   `json:"reason"`
}

// DecisionMessage is a decision event's Message.
func DecisionMessage(c Choice) string {
	return string(c.Gate) + " " + c.By + ": " + c.Question
}

// Decision is what a decision event decided. An sdlc older than the decision
// event keeps an event's type and message when it saves a record and drops the
// field it does not know, so where Choice is gone the message is the question,
// and the gate its first word where that is one this version knows.
func (e Event) Decision() Choice {
	if e.Choice != nil {
		return *e.Choice
	}
	c := Choice{Question: e.Message}
	if word, _, ok := strings.Cut(e.Message, " "); ok {
		if g := Gate(word); g.Valid() || g == AfterLastGate {
			c.Gate = g
		}
	}
	return c
}

// Escalation is a point where the loop stopped and asked a person.
type Escalation struct {
	At       string `json:"at"`
	Type     string `json:"type"`
	Message  string `json:"message"`
	TreeHash string `json:"tree_hash,omitempty"`
	Resolved bool   `json:"resolved,omitempty"`
	Story    string `json:"story,omitempty"`
}

// Approval is a person's answer to an escalation, bound to the tree it was
// given for -- an approval of code that has since changed is not an approval.
type Approval struct {
	At       string `json:"at"`
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
	Type     string `json:"type,omitempty"`
	TreeHash string `json:"tree_hash,omitempty"`
	// Commit is the tip of the story's branch when the answer was given, in
	// full, for an answer given in the story's own worktree once the commit
	// gate has passed. The tree says which files a person approved and nothing
	// of the commits that hold them: a message or an author amended after the
	// gate left the tree as it was, and landed on the approval it had. Empty
	// on the answer given before the story was first committed, when there is
	// no commit of the story to name, and on one an older sdlc recorded.
	Commit string `json:"commit,omitempty"`
	// Base is where HEAD met trunk when the answer was given: with TreeHash,
	// the change a person answered, which a later rebase is measured against
	// (US-128 AC-12). Empty on an answer an older sdlc recorded.
	Base string `json:"base,omitempty"`
}

// The kinds of hand-over the team adds. An approval of either is a person
// saying the loop may go on past a failing agent or a gate done by hand, not
// that the work may be committed.
const (
	KindAgentFailed = "agent_failed"
	KindWorkByHand  = "work_by_hand"
)

// KindReviewNotConverging is the hand-over at an arbiter's limit, or at a
// disabled role's reviewer's. A person's answer to one that a block of a role,
// or of its arbiter, raised at a gate is what ends that arbiter's standing
// there (StandingReview).
const KindReviewNotConverging = "review_not_converging"

// AnswersCommit reports whether this answer is a person's decision on the work
// itself, the answer the pre-commit pause waits for. Only an approval of the
// two kinds above is not: a session can raise either routinely, and a person
// approving a failing agent's hand-over has not read the work. A rejection
// sends the work back whatever the kind, which is the safe direction.
func (a Approval) AnswersCommit() bool {
	return a.Decision != DecisionApproved || a.Type != KindAgentFailed && a.Type != KindWorkByHand
}

// ApprovalEvent is how an answer is written into the record's history, so
// that what sdlc approve writes and what a reader of the history compares
// against cannot drift apart.
func ApprovalEvent(decision, kind string) string {
	return decision + " (" + kind + ")"
}

// EventAgentFailure is an agent's run that failed, reported by the session.
// Its message is exactly "<gate> <agent>", so SinceDecision counts one agent's
// failures at one gate.
const EventAgentFailure = "agent_failure"

// AgentFailureEvent is the message of an agent_failure event.
func AgentFailureEvent(g Gate, agent string) string { return string(g) + " " + agent }

// Record is everything known about one story's iteration.
type Record struct {
	Story   string `json:"story"`
	Created string `json:"created"`
	// Base is the commit HEAD was on when the iteration started. The story's
	// work is committed at the commit gate, so a HEAD that moves before then is
	// work that reached trunk past the gates.
	Base string `json:"base,omitempty"`
	// Maturity is the maturity the story is worked at, set once when its
	// record is begun and never from the backlog after that, so that no edit
	// lowers the bar a started story is held to (US-070 AC-2). Read it with
	// MaturityLevel. A string, not a Maturity, so a value outside the three
	// still decodes, and reads as production.
	Maturity string `json:"maturity,omitempty"`
	// FrozenTestRows is how many of the files the first freeze held were new
	// or changed since the story's base; nil where git could not say.
	FrozenTestRows *int `json:"frozen_test_rows,omitempty"`
	// CommitBase and Commit bound the story's commits: they are the ones after
	// CommitBase, up to and including Commit. Where the hook watched the
	// session commit, the range holds only commits it watched the session land,
	// and when no single range holds only those the commit gate records none and
	// says so with RangeUnknown. Where it watched nothing, the range is the
	// whole window from the code review to HEAD, as before the loop watched,
	// and can hold commits somebody else made in it.
	//
	// CommitBase starts as HEAD when code_review first passed. The hook refuses
	// the story's commits until then, so it is trunk before any of them. Where
	// the commit gate records a watched range, it moves CommitBase to that
	// range's start, the parent of the oldest commit the loop watched, so after
	// that pass it no longer says where code review started. A story in its own
	// worktree that sits on a later trunk commit than its cut starts at that
	// commit instead. Otherwise it stays through rework, and on a finished story
	// reopened later, whose range then spans everything that landed on trunk in
	// between. It is empty when that
	// first pass had no commit to name, or was recorded by an sdlc that did not
	// keep it. It is not Base, which follows HEAD once code review has passed.
	CommitBase string `json:"commit_base,omitempty"`
	// Commit is the end of the range the commit gate last recorded: the newest
	// commit the loop watched the session land, or, where it watched nothing,
	// HEAD when the gate passed. It is usually the story's last commit, but it
	// need not be the only one, nor one that changed code, and HEAD can be past
	// it (HeadPastCommit). It is empty when the gate recorded no range
	// (RangeUnknown), and it goes when the commit gate stops standing passed, so
	// a record never names an end the story has since gone back on.
	Commit string `json:"commit,omitempty"`
	// RangeUnknown is the commit gate saying, deliberately, that it recorded
	// no range: the loop watched the story's commits and no single range holds
	// only them. Without it a record with no Commit reads as one nobody wrote,
	// and `sdlc log` guesses the story's commits from their messages -- the
	// answer this record has ruled out.
	RangeUnknown bool `json:"range_unknown,omitempty"`
	// HeadPastCommit is HEAD at the commit gate's pass, kept only where it was
	// past Commit: the range stops short of it, and nothing that landed after
	// Commit was watched. Without it, a range read after the story is done looks
	// the same whether HEAD was its end or had moved on, and the observations
	// that could tell the two apart are gone once the story is stopped.
	HeadPastCommit string `json:"head_past_commit,omitempty"`
	// Cut is the commit a story's own branch was cut from, where the story
	// began in a worktree of its own. It stays however the story is reworked.
	Cut string `json:"cut,omitempty"`
	// Forks is the story's list of its own commits, for a story in a worktree
	// of its own: a list of Fork, written while those commits can still be told
	// from trunk's. Trunk's branch pointed at one of them made every test file
	// at or under it read as trunk's, and nothing in the commits themselves
	// says whose they were. It is kept as it was read, and whoever judges by it
	// decodes it: as a typed list, a value of another kind made the whole
	// record unreadable, and the hook refuses every commit while it is. It is
	// not among what forgetCommit drops, so a gate reopened does not forget
	// whose the commits are.
	Forks json.RawMessage `json:"forks,omitempty"`
	// CodemapCommit is the commit that put the story's sections of the root
	// CODEMAP.md on trunk, after the story's own commits and outside their
	// range: `sdlc stop` made it once the story had landed, or a person's
	// `sdlc remap` did later. It is empty where the story stored no sections,
	// where they are still kept, and where a person dropped them.
	CodemapCommit string `json:"codemap_commit,omitempty"`
	// Change is the fingerprint of the change the reviewers saw, taken at the
	// commit gate from ChangeBase to HEAD, for a story in its own worktree. A
	// landing lands that change, or one reviewed again. Both go when the
	// commit gate stops standing passed.
	Change     string `json:"change,omitempty"`
	ChangeBase string `json:"change_base,omitempty"`
	// Landing is the mark a landing leaves between moving trunk and writing
	// this record, so that a landing cut short there is finished by the next
	// one with its whole range.
	Landing *Mark `json:"landing,omitempty"`
	// Replay is the mark sdlc stop leaves when it has itself put the story's
	// commits onto a trunk that moved and found the result to be the reviewed
	// change. It is the tool's: a tip it does not name was rebased by somebody
	// else, and is held to the measure every rebase is held to.
	Replay *Replay `json:"replay,omitempty"`
	// TrunkTests is the trunk commit the story's test files were last compared
	// with, and the ones accepted as trunk's own there: a story is not held to
	// a test file that only trunk changed since the story was cut. It says what
	// the last gate that checked the freeze and passed accepted, from that gate
	// on: a gate that judges again replaces it, with nothing where it accepted
	// none, and it goes when the commit gate is reopened and when a person lifts
	// the freeze. No decision reads it: the freeze is judged from git and the
	// disk each time, and a field a refusal depended on would be one a stale
	// value could open.
	TrunkTests  *TrunkTests         `json:"trunk_tests,omitempty"`
	Gates       map[Gate]GateResult `json:"gates"`
	Events      []Event             `json:"events"`
	Escalations []Escalation        `json:"escalations"`
	Approvals   []Approval          `json:"approvals"`
	Reviews     []Review            `json:"reviews,omitempty"`
	Security    *bool               `json:"security_sensitive,omitempty"`
	// RealRun is Gate 2's answer to whether a person must run the landed story
	// for real, and the run once a person records it (US-137). Nil is nothing
	// recorded; read it through RealRunNow, which also reads the answer of a
	// record an older sdlc saved without the field.
	RealRun *RealRun       `json:"real_run,omitempty"`
	Flags   map[string]any `json:"flags,omitempty"`
	Metrics map[string]any `json:"metrics,omitempty"`
	Spend   []Spend        `json:"spend,omitempty"`
	// Staffing is which agents the story needs and what each is asked for, in
	// a project that turns the staffing on. Nil is none recorded, and then every
	// agent is needed.
	Staffing *Staffing `json:"staffing,omitempty"`
	// FreezeRun is the narrow run of the last first freeze that ran one, and
	// LandingRun the command set the landing ran, nil where it ran none. The
	// landing writes LandingRun as each of its commands passes, so that a stop
	// cut short leaves the passes for the next one to skip, and takes it off
	// again where a command fails; once the story lands, it is every command
	// the landing stood on, the ones skipped as well as the ones run.
	FreezeRun  *FreezeRun     `json:"freeze_run,omitempty"`
	LandingRun *CommandSetRun `json:"landing_run,omitempty"`
	// LiftedFreeze is each file of the freeze a person last lifted, to its
	// hash, from which the next freeze's narrow run takes only the test files
	// added or changed since (US-178 AC-1). The next freeze clears it, and so
	// does a story begun afresh, whose tests an earlier attempt's freeze says
	// nothing of. An sdlc older than it drops it when it saves the record, and
	// a freeze that was lost had nothing to keep: where it is absent the run
	// takes every test file touched since the cut, which sees more, never less.
	LiftedFreeze map[string]string `json:"lifted_freeze,omitempty"`
}

// Staffing is the project manager's answer, for one story, to which agents it
// needs and what model and effort each is asked for. It records what was asked
// for: nothing observes what a delegation is given.
type Staffing struct {
	// At is when `sdlc staffing set` recorded it. Empty, there are only a
	// person's assignments, made before any staffing was, and none is recorded.
	At     string    `json:"at,omitempty"`
	Agents []Staffed `json:"agents,omitempty"`
	// Assigned is what a person pinned with `sdlc staffing assign`.
	Assigned   []Assigned  `json:"assigned,omitempty"`
	Amendments []Amendment `json:"amendments,omitempty"`
	// BroughtBack is each reviewer the staffing leaves out that a changed path
	// brought back, and that path, when code_review or commit last passed. The
	// hook reads it, because the hook makes no git call.
	BroughtBack map[string]string `json:"brought_back,omitempty"`
}

// Staffed is one agent's row of a staffing.
type Staffed struct {
	Agent       string `json:"agent"`
	Needed      bool   `json:"needed"`
	Reason      string `json:"reason,omitempty"`
	AskedModel  string `json:"asked_model,omitempty"`
	AskedEffort string `json:"asked_effort,omitempty"`
	AskedReason string `json:"asked_reason,omitempty"`
}

// Assigned is what a person chose for one agent. An attribute left empty is
// not pinned, and stays the project manager's.
type Assigned struct {
	Agent  string `json:"agent"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// Amendment is one change to a staffing after it was recorded.
type Amendment struct {
	At     string `json:"at"`
	Agent  string `json:"agent"`
	Change string `json:"change"`
	Reason string `json:"reason"`
	By     string `json:"by"`
	// Step is the step of the order a project manager's amendment took (check,
	// effort, model, or lower for one that only lowers), worked out from what
	// changed and not read from the reason. It is empty for an agent left out
	// or brought in, for a person's assign, and on an amendment recorded
	// before the order (US-141 D-1, D-3, D-10).
	Step string `json:"step,omitempty"`
	// HadModel and HadEffort are what an agent left out by an amendment was
	// asked for, which bringing it back is judged against (US-141 D-5). They
	// are the tool's to write: kept on the row, a staffing document could
	// plant them.
	HadModel  string `json:"had_model,omitempty"`
	HadEffort string `json:"had_effort,omitempty"`
}

// The events a staffing leaves in the record's history. An sdlc from before
// the staffing keeps events it does not know and drops the staffing itself, so
// these are what shows that one was there.
const (
	EventStaffingSet    = "staffing_set"
	EventStaffingAmend  = "staffing_amend"
	EventStaffingAssign = "staffing_assign"
)

// Agents is every agent the plugin ships, by the name a staffing gives it.
var Agents = []string{
	"project-manager", roleResearcher, roleSDET, roleImplementer, roleVerifier, roleBookkeeper,
	"architect", roleSecurity, "red-team", rolePerf, roleHumanAdvocate, roleCodeReviewer,
	roleTestReviewer,
}

// Doers pairs each gate that has work with the agent that does it. The gates
// that are not here are recorded by the session or are a review.
var Doers = []struct {
	Gate  Gate
	Agent string
}{
	{GateAnalysis, roleResearcher},
	{GateTestsFrozen, roleSDET},
	{GatePlan, roleImplementer},
	{GateImplementation, roleImplementer},
	{GateVerification, roleVerifier},
	{GateRetro, roleBookkeeper},
}

// WorkerAt is the agent whose work the gate is, a worker's: the agent of
// Doers, or the verifier or the code reviewer at its own review, the two
// reviews whose gate waits on that one reviewer. With the agent disabled, the
// gate is a person's to do by hand. Doers has no code reviewer, so this is a
// table of its own.
func WorkerAt(g Gate) (string, bool) {
	for _, d := range Doers {
		if d.Gate == g {
			return d.Agent, true
		}
	}
	switch g {
	case GateVerifierReview:
		return roleVerifier, true
	case GateCodeReview:
		return roleCodeReviewer, true
	default:
		return "", false
	}
}

// NeverLeftOut reports whether a staffing may not leave the agent out: every
// agent that is not a reviewer, the verifier, the code reviewer, and security
// on a story that is security-sensitive. An instance takes its role's floor:
// read as a name that is not a reviewer, security-2 was held in on a story
// that is not sensitive and perf-2 could never be left out.
func NeverLeftOut(agent string, sensitive bool) bool {
	agent = BaseRole(agent)
	return !IsReviewRole(agent) || agent == roleVerifier || agent == roleCodeReviewer || agent == roleSecurity && sensitive
}

// LeftOut reports whether the staffing leaves the agent out of the story. It
// applies the floor each time it is asked, for every agent: applied once, when
// the staffing was stored, a record edited by hand or stored before the
// analysis said the story was sensitive kept security out.
func (r *Record) LeftOut(agent string) bool {
	if r.Staffing == nil || NeverLeftOut(agent, r.SecuritySensitive()) {
		return false
	}
	return slices.ContainsFunc(r.Staffing.Agents, func(a Staffed) bool { return a.Agent == agent && !a.Needed })
}

// StoodDown reports whether a reviewer is left out and was not brought back
// when code review last passed, so its stale review holds nothing.
func (r *Record) StoodDown(role string) bool {
	return r.LeftOut(role) && r.Staffing.BroughtBack[role] == ""
}

// Mark is a landing between its two writes: trunk moved from From to To, and
// the record did not yet say so.
type Mark struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Replay names the commits of a replay sdlc stop made itself: To is the tip it
// made, Onto the trunk commit under it, and From the tip before.
type Replay struct {
	From string `json:"from"`
	To   string `json:"to"`
	Onto string `json:"onto"`
}

// Fork is one entry in a story's list of its own commits: From is the trunk
// commit its branch sat on when the entry was noted, and First the lowest
// commit on the branch's own line above that, so that First and everything
// that descends from it was the story's then, whoever made it. An entry with
// no First starts a list and names no commit of the story's.
type Fork struct {
	From  string `json:"from"`
	First string `json:"first,omitempty"`
}

// TrunkTests is what a story accepted as trunk's own among its test files:
// Commit is the trunk commit they were compared with, Files the ones there as
// trunk has them, Gone the frozen ones trunk removed, and Merged the frozen
// ones both sides changed that are, byte for byte, the clean merge of the
// frozen copy and trunk's (US-128 AC-1). The list is a report: every gate
// judges the files again from the objects.
type TrunkTests struct {
	Commit string   `json:"commit"`
	Files  []string `json:"files,omitempty"`
	Gone   []string `json:"gone,omitempty"`
	Merged []string `json:"merged,omitempty"`
}

// Spend is one amount recorded against the story, in US dollars.
//
// A loop that runs on its own spends money on its own, and the only honest
// place to keep that is beside everything else the story did. What it cost is
// part of what happened.
type Spend struct {
	At   string  `json:"at"`
	USD  float64 `json:"usd"`
	Note string  `json:"note,omitempty"`
}

// AddSpend records an amount and returns the running total.
func (r *Record) AddSpend(usd float64, note string, at time.Time) float64 {
	r.Spend = append(r.Spend, Spend{At: Timestamp(at), USD: usd, Note: note})
	return r.SpentUSD()
}

// SpentUSD is what the story has cost so far.
func (r *Record) SpentUSD() float64 {
	var total float64
	for _, s := range r.Spend {
		total += s.USD
	}
	return total
}

// SecuritySensitive reports whether the story touches a trust boundary. It
// decides whether the security reviewer can block, and until Gate 2 has said
// one way or the other the safe answer is yes.
func (r *Record) SecuritySensitive() bool { return r.Security == nil || *r.Security }

// SetSecuritySensitive records Gate 2's decision.
func (r *Record) SetSecuritySensitive(v bool) { r.Security = &v }

// RealRun is whether the story needs a person to run it for real once it has
// landed, and what they recorded when they did.
type RealRun struct {
	Needed bool   `json:"needed"`
	Ran    string `json:"ran,omitempty"`
	RanAt  string `json:"ran_at,omitempty"`
}

// EventRealRun is each answer to RealRun, and each run recorded, as
// "needed", "not-needed" or "ran: <the run on one line>". Every older sdlc
// drops the field when it saves a record and keeps the events, so the answer
// is rebuilt from them where the field is gone: a story that owes a run is not
// taken off the list by a binary that never knew it owed one.
const EventRealRun = "real_run"

// The messages of EventRealRun.
const (
	realRunNeeded    = "needed"
	realRunNotNeeded = "not-needed"
	realRunRan       = "ran: "
)

// SetRealRun records Gate 2's answer. Where it says needed and the record does
// already, the record is left as it is, a recorded run included: a raise never
// erases a run a person recorded.
func (r *Record) SetRealRun(needed bool, at time.Time) {
	if now, ok := r.RealRunNow(); needed && ok && now.Needed {
		return
	}
	r.RealRun = &RealRun{Needed: needed}
	message := realRunNotNeeded
	if needed {
		message = realRunNeeded
	}
	r.Append(EventRealRun, message, at)
}

// RecordRealRun records a person's run: text as they gave it, and line as it
// is printed on one line, which goes into the history.
func (r *Record) RecordRealRun(text, line string, at time.Time) {
	if r.RealRun == nil {
		run, _ := r.RealRunNow()
		run.Needed = true
		r.RealRun = &run
	}
	r.RealRun.Ran = text
	r.RealRun.RanAt = Timestamp(at)
	r.Append(EventRealRun, realRunRan+line, at)
}

// RealRunNow is the real-run answer the record holds, false where Gate 2
// recorded none. Where the field is gone, it is rebuilt from the last
// EventRealRun.
func (r *Record) RealRunNow() (RealRun, bool) {
	if r.RealRun != nil {
		return *r.RealRun, true
	}
	for _, e := range slices.Backward(r.Events) {
		if e.Type != EventRealRun {
			continue
		}
		switch {
		case e.Message == realRunNeeded:
			return RealRun{Needed: true}, true
		case e.Message == realRunNotNeeded:
			return RealRun{}, true
		case strings.HasPrefix(e.Message, realRunRan):
			return RealRun{Needed: true, Ran: strings.TrimPrefix(e.Message, realRunRan), RanAt: e.At}, true
		}
	}
	return RealRun{}, false
}

// OwesRealRun reports whether a person still owes the story's real run.
func (r *Record) OwesRealRun() bool {
	run, ok := r.RealRunNow()
	return ok && run.Needed && run.Ran == ""
}

// AddReview appends a review and returns it with its round filled in. Reviews
// are history: a second round does not overwrite the first, because "what did
// the architect say last time" is a question the next round needs answered.
func (r *Record) AddReview(rev Review, at time.Time) Review {
	rev.At = Timestamp(at)
	rev.Round = r.Round(rev.Gate, rev.Role) + 1
	r.numberFindings(&rev)
	r.Reviews = append(r.Reviews, rev)
	return rev
}

// Round counts how many times a role has already reviewed a gate.
func (r *Record) Round(g Gate, role string) int {
	n := 0
	for _, rev := range r.Reviews {
		if rev.Gate == g && rev.Role == role {
			n++
		}
	}
	return n
}

// LatestReview is the most recent review of a gate by a role.
func (r *Record) LatestReview(g Gate, role string) (Review, bool) {
	for _, v := range slices.Backward(r.Reviews) {
		if v.Gate == g && v.Role == role {
			return v, true
		}
	}
	return Review{}, false
}

// StandingReview is the review that stands for a role at a gate: its arbiter's
// latest, where the arbiter has reviewed the gate since a person last answered
// a hand-over of that role's dispute there (answeredReviews), else the role's
// own latest. It is the one rule: the gates, `review list`, the staffing and
// the hook's commit check all read it, since a reader that kept its own would
// pass a commit the gate refuses, or refuse one it passes. It reads the order
// of the events, never their times, which an answer and a review can share.
func (r *Record) StandingReview(g Gate, role string) (Review, bool) {
	arbiter := ArbiterName(role)
	ruled := make([]string, 0, len(Verdicts))
	for _, v := range Verdicts {
		ruled = append(ruled, ReviewEvent(g, arbiter, v))
	}
	from := r.answeredReviews(g, role)
	for i := len(r.Events) - 1; i > from; i-- {
		if e := r.Events[i]; e.Type == EventReview && slices.Contains(ruled, e.Message) {
			return r.LatestReview(g, arbiter)
		}
	}
	return r.LatestReview(g, role)
}

// answeredReviews is the index in Events of the newest approval event that
// answered a review_not_converging hand-over raised by a stopping block of the
// role, or of its arbiter, at the gate, or -1 where there is none. Any other
// answer, a pre-commit approval, a failing gate's or agent's, a stalled loop,
// work done by hand, or another role's or gate's dispute, leaves an arbiter's
// ruling standing: ended by those, the block it overruled stood again and held
// the commit gate (architect F-1, red-team F-9 of the design review).
//
// An answer resolves every escalation pending at it (Decide), so the escalate
// events between it and the answer before it are what it answered, and each is
// read: a gate_failing stacked on a review's hand-over cannot hide it. Each
// event pairs with its entry counted from the newest, Escalations with escalate
// events and Approvals with approval events, which holds because writeHandOver
// and `sdlc approve` are the only writers of each and write the pair in one
// save: a second writer of either would break it. An event with nothing to pair
// with is no review's answer, which keeps the arbiter standing, and it may still
// review. The kind is the entry's Type compared whole, never the event's
// message, whose kind is any word `sdlc escalate` was given. A window with no
// escalate event at all, a record written before they were, reads the answer as
// its own hand-over, with its Approvals entry's Type.
func (r *Record) answeredReviews(g Gate, role string) int {
	w := answerWalk{
		r: r, own: ReviewEvent(g, role, VerdictBlock), arbiter: ReviewEvent(g, ArbiterName(role), VerdictBlock), answer: -1,
	}
	for i, e := range slices.Backward(r.Events) {
		found := false
		switch e.Type {
		case EventEscalate:
			found = w.escalate(i)
		case EventApproval:
			found = w.approval(i)
		}
		if found {
			return w.answer
		}
	}
	if w.answeredItsOwn() {
		return w.answer
	}
	return -1
}

// answerWalk is answeredReviews' walk back through the events: the approval
// whose window it is in, how many of each pair it has passed, and what that
// window has held so far.
type answerWalk struct {
	r                      *Record
	own, arbiter           string
	approvals, escalations int
	answer                 int
	held, itself           bool
}

// raised reports whether the hand-over at index i was raised by a block of the
// role or of its arbiter.
func (w *answerWalk) raised(i int) bool {
	m, ok := w.r.raisedBy(i)
	return ok && (m == w.own || m == w.arbiter)
}

// escalate reads an escalate event. Before any answer it is pending; after one,
// the answer resolved it, and is the one sought where it is a
// review_not_converging hand-over the role or its arbiter raised.
func (w *answerWalk) escalate(i int) bool {
	k := len(w.r.Escalations) - 1 - w.escalations
	w.escalations++
	if w.answer < 0 {
		return false // pending: no answer yet
	}
	w.held = true
	return k >= 0 && w.r.Escalations[k].Type == KindReviewNotConverging && w.raised(i)
}

// approval reads an approval event, which closes the window of the answer
// after it: that answer is the one sought where its window held no escalate
// event and it answered its own hand-over. Otherwise this one is the answer
// whose window the walk goes on into.
func (w *answerWalk) approval(i int) bool {
	if w.answeredItsOwn() {
		return true
	}
	k := len(w.r.Approvals) - 1 - w.approvals
	w.approvals++
	w.answer, w.held = i, false
	w.itself = k >= 0 && w.r.Approvals[k].Type == KindReviewNotConverging && w.raised(i)
	return false
}

// answeredItsOwn reports whether the answer met last, in a window with no
// escalate event, answered a hand-over of the role's at the gate by its own
// Approvals entry.
func (w *answerWalk) answeredItsOwn() bool { return w.answer >= 0 && !w.held && w.itself }

// raisedBy is the review event a hand-over at index i was raised by: walking
// back past the findings and budget events that one save of `sdlc review add`
// writes between a review and its hand-over, the first other event, where it is
// a review. Any other event met first means no block raised it. A later change
// that appends another kind of event in that save makes every arbiter's limit
// answer no boundary, and the reviewer never has its turn back.
func (r *Record) raisedBy(i int) (string, bool) {
	for j := i - 1; j >= 0; j-- {
		switch e := r.Events[j]; e.Type {
		case EventFindings, EventBudget:
			continue
		case EventReview:
			return e.Message, true
		default:
			return "", false
		}
	}
	return "", false
}

// The kinds of event in a record's history that the loop's own limits count.
const (
	EventGate     = "gate"
	EventReview   = "review"
	EventApproval = "approval"
)

// The other kinds of event in a record's history: the ones "sdlc trace"
// replays to split a story's time between subagents, a person and the time
// between iterations.
const (
	EventAgentStart    = "agent_start"
	EventAgentEnd      = "agent_end"
	EventEscalate      = "escalate"
	EventLoopStart     = "loop_start"
	EventLoopEnd       = "loop_end"
	EventGatesReopened = "gates_reopened"
	EventLanded        = "landed"
	// EventLandedWithoutPause is written at the commit gate's pass, before the
	// landing, where nothing paused the story for a person: what `sdlc log`
	// shows a person whose sign-off was not asked for (US-133).
	EventLandedWithoutPause = "landed_without_pause"
	// EventBaseMoved is a HEAD brought forward onto trunk, with no commit of
	// the story's own, taken as the story's base (US-128 AC-5).
	EventBaseMoved = "base_moved"
	// EventCarried is a review or an approval that stood across a rebase which
	// left the change line for line as it was (US-128 AC-4, AC-12).
	EventCarried = "carried"
)

// EventBudget is a notice about cost: a story's per-story alert, or the one
// notice for a gate whose agents' time passed budget.gate_hours. Nothing is
// replayed from it, and "sdlc trace" reads only the gate notice, to mark the
// gate. Any event ends a story still under way, as the replay reads it.
const EventBudget = "budget"

// EventFindings says how far a review's findings were numbered, as "<gate>
// <role> listed F-a to F-b". It is an event because an sdlc older than the
// findings keeps an event's type and message when it saves the record, and
// drops the findings: the gates read the two together to tell a record that
// lost its findings from one that never had any.
const EventFindings = "findings"

// GateEvent is how a gate's outcome is written into the record's history.
func GateEvent(g Gate, s GateStatus) string { return string(g) + " " + string(s) }

// ReviewEvent is how a reviewer's verdict is written into the record's history.
func ReviewEvent(g Gate, role string, v Verdict) string {
	return string(g) + " " + role + " " + string(v)
}

// SinceDecision counts the events of one kind and message since a person last
// answered for the story. A limit on retries counts from there: somebody who
// decides the story should carry on has given it a fresh start.
func (r *Record) SinceDecision(kind, message string) int {
	n := 0
	for i := len(r.Events) - 1; i >= 0 && r.Events[i].Type != EventApproval; i-- {
		if r.Events[i].Type == kind && r.Events[i].Message == message {
			n++
		}
	}
	return n
}

// Count counts the events of one kind and message in the whole history, across
// every decision a person has made.
func (r *Record) Count(kind, message string) int {
	n := 0
	for _, e := range r.Events {
		if e.Type == kind && e.Message == message {
			n++
		}
	}
	return n
}

// The two answers a person can give to an escalation.
const (
	DecisionApproved = "approved"
	DecisionRejected = "rejected"
)

// Escalate records a point where the loop stopped for a person, bound to the
// work as it stood when it stopped.
func (r *Record) Escalate(kind, message, tree string, at time.Time) Escalation {
	e := Escalation{At: Timestamp(at), Type: kind, Message: message, TreeHash: tree, Story: r.Story}
	r.Escalations = append(r.Escalations, e)
	return e
}

// PendingEscalation is the latest escalation nobody has answered.
func (r *Record) PendingEscalation() (Escalation, bool) {
	for _, v := range slices.Backward(r.Escalations) {
		if !v.Resolved {
			return v, true
		}
	}
	return Escalation{}, false
}

// Decide records a person's answer to what is waiting for one, bound to the
// tree it was given for, and resolves every escalation it answers. It reports
// false when nothing is waiting: an answer to no question is not a decision.
// That it resolves every one is what lets answeredReviews read the escalate
// events since the answer before as the ones this answer resolved, and its
// caller writes the approval event in the same save, which pairs the two.
func (r *Record) Decide(approved bool, reason, tree string, at time.Time) (Approval, bool) {
	pending, ok := r.PendingEscalation()
	if !ok {
		return Approval{}, false
	}
	for i := range r.Escalations {
		r.Escalations[i].Resolved = true
	}
	decision := DecisionRejected
	if approved {
		decision = DecisionApproved
	}
	a := Approval{At: Timestamp(at), Decision: decision, Reason: reason, Type: pending.Type, TreeHash: tree}
	r.Approvals = append(r.Approvals, a)
	return a, true
}

// LatestDecision is the latest answer a person gave, on whatever work.
func (r *Record) LatestDecision() (Approval, bool) {
	if len(r.Approvals) == 0 {
		return Approval{}, false
	}
	return r.Approvals[len(r.Approvals)-1], true
}

// DecisionFor is the latest decision a person gave on the work as tree has it.
// The latest one counts, so work approved and then sent back is sent back. An
// approval that does not answer for the work is read past, so the answer
// before it still stands, and holds no answer of its own: otherwise approving
// a failing agent's hand-over would approve the work for commit.
func (r *Record) DecisionFor(tree string) (Approval, bool) {
	return r.DecisionWhere(func(a Approval) bool { return a.TreeHash == tree })
}

// DecisionWhere is DecisionFor where the work is matched as match says: by its
// tree, or by a change that stood across a rebase (US-128 AC-12).
func (r *Record) DecisionWhere(match func(Approval) bool) (Approval, bool) {
	for _, v := range slices.Backward(r.Approvals) {
		if v.AnswersCommit() && match(v) {
			return v, true
		}
	}
	return Approval{}, false
}

// WaitsForApproval says why the work as tree has it is not approved, or "" when
// it is. An approval is bound to the work it was given for, so a change made
// after it needs approving again.
func (r *Record) WaitsForApproval(tier, tree string) string {
	return r.WaitsForApprovalBecause(TierWaits(tier), tree)
}

// TierWaits is why a story of tier waits for a person where its tier is what
// pauses it.
func TierWaits(tier string) string {
	return "its risk tier is " + tier + ", and that tier waits for a person's approval " +
		"before it is committed"
}

// WaitsForApprovalBecause is WaitsForApproval for a pause whose cause is
// because: where no person has decided on any work of the story, that cause is
// the answer.
func (r *Record) WaitsForApprovalBecause(because, tree string) string {
	return r.WaitsForApprovalWhere(because, func(a Approval) bool { return a.TreeHash == tree })
}

// WaitsForApprovalWhere is WaitsForApprovalBecause with the work matched as
// DecisionWhere matches it.
func (r *Record) WaitsForApprovalWhere(because string, match func(Approval) bool) string {
	if d, ok := r.DecisionWhere(match); ok {
		if d.Decision == DecisionApproved {
			return ""
		}
		if d.Reason == "" {
			return "a person sent this work back"
		}
		// Quoted: the reason is read back to the assistant inside sdlc's own
		// refusal, and one that ended the sentence could add a route of its own.
		return "a person sent this work back, saying " + strconv.Quote(d.Reason)
	}
	if slices.ContainsFunc(r.Approvals, Approval.AnswersCommit) {
		return "the work has changed since a person last decided on it, " +
			"and a decision holds only for the work it was given for"
	}
	return because
}

// NewRecord starts a record for a story.
func NewRecord(story string, at time.Time) *Record {
	return &Record{
		Story:   story,
		Created: Timestamp(at),
		Gates:   map[Gate]GateResult{},
		Events:  []Event{},
		Metrics: map[string]any{},
	}
}

// DecodeRecord is json.Unmarshal of a record's bytes into r, with r.Events
// sized to what the bytes hold first. Appending a thousand events one at a
// time grows the slice by doubling, which cost more than the strings in them
// did: for a 190 KB record, 253 KB against 115 KB in a cold process (US-129,
// AC-8). The count is of `"type":` from the events key on, which the arrays
// after it can push over, never under, plus one: the record is append-only,
// and a read is mostly followed by one event appended, which at a full slice
// copied the lot again. A key that is absent or an empty array is left to
// json.Unmarshal, so what r.Events is afterwards does not change. The scan
// looks at no byte it has not counted: a record cut off just after its array
// opened once made every reader of it panic, where json.Unmarshal says it is
// not valid JSON (US-129 verification, F-1).
func DecodeRecord(raw []byte, r *Record) error {
	const eventsKey, typeKey, space = `"events":`, `"type":`, " \t\r\n"
	if _, after, ok := bytes.Cut(raw, []byte(eventsKey)); ok {
		rest := bytes.TrimLeft(after, space)
		if len(rest) > 1 && rest[0] == '[' {
			if first := bytes.TrimLeft(rest[1:], space); len(first) > 0 && first[0] != ']' {
				r.Events = make([]Event, 0, bytes.Count(rest, []byte(typeKey))+1)
			}
		}
	}
	return json.Unmarshal(raw, r)
}

// Pass reports whether the gate has been recorded as passed.
func (r *Record) Pass(g Gate) bool {
	return r.Gates[g].Status == GatePass
}

// NextGate reports the first gate that has not passed: where a resumed loop
// picks up. It returns false once every gate is behind it.
//
// The loop's own rule is that a gate cannot be recorded before the gates in
// front of it, so "the first that has not passed" is the only answer, and
// working it out belongs here rather than in each caller that needs it.
func (r *Record) NextGate() (Gate, bool) {
	for _, g := range Gates {
		if !r.Pass(g) {
			return g, true
		}
	}
	return "", false
}

// SetGate records an outcome for a gate, and reopens every gate after it. It
// returns the gates it reopened, in gate order, and nil when there were none.
//
// Recording a gate again means the work behind it changed, so nothing that was
// passed on top of the old work still stands. Leaving those passes in place let
// the loop go around rather than back: after `plan fail` and a new `plan pass`,
// the next gate was code_review, and the design review of the old plan -- every
// one of its reviews stale -- was never asked about the new one.
func (r *Record) SetGate(g Gate, status GateStatus, note string, at time.Time) []string {
	if r.Gates == nil {
		r.Gates = map[Gate]GateResult{}
	}
	stood := r.Pass(GateCommit)
	prev := r.Gates[g]
	prev.Status = status
	prev.At = Timestamp(at)
	prev.Note = note
	// What a pass ran is that pass's: kept, it would stand for this fail, or
	// for a pass whose own run sets it afresh.
	prev.TreeHash = ""
	prev.Commands = nil
	r.Gates[g] = prev

	reopened := r.reopenAfter(g, "reopened when "+string(g)+" was recorded "+string(status), at)
	if len(reopened) > 0 {
		r.Append(EventGatesReopened, strings.Join(reopened, ", ")+" reopened: "+
			string(g)+" was recorded "+string(status), at)
	}
	r.forgetCommit(stood)
	return reopened
}

// Reopen puts a gate that had passed back to pending, with every gate after it,
// because what it passed on no longer holds -- the freeze Gate 3 took can be
// lifted without the gate being recorded again. It returns the gates it
// reopened, and reopens nothing if the gate had not passed.
func (r *Record) Reopen(g Gate, why string, at time.Time) []string {
	if !r.Pass(g) {
		return nil
	}
	stood := r.Pass(GateCommit)
	note := "reopened: " + why
	r.Gates[g] = GateResult{Status: GatePending, At: Timestamp(at), Note: note}
	reopened := append([]string{string(g)}, r.reopenAfter(g, note, at)...)
	r.Append(EventGatesReopened, strings.Join(reopened, ", ")+" reopened: "+why, at)
	r.forgetCommit(stood)
	return reopened
}

// forgetCommit drops where the story's commits end once the commit gate no
// longer stands passed, whether it was recorded again as failed or reopened by
// a gate before it. A new pass records the end it is then given. Where they
// start stays: the story's first commits are still where they were.
//
// stood is whether the commit gate stood passed before the caller changed any
// gate, so the caller reads it first: read afterwards it is always false here,
// and TrunkTests is then never dropped. Only TrunkTests waits on it. The rest
// goes whenever the commit gate does not stand, because a landing takes a
// record that holds a change or a replay mark to have a passed commit gate
// behind it. TrunkTests is written by the gates before the commit gate as
// well, so it goes only where this call reopened the commit gate: dropped with
// the rest, it was empty after every gate before the commit gate, each of
// which had said what it accepted and then wrote the same event again.
func (r *Record) forgetCommit(stood bool) {
	if r.Pass(GateCommit) {
		return
	}
	r.Commit = ""
	r.RangeUnknown = false
	r.HeadPastCommit = ""
	r.Change = ""
	r.ChangeBase = ""
	r.Landing = nil
	r.Replay = nil
	if stood {
		r.TrunkTests = nil
	}
}

// reopenAfter puts every passed gate after g back to pending, and returns them.
func (r *Record) reopenAfter(g Gate, note string, at time.Time) []string {
	var reopened []string
	after := false
	for _, later := range Gates {
		if later == g {
			after = true
			continue
		}
		if !after || r.Gates[later].Status != GatePass {
			continue
		}
		r.Gates[later] = GateResult{Status: GatePending, At: Timestamp(at), Note: note}
		reopened = append(reopened, string(later))
	}
	return reopened
}

// Append adds an event to the story's history.
func (r *Record) Append(kind, message string, at time.Time) {
	r.Events = append(r.Events, Event{At: Timestamp(at), Type: kind, Message: message})
}

// StandingFreeze reports when this story's tests were last frozen, if nothing
// has lifted that freeze since.
func (r *Record) StandingFreeze() (string, bool) {
	for _, v := range slices.Backward(r.Events) {
		switch v.Type {
		case "unfreeze":
			return "", false
		case "freeze":
			return v.At, true
		}
	}
	return "", false
}

// Timestamp is the one time format the loop writes: UTC, to the second, so that
// two records written on different machines sort and compare.
func Timestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z")
}
