---
name: approve
description: Answer the question a story is waiting on you for, approving the work or sending it back with --reject, or record a landed story's real run, saying what you ran with --ran. You type it; the model cannot.
disable-model-invocation: true
argument-hint: <story-id> [--reject <why>] [--unfreeze --reason <why>] [--ran "what you ran and what it showed"]
---

# `/sdlc:approve` did not run

If you are reading this, `/sdlc:approve` did not run, and nothing was recorded. The sdlc hook makes
the person's decision before this text would reach you, and only for a command the person typed at
their own prompt; you are reading this because a subagent started it, or because the hook could not
act (the sdlc it runs is older than this plugin, or is not there). Tell the person that, and that
what they type is `/sdlc:approve` with its arguments at their own prompt, or `!sdlc approve` with
the same arguments at the prompt in Claude Desktop, or `sdlc approve` in a terminal outside Claude
Code. If they say they typed it themselves, `/sdlc:doctor`, or `sdlc doctor` in a terminal, says
whether the sdlc the hook runs is found and which release it is. Do not run `sdlc approve`
yourself, and do not make the decision another way. Do nothing else.

`--ran` records a landed story's real run, the one `sdlc status` lists under owed runs, and is kept
in the story's gate-record.json. Only the person who made the run records it.
