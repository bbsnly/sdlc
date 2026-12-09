# Why was I refused?

- [Introduction](#introduction)
- [Reading a refusal](#reading-a-refusal)
- [Usual reasons](#usual-reasons)
- [Letting the agent find another way](#letting-the-agent-find-another-way)
- [When nothing was refused](#when-nothing-was-refused)

## Introduction

Sooner or later something is refused: a command you typed, or something the
agent tried. A refusal is `sdlc` doing its job, and the message nearly always
names the way through.

The `sdlc` command refuses in your terminal when a step is out of order. And
while a story is worked, a hook checks every file the agent writes and every
shell command it runs.

## Reading a refusal

A refusal from the command has a `why` line, a `fix` line and a code:

```console
$ sdlc start
sdlc: there is no story to start

  why  of 1 story, 0 done and 0 blocked; AUTH-3 is held by another checkout of this repository
  fix  add the next story, or unblock one — "sdlc story list" shows each story's status and what any blocked one is waiting on

  SDLC-E0010  https://github.com/bbsnly/sdlc/blob/main/docs/troubleshooting.md#sdlc-e0010
```

Read the `fix` line first. The code links to its entry in
[Troubleshooting](../troubleshooting.md).

A refusal from the hook appears in the session, in three parts: the rule, then
`Instead:` with the way to get the same thing done, then the rule's name in
square brackets.

```text
the agent that implements a story does not write its tests -- that is the separation the loop is made of. Instead: make the existing tests pass; if they are wrong, say so rather than changing them [implementer-does-not-write-tests]
```

The agent reads the `Instead:` part too, and usually carries on by itself. The
rule's name is a heading in [Enforcement](../enforcement.md).

## Usual reasons

| It says | What to do |
| --- | --- |
| `there is no story being worked on` | Run `sdlc status`, which names the worktree that holds the story, and run the command there. |
| `"AUTH-3" is held by another checkout` | The `why` line names the checkout. Run the command there. |
| `the story's worktree could not be made` | Most often `sdlc init`'s setup was never committed: commit `.sdlc/config.json` and `CLAUDE.md` to trunk, then start again. |
| `design_review is blocked by a reviewer` | Usually nothing: [When a reviewer blocks](when-a-reviewer-blocks.md). |
| `... is a frozen acceptance test` | [When a frozen test is wrong](when-a-frozen-test-is-wrong.md), if it is. |
| `... is protected while a story is being worked on` | Edit that file yourself, between stories. |
| `` `git push` writes refs `` | Push from your own terminal. |

## Letting the agent find another way

Most hook refusals steer the agent and need nothing from you. Don't work around
a rule, and don't ask the agent to. If a rule is wrong for your project, open
an issue, or change the setting behind it between stories.

Some actions are yours alone, and the hook refuses them from any agent. When
the reason begins like one of these, type the command yourself:

| The reason begins | You type |
| --- | --- |
| `an approval is a person's answer` | `sdlc approve` |
| `lifting the test freeze is the move an agent would make` | `sdlc unfreeze --reason "..."` |
| `acknowledging says a person has read what landed on trunk` | `sdlc ack --through <commit>` |
| `ending the iteration before the story's gates have passed` | `sdlc stop` |

If an agent could approve its own work, the gates would mean nothing.
[Approvals](human-approval-gates.md) shows how to answer.

## When nothing was refused

Most rules apply only to the session working a story. In any project set up for
sdlc, a few apply in every session: your seven commands, Claude Code's own
configuration, starting another session and turning enforcement off. With
`SDLC_ENFORCE=0`, or without `.sdlc/config.json`, nothing applies
([Enforcement](../enforcement.md#when-the-rules-apply)).

If it should have refused, run `sdlc doctor` in the story's worktree. It
changes nothing, and a line starting `problem` has its fix beneath it. When the
hook has a fault of its own, it lets the call through and warns the session
with a message that starts `sdlc:`.
[Troubleshooting](../troubleshooting.md#warnings-the-hook-prints) lists them.
