# Configuration

- [Introduction](#introduction)
- [The file](#the-file)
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
- [Upgrading from the `staffing` section](#upgrading-from-the-staffing-section)

## Introduction

Everything a program can check about your project lives in
`.sdlc/config.json`: the commands that build and test your code, the numbers a
change must meet, which files are tests, and where the loop waits for you.
The rules only a reader can check live in the `## SDLC Contract` section of
your `CLAUDE.md`.

`sdlc init` writes the file with settings that already match your stack, so
most projects change a handful and leave the rest. You edit the file by hand,
on trunk, between stories, and run `sdlc doctor` after every edit. It reads
the file the way the loop will and names anything it cannot use. Then commit
the change before you start the next story, because each story is worked from
what trunk has committed.

A setting you leave out keeps its default, so a short file is a valid one.

## The file

`sdlc init` writes the whole file, with settings that match your stack. Here is
the start of it for a Go project:

```json
{
  "version": 1,
  "backlog": { "path": "user_stories.json" },
  "git": { "trunk_branch": "main", "remote": false },
  "commands": {
    "smoke": "test -z \"$(go list ./...)\" || go vet ./...",
    "build": "go build ./...",
    "lint": "golangci-lint run",
    "fmt": "gofmt -w .",
    "mutation": ""
  },
  "thresholds": { "coverage_min": 80, "mutation_min": 70 }
}
```

Open the file `init` wrote to see the rest. Above each section it also writes a
comment block, in a key that starts with `_`. Those keys are never read, and
you may add notes of your own the same way, at the top level.

The file is plain JSON, so `init` writes `&&` as `\u0026\u0026` and `>` as
`\u003e`. Both mean the same as the plain characters. A Rust, Node or Python
project gets the same file with its own `commands` and `paths`.

> [!WARNING]
> Never edit the file inside a story's worktree. No story lands a change under
> `.sdlc/`, so that story is [refused at landing](troubleshooting.md#sdlc-e0055).

## `commands`

`commands` are the programs that build, test and check your project. The loop
runs them and never guesses at a toolchain. Each is a shell command, run from
the repository root, and a command set to `""` is skipped. `init` fills them in
from your stack and leaves blank those it cannot guess.

> [!WARNING]
> These commands run with your permissions, and most run without a prompt. In
> a repository you did not write, read its `commands` before you work in it.

| Command | What it does | Go | Rust | Node | Python |
| --- | --- | --- | --- | --- | --- |
| `smoke` | runs before each new story, in its worktree (on trunk with worktrees off); a failure stops the start | `go vet ./...`, where the module has a package | `cargo check --all-targets` | as `build`, if there is one | none |
| `build` | builds the project | `go build ./...` | `cargo build` | `npm run build --silent` | none |
| `lint` | checks the code | `golangci-lint run` | `cargo clippy --all-targets -- -D warnings` | `npm run lint --silent` | `ruff check .` |
| `fmt` | formats the project | `gofmt -w .` | `cargo fmt` | `npm run format --silent` or `npx prettier --write .` | `ruff format .` |
| `fmt_check` | fails if anything is unformatted | `test -z "$(gofmt -l .)"` | `cargo fmt --check` | `npm run format:check --silent` or `npx prettier --check .` | `ruff format --check .` |
| `fmt_file` | formats each file an agent writes, in `$FILE` | `gofmt -w "$FILE"` | none | `npx prettier --write --ignore-unknown "$FILE"` | `ruff format "$FILE"` |

For Node, `init` reads your `package.json`. It writes `build`, `test` and `lint`
only where there is a script of that name, and the formatting commands from
your `format` and `format:check` scripts, else from Prettier where it is a
dependency, else not at all. `fmt_file` is written only for Prettier.

Say your project runs everything through `make`:

```json
"commands": {
  "build": "make build",
  "test": "make test",
  "lint": "make lint"
}
```

[Tuning commands](guides/tuning-commands-for-your-stack.md) goes through each
stack in turn.

### `commands.test`

The whole test suite, which exits when it is done. `sdlc` runs it when
the implementation is recorded as done at Gate 5, and again at landing if
needed. `init` writes a command that runs `go test ./... -count=1` for Go,
`cargo test` for Rust, `npm test --silent` for Node, if you have a `test`
script, and `pytest -q` for Python.

For Go and Python the command also saves coverage data in `SDLC_RUN_DIR`, a
fresh directory `sdlc` makes for each run and removes afterwards. That lets
`coverage` read a figure without running the suite twice. Run by hand, without
the variable, each command works alone.

### `commands.test_files`

Runs only the test files a story adds or changes, whose names `sdlc` lists in
the file `SDLC_TEST_FILES`, one to a line. The test author, the test reviewer
and the implementer use it for quick feedback, and `sdlc freeze` runs it before
it freezes. `init` writes it for every stack it knows, for Node only with a
`test` script. Left empty, `sdlc freeze` runs `test` in its place.

Read `.sdlc/stories/AUTH-3/freeze-run.log` after you change it. A wrong command
is hard to spot, because the freeze expects new tests to fail.

### `commands.coverage` and `commands.mutation`

Each prints a percentage as the last number on standard output. `sdlc` compares
it with the matching [threshold](#thresholds). `init` writes `coverage` for Go
and Python, and no `mutation` for any stack.

Leave nothing behind in the project, such as a profile file: git sees it as
uncommitted work and the commit gate refuses.
[Tuning commands](guides/tuning-commands-for-your-stack.md) has examples for
every stack.

### `commands.freeze_check`

Empty by default. A command that `sdlc freeze` runs before it freezes, with the
new test files named in `SDLC_FREEZE_FILES`, one to a line. Use it to catch what
your CI would refuse in a test file, such as formatting or a secret, while the
test author can still fix it. An exit of 0 passes.

Use your formatter's checking mode, never the one that writes.

### `commands.run`

Empty by default, and `init` never writes it, because only you know how your
program is used. It starts the program as its user would and calls it. Where it
is set, the verifier runs it at every Gate 6 and reports what it showed for each
acceptance criterion.

A good `run` builds into a temporary directory, binds anything it serves to
`127.0.0.1`, stops what it started, and takes credentials from the environment.
Two examples. For Go, build a command-line tool and call it:

```json
"run": "d=$(mktemp -d) && go build -o \"$d/app\" ./cmd/app && \"$d/app\" --version; s=$?; rm -rf \"$d\"; exit $s"
```

For Node, start the service, call it, then stop it:

```json
"run": "HOST=127.0.0.1 PORT=8137 node server.js & p=$!; s=1; for i in 1 2 3 4 5; do curl -fsS --max-time 2 http://127.0.0.1:8137/health && { s=0; break; }; sleep 1; done; kill $p; exit $s"
```

## `thresholds`

The percentages a change must reach, checked at Gate 5, at landing and by the
verifier.

### `thresholds.coverage_min`

The lowest percentage `commands.coverage` may print. Default `80`.

### `thresholds.mutation_min`

The lowest percentage `commands.mutation` may print. Default `70`. With no
`mutation` command there is nothing to compare, so it checks nothing.

`0` turns a threshold off, and `85.5` is a valid value. Lowering one lets
weaker work through.

## `paths`

`paths` tells the loop which files are tests and which are source.

### `paths.tests`

Which files are tests, and so what the freeze covers. A file is a test if
`dirs` or `file_globs` matches it. `init` fills all three keys in for your
stack.

| Key | What it does |
| --- | --- |
| `dirs` | directories whose every file is a test |
| `file_globs` | patterns for test files that sit beside the code |
| `name_pattern` | a regular expression that finds a test's name, used by `sdlc refreeze` |

| Stack | `dirs` | `file_globs` |
| --- | --- | --- |
| Go | `testdata/` | `*_test.go` |
| Rust | `tests/`, `testdata/`, `fixtures/` | `*_test.rs` |
| Node | `tests/`, `test/`, `__tests__/`, `__snapshots__/`, `__mocks__/`, `__fixtures__/` | `*.test.ts`, `*.test.js`, `*.spec.ts`, `*.spec.js`, `*.snap` |
| Python | `tests/`, `test/`, `fixtures/`, `testdata/` | `test_*.py`, `*_test.py`, `conftest.py` |

Anything that decides whether a test passes belongs here, not only test files:
fixtures, golden files, snapshots. A frozen test that reads a fixture nobody
froze can be made to pass by changing the fixture.

```json
"paths": {
  "tests": {
    "dirs": ["tests/", "__snapshots__/", "src/fixtures"],
    "file_globs": ["*.test.ts", "*.test.tsx", "*.snap"]
  }
}
```

A bare name in `dirs` matches a directory of that name at any depth. A name
with a slash inside, such as `src/fixtures`, is that one directory from the
root. In `file_globs`, `*` stays within a directory and `**` crosses them. [Tuning commands](guides/tuning-commands-for-your-stack.md#telling-sdlc-where-tests-live)
has more.

> [!WARNING]
> A Rust unit test inside a source file, under `#[cfg(test)]`, is in no test
> file, so the freeze cannot hold it. Put acceptance tests under `tests/`.

### `paths.src`

Where production code lives. `init` writes `cmd/`, `internal/` and `pkg/` for
Go, `src/` for Rust and Python, and `src/` and `lib/` for Node. It is a hint
for the researcher and the code reviewer, and nothing refuses a write outside
it.

### `paths.conflict_markers_intended`

Files that hold the markers of a merge conflict on purpose, such as a document
showing what one looks like. The commit gate refuses conflict markers anywhere
else. Empty by default, and `init` does not write it.

```json
"paths": {
  "conflict_markers_intended": ["docs/merging.md", "testdata/**", "**/*.patch"]
}
```

## `git`

`git` says which branch is trunk (the branch finished work lands on) and
whether each story gets a worktree (a second checkout git makes for it) of its
own.

### `git.trunk_branch`

The branch stories start from and land on. Default `main`.

### `git.remote`

Default `false`. With `true`, `sdlc start` fetches trunk from `origin` and will
not begin new work while trunk is behind. The loop never pushes.

### `git.worktrees`

Default `true`, and `init` does not write it. Each story is worked in its own
worktree under `.sdlc/worktrees/` on a branch `story/AUTH-3`, so your checkout
is left alone. With `"worktrees": false`, stories are worked in your checkout,
one at a time, and committed straight to trunk.

With worktrees off, a story starts only from a clean trunk, `smoke` runs on
trunk itself, and the story's commit takes everything git does not ignore. Add
`/.sdlc/state/` to your `.gitignore` before the first story.
[The loop](the-loop.md#several-stories-at-once) covers working several stories
at once.

## `human_gates`

`human_gates` decides where the loop waits for you.

### `human_gates.pre_commit_pause_tiers`

The risk tiers whose stories wait for your approval before they are committed:
any of `low`, `medium` and `high`. Default `["high"]`. A story's tier is its
`risk_tier` in the backlog.

### `human_gates.pre_commit_pause_paths`

Patterns for files, from the repository root. A story whose change touches a
match waits for your approval, whatever its tier. Default `[]`. A story waits
where either list says so.

### `human_gates.dor_advocate_check`

Default `false`. With `true`, the human advocate also reads each story at
Gate 1, before any work starts.

To see the medium stories as well, and anything that touches authentication:

```json
"human_gates": {
  "pre_commit_pause_tiers": ["medium", "high"],
  "pre_commit_pause_paths": ["src/auth/**"],
  "dor_advocate_check": false
}
```

[Approvals](guides/human-approval-gates.md) shows what the pause looks like and
how to answer it.

## `team`

`team` says which agents take part, which of them can block a gate, and which
models they may be asked for. Every agent is on by default.
[Agents](the-agents.md) describes each one.

### `team.retries`

How many times a run of one agent may fail at a gate before the story is handed
to you. Default `2`, from `0` to `20`.

### `team.models` and `team.efforts`

The model and effort names the project manager may ask for, lowest first.
Defaults `["haiku", "sonnet", "opus"]` and
`["low", "medium", "high", "xhigh", "max"]`. They are the names your Claude
Code takes, and `sdlc` checks what is asked for against these lists only.

### `team.effort_ceiling`

The highest effort the project manager raises an agent to before it moves the
agent up to the next model. Default `high`.

### `team.agents`

One entry for each of the thirteen agents: `project-manager`, `researcher`,
`sdet`, `implementer`, `verifier`, `bookkeeper`, `architect`, `security`,
`red-team`, `perf`, `human-advocate`, `code-reviewer` and `test-reviewer`. An
agent with no entry keeps every default. Each entry takes these keys:

| Key | Default | What it does |
| --- | --- | --- |
| `enabled` | `true` | `false` takes the agent out of every story |
| `can_block` | `true`, except `red-team` and `human-advocate` | for a reviewer, whether its block stops the gate |
| `instances` | `1` | how many instances of a reviewer review each gate, from `1` to `16` |
| `max_rounds` | `loop.max_review_rounds` | how many blocks that stop the gate one reviewer may make before the gate goes to its arbiter, and how many the arbiter may make before the story comes to you |
| `lowest` | none | the lowest model and effort the project manager may ask for |
| `bring_back` | none | paths that return a code reviewer to a story it was left out of |

Here the red team can stop a gate, security reviews twice, the performance
reviewer is off and the verifier is never asked for less than `opus`:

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

> [!WARNING]
> Two settings loosen the loop: `enabled` set to `false` takes an agent out of
> every story, and `can_block` set to `false` lets a gate pass over that
> reviewer's block. `sdlc doctor` lists each one you have changed.

`max_rounds` counts only blocks that stop the gate, so it does nothing on an
advisory agent. Disable an agent that does a gate's work, and you do that gate
yourself. [Agents](the-agents.md#changing-the-team) walks through an example.

## `budget`

What one story is expected to cost. A budget warns and never stops a story.
[Tracking cost](guides/tracking-what-a-story-costs.md) shows the warnings.

### `budget.per_story_usd`

The expected cost of one story, in US dollars. Default `60`. `0` turns the
budget off.

### `budget.alert_fractions`

The shares of the budget at which `sdlc` warns you. Default `[0.5, 0.8, 1.0]`.

### `budget.gate_hours`

Optional. Hours of the agents' time a gate may
take before `sdlc` says so, by gate key. `sdlc trace <ID>` shows how long each
gate took in one of your own stories.

```json
"budget": { "per_story_usd": 40, "gate_hours": { "plan": 1, "implementation": 2 } }
```

## `loop`

How long the loop keeps trying before it hands the story to you. Each setting
is a whole number, and `0` turns that limit off.

### `loop.max_review_rounds`

How many times one reviewer may block a gate before it goes to an arbiter, and
how many times the arbiter may before the story comes to you. Default `2`. A
block that cannot stop the gate is not counted, and an agent's own `max_rounds`
takes its place.

### `loop.max_rework_rounds`

How many times one gate may be recorded as failed before the story comes to
you. Default `3`.

### `loop.max_stop_blocks`

How many times in a row the hook sends a session back to work after it stops
mid-story with nothing recorded. Default `3`.

A higher limit lets the agents try for longer before you hear of it, and costs
the extra rounds.

## `freeze`

`freeze` changes what the test freeze allows.

### `freeze.allow_new_test_files`

Default `false`. With `true`, a second `sdlc freeze` adds test files written
since the first, and the hook stops refusing a new test file. The implementer is
still refused. Turning this on is a real loosening, because a test written
after the code can be written to pass.

### `freeze.max_corrections`

How many corrections of the frozen tests `sdlc refreeze` takes in one story.
Default `3`. With `0`, every wrong frozen test comes to you.

## `reviews`

### `reviews.policy`

The review policy every reviewer reads first, relative to the repository root.
Default `REVIEW.md`, which `init` writes. Name this setting only to keep the
file somewhere else, such as `docs/review-policy.md`.

## `backlog`

### `backlog.path`

The backlog file, relative to the repository root and inside it. Default
`user_stories.json`. Move the file in the same commit as the setting, between
stories. [Writing stories](guides/writing-stories.md) says what goes in it.

### `backlog.default_maturity`

The [maturity](the-loop.md#maturity) of a story that sets none: `poc`, `mvp` or
`production`. Default `production`. A story reads it once, when it starts.

```json
"backlog": { "path": "user_stories.json", "default_maturity": "mvp" }
```

## `spec`

### `spec.paths`

The files and directories the researcher reads at Gate 2 before it writes
anything. Default `["docs/", "spec/", "README.md"]`. A folder of specifications
that is not listed is not read, so add yours if it has another name.

## `consolidate`

### `consolidate.nudge_after`

How many stories must finish after your last `/sdlc:consolidate` before
`sdlc status` and `sdlc stop` remind you to run it. Default `3`, and `0` turns
the reminder off. `init` does not write it.

[Consolidating retros](guides/consolidating-what-the-retros-say.md) explains
the skill.

## `version`

The version of the file's format, which is `1`. Leave it alone. A release
that meets a newer number refuses the file rather than misread it, and the fix
is to upgrade `sdlc`.

## Upgrading from the `staffing` section

Releases up to 0.5.0 had a `staffing` section and a `reviews.gate7_advisory`
setting. `team` replaced both, and `sdlc` refuses a file that still has either.
Move each setting on trunk, then delete the old one:

| Before | After |
| --- | --- |
| `staffing.enabled: false` | `team.agents.project-manager.enabled: false` |
| `staffing.models` | `team.models` |
| `staffing.efforts` | `team.efforts` |
| `staffing.lowest` for an agent | `lowest` in that agent's entry |
| `staffing.bring_back` for an agent | `bring_back` in that agent's entry |
| `reviews.gate7_advisory: true` | `team.agents.code-reviewer.can_block: false` |

`staffing.enabled: true` and `reviews.gate7_advisory: false` need no
replacement. Delete them.
