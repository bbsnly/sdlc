# CODEMAP

Where things are in this repository, for a reader who cannot guess it from a listing. The table
names every Go package; each section after it names one place that spans files or packages.
How a package behaves is in its doc comment (`go doc ./internal/<name>`) and its code, not here.
List the headings (`grep -n '^## ' CODEMAP.md`) and read the sections for the paths you touch.
They run by theme: a story and its gates, the landing, enforcement, the trace, the build and tests.
A test in `internal/codemap` (`us160_test.go`) holds a section to twelve lines with its heading,
and the file to 350.

## Packages

| Path | What it is | Start at |
| --- | --- | --- |
| `cmd/sdlc` | The binary: a dispatcher that hands the host's profile to `cli` and `hook` | `main.go` |
| `internal/cli` | Every `sdlc` command, the gates and the landing | `root.go` (`New`), `loop.go` |
| `internal/codemap` | The format of a story's stored sections of `CODEMAP.md` | `codemap.go` |
| `internal/config` | Finds the repository and its checkouts, reads `.sdlc/config.json` | `config.go`, `checkout.go` |
| `internal/fsx` | File operations that must be atomic or must not follow a link | `fsx.go` |
| `internal/gitx` | Every git call the binary makes, each with fsmonitor off | `gitx.go`, `landing.go` |
| `internal/hook` | The hook every tool call and event of a session goes through | `hook.go`, `stop.go` |
| `internal/hook/claudecode` | Claude Code's profile: transcripts, a Stop event's task list, whether a call is a subagent's | `transcript.go`, `tasks.go`, `subagent.go` |
| `internal/logging` | The one logger, to stderr or a file | `logging.go` |
| `internal/model` | Stories, gates, the gate record and the agent roster | `model.go` |
| `internal/pathrules` | Turns a path a tool touches into one a rule can judge | `pathrules.go` |
| `internal/plugin` | Reads the plugin; its tests hold the agents and skills | `plugin.go` |
| `internal/policy` | The file-tool rules: who may write where | `policy.go` (`Rules`) |
| `internal/release` | The version, the files that repeat it and the changelog | `release.go` |
| `internal/scaffold` | `sdlc init`: detects the stack and writes the config and contract | `scaffold.go`, `templates/` |
| `internal/sdlcerr` | Every `SDLC-E` code and its fix | `catalogue.go` |
| `internal/shellpolicy` | Reads a shell command for the rules a file tool's path cannot hold | `shellpolicy.go` (`Inspect`) |
| `internal/shellx` | Runs configured commands, each in a process group | `shellx.go` |
| `internal/store` | Everything the loop keeps on disk, and the locks | `store.go` |
| `internal/testenv` | The environment every package's tests run in | `testenv.go` |
| `internal/testscan` | Reads the tests and command tree for the e2e guard and testreport | `commands.go` |
| `internal/testset` | Whether a file is one of the project's tests | `testset.go` |
| `internal/tools/hooktime` | `./task hook-time`: the classifier's time budgets | `main.go` |
| `internal/tools/linkcheck` | `./task linkcheck` and `./task no-internal-docs` | `main.go` |
| `internal/tools/migrationguide` | `./task migration-guide`: a release's migration skeleton | `main.go` |
| `internal/tools/perf` | Times every hook event and command in a sandbox | `main.go` |
| `internal/tools/release` | `./task release-check` | `main.go` |
| `internal/tools/sandbox` | `./task sandbox`: a throwaway project to try sdlc in | `main.go` |
| `internal/tools/testreport` | `./task test-report`: what no e2e test runs | `main.go` |
| `internal/tools/testtime` | Each package's time and the slowest tests from `go test -json` | `main.go` |
| `internal/trace` | A story's `trace.jsonl` | `trace.go` |
| `internal/version` | What build this is | `version.go` |
| `test/checklegs` | Legs of `./task check` run in fixture repositories | `harness_test.go` |
| `test/e2e` | The built binary through the plugin launcher, in real repositories | `e2e_test.go` (`build`) |
| `test/install` | The installers against a local `httptest` mirror | `install_test.go` |

## Where are a story's worktree, claim and checkouts

- The main checkout, found from git's own files: `internal/config/checkout.go`.
- Claims: `<git common dir>/sdlc/claims/<ID>.json`, kept by `internal/store/claim.go`.
- A story's worktree: `.sdlc/worktrees/<ID>`, on branch `story/<ID>`, by
  `internal/store/storyworktree.go`.
- `sdlc start` in a worktree: `internal/cli/storyworktree.go`; what start does: `decideStart`
  in `internal/cli/held.go`; `sdlc release`: `internal/cli/release.go`.
- The git calls that make and remove a worktree: `internal/gitx/worktree.go`.
- The hook's view of the other checkouts: `internal/hook/checkouts.go`, `checkoutset.go`.
- Agents' sandboxes: `<git common dir>/sdlc/sandboxes/<ID>/<agent>`, by `internal/cli/sandbox.go`;
  the hook's side `internal/hook/sandbox.go`, the refusal `internal/shellpolicy/ownrepository.go`.

## Where is a gate's work recorded and forgotten

- `sdlc gate`: `runGate`, `requireEvidence` and `requireUnmoved` in `internal/cli/loop.go`.
- What a gate record forgets: `SetGate`, `Reopen` and `forgetCommit` in `internal/model/model.go`.
- The hook's commit observations: `<git dir>/sdlc/commits/<ID>/<head>`, kept by
  `internal/store/commits.go`, written by `internal/hook/observe.go`.
- Their only reader: `placeCommits` in `internal/cli/commitrange.go`.
- The commit gate's `diff` record: `Numstat` in `internal/gitx/numstat.go`, split by `noteDiff`.
- The one writer of `trunk_tests`: `recordAccepted` in `internal/cli/trunktests.go`.

## Where is the staffing

- The setting: `config.Staffing` in `internal/config/config.go`.
- The record's part: `Record.Staffing`, with `model.Agents`, `Doers` and `NeverLeftOut`.
- The commands, `waited` and `staffTheGate`: `internal/cli/staffing.go`.
- The order an amendment's raise is held to: `restaffing`, `skipped` (the refusal's fix),
  `lastHad` and `effortCeiling` in the same file; the default ceiling is
  `config.DefaultEffortCeiling` in `internal/config/team.go`.
- The steps counted by `sdlc trace --all`: `restaffingsOf` in `internal/cli/trace.go`.
- Who may run which `sdlc staffing` command: `internal/shellpolicy/staffing.go`.
- The agent that records it: `plugin/agents/project-manager.md`.

## Where is it decided which reviews count

- At a gate: `requireReviews` in `internal/cli/review.go`, and `requireFreshReviews` in `loop.go`.
- In `sdlc review list`: the same file.
- Before a `git commit`: `reviewsFresh` in `internal/hook/hook.go`.
- The rule all three read: `Record.StandingReview` and `ArbiterOf` in `internal/model`.
- Whether a gate waits for a reviewer at all: `waited` in `internal/cli/staffing.go`.
- The only writer of `Record.Security`: `sdlc gate analysis pass --security-sensitive`.

## Where is a design review's stamp chosen

- `gateSubject` in `internal/cli/review.go`; the plan's hash by `store.HashArtifact`.
- The findings section a design review leaves out: `internal/cli/plansection.go`.
- The hook's stamped reviews, of the two tree gates only: `stampedReviews` in
  `internal/hook/hook.go`.

## Where is output printed

- What every line `sdlc` prints passes through: `controls` in `internal/cli/terminal.go`.
- A failure's JSON on stdout under `--json`: `executeAt` in `internal/cli/root.go`.

## internal/cli/landing.go: where a finished story lands

- The landing a stop runs: `lander`, entered by `landIfFinished`; the stop's own replay onto a
  trunk that moved: `ontoTrunk`, through `gitx.Replay` in `internal/gitx/replay.go`.
- Beside it in `internal/cli`: `commitcover.go`, `trunktests.go`, `forks.go`.
- Its other git calls: `internal/gitx/landing.go` (sealed reads, `Fingerprint`), `fastforward.go`.
- What it writes on the record: `Record.Replay` (`replay`) with a `replayed` event, the
  `landing` mark, and `trunk_tests` through `recordAccepted`.
- Its tests: `internal/cli/landing_*_test.go`, `internal/gitx/replay*_test.go`,
  `internal/gitx/driver_names*_test.go`, `test/e2e/landing_*_test.go`.

## internal/model: where the landing's marks on the record are

- `Record.Landing` (`landing`, a `Mark`), `Record.Replay` (`replay`, a `Replay`) and
  `Record.TrunkTests` (`trunk_tests`, a `TrunkTests`), all in `internal/model/model.go`.
- Where they are dropped: `forgetCommit` in the same file, and `trunk_tests` also by
  `runUnfreeze` in `internal/cli/freeze.go`.

## Where is CODEMAP.md put on trunk

- The format of a stored set: `internal/codemap/codemap.go`.
- A kept set: `<git common dir>/sdlc/codemap/<ID>.md`, by `internal/store/mapsections.go`.
- The step, run by the stop and by `sdlc remap`: `mapStep` in `internal/cli/codemap.go`;
  `sdlc remap` in `internal/cli/remap.go`.
- The commit of that one file: `CommitFile` in `internal/gitx/commitfile.go`.
- The notice of a map still waiting: `mapsWaiting`, printed by `executeAt` in
  `internal/cli/root.go`.
- Where a kept set is dropped: `withdrawMap` in `internal/cli/codemap.go` and its callers.

## Where are the locks

- Every command that writes: `os.UserCacheDir()/sdlc/locks/`, else `os.TempDir()`, by
  `internal/store/guard.go`.
- The landing lock: the project lock's path with `-landing` added (`LockLandings`, same file).
- Waiting records and what `sdlc status` shows of them: `internal/store/landingqueue.go`.
- The tests' own home and cache directory: `internal/testenv`.
- The one `internal/cli` command that reads the session variable: `staffing.go`.

## Where are process groups and signals handled

- A command's process group: `InGroup` in `internal/shellx/group_other.go` and
  `group_windows.go`; `StopAll` and `Interrupt` in `internal/shellx`.
- The signal handler: `exitOnInterrupt` in `cmd/sdlc/main.go`, then `store.ReleaseHeld`.
- A hook's answer after a panic: `crash` in `cmd/sdlc/main.go`.
- Leaving a worktree before it is removed: `leaveWorktree` in `internal/cli/leave_windows.go`
  and `leave_other.go`.

## Where are the configured commands read

- `sdlc doctor`, which reads each and runs none: `commandChecks` and `runCommandLine` in
  `internal/cli/doctor.go`.
- `fmt_file`: by the hook, outside the classifier.
- `freeze_check`: `internal/cli/freezecheck.go`, from `sdlc freeze` (`freeze.go`).
- `coverage` and `mutation`: only `landingCommands` in `internal/cli/landing.go`; no leg of
  `./task check` runs either.
- `run`: the verifier agent runs it; the Gate 6 pass reads it in `internal/cli/realrun.go`.
- Every one the binary runs goes through `internal/shellx`.
- The `_<setting>` blocks `sdlc init` writes: `internal/scaffold/templates/config.json.tmpl`.

## Where is the shell read, in internal/shellpolicy

- The four readers: `programsAt` (`commands.go`), `splitSegments` and `spacedFields`
  (`shellpolicy.go`), `scanLine` (`named.go`), `plainScan` (`outside.go`).
- More readings: `decode.go`, `wordreading.go`, `script.go`, and the worklist in `readings.go`.
- Git: `gitcalls.go`, `refs.go`. Wrappers such as `env` and `xargs`: `wrappers.go`.
- Other names for git and the command tables: `renamedRuns` and the change walk in
  `failclosed.go`, `tablechanges.go`; glob qualifiers: `configuredrun.go`.
- `find` and globs: `find.go`, `findexpression.go`, `glob.go`.
- A checkout taken away: `takeaway.go`. CDPATH: `cdpath.go`.
- The evasion shapes the repository keeps: the tables in this package's `*_test.go`.

## Where is a path judged inside or outside the project

- File tools: `decide` in `internal/hook/hook.go`, `pathrules.Rel`, and the policy rule
  `write-outside-repository`.
- Shell, the older layer: `State.Resolve` (`onDisk` in `hook.go`), `memo.outside` in
  `internal/shellpolicy/shellpolicy.go`, and `reaches` in `find.go`.
- Shell, the newer layer: `pathQuestion.outside` in `internal/shellpolicy/outside.go`, backed by
  `outsider` in `internal/hook/outside.go`.
- A word in another checkout: `State.Shared`. The two layers are not unified.

## Where are a person's decisions kept from a model

- The slash route: `plugin/hooks/hooks.json` (`UserPromptExpansion`), `internal/hook/slash.go`,
  `internal/hook/typedby.go`.
- The marker check (SDLC-E0079): `internal/cli/inclaudecode.go`, `store.ClaudeCodeMarkers`.
- The shell's refusals: `forgedhook.go`, `claudeconfig.go`, `terminalstart.go` in
  `internal/shellpolicy`; the file-tool rule of the same name first in `policy.Rules`.
- The firmlink: `internal/pathrules/firmlink_darwin.go`.
- The launcher: `plugin/bin/sdlc-hook`, `sdlc-hook.cmd`, with `plugin/checksums.txt`.
- Pages: `docs/enforcement.md`, `docs/claude-desktop.md`.

## Where are the instruction files protected

- Their names: `model.InstructionFiles` and `model.InstructionPaths`.
- The file tools: `policy.ProtectedPaths`; the shell: `protectedShellPaths` and `loopState`.
- Above the project: `internal/shellpolicy/above.go`, and `aboveProject` in
  `internal/hook/claudeconfig.go`.
- What writers fill: `internal/shellpolicy/writers.go`.
- The contract in `AGENTS.md`: `scaffold.writeContract`, `internal/cli/contract.go`,
  `internal/cli/instructions.go`.

## Where is the Stop guard

- The guard: `decideStop` in `internal/hook/stop.go`.
- Its count file: `.sdlc/state/stop-blocks.json`, kept by `internal/store/stop.go`.
- A Stop event's `background_tasks`: read only by `SubagentListed` in
  `internal/hook/claudecode/tasks.go`.
- A stop's own landing, by its lock: `ownStopRuns`, through `store.LandingQueue`.

## Where is an agent or a command listed

No test ties these together; a new agent or command is added to each that applies.

- `model.Reviewers`, and each `Role` in `model.Artifacts`; `policy.IsLoopRole`.
- `shellpolicy.ValueFlags`; `checkPrograms` and `humanDecisionsOn` in `shellpolicy.go`.
- `sdlcCommands` in `internal/shellpolicy/staffing.go`.
- `personsDecisions` in `test/e2e/sandbox_loop_test.go`.
- The agent count in `internal/plugin/plugin_test.go`, `README.md`, `docs/the-agents.md`,
  `docs/the-loop.md` and `docs/installation.md`.

## Where is the agent host still named

- Recording: `internal/hook/trace.go`. The slash route's check: `internal/hook/typedby.go`.
- `internal/shellpolicy`: `forgedhook.go`, `agentenv.go`, `claudeconfig.go`, and
  `checkEnforcement` in `shellpolicy.go`.
- `AgentEnv` and the markers: `internal/store/store.go`.
- The host's own profile: `internal/hook/claudecode`, imported only by `cmd/sdlc`.

## Where is a story's trace written and read

- The file: `trace.jsonl` beside the gate record, by `internal/trace`.
- Recording: `internal/hook/trace.go`; transcripts: `internal/hook/claudecode/transcript.go`.
- `sdlc trace`: `internal/cli/trace.go`, `tracereplay.go`, and `tracefold.go`, which folds the trace
  as it streams.
- A shell record's class: `internal/shellpolicy/classify.go`.
- The turn marks: `.sdlc/state/trace-read.json`; `.sdlc/.gitignore` by `scaffold.IgnoreTraces`.

## Where are Taskfile.yml's check legs

- `check` runs eighteen tasks, `hook-time` last. `sandbox`, `sandbox-remove`, `test-report`
  and `migration-guide` are not legs.
- markdownlint: `.github/tools/markdownlint`, with `.markdownlint-cli2.jsonc`.
- `linkcheck` and `no-internal-docs`: `internal/tools/linkcheck`.
- `release-check`: `internal/release`. `hook-time`: `internal/tools/hooktime`.
- Budgets and the annotation of a failing file: `HOOK_*_BUDGET_MS`, `INIT_BUDGET_MS` and
  `ANNOTATE_AWK` in `vars`.
- The legs' own tests: `test/checklegs`.

## Where is the built binary tested

- The build: `build` in `test/e2e/e2e_test.go`, once per test that calls it.
- The only package that runs the launcher `plugin/bin/sdlc-hook`: `test/e2e`.
- Sandboxes: `newSandbox` in `test/e2e/sandbox_test.go`, made by `internal/tools/sandbox`; a
  person's step: `sandbox.person`.
- The guard that every command ran: `test/e2e/zcommands_test.go`, last by file name, with
  `knownGaps`.
- The test binary run again as sdlc: `cmd/sdlc/testenv_test.go` (`SDLC_TEST_HELPER_MAIN`).
- The hook's stdout, byte for byte: `cmd/sdlc/testdata/hook-replies.golden`.

## Where is the repository's own text held

- Pages against running code: `internal/cli/docs_test.go`, `internal/cli/notcaught_docs_test.go`.
- Agent definitions against `CONTRIBUTING.md` ("Writing an agent"): `contract_*_test.go` in
  `internal/plugin`.
- The runbook's byte cap: `TestTheRunbookFitsWhatCompactionKeeps` in
  `internal/plugin/plugin_test.go`.
- This file's caps: `internal/codemap/us160_test.go`.
- The sleeps allowed in tests: `allowedSleeps` in `internal/testscan/sleeps_test.go`.

## Where is a story's real run held

- The record: `Record.RealRun` (`real_run`), read through `RealRunNow` and `OwesRealRun` in
  `internal/model/model.go`.
- `--real-run` on `sdlc gate`, Gate 6's `## Run` check (`requireRun`), which stories can owe a run
  (`landedForRun`) and `sdlc approve --ran` (`runRan`): `internal/cli/realrun.go`.
- The owed-run listings: `countUnreadDecisions` in `internal/cli/unread.go` for `status.go`, and
  `internal/cli/trace.go` for `trace --all`.
- What an owed run changes elsewhere: a plain approve's fix in `approve.go`, and `promote.go`.
- The hook's refusal of approve: `anywhereChecks` in `internal/shellpolicy/shellpolicy.go`.
