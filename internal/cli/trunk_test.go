package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/testenv"
)

// inGit runs git in the project gitProject made.
func inGit(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = workdir(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// bareRemote is a repository to push to, made outside the project.
func bareRemote(t *testing.T) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "origin.git")
	cmd := exec.CommandContext(t.Context(), "git", "init", "--quiet", "--bare", "--initial-branch=main", remote)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v\n%s", err, out)
	}
	return remote
}

// startRefused is `sdlc start` refused with code.
func startRefused(t *testing.T, code string) string {
	t.Helper()
	r := run(t, "start")
	if r.code == 0 {
		t.Fatalf("start went ahead where it should have refused with %s:\n%s", code, r.stdout)
	}
	if !strings.Contains(r.stderr, code) {
		t.Fatalf("start refused with something other than %s:\n%s", code, r.stderr)
	}
	return r.stderr
}

// commands.smoke and git.remote were written into the configuration and read
// by nothing, and trunk_branch was only ever advice: a story could be started
// anywhere, on top of anything.
//
// Every test in this file runs with git.worktrees off, which initialised sets:
// there, start begins a story in the checkout it runs in, and SDLC-E0038 to
// SDLC-E0041 are the released tool's (US-029.2 AC-9). With story worktrees on,
// storyworktree_test.go holds which of them still apply.
func TestANewStoryStartsOnlyOnTrunk(t *testing.T) {
	t.Parallel()
	gitProjectInitialised(t)

	inGit(t, "switch", "--quiet", "--create", "spike")
	if stderr := startRefused(t, "SDLC-E0038"); !strings.Contains(stderr, `"spike"`) {
		t.Errorf("the refusal does not say which branch HEAD is on:\n%s", stderr)
	}
	inGit(t, "switch", "--quiet", "--detach", "main")
	if stderr := startRefused(t, "SDLC-E0038"); !strings.Contains(stderr, "detached") {
		t.Errorf("the refusal does not say HEAD is detached:\n%s", stderr)
	}

	inGit(t, "switch", "--quiet", "main")
	mustRun(t, "start")
}

func TestWorkNobodyCommittedHoldsANewStoryBack(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	writeFile(t, root, "notes/idea.md", "half a thought\n")
	writeFile(t, root, "CLAUDE.md", "edited, and not committed\n")

	stderr := startRefused(t, "SDLC-E0039")
	for _, want := range []string{"notes/", "CLAUDE.md"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the refusal does not name %s:\n%s", want, stderr)
		}
	}

	// The loop's own files are not somebody's stray work: it writes its state
	// and the backlog's statuses itself, and they are committed with the story.
	inGit(t, "checkout", "--quiet", "--", "CLAUDE.md")
	if err := os.RemoveAll(filepath.Join(root, "notes")); err != nil {
		t.Fatal(err)
	}
	addStory(t, root)
	writeFile(t, root, ".sdlc/stories/US-001/scratch.md", "the loop's own\n")
	mustRun(t, "start")
}

// An unfinished story has its own work in the tree, and a smoke check that
// fails because of that work is the story's to fix, not a reason to refuse
// picking it up.
func TestAStoryIsPickedUpAgainWithoutCheckingTrunk(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	mustRun(t, "start")
	mustRun(t, "stop")

	writeFile(t, root, "internal/invoice.go", "package internal\n")
	setConfigOnDisk(t, root, "commands", map[string]string{"smoke": "exit 1"})
	mustRun(t, "start")
}

func TestABrokenTrunkHoldsANewStoryBack(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	setConfigOnDisk(t, root, "commands",
		map[string]string{"smoke": `echo "invoice.go:3:18: undefined: x"; exit 1`})

	if stderr := startRefused(t, "SDLC-E0041"); !strings.Contains(stderr, "undefined: x") {
		t.Errorf("the refusal does not carry what the smoke check said:\n%s", stderr)
	}

	setConfigOnDisk(t, root, "commands", map[string]string{"smoke": "test -f user_stories.json"})
	mustRun(t, "start")
}

func TestATrunkBehindItsRemoteHoldsANewStoryBack(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	inGit(t, "remote", "add", "origin", bareRemote(t))
	setConfigOnDisk(t, root, "git", map[string]any{"trunk_branch": "main", "remote": true, "worktrees": false})
	commitEverything(t, root)
	inGit(t, "push", "--quiet", "origin", "main")

	// Somebody else lands a commit on trunk that this clone does not have.
	writeFile(t, root, "CHANGES.md", "someone else's work\n")
	commitEverything(t, root)
	inGit(t, "push", "--quiet", "origin", "main")
	inGit(t, "reset", "--quiet", "--hard", "HEAD~1")

	if stderr := startRefused(t, "SDLC-E0040"); !strings.Contains(stderr, "1 commit behind") {
		t.Errorf("the refusal does not say how far behind:\n%s", stderr)
	}

	inGit(t, "merge", "--quiet", "--ff-only", "origin/main")
	mustRun(t, "start")
}

// Working offline is allowed. A remote that cannot be asked is said out loud,
// rather than refusing every story until the network comes back.
func TestARemoteThatCannotBeAskedDoesNotHoldAStoryBack(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	inGit(t, "remote", "add", "origin", filepath.Join(t.TempDir(), "nowhere.git"))
	setConfigOnDisk(t, root, "git", map[string]any{"trunk_branch": "main", "remote": true, "worktrees": false})

	if r := mustRun(t, "start"); !strings.Contains(r.stderr, "could not be asked") {
		t.Errorf("start did not say it could not ask the remote:\n%s", r.stderr)
	}
}

// git.trunk_branch left blank is not a project that named no trunk: the
// default takes over, the same one a freshly scaffolded project has.
// A blank trunk_branch is answered by config.Default, not by whatever branch
// happens to be checked out, so this pins the name it falls back to rather
// than only trying it from the branch the fallback and gitProject agree on.
func TestABlankTrunkBranchFallsBackToTheDefault(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	setConfigOnDisk(t, root, "git", map[string]any{"trunk_branch": "", "remote": false, "worktrees": false})

	// A blank setting that fell back to "" rather than "main" would refuse
	// every branch, including this one, so a branch other than main has to be
	// the one that is refused, and refused by name.
	inGit(t, "switch", "--quiet", "--create", "spike")
	if stderr := startRefused(t, "SDLC-E0038"); !strings.Contains(stderr, `"main"`) {
		t.Errorf("the blank trunk_branch did not fall back to \"main\":\n%s", stderr)
	}

	inGit(t, "switch", "--quiet", "main")
	mustRun(t, "start")
}

// A tree with a great many stray files is a refusal to read, not a refusal to
// notice: the message names a few and counts the rest.
func TestManyStrayFilesAreSummarisedRatherThanListed(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	for i := range 7 {
		writeFile(t, root, fmt.Sprintf("idea-%d.md", i), "half a thought\n")
	}

	stderr := startRefused(t, "SDLC-E0039")
	if !strings.Contains(stderr, "and 2 more") {
		t.Errorf("7 stray files were not summarised as 5 and 2 more:\n%s", stderr)
	}
}

// gitOnlyPath is a PATH with a git on it that runs, and neither sh nor bash,
// which commands.smoke needs to run at all.
func gitOnlyPath(t *testing.T) string {
	t.Helper()
	found, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH to isolate")
	}
	return gitOnlyPathFor(t, found)
}

// gitOnlyPathFor is gitOnlyPath for the git at found.
//
// US-055 AC-2: git linked into a directory of its own runs on Linux and macOS,
// whose git's own directory holds sh beside it. Git for Windows' cmd\git.exe
// is a launcher that finds the real git relative to where it is, so through a
// link it ran nothing: "git symbolic-ref did not finish", SDLC-E0021, in CI
// run 36964608101. Where the link does not run, a directory of the install
// that holds git and no shell is used as it is -- found's own, which for Git
// for Windows is cmd\, or the real git's -- and whichever it is, git has to
// run there, or the test fails saying what was tried.
func gitOnlyPathFor(t *testing.T, found string) string {
	t.Helper()
	var tried []string
	linked := t.TempDir()
	if err := os.Symlink(found, filepath.Join(linked, gitExecutable())); err != nil {
		tried = append(tried, fmt.Sprintf("a link in %s: %v", linked, err))
	} else if err := gitRunsIn(t, linked); err != nil {
		tried = append(tried, fmt.Sprintf("a link in %s: %v", linked, err))
	} else {
		return linked
	}

	install := filepath.Dir(filepath.Dir(found))
	for _, dir := range []string{
		filepath.Dir(found),
		filepath.Join(install, "cmd"),
		filepath.Join(install, "mingw64", "bin"),
		filepath.Join(install, "clangarm64", "bin"),
	} {
		if _, err := os.Stat(filepath.Join(dir, gitExecutable())); err != nil {
			continue
		}
		if shell := shellIn(t, dir); shell != "" {
			tried = append(tried, fmt.Sprintf("%s: holds %s", dir, shell))
			continue
		}
		if err := gitRunsIn(t, dir); err != nil {
			tried = append(tried, fmt.Sprintf("%s: %v", dir, err))
			continue
		}
		return dir
	}
	t.Fatalf("no PATH holding a git that runs and no shell could be made from %s:\n%s", found, strings.Join(tried, "\n"))
	return ""
}

func gitExecutable() string {
	if runtime.GOOS == "windows" {
		return "git.exe"
	}
	return "git"
}

// shellIn is the name of a file in dir that would be found on PATH as sh or
// bash, or "" where there is none. On Windows any extension will do, and case
// does not count.
func shellIn(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if runtime.GOOS == "windows" {
			name = strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		}
		if name == "sh" || name == "bash" {
			return e.Name()
		}
	}
	return ""
}

// gitRunsIn is nil where the git in dir runs with dir as the whole PATH.
func gitRunsIn(t *testing.T, dir string) error {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), filepath.Join(dir, gitExecutable()), "--version")
	cmd.Env = []string{"PATH=" + dir}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !strings.EqualFold(name, "PATH") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git --version: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if !strings.HasPrefix(string(out), "git version") {
		return fmt.Errorf("git --version printed %q", out)
	}
	return nil
}

// A project without a POSIX shell on PATH -- Windows outside Git Bash -- is
// said out loud rather than refusing every story: the check that could not run
// is not the same as one that ran and failed.
func TestASmokeCheckWithNoShellDoesNotHoldAStoryBack(t *testing.T) {
	t.Run("AC-2 start says commands.smoke could not run for want of sh or bash", func(t *testing.T) {
		root := gitProjectInitialised(t)
		setConfigOnDisk(t, root, "commands", map[string]string{"smoke": "exit 1"})
		t.Setenv("PATH", gitOnlyPath(t))
		for _, shell := range []string{"sh", "bash"} {
			if path, err := exec.LookPath(shell); err == nil {
				t.Fatalf("the isolated PATH still finds %s at %s", shell, path)
			}
		}

		r := mustRun(t, "start")
		if !strings.Contains(r.stderr, "sh nor bash") {
			t.Errorf("start did not say commands.smoke could not run:\n%s", r.stderr)
		}
	})
}

// US-055 AC-2, on a platform that can run it: a git that, like Git for
// Windows' cmd\git.exe, runs the real git from beside itself is not run
// through a link, and an install directory that holds a shell beside git is
// not used. The layout is made of shell scripts, so it needs a POSIX system;
// on Windows the real layout is what the test above runs against.
func TestAC2AnIsolatedPathHoldsAGitThatRunsWhereGitIsALauncher(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in launcher is a shell script; on Windows TestASmokeCheckWithNoShellDoesNotHoldAStoryBack runs against Git for Windows itself")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH to stand in for the real one")
	}
	install := t.TempDir()
	for _, dir := range []string{"cmd", "bin", "mingw64/bin"} {
		if err := os.MkdirAll(filepath.Join(install, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(git, filepath.Join(install, "mingw64", "bin", "git")); err != nil {
		t.Skipf("could not link the real git into the stand-in install: %v", err)
	}
	// What git-wrapper does: run the real git from where the launcher itself
	// is, so that a link to it in another directory finds nothing.
	// Only the shell's own expansion: the PATH it runs with may hold nothing.
	launcher := "#!/bin/sh\nexec \"${0%/*}/../mingw64/bin/git\" \"$@\"\n"
	for _, dir := range []string{"cmd", "bin"} {
		if err := testenv.WriteExecutable(filepath.Join(install, dir, "git"), []byte(launcher)); err != nil {
			t.Fatal(err)
		}
	}
	for _, shell := range []string{"sh", "bash"} {
		writeFile(t, install, "bin/"+shell, "#!/bin/sh\n")
	}

	for _, tc := range []struct{ name, found, want string }{
		{"AC-2 found in cmd", filepath.Join(install, "cmd", "git"), filepath.Join(install, "cmd")},
		{"AC-2 found in bin, beside a shell", filepath.Join(install, "bin", "git"), filepath.Join(install, "cmd")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitOnlyPathFor(t, tc.found); got != tc.want {
				t.Errorf("gitOnlyPathFor(%s) = %s, want %s: a link to the launcher runs nothing, and bin holds a shell",
					tc.found, got, tc.want)
			}
		})
	}
}
