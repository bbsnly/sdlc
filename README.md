# sdlc

[![ci](https://github.com/bbsnly/sdlc/actions/workflows/ci.yml/badge.svg)](https://github.com/bbsnly/sdlc/actions/workflows/ci.yml)
[![coverage](https://codecov.io/gh/bbsnly/sdlc/branch/main/graph/badge.svg)](https://codecov.io/gh/bbsnly/sdlc)
[![license](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![npm downloads](https://img.shields.io/npm/dm/@bbsnly/sdlc?label=npm%20downloads)](https://www.npmjs.com/package/@bbsnly/sdlc)
[![release downloads](https://img.shields.io/github/downloads/bbsnly/sdlc/total?label=release%20downloads)](https://github.com/bbsnly/sdlc/releases)

`sdlc` is a delivery loop for [Claude Code](https://claude.com/claude-code): it
takes one user story at a time through nine gates, and a hook keeps your agent
to every one of them.

## Why

- Failing tests are written from your acceptance criteria and frozen before any
  code exists. The agent that writes the code cannot edit them.
- The plan and the diff are reviewed by agents that never saw the author's
  reasoning.
- The commit comes last, and a refusal always says what to do instead.
- Nothing is pushed. That part stays with you.

## Install

```console
$ npx @bbsnly/sdlc install
```

Then add the plugin, by typing these two commands into Claude Code:

```text
/plugin marketplace add bbsnly/sdlc
/plugin install sdlc@sdlc
```

You need Claude Code 2.1.309 or newer, git 2.17 or newer and Node 18 or newer.

## Quick start

```console
$ cd ~/src/billing
$ sdlc init
```

Write a story with acceptance criteria in `user_stories.json`, and commit the
setup:

```console
$ git add .sdlc user_stories.json CLAUDE.md REVIEW.md
$ git commit -m "Set up sdlc"
```

Then open Claude Code in the project and type:

```text
/sdlc:next
```

## Documentation

- [Getting started](https://github.com/bbsnly/sdlc/blob/main/docs/getting-started.md)
- [Installation](https://github.com/bbsnly/sdlc/blob/main/docs/installation.md)
- [Writing stories](https://github.com/bbsnly/sdlc/blob/main/docs/guides/writing-stories.md)
- [The loop](https://github.com/bbsnly/sdlc/blob/main/docs/the-loop.md)
- [Enforcement](https://github.com/bbsnly/sdlc/blob/main/docs/enforcement.md)
- [Commands](https://github.com/bbsnly/sdlc/blob/main/docs/commands.md)
- [Troubleshooting](https://github.com/bbsnly/sdlc/blob/main/docs/troubleshooting.md)
- [All pages](https://github.com/bbsnly/sdlc/blob/main/docs/README.md)

## Licence

`sdlc` is open-source software under the [MIT licence](LICENSE). To report a
vulnerability, follow [SECURITY.md](SECURITY.md).
