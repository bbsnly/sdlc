# Stopping and resuming a story

- [Introduction](#introduction)
- [Picking a story up again](#picking-a-story-up-again)
- [Putting a story down](#putting-a-story-down)
- [Taking over from the loop](#taking-over-from-the-loop)
- [Moving a story to another checkout](#moving-a-story-to-another-checkout)
- [Abandoning a story](#abandoning-a-story)

## Introduction

A story does not have to be finished in one sitting. Sessions end and laptops
close, and nothing is lost: everything the loop knows is on disk. You can leave
a story at any gate and pick it up tomorrow, in a new session.

Each story works in a worktree of its own, a second checkout at
`.sdlc/worktrees/AUTH-3`. Its code and its test freeze stay there while it is
down. Its documents, the plan, the reviews and the retro, are in
`.sdlc/stories/AUTH-3/` in your project.

## Picking a story up again

Open Claude Code in your project and name the story:

```text
/sdlc:next AUTH-3
```

The loop finds the first gate that has not passed and carries on. Name the
story: a plain `/sdlc:next` in a new session starts the next `ready` story
instead. The id is not needed in the session still working the story, or in one
opened in its worktree.

If you don't remember which story was under way, `sdlc status` shows it on the
`held` line. A story listed under `waiting` was handed to you with a question
and will not start until you [answer it](human-approval-gates.md).

To look before you carry on, run `sdlc start AUTH-3`. It lists every gate the
story has reached with its outcome, as `dor  pass` or `design_review  fail`.

## Putting a story down

To close a session or shut the laptop, do nothing. To put a story down on
purpose, run `sdlc stop` in a terminal you opened yourself, from the story's
worktree:

```console
$ cd .sdlc/worktrees/AUTH-3
$ sdlc stop
Stopped the iteration on AUTH-3. Nothing was recorded; `sdlc start` picks it up again.
```

An iteration is one run of the session on a story. Stopping ends it and
changes no gate.

> [!WARNING]
> Once every gate has passed, `sdlc stop` in the worktree does not put the story
> down. It lands the story on trunk, the branch finished work lands on.

To keep a finished story off trunk for now, hand it to yourself first. The first
word, here `hold_landing`, is a name of your choosing:

```console
$ sdlc escalate hold_landing --message "AUTH-3 is finished; it lands once the release branch is cut"
```

Nothing lands until you answer. When you are ready, run `sdlc approve AUTH-3`
in the worktree, and the next `sdlc stop` there lands the story.

## Taking over from the loop

Stopping also turns the hook off for that story, so you may edit anything in
the worktree as yourself. The tests stay frozen, though;
[When a frozen test is wrong](when-a-frozen-test-is-wrong.md) says how to change
one.

Your edit makes the verifier's and the code reviewers' approvals stale, because
they approved the files as they were. Send the change back through them by
recording `verification` (Gate 6) as failed:

```console
$ sdlc gate verification fail --story AUTH-3 --note "changed the expiry comparison"
```

Then type `/sdlc:next AUTH-3`. If you skip this step, the commit is refused and
names the stale reviews.

## Moving a story to another checkout

A story stays with the checkout that started it. If its worktree was deleted by
hand, stop it, then let it go:

```console
$ sdlc release AUTH-3 --reason "the worktree it was started in was deleted"
```

`sdlc start AUTH-3` then picks it up in any checkout. Only the story's claim
moves. Work the old checkout had not committed stays where it was.

## Abandoning a story

To drop a story, stop it, then set its `status` to `dropped` in
`user_stories.json`. Stories that depend on it wait for ever, so update those too.
