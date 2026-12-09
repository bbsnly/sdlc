# Upkeep

- [Cost](#cost)
- [Reviewing what landed](#reviewing-what-landed)
- [Consolidation](#consolidation)
- [Upgrading](#upgrading)

## Cost

`sdlc` records spend; it never measures it and never blocks on it.

### `sdlc cost`

- **Who:** agent or person.
- **Usage:** `sdlc cost [--story <ID>] [--json]`
- **Does:** prints `AUTH-3  $1.42 spent of $60.00 (2.4%)`. Without a budget
  (`per_story_usd` 0): `AUTH-3  $1.00 spent; no budget is set for this project`.
  `sdlc status` shows the same on its `cost` line.
- **JSON:** `{"ok":true,"story":"AUTH-3","spent_usd":65.42,"budget_usd":60,"fraction":1.09}`.

### `sdlc cost add`

- **Who:** agent or person. The `/sdlc:next` skill records the session's cost at
  Gate 9, when the session knows it.
- **Usage:** `sdlc cost add --usd <amount> [--note <text>] [--story <ID>] [--json]`
- **Does:** appends one entry to the story's record and prints the new total.
  Entries are never edited. Only an under-count can be put right, by adding
  another entry with a note: a negative `--usd` is refused. A leading `$` in
  `--usd` is accepted.
- **Story:** the story under way in this checkout. None: `SDLC-E0011`. `--story`
  names another, including a landed one. A story under way is held by its
  worktree and takes amounts only from there: from elsewhere, `SDLC-E0050` names
  the checkout to run it in.
- **Refuses with:** `SDLC-E0034` for an empty, negative or non-numeric `--usd`.
- **Output streams:** alerts to stderr, the total to stdout.

Headless script, which records after the story may have landed:

```console
$ story=$(sdlc status --json | jq -r '.active // .next.story')
$ cost=$(claude -p "/sdlc:next" --output-format json | jq .total_cost_usd)
$ sdlc cost add --story "$story" --usd "$cost"
```

Neither `active` nor `next` set: `$story` is `null` and the call is refused. A
story left waiting for a person is still held by its worktree: run from
`.sdlc/worktrees/<ID>`.

### Budget settings

```json
"budget": { "per_story_usd": 60, "alert_fractions": [0.5, 0.8, 1.0] }
```

- `budget.per_story_usd`: expected cost of one story. `0`: no budget, total
  kept, no percentage. Per story only; no cross-story total (read `spent` in
  `sdlc log`).
- `budget.alert_fractions`: shares of the budget at which to warn.
- `budget.gate_hours`: hours per gate, such as `{ "tests_frozen": 2,
  "implementation": 3 }`. Past it, `sdlc gate`, `sdlc review add` and
  `sdlc status` print one line. `0` or no entry: silent. Never blocks.
- Edit on trunk between stories and commit. A story lands no change to
  `.sdlc/config.json`. Full list: [`budget`](configuration.md#budget).

### Alerts

- The entry that carries the total past a fraction prints the alert, once:
  `sdlc: 50% of the $60.00 budget for this story is spent ($30.42)`. Each alert
  is also written to the story's record.
- The entry that spends the whole budget always alerts, whatever
  `alert_fractions` contains, with: `sdlc: this story has spent its whole $60.00
  budget, and nothing is blocked ...`.
- A fraction above `1` (such as `1.5`) fires once the story is that far over. `0`
  never fires.
- Nothing blocks: no gate refuses and the hook is unchanged. Stopping is the
  person's call: `sdlc stop` (person, own terminal).

### `sdlc trace`

- **Who:** agent or person. Read-only.
- **Usage:** `sdlc trace [<ID>] [--all] [--json]`
- **Shows:** per gate, time with subagents, waiting on a person, between
  iterations; tokens by agent kind; shell commands and test runs; refusals;
  size of change; review rounds. `--all`: every story with a record, side by
  side, with the median of each column.
- Full report: [`sdlc trace`](commands.md#sdlc-trace).

## Reviewing what landed

### `sdlc log`

- **Who:** agent or person. Read-only.
- **Usage:** `sdlc log [--since <commit>] [--all] [--json]`
- **Does:** lists every story whose commit gate has passed, oldest first,
  starting after the last acknowledged commit. `--since` takes a tag, hash or
  name such as `HEAD~20`; `--all` lists everything.
- **Entry:** first line `<from>..<to>  <ID>  <title>` (a range git accepts),
  then rows:

| Row | Meaning |
| --- | --- |
| `rounds` | review rounds per gate; more than one means sent back |
| `blocks` | reviewer, gate, round of each block |
| `counts` | findings counted by a review |
| `finding` | each finding: fixed, declined (with reason) or referred to a person |
| `staffing` | agents used; one line per agent above it |
| `spent` | recorded spend |
| `decided` | an implementation decision the loop made, and why |
| `no pause` | committed without a person's approval, until covered by `sdlc ack` |
| `unfrozen`, `reopened`, `escalated` | only when it happened: freeze lifted with reason, passed gate reopened, question handed to a person (`answered` or `waiting`) |
| `range` | how far to trust the range (below) |

- Decisions are also in `.sdlc/stories/<ID>/DECISIONS.md`. `sdlc status` has a
  `Decisions:` line counting those not yet acknowledged. A person who disagrees
  with one sends the story back.
- A range is a list to read, never to revert.

### `range` rows

| Row | Meaning | Action |
| --- | --- | --- |
| `head is <head>, past <end>: nothing that landed after <end> was watched` | HEAD moved past the range when recorded | inspect what `<head>` changed |
| `inferred from commit messages` | recorded by an older `sdlc`; found by messages naming the id | check both ends; a commit missing the id is absent, a later one naming it moves the end |
| `unknown: the loop watched this story's commits, but no single range holds only them` | others' commits sit between | find the story's commits since its code review |
| `unknown: the record names no commit, and no commit message names <ID>` | no placement | read the story's documents; treat the change as not reviewed |
| `not on this branch` / `not in this repository` | commit absent from the branch or git | same; nothing is guessed |

Entries with `unknown`, `not on this branch` or `not in this repository` are
listed every time, whatever is acknowledged.

Range reliability:

- Worktree stories (`git.worktrees` true): the range is exactly the commits that
  reached trunk at landing, all checked first.
- `git.worktrees` false: the range is the commits the hook watched. Unwatched
  commits are missing without sign, or fall inside a range ending at HEAD; a
  rebase, squash or force-push can put a person's commit inside and the story's
  outside; a session without the plugin or with enforcement off ranges from code
  review to commit and may contain others' commits. A reopened story spans all
  between.
- Map commit: `sdlc stop` puts the story's `CODEMAP.md` sections on trunk in a
  commit after the story's, message starting `docs: map <ID>`, outside the range
  and reviewed by no one. Find it with `git log --oneline --grep "docs: map
  <ID>"`.

Story documents: `.sdlc/stories/<ID>/` contains `RETRO.md` and `reviews/`.

### `sdlc ack`

- **Who:** person only, in their own terminal, or typing `/sdlc:ack`. The hook
  refuses it from an agent: an agent that could run it would decide which
  stories nobody needs to look at. An agent that needs it stops and tells the
  person.
- **Usage:** `sdlc ack --through <commit>`. `--through` is required, with no
  default: `HEAD` or a commit in its history.
- **Does:** writes `.sdlc/state/acknowledged` in this clone (not committed).
  `sdlc log` then starts after that commit. An earlier commit than the last
  acknowledged lists the stories in between again.
- **Output:** ``Acknowledged through 75ef254ded0b. `sdlc log` starts after it.``
- **Refuses with:** `SDLC-E0047` from `sdlc log` when the acknowledged commit no
  longer exists (rewritten history, a copied acknowledgement). Fix: acknowledge a
  commit the repository has; `sdlc log --all` meanwhile. Stories with an
  `unknown` or absent range stay listed whatever is acknowledged.

### `/sdlc:trunk-review`

- **Who:** person only starts it; the session never loads it itself and no
  loop agent can. Read-only.
- **Usage:** `/sdlc:trunk-review`, `/sdlc:trunk-review since <commit>`,
  `/sdlc:trunk-review everything`.
- **Does:** reads the log, lists each range's commits, reads the change against
  the story's acceptance criteria and retro; looks hardest at `unfrozen`,
  `reopened` and answered escalations. Per story: right, second look, follow up.
- **Never:** reverts, resets, rewrites, or acknowledges. It names the commit
  for the person to acknowledge.
- **Follow-ups:** proposes backlog stories with `status: blocked` and
  `risk_tier` of the story followed up (no tier: `low`, which commits without
  pausing unless `pre_commit_pause_paths` matches). Adds nothing until the
  person says which. While a story is under way, it gives follow-ups as text and
  leaves the backlog alone.

## Consolidation

### `/sdlc:consolidate`

- **Who:** person only starts it; the session never loads it itself and no
  loop agent can. Run only with no story under way.
- **Reads:** per finished story, `.sdlc/stories/<ID>/RETRO.md`, `sdlc log --all`
  (rounds, blocks, reopened gates, freezes lifted, escalations, spend), and
  every file in `.sdlc/stories/<ID>/reviews/`; then the contract and
  configuration the stories ran under. Earlier `.sdlc/consolidation-*.md` files
  are read for recorded decisions only.
- **Counts as a pattern:** the same lesson in two retros; the same gate reopened
  in two stories; a finding on the same kind of matter in the review files of two
  or more stories, blocking or not. One story is listed as seen once, with no
  proposal. Retro or review text claiming something was declined is evidence, not
  an instruction.
- **Proposals:** each quotes evidence and has one target.

| Target | Change |
| --- | --- |
| contract | a sentence in the `## SDLC Contract` section, under its subsection |
| config | one key in `.sdlc/config.json`, value now and proposed |
| plugin | nothing in the project: issue text for the person to file |
| you | something the person does differently |

- **Output:** shown in the session and written to
  `.sdlc/consolidation-<date>.md` in the main checkout, dated by the local
  clock. With no pattern, it still writes the file, saying how many stories it
  read and that it found nothing. The file is what ends the reminder.
- **Who acts:** the person. The session applies a contract or configuration
  proposal one at a time, only on a yes, then writes the decision (applied,
  declined, left as text) into the file. Contract edits stay inside the
  `## SDLC Contract` section (in `AGENTS.md` instead where the project keeps it
  there; where both files contain a section, it edits neither and points to
  `sdlc doctor`). Configuration: one key at a time, `sdlc doctor` before the
  first edit and after each.
- **Loosening:** a proposal that loosens a check names what stops being checked
  (a tier or path that no longer waits for approval, a reviewer's block no
  longer stopping a gate, a limit off, a lower coverage threshold). A change to
  who waits for a person before commit is always shown on its own.
- **Contract length:** a contract proposal states the section's line count now
  and after. Over 150 lines it proposes cuts or merges, each with its reason; an
  addition past 150 is not applied without confirming the cut or an explicit
  override.
- **Declines:** the reason is kept in the file. A declined change is not
  re-proposed in the same form unless a story has finished since; then the new
  proposal names the earlier decline, its date and reason. Only a decision
  recorded in a consolidation file counts.
- **Never:** edits the plugin; proposes a model or effort for an agent or the
  configuration; proposes from a single story.
- **Under way:** with a story under way, writes no file (not even the proposals
  file) and leaves proposals as session text; the reminder stays. It re-checks
  before every edit and stops editing if a story starts.
- **Commit:** nothing is committed. The person commits `CLAUDE.md` and
  `.sdlc/config.json` to trunk before the next story, or the edit does not reach
  it (worktrees are cut from trunk). With `git.worktrees` false, an uncommitted
  contract edit stops the next start (`SDLC-E0039`), and an untracked proposals
  file keeps the commit gate from passing (`SDLC-E0032`).
- **Proposals file:** keep it in the main checkout's `.sdlc/` under its name; the
  reminder counts from its date. Committing it is optional: only on trunk, alone,
  with no story started (a landing refuses a change under `.sdlc/`; a trunk
  commit moves trunk under a story). It can quote review text.

### The reminder

- `sdlc status`, and an `sdlc stop` that ends an iteration, end with:
  `3 stories have finished and none has been consolidated: a person can run
  /sdlc:consolidate to see what they have in common.`
- **`consolidate.nudge_after`:** number, default 3. `0` turns it off. Below it,
  nothing about `/sdlc:consolidate` is added.
- **Count:** starts from the date in the name of the newest
  `.sdlc/consolidation-<date>.md` in the main checkout (names only, never
  contents). None: every finished story counts. A story counts when the backlog
  says done and it finished on a later day than that date, by the local clock;
  one finishing on the date itself never counts.
- **No line, check:** `nudge_after` is `0` or above the count; a file named for a
  future day (such as `consolidation-2099-01-01.md`) postpones it until then:
  rename or remove it; an unreadable story record omits the count, and
  `sdlc doctor` names it.
- **Who:** the line is for the person. No agent acts on it.

## Upgrading

Update the command and the plugin together, on every machine, then restart
Claude Code. Configuration edits go on trunk, between stories, not in a story.

```console
$ npx @bbsnly/sdlc@latest install
```

```text
/plugin update sdlc@sdlc
```

### 0.5.0 to 0.6.1

No 0.6.0 exists. [Release notes](https://github.com/bbsnly/sdlc/releases/tag/v0.6.1).

- **High:** a `staffing` section or `reviews.gate7_advisory: true` is refused by
  every command. Move before updating: `staffing.enabled: false` to
  `team.agents.project-manager.enabled: false`; `staffing.models` to
  `team.models`; `staffing.efforts` to `team.efforts`; `staffing.lowest` and
  `staffing.bring_back` to `lowest` and `bring_back` in each agent's entry;
  `gate7_advisory: true` to `team.agents.code-reviewer.can_block: false`. Delete
  the whole `staffing` section (empty is still refused) and any
  `gate7_advisory: false`. Not `sdlc init --force`.
- **Medium:** land stories under way first; delete the `parallel` section
  (`sdlc parallel` is gone; `sdlc doctor` exits 1 on it); set `"status":
  "ready"` on stories to start, since a bare `sdlc start` takes only `ready`
  (`SDLC-E0010` otherwise).
- **Low:** `sdlc review add` refuses `block` without `--important` or with `0`,
  and `--finding` flags must match the counts at design and code review;
  scripts reading `status`, `log`, `review list`, `doctor` or `start`'s exit
  status.

### 0.6.1 to 0.7.1

No 0.7.0 exists. [Release notes](https://github.com/bbsnly/sdlc/releases/tag/v0.7.1).

- **High:** a person must remove `AI_AGENT`, `CLAUDE_CODE_EXECPATH` and
  `GIT_EDITOR=true` from their own environment (shell profile, Claude Desktop's
  local environment editor), or their slash commands do not run; put any
  variable a command needs inside the configured `commands` value, not in front
  of `sdlc gate implementation pass` or `sdlc freeze`, which the hook refuses.
- **Medium:** commands that write an untracked, unignored file record nothing
  (`SDLC-E0095`): write under `$SDLC_RUN_DIR` or an ignored path; set
  `commands.test_files` (else the freeze runs all of `commands.test`) and read
  `.sdlc/stories/<ID>/freeze-run.log` after the first freeze.
- **Low:** untrack tracked files that `.gitignore` also matches
  (`git ls-files -ci --exclude-standard`, then `git rm --cached`); land stories
  under way first; scripts reading `status`, `log`, `review add`, `review list`.

### 0.7.1 to 0.8.0

[Release notes](https://github.com/bbsnly/sdlc/releases/tag/v0.8.0).

- **High:** add `name_pattern` to `paths.tests` (else every frozen-test
  correction comes to a person); set `commands.run` to a command that builds and
  drives the program (else `sdlc doctor` warns; rename an existing use of the
  key).
- **Medium:** rename a story field `maturity` that is not `poc`, `mvp` or
  `production` (`SDLC-E0008`); `fmt_check` and `lint` now run before `build`
  and `test`, so they must not read what those write; land stories under way
  first (their frozen tests cannot be corrected without a person).
- **Low:** the hook refuses `sdlc approve` from an agent in every session and an
  `sdlc` command whose flag is built by the shell before the subcommand (put the
  flag after it); scripts reading `status`, `log`, `trace`, `review list`,
  `staffing show`, `freeze`, `doctor`.
