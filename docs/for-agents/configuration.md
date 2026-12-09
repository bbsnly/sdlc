# Configuration reference for agents

- [Changing the file](#changing-the-file)
- [Reading the file](#reading-the-file)
- [`commands`](#commands)
- [`thresholds`](#thresholds)
- [`paths`](#paths)
- [`git`](#git)
- [`human_gates`](#human_gates)
- [`team`](#team)
- [`budget`](#budget)
- [`loop`](#loop)
- [`freeze`](#freeze)
- [`reviews`](#reviews)
- [`backlog`](#backlog)
- [`spec`](#spec)
- [`consolidate`](#consolidate)
- [`version`](#version)
- [Environment](#environment)
- [Upgrading from `staffing`](#upgrading-from-staffing)
- [The contract section](#the-contract-section)

## Changing the file

- **Who:** person only. The hook refuses an agent's write to `.sdlc/config.json`
  while a story is worked. An agent that wants a change says what and why, and
  stops.
- **When:** on trunk, in the main checkout, between stories. Then
  `sdlc doctor`, then commit.
- **A story never lands a change under `.sdlc/`:** `sdlc stop` refuses it with
  [SDLC-E0055](errors.md#sdlc-e0055). Never edit the file in a worktree.
- **`sdlc init --force`** resets every setting to its default. It keeps
  `backlog.path`, `git.trunk_branch` and a moved `reviews.policy`; commands and
  team are written afresh. Do not use it to clear a refusal.
- A second clone is another project to `sdlc`; nothing stops two clones working
  the same story.

## Reading the file

- A missing key keeps its default; a short file is valid; an old file keeps
  working when a key is added.
- A top-level key starting `_` is never a setting (init writes `_<section>`
  comment blocks; notes may be added the same way). Inside `commands`, every key
  is read as a command whatever it is called.
- No `//` comments: [SDLC-E0004](errors.md#sdlc-e0004).
- `init` writes JSON-escaped `&`, `>`; same meaning as `&`, `>`.
- **Which copy a gate reads:** each checkout reads its own file. A worktree has
  what trunk committed when the story started, so a change reaches stories
  started after it. Exceptions: the landing reads `commands` and `thresholds`
  from the file trunk commits at that moment (never disk); `git.worktrees` is
  read from the checkout `sdlc start` runs in.
- **Unknown key:** changes nothing (the setting keeps its default); no command
  stops. `sdlc doctor` prints `problem  configuration ... has settings sdlc does
  not know, which change nothing: <key>`. Run `sdlc doctor` after every edit.
- **Unusable value:** every command refuses the file, naming the setting:
  [SDLC-E0045](errors.md#sdlc-e0045). Until it is fixed the hook works from
  defaults (the project's test paths and freeze setting do not apply). Fix before
  the next story.
- `sdlc doctor` never runs the commands.

## `commands`

Shell commands run from the root of the checkout the story is worked in. `""` or
absent: skipped. There is no default; `init` writes them from the stack and
leaves `""` where it has no guess. A key other than the listed ones, `run`
excepted, is run by nothing (agents may read it).

### Who runs each command

| Key | Run by, when |
| --- | --- |
| `test` | `sdlc`, at the implementation gate (Gate 5). Whole suite; must exit |
| `test_files` | sdet and test-reviewer at Gate 3; implementer after each plan step; `sdlc freeze` on new and changed tests |
| `build`, `lint`, `fmt_check` | `sdlc`, at Gate 5 |
| `fmt` | implementer, once the frozen tests pass |
| `coverage`, `mutation` | `sdlc`, at Gate 5; compared with `thresholds` |
| `smoke` | `sdlc start`, before each story, in the new worktree; failure stops the start |
| `fmt_file` | the hook, on each file an agent writes, with `$FILE` set |
| `freeze_check` | `sdlc freeze`, before the freeze |
| `run` | the verifier, at every Gate 6 |

- At Gate 5 `sdlc` runs `fmt_check`, `lint`, `build`, `test`, `coverage`,
  `mutation` (those set), in that order, and records the result against the tree
  it ran on. While current, the verifier and the landing use it; where the tree
  has changed, the verifier runs them itself. A failure records the gate failed:
  [SDLC-E0095](errors.md#sdlc-e0095). The verifier blocks when any command it
  runs fails.
- `test` must not start a watcher. `smoke` must be fast.
- `fmt_file` runs for every file written, whatever its type; a failure is
  reported to the session and the file stays as written.
- A file a command leaves in the tree and git does not ignore is uncommitted
  work: the commit gate refuses ([SDLC-E0032](errors.md#sdlc-e0032)). Never
  write under `.sdlc/` from a command: the hook refuses a command that writes or
  deletes there, and `sdlc doctor` reports a configured command that may.

### `commands.smoke` and the build, lint and format commands

`init` defaults by stack:

| Key | Go | Rust | Node | Python |
| --- | --- | --- | --- | --- |
| `smoke` | `test -z "$(go list ./...)" \|\| go vet ./...` | `cargo check --all-targets` | as `build`, only where `build` is set | none |
| `build` | `go build ./...` | `cargo build` | `npm run build --silent`, only with a `build` script | none |
| `lint` | `golangci-lint run` | `cargo clippy --all-targets -- -D warnings` | `npm run lint --silent`, only with a `lint` script | `ruff check .` |
| `fmt` | `gofmt -w .` | `cargo fmt` | `npm run format --silent` with a `format` script, else `npx prettier --write .` with Prettier a dependency, else empty | `ruff format .` |
| `fmt_check` | `test -z "$(gofmt -l .)"` | `cargo fmt --check` | `npm run format:check --silent` with a `format:check` script, else `npx prettier --check .` with Prettier a dependency, else empty | `ruff format --check .` |
| `fmt_file` | `gofmt -w "$FILE"`, `.go` only | none | `npx prettier --write --ignore-unknown "$FILE"`, only in the Prettier case | `ruff format "$FILE"`, `.py` only |

Node: `init` reads `package.json` and writes a command only where the script
(or Prettier) it needs exists; `test` and `test_files` need a `test` script.

Worktree install (all commands run in `.sdlc/worktrees/<ID>`, which has only
what trunk commits; no `node_modules`, venv or generated code). `smoke` runs
first, so install there:

```json
"smoke": "npm ci && npm run build --silent"
```

```json
"smoke": "python -m venv .venv && .venv/bin/pip install --quiet -r requirements.txt"
```

Ignore the venv in git. Go and Rust need nothing. Tools that look upwards find
the main checkout's `go.work`, `node_modules`, `.eslintrc`, `.editorconfig`; a
root `go.work` takes over the worktree build: set `GOWORK=off` in the commands
or commit a workspace that works from there.

### `commands.test`

- **Type:** string. **What `init` writes:** Go: `if [ -n "${SDLC_RUN_DIR-}" ];
  then go test ./... -count=1 -coverprofile="$SDLC_RUN_DIR/cover.out"; else go
  test ./... -count=1; fi`. Rust: `cargo test`. Node: `npm test --silent`, only
  with a `test` script. Python: a wrapper that runs `pytest -q --cov` with
  `COVERAGE_FILE` in `$SDLC_RUN_DIR` when it is set, else `pytest -q`.
- **Effect:** whole suite, run at Gate 5 and (where the landing re-runs) at
  landing. Go and Python write coverage data into `$SDLC_RUN_DIR` when it is set;
  see [The run directory](#the-run-directory).

### `commands.test_files`

- **Type:** string. **Default:** by stack, as below; `""` if you clear it.
- **Effect:** runs only the test files listed one to a line, repository-relative
  with `/`, in the file named by `$SDLC_TEST_FILES`. With the variable unset it
  runs the whole suite. `sdlc freeze` runs it over new and changed test files
  (after a person's unfreeze: only those added or changed since the freeze
  lifted).
- **Empty:** `sdlc freeze` runs the whole of `test`; with neither set it runs
  nothing.
- **Notes:** treat every name as data (a name may start with `-` or hold a
  space). A file name with a line break or other control character is refused
  before anything runs. A wrong command is hard to see (the freeze expects new
  tests to fail): read the first story's `.sdlc/stories/<ID>/freeze-run.log`
  after a change.

Go (a file under `testdata/` stands for the package above it):

```json
"test_files": "if [ -n \"${SDLC_TEST_FILES-}\" ]; then sed -e 's#^#./#' -e 's#/testdata/.*#/x#' -e 's#/[^/]*$##' \"$SDLC_TEST_FILES\" | tr '\\n' '\\0' | xargs -0 go test -count=1; else go test ./... -count=1; fi"
```

Python:

```json
"test_files": "if [ -n \"${SDLC_TEST_FILES-}\" ]; then sed 's#^#./#' \"$SDLC_TEST_FILES\" | tr '\\n' '\\0' | xargs -0 pytest -q; else pytest -q; fi"
```

Rust (`--test=<name>` per `tests/<name>.rs`; any other file listed runs all of
`cargo test`):

```json
"test_files": "if [ -n \"${SDLC_TEST_FILES-}\" ] && ! grep -qv '^tests/[^/]*\\.rs$' \"$SDLC_TEST_FILES\"; then sed 's#^tests/\\(.*\\)\\.rs$#--test=\\1#' \"$SDLC_TEST_FILES\" | tr '\\n' '\\0' | xargs -0 cargo test; else cargo test; fi"
```

Node (each file to the `test` script where `package.json` has one):

```json
"test_files": "if [ -n \"${SDLC_TEST_FILES-}\" ]; then sed 's#^#./#' \"$SDLC_TEST_FILES\" | tr '\\n' '\\0' | xargs -0 npm test --silent --; else npm test --silent; fi"
```

### The run directory

`SDLC_RUN_DIR`: whenever `sdlc` runs the commands itself (Gate 5, landing, the
freeze's narrow run) it makes one new empty directory, outside the project, in
the OS temp directory, named `sdlc-run-*`. Same for every command of that run.
It is removed when the run ends, passed, failed or interrupted; a killed run
leaves it, safe to delete. It lets `test` and `coverage` share one suite run: `test`
leaves coverage data there, `coverage` reads the figure. A `coverage` that finds
no data prints no figure and the run is refused. By hand the variable is unset
and each command works alone; a `coverage` written before the run directory,
which runs the suite itself, still works (the suite runs twice).

Logs kept in `.sdlc/stories/<ID>/`, git-ignored: `implementation-run.log`
(Gate 5), `freeze-run.log`, `refreeze-run.log` (a correction's run at the
commit the story was cut from; an accepted one keeps `refreeze-<n>.log`). No run
has a time limit of its own.

Go (as `init` writes; see `commands.test` and `commands.coverage`). Python:

```json
"test": "if [ -n \"${SDLC_RUN_DIR-}\" ]; then COVERAGE_FILE=\"$SDLC_RUN_DIR/.coverage\" pytest -q --cov; else pytest -q; fi",
"coverage": "if [ -n \"${SDLC_RUN_DIR-}\" ]; then COVERAGE_FILE=\"$SDLC_RUN_DIR/.coverage\" python3 -m coverage report | grep -E '^TOTAL' | grep -Eo '[0-9]+%' | tr -d %; else p=$(mktemp) && trap 'rm -f \"$p\"' EXIT && COVERAGE_FILE=\"$p\" pytest -q --cov --cov-report=term | grep -E '^TOTAL' | grep -Eo '[0-9]+%' | tr -d %; fi"
```

Python needs pytest-cov (`--cov`) and coverage.py. Rust: `init` writes
`cargo test` and no `coverage`; with
[cargo-llvm-cov](https://github.com/taiki-e/cargo-llvm-cov):

```json
"test": "if [ -n \"${SDLC_RUN_DIR-}\" ]; then cargo llvm-cov --lcov --output-path \"$SDLC_RUN_DIR/lcov.info\"; else cargo test; fi",
"coverage": "if [ -n \"${SDLC_RUN_DIR-}\" ]; then test -f \"$SDLC_RUN_DIR/lcov.info\" && awk -F: '/^LF:/{t+=$2} /^LH:/{h+=$2} END{if (t) printf \"%.1f\\n\", 100*h/t}' \"$SDLC_RUN_DIR/lcov.info\"; else cargo llvm-cov --summary-only | grep -E '^TOTAL' | grep -Eo '[0-9]+\\.[0-9]+%' | tail -1 | tr -d %; fi"
```

Node: `init` writes `npm test --silent` and no `coverage`; with
[c8](https://github.com/bcoe/c8) as a dev dependency:

```json
"test": "if [ -n \"${SDLC_RUN_DIR-}\" ]; then npx c8 --reporter=json-summary --report-dir \"$SDLC_RUN_DIR\" npm test --silent; else npm test --silent; fi",
"coverage": "if [ -n \"${SDLC_RUN_DIR-}\" ]; then test -f \"$SDLC_RUN_DIR/coverage-summary.json\" && node -e 'console.log(require(process.argv[1]).total.lines.pct)' \"$SDLC_RUN_DIR/coverage-summary.json\"; fi"
```

### `commands.coverage`

- **Type:** string. **Default:** Go and Python by `init` (the pairs above);
  `""` for Rust and Node.
- **Effect:** prints the percentage as the last number on stdout. Compared with
  `thresholds.coverage_min` at Gate 5, at landing, and by the verifier where it
  runs the command itself.
- **Notes:** run by hand, the Go and Python commands put their profile in a
  temp file outside the project and remove it when the shell exits. Do likewise:
  a profile left in the tree is uncommitted work.

### `commands.mutation`

- **Type:** string. **Default:** `""` for every stack.
- **Effect:** as `coverage`, compared with `thresholds.mutation_min`.

### `commands.freeze_check`

- **Type:** string. **Default:** `""` (no check).
- **Effect:** run by `sh` from the repository root before each freeze: the
  first, one after `sdlc unfreeze`, and each addition under
  [`freeze.allow_new_test_files`](#freezeallow_new_test_files). Gets the new and
  changed test files in `$SDLC_FREEZE_FILES`, one name to a line. Exit 0 passes.
  Any other exit refuses the freeze ([SDLC-E0085](errors.md#sdlc-e0085)) and shows
  the last 40 lines it printed; the sdet corrects the files and runs
  `sdlc freeze` again. A check that rewrites, deletes or creates a test file is
  refused too: use checking mode, never the writing one.
- **Notes:** meant to catch what CI would refuse (formatting, secrets, paths
  naming an account) while the sdet can still fix it; found later it costs a
  person's unfreeze. At Gate 3 tests name code not written yet, so a
  whole-project check such as `go vet ./...` fails every story; lint only what
  compiles. Rules for a check: treat every name as data (quote, prefix `./`,
  never evaluate); read the list from a file, not an unquoted variable (a space
  splits a name, and `while read` at the end of a pipe loses `failed` in a
  subshell); test the output where the exit code lies (`gofmt -l` exits 0 when
  it lists a file; `| tee` and `a; b` hide a failure); print no secret (what it
  prints enters the session; use `--redact`; take tokens from the environment).
  Passes or fails in the environment of whoever ran `sdlc freeze`: not a
  substitute for CI. `sdlc doctor` says whether a check is set and names a
  missing program.

```json
"freeze_check": "sh scripts/freeze-check.sh"
```

### `commands.run`

- **Type:** string. **Default:** `""`; `init` never writes it.
- **Effect:** how the program runs for real, as its user would run it: built,
  started, called, answer read. Where set, the verifier runs it in the story's
  worktree at every Gate 6 (whatever Gate 5 recorded) and writes under `## Run`
  in `VERIFICATION.md` the command, its exit status and, per acceptance criterion
  exercised, what it showed. `sdlc gate verification pass` is refused with
  [SDLC-E0100](errors.md#sdlc-e0100) until `## Run` names one of the story's
  criteria by id. Unset: the verifier checks one criterion by hand and
  `sdlc doctor` warns.
- **Notes:** build into a temp directory (nothing left for the commit gate to
  refuse); bind servers to `127.0.0.1`; stop what it started; credentials from
  the environment, never the command (the file is in the repository). A non-zero
  exit or an unmet criterion is a blocking finding. Bound services without
  `timeout` (absent on macOS): `--max-time`, five tries, `kill`.

Go CLI:

```json
"run": "d=$(mktemp -d) && go build -o \"$d/app\" ./cmd/app && \"$d/app\" --version; s=$?; rm -rf \"$d\"; exit $s"
```

Node service:

```json
"run": "HOST=127.0.0.1 PORT=8137 node server.js & p=$!; s=1; for i in 1 2 3 4 5; do curl -fsS --max-time 2 http://127.0.0.1:8137/health && { s=0; break; }; sleep 1; done; kill $p; exit $s"
```

Python web app:

```json
"run": "PYTHONDONTWRITEBYTECODE=1 python3 -m app --host 127.0.0.1 --port 8137 & p=$!; s=1; for i in 1 2 3 4 5; do curl -fsS --max-time 2 http://127.0.0.1:8137/health && { s=0; break; }; sleep 1; done; kill $p; exit $s"
```

### Landing

A story in its own worktree lands when `sdlc stop` runs there after the retro.

- Where Gate 5 recorded a result for the exact tree that would land, with trunk's
  current commands and thresholds, and the story was not put onto a moved trunk,
  the landing runs nothing again.
- Otherwise it says why and runs `fmt_check`, `lint`, `build`, `test`,
  `coverage`, `mutation` (those set), in that order, on the commit that would
  land. Applies to: a story put onto a moved trunk; a tree Gate 5 did not measure
  (for example a branch carrying a `CODEMAP.md` commit); a tracked file that
  `.gitignore` also matches (list with `git ls-files -ci --exclude-standard`;
  untrack or stop ignoring).
- Reads `commands` and `thresholds` from trunk's committed file; an uncommitted
  edit changes nothing.
- A command passes on exit 0; `coverage` and `mutation` must also print a number,
  and the last must reach its threshold (threshold `0`: no number needed).
- A command may not change what it checks: a tracked file that differs after a
  command ran refuses the landing ([SDLC-E0055](errors.md#sdlc-e0055)).
- An interrupted stop resumes: each passed command is recorded with its tree,
  and the next stop on the same tree skips it (one line) provided trunk commits
  the same command and threshold. Where `coverage` is set, `test` reruns unless
  `coverage` passed too (the run directory does not outlive a stop). A real
  failure clears what was kept.
- A command that is not rerun leaves nothing new: one that reads another's
  output in an ignored path (`dist/`) may read a stale file. Have it make its own
  input.
- Keep commands fast. A session starts `sdlc stop` in the background; where the
  host has none, a person runs it in the worktree. A stop a person runs executes
  the story's code with their privileges: they read the story first.
- With worktrees off there is no landing.

Security: these commands run with the person's permissions and most get no
prompt (`smoke` is covered by the `sdlc start` prompt; `fmt_file` on every
write; `freeze_check` and `test_files` whenever `sdlc freeze` runs; `run` at
Gate 6; the rest at Gate 5). In a repository not written by the person, read its
`commands` first. An agent never edits them.

## `thresholds`

### `thresholds.coverage_min`

- **Type:** number. **Default:** `80`.
- **Effect:** lowest percentage `commands.coverage` may print.
- **Notes:** `0` turns it off; negative is refused (E0045). Empty command: nothing
  to compare. Landing reads it from trunk's committed file.

### `thresholds.mutation_min`

- **Type:** number. **Default:** `70`.
- **Effect:** lowest percentage `commands.mutation` may print.
- **Notes:** as above. With no `mutation` command the default holds nothing.
  Held at Gate 5, at landing, and by the verifier at Gate 6.

```json
"thresholds": { "coverage_min": 85.5, "mutation_min": 0 }
```

## `paths`

### `paths.tests`

- **Type:** object `dirs`, `file_globs`, `name_pattern`. **Default:** by stack.
- **Effect:** a file is a test if `dirs` or `file_globs` matches. Decides what
  the freeze covers, and so what the implementer may never touch. The sdet is
  refused when it writes outside what `paths.tests` describes.
- **Notes:** include everything deciding whether a test passes (golden files,
  snapshots, fixtures, `conftest.py`); a frozen test reading an unfrozen fixture
  can be made to pass by changing the fixture. Change between stories: a file
  that becomes a test mid-story is a test the freeze does not hold, and the next
  gate refuses ([SDLC-E0043](errors.md#sdlc-e0043)).

| Key | Type | Meaning |
| --- | --- | --- |
| `dirs` | list | directories whose every file is a test |
| `file_globs` | list | patterns for test files beside the code |
| `name_pattern` | string | Go regular expression finding a test's name in a test file; read only by `sdlc refreeze` |

By stack, as `init` writes:

| Stack | `dirs` | `file_globs` |
| --- | --- | --- |
| Go | `testdata/` | `*_test.go` |
| Rust | `tests/`, `testdata/`, `fixtures/` | `*_test.rs` |
| Node | `tests/`, `test/`, `__tests__/`, `__snapshots__/`, `__mocks__/`, `__fixtures__/` | `*.test.ts`, `*.test.js`, `*.spec.ts`, `*.spec.js`, `*.snap` |
| Python | `tests/`, `test/`, `fixtures/`, `testdata/` | `test_*.py`, `*_test.py`, `conftest.py` |

`name_pattern` by stack, as the line in the file (JSON writes every backslash
twice):

```text
Go      "name_pattern": "(?m)^func (Test\\w*)\\("
Rust    "name_pattern": "#\\[test\\]\\s*fn (\\w+)"
Node    "name_pattern": "\\b(?:test|it)\\(\\s*['\"](.+?)['\"]"
Python  "name_pattern": "(?m)^\\s*def (test\\w*)\\("
```

- **Left out of the file:** a list is not empty. `dirs` is `tests/`, `test/`;
  `file_globs` is `*_test.go`, `*.test.ts`, `*.spec.ts`, `test_*.py`,
  `*_test.py`, `*Test.java`, `*_spec.rb`. Write `[]` for none.
- **`name_pattern`:** a name is the pattern's first group that matched, or the
  whole match where it has no group. Left out it is empty (as for an unknown
  stack): finds no name, so every correction is refused under (c) and goes to a
  person. A pattern that does not compile is refused when the file is read. A
  frozen file where the pattern finds no name is held only against deletion.
- **Matching `dirs`:** a bare name (`testdata/`, `__snapshots__`) is a directory
  of that name at any depth; a slash at either end changes nothing. A name with
  a slash inside (`src/fixtures`) is that one directory from the root. An entry
  starting `./` matches nothing.
- **Matching `file_globs`:** tried against the whole path and the file's own
  name (`*_test.go` finds `internal/store/x_test.go`).
- **Wildcards:** `*` does not cross `/`; `**` is any number of directories
  (`src/**/*.spec.ts`; `e2e/**`). Case is ignored (`*_test.go` matches
  `Foo_Test.go`).
- Rust: a unit test in a source file under `#[cfg(test)]` is in no test file, so
  the freeze cannot hold it. Acceptance tests go under `tests/`.

```json
"paths": {
  "tests": {
    "dirs": ["tests/", "__snapshots__/", "__mocks__/", "src/fixtures"],
    "file_globs": ["*.test.ts", "*.test.tsx", "*.snap"]
  }
}
```

### `paths.src`

- **Type:** list of paths. **Default:** `init`: Go `cmd/`, `internal/`, `pkg/`;
  Rust and Python `src/`; Node `src/`, `lib/`. Left out: `src/`, `internal/`,
  `pkg/`, `cmd/`, `lib/`.
- **Effect:** the researcher looks there first at Gate 2; the implementer puts
  new code there; the code-reviewer tells a change's code from its tests by it.
- **Notes:** a hint. Nothing refuses a write outside it.

### `paths.conflict_markers_intended`

- **Type:** list of patterns. **Default:** `[]`; `init` does not write it.
- **Effect:** files allowed to carry merge-conflict markers. The commit gate and
  `sdlc stop` refuse a story whose commits add markers elsewhere
  ([SDLC-E0080](errors.md#sdlc-e0080)).
- **Notes:** stricter matching than `paths.tests`: whole path from the
  repository root, exact (`Docs/a.md` is not `docs/a.md`; a bare `testdata` is
  that one path, not a directory anywhere); `**` is a segment of its own
  (`docs/**`, `**/*.patch`). An entry that cannot mean what it says is refused
  ([SDLC-E0045](errors.md#sdlc-e0045)) and `sdlc doctor` names it: empty, starts
  or ends with `/`, or has a backslash, a `..` or a `.` segment. The commit gate
  reads the checkout's file; `sdlc stop` reads trunk's committed one, so to
  exempt a path for a waiting story a person commits the setting on trunk and
  reruns `sdlc stop` in the worktree. `sdlc doctor` prints this checkout's list
  on a `configuration` line.

```json
"paths": {
  "conflict_markers_intended": ["docs/merging.md", "testdata/**", "**/*.patch"]
}
```

## `git`

| Key | Type | Default |
| --- | --- | --- |
| `trunk_branch` | string | `main` (`init`: the branch `origin`'s HEAD names, else `main` or `master` if present, else the current branch) |
| `remote` | bool | `false` |
| `worktrees` | bool | `true` (`init` does not write it) |

### `git.trunk_branch`

- **Type:** string. **Default:** as above.
- **Effect:** the branch stories start from and land on. Called "trunk" in all
  docs.

### `git.remote`

- **Type:** bool. **Default:** `false`.
- **Effect:** `true`: `sdlc start` fetches trunk from `origin` and will not begin
  new work while trunk is behind. The loop never pushes.

### `git.worktrees`

- **Type:** bool. **Default:** `true`.
- **Effect:** `true`: `sdlc start` makes `.sdlc/worktrees/<ID>` on a new branch
  `story/<ID>` cut from the tip of local trunk; the story is worked and committed
  there and lands on trunk by fast-forward. The main checkout keeps its branch and
  files and need not be on trunk. Needs git 2.17+ (`sdlc doctor` says when older).
  `false`: stories are worked in the checkout `sdlc start` runs in, one at a time,
  committed straight to trunk.
- **Notes (false):**
  - start only from a clean trunk: checkout on trunk
    ([SDLC-E0038](errors.md#sdlc-e0038)), nothing uncommitted that belongs to no
    story ([SDLC-E0039](errors.md#sdlc-e0039)); the loop's files under `.sdlc/` and
    the backlog do not count; `smoke` runs on trunk and a failure stops the start
    ([SDLC-E0041](errors.md#sdlc-e0041));
  - the commit gate refuses while `git status --porcelain` shows anything: every
    file under `.sdlc/` (story directory, loop state) is committed or ignored, and
    the commit carries whatever git does not ignore;
  - no landing; nothing reruns the commands;
  - an uncommitted config edit is read at once (one checkout, one file); the
    person commits it, or the next story's commit takes it along;
  - add `/.sdlc/state/` to `.gitignore` before the first story: if trunk tracks
    it, no story can land from a worktree after worktrees are turned back on.
    `sdlc doctor` says so and prints the fix.

```json
"git": { "trunk_branch": "main", "remote": false, "worktrees": false }
```

## `human_gates`

### `human_gates.pre_commit_pause_tiers`

- **Type:** list. **Default:** `["high"]`.
- **Values:** compared without regard to case, and meant to be `low`, `medium`
  or `high`. Nothing validates them: another string is accepted and matches no
  story. `[]` pauses no story for its tier.
- **Effect:** a story whose `risk_tier` (absent: `low`) is listed waits for a
  person's approval before the commit.

### `human_gates.pre_commit_pause_paths`

- **Type:** list of glob patterns. **Default:** `[]`.
- **Effect:** a story whose change touches a matching file waits for approval,
  whatever its tier. A story waits where either list says so.
- **Notes:** patterns are from the repository root with `/`: `*` does not cross
  `/`; `**` is any number of directories; a bare directory (`src/auth`) covers
  everything under it; case ignored. A pattern that cannot mean what it says is
  refused when the file loads ([SDLC-E0045](errors.md#sdlc-e0045)), naming it:
  empty, starts or ends with `/`, backslash, `..` or `.` segment. List the files
  that decide such things and little else; a file nearly every story touches
  pauses nearly every story.

### `human_gates.dor_advocate_check`

- **Type:** bool. **Default:** `false`.
- **Effect:** `true`: Gate 1 waits for the human-advocate's review of the story
  (advisory unless `can_block` is raised). `sdlc review list --gate dor` shows
  `dor  human-advocate  advisory  not reviewed`. A story that changes after the
  advocate read it makes the review stale; the gate waits for a new one.

How a pause works:

- The story reaches Gate 8 and stops, handed to the person. The commit is refused
  naming the tier, or each file with the pattern that matched, until the person
  runs `sdlc approve` (**Who:** person). Approval covers the work as it stands: a
  later change needs approving again.
- Change measure: from where the branch left trunk. Counts its commits, and
  staged, changed, deleted and untracked files. A moved file counts under both
  names.
- **Tiers and paths add up.** Keep `["high"]` and add paths beside it. A release
  older than 0.7.0 ignores `pre_commit_pause_paths`; empty the tiers only when
  every machine runs one that reads the paths.
- **A story cannot remove its own pause.** In a worktree the main checkout's
  lists and the worktree's own copy count together. With worktrees off, the file
  committed when the story started counts as well as the one on disk (narrowing
  takes a commit before the story starts). The landing asks again of a story put
  onto a moved trunk, with trunk's lists added. A configuration or change that
  cannot be read is a pause too, never a commit without one: the refusal says what
  did not read; `sdlc doctor` names the file.
- `sdlc status` says before the commit gate whether it will pause and why. A
  story that passes with no pause gets a `landed_without_pause` event; `sdlc log`
  shows `no pause` for it until a person runs `sdlc ack`. Applies whether or not
  any path is listed.

```json
"human_gates": {
  "pre_commit_pause_tiers": ["medium", "high"],
  "pre_commit_pause_paths": ["src/auth/**"],
  "dor_advocate_check": false
}
```

## `team`

Which agents take part, which can block, instance counts, retries and what the
project manager may ask for. Every agent is on by default, the project manager
included: per story it records the agents needed and the model and effort for
each (the staffing). A change reaches stories started after it is on trunk; a
story under way keeps the file its worktree started with. The story's record
keeps no history of the team; only git's history of `.sdlc/config.json` does.
An agent can write the file between stories when the hook is not holding it: a
person reads any change to `enabled` or `can_block` before committing it.

`sdlc doctor` under `configuration` adds a line per disabled agent, per
`can_block` that differs from its default, per reviewer with more than one
instance, and per `can_block`, `instances` or `max_rounds` set on an agent it
does nothing for. A team at defaults adds none.

### `team.retries`

- **Type:** integer. **Default:** `2`. **Allowed:** `0` to `20`.
- **Effect:** runs of one agent that may fail at a gate (reported with
  `sdlc team failure`) before the story is handed to a person. `0`: at the first
  failure.

### `team.models`

- **Type:** list of strings. **Default:** `["haiku", "sonnet", "opus"]`.
- **Effect:** the model names a staffing may ask for, **lowest first**.

### `team.efforts`

- **Type:** list of strings. **Default:** `["low", "medium", "high", "xhigh",
  "max"]`.
- **Effect:** the effort names a staffing may ask for, **lowest first**.

### `team.effort_ceiling`

- **Type:** string, one of `efforts` exactly. **Default:** `high`, or the last of
  `efforts` where it lists no `high`.
- **Effect:** the highest effort the project manager raises an agent to before
  moving it one step up `models`.

### `team.agents`

- **Type:** object, one entry per agent. **Default:** every agent on; an agent
  with no entry keeps every default.
- **Names:** `project-manager`, `researcher`, `sdet`, `implementer`, `verifier`,
  `bookkeeper`, `architect`, `security`, `red-team`, `perf`, `human-advocate`,
  `code-reviewer`, `test-reviewer`. An agent listed twice is refused.
- **Notes:** a team `sdlc` cannot use (unknown agent, `instances` out of range)
  is refused as [SDLC-E0088](errors.md#sdlc-e0088), listing each problem.

Entry keys:

| Key | Type | Default | Effect |
| --- | --- | --- | --- |
| `enabled` | bool | `true` | `false` takes the agent out of every story |
| `can_block` | bool | `true`: architect, security, perf, verifier, code-reviewer, test-reviewer; `false`: red-team, human-advocate | for a reviewer, whether its block stops the gate |
| `max_rounds` | int, 1+ | `loop.max_review_rounds` | blocks one reviewer may make before the gate goes to its arbiter, and the arbiter's before handover |
| `instances` | int, 1 to 16 | `1` | instances of a reviewer reviewing each gate it reviews |
| `lowest` | object `model`, `effort` | none | floor the project manager may not staff below |
| `bring_back` | list of paths | none | paths that return a code reviewer to a story it was left out of |

`can_block`, `instances` and `max_rounds` do nothing on an agent that reviews
nothing.

**`enabled: false`.** Where the agent does a gate's work, or is the verifier or
code-reviewer, that work is a person's to do by hand and the loop hands the
story over when it reaches the gate. A disabled reviewer of tests, plan or change
is not waited for (test-reviewer disabled: `sdlc freeze` waits for no review).
Project manager disabled: no story is staffed and every enabled agent takes part
in every story.

**`can_block: false`.** The review is advisory: still required, never skipped;
its block does not stop the gate; findings are still closed before the commit.
On the test-reviewer, `sdlc freeze` waits only until it has reviewed. `true`
gives no more than the role has: security blocks only a story recorded
security-sensitive; perf only on a stated budget. On red-team or human-advocate,
`true` makes a block stop the gate. (To make the code-reviewer advisory:
`team.agents.code-reviewer.can_block: false`.)

**`max_rounds`.** Counts only blocks that stop the gate. Each instance counts
its own blocks, and so does its arbiter. A disabled agent has no arbiter: at its
limit the story is handed over.

**`instances`.** The second of `security` is `security-2`, then `security-3`;
each recorded under its own name; the gate waits for each. `sdlc` cannot see that
instances were separate runs (`sdlc trace` shows the run count). Lowering drops
the reviews of removed instances.

**Models, efforts, floors.** Staffing records what is asked for; the environment
can override both and `sdlc` does not observe what a delegation is given. The
first name in each list is the lowest; `sdlc` ranks nothing by name (a list
written highest first allows everything: `sdlc staffing show` prints both lists
in order). Asked-for values are checked against these lists only; a mistyped
name is asked for as typed. `lowest` names a model from `models`, an effort from
`efforts`, or both; an agent without it may be asked for from the first name;
every instance has its role's floor.

**Re-staffing steps.** When an agent's work falls short the project manager
takes the first step that applies and names it as the first word of the
amendment's reason: `check` (give a check it lacked; model and effort stay),
`effort` (one step up `efforts`, no higher than `effort_ceiling`), `model` (one
step up `models`, effort one step lower where `lowest` allows).
`sdlc staffing amend` refuses with [SDLC-E0099](errors.md#sdlc-e0099) a raise of
more than one step up either list, of both at once, or of effort past the
ceiling, naming the step it would take. It does not check `check` or `effort`
came before `model`. A name a list no longer holds after a mid-story edit is not
judged; an agent below a raised `lowest` is judged from it. A lowering is not
limited, nor is `/sdlc:assign` or `sdlc staffing assign` (person's terminal).

**`bring_back`.** Only `security`, `perf`, `human-advocate`, `code-reviewer`.
Paths are files or directories from the repository root with `/`, no patterns;
matched a segment at a time, case-ignored; brings back every instance. A wrong
path loads and matches nothing: `sdlc staffing show` prints paths as read.

**Never left out by the project manager** (while enabled): agents doing a gate's
work, the verifier, the code-reviewer, and security on a story the analysis
recorded security-sensitive. It may leave out: architect (nothing brings it back
at the design review, which has no change to read); perf (only `bring_back`
returns it, so a project with a performance budget lists its hot paths); the
test-reviewer, with a reason (`sdlc freeze` then waits for no review; a staffing
that does not mention it keeps it in).

```json
"team": {
  "agents": {
    "verifier": { "lowest": { "model": "opus", "effort": "high" } },
    "security": { "instances": 2, "bring_back": ["internal/auth/"] },
    "red-team": { "can_block": true },
    "perf":     { "enabled": false }
  }
}
```

## `budget`

Warns, never blocks (a story stopped halfway costs more than the overspend).
Spend is recorded with `sdlc cost add` and shown by `sdlc cost` and `sdlc status`.

### `budget.per_story_usd`

- **Type:** number, US dollars. **Default:** `60`.
- **Effect:** the expected cost of a story. `0` turns the budget off (the total
  is still kept). Negative is refused.

### `budget.alert_fractions`

- **Type:** list of numbers. **Default:** `[0.5, 0.8, 1.0]`.
- **Effect:** shares of the budget at which `sdlc` warns. A warning is printed
  once, by the entry that carries the total past a fraction. The entry that uses
  up the whole budget always says so. `0` never fires; above `1` (such as `1.5`)
  warns once the story is that far over.

### `budget.gate_hours`

- **Type:** object, gate key to hours. **Default:** none; `init` does not write
  it.
- **Allowed keys:** `dor`, `analysis`, `tests_frozen`, `plan`, `design_review`,
  `implementation`, `verification`, `verifier_review`, `code_review`, `commit`,
  `retro`. `0` or absent is off.
- **Effect:** counts the agents' time at work on the gate (the `agents` column
  of `sdlc trace`), not time waiting for a person. Past its number, `sdlc gate`,
  `sdlc review add` and `sdlc status` each print one more line saying so, then do
  what they would have done; the line returns on every such command for the rest
  of the story (silence it: set that gate to `0` or remove it). The overrun is
  noted once on the story's record and `sdlc trace` marks the gate. Never blocks.
- **Errors:** an unknown key, a negative number or a non-number is refused
  ([SDLC-E0045](errors.md#sdlc-e0045)).
- **Reference** (39 stories that built `sdlc`; clock time including idle, so
  generous): median / upper quartile hours: `analysis` 0.27/0.39,
  `tests_frozen` 0.80/1.54, `plan` 0.53/0.94, `design_review` 0.49/0.96,
  `implementation` 0.65/1.32, `verification` 0.52/1.31, `code_review` 0.31/0.99.

```json
"budget": {
  "per_story_usd": 40,
  "alert_fractions": [0.5, 0.9],
  "gate_hours": { "plan": 1, "implementation": 2 }
}
```

## `loop`

Each key is a whole number; `0` turns that limit off (the loop never stops to
ask for that reason); negative is refused.

### `loop.max_review_rounds`

- **Type:** integer. **Default:** `2`.
- **Effect:** blocks one reviewer may make before the gate goes to its arbiter,
  and the arbiter's before the story is handed over. A block that cannot stop
  the gate is not counted. An agent's own `team.agents.<name>.max_rounds` takes
  its place.

### `loop.max_rework_rounds`

- **Type:** integer. **Default:** `3`.
- **Effect:** times one gate may be recorded as failed before handover.

### `loop.max_stop_blocks`

- **Type:** integer. **Default:** `3`.
- **Effect:** times in a row the hook sends a session back to work when it stops
  mid-story with nothing recorded, before handover.

```json
"loop": { "max_review_rounds": 3, "max_rework_rounds": 3, "max_stop_blocks": 3 }
```

## `freeze`

### `freeze.allow_new_test_files`

- **Type:** bool. **Default:** `false`.
- **Effect:** `true`: a second `sdlc freeze` adds the test files written since
  the freeze, and the `no-new-test-after-the-freeze` rule no longer refuses a new
  test file; the implementer, and agents whose own rules allow no test file, are
  still refused. Where the test-reviewer is staffed, an added file is reviewed
  before `sdlc freeze` takes it: the freeze waits until it has approved the test
  files as they now are.
- **Notes:** a new test file is not frozen by being written. Either way the next
  gate refuses while a test file is not held ([SDLC-E0043](errors.md#sdlc-e0043)).
  On: the sdet runs `sdlc freeze` again. Off: the way through is `sdlc refreeze`
  (taken whatever this says) or a person's unfreeze. The setting does not decide
  what the sdet may write (the hook lets it edit a frozen test or add one while
  the freeze stands; nothing counts until `sdlc refreeze` or `sdlc freeze` takes
  it); it decides whether a second `sdlc freeze` extends the freeze and whether
  the rule refuses a new test file to the main session and agents other than
  the sdet. On is a real loosening (a test written after the code can be written
  to pass). It never lets the implementer write one; that is not a setting.

```json
"freeze": { "allow_new_test_files": true }
```

### `freeze.max_corrections`

- **Type:** integer. **Default:** `3`.
- **Effect:** corrections of the frozen tests `sdlc refreeze` takes in one story.
  `0` takes none: every wrong frozen test comes to a person.
- **Notes:** counts every correction over the story's life; `sdlc unfreeze` gives
  none back. The next one past the limit is refused under (e) and the story comes
  to a person as `frozen_test_wrong`. Negative: refused when the file is read.
  A freeze taken by a release older than `sdlc refreeze` kept no copy of the
  acceptance criteria, so a correction is refused under (a): a person lifts the
  freeze with `sdlc unfreeze` and the loop freezes again.

```json
"freeze": { "max_corrections": 1 }
```

## `reviews`

### `reviews.policy`

- **Type:** string, path. **Default:** `REVIEW.md` (`init` writes the file, not
  the setting).
- **Effect:** the review policy every reviewer reads first: which passes to make,
  what counts as important, what is a nit, how many nits (at most five, or the
  policy's lower cap), what not to review.
- **Notes:** relative to the repository root. Refused
  ([SDLC-E0045](errors.md#sdlc-e0045)) where it leaves the repository, has a
  `..`, ends in `/`, or holds white space, a quote, a backslash, a backtick or any
  of `$ ; & | < > ( )`. No file at the path: no policy, reviewers review as
  without one. `sdlc doctor` does not warn about a missing `REVIEW.md`; it warns
  about a missing named file, and where the path is a directory or a link out of
  the repository (counts as no policy). No agent writes the policy while a story
  is worked (rule `review-policy-is-not-edited`) and no story lands a change to
  it. A person commits a change on trunk between stories; a story under way keeps
  the one it started with.

```json
"reviews": { "policy": "docs/review-policy.md" }
```

### `reviews.gate7_advisory`

Removed. Now `team.agents.code-reviewer.can_block`, with the opposite value.
`true` is refused ([SDLC-E0087](errors.md#sdlc-e0087)); `false` is a leftover that
changes nothing and `sdlc doctor` reports.

## `backlog`

### `backlog.path`

- **Type:** string. **Default:** `user_stories.json`.
- **Effect:** the backlog file, relative to the repository root.
- **Notes:** must be inside the repository (committed with the work, protected
  while a story runs); an absolute path or one climbing out with `..` is refused.
  A person moves the file in the same commit, between stories.

```json
"backlog": { "path": "docs/stories.json" }
```

### `backlog.default_maturity`

- **Type:** string. **Default:** `production`. **Allowed:** `poc`, `mvp`,
  `production`.
- **Effect:** the maturity of a story whose own `maturity` is unset. Read once, at
  `sdlc start`, and kept in the story's record: a change reaches later stories.
- **Notes:** any other value (`"POC"`, `""`) is refused: `sdlc doctor` names the
  setting, value and the three allowed; `sdlc start` stops with
  [SDLC-E0004](errors.md#sdlc-e0004).

```json
"backlog": { "path": "user_stories.json", "default_maturity": "mvp" }
```

## `spec`

### `spec.paths`

- **Type:** list of files and directories. **Default:** `["docs/", "spec/",
  "README.md"]`.
- **Effect:** what the researcher reads at Gate 2 before writing. A folder not
  listed is not given to the analysis.

```json
"spec": { "paths": ["docs/", "adr/", "README.md"] }
```

## `consolidate`

### `consolidate.nudge_after`

- **Type:** integer, 0+. **Default:** `3`; `init` does not write the section.
- **Effect:** stories that must have finished since the last
  `/sdlc:consolidate` before `sdlc status` and `sdlc stop` end with a reminder
  line. `0` turns it off; negative is refused.
- **Notes:** a story counts when it finished on a later day than the last
  consolidation; a run of the skill ends the reminder at once.

```json
"consolidate": { "nudge_after": 5 }
```

## `version`

- **Type:** integer. **Default:** `1`.
- **Effect:** the file's format version; leave it. A number above `1`, or `0` or
  less, is refused ([SDLC-E0045](errors.md#sdlc-e0045)); where a newer `sdlc`
  wrote the file, upgrade.

## Environment

Read from the environment Claude Code started in; nothing run inside a session
changes them.

| Variable | Effect |
| --- | --- |
| `SDLC_ENFORCE` | `0` disables every hook rule |
| `SDLC_DEBUG`, `SDLC_DEBUG_FILE`, `SDLC_TRACE` | log what the hook decided and how long it took |
| `SDLC_HOOK_DEADLINE_MS` | shortens the hook's deadline |

### `SDLC_HOOK_DEADLINE_MS`

The hook gives itself 25 seconds to check a call and refuses a call it could not
check in that time. This can only shorten it: a whole number of milliseconds,
above 0 and below 25000. Any other value leaves 25 seconds in force, silently.
Nothing lengthens it. It turns no rule off; it refuses calls that outlast it,
which depends on machine load. For testing the refusal.

## Upgrading from `staffing`

Releases up to 0.5.0 used a `staffing` section and `reviews.gate7_advisory`.
`team` replaced both. A file with either (`staffing` even as `{}`;
`gate7_advisory: true`) is refused by every command that loads it with
[SDLC-E0087](errors.md#sdlc-e0087), naming each old setting and where it went.

| Before | After |
| --- | --- |
| `staffing.enabled: true` | nothing (project manager on by default) |
| `staffing.enabled: false` | `team.agents.project-manager.enabled: false` |
| `staffing.models` | `team.models` |
| `staffing.efforts` | `team.efforts` |
| `staffing.lowest` per agent | `lowest` in that agent's entry |
| `staffing.bring_back` per agent | `bring_back` in that agent's entry |
| `reviews.gate7_advisory: true` | `team.agents.code-reviewer.can_block: false` |
| `reviews.gate7_advisory: false` | nothing (leftover; `sdlc doctor` reports it) |

Delete the whole `staffing` section and the `gate7_advisory` line; keep
`reviews.policy`. **Who:** person edits, on trunk.

1. No `staffing`, `gate7_advisory` false or absent: nothing to edit. The project
   manager, off under the old default, now staffs the next story; to keep it off
   add `"project-manager": { "enabled": false }` to `team.agents`.
2. A story in flight: staffed by the project manager from its next gate; turning
   it off on trunk reaches only later stories.
3. `staffing` or `gate7_advisory: true`: every command refuses (`sdlc stop`
   included) until a person edits the file.
   - Before updating: land what is in flight with the current `sdlc`, edit on
     trunk, commit, then update the command and plugin together.
   - Updated, nothing in flight: edit on trunk, commit.
   - Updated, story in flight: edit and commit on trunk in the main checkout; do
     not edit the worktree's file (it moves the refusal to the landing). In the
     worktree run `git rebase --autostash <trunk>`. Every gate before the commit
     is then refused as trunk moved ([SDLC-E0046](errors.md#sdlc-e0046)): run
     `sdlc escalate trunk_moved --message "config moved on trunk"` (the session
     or the person). The person then runs `sdlc approve <ID>` and, from the main
     checkout, `sdlc start <ID>`.

Never `sdlc init --force` to clear the refusal: it writes the whole `team`
section at defaults. Check with `sdlc doctor`. Update command and plugin
together.

## The contract section

The other half of the contract is prose: a `## SDLC Contract` section in
`CLAUDE.md`, or `AGENTS.md` where the project keeps its instructions there. The
hook does not read it; agents do.

| Part | Read by |
| --- | --- |
| Phase constraints | researcher, sdet, implementer, architect |
| Architecture rules | implementer (when it plans); architect (blocks a plan that breaks one) |
| Test conventions | sdet |
| Code conventions | code-reviewer |
| Domain glossary | researcher, human-advocate (flag a name that does not match) |
| Performance budgets | perf (blocks only when one is breached) |
| Security and data rules | security |

- `sdlc init` appends the section as a template, mostly `TBD`. Each rule is a
  sentence somebody could check against a diff. Keep it under about 150 lines
  (loaded into every session).
- Changed like a setting: on trunk, between stories, with a commit, by a person.
  While a story runs the hook refuses an agent's write to the file
  (`write-protected-path`).
- `sdlc doctor` reports a project with no such section. A plain `sdlc init` does
  not restore it; `sdlc init --force` does and resets settings to defaults, so
  restore `.sdlc/config.json` from git afterwards.
- `/sdlc:consolidate` proposes changes to both halves from repeated retro
  findings and applies only those a person confirms.
