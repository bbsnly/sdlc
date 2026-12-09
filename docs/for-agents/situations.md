# Situations

Each section is a procedure. **Who** is `person` (a human at the keyboard, in a
terminal outside Claude Code, or a slash command in a session opened in the
story's worktree) or `agent`. `<ID>` is the story id; `<wt>` is
`.sdlc/worktrees/<ID>`.

- [An escalation](#an-escalation)
- [Every approval kind](#every-approval-kind)
- [A reviewer blocks](#a-reviewer-blocks)
- [A frozen test is wrong](#a-frozen-test-is-wrong)
- [A hook refusal](#a-hook-refusal)
- [Stopping, resuming, releasing and abandoning](#stopping-resuming-releasing-and-abandoning)
- [Trunk moved, or a rebase](#trunk-moved-or-a-rebase)

## An escalation

An escalation hands the story to a person and ends the iteration. The story is
`awaiting_human`; `sdlc start` refuses it (`SDLC-E0036`) until answered; a plain
`/sdlc:next` begins the next `ready` story instead.

Ask only for a product decision: what the user sees or can do, which of two
readings of a criterion is meant, scope, or anything `## SDLC Contract` reserves
to a person. Ask once per story, all questions together, each with two or three
options and a recommendation. Decide every other question (edge-case behaviour,
suspected bugs, design choices, test kinds, names) yourself with `sdlc decide`;
it goes in `.sdlc/stories/<ID>/DECISIONS.md`, and `sdlc log` shows it as unread
until a person's `sdlc ack` covers the story's commit.

1. **agent:** `sdlc escalate <type> --message "<question>"`, then stop. Types seen:
   `product_decision`, `spec_unclear`, `design_decision`, `analysis_incomplete`,
   `untestable`, `frozen_test_wrong`, `freeze_broken`, `pre_commit_approval`,
   `work_by_hand`, `review_not_converging`, `gate_failing`, `loop_stalled`,
   `agent_failed`, or a word of your own (e.g. `hold_landing`). Never answer for
   the person.
2. **person:** reads the work in `<wt>` and `.sdlc/stories/<ID>/` (analysis, plan,
   `reviews/`); `sdlc status` lists what is waiting and where.
3. **person:** records the decision where the next agent reads it: edit the
   story in the backlog (criterion, `non_goals`, `decisions` entry
   `{at, by, text}`; keep the `id`). Rules in `CLAUDE.md` or settings in
   `.sdlc/config.json` are changed on trunk and reach stories started after;
   a waiting story keeps its worktree's copy. Never commit anything under
   `.sdlc/`, the backlog or the review policy on a story's branch (`SDLC-E0055`).
4. **person:** `sdlc approve <ID>` in `<wt>` (or `/sdlc:approve <ID>` in a session
   opened there). Always name the story. `--reject "<why>"` instead sends the
   work back, saying why; the reason goes on the record and no gate moves. To redo
   work, `sdlc gate <gate> fail --story <ID> --note "<what to change>"` reopens
   that gate and every later one.
5. **person or agent:** `/sdlc:next <ID>` (named; unnamed starts another story).
   The loop resumes at the first gate not passed; passed gates stay passed and no
   review goes stale from the answer.

`sdlc approve` refuses anywhere Claude Code started the process (`SDLC-E0079`,
`!` lines in a terminal-started session included). A slash command acts on the
directory its session was opened in; typed elsewhere it is refused
(`SDLC-E0050`). In Claude Desktop where the slash command does not run:
`!cd <wt> && sdlc approve <ID>`. With `git.worktrees` false, everything runs in
the project itself.

## Every approval kind

All answers go through `sdlc approve` (person). The kind is the word after
`waiting for a person`.

| Kind | Raised when | Person does | Then |
| --- | --- | --- | --- |
| `product_decision` | Gate 2: the specification leaves product questions open; all put at once | answer each in the story | approve |
| `spec_unclear`, `design_decision` | one product question stopped an agent; at Gate 1 also a criterion that describes construction | settle in the story | approve |
| `analysis_incomplete` | Gate 2 ended with a document unstored | read the message | approve (gate runs again) |
| `untestable` | Gate 3: a criterion cannot be observed from outside | rewrite the criterion | approve |
| `frozen_test_wrong` | a frozen test contradicts a criterion; refreeze refused or exhausted | see [A frozen test is wrong](#a-frozen-test-is-wrong) | |
| `freeze_broken` | Gate 5: a test changed after the freeze | same section | |
| `pre_commit_approval` | Gate 8 pause (below) | read the work | approve or `--reject` |
| `work_by_hand` | the gate's agent is turned off | approve; do the gate's work; `sdlc gate <gate> pass --story <ID>` | `/sdlc:next <ID>` (carrying on before recording hands it over again) |
| `review_not_converging` | an arbiter blocked `loop.max_review_rounds` times | see [A reviewer blocks](#a-reviewer-blocks) | |
| `gate_failing` | one gate failed `loop.max_rework_rounds` times (default 3) | read the last note; decide what changes | approve |
| `loop_stalled` | the session ended its turn mid-story with nothing recorded more than `loop.max_stop_blocks` times in a row (default 3) | | approve |
| `agent_failed` | an agent failed more than `team.retries` times at one gate (`sdlc team failure`) | read the reasons | approve (run again) or reject |
| other word | a rule in the contract blocked a gate | read the message | approve |

The last four counts are made by `sdlc`; no session can talk past a limit, and
the person's answer restarts the count.

**Pre-commit pause.** Config: `human_gates.pre_commit_pause_tiers` (default
`["high"]`) and `human_gates.pre_commit_pause_paths` (globs from the repository
root). A story waits at Gate 8 when its `risk_tier` is listed (absent is `low`)
or its change touches a listed path; the refusal names the file and the glob.
Both lists empty: no story waits. `sdlc status` says before Gate 8 whether the
commit will pause. Until approved the hook refuses `git commit` (`commit-gate`)
and `sdlc` refuses the commit gate (`SDLC-E0037`).

- Approval is for the work as it stood. A changed tree, or a commit amended,
  reworded, squashed, reordered or added after the commit gate, needs a new
  approval. A rejected tree stays rejected until it changes, then is handed over
  again.
- Not covered: the first message and author a session gives a commit; a story
  with `git.worktrees` false; a story whose commit gate printed
  `no range recorded` (the person reads those commits before landing).
- Approving `agent_failed` or `work_by_hand` does not answer the pre-commit
  question. Approving any other hand-over, at Gate 8 or before, also answers it for
  the work as it stands.
- After approval, `/sdlc:next <ID>` commits, writes the retro and lands.

**Other person-only answers.**

| Need | Person types |
| --- | --- |
| lift the freeze | `sdlc unfreeze --reason "<why>"`, or `sdlc approve <ID> --unfreeze --reason "<why>"` |
| record a landed story's real run (`sdlc status` lists it as owed) | `sdlc approve <ID> --ran "<what you ran and what it showed>"`; no secrets, the text is kept in `gate-record.json` |
| mark the log read | `sdlc ack --through <commit>` |
| raise a done story's maturity | `sdlc promote <ID> <maturity>` (`mvp` or `production`) |
| move a story to another checkout | `sdlc release <ID> --reason "<why>"` |
| put a landed story's kept `CODEMAP.md` change on trunk | `sdlc remap <ID>` (`--replace`, `--drop`) |
| assign an agent's model | `sdlc staffing assign` |

Each has a slash command (`/sdlc:approve`, `/sdlc:unfreeze`, `/sdlc:ack`,
`/sdlc:promote`, `/sdlc:release`, `/sdlc:remap`, `/sdlc:assign`) with the same
arguments. An agent never runs them.

## A reviewer blocks

Reviews end Gates 3 (tests), 4 (plan), 6 (verifier) and 7 (diff).

**Who blocks.**

| Gate | Blocking | Advisory |
| --- | --- | --- |
| `tests_frozen` | `test-reviewer` (unless `can_block` false) | none |
| `design_review` | `architect`; `security` if security-sensitive | `red-team`, `human-advocate`; `security` otherwise; `perf` is on budget |
| `verifier_review` | `verifier` | none |
| `code_review` | `code-reviewer`; `security` if security-sensitive | `human-advocate`; `security` otherwise; `perf` is on budget |

Security-sensitivity is decided at Gate 2 from the threat assessment; until that
gate passes the story counts as sensitive. `perf` never has to approve; its block
stops the gate, and it blocks only for a performance budget stated in `CLAUDE.md`.
`can_block` is set per agent under `team.agents` (a person commits it to trunk;
stories started afterwards read it). Advisory still means the gate waits for a
current report; only its `block` stops nothing.

**Verdicts.** `approve`, `block`, `note`. Blocking reviewer: `approve` passes,
`block` stops, `note` is not enough. `perf`: `approve` and `note` count as
reported, `block` stops. Advisory: all count as reported.

**Rounds.**

1. **agent:** passing the gate with a block standing is refused with
   `SDLC-E0030`; no flag overrides it. At Gate 3 `sdlc freeze` refuses until the
   review that stands for the test reviewer approves the tests as they are.
2. **agent:** record the gate failed with the finding as the note. The author gets
   every reviewer's findings and nits for the round in one brief once the last has
   recorded: the test author (Gate 3), the implementer (plan at Gate 4, code at
   Gates 6 and 7). The main session does not patch the plan or code; the hook
   refuses it (`orchestrator-delegates`).
3. **agent:** after the rework, the same reviewer reviews again (resumed); earlier
   rounds are kept. Every other review of the gate goes stale, advisory included,
   because the plan (Gate 4) or the worktree files (Gates 6, 7) changed; each
   reviewer is given only the diff since it last looked
   (`sdlc artifact diff plan --since <agent>`). The gate refuses until all are
   current (`SDLC-E0029`). The same staleness refuses the commit after a late code
   change.
4. Each finding (`F-1`, `F-2`) is closed before commit: fixed, or declined with a
   reason the reviewer reads. A decline `maturity: <level>` (exact, the story's
   own level) is written to `.sdlc/stories/<ID>/HARDENING.md` and lifts a block
   at `design_review` or `code_review` when every important finding is declined
   so; never the verifier's block, security's on a sensitive story, or a block at
   `tests_frozen`.

**Limits.** Config: `loop.max_review_rounds` (default 2), per-agent `max_rounds`
under `team.agents` (replaces it for that agent), `loop.max_rework_rounds`
(default 3, any gate recorded failed that often). An advisory reviewer's block is
a finding and is not counted.

1. The same reviewer blocks `max_review_rounds` times: `sdlc` sends the gate to
   its **arbiter** (`<agent>-arbiter`), a fresh agent of the same kind, asked for
   one step above in effort (or model, where effort is at its ceiling;
   `sdlc staffing show --gate <gate>` lists it). It reads open findings, how each
   was closed and the reviewer's documents, and rules on each. Its review then
   stands for the reviewer's at that gate; the reviewer is refused there. Until
   the arbiter first reviews, any person's answer restarts the reviewer's count;
   after, only a person's answer to a `review_not_converging` raised by the
   reviewer or arbiter at that gate does.
2. A reviewer that cannot block reaches no arbiter. A reviewer turned off has
   none; its own limit hands over.
3. The arbiter blocks `max_review_rounds` times: `sdlc` ends the iteration with
   `review_not_converging` and the last note.

**Person, on `review_not_converging`.** Read both reviewers' rounds in
`.sdlc/stories/<ID>/reviews/<gate>-<agent>-<n>.md` and the work in `<wt>`
(`sdlc review list --story <ID> [--gate <gate>]`). Then:

- Reviewer right, author behind: `sdlc approve <ID>` gives the reviewer its turn
  and resets counts (two more rounds); say what is missed in the story first.
- Story leaves it open: edit the criterion or `decisions` in the backlog, then
  approve.
- Reviewer holds the work to the wrong thing: it cannot be overruled for one
  story. Write the ruling into the story's `decisions`. Change the review policy
  (`reviews.policy`) or `can_block` on trunk for later stories.
- Then `/sdlc:next <ID>`; the loop resumes at the blocked gate.

## A frozen test is wrong

The freeze (content hashes in `.sdlc/state/tests.lock`, per story) is taken at
Gate 3. Neither the implementer nor the session edits a frozen file; only a
person unfreezes. Reading and running a frozen test is never refused. Writes
(file tools, or a shell command that writes, moves or deletes) are refused to
every agent except the test author writing a correction; commands that put a
frozen test beside `sed`, `awk`, `perl` or another interpreter fall under a
narrower rule.

**Correction without a person.** A fresh test author corrects the test, the
test reviewer reads it, then `sdlc refreeze <ID> --reason "<findings>"`. Taken
only when all hold:

- the acceptance criteria are as frozen;
- changed and new test files fail at the commit the story was cut from (run in a
  scratch worktree of it);
- every frozen test is still there by name (`paths.tests.name_pattern`);
- every staffed test reviewer approves the tests as they are;
- the story has a correction left under `freeze.max_corrections`.

A refusal names each failed condition and writes nothing. An accepted correction
is a decision on the record (`sdlc log`) and reopens Gate 3 and later gates. The
implementer never corrects a frozen test (`implementer-does-not-refreeze`). A new
test file by the test author is part of a correction and `refreeze` takes it once
it fails at the cut commit.

**When it comes to a person** (`frozen_test_wrong`, or refreeze refused or out of
corrections), the escalation names the criterion each test contradicts.

1. **person:** name the criterion the test contradicts and how; "too strict" is
   not that. If the test is right: `sdlc approve <ID> --reject "<why>"` in `<wt>`,
   `/sdlc:next <ID>`; the freeze stands. If the criterion is wrong, correct the
   backlog first.
2. **person, only where the code is already written** (e.g. wrong at Gate 5):
   `sdlc gate implementation fail --story <ID> --note "<why>"` before lifting,
   whatever `sdlc status` shows (an earlier attempt's outcome counts for nothing).
   A corrected test passes against written code, and the next freeze takes a run
   that passes only if this gate was recorded before the unfreeze.
3. **person:** `sdlc approve <ID> --unfreeze --reason "<why>"` in `<wt>`. It
   answers the hand-over, starts the story and lifts the freeze, in that order; on
   a failed step it prints what was done and the commands left (`sdlc start`,
   `sdlc unfreeze`). Or one at a time: `sdlc approve <ID>`, `sdlc start <ID>`,
   `sdlc unfreeze --reason "<why>"`. With nothing handed over (a running story),
   `sdlc unfreeze --reason "<why>"` alone. The reason goes on the record.
4. `sdlc unfreeze` lists what reopened: `tests_frozen`, `plan`, `design_review`.
   Design approvals stand unless the plan changes. The test reviewer's approval
   does not (the arbiter reviews where tests had gone to it; tests put back byte
   for byte keep theirs). The verifier's and code reviewers' approvals do not (a
   corrected test is a changed file). A corrected test that changes what is built
   needs a new plan at Gate 4.
5. **person or agent:** `/sdlc:next <ID>`. The test author gets the reason and the
   test, then `sdlc freeze`. A person may edit the test and run `sdlc freeze` in
   `<wt>` instead, but where a test reviewer is staffed `sdlc freeze` refuses
   until it approves (`SDLC-E0029`) and only the loop asks it; let `/sdlc:next`
   finish. Record afterwards `sdlc gate tests_frozen pass --story <ID> --note
   "..."` if freezing by hand.

**Freeze output when the code exists.** `sdlc freeze` runs only the new and
changed tests (`commands.test_files`, else `commands.test`) plus
`commands.freeze_check`. Tests that pass against written code are taken only
because a person lifted the freeze after the implementation gate; otherwise
`SDLC-E0085`. The new freeze covers every test file in the worktree then.

**Recovery from `SDLC-E0085` (late unfreeze).** Unfreezing before the
implementation gate was recorded leaves a corrected test that passes and a freeze
that refuses; recording the gate now does not count, and with no freeze standing
`sdlc unfreeze` has nothing to lift.

1. **person:** `sdlc gate implementation fail --story <ID> --note "<why>"`.
2. **person:** put the test files back as the lifted freeze held them; move aside
   any added since.
3. **person:** `sdlc freeze` (where a test reviewer is staffed it waits for a
   review of the tests as now: let `/sdlc:next <ID>` ask, saying why they are
   back as they were).
4. **person:** `sdlc unfreeze --reason "<why>"`.
5. Correct the test again; this time the freeze takes it.

**`freeze_broken`** (a frozen test changed or removed without an unfreeze;
`SDLC-E0025` names each file). A correction by the test author is not this:
refreeze takes it. Otherwise: if the change should not be there, put the file
back, `sdlc approve <ID>` in `<wt>`, `/sdlc:next <ID>`. If the test had to change,
lift the freeze as above so the change is a decision on the record.

**A new test file after the freeze** stops the gates (`SDLC-E0043`) until it is
removed, taken by refreeze as a correction, or frozen: person lifts the freeze,
adds the file, freezes again. `freeze.allow_new_test_files` true: only the
implementer is still refused (not a setting), and `sdlc freeze` adds the file to
the existing freeze once the test reviewer has approved the tests with it. A test
written after the code can be written to pass; leave it off unless needed.

## A hook refusal

A refusal is the hook deciding, never a crash (it fails open on its own faults).
In a project with a `.sdlc/config.json`, a few rules apply in every session: the
person-only commands, Claude Code's own configuration, starting another session
and turning enforcement off. The rest apply only when a story is being worked, the
call comes from the session that ran `/sdlc:next` or its agents, and `SDLC_ENFORCE`
is not `0`.

**Reading it.** A hook refusal has the rule in one clause, `Instead:` with the
permitted way, and the rule's name in square brackets, optionally an `SDLC-E`
code in round brackets just before it. Only the first rule that refuses is named;
getting past it can uncover the next. A command refusal has `why`, `fix` and a
code; read `fix` first. The rule's name is a heading in
[enforcement.md](enforcement.md); the code is in [errors.md](errors.md).

**What an agent does next.**

1. Read `Instead:` and take that route.
2. If the refusal says the action is a person's (approval, unfreeze, ack, remap,
   release, promote, assign, stop before the gates have passed, a slash command),
   stop and tell the person the exact command. Do not look for another route:
   no shell spelling, other tool, other session, env var, or edit to state files
   or config that reaches the same effect. A refusal that is worked around stops
   protecting the next story too.
3. If a rule is wrong for the project, say which rule and why in the hand-over.
   Only a person changes settings, `CLAUDE.md`, the backlog or review policy
   (`write-protected-path`, `backlog-is-not-edited`).
4. `sdlc hook ran out of time` (`not-checked-in-time`): nothing was broken; retry
   as the reason says (a long command in shorter parts, a file change as it is).

**Common reasons.**

| Reason begins | Cause | Next |
| --- | --- | --- |
| `there is no story being worked on` (`SDLC-E0011`) | wrong checkout | `sdlc status`; run in the worktree it names |
| `"<ID>" is held by another checkout` (`SDLC-E0050`) | story is under way elsewhere | run there; `/sdlc:next <ID>` works anywhere |
| `there is no story to start` (`SDLC-E0010`) | nothing `ready`, or all under way | `sdlc story list` |
| `the story's worktree could not be made` (`SDLC-E0053`) | `init`'s setup not committed | person commits `.sdlc/config.json` and `CLAUDE.md` to trunk |
| `commands.smoke failed in the story's new worktree` (`SDLC-E0041`) | trunk does not build fresh | person fixes trunk or the smoke command |
| `<gate> is blocked by a reviewer` (`SDLC-E0030`) | block stands | rework ([A reviewer blocks](#a-reviewer-blocks)) |
| `this story has not been through the gates that come before committing` (`commit-gate`) | early commit | `sdlc status` shows the next gate |
| `the agent that implements a story does not write its tests` (`implementer-does-not-write-tests`) | implementer touched a test | make the tests pass; if wrong, say so |
| `... is a frozen acceptance test` (`frozen-test-is-not-edited`) | edit after freeze | [A frozen test is wrong](#a-frozen-test-is-wrong) |
| `... would be a new test file added after the freeze` (`no-new-test-after-the-freeze`) | new test file | same section |
| `... is protected while a story is being worked on` (`write-protected-path`) | edit of `.sdlc/config.json`, `CLAUDE.md` | person edits between stories |
| `... is the backlog` (`backlog-is-not-edited`) | backlog write | person edits between stories |
| `neither the main conversation nor an agent outside the loop writes code or tests during an iteration` (`orchestrator-delegates`) | main thread wrote code | delegate to the story's agents, or person stops the story first |
| `` `git push` writes refs `` (`branch-through-the-tool`) | push or branch move | person pushes from their terminal; the loop never pushes |

**Person-only reasons** (refused from any agent, in every session of the
project): `an approval is a person's answer` (`approve`), `lifting the test
freeze is the move an agent would make` (`unfreeze`), `acknowledging says a
person has read what landed on trunk` (`ack`), `ending the iteration before the
story's gates have passed` (`stop`). `sdlc stop` after every gate passed lands the
story and is not refused. `SDLC-E0079` is the same refusal from the command in
any process Claude Code started.

**When nothing was refused.** Not all of the four conditions above held (a second
session in the same repository is never checked), or the hook is degraded: it lets
the call through and prints a warning starting `sdlc:` (config unreadable, binary
not found: `sdlc: the sdlc binary was not found, so nothing is being enforced`).
Run `sdlc doctor` in the worktree (changes nothing; `problem` lines carry the
fix; exits non-zero on a problem). A desktop app keeps the `PATH` it started with:
quit and reopen after installing. For the hook's decisions, a person starts
Claude Code with `SDLC_DEBUG_FILE=<file>`; the last line per call
(`hook decision ... allowed= rule= via=`) is the decision, `via` the reading of a
shell command (`released`, `shell`, `decoded`, `braces`) that found the program.
`sdlc trace <ID>` counts the story's refusals by rule and agent. `SDLC_ENFORCE=0`
(exactly) switches enforcement off for a session; only the person who starts the
session can set it, and an agent that tries is refused (`enforcement-stays-on`).

## Stopping, resuming, releasing and abandoning

Everything the loop knows is on disk: each gate's outcome and note (the story's
record), documents in `.sdlc/stories/<ID>/`, reviews in
`.sdlc/stories/<ID>/reviews/`, code in `<wt>`, the freeze (belongs to the story,
in force in the worktree), cost. Closing a session changes nothing.

**Resume.**

1. **person:** `/sdlc:next <ID>` in Claude Code in the project. The loop resumes
   at the first gate not passed. Name the story: a plain `/sdlc:next` begins the
   next `ready` story, except in the session still working the story and in a
   session opened in `<wt>`.
2. To look first: `sdlc start <ID>` in the project prints `Resumed <ID>`, worktree,
   branch and each gate reached with its outcome and note. `sdlc status` shows
   `held` (story and worktree), `waiting` (handed to a person; will not start
   until answered) and `next up`.

**Put down.** Nothing is needed to close a session. To end the iteration on
purpose: **person:** `sdlc stop` in `<wt>` (in the project it answers `No
iteration was running.`). It records nothing and changes no gate; the hook
stands down for that story (rules apply only while a story is worked, and only to
the session working it). Once every gate has passed, `sdlc stop` in `<wt>`
**lands** the story instead; to keep a finished story back run
`sdlc escalate hold_landing --message "<why>"` first, answer with `sdlc approve
<ID>` later, then `sdlc stop` lands it.

**Taking over by hand.** Stop, edit in `<wt>` as the person. The tests stay
frozen. Edits make the verifier's and code reviewers' approvals stale (design
reviews go stale only if the plan changed); check with
`sdlc review list --story <ID> --gate code_review`. Reopen:
`sdlc gate verification fail --story <ID> --note "<what changed>"` (reopens
`verifier_review`, `code_review`), then `/sdlc:next <ID>`. Without it the commit
is refused (`SDLC-E0029`) naming the stale reviews.

**Reopen a finished story that has not landed.** `sdlc start` refuses a story
whose gates all passed (`SDLC-E0033`). In `<wt>`:
`sdlc gate <gate> fail --story <ID> --note "<why>"` (e.g. `code_review`, which
reopens `commit`, `retro`), then `/sdlc:next <ID>`.

**Release (move to another checkout).** A story stays with the checkout that
started it. A deleted or moved worktree is `SDLC-E0051` on every command.
**person:** stop the story in its checkout (`release` refuses while it runs),
then `sdlc release <ID> --reason "<why>"` (any checkout, own terminal, or
`/sdlc:release`). Then `sdlc start <ID>` picks it up in any checkout. Only the hold
moves; uncommitted work stays in the old checkout. If the freeze was in force and
you start in a fresh checkout, every test file counts as frozen until lifted and
taken again there. A stale note naming a story another checkout holds: `sdlc
stop` there clears it.

**Abandon.** **person:** `sdlc stop` in `<wt>`, then set the story's `status` to
`dropped` in the backlog. A `dropped` story is never started; stories that
`depends_on` it wait for ever, so update them.

**Damaged record.** `sdlc stop` works when others do not: if
`.sdlc/stories/<ID>/gate-record.json` cannot be read, it prints that it did not
write the stop and still ends the iteration; the hook stands down. It does not
repair the file: `sdlc start` keeps refusing (`SDLC-E0005`) until it reads;
`sdlc doctor` names each unreadable file; restore it from git if committed. A
story whose id left the backlog cannot be committed: restore the id, or
`sdlc stop`.

**With `git.worktrees` false.** Stories run in the project itself, one at a time.
Every command runs there. A plain `/sdlc:next` resumes the story under way. A
story awaiting a person holds the checkout. A story is `done` when its last gate
passes; `sdlc stop` puts it away and lifts its freeze for the next story.

## Trunk moved, or a rebase

**Landing.** `sdlc stop` in the finished story's `<wt>` (run by `/sdlc:next` at
the end of Gate 9) moves trunk by fast-forward, marks the story `done`, lifts
the freeze and removes `<wt>` and `story/<ID>`. Nothing is pushed. The backlog
and `.sdlc/stories/<ID>/` change in the main checkout, uncommitted, for a person
to commit. It checks first:

- worktree clean, on `story/<ID>`, no rebase or merge part-way;
- no merge commit; no change under `.sdlc/`, the backlog or the review policy; no
  unresolved conflict markers;
- trunk only moved forward. If another story landed first, the stop puts the
  story's commits onto the new trunk itself (same authors and messages, new
  commits unsigned); if they do not apply it restores the branch, names the files
  and refuses (`SDLC-E0075`); a rewritten trunk is refused (`SDLC-E0054`);
- frozen tests as frozen (a test file only trunk changed is not held against the
  story; one the story's commits added, changed or removed is);
- the change is the one reviewed: after the stop's own rebase, reviews and the
  person's pre-commit approval stand if the result is line for line the reviewed
  change; any other difference needs reviews again, and approval again;
- configured commands pass on what becomes trunk: if Gate 5 recorded a result for
  exactly those files and the story was not put onto a newer trunk, it lands on
  that result; otherwise it runs the commands and a failure lands nothing
  (`SDLC-E0055`).

A refused landing leaves trunk where it was. Another landing in progress: the
stop waits up to eight minutes.

**Agent, on a refusal that says stop again** (another story landing, trunk moved
during the landing, a stop cut short or interrupted `SDLC-E0098`): run `sdlc stop`
in `<wt>` again, up to three times (a command that passed on the same tree is not
run again); the third refusal: `sdlc escalate <type> --message "<why>"` and
stop. **A conflict (`SDLC-E0075`), a rewritten trunk (`SDLC-E0054`), uncommitted
files on trunk's checkout (`SDLC-E0056`): escalate at once; the agent does not
resolve conflicts.**

**Person, resolving a conflict or a rebase.** In `<wt>`, own terminal:

1. Read `git config --show-origin --list` and `.gitattributes` first: the rebase
   is git's own, runs the repository's hooks, merge drivers, editor and filters
   with the person's privileges.
2. `git rebase <trunk>`; resolve the files it stops on, `git add`, continue until
   it finishes. `<trunk>` is `git.trunk_branch`.
3. Where an agent handed the story over: `sdlc approve <ID>` (after
   resolving, so the approval is of the work as it now is). Where the story waits
   for a person by tier or path, the rebased work is approved again; with no
   question open the stop says so with `SDLC-E0037`.
4. `sdlc stop` in `<wt>`: runs the configured commands on the result and lands.
5. If a configured command fails (`SDLC-E0055`): run it in a checkout that has
   trunk checked out with nothing uncommitted; where it passes there,
   `sdlc gate implementation fail --story <ID> --note "<why>"` in `<wt>`, rework
   through the gates, `sdlc stop`; where it fails there too, the failure is
   trunk's: fix trunk, then `sdlc stop` lands the story. Any other failed check is
   the person's to put right, or to reopen: approve (or `--reject`) first, then
   `sdlc gate implementation fail`, then `/sdlc:next`. `sdlc stop` run by a
   person runs the story's code with the person's privileges: read the changes
   first.

**A frozen test and trunk** (`SDLC-E0025`, `SDLC-E0043`). In a story's worktree a
test file only trunk changed since the cut is not held against the story; one
trunk changed that the story also changed, or took away, is put back as trunk has
it. An unfreeze does not clear one the story renamed or took away (the freeze
holds only the files the worktree has): restore it from trunk. Where the freeze
does have to be lifted and the story was handed over, all **person:**
`sdlc approve <ID>`; `sdlc start <ID>`; `sdlc unfreeze --reason "<why>"`;
`/sdlc:next <ID>`, or the one command
`sdlc approve <ID> --unfreeze --reason "<why>"`.

**A commit made before the commit gate** (`SDLC-E0046`, `HEAD has moved since the
story started`): **agent:** record the gate failed, `sdlc escalate`, stop.
**person:** keep the commits (a fix of your own, or a rebase onto trunk, usually
does) or revert them; `sdlc approve <ID>` in `<wt>`; `/sdlc:next <ID>`, which
picks up from where the branch now is. If you moved the branch and nothing was
handed over: `sdlc stop`, then `sdlc start <ID>`. The story's own commit after a
passed code review is not a move. A HEAD brought forward onto trunk in the
worktree with no commit of its own is not refused.
