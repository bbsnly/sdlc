# Enforcement

- [Introduction](#introduction)
- [When the rules apply](#when-the-rules-apply)
- [Your decisions](#your-decisions)
- [Frozen tests](#frozen-tests)
- [Each agent's job](#each-agents-job)
- [Records](#records)
- [Your configuration](#your-configuration)
- [Git and commits](#git-and-commits)
- [Staying inside](#staying-inside)
- [Rarely seen](#rarely-seen)
- [What the hook does not do](#what-the-hook-does-not-do)
- [Turning enforcement off](#turning-enforcement-off)
- [Seeing what happened](#seeing-what-happened)

## Introduction

A rule an agent is only asked to keep is advice. So `sdlc` installs a hook that
checks every tool call your agent makes: each file it is about to write and
each shell command it is about to run. The hook refuses the few that would get
round a gate, such as committing early, editing a frozen test or approving its
own work.

A refusal says what the rule is, what to do instead, and the rule's name in
square brackets:

```text
this story has not been through the gates that come before committing: dor has not passed. Instead: finish the gates -- `sdlc status` shows where this story stands; committing without them is for the person running the session to decide [commit-gate]
```

Most of the time the agent reads that and carries on by itself. The hook is
asked only about what an agent does, never about what you type in your own
terminal, so everything it keeps from an agent stays open to you.

This page groups the rules by the idea behind them and lists each one by the
name a refusal prints. If you have a refusal in front of you, start with
[Why was I refused?](guides/why-was-i-refused.md).

## When the rules apply

Nothing is enforced unless the project has a `.sdlc/config.json` and
`SDLC_ENFORCE` was not `0` when the session started. Within such a project:

- In every session, with or without a story, an agent cannot run your commands
  (`approve`, `unfreeze`, `ack`, `remap`, `release`, `promote` and
  `staffing assign`; `unfreeze` only while a story is under way or waiting for
  you). Nor can it change Claude Code's own configuration, start another
  Claude Code session or turn enforcement off. These are the rules under
  [Your decisions](#your-decisions), [Staying inside](#staying-inside) and
  [Rarely seen](#rarely-seen), and `claude-config-is-the-persons` and
  `agents-config-is-the-persons` under [Your configuration](#your-configuration).
- All the other rules apply to the session working a story (the one where
  `/sdlc:next` was typed) and to its agents. A second session open in the same
  repository is left alone.

A session that ends its turn mid-story is sent back to work. After three stops
in a row with nothing recorded, the story is handed to you, and `sdlc status`
shows it as waiting.

## Your decisions

Approving a story, lifting the freeze, acknowledging the log and the few others
are yours alone. An agent that could make them would be vouching for its own
work. You make each one with a slash command such as `/sdlc:approve AUTH-3`, or
by running the command in your own terminal, as
[Approvals](guides/human-approval-gates.md) shows.

### approval-is-a-human-decision

An agent can't run `sdlc approve`. It says what you must decide and stops; you
type `/sdlc:approve <ID>`.

### unfreeze-is-a-human-decision

An agent can't run `sdlc unfreeze`. It names the wrong test and the criterion
it gets wrong; you type `/sdlc:unfreeze`.

### acknowledgement-is-a-human-decision

An agent can't run `sdlc ack`. You read `sdlc log` and type `/sdlc:ack`.

### remap-is-a-human-decision

An agent can't run `sdlc remap`. You choose what trunk's `CODEMAP.md` says and
type `/sdlc:remap <ID>`.

### release-is-a-human-decision

An agent can't run `sdlc release`. You move a story to another checkout with
`/sdlc:release <ID> --reason "..."`.

### promote-is-a-human-decision

An agent can't run `sdlc promote`. You decide when a story is built to a
higher maturity and type `/sdlc:promote <ID> <maturity>`.

### assignment-is-a-human-decision

An agent can't run `sdlc staffing assign`. You pin a model or effort for an
agent with `/sdlc:assign`.

### stop-is-a-human-decision

An agent can't run `sdlc stop` while the story still has a gate to pass. It
works the next gate or escalates; you end a story part-way with `sdlc stop` in
your own terminal.

## Frozen tests

Once the tests are frozen, no agent edits them or adds another, and the agent
that writes the code never writes tests. When a test is wrong, a fresh test
author corrects it, or you lift the freeze.
[When a frozen test is wrong](guides/when-a-frozen-test-is-wrong.md) walks
through it.

### frozen-test-is-not-edited

The file tools won't edit a frozen test. The agent changes the code, or says
the test is wrong and stops.

### frozen-test-through-the-tool

A shell command can't write, move or delete a frozen test. Reading one is
never refused. A change by a route the hook does not read is caught at the
next gate that checks the frozen tests, and again when the story lands
([What the hook does not do](#what-the-hook-does-not-do)).

### no-new-test-after-the-freeze

Once the tests are frozen, no new test file can be added. A fresh test author
adds the case through `sdlc refreeze`, or you lift the freeze.

### implementer-does-not-write-tests

The implementer can't write a test file. It makes the existing tests pass, or
says they are wrong and stops.

### implementer-does-not-refreeze

The implementer can't run `sdlc refreeze`. A fresh test author corrects the
test.

## Each agent's job

The session delegates, the test author writes tests, reviewers review and
record their own verdicts, and the project manager only staffs. A reviewer that
changed the work would be reviewing its own.

### orchestrator-delegates

Mid-story, the session itself, and any subagent the loop does not know, can't
write files outside `.sdlc/` and `CODEMAP.md`. It hands the work to the agent
whose gate it is.

### sdet-writes-tests-only

The test author writes tests, the story's directory and `CODEMAP.md`, and
nothing else. If your fixtures live somewhere unrecognised, add the directory
to `paths.tests` between stories.

### researcher-writes-analysis-only

The researcher writes only in the story's directory and `CODEMAP.md`. It
stores its documents with `sdlc artifact write`.

### reviewer-reviews

A reviewer can't write outside the story's directory. It says what is wrong and
records its verdict with `sdlc review add`.

### bookkeeper-writes-the-retro-and-the-map

The bookkeeper writes the retro and `CODEMAP.md` and nothing else. It stores
the retro with `sdlc artifact write retro`.

### review-is-recorded-by-its-reviewer

Only the reviewer a review names can run `sdlc review add` for it. The session
delegates to the reviewer, which records its own verdict.

### staffing-is-recorded-by-the-project-manager

Only the project manager can run `sdlc staffing set` and `sdlc staffing amend`.
The session delegates to it.

### project-manager-only-staffs

The project manager runs no `sdlc` command except staffing and the ones that
only read. It records the staffing and reports anything else in its result.

## Records

`sdlc` commands write the loop's records, never an agent by hand, so what you
approve from is what happened.

### loop-state-through-the-tool

A shell command can't write or delete the loop's own files, or throw the
working tree away wholesale. The agent uses `sdlc artifact write`,
`sdlc review add`, `sdlc gate` and `sdlc decide`, and removes only what the
story made, by name.

Nor can git be pointed at your project or another checkout to change it, with
`--git-dir` or `--work-tree`, with `-c core.worktree=...`, with `GIT_DIR`,
`GIT_WORK_TREE`, `GIT_COMMON_DIR` or `GIT_INDEX_FILE` set on the same line, or
through a git directory that leads into the repository's own. Reading that way
is not refused. A repository whose own configuration points its work tree at
your project is not judged: see
[What the hook does not do](#what-the-hook-does-not-do).

### gate-record-is-written-by-the-tool

Nobody edits a story's `gate-record.json`, or anything kept at an earlier
maturity. The agent records an outcome with `sdlc gate <name> pass|fail`.

### review-is-written-by-the-tool

Nothing is written by hand under a story's `reviews/` directory. A reviewer
uses `sdlc review add`.

### gate-artifact-is-written-by-the-tool

Nobody edits a gate's document directly. The agent whose gate it is stores it
with `sdlc artifact write <name>`.

### trace-is-written-by-the-tool

A story's `trace.jsonl` is never written by hand. Read it with
`sdlc trace <ID>`.

### decisions-are-written-by-the-tool

`DECISIONS.md` and `HARDENING.md` are never written by hand. The agent uses
`sdlc decide` and `sdlc finding close`.

### commands-run-as-configured

`sdlc gate implementation pass`, `sdlc freeze` and `sdlc refreeze` can't share
a line with a change to the environment, as `GOFLAGS=... sdlc freeze` would.
The agent runs the call alone; a setting your commands need goes in
`.sdlc/config.json`.

## Your configuration

`.sdlc/config.json`, `CLAUDE.md`, the backlog, the review policy and your
Claude Code configuration are what a story is judged against. You change them
by hand, between stories.

### write-protected-path

The file tools can't write to `.git`, `.sdlc/config.json`, `.sdlc/state`,
`CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`, `.claude` and `.agents`, at any
depth and whatever the case: `docs/agents.md` counts as `AGENTS.md`. You
change them by hand, between stories. The one exception is an agent's own
[sandbox](#repository-of-its-own) under `.git/sdlc/sandboxes/`. There the file
tools can't write `.sdlc/state` or `.sdlc/config.json`, and only git writes the
sandbox's own `.git`.

### protected-path-through-the-tool

A shell command can't write or delete those files, the backlog or the review
policy. You change them by hand.

### backlog-is-not-edited

The file tools can't write to the backlog. If a story's criteria or risk tier
are wrong, the agent says so and you edit it. See
[Writing stories](guides/writing-stories.md).

### review-policy-is-not-edited

The review policy is not written by an agent. You change it on trunk, between
stories.

### claude-config-is-the-persons

An agent can't write your Claude Code configuration (`~/.claude`,
`~/.claude.json`) or run commands such as `claude config set` or
`claude plugin install`. It says what it wants changed; you change it.

### agents-config-is-the-persons

An agent can't write your `~/.agents`, the folder other agent tools load skills
from. You add a skill there by hand.

### instructions-above-the-project

`CLAUDE.md` or `AGENTS.md` in a directory above the project can't be written by
an agent. It writes inside the project, or you change them.

## Git and commits

Nothing reaches your history until the gates have passed.

### commit-gate

`git commit`, and the git commands that make commits, wait until every gate
before the commit has passed, the work is unchanged since it was approved and,
for a story that waits for you, you have approved it. The agent finishes the
gates; committing without them means you end the story with `sdlc stop`.

### commit-in-another-checkout

An agent can't commit in another checkout of the repository. It commits from
the checkout that holds its story.

### branch-through-the-tool

Pushing, fetching and moving, deleting or resetting branches in your
repository are off limits to an agent. The loop lands a finished story itself;
you push and fetch in your own terminal. A push into your repository from
another one is not refused: see
[What the hook does not do](#what-the-hook-does-not-do).

### worktree-through-the-tool

An agent can't run any `git worktree` action but `list`. `sdlc start` makes a
story's worktree.

### worktree-setting-through-the-tool

An agent can't change `core.worktree` or `core.bare` with `git config`. You
change them in your own terminal.

### repository-of-its-own

An agent's `git init`, `git clone`, `git worktree add`, a `git submodule` that
clones, and git's importers such as `git svn clone` are refused
([SDLC-E0101](troubleshooting.md#sdlc-e0101)). Each repository an agent made
could start a git fsmonitor daemon that nothing stopped, and hundreds of them
once filled a machine's memory. The session itself is not refused these. A
command git runs for the agent, such as `git bisect run git init`, is not
read: see [What the hook does not do](#what-the-hook-does-not-do).

Instead, the agent runs `sdlc sandbox --agent <name>` from the story's worktree
and works in the directory it prints, where it may write, commit and branch
freely ([`sdlc sandbox`](commands.md#sdlc-sandbox)). A sandbox whose git
configuration leads somewhere else is not treated as the agent's own.

## Staying inside

### write-outside-repository

The file tools can't write outside the repository, or into another checkout of
it. The agent works inside its own checkout. A shell command may still write a
scratch file elsewhere.

### enforcement-stays-on

An agent can't set `SDLC_ENFORCE`, `SDLC_BIN`, `CLAUDE_PROJECT_DIR` or
`CLAUDE_CODE_SESSION_ID`, or change the variables that tell your session from
an agent's. You turn enforcement off yourself, as shown below.

### story-stays-in-its-session

An agent can't start another Claude Code session, or one in a terminal of its
own. It hands the work to its own agents.

## Rarely seen

You are unlikely to meet these. Where the hook cannot tell what a command does,
it stops rather than guesses, and says how to write the command so it can read
it.

### slash-command-is-a-human-decision

An agent can't run the hook by hand to pass for your typed slash command. Type
the command yourself.

### recorded-event-comes-from-the-host

An agent can't run the hook by hand on the events Claude Code reports, so the
story's measurements stay Claude Code's. To see what the hook answers, an
agent can run `sdlc hook PreToolUse`.

### not-checked-in-time

The hook could not finish checking a call within its own 25 second deadline, so
it refused it to be safe. No rule was broken. The agent runs a long command
again in shorter parts.

### command-too-deep-to-read

A command nested too deeply to read is refused. The agent writes it as
separate commands.

### git-command-cannot-be-read

A git command whose subcommand or alias the hook cannot read, such as
`git $CMD prune`, is refused. So is git that would write through a git
directory the hook cannot place, and `git config --edit` of git's own
configuration. The agent spells the
command out, and changes a setting one at a time.

### archive-members-unknown

An archive can't be extracted into the project when the hook cannot read what
is in it. The agent extracts it under the temp directory and copies in the
files it needs.

### directory-entries-unknown

A glob write or removal is refused when the directory could not be listed in
full. The agent names the files, or uses a narrower glob.

### too-many-links

A command whose paths go through too many symbolic links is refused. The agent
names the real place.

### path-too-long

A command with a path longer than the system looks up in one go is refused.
Shorten the path, or run the command yourself.

## What the hook does not do

`sdlc` is a discipline tool, not a sandbox. It keeps an agent that is trying to
do the right thing to the shortest legitimate route. It does not defend
against one that is set on getting out.

The hook reads commands and does not confine them. A command it cannot read
runs with your privileges, and some spellings get past every rule. Among them:

- a script run from a file, or a program the hook does not look through;
- a command git runs on the line's behalf: `git submodule foreach`,
  `git bisect run`, `git difftool -x`, or a pager or editor git starts. Such a
  command can make a repository or change a file;
- a repository outside your project whose own configuration points its work
  tree at your project or a story's worktree, so that `git checkout -f -- .`
  there overwrites your files, frozen tests included. `git status` in that
  checkout shows the change;
- a push from another repository, an agent's sandbox included, to your
  project's path, which writes a branch into your repository;
- a directory that one command line turns into a git directory of your
  repository and then enters with `git -C` or `cd`.

What matters most has a second line: your decisions refuse themselves in any
process Claude Code started, and `sdlc gate` refuses a pass for a gate that did
not happen, so a commit made behind the hook's back is caught at the next gate
and again when the story lands. A frozen test changed behind it is caught at
the next gate that checks the frozen tests, and again when the story lands.

The hook never blocks your session because of a fault of its own. A call it
cannot read goes through, with a message beginning `sdlc:`.
[Troubleshooting](troubleshooting.md#warnings-the-hook-prints) lists each one.
Four things are not let through that way, because breaking them would be the
way round: a freeze or gate record it cannot read, a main checkout it cannot
find from a story's worktree, a working tree it cannot measure while your
approval is awaited, and running out of time.

A shell spelling that gets past a rule is the most useful report this project
gets. Send it privately through
[GitHub's private vulnerability reporting](https://github.com/bbsnly/sdlc/security/advisories/new),
and see [SECURITY.md](../SECURITY.md). A rule that is wrong for your project is
not a hole: open an issue and say which.

## Turning enforcement off

To debug the loop itself, start one session with `SDLC_ENFORCE` set to `0`:

```console
$ SDLC_ENFORCE=0 claude
```

It must be exactly `0`, and it is read from the environment the session starts
with. That session refuses nothing, is not sent back mid-story and runs no
formatter. Your slash commands still run, and the commands that are yours still
[refuse themselves](troubleshooting.md#sdlc-e0079) when an agent runs one. If you
reach for this during ordinary work, the rule in your way is probably wrong for
your project, so please open an issue.

## Seeing what happened

A hook that allows a call says nothing, so start Claude Code with
`SDLC_DEBUG_FILE` set to see every decision:

```console
$ SDLC_DEBUG_FILE=/home/<user>/sdlc-hook.log claude
```

The last line of each call is the decision:

```text
time=2026-11-24T10:50:42.155+01:00 level=DEBUG msg="hook decision" event=PreToolUse considered=true allowed=false rule=commit-gate via=released
```

`allowed` says whether the call went through and `rule` names the rule that
refused it. `considered` is `false` when the hook never reached the rules, for
instance because the session is not the one working the story.
`sdlc trace <ID>` counts a story's refusals by rule and by agent.
