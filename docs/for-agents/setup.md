# Setup

Install, plugin, Claude Desktop, `sdlc init`, existing projects, command
tuning, updating, uninstalling. `person` = a human at the keyboard; an agent
stops and tells the person rather than finding another route.

- [Requirements](#requirements)
- [Installing the command](#installing-the-command)
- [Installing the plugin](#installing-the-plugin)
- [How the plugin finds the binary](#how-the-plugin-finds-the-binary)
- [Claude Desktop](#claude-desktop)
- [`sdlc init`](#sdlc-init)
- [Stack detection and commands](#stack-detection-and-commands)
- [`paths.tests` and `paths.src`](#pathstests-and-pathssrc)
- [Validating commands](#validating-commands)
- [Updating](#updating)
- [Uninstalling](#uninstalling)

## Requirements

| Need | Version |
| --- | --- |
| Claude Code | 2.1.309 or newer (terminal or Claude Desktop Code tab) |
| git | 2.17 or newer; Windows: Git for Windows, WSL not required |
| OS | macOS Apple silicon, Linux, Windows 10+ |
| Node | 18 or newer, only for `npx @bbsnly/sdlc install` |
| Go | 1.26 or newer, only for `go install` or a source build |

- `sdlc` is one file, nothing else to install beside it.
- No prebuilt binary for Intel Mac: installers say so and stop; build with Go.
- Release archives: `sdlc_<version>_darwin_arm64.tar.gz`,
  `linux_amd64.tar.gz`, `linux_arm64.tar.gz`, `windows_amd64.zip`,
  `windows_arm64.zip`. Each holds `sdlc` (`sdlc.exe`), licence, README,
  changelog, and ships with a `.sbom.json`.

## Installing the command

| Route | Command |
| --- | --- |
| npm (all OS) | `npx @bbsnly/sdlc install` |
| Shell (macOS, Linux) | `curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/bbsnly/sdlc/main/install.sh \| sh` |
| PowerShell (Windows) | `irm https://raw.githubusercontent.com/bbsnly/sdlc/main/install.ps1 \| iex` |
| Go | `go install github.com/bbsnly/sdlc/cmd/sdlc@latest` |
| Source | `git clone https://github.com/bbsnly/sdlc && cd sdlc && ./task build && export PATH="$PWD/dist:$PATH"` |

- **Who:** person or agent may run an install command. Adding the plugin is a
  person's (see below).
- Default directory: `~/.local/bin`; Windows `%LOCALAPPDATA%\Programs\sdlc\bin`.
  No privileges requested; `/usr/local/bin` needs `sudo` run by the person.
- Choose a version or directory: `--version X --dir D` on the npm installer,
  or after `sh -s --` on the shell script. All three installers read
  `SDLC_VERSION` and `SDLC_INSTALL_DIR` from the environment; that is how to
  choose with the Windows script.

  ```console
  $ npx @bbsnly/sdlc install --version 0.6.1 --dir ~/bin
  ```

- **Checksums:** the npm installer checks the download against checksums the
  package carries, fixed when the release was built. The shell script checks
  against the release's `checksums.txt`. A mismatch is not installed. Nothing
  of Node stays behind.
- **PATH:** npm and shell installers do not change `PATH`; if the directory is
  not on it, they print the lines to add. The PowerShell script adds its
  directory to the user `PATH`; `$env:SDLC_NO_PATH = '1'` before running leaves
  `PATH` alone. The plugin's hook finds the default directory without
  `PATH`.
- Windows PATH lines the npm installer prints (default directory shown):

  ```powershell
  $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
  $key.SetValue('Path', "$env:LOCALAPPDATA\Programs\sdlc\bin;" + $key.GetValue('Path', '', 'DoNotExpandEnvironmentNames'), 'ExpandString')
  [Environment]::SetEnvironmentVariable('SDLC_PATH_REFRESH', $null, 'User')
  ```

- `go install`: lands in Go's own `bin`; `sdlc version` reports the module
  version, not a release tag.
- Source: `./task check` runs everything CI runs. Use the plugin from the same
  clone with `claude --plugin-dir /path/to/sdlc/plugin`.
- **Check:** open a new terminal, run `sdlc version`. Failure means the
  directory is not on `PATH`.

### By hand

Download the archive and `checksums.txt` from the release
(`https://github.com/bbsnly/sdlc/releases/download/v<version>/`), verify, move
`sdlc` onto `PATH`.

```console
$ grep " ${asset}\$" checksums.txt | shasum -a 256 -c -
```

- `OK` is a good download; anything else, delete the archive, do not run it.
  `sha256sum -c -` where `shasum` is missing.
- macOS: download with `curl`, not a browser (quarantine). Release it with
  `xattr -d com.apple.quarantine sdlc`.
- Windows: compare `(Get-FileHash $asset -Algorithm SHA256).Hash.ToLower()` to
  the `checksums.txt` line for the asset; `Expand-Archive`; move
  `sdlc\sdlc.exe` into a directory on `PATH`.

### Attestation

Archives, `checksums.txt` and both install scripts are attested.

```console
$ gh attestation verify sdlc_0.6.1_darwin_arm64.tar.gz --repo bbsnly/sdlc
$ gh attestation verify install.sh --repo bbsnly/sdlc
```

Fetch a script at the release tag (`.../bbsnly/sdlc/v0.6.1/install.sh`), not
`main`: the tag is what was attested. GitHub's `Source code` archives are not
built by the project, not attested and not in `checksums.txt`.

## Installing the plugin

- **Who:** person only. Typed into Claude Code:

  ```text
  /plugin marketplace add bbsnly/sdlc
  /plugin install sdlc@sdlc
  ```

- The repository is its own marketplace.
- Brings: skills `/sdlc:next` (works a story), `/sdlc:trunk-review`,
  `/sdlc:consolidate`; thirteen agents; the hooks; a slash command for each
  `sdlc` command that is a person's (`/sdlc:approve` and the rest), plus
  `/sdlc:init` and `/sdlc:doctor`.
- Skills start only when typed. In a project not set up for the loop the hook
  applies no rule to a session.
- The agents are not a general review kit. Each is told to work only a gate of
  a story a person started with `/sdlc:next`, and to say so and stop otherwise.
  An instruction, not enforced.
- Skills alone: `npx skills add bbsnly/sdlc` installs the runbook (an Agent
  Skill) only: no command, agents or hook, so nothing is recorded, frozen or
  refused. The `next` skill checks for the command and agents and stops if
  either is missing.

## How the plugin finds the binary

The hook calls `sdlc` on tool calls. Order:

1. `SDLC_BIN`, a full path in the environment Claude Code starts with. Also
   turns the plugin's download off.
2. The plugin's own download: first session after install, it fetches the
   release matching its own version and keeps it. Checked against checksums the
   plugin carries before anything is unpacked; a mismatch is neither installed
   nor run.
3. The `sdlc` on `PATH`, then one in an installer's default directory, on
   `PATH` or not.

- Offline, the download can take about two minutes to give up and is retried
  at each session start until a binary is in place.
- A desktop app keeps the `PATH` it started with. After changing `PATH`, quit
  the app fully and reopen it.
- Reasons and fixes for a failed download:
  [`troubleshooting.md`](../troubleshooting.md).

**No binary found:** nothing is enforced, and the plugin says so.

- `/sdlc:next` says the binary is missing, offers to install it, and does
  nothing else until the person says yes. It does not work the gates by hand.
- The session working a story is told on every tool call. A session starting in
  a project set up for the loop is told once.
- A typed plugin slash command is told it did not run.
- Every other session carries on as if the plugin were absent.

## Claude Desktop

The Code tab runs Claude Code sessions with plugins and hooks; the loop works
as in a terminal.

- **Plugin:** `/plugin` does not add it there. The person uses the plugin
  browser: add marketplace `bbsnly/sdlc`, install `sdlc`. No `sdlc` install is
  needed: the plugin downloads its own binary (see above).
- If the browser cannot add a marketplace, the person puts this in the
  project's settings file, and Claude Code offers the plugin on opening:

  ```json
  {
    "extraKnownMarketplaces": {
      "sdlc": { "source": { "source": "github", "repo": "bbsnly/sdlc" } }
    },
    "enabledPlugins": { "sdlc@sdlc": true }
  }
  ```

- **Setup:** `/sdlc:init`, `/sdlc:doctor`, `/sdlc:next` work as skills; other
  commands (`git commit`, `sdlc story list`) are run by the agent.
- **Person's commands:** seven, typed by the person. The hook runs them before
  anything reaches the model and shows the output. The model cannot start any:
  Claude Code does not offer them to it. `/sdlc:init` and `/sdlc:doctor`
  decide nothing, so a model may run them.

  | Slash command | `!` line (Desktop) | Purpose |
  | --- | --- | --- |
  | `/sdlc:approve` | `!sdlc approve` | approve, `--reject "why"`, record a real run |
  | `/sdlc:unfreeze` | `!sdlc unfreeze` | lift the test freeze |
  | `/sdlc:ack` | `!sdlc ack` | mark the landed-stories log read |
  | `/sdlc:remap` | `!sdlc remap` | put a landed story's `CODEMAP.md` change on trunk, or drop it |
  | `/sdlc:release` | `!sdlc release` | let a story go from the checkout holding it |
  | `/sdlc:promote` | `!sdlc promote` | rework a `poc`/`mvp` story at higher maturity |
  | `/sdlc:assign` | `!sdlc staffing assign` | choose an agent's model |

  Arguments are the command's own; quotes group words and nothing inside is
  run or expanded. Slash commands need `sdlc` 0.5.0 or newer (the plugin's
  download always is).
- **Where the command acts:** the session's directory. Answer a story under
  way from `.sdlc/worktrees/<ID>`: open the session there, or
  `!cd .sdlc/worktrees/AUTH-3 && sdlc approve AUTH-3`. From the main checkout
  the approval is refused (`SDLC-E0050`).
- **Slash command did not run:** the hook runs a typed command only where it
  can tell Claude Code started it for an attended session, read from four
  variables (`AI_AGENT`, `CLAUDE_CODE_EXECPATH`, `GIT_EDITOR`,
  `CLAUDE_CODE_SESSION_ATTENDED`, the last derived from
  `CLAUDE_CODE_CHILD_SESSION` and `CLAUDE_CODE_ENTRYPOINT`). Verified on
  Claude Code 2.1.321 in Claude Desktop; earlier releases untried and may be
  told to update. The hook names the variable. In Desktop a `!` line runs
  directly and needs none. In a terminal a `!` line refuses itself
  (`SDLC-E0079`); use the slash command. A slash command in a session another
  session's tool call started does not run either.
- **Environment editor:** a desktop app does not read the shell profile.

  | Variable | Value | Effect |
  | --- | --- | --- |
  | `SDLC_BIN` | full path of an `sdlc` | hook runs it; download off |
  | `SDLC_DEBUG_FILE` | full path of a file | hook appends a line per call |
  | `SDLC_ENFORCE` | `0` exactly | enforcement off for sessions Desktop starts; slash commands still run; the seven still refuse themselves when a model runs them (`SDLC-E0079`) |

  Never set `AI_AGENT`, `CLAUDE_CODE_EXECPATH` or `GIT_EDITOR=true` in the
  editor: a slash command then answers that it did not run.
- **Person's own terminal:** a window the person opened. One that Claude Code
  or Desktop opened, or a `tmux` session Claude Code started, is not one: the
  seven refuse themselves (`SDLC-E0079`). It has no `sdlc` until installed;
  the plugin's copy is for Claude Code alone.
- **Cowork:** unsupported. It refuses a plugin with a `bin/` directory, turns
  off the shell lines skills use and cannot reach a local git repository.
- **Not protected:**
  - a project not set up for the loop: a session can write Claude Code's own
    configuration under `~/.claude`, this plugin included; in a set-up project
    the write is refused;
  - the agent's shell may find a different `sdlc` from the hook's; update both
    together; `SDLC_DEBUG_FILE` records which one the hook ran;
  - the seven refuse themselves only where Claude Code's environment reaches
    them; a clean-environment start, a program typing a slash command into the
    prompt, or a model session started in its own terminal (`osascript`,
    `socat`) is not always caught. See [`enforcement.md`](enforcement.md).

## `sdlc init`

- **Who:** person or agent (`/sdlc:init`). **Usage:** `sdlc init [--force]
  [--json]`. Run from anywhere in the repository.
- Prints each file as `created` or `kept`, the stack line, then `Next:` steps
  (`sdlc doctor`, edit `user_stories.json`, `/sdlc:next`).

| File | Behaviour |
| --- | --- |
| `.sdlc/config.json` | written, with commands guessed for the stack |
| `.sdlc/templates/story.schema.json` | written |
| `user_stories.json` | written with one example story; an existing backlog is kept |
| `CLAUDE.md` | appends `## SDLC Contract`, rest unchanged; created if absent; printed `CLAUDE.md (appended to)` |
| `REVIEW.md` | written (see [`reviews.policy`](configuration.md#reviewspolicy)); an existing one is kept |
| `.sdlc/.gitignore` | written, not listed; ignores `.sdlc/stories/<ID>/trace.jsonl`; `sdlc` rewrites it at next story start if deleted; empty it to commit traces |

- Never touched: source, tests, build files, CI, the project's own
  `.gitignore`. Never overwritten: a backlog, a filled-in `CLAUDE.md` or
  `AGENTS.md`.
- Second run without `--force` stops (`SDLC-E0003`). `--force` redetects the
  stack and resets every setting to its default; keeps backlog location, trunk
  branch name, a moved review policy, stories, `REVIEW.md` and an existing
  contract section. Refused while a story is worked (`SDLC-E0012`).
- **Commit the setup before the first story:**
  `git add .sdlc user_stories.json CLAUDE.md REVIEW.md && git commit`. A
  worktree is cut from trunk's commits; without it `sdlc start` refuses
  (`SDLC-E0053`).
- Commit later contract and config edits between stories. During a story the
  hook refuses an agent writing `CLAUDE.md` (`write-protected-path`) and the
  config.
- After a story lands, the person commits the backlog (story now `done`) and
  `.sdlc/stories/<ID>/` (record, analysis, plan, reviews, retro). `trace.jsonl`
  and `.sdlc/worktrees/` stay out of git. With worktrees turned off, stories
  are worked in the main checkout, which must be on trunk and clean.
- `sdlc doctor` after `init` (no flags beyond `--json`). It changes nothing;
  prints a fix under each `problem`; `warning` is advice; ends
  `Everything checks out.` when clean, else a count such as
  `1 problem. The fix is above it.` It checks
  that each command's program exists, never runs the commands, and flags a
  command the hook would refuse in a story (such as committing). The `project
  contract` line checks only the heading, so a `TBD` contract passes.

### `AGENTS.md`

- `AGENTS.md` and no `CLAUDE.md`: the contract goes to `AGENTS.md`, no
  `CLAUDE.md` is created (it would hide `AGENTS.md`; Claude Code reads
  `AGENTS.md` only without a `CLAUDE.md`, from 2.1.277). Prints
  `AGENTS.md (appended to)`. Read `AGENTS.md` for every `CLAUDE.md` step.
- Both files, contract in `AGENTS.md`: Claude Code reads `CLAUDE.md` instead.
  `doctor` reports a problem until `CLAUDE.md` has a line `@AGENTS.md` on its
  own, outside any code block. `CLAUDE.local.md` is covered once `CLAUDE.md`
  has the line; with no `CLAUDE.md`, give `CLAUDE.local.md` the line.
- `CLAUDE.md` a link to `AGENTS.md`: `init` appends to `AGENTS.md`, keeps the
  link, prints `AGENTS.md (appended to; CLAUDE.md links to it)`.
- `AGENTS.md` a link to a shared file: `init` writes nothing outside the
  project; it replaces the link with a project file carrying the contract.
- Windows: links need Developer Mode or administrator, and git checks a link
  out as a plain file otherwise; prefer `@AGENTS.md`.
- Whether Claude Code reads `AGENTS.md` is its Project instructions setting
  (`/config`, default reads). In this layout `doctor` adds a
  `project instructions` line checking the person's own settings (a problem if
  changed to skip `AGENTS.md`); it cannot see organisation-managed settings.

### The contract

Keep `## SDLC Contract` under about 150 lines: loaded into every session.
Fields start `TBD`. Rules are checkable sentences.

| Part | Read by |
| --- | --- |
| Phase constraints | researcher, test author, implementer, architect |
| Architecture rules | implementer (plans); architect (blocks a plan that breaks one) |
| Test conventions | test author |
| Code conventions | code reviewer |
| Domain glossary | researcher, human advocate (flags a mismatched name) |
| Performance budgets | performance reviewer (blocks only on a breach) |
| Security and data rules | security reviewer |

Settings hold what a program checks; the contract holds what a reader checks.
Edit it between stories.

## Stack detection and commands

`init` checks marker files at the repository root, in this order, first match
wins. It says `Guessed the commands from a <Stack> project.`

| Stack | Marker |
| --- | --- |
| Go | `go.mod` |
| Rust | `Cargo.toml` |
| Node | `package.json` |
| Python | `pyproject.toml`, `setup.py` or `requirements.txt` |

- More than one stack: the first is used and `init` adds
  `This repository also has <Stack> in it, so check .sdlc/config.json before
  you rely on it.` A Go repo with a front-end `package.json` becomes Go; a
  Python repo with a `package.json` becomes Node.
- None: every command is empty and `init` prints
  `No stack was recognised, so the commands in .sdlc/config.json are empty.`
- Unknown stacks have no `paths.tests.name_pattern`; write one.
- No stack gets `mutation` or `freeze_check`.

Commands written (`""` is skipped):

| Key | Go | Rust | Node | Python |
| --- | --- | --- | --- | --- |
| `smoke` | `go vet ./...` where there is a package | `cargo check --all-targets` | same as `build` | none |
| `build` | `go build ./...` | `cargo build` | `npm run build --silent` | none |
| `test` | `go test ./... -count=1` | `cargo test` | `npm test --silent` | `pytest -q` |
| `test_files` | `go test` over the files' packages | `cargo test --test` per file under `tests/` | `npm test` with the files | `pytest` over the files |
| `lint` | `golangci-lint run` | `cargo clippy --all-targets -- -D warnings` | `npm run lint --silent` | `ruff check .` |
| `fmt` | `gofmt -w .` | `cargo fmt` | `npx prettier --write .` | `ruff format .` |
| `fmt_check` | `gofmt -l .` (must list nothing) | `cargo fmt --check` | `npx prettier --check .` | `ruff format --check .` |
| `fmt_file` | `gofmt -w` on a `.go` file | none | `npx prettier --write --ignore-unknown` | `ruff format` on a `.py` file |
| `coverage` | figure from `test`'s cover profile | none | none | figure from `pytest --cov` data |

- Node reads `package.json`: `build`, `test`, `test_files` and `lint` only where
  a script of that name exists; format from `format` and `format:check`
  scripts, or Prettier where it is a dependency.
- Go and Python: `test` and `coverage` are a pair sharing one suite run. Run by
  a gate, `SDLC_RUN_DIR` is set to a new directory outside the project; `test`
  leaves its coverage data there and `coverage` reads it. By hand each does its
  own work and `coverage` removes its temporary file. Details and the Rust
  (cargo-llvm-cov) and Node (c8) pairs: [`commands.run`](configuration.md#commandsrun)
  section on the run directory. A `coverage` that runs the suite itself still
  works (runs it twice). Go pair:

  ```json
  "test": "if [ -n \"${SDLC_RUN_DIR-}\" ]; then go test ./... -count=1 -coverprofile=\"$SDLC_RUN_DIR/cover.out\"; else go test ./... -count=1; fi"
  ```

- JSON written by `init` spells `&&` as `&&` and `>` as `>`;
  both spellings mean the same JSON string when typed.
- Each value is a shell command run from the root of the checkout the story
  is worked in. Config is edited by the person; during a story the hook refuses
  an agent writing it. A story reads the committed `.sdlc/config.json`, so an
  uncommitted edit reaches no story.
- A key of your own is run by nothing, but agents can read it.

### What each command is for

| Key | Runs |
| --- | --- |
| `test_files` | only the files a story adds or changes: test author at Gate 3, implementer after each plan step; `sdlc freeze` runs it over the new tests, which must all fail. Reads names, one per line, from the file `SDLC_TEST_FILES` names. Empty: test author and implementer use their own runner, and the freeze runs `test` |
| `test` | whole suite, must exit (no watcher): Gate 5 once frozen tests pass; the freeze where `test_files` is empty |
| `build`, `lint`, `fmt_check` | Gate 5 with `test` |
| `coverage`, `mutation` | Gate 5; held to `thresholds`; print the percentage as the last number on stdout |
| `fmt` | implementer, once frozen tests pass |
| `smoke` | `sdlc start`, in the new worktree, before each new story (a resumed story is not held to it); fast; on failure the worktree is removed and the story does not start |
| `fmt_file` | the hook, on every file an agent writes, `$FILE` set; runs for any file type, so it must case-match (`case "$FILE" in *.go) ... ;; esac`; Prettier uses `--ignore-unknown` |
| `freeze_check` | `sdlc freeze`, before freezing; empty until chosen (see [`commands.freeze_check`](configuration.md#commandsfreeze_check)) |

- Gate 5 order: `fmt_check`, `lint`, `build`, `test`, `coverage`, `mutation`
  (those set). A failure, or a figure below its threshold, refuses the gate.
- The verifier (Gate 6) reads that result and reruns commands only where the
  tree changed since. The landing reuses it, and reruns only where the tree to
  land is not the one Gate 5 measured (trunk moved).
- A file a command leaves untracked and not ignored is uncommitted work; the
  commit gate refuses it (`SDLC-E0032`).
- `thresholds` defaults: `{ "coverage_min": 80, "mutation_min": 70 }`. `0` is
  not enforced; a threshold with no command has nothing to compare. With no
  `coverage` command the verifier measures none.
- A new worktree holds only what trunk commits: no `node_modules`, venv or
  generated code. `smoke` runs first there, so it installs what the rest need:
  - Node: `init` writes a build-only `smoke`; use
    `"smoke": "npm ci && npm run build --silent"`. Otherwise the build fails,
    or Node finds the main checkout's `node_modules` from inside
    `.sdlc/worktrees/`.
  - Python: `init` writes no `smoke`:
    `"smoke": "python -m venv .venv && .venv/bin/pip install --quiet -r requirements.txt"`,
    `"test": ".venv/bin/python -m pytest -q"`; git must ignore `.venv`.
  - Go, Rust: work as written. A `go.work` at the main checkout's root takes
    over the build in worktrees beneath it; see
    [`commands.run`](configuration.md#commandsrun) on installing what a
    worktree needs.

## `paths.tests` and `paths.src`

`paths.tests` decides what the freeze covers, hence what the implementer cannot
touch. A file is a test if either `dirs` or `file_globs` matches it. A list
left out gets a default: `dirs` `tests/`, `test/`; `file_globs` `*_test.go`,
`*.test.ts`, `*.spec.ts`, `test_*.py`, `*_test.py`, `*Test.java`,
`*_spec.rb`. `[]` means none; both empty and `sdlc freeze` stops
(`SDLC-E0024`).

| Stack | `dirs` | `file_globs` | `name_pattern` |
| --- | --- | --- | --- |
| Go | `testdata/` | `*_test.go` | `(?m)^func (Test\w*)\(` |
| Rust | `tests/`, `testdata/`, `fixtures/` | `*_test.rs` | `#\[test\]\s*fn (\w+)` |
| Node | `tests/`, `test/`, `__tests__/`, `__snapshots__/`, `__mocks__/`, `__fixtures__/` | `*.test.ts`, `*.test.js`, `*.spec.ts`, `*.spec.js`, `*.snap` | the first name given to `test(` or `it(` (see [`paths.tests`](configuration.md#pathstests)) |
| Python | `tests/`, `test/`, `fixtures/`, `testdata/` | `test_*.py`, `*_test.py`, `conftest.py` | `(?m)^\s*def (test\w*)\(` |

- `name_pattern` is how `sdlc refreeze` finds a test's name; empty finds none,
  so every correction is refused under (c) and comes to the person.
- Anything deciding whether a test passes belongs here: golden files,
  snapshots, fixtures, `conftest.py`. A frozen test reading an unfrozen fixture
  can be made to pass by editing the fixture.
- Rust: a `#[cfg(test)]` unit test inside a source file is in no test file and
  is not frozen. Keep acceptance tests under `tests/`.
- `dirs` entries: `tests/` or `tests` matches a directory of that name at any
  depth; `src/fixtures` or `/src/fixtures/` that one directory from the root
  and everything under it; `./fixtures` matches nothing. A slash at either end
  changes nothing; only a middle slash pins a place.
- `file_globs` are tried against the whole path and the file's own name; `*`
  does not cross `/`; `**` is any number of directories including none;
  matching ignores case.

  | Pattern | Matches |
  | --- | --- |
  | `*.test.ts` | at any depth |
  | `src/*/*.test.ts` | exactly one level below `src/` |
  | `src/**/*.test.ts` | any depth under `src/` only |
  | `e2e/**` | everything under `e2e/` |
  | `conftest.py` | root and every package |
  | `*_test.go` | also `internal/Foo_Test.go` |

- `sdlc freeze` prints each file it froze; check the fixture is listed. It
  sees only files git does not ignore.
- Change `paths.tests` between stories: a file becoming a test mid-story is
  unfrozen and the next gate refuses (`SDLC-E0043`).
- `paths.src` (for example `["cmd/", "internal/", "pkg/"]`) is a hint: the
  researcher looks there first, the implementer puts new code there, the code
  reviewer tells code from tests. Nothing refuses a write outside it.

## Validating commands

1. Edit `.sdlc/config.json` (person; an agent cannot during a story).
2. `sdlc doctor`. A missing program gives
   `problem  commands on PATH     mak is not installed, so test would fail`
   with `fix: install mak, or clear commands.test in .sdlc/config.json`.
3. Run `test` and `lint` by hand once, since `doctor` does not run them.
4. Commit `.sdlc/config.json` to trunk before the next story.

Other `doctor` lines to expect: `warning  run command` when
`commands.run` is unset (the verifier then checks one criterion by hand at
Gate 6; set it to a command that builds the program and drives it as its user
would); `ok  freeze check` when `commands.freeze_check` is unset.

## Updating

- Update the command and the plugin together; mismatched versions may not
  understand each other.
- Command: rerun the installer used. npm: `npx @bbsnly/sdlc@latest install`.
  Windows: close anything running `sdlc.exe` first; a running program cannot be
  replaced, and the installer says so and keeps the old one.
- Plugin (**Who:** person): `/plugin update sdlc@sdlc`, then restart Claude
  Code. Until then it runs the old hooks and nothing says so.
- Confirm with `sdlc version` in a new terminal.
- The marketplace serves the plugin from the default branch, so it may be
  ahead of the newest command release; kept compatible on purpose.
- Breaking releases have guides:
  [0.5.0 to 0.6.1](../migrations/v0.5.0-to-v0.6.1.md),
  [0.6.1 to 0.7.1](../migrations/v0.6.1-to-v0.7.1.md),
  [0.7.1 to 0.8.0](../migrations/v0.7.1-to-v0.8.0.md).

## Uninstalling

- Command: macOS, Linux `rm ~/.local/bin/sdlc`. Windows: delete
  `%LOCALAPPDATA%\Programs\sdlc\bin` and take it off `PATH`; delete it even if
  already off `PATH`, since the hook looks there regardless and runs an `sdlc`
  it finds.
- Plugin (**Who:** person): `/plugin uninstall sdlc@sdlc`.
- A project's `.sdlc/` is the person's; nothing removes it.
