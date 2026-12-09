package cli

// US-127 in units: the edges of `sdlc sandbox` (AC-1, AC-2, AC-3) that the
// rows driving a whole story do not reach -- a name no directory can have, a
// sandboxes directory that is a link, a story this checkout does not hold, a
// state the sandbox cannot be held at, a git that fails part way, a lock held
// by another command -- and what each leaves on disk.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
)

// us127Code is the code err carries, or "" where it is no sdlcerr.Error.
func us127Code(err error) string {
	var e *sdlcerr.Error
	if !errors.As(err, &e) {
		return ""
	}
	return e.Code.String()
}

// us127Said is everything a refusal tells a person: what, why and the fix.
func us127Said(err error) string {
	var e *sdlcerr.Error
	if !errors.As(err, &e) {
		return ""
	}
	return e.What + "\n" + e.Why + "\n" + e.Fix
}

// us127StoreAt is the store of the checkout at root.
func us127StoreAt(t *testing.T, root string) *store.Store {
	t.Helper()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return store.New(&config.Project{Root: root, Config: cfg})
}

// us127Ctx is a command's context whose waits for a lock run on a clock that
// leaps, so a lock another command holds is given up at once.
func us127Ctx() context.Context {
	return context.WithValue(context.Background(), commandEnvKey{}, commandEnv{getenv: os.Getenv, lockClock: newLWClock()})
}

func TestUS127AC1AWindowsDeviceNameIsNoAgentsNameWhateverItsCaseOrExtension(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"nul", "CON", "Aux.txt", "sdlc:prn", "sdlc-com1", "LPT9", "com7.log"} {
		name, err := sandboxAgent(raw)
		if err == nil || us127Code(err) != sdlcerr.BadArgument.String() || !strings.Contains(us127Said(err), "Windows device name") {
			t.Errorf("AC-1 the agent name %q gave %q and %v, want it refused with %s as a Windows device name",
				raw, name, err, sdlcerr.BadArgument)
		}
	}
	for raw, want := range map[string]string{"com0": "com0", "lpt10": "lpt10", "console": "console", "Nully": "nully", "sdlc:Comx": "comx"} {
		if name, err := sandboxAgent(raw); err != nil || name != want {
			t.Errorf("AC-1 the agent name %q gave %q and %v, want %q", raw, name, err, want)
		}
	}
}

func TestUS127AC1AC2SandboxJSONGivesTheAgentAndThePathAndALinkedSandboxesDirectoryIsRefused(t *testing.T) {
	t.Parallel()
	_, wt, _ := us127Held(t)
	plain := us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	r := wtMust(t, wt, us127Session, "", "sandbox", "--agent", "sdlc:SDET", "--json")
	var got sandboxInfo
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("AC-2 sdlc sandbox --json is not JSON: %v\n%s", err, r.stdout)
	}
	if got.Agent != "sdet" || got.Path != plain {
		t.Errorf("AC-2 sdlc sandbox --json gave %+v, want the agent sdet at %s", got, plain)
	}

	// Outside any project there is no story to make a sandbox for.
	if r := wtRun(t, t.TempDir(), us127Session, "", "sandbox", "--agent", "sdet"); r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, "SDLC-E") {
		t.Errorf("AC-1 sdlc sandbox outside any project exited %d:\n%s%s", r.code, r.stdout, r.stderr)
	}

	// THREATS T-2: the story's sandboxes directory replaced by a link to
	// somewhere else is refused, and nothing is made where it leads.
	story := filepath.Dir(plain)
	elsewhere := t.TempDir()
	if err := os.RemoveAll(story); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, story); err != nil {
		t.Skipf("no symbolic link could be made here: %v", err)
	}
	r = wtRun(t, wt, us127Session, "", "sandbox", "--agent", "sdet")
	if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, sdlcerr.StateUnwritable.String()) {
		t.Errorf("AC-1 sdlc sandbox through a linked sandboxes directory exited %d, want %s:\n%s%s",
			r.code, sdlcerr.StateUnwritable, r.stdout, r.stderr)
	}
	if entries, err := os.ReadDir(elsewhere); err != nil || len(entries) != 0 {
		t.Errorf("AC-1 sdlc sandbox through a link made %d entries where it leads (%v)", len(entries), err)
	}
}

func TestUS127AC1AC3ASandboxThatCannotBeMadeLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	main, wt, base := us127Held(t)
	common := us127Common(t, wt)
	story := filepath.Join(common, "sdlc", "sandboxes", "US-001")
	held := sandboxStory{s: us127StoreAt(t, wt), id: "US-001", base: base, worktree: wt, common: common}
	ctx := us127Ctx()

	for _, tc := range []struct {
		name string
		held sandboxStory
		at   string
		code string
	}{
		{"a checkout that does not hold the story", sandboxStory{s: us127StoreAt(t, main), id: "US-001", base: base, worktree: wt, common: common},
			sandboxAtNow, sdlcerr.NoActiveIteration.String()},
		{"a story with no base recorded", sandboxStory{s: held.s, id: "US-001", worktree: wt, common: common},
			sandboxAtBase, sdlcerr.BadArgument.String()},
		{"a worktree that is no repository", sandboxStory{s: held.s, id: "US-001", base: base, worktree: t.TempDir(), common: common},
			sandboxAtNow, ""},
	} {
		place, err := makeSandbox(ctx, tc.held, "sdet", tc.at)
		if err == nil || place != "" || tc.code != "" && us127Code(err) != tc.code {
			t.Errorf("AC-1 a sandbox for %s gave %q and %v, want it refused %s", tc.name, place, err, tc.code)
		}
		if _, err := os.Stat(story); err == nil {
			t.Errorf("AC-3 a sandbox refused for %s left %s behind", tc.name, story)
		}
	}

	// A git directory that is no repository: the clone fails, and the half
	// made sandbox goes.
	notRepo := t.TempDir()
	broken := sandboxStory{s: held.s, id: "US-001", base: base, worktree: wt, common: notRepo}
	if place, err := makeSandbox(ctx, broken, "sdet", sandboxAtBase); err == nil || place != "" {
		t.Errorf("AC-1 a sandbox cloned from a directory that is no repository gave %q and %v", place, err)
	}
	if _, err := os.Stat(filepath.Join(notRepo, "sdlc", "sandboxes", "US-001", "sdet")); err == nil {
		t.Error("AC-3 a sandbox whose clone failed was left behind")
	}
	// A base no object has: the clone makes the sandbox, and git fails after
	// it, so what the clone made has to go.
	missing := sandboxStory{s: held.s, id: "US-001", base: strings.Repeat("0123456789", 4), worktree: wt, common: common}
	if place, err := makeSandbox(ctx, missing, "sdet", sandboxAtBase); err == nil || place != "" {
		t.Errorf("AC-1 a sandbox held at a base no object has gave %q and %v", place, err)
	}
	if _, err := os.Lstat(filepath.Join(story, "sdet")); err == nil {
		t.Error("AC-3 a sandbox git failed in after its clone was left behind")
	}

	// A sandboxes directory that cannot be made: the git directory is a file.
	file := filepath.Join(t.TempDir(), "file")
	writeFile(t, filepath.Dir(file), "file", "not a directory\n")
	if _, err := makeSandbox(ctx, sandboxStory{s: held.s, id: "US-001", base: base, worktree: wt, common: file}, "sdet", sandboxAtNow); us127Code(err) != sdlcerr.StateUnwritable.String() ||
		!strings.Contains(us127Said(err), "could not be made") {
		t.Errorf("AC-1 a sandbox under a git directory that is a file said %v, want %s", err, sdlcerr.StateUnwritable)
	}

	// Another command holds the sandbox's lock: the call gives up, as every
	// wait for a lock does, and makes nothing.
	if err := os.MkdirAll(story, 0o750); err != nil {
		t.Fatal(err)
	}
	g, err := store.LockOn(filepath.Join(story, "sdet"), "another sandbox call", nil)
	if err != nil {
		t.Fatal(err)
	}
	place, err := makeSandbox(ctx, held, "sdet", sandboxAtNow)
	g.Release()
	if err == nil || place != "" || us127Code(err) != sdlcerr.StateUnwritable.String() {
		t.Errorf("AC-1 a sandbox whose lock another command holds gave %q and %v, want %s", place, err, sdlcerr.StateUnwritable)
	}
	if _, err := os.Stat(filepath.Join(story, "sdet")); err == nil {
		t.Error("AC-1 a sandbox whose lock another command held was made")
	}
	// Once the lock is free the same call works: it was refused for the lock.
	if place, err := makeSandbox(ctx, held, "sdet", sandboxAtNow); err != nil || place != filepath.Join(story, "sdet") {
		t.Errorf("AC-1 the sandbox once its lock was free gave %q and %v", place, err)
	}
}

func TestUS127AC1AC2OnlyADirectoryNamedAsAnAgentCouldBeIsListedAsASandbox(t *testing.T) {
	t.Parallel()
	common := t.TempDir()
	story := filepath.Join(common, "sdlc", "sandboxes", "US-001")
	for _, dir := range []string{"sdet", "verifier", "nul", "-x", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(story, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, story, "notes", "a file\n")
	if err := os.Symlink(filepath.Join(story, "sdet"), filepath.Join(story, "link")); err != nil {
		t.Skipf("no symbolic link could be made here: %v", err)
	}
	got := sandboxesOf(common, "US-001")
	var agents []string
	for _, sb := range got {
		agents = append(agents, sb.Agent)
		if sb.Path != filepath.Join(story, sb.Agent) {
			t.Errorf("AC-2 the %s's sandbox is listed at %s, want %s", sb.Agent, sb.Path, filepath.Join(story, sb.Agent))
		}
	}
	if strings.Join(agents, ",") != "sdet,verifier" {
		t.Errorf("AC-2 the sandboxes listed are %q, want sdet and verifier alone", agents)
	}
	for _, id := range []string{"../US-001", "", "US-002"} {
		if got := sandboxesOf(common, id); got != nil {
			t.Errorf("AC-2 the story %q lists the sandboxes %+v", id, got)
		}
	}
	if got := sandboxesOf("", "US-001"); got != nil {
		t.Errorf("AC-2 no git directory lists the sandboxes %+v", got)
	}
}

func TestUS127E1ADirectoryIsASandboxOnlyUnderAGitDirectoryThatHoldsARepository(t *testing.T) {
	t.Parallel()
	common := t.TempDir()
	place := filepath.Join(common, "sdlc", "sandboxes", "US-001", "sdet")
	if err := os.MkdirAll(place, 0o750); err != nil {
		t.Fatal(err)
	}
	if id, _, ok := inSandbox(place); ok {
		t.Errorf("E-1 a sandbox-shaped directory under a directory with no HEAD and objects is a sandbox of %s", id)
	}
	if _, _, ok := inSandbox(filepath.Join(common, "gone")); ok {
		t.Error("E-1 a directory that is not there is a sandbox")
	}
	writeFile(t, common, "HEAD", "ref: refs/heads/main\n")
	if err := os.Mkdir(filepath.Join(common, "objects"), 0o750); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(common)
	if err != nil {
		t.Fatal(err)
	}
	if id, at, ok := inSandbox(place); !ok || id != "US-001" || at != resolved {
		t.Errorf("E-1 the sandbox %s is of %q in %q (%v), want US-001 in %s", place, id, at, ok, resolved)
	}
}

func TestUS127E1ACommandRunInASandboxIsSentToTheCheckoutThatHoldsItsStory(t *testing.T) {
	t.Parallel()
	main, wt, _ := us127Held(t)
	s := us127StoreAt(t, main)
	common := filepath.Join(main, ".git")
	for _, tc := range []struct{ id, want string }{
		{"US-001", wt},   // a claim names the worktree
		{"US-002", main}, // nothing holds it, and it has no worktree
	} {
		if got := holdingCheckout(s, tc.id, common); !config.SamePath(got, tc.want) {
			t.Errorf("E-1 a command in a sandbox of %s is sent to %q, want %s", tc.id, got, tc.want)
		}
	}
	// A worktree no claim names is where its story is worked.
	unclaimed := filepath.Join(main, ".sdlc", "worktrees", "US-003")
	if err := os.MkdirAll(unclaimed, 0o750); err != nil {
		t.Fatal(err)
	}
	if got := holdingCheckout(s, "US-003", common); !config.SamePath(got, unclaimed) {
		t.Errorf("E-1 a command in a sandbox of US-003 is sent to %q, want its worktree %s", got, unclaimed)
	}
	// A git directory not named .git, or one beside no project, has no
	// checkout to send it to.
	if got := holdingCheckout(s, "US-001", filepath.Join(main, "bare.git")); got != "" {
		t.Errorf("E-1 a sandbox under a bare repository sends its command to %q", got)
	}
	if got := holdingCheckout(s, "US-001", filepath.Join(t.TempDir(), ".git")); got != "" {
		t.Errorf("E-1 a sandbox under a .git beside no project sends its command to %q", got)
	}
}

func TestUS127AC3ADirectoryNoDaemonCouldWatchIsRemovedWithoutStoppingOne(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "sandbox")
	writeFile(t, dir, "kept.txt", "left by the agent\n")
	if !mayBeWatched(dir) {
		t.Error("AC-3 a directory that is no repository, whose git directory cannot be found, is said to be watched by no daemon")
	}
	removeWatched(us127Ctx(), dir)
	if _, err := os.Lstat(dir); err == nil {
		t.Errorf("AC-3 %s, which no daemon watched, was not removed", dir)
	}
	removeWatched(us127Ctx(), dir) // not there: nothing to do
	if runtime.GOOS == "windows" {
		return // git is asked every time there: the daemon's pipe is no file
	}
	repo := t.TempDir()
	swGit(t, repo, "init", "--quiet")
	if mayBeWatched(repo) {
		t.Error("AC-3 a repository whose git directory holds no daemon's socket is said to be watched")
	}
}

// Not parallel: what removeSandboxes logs goes to the process's default
// logger, caught here for the length of the call.
func TestUS127AC3ASandboxWhoseLockAnotherCommandHoldsIsLoggedAndKeptAndTheOthersGo(t *testing.T) {
	_, wt, _ := us127Held(t)
	sdet := us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	verifier := us127Sandbox(t, wt, us127Session, "--agent", "verifier")
	g, err := store.LockOn(sdet, "another sandbox call", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Release()
	var caught bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&caught, &slog.HandlerOptions{Level: slog.LevelInfo})))
	removeSandboxes(us127Ctx(), us127Common(t, wt), "US-001", newLWClock())
	slog.SetDefault(was)
	if _, err := os.Stat(sdet); err != nil {
		t.Errorf("AC-3 the sandbox whose lock another command held was removed: %v", err)
	}
	if !strings.Contains(caught.String(), sdet) || !strings.Contains(caught.String(), "sdlc doctor") {
		t.Errorf("AC-3 the sandbox that could not be removed, %s, is not logged with where to look:\n%s", sdet, caught.String())
	}
	if _, err := os.Stat(verifier); err == nil {
		t.Error("AC-3 one sandbox whose lock was held kept the story's other sandbox from being removed")
	}
}

func TestUS127AC1ARefusalThatIsNotForWantOfAHeldStoryKeepsItsOwnFix(t *testing.T) {
	t.Parallel()
	other := sdlcerr.New(sdlcerr.StateUnreadable, "the backlog could not be read", "it is not JSON")
	if got := noSandboxHere(other); !errors.Is(got, other) || us127Said(got) != us127Said(other) {
		t.Errorf("AC-1 a refusal for another reason became %v", got)
	}
	none := sdlcerr.New(sdlcerr.NoActiveIteration, "there is no story being worked on", "no iteration is running")
	if got := us127Said(noSandboxHere(none)); !strings.Contains(got, `run "sdlc sandbox" from the worktree of the story being worked`) ||
		!strings.Contains(got, "hands back blocked") {
		t.Errorf("AC-1 a sandbox asked for where no story is held says %q, want it sent to the story's worktree or to hand back blocked", got)
	}
}

func TestUS127AC1AC3ABacklogThatCannotBeReadRefusesTheSandboxAndRemovesNothing(t *testing.T) {
	t.Parallel()
	main, wt, _ := us127Held(t)
	kept := us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	// Doctor says nothing of a sandbox whose story is held.
	if c, ok := storySandboxesCheck(us127StoreAt(t, main)); ok {
		t.Errorf("AC-3 doctor reports the sandbox of a story that is held: %+v", c)
	}
	writeFile(t, wt, "user_stories.json", "{ not a backlog\n")
	writeFile(t, main, "user_stories.json", "{ not a backlog\n")
	r := wtRun(t, wt, us127Session, "", "sandbox", "--agent", "verifier")
	if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, "SDLC-E") {
		t.Errorf("AC-1 sdlc sandbox with a backlog that cannot be read exited %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(kept), "verifier")); err == nil {
		t.Error("AC-1 sdlc sandbox refused for its backlog made the sandbox")
	}
	// The next start cannot tell which stories were dropped, and removes none.
	cmd := &cobra.Command{}
	cmd.SetContext(us127Ctx())
	removeDropped(cmd, us127StoreAt(t, main))
	removeDropped(cmd, store.New(&config.Project{Root: t.TempDir()}))
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("AC-3 a backlog that cannot be read had the sandbox %s removed: %v", kept, err)
	}
}
