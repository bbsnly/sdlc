# When a reviewer blocks

- [Introduction](#introduction)
- [What the loop does](#what-the-loop-does)
- [Reading the review](#reading-the-review)
- [When a reviewer keeps blocking](#when-a-reviewer-keeps-blocking)
- [When it comes to you](#when-it-comes-to-you)
- [Who can block](#who-can-block)

## Introduction

Four gates end in a review: the tests at Gate 3 (`tests_frozen`), the plan at
Gate 4 (`design_review`), the implementation at Gate 6 (`verifier_review`) and
the diff at Gate 7 (`code_review`). Sooner or later a reviewer blocks. Don't
worry if it happens to your first story: it is the loop doing its job.

Most blocks need nothing from you.

## What the loop does

If the session tries to pass a gate with a block standing, `sdlc` refuses:

```text
sdlc: design_review is blocked by a reviewer

  why  architect blocked: AC-2 has no step
```

Nothing overrides this. What follows is a rework round, and it runs without
you: the author (the test author or the implementer) revises, and the reviewer
gives a new verdict. The gate's other reviewers look again too.

## Reading the review

To see where each reviewer stands, run this in the story's worktree, a second
checkout git makes for it:

```console
$ cd .sdlc/worktrees/AUTH-3
$ sdlc review list --gate design_review
Review policy: REVIEW.md
  design_review   architect       blocking  block (round 1)
  design_review   red-team        advisory  note (round 1)
```

Each line is a reviewer, whether it can stop the gate, and its latest verdict.
This shows two of the five design reviewers.
Every review is kept in full in `.sdlc/stories/AUTH-3/reviews/` in your project.
Each thing a reviewer wants changed is a numbered finding, `F-1`, `F-2`, closed
before the commit: fixed, or declined with a reason the reviewer reads.

## When a reviewer keeps blocking

After the same reviewer has blocked twice (`loop.max_review_rounds`), the gate
goes to its **arbiter**: a fresh reviewer of the same kind that rules on each
open finding. Its verdict replaces the original, and the loop goes on without
you.

If the arbiter blocks twice too, the loop hands you the story as
`review_not_converging`. A gate that fails three times, whatever the reason, is
handed over the same way.

## When it comes to you

Nothing is lost. Read the work in the worktree and the reviews, then pick the
case that fits:

- **The reviewer is right.** Approve. The author gets two more rounds. If you
  can see what is being missed, say so in the story first.
- **The story leaves the question open.** Tighten the criterion in
  `user_stories.json`, or add a line to its `decisions`.
- **The reviewer judges the work against the wrong thing.** A blocking
  reviewer cannot be overruled for one story, on purpose. Write your ruling
  into the story's `decisions`. To change what reviewers report, edit the
  [review policy](../configuration.md#reviewspolicy) on trunk, the branch
  finished work lands on.

Answer with `sdlc approve AUTH-3` in the worktree, then type `/sdlc:next AUTH-3`.
The loop resumes at the blocked gate with a fresh set of rounds.
[Approvals](human-approval-gates.md) says where to type each.

## Who can block

| Gate | Blocking | On budget | Advisory |
| --- | --- | --- | --- |
| `tests_frozen` | `test-reviewer`, unless its `can_block` is false | none | none |
| `design_review` | `architect`; `security` when the story is security-sensitive | `perf` | `red-team`, `human-advocate`; `security` otherwise |
| `verifier_review` | `verifier` | none | none |
| `code_review` | `code-reviewer`; `security` when the story is security-sensitive | `perf` | `human-advocate`; `security` otherwise |

`perf` never has to approve, but its block stops the gate. It blocks only when
your `CLAUDE.md` states a performance budget and the change breaks it. Gate 2
decides whether a story is security-sensitive; until it has passed, the story
counts as sensitive.

To make a reviewer advisory, set `"can_block": false` in its entry under
`team.agents` in `.sdlc/config.json`, and commit that to trunk. The gate still
waits for its report, but its block no longer stops the gate. Think twice before
doing this for the code reviewer: Gate 7 is the last review before trunk.
