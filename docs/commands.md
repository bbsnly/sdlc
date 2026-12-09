# Commands

- [Introduction](#introduction)
- [Set-up](#sdlc-init): [`init`](#sdlc-init), [`doctor`](#sdlc-doctor)
- [The loop](#sdlc-start): [`start`](#sdlc-start), [`stop`](#sdlc-stop)
- [Answering the loop](#sdlc-approve): [`approve`](#sdlc-approve),
  [`unfreeze`](#sdlc-unfreeze), [`ack`](#sdlc-ack), [`release`](#sdlc-release),
  [`promote`](#sdlc-promote), [`remap`](#sdlc-remap),
  [`staffing assign`](#sdlc-staffing-assign)
- [Looking at things](#sdlc-status): [`status`](#sdlc-status),
  [`story list`](#sdlc-story-list), [`story show`](#sdlc-story-show),
  [`log`](#sdlc-log), [`cost`](#sdlc-cost), [`trace`](#sdlc-trace)
- [Upkeep](#sdlc-cost-add): [`cost add`](#sdlc-cost-add),
  [`version`](#sdlc-version), [`completion`](#sdlc-completion)
- [Commands the agents run](#commands-the-agents-run)

## Introduction

Most of the time you don't type an `sdlc` command at all. `/sdlc:next` in
Claude Code runs them for you, one gate at a time. This page is for the moments
in between: you want to see where a story stands, the loop has handed you a
decision, or a command in a transcript needs explaining. `sdlc <command> --help`
prints the short form in your terminal.

Add `--json` to any command to get one line of JSON instead of prose, for a
script to read. A command that refuses prints what happened, why, the fix and
an `SDLC-E` code that has an entry in [Troubleshooting](troubleshooting.md).

Seven commands are yours alone: `approve`, `unfreeze`, `ack`, `remap`,
`release`, `promote` and `staffing assign`. They are decisions the loop must
not make for itself, so an agent that tries one is refused. Type the matching
slash command in Claude Code or Claude Desktop (`/sdlc:approve`, and so on), or
run the command in your own terminal: one you opened yourself, not one Claude
Code opened for you. The agents run everything else; the last section lists
those commands so a line in a transcript makes sense.

Two words recur below. Trunk is the branch finished work lands on. An iteration
is one run of the session on a story, from `sdlc start` to `sdlc stop`.

## `sdlc init`

Sets a repository up for the loop. You run it once per project, or type
`/sdlc:init`.

```console
$ sdlc init
Set up sdlc in /home/<user>/src/billing

  created  .sdlc/config.json
  created  .sdlc/templates/story.schema.json
  created  user_stories.json
  created  CLAUDE.md
  created  REVIEW.md

Guessed the commands from a Go project.

Next:
  1. sdlc doctor              check the guesses
  2. edit user_stories.json   replace the example with a story of your own
  3. /sdlc:next               type it in Claude Code to work the first story
```

It never overwrites a file you wrote. Run it again and it stops without
changing anything; `--force` resets the settings and keeps your stories.

| Flag | What it does |
| --- | --- |
| `--force` | restore the default settings, keeping your stories |

## `sdlc doctor`

Checks the project and prints the command that fixes each problem. It changes
nothing and runs none of your commands, so run it first whenever something
misbehaves. `/sdlc:doctor` does the same.

```console
$ sdlc doctor
sdlc doctor

  ok       git repository       /home/<user>/src/billing
  ok       configuration        .sdlc/config.json  (Go project)
  ok       backlog              user_stories.json  (3 stories, one runnable)
  warning  run command          commands.run is not set, so the verifier checks one criterion by hand at Gate 6
  ok       sdlc on PATH         /home/<user>/.local/bin/sdlc

Everything checks out.
```

A problem has a `fix:` line under it. `doctor` exits non-zero when there is
one; a warning is not a problem.

`doctor` also warns about an agent's [sandbox](#sdlc-sandbox) left behind by a
story no checkout holds, and gives the command that removes it. Inside a
sandbox it checks nothing, and sends you to the checkout that holds the story.

## `sdlc start`

Begins work on the next story, or on the one you name. `/sdlc:next` runs it for
you.

```console
$ sdlc start AUTH-3
Started AUTH-3  Reject expired sessions

Worktree: "/home/<user>/src/billing/.sdlc/worktrees/AUTH-3"
Branch: story/AUTH-3

  no gates recorded yet
```

With no id, `start` picks a story already under way, or the highest-priority
`ready` story whose dependencies are done. It never picks a `todo` story: name
one to start it. Each new story gets its own worktree, so your own checkout is
left as it was.

## `sdlc stop`

Ends the current iteration without losing anything: gates stay recorded, tests
stay frozen, and `sdlc start` picks the story up again.

```console
$ sdlc stop
Stopped the iteration on AUTH-3. Nothing was recorded; `sdlc start` picks it up again.
```

Run in the worktree of a finished story, `stop` lands it: trunk moves to the
story's commits by fast-forward, the story is done, and the worktree goes away.
If the files that would land have changed since your commands last passed,
`sdlc` runs them again first.

## `sdlc approve`

Answers a story the loop handed to you, or records that you tried a landed story
yourself. Only a person runs it; `/sdlc:approve` does the same.

```console
$ sdlc approve AUTH-3
AUTH-3  approved (pre_commit_approval)

A person runs `sdlc start AUTH-3`, or types /sdlc:next in Claude Code, to carry on.
```

Name the story. `sdlc approve AUTH-3 --reject "the migration has no way back"`
sends the work back with a reason. See
[Approvals](guides/human-approval-gates.md) for what to read first.

| Flag | What it does |
| --- | --- |
| `--reject` | send the work back instead, saying why |
| `--unfreeze` | approve, start the story again and lift its freeze |
| `--reason` | with `--unfreeze`, why the tests have to change |
| `--ran` | record that you tried a landed story: what you ran and what it showed |

## `sdlc unfreeze`

Lifts the freeze on a story's tests. You do this only when a frozen test is
wrong. Only a person runs it; `/sdlc:unfreeze` does the same.

```console
$ sdlc unfreeze --reason "AC-1's test asserted the old error message"
AUTH-3  freeze lifted on 2 test files
  AC-1's test asserted the old error message
  reopened: tests_frozen, plan
```

The story goes back to Gate 3. The reason matters: it is what tells a
justified change from an agent trying to reach green.
[When a frozen test is wrong](guides/when-a-frozen-test-is-wrong.md) walks
through it.

| Flag | What it does |
| --- | --- |
| `--reason` | why the frozen tests have to change. Required |

## `sdlc ack`

Marks how far you have read the log, so the next `sdlc log` starts after that
commit. Only a person runs it; `/sdlc:ack` does the same.

```console
$ sdlc ack --through HEAD
Acknowledged through 646584db7109. `sdlc log` starts after it.
```

Don't commit `.sdlc/state/acknowledged`. It is your own reading position, not
the team's, and committing it stops every story from landing until you take it
out.

| Flag | What it does |
| --- | --- |
| `--through` | the commit you have read the log up to. Required |

## `sdlc release`

Lets a story go from the checkout that holds it, so any checkout can start it.
Use it when a worktree was deleted, or the story should be worked elsewhere.
Only a person runs it; `/sdlc:release` does the same.

```console
$ sdlc release AUTH-3 --reason "it will be worked in another clone"
```

Nothing is moved: what the old checkout had not committed stays there. The
story's agent [sandboxes](#sdlc-sandbox) are removed.

| Flag | What it does |
| --- | --- |
| `--reason` | why the story is moving. Required |

## `sdlc promote`

Raises a done story's maturity, from `poc` to `mvp` or `production`, or from
`mvp` to `production`, so it is worked again from Gate 1. Only a person runs it;
`/sdlc:promote` does the same.

```console
$ sdlc promote AUTH-3 mvp
```

The record the story was done with is kept, and `sdlc log` still reads it. No
command lowers a maturity.

## `sdlc remap`

Puts a landed story's change to `CODEMAP.md` on trunk, or drops it. You need it
only after `sdlc stop` warned that the map did not apply. Only a person runs it;
`/sdlc:remap` does the same.

```console
$ sdlc remap AUTH-3
```

Read the kept change first: the commit is made from it and nobody reviewed it.

| Flag | What it does |
| --- | --- |
| `--replace` | put the kept sections over whatever trunk's map holds under their headings |
| `--drop` | discard the kept change and commit nothing |

## `sdlc staffing assign`

Chooses the model or effort an agent is asked for on one story. Only a person
runs it; `/sdlc:assign` does the same.

```console
$ sdlc staffing assign security --model opus --effort high --reason "this one touches the installer"
AUTH-3  assigned by a person: security: sonnet at high -> opus at high
```

[Agents](the-agents.md) says when this is worth doing.

| Flag | What it does |
| --- | --- |
| `--model` | the model to ask for, one of `team.models` |
| `--effort` | the effort to ask for, one of `team.efforts` |
| `--reason` | why. Required |
| `--story` | a story that has been started, instead of the one being worked on |

## `sdlc status`

Shows which story is being worked on, which gates it has passed, and what waits
in the backlog. It changes nothing, so run it any time.

```console
$ sdlc status
No iteration running.

  backlog  1 todo · 2 ready
  next up  AUTH-3  Reject expired sessions

A person runs `sdlc start`, or types /sdlc:next in Claude Code, to begin.
```

Inside a story's worktree it lists each gate, the tests, the cost so far, open
findings and what to do next. A story waiting for you, a story landing and a
landed story you still owe a try-out each get a line of their own.

## `sdlc story list`

Lists the backlog and says what holds each story back.

```console
$ sdlc story list
> AUTH-3  ready   1  Reject expired sessions
  AUTH-4  ready   2  Rotate session tokens  (waiting on AUTH-3)
  AUTH-5  todo    3  Log failed sign-ins

> is what `sdlc start` would pick.
```

[Writing stories](guides/writing-stories.md) explains statuses, priorities and
dependencies.

## `sdlc story show`

Prints one story as the backlog holds it, so you needn't read the whole
backlog.

```console
$ sdlc story show AUTH-3
{
      "id": "AUTH-3",
      "title": "Reject expired sessions",
      "status": "ready",
      "priority": 1,
      "acceptance_criteria": [
        {
          "id": "AC-1",
          "text": "WHEN a request carries a session token whose expiry is in the past, the API shall respond 401 and shall not read the session store."
        }
      ]
    }
```

## `sdlc log`

Looks back over the stories committed to trunk, and what each went through:
review rounds, blocks, findings, freezes you lifted, questions put to you, and
cost. It changes nothing.

```console
$ sdlc log
27367e1d65c8..8edf4f0e2a43  AUTH-3  Reject expired sessions
  rounds     tests_frozen 1 · design_review 2 · verifier_review 1 · code_review 2
  blocks     1: design_review architect (round 1)
  spent      $32.84
```

It starts after the last commit you gave to `sdlc ack`. Don't `git revert` the
whole range, as other work may sit inside it; read it commit by commit.
[Reviewing what landed](guides/reviewing-what-landed-on-trunk.md) shows
how.

| Flag | What it does |
| --- | --- |
| `--since` | list stories committed after this commit, instead of after the last acknowledged |
| `--all` | list every committed story. Not with `--since` |

## `sdlc cost`

Shows what a story has cost so far, against its budget.

```console
$ sdlc cost
AUTH-3  $32.84 spent of $60.00 (54.7%)
```

The budget is `budget.per_story_usd` in your configuration. Nothing blocks when
it is passed. See [Tracking cost](guides/tracking-what-a-story-costs.md).

| Flag | What it does |
| --- | --- |
| `--story` | the story to report on, when it is not the one being worked on |

## `sdlc trace`

Shows where a story's time and tokens went: how long each gate took, what each
kind of agent used, and which commands ran. It only reads.

```console
$ sdlc trace AUTH-3
```

The report gives the time of each gate split between agents, waiting on you and
the gaps between iterations, then the tokens each kind of agent used, the shell
commands and test runs, refusals, and the review rounds.

`sdlc trace --all` puts every story side by side, with the median of each
column.

| Flag | What it does |
| --- | --- |
| `--all` | every story with a record, side by side |

## `sdlc cost add`

Records an amount spent on a story. `sdlc` doesn't measure money: whoever runs
the session reports it.

```console
$ sdlc cost add --usd 1.42 --note "gate 4, five reviewers"
AUTH-3  $1.42 spent of $60.00 (2.4%)
```

When the spend crosses a fraction in `budget.alert_fractions`, it says so once.

| Flag | What it does |
| --- | --- |
| `--usd` | the amount spent, in US dollars. Required |
| `--note` | what it was spent on |
| `--story` | the story it was spent on, when no iteration is running on it |

## `sdlc version`

Prints the version you are running. Include it when you report a problem.

```console
$ sdlc version --short
```

| Flag | What it does |
| --- | --- |
| `--short` | print only the semantic version |

## `sdlc completion`

Prints a completion script for `bash`, `zsh`, `fish` or `powershell`, so Tab
completes commands and flags. `sdlc completion zsh --help` says how to load it.

```console
$ sdlc completion zsh > "${fpath[1]}/_sdlc"
```

| Flag | What it does |
| --- | --- |
| `--no-descriptions` | leave the descriptions out of the completions |

## Commands the agents run

You will read these in a transcript. Each is one step of a gate. They are here
so you know what a line means.

### `sdlc gate`

Records the outcome of one gate: `pass`, `fail` or `pending`. A `fail` sends
the later gates back to pending. `sdlc gate implementation pass` first runs
your configured commands.

### `sdlc artifact`

Stores a gate's document (`analysis`, `threats`, `test_plan`, `plan`,
`verification`, `retro`) for the story. `artifact list` names them,
`artifact write` stores one, and `artifact diff plan` shows what changed in the
plan since a reviewer last read it.

### `sdlc codemap`

`codemap write` stores the sections a story adds to `CODEMAP.md`. `sdlc stop`
puts them on trunk once the story has landed.

### `sdlc review`

`review add` records one reviewer's verdict (`approve`, `block` or `note`) with
the findings it counts. `review list` shows which reviews each gate expects and
where they stand. [When a reviewer blocks](guides/when-a-reviewer-blocks.md)
shows what happens next.

### `sdlc finding`

`finding list` reads one reviewer's findings. `finding close` closes one as
fixed, declined or referred to you. A design review's open finding stops the
verification gate, and a design or code review's stops the commit gate.

### `sdlc decide`

Records an implementation decision the loop made for itself, with the options
it weighed and why. `sdlc log` shows each one. Product decisions come to you
with `sdlc escalate`.

### `sdlc staffing`

`staffing show` prints which agents a story needs and the model and effort each
is asked for. The project manager runs `staffing set` once and `staffing amend`
as the work shows what it needs.

### `sdlc team`

`team failure` records that an agent's run failed. After `team.retries` failures
the story comes to you.

### `sdlc freeze`

Locks the acceptance tests by content at Gate 3, once the test reviewer has
approved them. New tests are expected to fail.

### `sdlc refreeze`

Takes a corrected set of frozen tests into the freeze without a person, when
the correction keeps the same criteria and test names, still fails on the
original code, every staffed test reviewer approves it and the story has a
correction left under `freeze.max_corrections`.

### `sdlc escalate`

Hands the story to you and ends the iteration. You answer with
`sdlc approve`.

### `sdlc sandbox`

Gives an agent a repository of its own to prototype, reproduce or compare in.
The agent runs `sdlc sandbox --agent sdet` from the story's worktree, once a
round, and works in the directory it prints, under `.git/sdlc/sandboxes/`.
Each call makes the sandbox afresh from the story's worktree as it is
(`--at now`, the default), or from the story's base with `--at base`, and git's
fsmonitor is off there.
`sdlc status` lists a story's sandboxes. The landing and `sdlc release` remove
them, and `sdlc start` removes those of a dropped story. Commands that read the
loop's state, `sdlc status` included, are refused inside a sandbox.

### `sdlc hook`

What the plugin calls on every tool call to enforce the rules in
[Enforcement](enforcement.md). You never run it.
