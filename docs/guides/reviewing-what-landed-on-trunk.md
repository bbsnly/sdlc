# Reviewing what landed

- [Introduction](#introduction)
- [Reading the log](#reading-the-log)
- [Reading an entry](#reading-an-entry)
- [Looking at a change](#looking-at-a-change)
- [Reviewing with Claude](#reviewing-with-claude)
- [Marking it read](#marking-it-read)
- [Follow-ups](#follow-ups)

## Introduction

The loop lands a story on trunk, the branch finished work lands on, once every
gate has passed, and nobody has to be watching. `sdlc log` is how you catch up:
it lists the stories that landed since you last looked, the commits each landed
in, and what each went through on the way. Use it after a run nobody watched,
before a release, or when you pick a project up again.

## Reading the log

From your project, run:

```console
$ sdlc log
```

It lists every story committed since the last commit you marked as read, oldest
first. The first time, that is every story. It changes nothing. To look further
back, name a commit with `--since`, or ask for everything:

```console
$ sdlc log --since v0.3.0
$ sdlc log --all
```

## Reading an entry

An entry starts with the range of commits the story landed in, its id and its
title:

```text
b9a9f4e96c93..75ef254ded0b  AUTH-3  Reject expired sessions
```

Rows beneath it say how the story got there:

| Row | What it tells you |
| --- | --- |
| `rounds` | How many rounds of review each gate took. More than one means something was sent back. |
| `blocks` | Which reviewer blocked, at which gate, in which round. |
| `finding` | Each finding, and whether it was fixed, declined or referred to you. |
| `decided` | An implementation decision the loop made, and why. |
| `spent` | What was [recorded as spent](tracking-what-a-story-costs.md). |

Three rows appear only when something unusual happened, and they repay a second
look. `unfrozen` means the freeze on the tests was lifted, with the reason
given. `reopened` means a gate that had passed was opened again. `escalated`
means the story was handed to a person, with the question.

A `range` row means the log is unsure of the range on the first line. Don't
`git revert` the whole range, because other work may sit inside it. Read it
commit by commit.

## Looking at a change

The range is one git understands, so `git diff b9a9f4e96c93..75ef254ded0b` shows the
change. Read it against the story's acceptance criteria: does each criterion
have something behind it, and is there a change none asked for? The story's
documents are in `.sdlc/stories/AUTH-3/`. Open `RETRO.md` first, then `reviews/`.

## Reviewing with Claude

To have Claude read along with you, type this in Claude Code:

```text
/sdlc:trunk-review
```

The session goes through the log story by story, reads each change against its
criteria and retro, and reports what looks right, what deserves a second look
and what to follow up. To start elsewhere, add `since v0.3.0` or `everything`.
It only reads, and marks nothing as read. Only you can start it.

## Marking it read

When you have read up to a commit, run this in a terminal you opened yourself,
or type `/sdlc:ack --through HEAD` in Claude Code:

```console
$ sdlc ack --through HEAD
Acknowledged through 75ef254ded0b. `sdlc log` starts after it.
```

The log now starts after that commit. `--through` has no default, so you always
say how far you read.

> [!WARNING]
> Acknowledging is yours alone. An agent that could run `sdlc ack` would decide
> which stories nobody needs to look at.

If the commit you last acknowledged no longer exists, for example after a
rewrite of history, `sdlc log` [stops and says so](../troubleshooting.md#sdlc-e0047).
Acknowledge a commit the repository has, or read with `sdlc log --all`.

## Follow-ups

A review often ends with a short list: a criterion that deserves another test,
a finding that should not have been declined. Each is a new story. The
`/sdlc:trunk-review` skill drafts them as `blocked` stories and adds nothing
until you say which. To write one yourself, see
[Writing stories](writing-stories.md). Add follow-ups between stories.
