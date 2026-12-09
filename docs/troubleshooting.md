# Troubleshooting

- [Reading a refusal](#reading-a-refusal)
- [Where to run a command](#where-to-run-a-command)
- [Warnings the hook prints](#warnings-the-hook-prints)
- [Your machine runs hot or fills its memory](#your-machine-runs-hot-or-fills-its-memory)
- [Setting up](#setting-up)
- [The backlog and stories](#the-backlog-and-stories)
- [Starting a story](#starting-a-story)
- [When the loop waits for you](#when-the-loop-waits-for-you)
- [Tests and the freeze](#tests-and-the-freeze)
- [Gates and reviews](#gates-and-reviews)
- [Findings, decisions and runs](#findings-decisions-and-runs)
- [Staffing](#staffing)
- [Landing a story](#landing-a-story)
- [The hook's path checks](#the-hooks-path-checks)
- [Agents' sandboxes](#agents-sandboxes)
- [Retired codes](#retired-codes)

`sdlc` has stopped and told you why. Don't worry: it stops when a rule you rely
on was about to be broken, or when something it needs is missing, and every
stop comes with a way through.

This page has an entry for every error code. Each entry is short and stands
alone, so read only the one you came for. Search for the code, such as
`SDLC-E0050`. A code keeps its meaning for good, so one in an old log still
describes the same problem.

## Reading a refusal

A refusal ends with a code and a link to its entry:

```console
$ sdlc start
sdlc: there is no story to start

  why  of 1 story, 0 done and 0 blocked; AUTH-3 is held by another checkout of this repository
  fix  add the next story, or unblock one — "sdlc story list" shows each story's status and what any blocked one is waiting on

  SDLC-E0010  https://github.com/bbsnly/sdlc/blob/main/docs/troubleshooting.md#sdlc-e0010
```

The first line says what happened. `why` says why `sdlc` stopped. `fix` says
what to do next, and it is the first thing to read. The entry here adds the
causes and the cases where `fix` is not the whole answer.

> [!NOTE]
> A refusal that names a rule in square brackets, such as `[commit-gate]`,
> comes from the hook, not the command. [Why was I
> refused?](guides/why-was-i-refused.md) shows how to read one.

## Where to run a command

Each story is worked in a worktree of its own: a second checkout at
`.sdlc/worktrees/<ID>`, on the branch `story/<ID>`. Your project's directory is
the main checkout. Nearly every command that acts on a story runs in that
story's worktree. `sdlc status` names it on the `held` line:

```console
$ cd .sdlc/worktrees/AUTH-3
```

Starting a story, changing your settings or your backlog, and anything an entry
says to do "on trunk" happen in the main checkout. Trunk is the branch your
finished work lands on, whatever your project calls it.

A few commands are yours alone. [Commands](commands.md) lists them and says
what "your own terminal" means.

Where an entry says "the session", it means the Claude Code session working the
story. It meets most refusals before you do. Where a fix is yours, the session
hands you the story and stops.

## Warnings the hook prints

A warning starts with `sdlc:` and appears in the session working a story. The
call it is about goes through, but a rule you rely on is off until you fix what
it names. The gates do not depend on the hook, so a frozen test changed in the
meantime is still refused at the gates with [SDLC-E0025](#sdlc-e0025).

### `the sdlc binary was not found, so nothing is being enforced`

The plugin is installed, but it cannot find the `sdlc` command. Install it by
any route in [Installation](installation.md), or type `/sdlc:next`, which
offers to install it, then check with `/sdlc:doctor`.

A desktop app keeps the `PATH` it started with: quit it fully and open it
again, or set `SDLC_BIN` in the
[local environment editor](claude-desktop.md#setting-variables). If a download
fails its checksum, open a new session, and if it fails again, don't run it.

### A slash command did not run

You typed one of your commands, such as `/sdlc:approve`, and it said it did
not run. Nothing was changed. The hook runs it only when it can tell you typed
it yourself, and the answer names the environment variable that failed.

Most often the session was started from a terminal that Claude Code opened.
Quit that terminal and start the session from one you opened yourself. If the
answer names `AI_AGENT`, update Claude Desktop or Claude Code. In Claude
Desktop you can also type the command as a `!` line, as in
`!sdlc approve AUTH-3`.

### Nothing is refused

You expected the hook to refuse something and it did not. Run `sdlc doctor` in
the story's worktree. Most often no session is recorded as working the story:
type `/sdlc:next <ID>` in the session that should. [When nothing was
refused](guides/why-was-i-refused.md#when-nothing-was-refused) lists the other
causes.

### The hook ran out of time

The hook took too long to check a call, so it refused it to be safe
(`not-checked-in-time`). No rule was broken. Try the call again, a long command
in shorter parts. If it is refused again, start Claude Code with `SDLC_DEBUG_FILE` set to a file, repeat
the call and read the `hook decision` line.

### `sdlc trace` shows nothing was recorded

The trace is missing or short. Restart Claude Code after a plugin update, type
`/sdlc:next <ID>` in the session that should work the story, and check that
Claude Code is 2.1.309 or later.

### `... is not treated as your sandbox`

An agent's [sandbox](the-loop.md#agents-sandboxes) has a git configuration
that could send git into another checkout: its `.git/config` or
`.git/config.worktree` sets a worktree, includes another file, turns on
`worktreeConfig`, or is over 1 MiB. Until it is made again, its writes are
judged as writes to your repository's git directory. The agent runs
`sdlc sandbox --agent <name>` again from the story's worktree.

## Your machine runs hot or fills its memory

Where git's configuration turns `core.fsmonitor` on, git starts a
`git fsmonitor--daemon` for each repository it works in, and the daemon keeps
running. `sdlc` and its sandboxes run git with fsmonitor off, but git run in a
story's worktree can still start one. Once a story has landed and its worktree
is gone, `sdlc` leaves nothing of it running. List and stop the daemons:

```console
$ ps -ax | grep fsmonitor--daemon
$ git -C '<directory>' fsmonitor--daemon stop
```

`commands.test`, `commands.coverage` and the build also run in full for every
gate that runs them, so several sessions at once multiply their cost. On a
small machine, work fewer stories at once.

## Setting up

### SDLC-E0001

You ran `sdlc` outside a Git repository. Change into your repository, or run
`git init` in a new project. If the message names `GIT_CEILING_DIRECTORIES`,
don't run `git init`: you may already be inside a repository the variable
hides. Take the directory out of it.

### SDLC-E0002

This repository has no `.sdlc/config.json`. If you want the loop here, run
`sdlc init` in the root, or type `/sdlc:init`, and commit what it wrote before
you start a story.

### SDLC-E0003

`sdlc init` found settings already there and stopped. Edit `.sdlc/config.json`
yourself. To start again from the defaults, between stories, run
`sdlc init --force`.

### SDLC-E0004

`.sdlc/config.json` is not valid JSON, or a setting holds the wrong kind of
value. The message names the line or the setting. Trailing commas and `//`
comments are the usual causes. Correct it on trunk and run `sdlc doctor`. If
the file is past saving, delete it and run `sdlc init` again.

### SDLC-E0005

A file the loop depends on cannot be read, usually because it was edited or
merged by hand. Run `sdlc doctor`, which names every such file. Restore a
committed one from git, or fix its permissions. If `sdlc` itself left a file
unreadable, please [open an issue](https://github.com/bbsnly/sdlc/issues).

### SDLC-E0006

`sdlc` could not write its records, or another `sdlc` command was running at
the same time. Check that `.sdlc/` is writable and the disk not full. If the
message names a running command or a landing, wait for it to finish and run
yours again. If the story is only partly handed over, run `sdlc status` first.

### SDLC-E0021

A git command `sdlc` ran did not finish. Check that git is installed and that
this directory is a repository git can read. `sdlc doctor` helps. If the
message says a gate failure was not recorded, run the same command again once
git works.

### SDLC-E0045

`.sdlc/config.json` is valid JSON, but a setting in it holds a value `sdlc`
cannot use. The message names every such setting. Change each one on trunk and
run `sdlc doctor`. A `version` higher than yours means a newer release wrote
the file: update `sdlc`. Settings are in [Configuration](configuration.md).

### SDLC-E0052

This repository has no main checkout where `sdlc` can keep the backlog. It is
a bare repository, or a linked worktree of one made with
`git init --separate-git-dir`, or of a submodule. Work in a clone made without
`--bare`, or in the main checkout.

### SDLC-E0087

Your settings still hold something the `team` section replaced: a `staffing`
section, or `reviews.gate7_advisory` set to `true`. Move each setting the
message names to its key under `team`, delete the old one, and edit on trunk.
[Configuration](configuration.md#team) has the table.

### SDLC-E0088

The `team` section of `.sdlc/config.json` cannot be used. The message lists
every problem: an agent that does not exist or is named twice, or a value out of
range. Correct each one on trunk and run `sdlc doctor`.

## The backlog and stories

### SDLC-E0007

The backlog file is not where your settings say. Run `sdlc init` to create one,
or point `backlog.path` in `.sdlc/config.json` at the file you use.

### SDLC-E0008

The backlog is not valid JSON, or a story in it is missing something. The
message names the story. Every story needs an `id`, a `title` and a `status`
from the schema. Correct it and try again. [Writing stories](guides/writing-stories.md)
lists the fields.

### SDLC-E0009

No story has the id you gave. Ids match exactly, capitals included. Run
`sdlc story list` to see the ids you can use.

### SDLC-E0010

There is no story to start. A bare `sdlc start` takes only a `ready` story.
Run `sdlc story list` to see what holds each one back: mark a settled `todo`
story `ready`, finish the story another waits for, or write the next story. A
story that is `done`, `blocked` or `dropped` cannot be started by name either.

### SDLC-E0015

A story's id cannot be a name on disk. Rename it so it holds only letters,
digits, dots, dashes and underscores, as in `AUTH-3`. If the message says
`.sdlc/state/active does not name a story`, run `sdlc stop` and start the story
again.

### SDLC-E0044

The story has no acceptance criteria, so Gate 1 cannot pass. Write the
`acceptance_criteria` in your backlog, each one a behaviour you can observe.
[Writing stories](guides/writing-stories.md) shows how.

## Starting a story

### SDLC-E0011

You ran a command that acts on the story being worked on, in a checkout with
no story under way. Run `sdlc status`, then `cd .sdlc/worktrees/<ID>` and run it
again there. A `fix` line saying to run `sdlc start` fits only a story not yet
started. After a hand-over, name the story: `sdlc approve <ID>`, or
`sdlc cost add --story <ID>`.

### SDLC-E0012

This checkout is already working a story. To work a second one at the same
time, run `sdlc start <ID>` from the main checkout, in a second Claude Code
session. Don't run `sdlc stop` in a story's worktree to make room. With
`git.worktrees` off, finish the story or put it down with `sdlc stop`.

### SDLC-E0033

Every gate of this story has passed. If it waits to land, run `sdlc stop` in its
worktree. If it is done and has to come back, record a gate as failed to reopen
it: `sdlc gate code_review fail --story <ID> --note "<why>"`.

### SDLC-E0038

With `git.worktrees` off, you started a story while this checkout is not on
trunk. Run `git switch <trunk>` and start again. With worktrees on, which is
the default, this never happens.

### SDLC-E0039

With `git.worktrees` off, the checkout holds uncommitted work that belongs to no
story. Commit it, stash it or discard it, then start again. Straight after
`sdlc init`, it is usually the contract section it added: commit that.

### SDLC-E0040

Your trunk is behind `origin`, and `git.remote` is on. Run `git pull --rebase`
on trunk, then start again.

### SDLC-E0041

Trunk failed `commands.smoke` before the story changed anything. Fix trunk, or
revert what broke it. Often the check fails only because a new worktree has no
installed dependencies: have the smoke command install them, and commit that to
trunk. [Tuning commands](guides/tuning-commands-for-your-stack.md) shows how.

### SDLC-E0048

A command that changes a story ran in a Claude Code session other than the one
working it. Nothing changed. To move the story to this session, type
`/sdlc:next` here. To answer for it yourself, use your own terminal.

### SDLC-E0050

You named a story in a checkout that does not hold it. The `why` line names the
one that does. Run the command there. To move the story here instead, see
[Stopping and resuming a
story](guides/stopping-and-resuming-a-story.md#moving-a-story-to-another-checkout).
If the message says this directory is a sandbox, run the command from the
checkout that holds the story, not from an agent's
[sandbox](the-loop.md#agents-sandboxes).

### SDLC-E0051

The checkout that holds the story is gone. Release the story from any
checkout, with `/sdlc:release <ID> --reason "<why>"` or `sdlc release <ID>
--reason "<why>"`, then run the command again.

### SDLC-E0053

`sdlc start` could not make the story's worktree, and removed what it had made.
The message names what is in the way. Most often trunk has no committed
`.sdlc/config.json` yet: commit the files `sdlc init` wrote and start again.
Leftover worktrees are removed with `git worktree remove` and `git branch -d`,
after you check for commits you need.

## When the loop waits for you

### SDLC-E0035

You approved a story that is not waiting for an answer. Nothing needs
answering. `sdlc status` shows which stories do wait for you. For a landed
story that owes a real run, the fix gives the command that records it.

### SDLC-E0036

The loop handed you the story with a question. Read it in `sdlc status`, then
answer in the story's worktree: `/sdlc:approve <ID>`, or `sdlc approve <ID>` in
your own terminal. To send the work back, add `--reject "<why>"`. Then type
`/sdlc:next <ID>`.

### SDLC-E0037

Your project holds this story for your approval, and nobody has approved the
work as it now stands. Read the story's changes in its worktree, then approve
them there. A change after your approval needs approving again.
[Approvals](guides/human-approval-gates.md) explains why a story waits.

### SDLC-E0046

A commit was made in the story's checkout before its commit gate. The session
hands you the story. Decide whether the new commits stay, answer with
`/sdlc:approve <ID>`, and type `/sdlc:next <ID>`. The story carries on from
where its branch now is.

### SDLC-E0047

`sdlc log` cannot tell where you read up to, because the commit you last
acknowledged is gone. Run `/sdlc:ack`, or `sdlc ack --through <commit>` in your
own terminal, with a commit git has. Meanwhile `sdlc log --all` lists every
story.

### SDLC-E0079

One of your commands ran in a process Claude Code started, where `sdlc`
cannot tell you from the agent. Type the slash command, or run the command in a
terminal you opened yourself. If you did, quit the terminal app fully and open
it again from the Dock or Start menu.

### SDLC-E0096

`sdlc promote` did not raise the story's maturity. The `why` line gives the
reason: the story is not done, or the maturity is not above its own. Finish the
story first, or name `poc`, `mvp` or `production` above the one it was done at.

## Tests and the freeze

### SDLC-E0022

The tests are already frozen. Usually nothing needs doing. If they have to
change, the test author corrects them and `sdlc refreeze` takes the correction.
Otherwise lift the freeze first, with `/sdlc:unfreeze` or
`sdlc unfreeze --reason "<why>"`. [When a frozen test is
wrong](guides/when-a-frozen-test-is-wrong.md) walks through it.

### SDLC-E0023

The tests are not frozen yet. Once the acceptance tests are written and
failing, run `sdlc freeze` in the story's worktree.

### SDLC-E0024

`sdlc freeze` found no test files. Either the tests are not written yet, or
`paths.tests` does not describe where yours live. Widen it on trunk. The
session tells you what is missing.

### SDLC-E0025

A frozen test is not what was frozen. Put each file the message names back as
it was, or, if the test had to change, lift the freeze with `/sdlc:unfreeze`.
If the test author corrected it, do nothing. If the loop handed you the story,
answer it and type `/sdlc:next <ID>` first: unfreezing needs the story running.

### SDLC-E0026

A command that needs `--reason` ran without one. Run it again with one line
saying why: which criterion the test got wrong, or why the story is moving.

### SDLC-E0043

The story has test files the freeze does not cover. Remove them, have
`sdlc refreeze` take them as a correction, lift the freeze and freeze again, or
run `sdlc freeze` if `freeze.allow_new_test_files` is set. Where trunk's own
test files are named, put them back with `git checkout <trunk> -- <path>`.

### SDLC-E0085

`sdlc freeze` froze nothing, because the freeze check failed, changed a test
file, or the new tests passed. The message says which, and shows the output. The
test author corrects the files it names and freezes again. If the check itself
is broken or its program is missing, fix `commands.freeze_check`.

### SDLC-E0097

`sdlc refreeze` did not take a correction. The message names each condition
that failed. Usually the test author corrects what it names and runs it again.
Where the fix names a person, the session hands you the story. Only you lift the
freeze, with `/sdlc:unfreeze`.

## Gates and reviews

### SDLC-E0013

You named a gate `sdlc` does not know. Run `sdlc gate --help` and use one of the
names it lists.

### SDLC-E0014

A gate takes `pass`, `fail` or `pending`, as in `sdlc gate <gate> pass`.

### SDLC-E0016

You asked `sdlc artifact` for a document it does not know. Run
`sdlc artifact list` to see the names this version stores.

### SDLC-E0017

The document you stored was empty. Pipe the document in, or pass `--file` with a
path that has something in it.

### SDLC-E0018

The document could not be read. Check the path you gave `--file`, or pipe the
document in instead.

### SDLC-E0019

The document is over 1 MiB. Keep it short and link from it to the bulk.

### SDLC-E0020

A gate was passed before its documents were stored. The message names what is
missing. Store each with `sdlc artifact write <name> --file <path>`, then
record the gate again.

### SDLC-E0027

A review was recorded for a role the gate does not take a review from. Run
`sdlc review list --gate <gate>` to see the roles it expects. The agent may also
be turned off, left out of this story, or past its `instances`, or the gate has
gone to its arbiter.

### SDLC-E0028

A verdict is `approve`, `block` or `note`. Run the command again with one of
them.

### SDLC-E0029

A gate cannot pass because a review is missing or stale. Usually nothing: the
session sends the work to the reviewers that are outstanding. `sdlc review list`
shows who. At landing, it means the branch is not the change they saw. The
`fix` line says whether the session can have them look again.

### SDLC-E0030

A reviewer blocked the gate. This is the loop working. The session fixes what
the reviewer found and has it look again. After enough blocks, the gate goes to
an arbiter. If that blocks too, the loop hands you the story. See [When a
reviewer blocks](guides/when-a-reviewer-blocks.md).

### SDLC-E0031

A gate was recorded before the gates that come before it. Run `sdlc status` and
record the earlier gate first. There is no way to skip one.

### SDLC-E0032

The commit gate was recorded with uncommitted changes in the worktree. Commit
the work. A file that is not the story's can be stashed by path with
`git stash push -- <path>`. At landing, commit or stash, then run `sdlc stop`
again.

### SDLC-E0034

A command was given a flag or argument it cannot use, and nothing was recorded.
Run `sdlc <command> --help` and try again. If the message says
`unknown flag: --important`, your `sdlc` is older than the plugin: update it.

### SDLC-E0049

The commit gate's note names a commit that is not one of the story's. The
session runs the gate again with the hash corrected or left out. The note needs
no hash.

### SDLC-E0084

`sdlc artifact diff plan` could not show what changed since a reviewer last read
the plan. Nothing is wrong with the story: the reviewer reads the whole plan
this round.

### SDLC-E0095

`sdlc gate implementation pass` recorded no pass, because a configured command
failed or a threshold was not met. Read
`.sdlc/stories/<ID>/implementation-run.log`. The implementer puts it right and
passes the gate again. If a command could not be run, the program or
`commands.<key>` is yours to correct.

### SDLC-E0100

`sdlc gate verification pass` was refused, because your project sets
`commands.run` and `VERIFICATION.md` has no `## Run` section naming a criterion.
Send the gate back to the verifier, which runs the command and writes the
section.

## Findings, decisions and runs

The session handles these; you rarely need to act.

### SDLC-E0086

A reviewer recorded a block without counting an important finding. It records
the review again with the count.

### SDLC-E0089

A review's findings do not match its counts. The reviewer records it again
with one finding for each it counts.

### SDLC-E0090

A finding was declined or referred with no reason. The session adds
`--reason "<why>"`, or fixes the finding and closes it with `--fixed`.

### SDLC-E0091

A finding about a file the story changes cannot be referred. Fix it and close it
with `--fixed`, or close it with `--declined --reason "<why>"`.

### SDLC-E0092

A gate cannot pass while a review's finding is open. The session closes each one
the message names with `sdlc finding close`. `sdlc status` shows each finding's
text.

### SDLC-E0093

The record holds fewer findings than the reviews listed, because the plugin's
`sdlc` and the one on your `PATH` are different releases. Each reviewer the
message names records its review again. Then bring the command and the plugin to
the same release: [Updating](installation.md#updating).

### SDLC-E0094

`sdlc decide` recorded nothing. A decision needs a question, at least two
different options, the option chosen word for word, a reason and the agent that
decided. The message names the part it refused. Add it and run the command
again.

## Staffing

Staffing is the project manager's choice of which agents a story needs. You'll
rarely see these codes: the project manager deals with them.

### SDLC-E0067

The project manager is turned off, so there is no staffing to change. To use it,
delete `team.agents.project-manager.enabled` or set it to `true`, on trunk.

### SDLC-E0068

No staffing is recorded for the story yet. Usually nothing: the session asks the
project manager. Until it has, every enabled agent takes part.

### SDLC-E0069

A staffing was incomplete, or one already exists. The project manager gives the
whole staffing again, or changes one with
`sdlc staffing amend <agent> --reason "<why>"`.

### SDLC-E0070

A staffing left out an agent that always takes part: the one doing a gate's
work, the verifier, the code reviewer, or security on a security-sensitive
story. The project manager asks for a lower model or effort instead.

### SDLC-E0071

A staffing asked for a model or effort your settings do not allow. The
project manager picks from `team.models` and `team.efforts`. To allow more,
change those lists on trunk.

### SDLC-E0072

A staffing would change something you assigned. It stays as it is. Only you
change it, with `/sdlc:assign` or `sdlc staffing assign` in your own terminal.

### SDLC-E0073

A staffing would leave out a reviewer whose latest review is a block. The
session takes its findings through rework and has it review again. If the block
is wrong, the session hands you the story.

### SDLC-E0074

`sdlc staffing assign` ran inside a Claude Code session, and it is yours alone.
Type `/sdlc:assign`, or run the command in your own terminal.

### SDLC-E0099

An amendment raised an agent by more than one step. The project manager amends
again with the single step the message names. Only you raise it further, with
`/sdlc:assign`.

## Landing a story

A refused landing changes nothing: trunk is where it was, and the story waits in
its worktree. Run `sdlc stop` there again once you've fixed the cause.

### SDLC-E0054

The story cannot be put onto trunk as it now is. Trunk was rewritten, or the
story's branch holds a merge, or trunk moved while the landing ran. The `fix`
line gives the rebase to run, or says to run `sdlc stop` again, which the
session does up to three times.

### SDLC-E0055

One of the landing's checks failed. For a configured command, the session runs
it on trunk: if it fails there too, put trunk right; if not, the story goes back
for rework. For a command that could not run, install the program or correct
the command on trunk. The message names any other check.

### SDLC-E0056

A checkout with trunk checked out holds changes the landing would write over,
usually your project's directory. Stash or commit them there, finish any merge or
rebase left part-way, then run `sdlc stop` again.

### SDLC-E0075

Trunk moved, and the story's commits no longer apply to it. In your own terminal,
run `git rebase <trunk>` in the story's worktree and resolve each file git
stops on. Answer the hand-over with `sdlc approve <ID>` after you resolve, then
run `sdlc stop`.

### SDLC-E0076

The story landed, but its change to `CODEMAP.md` did not. The message names the
kept file. Read it, then run `/sdlc:remap <ID>`, or add `--replace` or `--drop`
as the message says. See [the loop](the-loop.md#parallel-stories-and-codemapmd).

### SDLC-E0077

`sdlc remap` has nothing to repair for this story. Nothing to do.
`sdlc status` lists each landed story whose change is waiting.

### SDLC-E0078

The story's sections for `CODEMAP.md` were refused, and nothing was stored.
Usually nothing: the bookkeeper sends the whole set again.

### SDLC-E0080

The story's commits add unresolved conflict markers to a file. Resolve the
conflict or take out the lines, and commit. If the lines are meant to be there,
list the file in `paths.conflict_markers_intended` on trunk. The session hands
you the story.

### SDLC-E0098

`sdlc stop` was interrupted while it ran your commands, so nothing failed and
nothing landed. Run `sdlc stop` in the story's worktree again. Commands that
already passed on the same tree are not run again.

## The hook's path checks

The hook refused a shell command because it could not say where a path leads.
The command did not run.

### SDLC-E0081

A path in the command goes through too many symbolic links. Name the place it
leads to directly. `readlink <link>` follows one link at a time. If your working
directory is the problem, `cd` somewhere with a shorter path.

### SDLC-E0082

The command's paths together go through more links than the hook follows for one
command. Split it into several, or name each place directly.

### SDLC-E0083

A path in the command is longer than the system looks up in one go. Shorten it by
moving or renaming directories on the way to it.

## Agents' sandboxes

### SDLC-E0101

An agent tried to make a repository of its own, with `git init`, `git clone`,
`git worktree add`, a submodule that clones or one of git's importers. Nothing
ran. The agent runs `sdlc sandbox --agent <name>` from the story's worktree,
with the name its brief gives it, and works in the directory it prints. See
[Agents' sandboxes](the-loop.md#agents-sandboxes).

## Retired codes

These codes are no longer printed, and their numbers are never reused. Each
entry says what the code meant.

### SDLC-E0042

**Retired.** It refused a change over the loop's size limit, which is gone.

### SDLC-E0057

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a story id the backlog does not have.

### SDLC-E0058

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a story that could not be started.

### SDLC-E0059

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a story that another checkout was working.

### SDLC-E0060

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a story id named twice.

### SDLC-E0061

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused to run from inside a Claude Code session.

### SDLC-E0062

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused to run with `git.worktrees` off.

### SDLC-E0063

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a `--max` that was not a whole number of 1 or more.

### SDLC-E0064

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a story waiting for a person's answer.

### SDLC-E0065

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a story whose gates had all passed.

### SDLC-E0066

**Retired.** The `sdlc parallel` command, which printed this code, is gone. It
refused a list of tools wider than the built-in one.
