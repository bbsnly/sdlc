# When a frozen test is wrong

- [Introduction](#introduction)
- [The correction you don't see](#the-correction-you-dont-see)
- [When it comes to you](#when-it-comes-to-you)
- [Lifting the freeze](#lifting-the-freeze)
- [Having the test corrected](#having-the-test-corrected)
- [When a test was changed](#when-a-test-was-changed)
- [Adding a test file](#adding-a-test-file)

## Introduction

At Gate 3 the loop turns each acceptance criterion into a failing test, then
freezes the tests. From then on neither the implementer nor the session can
edit them, which is what makes a green result worth something.

Sometimes a frozen test is plainly wrong: it asserts something the criterion
never said. Then you lift the freeze, with a reason, and the tests are frozen
again. Only you can do that.

## The correction you don't see

The loop tries one way first. A fresh test author corrects the test, the test
reviewer reads it, and `sdlc refreeze` takes the correction into the freeze.
It does that only when all of this holds:

- the criteria are unchanged;
- the corrected test still fails on the code the story was cut from;
- no frozen test was removed or renamed;
- the story has a correction left (`freeze.max_corrections`).

`sdlc log` shows each correction as a decision.

## When it comes to you

When that is refused, the loop hands you the story as `frozen_test_wrong`, with
the criterion the test contradicts:

```text
AUTH-3  waiting for a person: frozen_test_wrong
  TestAC1 expects 401 for a token that expires in an hour; AC-1 rejects only an expiry in the past
```

Changing the code is the default, so be strict: name the criterion the test
contradicts, and say how.

If the test is right, send the work back from the story's worktree, in a
terminal you opened yourself, then type `/sdlc:next AUTH-3`. The freeze stands:

```console
$ cd .sdlc/worktrees/AUTH-3
$ sdlc approve AUTH-3 --reject "the test is right: the token in it expired an hour ago"
```

If the criterion is wrong, correct it in `user_stories.json` first. If the test
is wrong, read on.

## Lifting the freeze

Where the code is already written, record the implementation as failed first,
or the freeze refuses the corrected test
([SDLC-E0085](../troubleshooting.md#sdlc-e0085)):

```console
$ sdlc gate implementation fail --story AUTH-3 --note "TestAC1 is wrong; the code is written"
```

Then one command answers the hand-over, starts the story and lifts the freeze:

```console
$ sdlc approve AUTH-3 --unfreeze --reason "TestAC1 expects 401 for a token that expires in an hour; AC-1 rejects only an expiry in the past"
```

If nothing was handed over, because you found the test yourself, run
`sdlc unfreeze --reason "..."` instead. The reason goes on the story's record.

Lifting reopens Gate 3 and the gates after it. The verifier's and the code
reviewers' approvals no longer count, and the test reviewer looks at the
corrected tests.

> [!NOTE]
> Only you can lift a freeze. Agents cannot, and the command will not run in a
> terminal Claude Code opened.

## Having the test corrected

Lifting the freeze sends the story back to Gate 3. Type `/sdlc:next AUTH-3`: the
test author gets your reason, and the tests are frozen again.

## When a test was changed

A hand-over of kind `freeze_broken` means something edited or removed a frozen
test without the freeze being lifted. The refusal names each file
([SDLC-E0025](../troubleshooting.md#sdlc-e0025)). Then:

- If the change should not be there, put the file back, run
  `sdlc approve AUTH-3` in the worktree and type `/sdlc:next AUTH-3`.
- If the test did have to change, lift the freeze as above.

## Adding a test file

A test file the freeze does not cover
[stops the gates](../troubleshooting.md#sdlc-e0043) until it is gone or frozen.
To add one, lift the freeze, add the file and freeze again.

Running and reading a frozen test is never refused. A refusal about editing one
means the agent was told to change the code instead, and nothing needs fixing.
