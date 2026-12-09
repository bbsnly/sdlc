# Approvals

- [Introduction](#introduction)
- [When the loop stops](#when-the-loop-stops)
- [Answering](#answering)
- [What to type](#what-to-type)
- [Approving before the commit](#approving-before-the-commit)
- [Recording a real run](#recording-a-real-run)
- [Acknowledging decisions](#acknowledging-decisions)

## Introduction

The loop does not guess at what you want. When a product question is open, a
reviewer and the work cannot agree, or a risky change is ready to commit, it
hands the story to you and stops.

Nothing has gone wrong. Everything done so far is kept, and the story waits as
long as you need. Only you can answer: `sdlc approve` is one of the commands
that [Commands](../commands.md) lists as yours alone. It also explains what
"your own terminal" means.

## When the loop stops

The last thing the session prints names the story and the kind of question:

```text
AUTH-3  waiting for a person: spec_unclear
  AC-1 says respond 401: with an empty body, or a fixed message?

The iteration has ended. A person reads the work and answers in Claude Code or in their own terminal:
  /sdlc:approve AUTH-3, or sdlc approve AUTH-3
  sdlc approve AUTH-3 --reject "why"
```

An iteration is one run of the session on a story. If the session is long gone,
`sdlc status` lists what is waiting. Each story works in a worktree, a second
checkout git makes for it, so look at the work there:

```console
$ cd .sdlc/worktrees/AUTH-3
$ git diff
```

The plan and every review are in `.sdlc/stories/AUTH-3/` in your project. The
loop asks you only about product decisions. It records its own implementation
decisions in `DECISIONS.md` there.

## Answering

Settle the question first, in the story: edit the criterion in
`user_stories.json`, or add a line to its `decisions`. Agents read the story,
and none of them sees what you typed into the chat. Then answer in your own
terminal, in the story's worktree:

```console
$ sdlc approve AUTH-3
AUTH-3  approved (spec_unclear)
```

Approving means "carry on". To send the work back instead, saying why, add
`--reject`:

```console
$ sdlc approve AUTH-3 --reject "the 401 response still carries a message"
```

To make the loop redo work from an earlier gate, record that gate as failed.
Every gate after it runs again:

```console
$ sdlc gate implementation fail --story AUTH-3 --note "the 401 still has a message"
```

Then type `/sdlc:next AUTH-3` in Claude Code, in your project.

## What to type

| The loop says | You type |
| --- | --- |
| `product_decision`, `spec_unclear`, `design_decision`, `untestable` | settle it in the story, then `sdlc approve AUTH-3` |
| `frozen_test_wrong`, `freeze_broken` | see [When a frozen test is wrong](when-a-frozen-test-is-wrong.md) |
| `review_not_converging` | see [When a reviewer blocks](when-a-reviewer-blocks.md) |
| `gate_failing`, `agent_failed`, `loop_stalled` | read the note or reasons, then approve to try again, or reject |
| `analysis_incomplete` | Gate 2 ended without one of its documents; read the message, then approve to run the gate again |
| `work_by_hand` | the gate's agent is off in your project: approve, do the work, then `sdlc gate <gate> pass --story AUTH-3` |
| `pre_commit_approval` | read the work, then approve or reject |

## Approving before the commit

A story can wait for you at Gate 8, before its commit. `sdlc init` writes this
block into `.sdlc/config.json`:

```json
"human_gates": {
  "pre_commit_pause_tiers": ["high"],
  "pre_commit_pause_paths": [],
  "dor_advocate_check": false
}
```

A story waits when its `risk_tier` is in the list, or when its change touches a
path in `pre_commit_pause_paths`, a glob such as `"src/auth/**"`. Empty lists
pause nothing. [Configuration](../configuration.md#human_gates) has the rest.

Until you approve, nothing commits the story.

## Recording a real run

Some stories ask you to try the real thing after they land, and `sdlc status`
lists them as owed. Record what you ran and what it showed, without secrets:

```console
$ sdlc approve AUTH-3 --ran "ran a request with an expired token; got 401"
```

## Acknowledging decisions

`sdlc log` lists what landed on trunk. After you have read it, mark it read with
`sdlc ack --through HEAD`. [Reviewing what landed](reviewing-what-landed-on-trunk.md)
shows the log.
