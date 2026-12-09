# Consolidating retros

- [Introduction](#introduction)
- [Running a consolidation](#running-a-consolidation)
- [Deciding on proposals](#deciding-on-proposals)
- [Committing what changed](#committing-what-changed)
- [The reminder](#the-reminder)

## Introduction

Every story ends with a retro. One retro describes one story. Read a few
together and some things repeat: a reviewer blocking on the same kind of
finding, a gate that always needs a second round, a lesson written down three
times and never acted on.

Consolidating turns what repeats into changes to how your project runs the
loop. The `/sdlc:consolidate` skill reads your finished stories and proposes
changes to the `## SDLC Contract` section of your `CLAUDE.md` and to
`.sdlc/config.json`. It proposes and you decide. Nothing is edited until you
say so.

## Running a consolidation

Run it after a handful of stories, or when the same trouble has come up twice.
Wait until no story is being worked on, then type this in Claude Code:

```text
/sdlc:consolidate
```

Only you can start it. The session reads each finished story's retro in
`.sdlc/stories/<ID>/RETRO.md`, its reviews, and what
[`sdlc log --all`](../commands.md#sdlc-log) says about it. Only what more than
one story shows becomes a proposal. Something seen once is listed as seen once.

Each proposal quotes its evidence and has one target:

| Target | What would change |
| --- | --- |
| contract | a sentence in the `## SDLC Contract` section |
| config | one key in `.sdlc/config.json` |
| plugin | nothing in your project: you get the text of an issue to file |
| you | something you do differently, such as how you write stories |

The proposals are shown in the session and written to
`.sdlc/consolidation-<date>.md`. If nothing repeats, the skill says so and
still writes the file, which is what ends the reminder.

## Deciding on proposals

The session takes the contract and configuration proposals one at a time,
shows you the exact change, and applies it only when you say yes. Each decision
is written back into the proposals file as applied, declined or left as text.
It runs `sdlc doctor` before the first configuration edit and after each, so a
problem is caught at once. [Configuration](../configuration.md) says what each
key does.

A proposal that loosens a check says what would stop being checked, and a
change to who waits for a person before a commit is always shown on its own.

Every line of the contract is read in every session, so a proposal says how long
the section is now and would be after. Past 150 lines it also proposes what to
cut. When you decline a proposal, your reason is kept, and the next run does not
propose the same change again unless a story has finished since.

> [!NOTE]
> If your contract lives in `AGENTS.md`, that is the file the skill edits.

## Committing what changed

The skill leaves everything uncommitted so you can read it first. Commit the
contract and configuration to trunk, the branch finished work lands on, before
the next story starts:

```console
$ git add CLAUDE.md .sdlc/config.json
$ git commit -m "Tighten the contract after consolidating"
```

> [!WARNING]
> Don't skip this commit. A story is worked in a worktree, a second checkout
> cut from what trunk commits, so an edit you have not committed does not reach
> the next story.

Leave the proposals file in `.sdlc/` and keep its name, because the reminder
counts from its date. Committing it is optional: do it on trunk, on its own,
while no story is under way.

## The reminder

When three stories have finished since the last consolidation, `sdlc status`
and `sdlc stop` end with a line suggesting `/sdlc:consolidate`. The number is
[`consolidate.nudge_after`](../configuration.md#consolidate), and `0` turns the
line off:

```json
"consolidate": { "nudge_after": 5 }
```

The line is for you. Nothing else in the loop waits on it.
