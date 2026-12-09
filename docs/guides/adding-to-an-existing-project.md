# Adding sdlc to an existing project

- [Introduction](#introduction)
- [Running `sdlc init`](#running-sdlc-init)
- [Projects with an AGENTS.md](#projects-with-an-agentsmd)
- [Committing the setup](#committing-the-setup)
- [Filling in the contract](#filling-in-the-contract)
- [Your existing tests](#your-existing-tests)
- [Choosing the first story](#choosing-the-first-story)

## Introduction

When a repository already has code, tests and a `CLAUDE.md`, it is fair to ask
what a new tool will touch. `sdlc init` adds a few files and appends one
section to your `CLAUDE.md`. It never changes your code, tests, build or
`.gitignore`, and never overwrites a file you wrote. Install the command and
the plugin first: [Installation](../installation.md).

## Running `sdlc init`

From anywhere inside the repository, run `sdlc init`, or type `/sdlc:init` in
Claude Code:

```console
$ sdlc init
Set up sdlc in /home/<user>/src/billing

  created  .sdlc/config.json
  created  .sdlc/templates/story.schema.json
  created  user_stories.json
  created  CLAUDE.md (appended to)
  created  REVIEW.md

Guessed the commands from a Go project.
```

`init` keeps any `user_stories.json` and `REVIEW.md` you already have, and
creates `CLAUDE.md` if it is missing.

The last line names the stack: Go, Rust, Node or Python. With more than one in
the repository, `init` takes the first in that order and warns you. With none,
the commands stay empty. Check `.sdlc/config.json`, and see
[Tuning commands](tuning-commands-for-your-stack.md) to change them.

Then run `sdlc doctor`. It prints the fix beneath each problem.

## Projects with an AGENTS.md

With an `AGENTS.md` and no `CLAUDE.md`, `init` appends the contract to
`AGENTS.md` and creates no `CLAUDE.md`. Claude Code (2.1.277 or later) reads
`AGENTS.md` only when there is no `CLAUDE.md`, so a new one would hide yours.
Read `AGENTS.md` wherever this guide says `CLAUDE.md`. If Claude Code ignores
the file, check its Project instructions setting with `/config`.

With both files and the contract in `AGENTS.md`, Claude Code reads `CLAUDE.md`
instead. Add the line `@AGENTS.md` to `CLAUDE.md`, on its own and outside any
code block, and `sdlc doctor` is satisfied.

## Committing the setup

Commit what `init` wrote before the first story:

```console
$ git add .sdlc user_stories.json CLAUDE.md REVIEW.md
$ git commit -m "Set up the sdlc loop"
```

> [!WARNING]
> Don't skip this. Each story is worked in a worktree, a second checkout git
> cuts from trunk (the branch finished work lands on). What you have not
> committed is not there, and `sdlc`
> [refuses to start](../troubleshooting.md#sdlc-e0053) until you have.

Commit later changes to the contract or `.sdlc/config.json` between stories.

## Filling in the contract

Open `CLAUDE.md` and find `## SDLC Contract`. It is where you tell the agents
what good looks like here. Settings hold what a program can check; the
contract holds what only a reader can.

The architecture rules matter most: the architect blocks a plan that breaks
one. They are what you say in code review. Write each as a sentence somebody
could check against a diff:

```markdown
- Dependency direction: `internal/billing` imports nothing under `internal/http`.
- Do-not-touch areas: `internal/ledger/` needs a person before any change.
```

After them come the test conventions and a glossary. Keep the section under
about 150 lines, since every session reads it. Edit it between stories: agents
cannot write `CLAUDE.md` while a story runs.

## Your existing tests

Your tests stay as they are. At Gate 5 the loop runs your whole suite, so every
existing test has to pass.

The loop also needs to know where tests live, so it can freeze a story's new
ones. `init` fills in `paths.tests` for your stack. If your tests or fixtures
live elsewhere, change it as [Tuning commands](tuning-commands-for-your-stack.md)
shows.

## Choosing the first story

Pick something small, whose result you could observe from outside: a response,
a returned value, a stored record. [Writing stories](writing-stories.md) has
patterns, and [Getting started](../getting-started.md#running-the-story) shows
what you will see.
