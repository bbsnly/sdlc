# The loop

- [Introduction](#introduction)
- [Words these pages use](#words-these-pages-use)
- [The gates](#the-gates)
- [Where you come in](#where-you-come-in)
- [Two kinds of decision](#two-kinds-of-decision)
- [Rework and review rounds](#rework-and-review-rounds)
- [Maturity](#maturity)
- [Several stories at once](#several-stories-at-once)
- [Agents' sandboxes](#agents-sandboxes)
- [Landing](#landing)
- [Where a story's records live](#where-a-storys-records-live)

## Introduction

The loop is what happens to a story between the moment you type `/sdlc:next`
and the moment its commits are on trunk. It takes one story through nine gates,
in order, and each gate has to pass before the next one begins.

Three ideas run through all nine. The tests are written from your acceptance
criteria and frozen before any code exists, so the code has to meet what you
asked for. Every piece of work is checked by an agent that never saw the
reasoning behind it. And `sdlc` records a gate as passed only when the work it
stands for is really there.

You don't need this page to run a story. Read it to learn what the loop is doing
while you wait, or why it stopped.

## Words these pages use

- **Gate**: one of the nine numbered checkpoints, recorded as passed or failed
  with a note, under a key such as `dor`.
- **The session**: the Claude Code session you typed `/sdlc:next` into. It does
  Gates 1 and 8 and hands the rest to agents.
- **Iteration**: one run of the session on a story, from start to stop.
- **Freeze**: the record of every test file as it stood when Gate 3 passed.
  Agents cannot edit frozen tests, and only you lift a freeze.
- **Trunk**: the branch your finished work lands on, `main` or otherwise.
- **Escalate**: hand the story to you and stop until you answer.
- **Blocking and advisory**: whether a reviewer's block stops its gate. An
  advisory review is still required, and its findings still count.
- **A person**: whoever is at the keyboard. Only you can approve a story or
  lift a freeze; agents can't.

## The gates

Every gate has the same shape. The work goes to an agent with a fresh context,
which saves it through `sdlc`; `sdlc` won't mark the gate passed until the work
exists. Run `sdlc status` in a story's worktree to see how far it has got.
[Agents](the-agents.md) introduces who does each gate.

### Gate 1: readiness

Recorded as `dor`. The session reads each acceptance criterion as a test author
would. A criterion that describes how the code is built, not a behaviour
somebody could observe, fails here, the cheapest place to find out, and the
story comes to you. [Writing stories](guides/writing-stories.md) shows how to
write criteria that pass.

### Gate 2: analysis

Recorded as `analysis`. The researcher reads your story against the codebase
before anyone writes anything, and records what the code does today, what the
story touches and what could go wrong, in `ANALYSIS.md` and `THREATS.md`. It
decides whether the story is security-sensitive, which decides whether the
security reviewer can stop later gates, and whether you should try the change
for real once it lands, for example when it drives a tool your project doesn't
build. Open product questions come to you once, together, with options and a
recommendation.

### Gate 3: frozen tests

Recorded as `tests_frozen`. The test author writes a failing test for each
criterion, and `TEST-PLAN.md` says which covers which. The test reviewer reads
the tests against the criteria and runs them. A criterion that is only about
what a document says gets no test: the test plan names it as checked by
reading, and the reviewers and the verifier read the text.

Then `sdlc freeze` records every test file as it stands. It refuses if the new
tests pass, because a test written before its code has to fail. From then on
neither the implementer nor the session can edit them.

If a later reviewer finds a frozen test wrong, a fresh test author corrects it
and `sdlc refreeze` takes the correction. Where that refuses, you lift the
freeze with `sdlc unfreeze`.
[When a frozen test is wrong](guides/when-a-frozen-test-is-wrong.md) walks
through it.

### Gate 4: plan and design review

Recorded as `plan` and `design_review`. The implementer writes `PLAN.md`: the
smallest change that makes the frozen tests pass, in steps somebody else could
follow, with the alternative it rejected. Up to five reviewers then read it
without seeing each other's work: the architect, the security reviewer, the red
team, the performance reviewer and the human advocate.

The architect can stop the gate. The security reviewer can when the story is
security-sensitive, and the performance reviewer only over a budget your
contract states. The other two advise. The gate passes when every reviewer the
story needs has reported on the plan as it now stands.

### Gate 5: implementation

Recorded as `implementation`. The implementer carries the plan out one step at a
time, running the story's tests, and answers each finding the reviewers raised:
fixed, or declined with a reason. It cannot touch a test file.

When the frozen tests pass, `sdlc` runs your configured commands itself: format
check, lint, build, test, coverage and mutation, those that are set. Each has to
pass. A failure sends the implementer back to work. If it finds that a frozen
test contradicts a criterion, it stops and the story comes to you.

### Gate 6: verification

Recorded as `verification` and `verifier_review`. The verifier has seen none of
the implementer's reasoning. It works out what each criterion should mean before
it reads a test, then hunts by hand for code that passes the tests without the
behaviour being there, using the ways of gaming them the red team named. Where
[`commands.run`](configuration.md#commandsrun) is set, it also runs your program
as its user would. It stores `VERIFICATION.md` and gives a verdict; a block sends
the story back to Gate 5.

### Gate 7: code review

Recorded as `code_review`. The diff is reviewed in a context that never saw how
it was written, which is the value of the gate. The code reviewer, the security
reviewer, the performance reviewer and the human advocate each read it, and the
gate passes on the same terms as Gate 4. A block sends the story back to Gate 5.

### Gate 8: commit

Recorded as `commit`. The session commits the story in its worktree, on
`story/AUTH-3`; trunk does not move yet. Nothing can commit until every earlier
gate has passed and the reviewers have approved the files as they are now. A
story you chose to see first waits here for your approval, by risk tier or by
the files it touches. [Approvals](guides/human-approval-gates.md) shows how.

### Gate 9: retro and landing

Recorded as `retro`. The bookkeeper writes `RETRO.md`: where the work departed
from the plan, what sent the story back, and what nobody knew before. It also
stores the story's additions to `CODEMAP.md`, the map of your codebase that the
next researcher reads first. Then the session runs `sdlc stop` and the story
lands; [Landing](#landing) says what is checked first.

## Where you come in

Most of a story needs nothing from you. Five places do:

| When | What you do |
| --- | --- |
| To begin, and to carry on | type `/sdlc:next` |
| The loop escalates | read the work, then answer with `sdlc approve` |
| A story you asked to see is ready to commit | read it, then approve it or send it back |
| A landed story owes a real run | make the run its `## Real run` names, then record it with `sdlc approve AUTH-3 --ran "<what you ran and what it showed>"` |
| The story has landed | commit the backlog and the story's directory, then push |

The message names the reason the loop escalated and what to do.
[Approvals](guides/human-approval-gates.md) lists every reason, and
[Commands](commands.md) says which commands only you can run.

## Two kinds of decision

Product questions are yours: what the user sees or can do, what is in scope,
which reading of a criterion is meant. The loop decides everything else itself,
such as how an edge case behaves, and records it with `sdlc decide`. `sdlc log`
shows those decisions once the story has landed, and `sdlc ack` marks them read.

## Rework and review rounds

When a gate fails, the loop goes back and never around. No flag skips a gate. A
failed gate is recorded with a note, and recording a gate again reopens every
gate after it:

```console
$ sdlc gate code_review fail --story AUTH-3 --note "the 401 body is not empty"
AUTH-3  code_review  fail
  the 401 body is not empty
  reopened: commit, retro
```

A reviewer's block goes back as one round of rework, with every finding in one
brief, and the same reviewer then looks again at what changed. Each thing a
reviewer wants changed is a numbered finding, and the implementer closes each as
fixed or declined with a reason.

When the same reviewer has blocked twice, the gate goes to an arbiter: a fresh
reviewer of the same kind, thinking harder, whose verdict replaces the
original. When the same gate has failed three times, or the arbiter blocks twice
too, the story comes to you. Both limits are in
[`loop`](configuration.md#loop).
[When a reviewer blocks](guides/when-a-reviewer-blocks.md) shows what to do.

An approval covers the exact work the reviewer saw. Revise the plan or touch a
line of code, and the earlier approvals are stale: the gate waits until each
reviewer has looked at the work as it now stands.

## Maturity

A story is worked at one maturity, which says how hard the loop tests and
reviews it:

| Maturity | What the work proves |
| --- | --- |
| `poc` | the happy path, and the cases the criteria name |
| `mvp` | that too, and each failure the analysis lists, with a message that says what to do next |
| `production` | everything |

A story sets its own with `maturity` in the backlog; one that sets none gets
[`backlog.default_maturity`](configuration.md#backlogdefault_maturity), which is
`production`. Below `production`, the implementer may decline a finding that
asks for more than the maturity calls for, and the loop records it in
`HARDENING.md`. To raise a finished story, type
`/sdlc:promote AUTH-3 production`: it goes back to `ready`, and the next
analysis turns what was left undone into proposed criteria for you to decide.

## Several stories at once

Each story is worked in a worktree of its own, a second checkout at
`.sdlc/worktrees/AUTH-3` on a branch `story/AUTH-3` cut from trunk. Your own
checkout is left alone: it may be on any branch, with anything uncommitted. The
code and commits are in the worktree; the backlog and the story's documents are
in your project.

To work several stories at once, open a Claude Code session for each and name
the story: `/sdlc:next AUTH-3`. A story that depends on another waits until that
one has landed. With [`git.worktrees`](configuration.md#gitworktrees) set to
`false`, stories are instead worked in your checkout, one at a time, and
committed straight to trunk.

> [!WARNING]
> Change your settings, your backlog and your review policy on trunk, in your
> project, never inside a story's worktree. `sdlc`
> [refuses to land](troubleshooting.md#sdlc-e0055) a story whose commits touch
> them.

### Parallel stories and `CODEMAP.md`

A story in a worktree does not edit `CODEMAP.md`: two stories editing it would
leave the second with a conflict only you could resolve. The bookkeeper stores
its additions with `sdlc codemap write`, and `sdlc stop` puts them into trunk's
map in a commit of its own, `docs: map AUTH-3`.

If the sections no longer fit what trunk holds, the story still lands and
`sdlc` prints a warning. Read it, then type `/sdlc:remap AUTH-3 --replace` to
put the story's sections over trunk's, or `/sdlc:remap AUTH-3 --drop` to
discard them. Only you can choose, because nobody reviewed either text.

## Agents' sandboxes

An agent that needs a repository to prototype, reproduce or compare in gets one
from `sdlc sandbox`: a clone that shares your repository's objects, at
`.git/sdlc/sandboxes/AUTH-3/<agent>`, outside every checkout. Each agent has one
for the story, made afresh each round, with git's fsmonitor off so it starts no
background daemon. The hook refuses an agent's `git init`, `git clone` and the
other git commands that make a repository
([`repository-of-its-own`](enforcement.md#repository-of-its-own)).

The sandboxes go with the story. The landing removes them, `sdlc release`
removes them and keeps the worktree, and the next `sdlc start` removes those of
a dropped story. `sdlc status` lists a story's sandboxes, and `sdlc doctor`
lists any left behind, with the command that removes each.

## Landing

A story is done when it lands: when trunk moves forward to its commits.
`/sdlc:next` runs `sdlc stop` for you at the end of Gate 9. Before trunk moves,
`sdlc` checks that:

- the worktree is clean and on `story/AUTH-3`, and the commits are the story's
  alone;
- trunk has only moved forward, and if another story landed first, the commits
  are put onto the new trunk, and a conflict comes to you;
- the frozen tests are as they were frozen;
- your commands pass on what is about to become trunk.

Then trunk moves, the story becomes `done`, its freeze is lifted and its
worktree, branch and [sandboxes](#agents-sandboxes) are removed, except a
worktree with uncommitted changes, which is kept. Nothing is pushed. The
backlog and the story's directory wait in your project for you to commit them.
[Stopping and resuming a story](guides/stopping-and-resuming-a-story.md) shows
what the stop prints.

`sdlc doctor` lists worktrees left behind. To remove one whose work you no
longer want, run these with trunk checked out:

```console
$ git worktree remove .sdlc/worktrees/AUTH-3
$ git branch -d story/AUTH-3
```

Both refuse rather than lose work, so look before you reach for `git branch
-D`. Never tidy with `git clean -x`: with `-f` twice it removes every story's
worktree and whatever was not yet committed in it.

## Where a story's records live

Everything a story leaves behind is plain text under `.sdlc/`:

```text
.sdlc/
  config.json                    your settings
  stories/
    AUTH-3/
      gate-record.json           every gate, review and decision
      ANALYSIS.md, PLAN.md, ...  one document for each gate's work
      reviews/                   one file for each review
      DECISIONS.md               the decisions the loop made
      trace.jsonl                what the story cost
  worktrees/AUTH-3/              the story's checkout, while it is under way
```

The agents' [sandboxes](#agents-sandboxes) are not under `.sdlc/`: they are in
`.git/sdlc/sandboxes/` until the story ends.

Read the record with `sdlc status` and `sdlc log`, not `gate-record.json`.
Commit the story's directory once it has landed: it is the history of the
change. `trace.jsonl` stays out of git;
[Tracking cost](guides/tracking-what-a-story-costs.md) shows how to read it.
