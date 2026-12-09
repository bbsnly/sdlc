# sdlc

`sdlc` is a Go CLI and a Claude Code plugin that take one user story at a time through nine
recorded gates. This repository runs the loop on itself, so the released `sdlc` on PATH enforces
the rules while you change the source of the next one.

`./task check` is what CI runs and the only bar that counts. The commands in `.sdlc/config.json`
are the Go subset of it; a change to docs, the npm package, a workflow or an install script also
has to pass the leg of `./task check` that covers it (`markdownlint`, `linkcheck`, `npm-test`,
`actionlint`, `shellcheck`, `powershell`, `release-check`).

## SDLC Contract

<!-- Rules for a story a person works by typing /sdlc:next; nothing here starts the loop or its
     agents. Machine values (commands, thresholds, paths) are in .sdlc/config.json and are
     authoritative; this section holds the rules a script cannot encode. Keep it under ~150
     lines: every line here is loaded into every session. -->

### Phase constraints

- Current phase: released and in use (0.x). What a command prints, its exit code, every
  `SDLC-E` code, the hook's JSON on stdout and the on-disk formats under `.sdlc/` are API: change
  one only when the story says so, and mark the commit breaking (`fix(cli)!:`). `CHANGELOG.md`
  is written when a release is cut, not per story.
- Allowed dependencies: the Go standard library plus what `go.mod` already requires. A new module
  needs a person's decision recorded on the story; small and hand-rolled is preferred, and the
  licence has to pass `./task licenses`. The npm package has no runtime dependencies and keeps none.
- Out of scope unless a story names it: the binary making network calls of its own (only the
  installers and a `git` subprocess touch the network), a stack for `sdlc init` beyond Go, Rust,
  Node and Python, and anything that pushes.
- sdlc is a framework for agents, skills and the loop that manages them, not an integration tool.
  No code writes, checks or calls an outside tool's configuration or API: an agent host's
  settings or hooks, a model provider, a tracker, a forge or an MCP client. A guide says what
  the person sets up by hand. A story does not lift this; only a change to this contract does.

### Architecture rules (the design reviewer blocks on these)

- Dependency direction: `cmd/sdlc` → `cli`, `hook` → `store`, `trace`, `scaffold`, `policy`,
  `shellpolicy`, `testset` → `config`, `model` → `pathrules`, `sdlcerr`, and the leaves
  (`fsx`, `gitx`, `shellx`, `logging`, `version`, `host`, `codemap`). `host` holds the shape
  of a host profile as data and imports nothing of this module. A host's own profile sits at
  the edge in `internal/hook/<host>` (today `claudecode`): only `cmd/sdlc` imports it, outside
  tests, and builds the set it passes to `cli` and `hook`. New code elsewhere names no agent
  host, its files, its variables or its tools; what still does is being moved out, not a
  pattern to follow. `guard` sits between `cli`, `hook` and the layer below: both import it,
  it imports `store`, `policy`, `shellpolicy` and `testset`, and it never imports `cli` or
  `hook`. Never upward, and `cli` and `hook` never import each other. Nothing enforces this
  but review. `internal/release`, `internal/testscan` and `internal/tools` are build tooling
  outside the binary.
- The core is language-neutral and model-neutral: nothing the binary does assumes the project's
  language, build or test tool, and model and effort names are opaque strings from configuration.
  A stack's specifics live in what `sdlc init` writes and in examples for every stack it supports.
- `cmd/sdlc/main.go` stays a dispatcher. Behaviour goes in a package under `internal/`.
- Stdout is a protocol surface: the hook's stdout is JSON that Claude Code parses. Diagnostics go
  through `internal/logging` to stderr or a file, never stdout.
- The hook fails open on its own bugs: a panic still answers `{"continue":true}`. A refusal is a
  decision the code made, never a side effect of a crash.
- Errors: a package whose errors reach a person builds them with `sdlcerr.New` and `WithCause`
  (the linter refuses `errors.New` and `fmt.Errorf` there). A new code goes in
  `internal/sdlcerr/catalogue.go` with a fix, gets a heading in `docs/troubleshooting.md` and in
  `docs/for-agents/errors.md`, and is never reused or renumbered; a dead one is marked retired,
  not deleted. Tests hold the catalogue; a reviewer holds the two headings.
- Every refusal says what to do next, in words a person can act on without reading the source.
- Windows, macOS and Linux are all first class: `filepath` for the disk and slash-separated paths
  inside the loop, platform files as `_windows.go` beside `_other.go`, and a command the tool runs
  goes through `internal/shellx`.
- Package `init()` is on the latency path of every tool call in a user's session; keep work out of it.
- Do-not-touch without a person's say on the story: `.github/workflows/`, `.goreleaser.yml`,
  the version in `plugin/.claude-plugin/plugin.json`, and the checksum pins the installers verify.

### Test conventions (the SDET follows these; the verifier checks them)

- Framework and layout: the standard `testing` package only, no assertion library. Tests sit
  beside the code; `test/e2e` drives the built binary through the plugin launcher in a real git
  repository, and `test/install` runs the installers against a local `httptest` mirror.
- A package whose tests run git or read `SDLC_`, `CLAUDE_` or `GIT_` variables starts with
  `func TestMain(m *testing.M) { os.Exit(testenv.Run(m)) }`. Without it the tests pass or fail by
  the developer's own git configuration.
- Names are sentences that state the behaviour: `TestEveryCodeHasATroubleshootingHeading`.
- Naming: every acceptance criterion's id (`AC-n`) appears in the name of the test that
  covers it, or in a subtest name where the language will not take a hyphen (`AC1`, `AC_1`).
- Determinism: no wall-clock sleeps, no network, fixed seeds, and nothing outside `t.TempDir()`.
- A test that cannot run on one platform skips with the reason; it is not left out by a build tag
  unless the code under test is.
- Before `sdlc freeze`, every new or changed test file passes `commands.lint` and compiles, and
  each new row is seen to fail against the code as it is and to pass against a prototype of the
  behaviour (a shell row in bash and zsh). A row found after the freeze, from design review or
  later, goes in through `sdlc refreeze`; a person is asked only where that refuses.
- Coverage headroom against `thresholds.coverage_min` is measured on the tree being judged, in
  covered and total statements, before a brief quotes it; the one-decimal figure the command
  prints is not a margin.
- A story that changes a command, a gate or a hook decision adds or extends a sandbox test in
  `test/e2e`, and one that drives an outside tool or prints a command a person runs is not done
  until a person has run it once for real; the retro records the run. `CONTRIBUTING.md` says
  how to build a sandbox by hand.
- A new command has a case in `test/e2e` that runs on Windows, or an entry with its reason in
  `knownGaps` (`test/e2e/zcommands_test.go`). Only the Windows CI job sees a miss.
- A file a test writes and then runs is written with `testenv.WriteExecutable`.
- Goldens and pinned text sit in other packages than the code that prints it. Gate 2 lists the
  existing tests the story will break, Gate 3 changes them before the freeze, and the whole suite
  runs before a change to text a user reads is pushed.
- A criterion about what a runbook, an agent or a doc says has no test: the verifier and the
  reviewers read the text. No test reads a document for a sentence: such a row passes on a
  sentence that says the opposite, and breaks at every rewording.
- No Go test reads a documentation page for completeness either: nothing under `docs/`, and not
  `README.md`, `npm/README.md`, `SECURITY.md` or `CONTRIBUTING.md`, is checked for an entry, a
  heading or an example. Tests that pinned them once made the docs impossible to rewrite for
  their readers.

### Code conventions

- A comment says why, and where there was one, names the failure that led to the rule. It does
  not restate the code. Match the density of the file you are in.
- Prose everywhere (comments, docs, messages, errors) is plain British English: behaviour,
  artefact, recognise.
- There are two sets of docs, and `docs/style.md` says how each is written: `docs/` is for a
  person using sdlc, short and friendly after the manner of Laravel's documentation, and
  `docs/for-agents/` is for a coding agent, terse and complete. Neither is for contributors. A
  detail one reader in a hundred needs goes in the agent pages only.
- Text a user reads changes together with both sets of docs; `linkcheck` holds the links. Before
  Gate 6, each sentence the story adds about what a command, a gate or the hook does is tried on a
  built binary, and the docs are searched for the claim that is now false, not only for the old
  name.
- A heading the binary links to keeps its form: `### SDLC-E0053` in `docs/troubleshooting.md` for
  every code, and a heading for every rule in `docs/enforcement.md`.
- Conventional Commits, checked by CI on the subject line. Commits are small and go to trunk.
  After a push, check every workflow on the commit (`gh run list --commit <sha>`), not only `ci`.
- Scout rule: a story leaves what it touches better than it found it. A finding raised in its
  reviews is fixed in the story or declined with a reason on the record, never deferred to a
  follow-up story; a defect noticed in a file the story changes is fixed there too.
- Nothing from `plan/`, and no path from anyone's machine, goes into a tracked file;
  `./task no-internal-docs` refuses it.

### Domain glossary (ubiquitous language)

`docs/the-loop.md` owns the full definitions. The words that get misused:

- gate — one of the nine numbered stages; a gate record key is not a gate (there are eleven keys).
- freeze — the content hashes in `.sdlc/state/tests.lock`; frozen tests are what the implementer
  cannot touch. Only a person unfreezes.
- trunk — the branch named by `git.trunk_branch`; never "main" or "master" in code or messages.
- escalate — hand the story to a person and end the iteration; the story is then `awaiting_human`.
- blocking / advisory — whether a reviewer's `block` stops the gate; an advisory review is still
  required, never skipped.
- a person — whoever is at the keyboard. `approve`, `unfreeze`, `ack` and `remap` are theirs alone;
  a model-driven session that can reach one is a security bug.

### Performance budgets (optional; sdlc:perf blocks only when one is breached)

- Package `init()` across the binary: the budget `./task init-time` enforces (`INIT_BUDGET_MS`
  in `Taskfile.yml`).

### Security and data rules (sdlc:security uses these)

- Data classes present: no personal data and no secrets. The only identifiers stored are the Claude
  Code session id in `.sdlc/state/session` and, in the claim on a story, the path of the checkout
  that holds it.
- `risk_tier: high` only for a story that changes what separates a person from a model
  (`approve`, `ack`, `unfreeze`, the session check) or what gets a binary onto a user's machine
  (`install.sh`, `install.ps1`, `npm/`, `plugin/hooks`, the checksum pins, release or workflow
  files).
- `risk_tier: medium`, where nothing above applies, for anything that touches `internal/hook`,
  `internal/shellpolicy`, `internal/policy`, `internal/pathrules`, the freeze
  (`internal/testset`, `sdlc freeze`) or story-id and path validation in `internal/store`.
- A shell spelling that gets past classification is the most valuable bug here: a change to
  `internal/shellpolicy` comes with the evasions it was tried against. A hole trunk already has
  blocks a story only where the story's criteria or docs say it is closed; Gate 2 lists the
  trunk-shared holes the story closes, and the rest go to the backlog as their own story, with
  the spellings found.

### Story source

- The backlog named by `backlog.path` in `.sdlc/config.json` (schema: `.sdlc/templates/story.schema.json`).
