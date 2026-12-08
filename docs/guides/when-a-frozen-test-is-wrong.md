# When a frozen test is wrong

- [Introduction](#introduction)
- [When the loop tells you a test is wrong](#when-the-loop-tells-you-a-test-is-wrong)
- [Decide whether the test is wrong](#decide-whether-the-test-is-wrong)
- [Lift the freeze](#lift-the-freeze)
- [Have the test corrected](#have-the-test-corrected)
  - [Correcting the test yourself](#correcting-the-test-yourself)
- [What lifting the freeze costs](#what-lifting-the-freeze-costs)
- [When a frozen test was changed](#when-a-frozen-test-was-changed)
- [Adding a test file after the freeze](#adding-a-test-file-after-the-freeze)
- [What an agent may still do with a frozen test](#what-an-agent-may-still-do-with-a-frozen-test)
- [Where to go next](#where-to-go-next)

## Introduction

At Gate 3 the loop turns each acceptance criterion into a failing test, and
then freezes the tests. From that moment neither the implementer nor the
session can edit them. An agent that can edit its own tests will sooner or
later edit one to pass, and the freeze is what makes a green result at the end
worth something.

Sometimes, though, a frozen test is plainly wrong. It asserts something the
criterion never said. The loop tries one way first, without you: a fresh test
author corrects the test, the test reviewer reads the correction, and
[`sdlc refreeze`](../commands.md#sdlc-refreeze-id) takes it into the freeze,
only where the criteria are unchanged, the corrected test still fails at the
commit the story was cut from, no frozen test was removed or renamed, and the
story has a correction left. Each correction is a decision on the story's
record, which `sdlc log` shows once the story lands.

When that is refused, the story comes to you, and the way on is yours alone.
You lift the freeze with a reason, the test is corrected, and the tests are
frozen again.

This page takes you through those steps and says what they cost the gates that
come after. It also covers two neighbours of the same problem: a frozen test
that was changed without the freeze being lifted, and a test file that has to
be added once the tests are frozen.

## When the loop tells you a test is wrong

The implementer never corrects a frozen test. When the loop's correction is
refused, or the story has used every correction
[`freeze.max_corrections`](../configuration.md#freezemax_corrections) allows,
the loop says which criterion each test contradicts, hands the story to you,
and stops:

```text
AUTH-3  waiting for a person: frozen_test_wrong
  TestAC1 expects 401 for a token that expires in an hour; AC-1 rejects only an expiry in the past

The iteration has ended. A person reads the work and answers in Claude Code or in their own terminal:
  /sdlc:approve AUTH-3, or sdlc approve AUTH-3
  sdlc approve AUTH-3 --reject "why"
```

The story now waits in its worktree, `.sdlc/worktrees/AUTH-3`, with its tests
still frozen. You may also arrive here on your own, having read a test and
found it wrong. The steps are the same.

## Decide whether the test is wrong

Changing the code is the default, so be strict before you agree. Open the test
in the story's worktree and the criterion in your backlog, then name the
criterion the test contradicts and say how. "The test is too strict" is not
that. "AC-1 rejects only an expiry in the past, and the test expects 401 for a
token that expires in an hour" is.

**If the test is right**, the code is what has to change. Send the work back
with your reason, from the story's worktree, in a terminal of your own:

```console
$ cd .sdlc/worktrees/AUTH-3
$ sdlc approve AUTH-3 --reject "the test is right: the token in it expired an hour ago"
```

Then type `/sdlc:next AUTH-3` in Claude Code, in your project. The freeze
stands, and the loop carries on against the same tests.

**If the criterion is wrong**, and the test only repeats its mistake, correct
the criterion in your backlog first. Then lift the freeze, so that the test can
follow it.

**If the test is wrong**, carry on with this page.

## Lift the freeze

**First, where the code is already written**, as when the test turned out
wrong at Gate 5, record the implementation's outcome as failed before you
lift the freeze, whatever `sdlc status` shows: after a story begun afresh it
can still show an earlier attempt's outcome, which counts for nothing. Use the
three steps one at a time, below, and run this between `start` and
`unfreeze`, with your reason:

```console
$ sdlc gate implementation fail --note "TestAC1 is wrong; the code is written"
```

The corrected test passes against the code as soon as it is written, and the
next freeze takes a run that passes only where that gate was recorded before
your unfreeze. A `fail` runs none of your commands. Skip it where this
attempt has no outcome on the record yet, and the freeze refuses the
corrected test with [SDLC-E0085](../troubleshooting.md#sdlc-e0085);
[If the freeze refuses the corrected test](#if-the-freeze-refuses-the-corrected-test)
says how to come back from that.

Otherwise lifting the freeze takes one command, with your reason, run in a terminal of
your own from the story's worktree:

```console
$ cd .sdlc/worktrees/AUTH-3
$ sdlc approve AUTH-3 --unfreeze --reason "TestAC1 expects 401 for a token that expires in an hour; AC-1 rejects only an expiry in the past"
```

It answers the hand-over, starts the story again and lifts the freeze, in that
order. If a step fails, it says what was done and prints the commands still to
run: `sdlc start` and `sdlc unfreeze` if starting failed, `sdlc unfreeze` alone
if lifting the freeze did.

The same three steps can be run one at a time. The first two put the story
back in your hands:

```console
$ cd .sdlc/worktrees/AUTH-3
$ sdlc approve AUTH-3
$ sdlc start AUTH-3
```

`approve` answers the hand-over, which `sdlc` insists on before the story will
start again. `start` is needed because the hand-over ended the iteration, and
the freeze is lifted on the story being worked on, in the checkout the command
runs in.

The third lifts the freeze, and it needs your reason:

```console
$ sdlc unfreeze --reason "TestAC1 expects 401 for a token that expires in an hour; AC-1 rejects only an expiry in the past"
AUTH-3  freeze lifted on 1 test file
  TestAC1 expects 401 for a token that expires in an hour; AC-1 rejects only an expiry in the past
  reopened: tests_frozen, plan, design_review
```

The reason is the point of the command. It goes on the story's record beside
the freeze it undid, and it is what the retro, and anybody reading
[`sdlc log`](reviewing-what-landed-on-trunk.md) later, will see. Lifting a
freeze is sometimes right, and it is also the move an agent would make to
reach green. A recorded reason is what tells the two apart.

If nothing was handed over, because you found the test yourself while the
story was running, skip the first two commands. If you have no terminal,
[Human approval gates](human-approval-gates.md#where-to-type-your-answer) says
where a person's commands are typed in Claude Code and in Claude Desktop.

> [!NOTE]
> Only a person lifts a freeze. The hook refuses `sdlc unfreeze` from an agent,
> and the command refuses to run anywhere Claude Code started it.
> [Enforcement](../enforcement.md#unfreeze-is-a-human-decision) says why.

## Have the test corrected

Lifting the freeze sends the story back to Gate 3, so the simplest way on is to
let the loop do the work. In Claude Code, in your project, type:

```text
/sdlc:next AUTH-3
```

The loop starts at Gate 3 again. It gives the test author your reason and the
job of correcting the test it names, freezes the tests once that is done, and
goes on through the gates that follow.

### Correcting the test yourself

You may edit the test yourself instead. The freeze is lifted, so nothing
refuses the edit. Where the test reviewer is staffed, though, `sdlc freeze`
refuses until the reviewer has approved the corrected tests
([SDLC-E0029](../troubleshooting.md#sdlc-e0029)), and only the loop asks it. In
that case let `/sdlc:next AUTH-3` finish the job. Otherwise, when the test says
what the criterion says, freeze again and pass the gate, in the worktree:

```console
$ sdlc freeze
AUTH-3  1 test file frozen
  internal/session/session_test.go
  commands.test_files ran over "internal/session/session_test.go" and passed. They pass against code written before them, so none was seen to fail; the freeze is taken because a person lifted it after the implementation gate. Its output is in /home/<user>/src/billing/.sdlc/stories/AUTH-3/freeze-run.log
```

This example is the case where the code was already written, and the
implementation gate was recorded before your unfreeze, as
[Lift the freeze](#lift-the-freeze) says. The freeze runs the test you
corrected, and only that. A corrected test passes at once against the written
code: rows added after the code cannot be seen to fail, so the freeze takes
the run, and says so in its last line. Where no implementation gate came
before your unfreeze, a run that passes is refused with
[SDLC-E0085](../troubleshooting.md#sdlc-e0085). Where the code is not written
yet, the corrected test fails, and the freeze is taken as the first one
was, with a last line that says it failed. A session can record the
implementation gate as failed at any gate, so before you lift a freeze early,
read the plain `sdlc status`, as [`sdlc unfreeze`](../commands.md#sdlc-unfreeze)
describes.

```console
$ sdlc gate tests_frozen pass --note "AC-1's test corrected"
```

The new freeze covers every test file in the worktree at that moment, any you
added included. Then type `/sdlc:next AUTH-3`, and the loop carries on from the
gate after.

### If the freeze refuses the corrected test

Where the code is written and you lifted the freeze before the implementation
gate was recorded, the freeze refuses the corrected test with
[SDLC-E0085](../troubleshooting.md#sdlc-e0085), and no change to the test
clears it. A gate recorded now does not count for the unfreeze you made, and
with no freeze standing `sdlc unfreeze` has nothing to lift. So take the
freeze again with the tests as they were, and lift it with the gate on the
record:

1. Record the implementation's outcome as failed, whatever `sdlc status`
   shows: after a story begun afresh it can still show an earlier attempt's
   outcome, which counts for nothing.
2. Put the test files back as the freeze you lifted held them, and move aside
   any test file added since. The freeze then has no new or changed test to
   run.
3. Freeze. Where the test reviewer is staffed, the freeze waits for its review
   of the tests as they now are
   ([SDLC-E0029](../troubleshooting.md#sdlc-e0029)): let `/sdlc:next AUTH-3`
   ask for it, and say why the tests are back as they were.
4. Lift the freeze again, with your reason.

```console
$ sdlc gate implementation fail --note "TestAC1 is wrong; the code is written"
$ sdlc freeze
$ sdlc unfreeze --reason "TestAC1 is wrong; the gate is now recorded before the unfreeze"
```

Then correct the test again, as above. This time the freeze takes it.

## What lifting the freeze costs

The tests are about to change, so the gate that froze them no longer stands,
and nor does any gate passed on top of it. `sdlc unfreeze` lists them after
`reopened`. Each has to pass again, in order, but not all of the work behind
them is done again:

- **Design review approvals stand**, so long as the plan does not change. They
  are approvals of the plan, not of the tests, and the gate passes again on the
  reviews it already has.
- **The test reviewer's approval does not**, where it is staffed. It approved
  the tests as they were, so the corrected ones are reviewed before the freeze
  is taken again. Where the tests had gone to its
  [arbiter](when-a-reviewer-blocks.md#when-a-reviewer-keeps-blocking) before the first freeze, the arbiter
  reviews them. Tests put back byte for byte as they were keep their approval.
- **The verifier's and the code reviewers' approvals do not.** They approved
  the files as they were, and a corrected test is a changed file. Both gates
  need their reviewers again.
- **A corrected test that changes what has to be built needs a new plan.** The
  implementer revises it at Gate 4, and the design reviewers look at the new
  one.

## When a frozen test was changed

A hand-over of the kind `freeze_broken` is the other way round: the loop found
that a frozen test is no longer what was frozen. Something edited it, or
removed it, without the freeze being lifted. The loop does not freeze again to
cover that over. It stops and asks you.

Find out what changed. The refusal the loop met names every file that is not
as it was frozen, and [Troubleshooting](../troubleshooting.md#sdlc-e0025)
describes it. Then there are two ways on:

- **The change should not be there.** Put the file back as it was frozen,
  answer with `sdlc approve AUTH-3` in the story's worktree, and type
  `/sdlc:next AUTH-3`.
- **The test did have to change.** [Lift the freeze](#lift-the-freeze), so
  that the change is a decision on the record and not something that happened
  quietly. The tests are then frozen again as they now are.

## Adding a test file after the freeze

A test file the freeze does not hold
[holds the gates](../troubleshooting.md#sdlc-e0043) until it is gone or frozen.
The hook refuses one written by any agent but the test author. The test
author's new file is part of a correction, and `sdlc refreeze` takes it with
the rest, once it fails at the commit the story was cut from. Otherwise the way
to add one is the way to change one: lift the freeze, add the file, and freeze
again, so that the new file is covered.

If your project needs it often, `freeze.allow_new_test_files` in
`.sdlc/config.json` loosens the rule. With it on, no agent but the implementer
is refused a new test file after the freeze, and running `sdlc freeze` again
adds the file to the freeze that is already there, once the test reviewer,
where it is staffed, has approved the tests with it. The implementer is still
refused, because that rule is not a setting.

> [!WARNING]
> Know what you are giving up before you turn it on. A test written after the
> code can be written to pass, which is the very thing the freeze is there to
> prevent.
> [`freeze.allow_new_test_files`](../configuration.md#freezeallow_new_test_files)
> describes the setting.

## What an agent may still do with a frozen test

The freeze stops edits, not work. Running the tests is never refused, and nor
is reading one, with the file tools or with `cat`, `grep` or `head`.

What the hook refuses, to every agent but the test author writing a
correction, is any way of changing a frozen file: an edit with the file tools,
or a shell command that writes, moves or deletes it. Commands that
put a frozen test beside `sed`, `awk`, `perl` or another interpreter are held
to a narrower rule than plain reading, because each of those can write through
a program of its own that the hook cannot read.
[Enforcement](../enforcement.md#frozen-test-through-the-tool) lists what is
let through.

When a refusal of this kind turns up in your session, nothing needs fixing. It
is the agent being told to change the code and not the test.

## Where to go next

- [Human approval gates](human-approval-gates.md): answering a hand-over, and
  where to type the answer when you are not at a terminal
- [Stopping and resuming a story](stopping-and-resuming-a-story.md): the freeze
  stays with a story that is stopped
- [`sdlc freeze`](../commands.md#sdlc-freeze) and
  [`sdlc unfreeze`](../commands.md#sdlc-unfreeze): the reference for both
  commands
- [Enforcement](../enforcement.md#frozen-test-is-not-edited): the rule that
  keeps agents out of frozen tests
