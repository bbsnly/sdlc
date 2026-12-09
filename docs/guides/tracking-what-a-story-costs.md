# Tracking cost

- [Introduction](#introduction)
- [Reading the cost](#reading-the-cost)
- [Recording an amount](#recording-an-amount)
- [Setting a budget](#setting-a-budget)
- [Alerts](#alerts)
- [Recording from a script](#recording-from-a-script)
- [Where the time went](#where-the-time-went)

## Introduction

A loop that runs on its own spends money on its own. `sdlc` keeps a running
total for each story, warns you as it passes the points you chose, and never
stops a story over money.

`sdlc` does not measure the cost itself. Claude Code knows it, and `sdlc`
records each amount it is given. At Gate 9 the `/sdlc:next` skill records what
the session cost, if the session knows it, so you rarely add anything by hand.

## Reading the cost

Run `sdlc cost` in a story's worktree, the second checkout git makes for it:

```console
$ sdlc cost
AUTH-3  $1.42 spent of $60.00 (2.4%)
```

That is the amount recorded, the budget for one story and the share used.
`sdlc status` shows the same on its `cost` line. For another story, finished or
not, name it with `sdlc cost --story AUTH-3`. Each story's entry in
`sdlc log` has a `spent` row too: see
[Reviewing what landed](reviewing-what-landed-on-trunk.md).

## Recording an amount

To add spend the session could not see, run `sdlc cost add` in the worktree.
`--note` is optional and stays on the story's record, so the retro can say what
the money went on:

```console
$ sdlc cost add --usd 1.42 --note "gate 2, researcher"
AUTH-3  $1.42 spent of $60.00 (2.4%)
```

Entries are never edited, and an amount below zero is
[refused](../troubleshooting.md#sdlc-e0034). So you can add to a total that is
too low, but you cannot take away from one that is too high.

## Setting a budget

The budget lives in `.sdlc/config.json`, and `sdlc init` writes it:

```json
"budget": { "per_story_usd": 60, "alert_fractions": [0.5, 0.8, 1.0] }
```

`per_story_usd` is what you expect one story to cost. `alert_fractions` are the
shares of it at which `sdlc` warns you. Edit them on trunk, the branch finished
work lands on, between stories, and commit the file. Set `per_story_usd` to `0`
for no budget: the total is still kept, without a percentage.
[Configuration](../configuration.md#budget) has every setting.

## Alerts

The entry that carries the total past one of your fractions prints a warning,
and only that entry does:

```console
$ sdlc cost add --usd 29 --note "gates 3-4"
sdlc: 50% of the $60.00 budget for this story is spent ($30.42)
AUTH-3  $30.42 spent of $60.00 (50.7%)
```

An alert is only a message. No gate refuses and the story carries on, because
stopping one halfway leaves the work stranded between gates. If a story should
stop, run `sdlc stop` yourself.
[Stopping and resuming a story](stopping-and-resuming-a-story.md) says what it
keeps.

## Recording from a script

A headless session reports its cost only when it ends, by which time the story
may have landed. Note the story first and name it afterwards:

```console
$ story=$(sdlc status --json | jq -r '.active // .next.story')
$ cost=$(claude -p "/sdlc:next" --output-format json | jq .total_cost_usd)
$ sdlc cost add --story "$story" --usd "$cost"
```

Alerts go to standard error and the total to standard output. `--json` makes
that line JSON.

## Where the time went

`sdlc trace AUTH-3` shows how long each gate took, how much was agents at work
or the story waiting for you, and the tokens each kind of agent used. That is
where to look when one story costs twice what the others do. `sdlc trace --all`
puts every story side by side. [Commands](../commands.md#sdlc-trace) has the
whole report.
