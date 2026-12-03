package checklegs

// US-167, the suite's own time. Three of its criteria are held here, where
// the Taskfile and the module's sources are read:
//
//   - AC-1: the perf report is run end to end once, in internal/tools/perf, in
//     process. What only a task run can show is the wiring: that perf-report
//     runs that program, and hands it RUNS and BASE as a person gave them.
//   - AC-2: US-129 AC-10's benchmark row hands `go test -list` the packages
//     whose test sources declare a benchmark, found by reading them, instead
//     of compiling every test binary of the module to ask.
//   - AC-3: which packages `test` and `check-linux` run without the race
//     detector.

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// us167BenchmarkPackages is every package under root, as "./dir" from root,
// whose _test.go files declare a top-level benchmark, read as go reads them:
// the directories and files go ignores are not read (a name starting with
// "." or "_", testdata, what is below a vendor directory, a nested module;
// a test file that is a link is read through it), and a benchmark is a
// declaration, not text, so `func BenchmarkX` in a string or a comment is
// none. In the main checkout, .sdlc/worktrees holds whole copies of the tree,
// which go never builds and a walk that read them would. It is an error to
// find none: a row handed no package would ask go about none, and pass.
func us167BenchmarkPackages(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path == root {
				return nil
			}
			// A directory named vendor is a package of its own to go, but
			// what is below it is vendored code, which ./... leaves out.
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" ||
				filepath.Base(filepath.Dir(path)) == "vendor" {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return nil
		}
		// go builds a test file that is a link to a file, so it is read
		// through the link; a link to a directory is not walked, as by go.
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(f.Decls, us167IsBenchmark) {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		pkg := "./" + filepath.ToSlash(rel)
		if rel == "." {
			pkg = "."
		}
		if !slices.Contains(out, pkg) {
			out = append(out, pkg)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("no _test.go file under " + root + " declares a benchmark")
	}
	slices.Sort(out)
	return out, nil
}

// us167IsBenchmark is go test's rule: a function, not a method, named
// Benchmark alone or followed by anything but a lower-case letter.
func us167IsBenchmark(d ast.Decl) bool {
	fn, ok := d.(*ast.FuncDecl)
	if !ok || fn.Recv != nil {
		return false
	}
	rest, ok := strings.CutPrefix(fn.Name.Name, "Benchmark")
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(r)
}

func TestAC2TheBenchmarkScanListsOnlyThePackagesWhoseTestSourcesDeclareABenchmark(t *testing.T) {
	root := t.TempDir()
	const bench = "package p\n\nimport \"testing\"\n\nfunc BenchmarkA(b *testing.B) {}\n"
	files := map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.26\n",
		"a/a_test.go": bench,
		"b/b.go":      "package b\n",
		"b/b_test.go": "package b\n\n// func BenchmarkInAComment(b *testing.B) {}\n" +
			"var src = `\nfunc BenchmarkInAString(b *testing.B) {}\n`\n",
		"c/c_test.go":                 "package c\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {}\n",
		"c/testdata/c_test.go":        bench,
		".hidden/h_test.go":           bench,
		".sdlc/worktrees/x/a_test.go": bench,
		"_under/u_test.go":            bench,
		"vendor/v/v_test.go":          bench,
		"vendor/r_test.go":            bench,
		"x/vendor/v_test.go":          bench,
		"x/vendor/v/v_test.go":        bench,
		"y/real.txt":                  bench,
		"nested/go.mod":               "module example.com/nested\n\ngo 1.26\n",
		"nested/n_test.go":            bench,
		"nested/deeper/n_test.go":     bench,
		"d/d.go":                      "package d\n",
		"d/d_ext_test.go":             "package d_test\n\nimport \"testing\"\n\nfunc Benchmark(b *testing.B) {}\n",
		"e/_e_test.go":                bench,
		"e/.e_test.go":                bench,
		"f/f.go":                      "package f\n\nimport \"testing\"\n\nfunc BenchmarkF(b *testing.B) {}\n",
		"g/g_test.go":                 "package g\n\nimport \"testing\"\n\ntype s struct{}\n\nfunc (s) BenchmarkM(b *testing.B) {}\n",
		"h/h_test.go":                 "package h\n\nimport \"testing\"\n\nfunc Benchmarkfoo(b *testing.B) {}\n",
		"i/j/k_test.go":               "package k\n\nimport \"testing\"\n\nfunc Benchmark_K(b *testing.B) {}\n",
	}
	for rel, body := range files {
		write(t, root, rel, body)
	}
	// go test -list ./... lists a directory named vendor for its own files,
	// not what is below it, and a test file that is a link to a file.
	want := []string{"./a", "./d", "./i/j", "./l", "./vendor", "./x/vendor"}
	if err := os.MkdirAll(filepath.Join(root, "l"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "y", "real.txt"), filepath.Join(root, "l", "l_test.go")); err != nil {
		// Windows gives the privilege to make a link only to some accounts.
		t.Logf("AC-2 no link could be made here (%v), so a linked test file is not tried", err)
		want = slices.DeleteFunc(want, func(p string) bool { return p == "./l" })
	}
	got, err := us167BenchmarkPackages(root)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("AC-2 the scan lists %q (%v), want %q: only the packages whose test files go reads declare a benchmark", got, err, want)
	}

	empty := t.TempDir()
	write(t, empty, "go.mod", "module example.com/m\n\ngo 1.26\n")
	write(t, empty, "a/a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	if got, err := us167BenchmarkPackages(empty); err == nil {
		t.Errorf("AC-2 a tree with no benchmark scans to %q and no error; with nothing to hand go test -list, the row must fail", got)
	}
}

// AC-1. The task is read from task's dry run, which resolves RUNS and BASE as
// a real run does. The base is a path with a space in it, as a Windows user
// profile often is: unquoted, the shell would hand the program two words.
// Then one real run, with RUNS=0, which the program refuses before it builds
// or measures anything: its refusal names the -runs it was given, so the
// figure reached it; it names no stray word, so the base arrived as one
// argument.
func TestAC1AC11PerfReportHandsTheToolTheRunsAndTheBaseItIsGiven(t *testing.T) {
	base := filepath.Join(t.TempDir(), "a base", "sdlc base")
	dry, err := taskWith(t, us129Live(t), "--dry", "--verbose", "perf-report", "RUNS=7", "BASE="+base)
	if err != nil {
		t.Fatalf("task --dry perf-report: %v\n%s", err, dry)
	}
	var line string
	for l := range strings.SplitSeq(dry, "\n") {
		if strings.Contains(l, "./internal/tools/perf") {
			line = l
		}
	}
	if line == "" || us129Program(line) != "./internal/tools/perf" {
		t.Fatalf("AC-1 AC-11 a dry run of perf-report runs no ./internal/tools/perf:\n%s", dry)
	}
	if !regexp.MustCompile(`report\s+-runs(\s+|=)7(\s|$)`).MatchString(line) {
		// Fatal: the real run below would then measure every name.
		t.Fatalf("AC-1 AC-11 perf-report with RUNS=7 does not run the report with -runs 7: %s", line)
	}
	if !strings.Contains(line, "-base") || !strings.Contains(line, base) {
		t.Fatalf("AC-1 AC-11 perf-report with BASE=%s does not hand the program -base and the path: %s", base, line)
	}
	out, err := taskWith(t, us129Live(t), "perf-report", "RUNS=0", "BASE="+base)
	if err == nil {
		t.Fatalf("AC-1 AC-11 perf-report with RUNS=0 succeeded; the program refuses -runs 0:\n%s", out)
	}
	if !strings.Contains(out, "-runs=0") {
		t.Errorf("AC-1 AC-11 perf-report with RUNS=0 did not reach the program's refusal of -runs=0:\n%s", out)
	}
	if strings.Contains(out, "not a flag") {
		t.Errorf("AC-1 AC-11 perf-report handed the program the base %q as more than one argument:\n%s", base, out)
	}
}

// us167PlainPackages is, for each place a dry run of task lists the packages
// it runs without -race, the arguments it hands `go list` there.
func us167PlainPackages(dry string) [][]string {
	var out [][]string
	for _, m := range regexp.MustCompile(`plain=\$\(go list ([^)]*)\)`).FindAllStringSubmatch(dry, -1) {
		out = append(out, strings.Fields(m[1]))
	}
	return out
}

// us167Commands is each simple command of a dry run's shell, near enough to
// find every go test in it: each line without the "task: [name] " task puts
// before the first, comment lines left out, cut at ; && || | & ( and $(, so a
// go test after `wait;` or inside `$(...)` is seen as one.
func us167Commands(dry string) []string {
	var out []string
	cut := regexp.MustCompile(`;|&&|\|\||[|&(]|\$\(`)
	for line := range strings.SplitSeq(dry, "\n") {
		line = regexp.MustCompile(`^task: \[[^]]*\] `).ReplaceAllString(line, "")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		out = append(out, cut.Split(line, -1)...)
	}
	return out
}

// us167RunsGoTest reports whether a shell line's words run go test: `go test`
// in the command's place, after nothing but variable assignments, so a
// comment or an echo that mentions go test is not one.
func us167RunsGoTest(fields []string) bool {
	for i, f := range fields {
		if f == "go" && i+1 < len(fields) && fields[i+1] == "test" {
			return true
		}
		if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`).MatchString(f) {
			return false
		}
	}
	return false
}

func us167GoList(t *testing.T, args ...string) []string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"list"}, args...)...)
	cmd.Dir = repoRoot(t)
	cmd.Env = append(os.Environ(), "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %q: %v", args, err)
	}
	list := strings.Fields(string(out))
	slices.Sort(list)
	return list
}

// AC-3. test/checklegs and test/install run task legs, installers and a built
// binary as child processes, and internal/tools/... are build tooling outside
// the binary; the race detector made them slower and watched no shipped code.
// Each is named, not given as a pattern: ./internal/tools/... would take the
// detector off a tool package nobody has looked at yet. And the raced list is
// still what is left of ./..., so a package nobody names is raced.
//
// The variable itself is held, not only what the tasks resolve: the loop's
// own commands.test reads the NO_RACE_PKGS line of Taskfile.yml with sed, so
// packages written beside {{.NO_RACE_PKGS}} in the tasks would still be raced
// there. And each task is held to hand go list that variable and nothing
// else, to race what is left of ./... with nothing more taken out, to run
// that under -race, and to run the named packages without it.
func TestAC3TheTestTasksRunExactlyTheNamedPackagesWithoutTheRaceDetector(t *testing.T) {
	want := us167GoList(t, "./internal/shellpolicy", "./internal/pathrules", "./internal/testset",
		"./test/checklegs", "./test/install", "./internal/tools/...")
	named := strings.Fields(taskfileVars(liveTaskfile(t))["NO_RACE_PKGS"])
	if len(named) == 0 {
		t.Fatal("AC-3 Taskfile.yml sets no NO_RACE_PKGS in its vars")
	}
	for _, a := range named {
		if strings.Contains(a, "...") {
			t.Errorf("AC-3 NO_RACE_PKGS holds %s, a pattern that takes in packages nobody named", a)
		}
	}
	if got := us167GoList(t, named...); !slices.Equal(got, want) {
		t.Errorf("AC-3 NO_RACE_PKGS names:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	written := regexp.MustCompile(`printf ['"]%s\\n['"] "\$plain" > ([^\s;]+)`)
	raced := regexp.MustCompile(`raced=\$\(go list \./\.\.\. \| grep -vxF -f ([^)\s]+)\)`)
	for _, task := range []string{"test", "check-linux"} {
		dry := dryRun(t, us129Live(t), task)
		lists := us167PlainPackages(dry)
		if len(lists) != 1 {
			t.Errorf("AC-3 a dry run of %s lists the packages it runs without -race %d times, want once", task, len(lists))
		}
		for _, args := range lists {
			if !slices.Equal(args, named) {
				t.Errorf("AC-3 %s hands go list %q for the packages it runs without -race, want NO_RACE_PKGS alone, %q", task, args, named)
			}
		}
		file := written.FindStringSubmatch(dry)
		races := raced.FindAllStringSubmatch(dry, -1)
		if file == nil || len(races) != 1 || races[0][1] != file[1] {
			t.Errorf("AC-3 %s does not race exactly what is left of ./... once the packages it wrote to a file are taken out:\n%s", task, dry)
		}
		for _, v := range []string{"plain", "raced"} {
			if n := len(regexp.MustCompile(`\b`+v+`=\$\(`).FindAllString(dry, -1)); n != 1 {
				t.Errorf("AC-3 %s sets $%s from a command %d times, want once", task, v, n)
			}
		}
		// Every go test the task runs is given one of the two lists: the
		// named packages with no part of the race detector on its line, the
		// rest with -race. A go test given both, or neither, could race a
		// named package or leave an unnamed one out.
		var plainRuns, raceRuns int
		for _, line := range us167Commands(dry) {
			fields := strings.Fields(line)
			if !us167RunsGoTest(fields) {
				continue
			}
			gotPlain, gotRaced := slices.Contains(fields, "$plain"), slices.Contains(fields, "$raced")
			switch {
			case gotPlain == gotRaced:
				t.Errorf("AC-3 %s runs a go test given not exactly one of $plain and $raced: %s", task, strings.TrimSpace(line))
			case gotPlain:
				plainRuns++
				if slices.ContainsFunc(fields, func(f string) bool { return strings.Contains(f, "race") }) {
					t.Errorf("AC-3 %s runs the packages NO_RACE_PKGS names under the race detector: %s", task, strings.TrimSpace(line))
				}
			default:
				raceRuns++
				if !slices.Contains(fields, "-race") {
					t.Errorf("AC-3 %s runs the packages it does not name without -race: %s", task, strings.TrimSpace(line))
				}
			}
		}
		if plainRuns == 0 || raceRuns == 0 {
			t.Errorf("AC-3 %s runs go test %d times over the named packages and %d over the rest; want each at least once", task, plainRuns, raceRuns)
		}
	}
	// A dry run shows a command, not the environment task gives it: GOFLAGS
	// set to -race in an env block would race the named packages unseen.
	for line := range strings.SplitSeq(liveTaskfile(t), "\n") {
		if code, _, _ := strings.Cut(line, "#"); strings.Contains(code, "GOFLAGS") && strings.Contains(code, "race") {
			t.Errorf("AC-3 Taskfile.yml sets GOFLAGS with the race detector: %s", strings.TrimSpace(line))
		}
	}
}
