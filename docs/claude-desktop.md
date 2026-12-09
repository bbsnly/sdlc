# Claude Desktop

- [Introduction](#introduction)
- [Installing the plugin](#installing-the-plugin)
- [Setting up a project](#setting-up-a-project)
- [Answering the loop](#answering-the-loop)
  - [When a slash command does not run](#when-a-slash-command-does-not-run)
- [Setting variables](#setting-variables)
- [What is different](#what-is-different)
- [Next steps](#next-steps)

## Introduction

The Code tab of Claude Desktop runs Claude Code sessions, with their plugins
and hooks, so the loop works there as it does in a terminal, even with no
terminal at all. This page covers what changes. Everything else is as
[Getting started](getting-started.md) describes it.

## Installing the plugin

In the Code tab, typing `/plugin` does not add a plugin. Open the plugin
browser instead, add the marketplace `bbsnly/sdlc`, and install the `sdlc`
plugin from it.

You don't need to install the `sdlc` command. The first time a session starts,
the plugin downloads the matching release and checks it. If that fails, the
session tells you why, and [Troubleshooting](troubleshooting.md) lists each
reason.

## Setting up a project

Open a session in your project and type:

```text
/sdlc:init
```

Your agent runs `sdlc init` and shows you what it printed.
[Getting started](getting-started.md#setting-up-a-project) explains the rest.
Where it runs `sdlc doctor`, type `/sdlc:doctor`. Then start the loop:

```text
/sdlc:next
```

## Answering the loop

Some commands are decisions, and decisions are yours. Agents can't run them, so
you type each one as a slash command. Say the loop has handed `AUTH-3` to you
with a question:

```text
/sdlc:approve AUTH-3
```

It runs straight away and shows you the result. Type `/sdlc:next` and the story
carries on. To send the work back instead, saying why, add `--reject "why"`.

Seven commands are yours alone, and [Commands](commands.md) says why. A line
that starts with `!` runs a shell command directly, without the model. Each
command has both forms:

| To | Slash command | `!` line |
| --- | --- | --- |
| approve work or send it back | `/sdlc:approve` | `!sdlc approve` |
| lift the test freeze | `/sdlc:unfreeze` | `!sdlc unfreeze` |
| mark the log of landed stories as read | `/sdlc:ack` | `!sdlc ack` |
| land or drop a story's `CODEMAP.md` change | `/sdlc:remap` | `!sdlc remap` |
| let go of a story | `/sdlc:release` | `!sdlc release` |
| raise a finished story's maturity | `/sdlc:promote` | `!sdlc promote` |
| choose an agent's model | `/sdlc:assign` | `!sdlc staffing assign` |

A story under way is answered from its own worktree. Open a session in
`.sdlc/worktrees/AUTH-3`, or change directory in the same `!` line:

```text
!cd .sdlc/worktrees/AUTH-3 && sdlc approve AUTH-3
```

### When a slash command does not run

If the command says it did not run, see [Troubleshooting](troubleshooting.md).
In Claude Desktop, a `!` line always works. In a terminal, use the slash
command: a `!` line [refuses itself](troubleshooting.md#sdlc-e0079).

## Setting variables

A desktop app does not read your shell's profile, so set variables in Claude
Desktop's local environment editor:

| Variable | Value | Effect |
| --- | --- | --- |
| `SDLC_BIN` | the full path of an `sdlc` | the hook runs it instead of the plugin's download |
| `SDLC_DEBUG_FILE` | the full path of a file | the hook logs each call there, which helps when a command did not run |
| `SDLC_ENFORCE` | `0`, and exactly that | turns enforcement off for the sessions Claude Desktop starts |

Leave `AI_AGENT`, `CLAUDE_CODE_EXECPATH` and `GIT_EDITOR=true` out of the
editor. The hook reads all three to tell a command you typed from a model's,
and with any of them set, a slash command answers that it did not run.

## What is different

- **Your own terminal has no `sdlc`.** The plugin's copy is for Claude Code
  alone. For a terminal you opened yourself, run `npx @bbsnly/sdlc install`.
  A terminal that Claude Code or Claude Desktop opened is not your own: your
  seven commands refuse themselves there.
- **Cowork cannot run the loop.** It refuses this plugin.
- **Update both together.** Your agent's shell may find a different `sdlc`
  from the hook's, so [update them together](installation.md#updating).

## Next steps

- [Getting started](getting-started.md)
- [Approvals](guides/human-approval-gates.md)
- [Why was I refused?](guides/why-was-i-refused.md)
