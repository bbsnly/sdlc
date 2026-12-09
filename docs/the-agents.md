# Agents

- [Introduction](#introduction)
- [The team](#the-team)
- [Authors](#authors)
- [Reviewers](#reviewers)
- [The project manager and the bookkeeper](#the-project-manager-and-the-bookkeeper)
- [Changing the team](#changing-the-team)

## Introduction

Thirteen agents do the work of the gates in [the loop](the-loop.md). One analyses your
story, one writes its tests, one plans and writes the code, and the rest check
that work from different angles. You never start one yourself. You type
`/sdlc:next`, and the loop hands each gate to the agent whose job it is.

Every agent starts from a fresh context and never sees another's reasoning.
That is the whole design: a reviewer who inherited the argument for a change
cannot notice what only makes sense if you already knew why. A reviewer asked to
look again sees only what changed and how each of its findings was answered.

## The team

| Agent | Gate | What it does | Can it block? |
| --- | --- | --- | --- |
| `project-manager` | after 1 and 2 | decides which agents the story needs | no |
| `researcher` | 2 | analyses the story against the code | no |
| `sdet` | 3 | writes the failing tests | no |
| `test-reviewer` | 3 | reviews the tests before the freeze | yes |
| `implementer` | 4 and 5 | writes the plan, then the code | no |
| `architect` | 4 | checks the plan is the right change | yes |
| `security` | 4 and 7 | looks for the costliest hidden failure | yes, on a security-sensitive story |
| `red-team` | 4 | attacks the plan, and names ways to game the tests | no |
| `perf` | 4 and 7 | looks for cost that grows with input | only over a stated budget |
| `human-advocate` | 4 and 7, and 1 if you turn it on | checks the change makes sense to a user | no |
| `verifier` | 6 | checks the behaviour is really there | yes |
| `code-reviewer` | 7 | reviews the diff | yes |
| `bookkeeper` | 9 | writes the retro and updates `CODEMAP.md` | no |

Gate 8 has no agent, and Gate 1 has one only if you set
[`human_gates.dor_advocate_check`](configuration.md#human_gatesdor_advocate_check).
Otherwise the session, the Claude Code session you typed `/sdlc:next` into,
checks the criteria and makes the commit. Everything an agent produces is kept
under `.sdlc/stories/AUTH-3/`, where you can read it.

## Authors

The researcher, the test author (`sdet`) and the implementer make things. The
researcher stores `ANALYSIS.md` and `THREATS.md`, and lists every question your
story leaves open. The test author turns each criterion into a test that fails
now, for the reason the criterion names. It cannot write production code, so a
test is written against what you asked for and never against what got built.

The implementer writes `PLAN.md` at Gate 4, then carries it out at Gate 5 until
the frozen tests pass. It cannot touch a test file. If it finds that a frozen
test or the plan is wrong, it stops and says so.

## Reviewers

A reviewer records one of two verdicts, `approve` or `block`. A **blocking**
reviewer's block stops the gate. An **advisory** reviewer's block is recorded
and the gate goes on. Advisory does not mean optional: a gate waits for every
reviewer the story needs, and every finding has to be closed before the commit.

- The **test reviewer** reads the new tests while a test can still change
  cheaply, before the freeze.
- The **architect** blocks a plan that leaves a criterion uncovered or breaks one
  of your architecture rules.
- The **security reviewer** looks for an unchecked trust boundary, a missing
  authorisation check, or a secret or personal data in the wrong place.
- The **red team** attacks the plan as a hostile user, a careless operator and
  an implementer after the cheapest way to green. The verifier hunts for what it
  names.
- The **performance reviewer** blocks only on a budget your contract states.
- The **human advocate** checks that errors say what to do and that names match
  your glossary.
- The **verifier** re-derives each criterion before reading a test, then looks
  for code that passes without the behaviour.
- The **code reviewer** reads the diff for defects, departures from the plan,
  and anything that games a test.

To see how each reviewer stands on the story under way, run
`sdlc review list` in its worktree. When a reviewer keeps blocking, its arbiter
rules before the story comes to you:
[When a reviewer blocks](guides/when-a-reviewer-blocks.md).

## The project manager and the bookkeeper

Not every story needs every reviewer. The project manager reads the story and
says which agents it needs, and the model and effort to ask for, with a reason
for each. That record is the story's staffing, and a gate waits only for the
reviewers it names. It decides from what the work is, never from the risk tier,
and keeps a reviewer in when it cannot tell. Run `sdlc staffing show` in the
worktree to read it.

To pin an agent yourself, type this in Claude Code while the story is under way:

```text
/sdlc:assign security --model opus --effort high --reason "touches the installer"
```

Assigning is yours alone, and it can bring an agent into a story but never take
one out. The bookkeeper closes a story by writing its retro and adding anything
new to `CODEMAP.md`. It decides nothing and changes no gate.

## Changing the team

Agents use your session's model, so `/model` changes the whole loop. The
project manager can ask for a different model and effort for each agent, from
the lists in your `team` section. Run the loop on the strongest model you are
willing to pay for: the architect, the verifier and the code reviewer decide
whether work goes ahead.

The team is set in the [`team`](configuration.md#team) section of
`.sdlc/config.json`, one entry for each agent:

```json
"team": {
  "agents": {
    "red-team": { "can_block": true },
    "security": { "instances": 2 }
  }
}
```

`"can_block": false` makes a reviewer advisory, and `"enabled": false` turns it
off. `instances` asks for more than one review from the same reviewer, recorded
as `security` and `security-2`. Commit the file: a change reaches the stories
you start after it.

> [!WARNING]
> `"enabled": false` takes an agent out of every story, and `"can_block": false`
> lets a gate pass over that reviewer's block. Disable an agent that does a
> gate's work, such as the verifier or the code reviewer, and you do that gate
> yourself.

[Configuration](configuration.md#team) has every setting, its limits and its
defaults. `sdlc doctor` names each agent you have disabled.
