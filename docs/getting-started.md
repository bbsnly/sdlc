# Getting started

- [Introduction](#introduction)
- [Installation](#installation)
- [Setting up a project](#setting-up-a-project)
- [Writing a story](#writing-a-story)
- [Running the story](#running-the-story)
  - [When the loop stops for you](#when-the-loop-stops-for-you)
  - [When the story lands](#when-the-story-lands)
- [Next steps](#next-steps)

## Introduction

A coding agent will write code for any story you hand it. The hard part is
trusting what comes back.

`sdlc` takes one story at a time through nine gates. Tests are written from
your acceptance criteria and frozen before any code exists. The plan and the
diff are each reviewed by agents that never saw the author's reasoning. The
commit comes last, and a hook keeps your agent to every gate on the way.

This page takes you from nothing to your first story in about ten minutes. You
will need Claude Code 2.1.309 or newer, git 2.17 or newer, and Node 18 or newer
for the installer.

## Installation

There are two things to install. First, the `sdlc` command:

```console
$ npx @bbsnly/sdlc install
```

Open a new terminal and run `sdlc version` to check it is there. Then add the
plugin by typing these into Claude Code yourself:

```text
/plugin marketplace add bbsnly/sdlc
/plugin install sdlc@sdlc
```

[Installation](installation.md) covers the other ways to install, and
[Claude Desktop](claude-desktop.md) covers working without a terminal.

> [!NOTE]
> Prefer to let your agent do the setup? Ask Claude Code to run
> `npx @bbsnly/sdlc install` and then follow this page. It will stop and hand
> back the parts that are yours: adding the plugin, the `SDLC Contract` section
> of `CLAUDE.md`, your acceptance criteria and typing `/sdlc:next`.

## Setting up a project

Inside your project's repository, run `sdlc init`:

```console
$ sdlc init
Set up sdlc in /home/<user>/src/billing

  created  .sdlc/config.json
  created  .sdlc/templates/story.schema.json
  created  user_stories.json
  created  CLAUDE.md
  created  REVIEW.md

Guessed the commands from a Go project.
```

`init` recognises Go, Rust, Node and Python projects and fills in the commands
that build, test and lint yours. It never overwrites a file you have, and it
prints three next steps, which this page walks through.

Next, open `CLAUDE.md` and find the `## SDLC Contract` section. This is where
you tell the reviewers what good looks like in your project. Start with a few
architecture rules, each a sentence you could check against a diff:

```markdown
- Dependency direction: `internal/billing` imports nothing under `internal/http`.
- Errors: billing returns typed errors such as `ErrNonPositiveTotal`; no panics.
```

Then commit the setup. Each story is worked in a worktree, a second checkout
that git cuts from trunk, your main branch. The loop can only see what you have
committed:

```console
$ git add .sdlc user_stories.json CLAUDE.md REVIEW.md
$ git commit -m "Set up the sdlc loop"
```

Finally, run `sdlc doctor`. If it finds a problem, the fix is printed beneath
it.

## Writing a story

A story says what you want built and how you will know it is done. Stories live
in `user_stories.json`. Open it and replace the example with one of your own:

```json
{
  "_schema": ".sdlc/templates/story.schema.json",
  "stories": [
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
  ]
}
```

The acceptance criteria are where to spend your time. The loop turns each one
into a failing test before any code is written, so describe something you could
observe from outside: a response, a returned value, a stored record.

If a criterion can't be tested, the first gate says so and stops.
[Writing stories](guides/writing-stories.md) has sentence patterns and more
examples.

## Running the story

Open Claude Code in your project and type:

```text
/sdlc:next
```

Name the story, as in `/sdlc:next AUTH-3`, or a plain `/sdlc:next` starts the
next ready one.

You start the loop; agents never do. From here, the story moves through the
gates on its own:

1. Checks your criteria can be tested.
2. Analyses the story against your code.
3. Turns each criterion into a failing test, then freezes the tests.
4. Writes a plan and has it reviewed.
5. Writes code until the frozen tests pass.
6. Verifies the work, hunting for tests that pass without the behaviour being
   there.
7. Reviews the diff with fresh eyes.
8. Makes the commit.
9. Writes the retro and lands the story on trunk.

The work happens in the worktree `.sdlc/worktrees/AUTH-3`, so your own checkout
stays as it is. Run `sdlc status` to see where the story has got to.

### When the loop stops for you

When a question is left open, the loop hands the story to you and stops:

```text
AUTH-3  waiting for a person: spec_unclear
  AC-1 says respond 401: with an empty body, or a fixed message?
```

Nothing has gone wrong. Put your answer in the story first: edit AC-1 in
`user_stories.json`, for example to say "with an empty body". Agents read the
story, not your chat. Then answer from the story's worktree, in your own
terminal, one you opened yourself and not one Claude Code opened:

```console
$ cd .sdlc/worktrees/AUTH-3
$ sdlc approve AUTH-3
```

To send the work back instead, saying why, use
`sdlc approve AUTH-3 --reject "why"`. Then type `/sdlc:next AUTH-3` in Claude
Code and the story carries on. [Approvals](guides/human-approval-gates.md)
covers every place the loop can stop for you.

### When the story lands

At the last gate the story's commits land on trunk, and its worktree is
removed. Nothing is pushed. That part is yours.

Two things are left for you to commit: your backlog, where the story is now
`done`, and the story's records under `.sdlc/stories/AUTH-3/`. Run `sdlc log`
to see what the story went through.

## Next steps

- [The loop](the-loop.md) explains what each gate is for.
- [When a reviewer blocks](guides/when-a-reviewer-blocks.md) and
  [Why was I refused?](guides/why-was-i-refused.md) cover what most often stops
  you.
- [Commands](commands.md) and [Configuration](configuration.md) are for
  looking things up.
