# The loop

Nine gates, in order. `sdlc` refuses to record a pass out of order or without the work
present. Each gate's work goes to an agent in a fresh context; documents are stored with `sdlc
artifact write <name>`, never as loose files.

## Terms

| Term | Meaning |
| --- | --- |
| gate | one of nine numbered stages |
| freeze | content hashes of every test file, taken when Gate 3 passes; only a person lifts it |
| trunk | the branch named by `git.trunk_branch` |
| escalate | hand the story to a person and end the iteration; status `awaiting_human` |
| blocking / advisory | whether a reviewer's `block` stops the gate; advisory reviews are still required and their findings still count |
| person | whoever is at the keyboard; `approve`, `unfreeze`, `ack`, `remap`, `release`, `promote`, `staffing assign` are theirs alone |
| session | the Claude Code session that ran `/sdlc:next`; does Gates 1 and 8 and orchestrates the rest |
| instance | another review by the same reviewer, named `<role>-2`; the gate waits for every instance |
| staffing | per story: which agents are needed, and model and effort asked for (`sdlc staffing`) |
| maturity | how hard a story is tested and reviewed: `poc`, `mvp`, `production` |
| land | move trunk forward to the story's commits; the story is `done` then |

## Story statuses

Backlog statuses: `todo`, `ready`, `in_progress`, `awaiting_human`, `blocked`, `done`,
`dropped`.

| From | To | By |
| --- | --- | --- |
| `todo` | `ready` | person edits the backlog |
| `ready` | `in_progress` | `sdlc start <ID>` / `/sdlc:next` (person starts the loop) |
| any | `blocked` | person edits the backlog; `sdlc start <ID>` refuses it (`SDLC-E0010`) until the person sets it back to `ready` |
| `in_progress` | `awaiting_human` | `sdlc escalate` or a limit |
| `awaiting_human` | `in_progress` | person's `sdlc approve <ID>` then `/sdlc:next` |
| `in_progress` | `done` | `sdlc stop` lands the story (worktrees off: last gate passes) |
| `done` | `in_progress` | any gate recorded `fail` (reopen); `sdlc promote` sends it to `ready` |
| any | `dropped` | person marks it in the backlog; `sdlc start <ID>` refuses it (`SDLC-E0010`) |

A plain `/sdlc:next` starts only `ready` stories (skips `todo`); `/sdlc:next <ID>` starts a
named one, which may also be `todo`, but never `dropped`, `blocked`, `done` or waiting on a
story that is not done. A story that depends on another waits until it lands. A new story needs a fit
trunk: refused if its worktree cannot be made, if `commands.smoke` fails in the new worktree,
or, with `git.remote` on, if trunk is behind `origin`. A story being picked up again is held
to none of that.

## Gates

### Gate 1: readiness

- **Key:** `dor`. **Who:** session (and `human-advocate` if
  `human_gates.dor_advocate_check`).
- **Inputs:** the story's acceptance criteria.
- **Passes:** every criterion is a behaviour somebody could observe.
- **Fails:** a criterion describes construction: `sdlc gate dor fail`, then
  `sdlc escalate spec_unclear`. (`untestable` is raised at Gate 3, from the sdet's
  report.)
- **Record:** `sdlc gate dor pass|fail --note ...`. Then `project-manager` records the
  staffing (`sdlc staffing set`); it looks again after Gate 2 (`sdlc staffing amend`).

### Gate 2: analysis

- **Key:** `analysis`. **Who:** `researcher`.
- **Inputs:** story, `CODEMAP.md`, codebase, `CLAUDE.md` contract.
- **Produces:** `sdlc artifact write analysis` (`ANALYSIS.md`), `sdlc artifact write threats`
  (`THREATS.md`).
- **Decides:** security sensitivity (`--security-sensitive`; assumed true until set); real run
  (`## Real run` in `ANALYSIS.md`: `needed` where the story drives a tool the project does not
  build or prints a command a person runs, else `not-needed`); each open question marked
  product or implementation, each with a recommendation.
- **Record:** `sdlc gate analysis pass --security-sensitive|... --real-run needed|not-needed
  --note ...`. Product questions escalate once as `product_decision`, with every question, two
  or three options and a recommendation each.
- **Fails:** a document missing: `analysis_incomplete`.
- **Owed run:** from landing until a person runs `sdlc approve <ID> --ran "<what ran, what it
  showed>"`, `sdlc status` lists the story under `owed runs`.
- **Correcting `## Real run`:** a reviewer who finds it wrong at Gate 4, 6 or 7 sends it to
  the researcher; Gate 2 is recorded again with the right `--real-run`, which reopens every
  later gate. Each is re-recorded without delegating (standing reviews, plan and freeze, since
  their subjects did not change); the raising reviewer is asked again; Gate 5 reruns the
  commands. The route corrects towards `needed` only. A session never lowers a recorded
  `needed`; where the run is moot, a person records `sdlc approve <ID> --ran` after landing.
  After the commit gate has passed, `not-needed` is refused, and `needed` is taken only while
  a gate before commit has reopened it. A raise keeps a run already recorded.

### Gate 3: frozen tests

- **Key:** `tests_frozen`. **Who:** `sdet`, then `test-reviewer`, then `sdlc freeze`.
- **Produces:** failing tests, one or more per criterion about what the program does, id
  `AC-n` in each name; `sdlc artifact write test_plan` (`TEST-PLAN.md`: criterion to test,
  and why each fails now).
- **No test for a document:** a criterion only about what a document says (a docs page, a
  runbook, an agent definition, a comment) gets no test. `TEST-PLAN.md` names it as checked
  by reading, with the file it is about. `test-reviewer` blocks a test that reads a document
  for its wording, and a criterion about what the program does filed under that name. The
  verifier reads the document at Gate 6 and reports a gap where no sentence meets the
  criterion or one contradicts it.
- **Review:** `test-reviewer` reads tests against criteria, analysis and test plan, runs them,
  records `sdlc review add tests_frozen test-reviewer approve|block`. A block returns to
  `sdet`. Where staffed, the freeze waits for its approval of the test files as they stand; a
  test changed, added or renamed afterwards is read again.
- **Freeze:** `sdlc freeze` runs `commands.freeze_check`, then new and changed tests with
  `commands.test_files` (or `commands.test` where empty) and refuses where they pass. Then it
  records every test file; from then on neither implementer nor session edits them. A
  frozen test changed or gone, or a new test file not taken by the freeze, stops every later
  gate.
- **After an unfreeze:** the run takes only tests added or changed since the freeze lifted. A
  passing run is taken, and says so, only where the implementation gate was recorded (pass or
  fail) before the unfreeze. A session can record that gate as failed at any gate, so read
  plain `sdlc status` before lifting early. Rows added after the code cannot be seen to fail;
  the test reviewer judges them on what they hold.
- **Lifetime:** the freeze belongs to the story; it survives a stop and a new session, and is
  lifted when the story is done.
- **Wrong frozen test:** a reviewer that finds only a test change fixes a finding marks it
  `--needs-test-change` on `sdlc review add`. After the other rework, a fresh `sdet` corrects
  the tests (brief: findings, criteria, frozen files), `test-reviewer` reads the correction,
  and `sdlc refreeze` takes it as a decision on the record and sends the story back to Gate 3.
  The implementer cannot run `sdlc refreeze` (hook refuses). It refuses with `SDLC-E0097`
  unless all hold:
  - (a) the acceptance criteria are byte for byte as the freeze took them;
  - (b) the corrected tests still fail at the commit the story was cut from (changed and new
    test files run once in a scratch worktree of that commit, judged by one exit status; the
    log is `refreeze-<n>.log`; a whole-package runner or a build error can fail it for no test
    reason);
  - (c) every frozen test is still there by name, per `paths.tests.name_pattern`;
  - (d) every test reviewer staffed for the story approves the tests as they now are;
  - (e) a correction is left under `freeze.max_corrections`.
- **Trust limit:** `sdet` and `test-reviewer` could between them loosen a test; each
  correction is visible in `sdlc log` as a decision by `sdet`, and the diff of the files it
  names is what to read.
- **Escalation:** a refused or over-limit correction goes to a person as `frozen_test_wrong`;
  a person runs `sdlc unfreeze` (or `sdlc approve <ID> --unfreeze --reason "..."`, one act
  that approves, takes the story up again and lifts the freeze). Reviewer limits do not come
  here; the arbiter rules first.

### Gate 4: plan and design review

- **Keys:** `plan`, then `design_review`. **Who:** `implementer`, then up to five reviewers in
  parallel, not reading each other.
- **Produces:** `sdlc artifact write plan` (`PLAN.md`: the smallest change that passes the
  frozen tests, steps another could follow, the alternative rejected and why). Revisions are
  kept in `plans/`.
- **Reviewers:** `architect`, `security`, `red-team`, `perf`, `human-advocate`: each `sdlc
  review add design_review <role> approve|block --important N --finding "..."`. See
  [team.md](team.md) for who blocks.
- **Passes:** every reviewer the story needs has reported on the plan as it now stands, and
  every blocking one approved. A block returns to the implementer; same reviewer blocking
  twice goes to its arbiter.
- **Later:** an open design_review finding stops Gate 6 passing. `red-team`'s gaming vectors
  go to the verifier.

### Gate 5: implementation

- **Key:** `implementation`. **Who:** `implementer`, then `sdlc`.
- **Does:** carries out the plan one step at a time, running `commands.test_files` after each.
  Cannot touch or add a test file. Closes each finding (see
  [Findings](#findings-and-the-scout-rule)).
- **Record:** `sdlc gate implementation pass`. `sdlc` runs, in order and where set:
  `fmt_check`, `lint`, `build`, `test`, `coverage`, `mutation`. Each must pass; `coverage` and
  `mutation` must reach `thresholds`. What passed is recorded against the files as they stood.
- **Fails:** `SDLC-E0095`, naming the command with its last lines; the full output is
  `.sdlc/stories/<ID>/implementation-run.log`. Every rework that changes a file records the
  gate again. Failures count towards `loop.max_rework_rounds`.
- **Escalates:** a frozen test contradicts a criterion (`frozen_test_wrong`); the implementer
  never edits the test.
- **Hygiene:** keep build output under a git-ignored path; a file a command leaves untracked
  and unignored makes the recorded result stale, and the verifier and landing rerun
  everything.

### Gate 6: verification

- **Keys:** `verification`, then `verifier_review`. **Who:** `verifier`.
- **Does:** re-derives each criterion before reading a test; compares with frozen tests. Does
  not rerun commands while Gate 5's result matches the files (marks them `run by sdlc`);
  reruns only where files changed. Hunts by hand for code that passes without the behaviour,
  and checks each gaming vector `red-team` named. Verifies at least one criterion end to end
  without the test that claims it. Checks every design-review finding was closed, honestly.
  Compares `real_run` in `sdlc status --json` with `## Real run`; blocks if they differ.
- **`commands.run` set:** the verifier runs it at every Gate 6, whatever Gate 5 recorded, in
  the story's worktree. `VERIFICATION.md` `## Run` gives the command, exit status and, per
  exercised criterion, what it showed. The gate is refused (`SDLC-E0100`) until `## Run` names
  one of the story's criteria. A failed run is a blocking finding. Unset: `## Run` says so and
  names the criterion checked by hand.
- **Produces:** `sdlc artifact write verification`; `sdlc review add verifier_review verifier
  approve|block`.
- **Fails:** a block returns to Gate 5. The same verifier is resumed after Gate 5 is
  re-recorded, shown how each finding was closed and which files changed.

### Gate 7: code review

- **Key:** `code_review`. **Who:** `code-reviewer`, `security`, `perf`, `human-advocate`.
- **Passes:** as Gate 4, with the story's files in place of the plan. Reviewed in a context
  that never saw how the work was written.
- **Fails:** a block returns to Gate 5. An open finding from either review stops the commit.

### Gate 8: commit

- **Key:** `commit`. **Who:** session, in the worktree, on `story/<ID>`. Trunk does not
  move.
- **Refused by the hook** until every earlier gate passed; the refusal names the gate. It
  rechecks that the verifier and code reviewers approved the files as they are now.
- **Pause:** the story waits for a person (`pre_commit_approval`) when its `risk_tier` is in
  `human_gates.pre_commit_pause_tiers` (default `["high"]`) or its change touches a path
  matching `human_gates.pre_commit_pause_paths` (adds to tiers only). The refusal names the
  tier or each file and pattern. Where `sdlc` cannot read what it needs to decide, it pauses.
  `sdlc status` says beforehand whether the commit will pause and why. A commit without a
  pause shows on a `no pause` line in `sdlc log` until `sdlc ack`.
- **Person answers:** `sdlc approve <ID>` or a rejection with `--reject`; see
  [situations.md](situations.md).

### Gate 9: retro and landing

- **Key:** `retro`. **Who:** `bookkeeper`, then the session runs `sdlc stop` in the worktree.
- **Produces:** `sdlc artifact write retro` (`RETRO.md`: departures from the plan, what sent
  the story back and where it could have been caught earlier, what is newly known; `##
  Validation`: what ran for real at Gate 6, and whether a run is owed or made). `sdlc codemap
  write` for `CODEMAP.md` sections.
- **Lists:** referred findings, for a person. Opens no story for them.
- **After landing, left to a person:** commit the backlog (story now `done`) and
  `.sdlc/stories/<ID>/`; push; record an owed run.

## Gate record keys

Eleven keys for nine gates: `dor`, `analysis`, `tests_frozen`, `plan`, `design_review`,
`implementation`, `verification`, `verifier_review`, `code_review`, `commit`, `retro`.
Outcomes: `pass`, `fail`, `pending`. Recording any gate again, pass or fail, reopens every
gate after it (the command prints `reopened: ...`). No flag skips a gate. A finished story can
be reopened by recording one of its gates `fail`.

## Who runs which command

| Gate | Command | Who | When |
| --- | --- | --- | --- |
| 3 | `commands.test_files` | `sdet` | its own tests, as written |
| 3 | `test_files`, or `test` where empty | `test-reviewer` | files new or changed since the story began |
| 3 | `freeze_check`, then `test_files` (or `test`) | `sdlc` | at `sdlc freeze` |
| 4, 5 | `commands.test_files` | `implementer` | before planning, after each step |
| 5 | `test`, `build`, `lint`, `fmt_check`, `coverage`, `mutation` | `sdlc` | recording the gate, and after every rework |
| 6 | same | `verifier` | only where files changed since Gate 5's result |
| 6 | `commands.run` | `verifier` | every Gate 6, where set |
| 9 | same | `sdlc` | at landing, where files or a command differ from the recorded result |

Outside the gates: `commands.smoke` at story start; `commands.fmt_file` on each file an agent
writes.

## Escalation

`sdlc escalate` hands the story over; the session ends its turn. A person answers with `sdlc
approve <ID>`; the story resumes at the gate it stopped at. Reasons:

| Reason | Cause | Person does |
| --- | --- | --- |
| `product_decision` | Gate 2 found product questions | answer each in the story, then approve |
| `spec_unclear`, `design_decision` | one product question stopped an agent; at Gate 1 a criterion describes construction | settle in the story, approve |
| `analysis_incomplete` | Gate 2 ended without a document stored | read, approve to rerun |
| `untestable` | a criterion cannot be observed from outside | rewrite the criterion, approve |
| `frozen_test_wrong` | a frozen test contradicts a criterion; or a correction was refused or over `freeze.max_corrections` | `sdlc unfreeze`, see [situations.md](situations.md) |
| `freeze_broken` | at Gate 5 an acceptance test changed after the freeze | see [situations.md](situations.md) |
| `pre_commit_approval` | Gate 8 pause | read, approve or send back |
| `work_by_hand` | the gate's agent is disabled | do that gate's work by hand, following the agent's definition |
| `review_not_converging` | an arbiter blocked `loop.max_review_rounds` times (default 2) | decide who is right |
| `gate_failing` | same gate failed `loop.max_rework_rounds` times (default 3) | read the last note, approve |
| `loop_stalled` | session ended its turn mid-story with nothing recorded more than `loop.max_stop_blocks` times (default 3) | approve to carry on |
| `agent_failed` | an agent's run failed more than `team.retries` times at one gate (`sdlc team failure`) | read, approve to rerun, or reject |

The last four are counted by `sdlc`; the count restarts on the person's answer. A session may
hand over under another word when a contract rule blocks a gate. A person's decision typed
only into the chat is lost by the next gate: write it into the story (backlog, criteria) or
the answer.

Seven commands are a person's alone (recording a real run is `approve --ran`): `approve`,
`unfreeze`, `ack`, `remap`, `release`, `promote`, `staffing assign`;
the hook refuses them from an agent. An agent that needs one stops and tells the person.

## Two kinds of decision

- **Product** (a person's): what the user sees or can do; which reading of a criterion is
  meant where readings change that; story scope; anything `## SDLC Contract` in `CLAUDE.md`
  reserves. Stop once, with every such question, two or three options each, and a
  recommendation. Not a failed run.
- **Implementation** (the loop's): edge-case behaviour, whether a suspected bug is real, which
  design meets the criteria, test kind, internal names, and, where the contract allows, which
  open-source dependency. Never stop for one. The agent recommends and says why; the loop
  applies it.
- **Record:** `sdlc decide` with the question, every option (`--option`, at least two), the
  one chosen word for word, the reason, and `--by <agent>`. Stored in
  `.sdlc/stories/<ID>/DECISIONS.md`; `sdlc log` lists them; `sdlc status` counts those not
  acknowledged; `sdlc ack` marks them read. A decision changes no gate, review, freeze,
  staffing or approval. Nothing in `sdlc` sorts questions; agents judge against the
  definitions above.

## Rework and review rounds

- A block is answered by the same reviewer looking again at revised work; its new verdict
  replaces the old.
- One round of review goes back as one piece of rework: after every reviewer of the round (an
  arbiter too) has recorded, all findings and nits go to the implementer in one brief; no
  reviewer is asked to look again until that rework is done. Each re-reads only what changed
  and how each finding was closed.
- A failed gate is recorded `fail` with a note.
- Limits (`loop`): same gate failed `max_rework_rounds` times (3) escalates `gate_failing`.
  Same reviewer blocked `max_review_rounds` times (2; per agent `max_rounds`) goes to its
  arbiter; the arbiter blocking as many times escalates `review_not_converging`. Counts
  restart on a person's answer.
- A block does not count towards the limit if it repeats none of the reviewer's earlier
  findings at that gate and names fewer important ones than its last block there. `sdlc review
  add` says `converging` (and `compared` in `--json`) when it records it; the comparison is
  recomputed each time. Findings are numbered by gate and reviewer; those from another gate
  are not compared.
- Exception for maturity below `production`: see [Maturity](#maturity).
- A block must name at least one important finding; a review with only nits is an approve with
  the nits listed.

## The arbiter

- Triggered when a reviewer's block count reaches its limit.
- A fresh agent of the reviewer's own kind, asked for one step higher: the next effort in
  `team.efforts`, or the next model where effort is already highest. Given as data: the
  findings still open, how each was closed, the reviewer's reviews, and the reviewer's `##
  Approach`.
- Rules on each finding, fixed or declined with a reason; each ruling is recorded as a decision.
- From its first review, the arbiter's review stands in the reviewer's place at that gate and
  the reviewer is refused there. Recorded as `<role>-arbiter`; `sdlc review list` shows
  `approve (by architect-arbiter, round 1)`.
- Same limit as the reviewer; when it has blocked that many times, the story escalates as
  `review_not_converging`; the person's answer gives the reviewer its turn again.
- Every blocking-capable reviewer has one: `test-reviewer` (Gate 3), reviewers of the plan
  (4), `verifier` (6), reviewers of the code (7). Each instance has its own. A disabled
  reviewer has none; its limit escalates.
- `sdlc` cannot see the arbiter was fresh. `sdlc trace` shows which agents ran.

## Findings and the scout rule

A story leaves what it touches better than it found it. A finding is fixed in the story or
declined with a reason on the record, never put off to a later story; a defect noticed in a
file the story changes is fixed there too.

- **Finding:** numbered `F-1`, `F-2`, ... across a reviewer's rounds at a gate; listed with
  `--finding` on `sdlc review add`. Keep `$`, backticks and double quotes out of finding and
  reason text.
- **Closing:** `sdlc finding close <gate> <role> F-N` with exactly one of:
  - `--fixed`: the story now does what was asked;
  - `--declined --reason ...`;
  - `--referred --reason ...`: about something outside the story's files that cannot wait;
    carries on, a person reads it at the end. Refused for a file the story changes.
- **Class:** a reviewer raises a defect as one finding naming the pattern and every place it
  occurs in the change. A later instance is a new finding whose text names the first finding's
  number: counted as a repeat. In its first review of a gate it also lists every defect in a
  changed file already there at the commit the story was cut from, marked `pre-existing`
  straight after the importance (with or without a colon; text that merely starts with the
  word is read as the mark, so reword it). The mark lifts nothing; shown by `sdlc review
  list`, `sdlc finding list`, `sdlc status`, `sdlc log`, counted by `sdlc trace`. An older
  `sdlc` that saves the record drops the mark.
- **Ledger:** the findings and closings. `sdlc status` lists open, declined and referred;
  `sdlc log` keeps all after landing; `sdlc finding list --gate <gate> --role <role>`.
- **Held in three places:** an open design_review finding stops Gate 6; an open finding from
  either review stops the commit; the verifier checks the ledger against the diff (every fix
  is in the code, every decline sound); the retro lists referred findings.
- `sdlc` checks neither whether a fix is real nor whether a decline holds; the raising
  reviewer and the verifier judge.
- A finding only a frozen-test change fixes: `--needs-test-change` (see Gate 3).

## Review policy

- Every reviewer reads `REVIEW.md` (repo root; `reviews.policy` relocates it) first: what is
  important, what is a nit, the nit cap, what is not worth reviewing.
- A reviewer reports at most five nits, or the policy's cap where lower, most useful first,
  and the rest as a count.
- A reviewer blocking a gate for the second time in a story ends with `## Approach`: whether
  the plan's approach keeps causing its findings and, if so, what to do instead. At Gate 3 it
  concerns the test plan, at Gate 1 the story. The implementer gets it with the findings at
  Gate 4; an arbiter gets it too.
- No agent may write the policy and no story can land a change to it. A person edits it on
  trunk between stories. A story under way keeps the copy its worktree was cut from.

## Maturity

| Maturity | The work proves |
| --- | --- |
| `poc` | the happy path and the cases the criteria name |
| `mvp` | that, plus each failure listed under `## Likely failures` in the analysis, with a message saying what to do next |
| `production` | everything |

- Set by `maturity` in the story, else `backlog.default_maturity` (default `production`).
  Fixed when `sdlc start` begins the story and kept in its record; later edits wait for the
  next start. Shown by `sdlc status`, `sdlc staffing show`, `sdlc trace`.
- A finding asking for more than the maturity calls for may be declined by the implementer
  with the reason exactly `maturity: <level>` (the story's own level). `sdlc` writes it to
  `.sdlc/stories/<ID>/HARDENING.md`, which no agent can write while the story is worked on.
- At `design_review` and `code_review` a block whose every important finding is so declined
  stops nothing and is not a non-converging round. Never lifted that way: the verifier's
  block, `security`'s block on a security-sensitive story, any block at `tests_frozen` (so the
  test reviewer raises nothing beyond the story's maturity). A decline for another reason or a
  level the story is not worked at is ordinary. At `code_review` no agent judges such a
  decline afterwards; a person reads each in `sdlc log`, `sdlc status`, `sdlc trace`,
  HARDENING.md.
- Floor at every maturity: a criterion not met, a defect in what the story does, a security or
  data hole, a false statement, `thresholds.coverage_min` and the freeze.
- Below `production` the implementer marks the feature at the head of its documentation page
  `Experimental (maturity: <level>)`; the code reviewer blocks a change that leaves it out.
- A done story below `production` is listed by `sdlc status` with its HARDENING.md entries. A
  person raises it: `/sdlc:promote <ID> <maturity>` or `sdlc promote <ID> <maturity>`. The
  story returns to `ready` at the higher maturity; its record is kept under
  `.sdlc/stories/<ID>/<level>/` (read by `sdlc log`, `sdlc trace`); the next Gate 2 turns
  HARDENING.md entries into proposed criteria. No command lowers a maturity.

## Stale approvals

An approval is of something; if that changes the approval is stale. The gate waits for every
reviewer's verdict on the work as it stands; `sdlc review list` marks `what was reviewed has
changed since`, and names what changed (story fields, test files, plan sections, files of the
work).

| Review | Approved |
| --- | --- |
| `human-advocate` at Gate 1 | the story as the backlog has it |
| `test-reviewer`, Gate 3 | every test file by name and content |
| plan reviews, Gate 4 | the plan (the `## Where each finding landed` section is excluded while it holds only cross-references) |
| `verifier` and code reviewers, Gates 6, 7 | every file in the worktree that git tracks or would track |

- Never stale: recording a gate, review or cost; stopping and resuming; a person's answer to a
  hand-over.
- Editing a criterion in the backlog after the reviews does not stale the verifier's or code
  reviewers' approvals. After the freeze, send the story back: lift the freeze, or record the
  gate to return to as failed.
- A reviewer asked to look again is resumed and shown what changed: `sdlc artifact diff plan`
  for the plan, plus its findings and how each was closed. Where no diff can be given, it
  rereads the whole plan. The verifier is resumed likewise.
- The check runs again at the commit and at landing: refused if a file changed since the
  verifier and code reviewers approved.

## Rebase, trunk moved, unfreeze

- A frozen test both story and trunk changed is accepted where the file is the clean merge of
  its frozen copy and trunk's; the record lists it as merged beside the files accepted as
  trunk's. A hand-resolved conflict, or a checkout that converts line endings, is not that
  merge and needs a person.
- A rebase leaving the story's change line for line as it was keeps the reviews: `sdlc review
  list` says each was carried, from the base reviewed to the base now. The commit gate or stop
  puts a `carried` event on the record naming each reviewer and the bases. It keeps a person's
  approval too (a `carried` event); neither commit gate nor stop asks again. A line moved
  within its file, or slipped in beside trunk's, is not line for line.
- A HEAD brought forward onto trunk before the commit gate, with no commit of the story's own,
  becomes the story's base at the next gate.
- A gate reopened by a rebase, unfreeze or refreeze, with no review outstanding and none
  stale, is recorded again without delegating to any agent.
- Where the stop itself put the story onto a newer trunk, the reviews and the person's
  pre-commit approval stand if the result is the reviewed change line for line; any other
  difference needs reviews again, and the approval again if the story waited for it.
- Unfreeze: `sdlc unfreeze` (person) records the reason and returns the story to Gate 3. A
  freeze lifted after the code is written lets rows be added for coverage or to correct a
  test; see Gate 3 for what the next freeze takes. A correction a refusal sends to a person:
  `sdlc approve <ID> --unfreeze --reason "..."`.

## Checkouts, claims and landing

- **Main checkout:** the project. **Worktree:** `.sdlc/worktrees/<ID>`, branch `story/<ID>`
  cut from the tip of trunk (not from the project's files; the main checkout may be on any
  branch with anything uncommitted). Commands run in the worktree.
- A new worktree has only what trunk commits; dependencies must be installed by
  `commands.smoke`, which runs first in the new worktree (see [setup.md](setup.md)).

| In the worktree | In the project |
| --- | --- |
| code and tests the story changes | the backlog |
| the story's commits on `story/<ID>` | the story's documents and reviews, `.sdlc/stories/<ID>/` |
| the test freeze | every other story's worktree |

- **Change settings, backlog, review policy and `CLAUDE.md` contract on trunk, in the project,
  never in a worktree.** `sdlc stop` refuses (`SDLC-E0055`) a story whose commits change
  anything under `.sdlc/`, the backlog or the review policy. A worktree keeps its contract
  copy; trunk's change reaches stories started after.
- **Several stories:** one Claude Code session each: `/sdlc:next <ID>` from the project, or
  `sdlc start <ID>` in a terminal then a session in the worktree (`/sdlc:next` alone works
  it). A plain `/sdlc:next` in a new session begins the next `ready` story and never returns
  to one under way. Dependent stories wait until the dependency lands. Permissions are asked
  per session; `sdlc` approves no tool.
- **Claim:** the checkout that starts a story holds it, until done or dropped (also while
  stopped or waiting). `sdlc status` in the project names each held story and where.
  `/sdlc:next <ID>` finds the worktree from anywhere. Another command changing a held story
  from another checkout is refused `SDLC-E0050` naming the checkout. A second Claude Code
  session picking the story up takes it over; the first session's `sdlc` commands on it are
  refused `SDLC-E0048`. To move a story (worktree deleted by hand), `sdlc release` lets it go
  from the holding checkout; see [situations.md](situations.md).
- **Landing** (`sdlc stop`, run by `/sdlc:next` at the end of Gate 9; trunk moves by
  fast-forward, never a merge commit). Checks:
  - Worktree clean, on `story/<ID>`, nothing uncommitted, no rebase or merge part-way.
  - Commits the story's alone: no merge commit; nothing changed under `.sdlc/`, in the backlog
    or in the review policy; no unresolved conflict markers.
  - Trunk only moved forward. If another story landed first, `sdlc stop` rebases onto the new
    trunk; on a conflict it restores the branch, names the files and refuses (a person
    resolves; so with a rewritten trunk).
  - Frozen tests as frozen: a test file only trunk changed is not held against the story; one
    the story's own commits added, changed or removed is refused (every commit on the branch
    trunk lacks is the story's, a rebase's recreated ones included).
  - Change is the one reviewed (see Rebase above).
  - Commands pass on what becomes trunk: if Gate 5 recorded a result for exactly those files,
    with the commands and thresholds trunk has, and the story was not put onto a newer trunk,
    the stop lands on that result and says so in one line. Otherwise it says why and runs the
    configured commands; a failure lands nothing and the session reworks.
- **After:** trunk moves; status `done`; freeze lifted; worktree, branch and
  [sandboxes](#sandboxes) removed; nothing pushed. Backlog and story record are changed in
  the project for a person to commit. A worktree holding uncommitted changes is kept, and the
  stop says so. A rebased story's commits are recreated with the same authors and messages and
  are not signed.
- **Refusal:** leaves trunk where it was. Stories land one at a time; a stop meeting another
  landing waits up to eight minutes. Where the refusal says stop again (another story landing,
  trunk moved during the landing, the stop was cut short: `SDLC-E0098`), the session stops
  again up to three times before handing over; the next stop does not rerun a command that
  passed on the same tree. A conflict goes to a person at once.

## CODEMAP handling

- In a worktree no story edits `CODEMAP.md`. At Gate 9 the bookkeeper stores sections with
  `sdlc codemap write`; each is a line exactly `<!-- sdlc:add -->` (goes at the end of the
  map) or `<!-- sdlc:replace -->` (takes the place of the section by that heading), then `##
  <heading>`, text, then lines. A section is whole. Nothing in the worktree changes.
- `sdlc stop` lands the story's commits, then applies the sections to trunk's map in a commit
  of its own touching no other file, message `docs: map <ID>`, unsigned. It is text an agent
  wrote and reaches trunk unreviewed; the message says so.
- Two stories: the second applies to the map the first left.
- If sections no longer fit (trunk's map already has an added heading, or a replaced section
  changed on trunk since the story began), the story still lands and the stop prints a warning
  with `SDLC-E0076`; the change is kept at `.git/sdlc/codemap/<ID>.md`. Every `sdlc` command
  reminds until chosen. **Person only**, in the main checkout:
  - `sdlc remap <ID> --replace` (`/sdlc:remap`): puts the kept sections over what trunk holds
    under those headings;
  - `sdlc remap <ID> --drop`: discards the kept change, after editing `CODEMAP.md` by hand;
  - `sdlc remap <ID>`: makes the change once trunk's sections are again what the bookkeeper
    read.
  An agent says so and runs none of these.

## Removing a worktree

- Landing removes the worktree and branch, keeps one with uncommitted changes (and says so). A
  worktree is also left when a story is dropped part-way; its [sandboxes](#sandboxes) go at the
  next `sdlc start`.
- `sdlc doctor` (in the project) names each worktree no story holds, and what to do with each,
  in order.
- To remove one (project, trunk checked out): `git worktree remove .sdlc/worktrees/<ID>`, then
  `git branch -d story/<ID>`. Both refuse rather than lose work (uncommitted changes; commits
  trunk lacks). Check before `git branch -D`.
- Never `git clean -x` in the project: `.sdlc/worktrees/` is ignored, and `-f` twice removes
  every worktree with what is uncommitted in it.

## Sandboxes

- **What:** one repository per agent per story, made by `sdlc sandbox --agent <name>` run in the
  story's worktree ([commands.md](commands.md#sdlc-sandbox)): a clone sharing the repository's
  objects at `.git/sdlc/sandboxes/<ID>/<agent>/` in the repository's git directory, outside every
  checkout, holding the story's worktree as it is (`--at now`) or its base (`--at base`), with no
  remote and git's fsmonitor off, so it starts no daemon. Each call makes it afresh.
- **Rule:** a subagent makes no repository of its own; the hook refuses the spellings
  [`repository-of-its-own`](enforcement.md#repository-of-its-own) lists (`SDLC-E0101`), not a
  command git runs on the line's behalf. In its own sandbox it may write, commit, branch and
  reset.
- **Lifetime:** the landing removes them with the worktree; `sdlc release` removes them and keeps
  the worktree (somebody's work); a dropped story is never released or landed, so the next
  `sdlc start` removes the sandboxes of a dropped story no checkout holds, once it has let go of
  the project's lock. `sdlc status` lists the story's sandboxes; `sdlc doctor` lists any left by
  a story no checkout holds, with the lines that remove them (a person's to run).
- **Inside a sandbox:** `sdlc` commands that read or change the loop's state are refused
  (`SDLC-E0050`); run them in the checkout that holds the story.
- **fsmonitor:** where git's configuration turns `core.fsmonitor` on (macOS, Windows, Linux in
  recent git), git starts a `git fsmonitor--daemon` per repository it works in, and it keeps
  running. `sdlc`'s own git calls and its sandboxes run with fsmonitor off, so `sdlc` starts none;
  git run by a person, an agent or the project's commands in the story's worktree or the main
  checkout still can. Once the landing has removed a story's worktree, nothing of the story runs;
  a released or dropped story keeps its worktree and any daemon watching it. List:
  `ps -ax | grep fsmonitor--daemon`; stop one: `git -C '<directory>' fsmonitor--daemon stop`.
  With fsmonitor off, `sdlc`'s index reads walk the whole tree (slower in a very large
  repository). `commands.test`, `commands.coverage` and the build run in full for every gate that
  runs them, in every session: several sessions at once multiply their cost.

## Worktrees off

`git.worktrees: false`: stories run one at a time in the project itself.

- A story begins on trunk, in the main checkout; refused if on another branch or with
  uncommitted changes outside the backlog and `.sdlc/`.
- Commits go straight onto trunk; nothing lands; the story is `done` when its last gate passes.
- The bookkeeper edits `CODEMAP.md` in place; a person commits the backlog change with the
  retro.

## Where files live

All under `.sdlc/` in the project (plain text):

| Path | Contents |
| --- | --- |
| `config.json` | settings |
| `.gitignore` | keeps each story's trace out of git |
| `templates/story.schema.json` | what a backlog story may contain |
| `stories/<ID>/gate-record.json` | every gate, review and decision (read it through `sdlc status`, `sdlc log`) |
| `stories/<ID>/ANALYSIS.md`, `THREATS.md` | Gate 2 |
| `stories/<ID>/TEST-PLAN.md` | Gate 3 |
| `stories/<ID>/freeze-run.log` | tests' output at the freeze |
| `stories/<ID>/refreeze-run.log`, `refreeze-<n>.log` | last correction's test run at the cut; the run of correction n |
| `stories/<ID>/PLAN.md`, `plans/` | Gate 4; every stored revision |
| `stories/<ID>/subjects/` | the story and test files as each review read them |
| `stories/<ID>/reviews/<gate>-<role>-<round>.md` | one file per review, e.g. `design_review-architect-2.md` |
| `stories/<ID>/implementation-run.log` | what the commands printed at Gate 5 |
| `stories/<ID>/VERIFICATION.md` | Gate 6 |
| `stories/<ID>/RETRO.md` | Gate 9 |
| `stories/<ID>/DECISIONS.md` | decisions the loop made |
| `stories/<ID>/HARDENING.md` | findings declined for maturity |
| `stories/<ID>/<level>/` | record kept by `sdlc promote` |
| `stories/<ID>/trace.jsonl` | measurement of cost, on the machine; not in git |
| `stories/<ID>/.gitignore` | keeps out of git `implementation-run.log`, `freeze-run.log`, the temporary `.*-run.log.tmp*` files and `refreeze-*.log` |
| `worktrees/<ID>/` | the story's checkout while under way; git-ignored |
| `.git/sdlc/codemap/<ID>.md` | a kept CODEMAP change awaiting `sdlc remap` |
| `.git/sdlc/sandboxes/<ID>/<agent>/` | an agent's [sandbox](#sandboxes), until the story ends; not under `.sdlc/` |

The story's directory is worth committing after landing: it is the history of the change. See
[setup.md](setup.md) for what to commit.

## The trace

- `trace.jsonl` is measured while a story runs: time per gate, which agents ran, tokens each
  used, which commands ran. Read with `sdlc trace`.
- Holds times, counts, exit codes and short names (agent type, model name, tool name, command
  program). No prompt, response, command arguments, file paths or error messages.
- Kept out of git. Stops growing at 4 MiB; `sdlc trace` says so.
- A measurement, not evidence: no gate reads it.
- See [upkeep.md](upkeep.md).
