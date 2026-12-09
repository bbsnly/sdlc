# Tuning commands

- [Introduction](#introduction)
- [What each command is for](#what-each-command-is-for)
- [Checking a command](#checking-a-command)
- [Examples by stack](#examples-by-stack)
  - [Go](#go)
  - [Node](#node)
  - [Python](#python)
- [Telling sdlc where tests live](#telling-sdlc-where-tests-live)

## Introduction

The loop does not guess how to build or test your project. It runs the
commands in `.sdlc/config.json`, some by agents and some by `sdlc` itself.
`sdlc init` fills them in from what it finds, and cannot know that you use
`make`.

Each value is a shell command, run from the root of the checkout the story is
worked in. A command left as `""` is skipped. [Configuration](../configuration.md)
lists every key.

## What each command is for

Fill in `test` and `lint` at least.

| Command | What it does |
| --- | --- |
| `test` | runs the whole suite and exits; `sdlc` runs it at Gate 5 |
| `test_files` | runs only the test files a story adds or changes, which `sdlc freeze` expects to fail |
| `build`, `lint`, `fmt_check` | `sdlc` runs them at Gate 5 with `test` |
| `coverage`, `mutation` | run at Gate 5; each prints a percentage as its last number, which must meet `thresholds` |
| `fmt` | the implementer runs it once the frozen tests pass |
| `fmt_file` | the hook runs it on each file an agent writes, with `$FILE` set; it must ignore other file types |
| `smoke` | `sdlc start` runs it in each new worktree; if it fails, the story does not start |

`test` must exit, so never start a watcher, and leave no files behind: a stray
one counts as uncommitted work.

## Checking a command

Edit `.sdlc/config.json`, then run `sdlc doctor`:

```console
$ sdlc doctor
```

It looks up each command's program, so a typo such as `mak test` shows up early.
`doctor` never runs your commands, so run `test` and `lint` by hand too. Then
commit the change: a story reads the committed file, never your working copy.

## Examples by stack

What `init` writes is a good starting point. Change only what differs from what
you run. For Rust, `init` writes `cargo build`, `cargo test`, `cargo clippy` and
`cargo fmt --check`.

### Go

```json
"commands": {
  "build": "go build ./...",
  "test": "go test ./... -count=1",
  "lint": "golangci-lint run",
  "fmt_check": "test -z \"$(gofmt -l .)\""
}
```

### Node

`init` takes each command from the scripts in `package.json`, and the
formatting commands from a `prettier` dependency. A new worktree has no
`node_modules`, so install in `smoke`:

```json
"commands": {
  "smoke": "npm ci && npm run build --silent",
  "test": "npm test --silent",
  "lint": "npm run lint --silent",
  "fmt_check": "npx prettier --check ."
}
```

### Python

`init` writes no `build` or `smoke`. If your tests need packages, create a
virtual environment in `smoke`, and make git ignore `.venv`:

```json
"commands": {
  "smoke": "python -m venv .venv && .venv/bin/pip install --quiet -r requirements.txt",
  "test": ".venv/bin/python -m pytest -q",
  "lint": "ruff check .",
  "fmt_check": "ruff format --check ."
}
```

`init` writes `coverage` only for Go and Python; for Rust and Node it is yours
to write.

## Telling sdlc where tests live

`paths.tests` decides what the freeze covers, and so what the implementer may
never touch. Change it only if your tests, or what they read, live somewhere
`init` did not look. Say a Node project keeps component tests beside the code
as `*.test.tsx`. A list you write replaces what `init` wrote, so repeat the
entries you keep:

```json
"paths": {
  "tests": {
    "dirs": ["tests/", "test/", "__tests__/", "__snapshots__/", "__mocks__/", "__fixtures__/"],
    "file_globs": ["*.test.ts", "*.test.tsx", "*.test.js", "*.spec.ts", "*.spec.tsx", "*.spec.js", "*.snap"]
  }
}
```

Include anything that decides whether a test passes: golden files, snapshots,
fixtures. A frozen test that reads an unfrozen fixture can be made to pass by
changing the fixture. `sdlc freeze` prints every file it froze, so read that
list the first time. Change `paths.tests` between stories, not during one.
[`paths.tests`](../configuration.md#pathstests) has the patterns.
