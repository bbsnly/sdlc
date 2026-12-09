# Error codes

Every `SDLC-E` code, in numeric order. A refusal prints the code and a link to
its entry here or in [troubleshooting](../troubleshooting.md). Read its `fix`
line first. Codes are never reused or renumbered.

Terms: `<ID>` story id; `trunk` the branch named by `git.trunk_branch`;
worktree `.sdlc/worktrees/<ID>` in the main checkout, branch `story/<ID>`.
Person-only commands: `approve`, `unfreeze`, `ack`, `remap`, `release`,
`promote`, `staffing assign` (slash forms `/sdlc:approve` etc.). An agent never
runs them, and where an entry says a person acts, the agent runs
`sdlc escalate` where the entry says so, otherwise stops and tells the person.

Hook messages that are not codes: see [Hook messages](#hook-messages) at the end.

## Codes

### SDLC-E0001

- **Means:** not inside a Git repository.
- **Cause:** cwd has no repository. If the message names
  `GIT_CEILING_DIRECTORIES`, the variable hides an enclosing repository.
- **Fix:** change into the repository, or `git init`; with the variable named,
  remove that directory from it, do not `git init`. (**Who:** person)

### SDLC-E0002

- **Means:** repository has no `.sdlc/config.json`.
- **Cause:** `sdlc init` not run.
- **Fix:** `sdlc init` in the root (writes settings, backlog with one story,
  contract section of `CLAUDE.md` or `AGENTS.md`); commit its files before
  `sdlc start`. (**Who:** person; agent does not init unasked)

### SDLC-E0003

- **Means:** `sdlc init` on a repository already set up.
- **Cause:** `.sdlc/config.json` exists; init refuses to overwrite.
- **Fix:** edit the file; or `sdlc init --force` between stories (overwrites
  settings). (**Who:** person)

### SDLC-E0004

- **Means:** `.sdlc/config.json` unreadable as written.
- **Cause:** invalid JSON (trailing comma, unquoted key, `//` comment), or a
  value of the wrong type (`"3"` for a number; `backlog.default_maturity`
  outside `poc|mvp|production`). Read whole or not at all.
- **Fix:** correct the line or setting the message names, on trunk; check with
  `sdlc doctor`; if hopeless, delete and `sdlc init`. (**Who:** person)

### SDLC-E0005

- **Means:** a file the loop depends on cannot be read.
- **Cause:** a loop record, a story's plan or review, or a frozen test file;
  usually hand-edited, merge conflict left in a record, or permissions.
  `.sdlc/stories` not a directory. `sdlc trace`: something stands where the
  trace goes. The file naming the active story: `sdlc stop` removes it.
- **Fix:** `sdlc doctor` lists each file. Restore from git or fix permissions;
  move a non-directory `.sdlc/stories` aside; move aside what blocks the trace.
  If sdlc itself left it unreadable, open an issue
  (https://github.com/bbsnly/sdlc/issues). (**Who:** person)

### SDLC-E0006

- **Means:** records could not be written, or the turn to write timed out.
- **Cause:** one of:
  - cannot write: permissions, full disk, a path in the way (move it aside);
  - `.sdlc/` or a directory in it is a link outside the repository (a clone can
    bring one): replace with a real directory;
  - another `sdlc` command runs: wait, rerun. A killed one is given up after
    about two minutes. Remove the named directory only if the process named is
    not an `sdlc` command;
  - the story's configured commands already run (`sdlc gate implementation
    pass`, `sdlc freeze`; one run per story, refused at once): wait; other
    stories and `sdlc status` carry on;
  - another story is landing (`sdlc status` names it): rerun `sdlc stop` after;
    if it hangs, Ctrl+C in its terminal, and the session reruns the stop up to
    three times, then hands over;
  - another `sdlc stop` lands this story: wait; rerun if not landed;
  - `sdlc sandbox` could not make the sandbox's directory, or a directory on
    the way to it is a link: the message names it.
- **Fix:** per cause above. If the reason says the gate failure or block "was
  not recorded" because the story could not be handed over: put right what it
  names and rerun the same command (failure counted once). If it says the story
  is "only partly handed over": do not rerun; `sdlc status`; a person answers an
  open question with `/sdlc:approve <ID>` or `sdlc approve <ID>`, then checks
  `.sdlc/` and the backlog's directory are writable. (**Who:** agent for waits
  and reruns; person for the rest)

### SDLC-E0007

- **Means:** backlog file missing at `backlog.path`.
- **Fix:** `sdlc init`, or point `backlog.path` at the existing file.
  (**Who:** person)

### SDLC-E0008

- **Means:** backlog unreadable.
- **Cause:** invalid JSON, or a story missing `id`, `title` or `status`, or
  with an unknown status. Statuses: `todo`, `ready`, `in_progress`,
  `awaiting_human`, `blocked`, `done`, `dropped`. `maturity`: `poc`, `mvp`,
  `production`. A commit gate can refuse with this; no approval answers it.
- **Fix:** correct the story the message names. (**Who:** person)

### SDLC-E0009

- **Means:** no story has the given id (compared exactly, case included).
- **Cause:** wrong id. `sdlc trace <ID>` also prints it for a story in the
  backlog not yet started.
- **Fix:** `sdlc story list`. (**Who:** agent)

### SDLC-E0010

- **Means:** no story to start. A bare `sdlc start` / `/sdlc:next` takes only
  `ready` stories; `todo` is passed over.
- **Cause:** every story done; remaining ones blocked or waiting on an
  unfinished story; all under way; only `todo` left (message names up to five).
  Naming a `done`, `blocked`, `dropped` or waiting story gives the same code.
- **Fix:** `sdlc story list` from the main checkout. All ready ones under way:
  `/sdlc:next <ID>`. Only `todo`: a person marks one `ready`, or
  `sdlc start <ID>`. Blocked: finish its dependency or correct the backlog.
  Everything done: write the next story. (**Who:** person edits the backlog)

### SDLC-E0011

- **Means:** a command acting on the active story ran where none is under way.
- **Cause:** story work happens in its worktree; the main checkout has none.
  `sdlc finding list` wants `--story` instead. The fix line may say
  `sdlc start` / `/sdlc:next`: right only if no story was started.
- **Fix:** `sdlc status` (the `held` line), `cd .sdlc/worktrees/<ID>`, rerun.
  After a hand-over (iteration ended): name the story in its worktree,
  `/sdlc:approve <ID>` or `sdlc approve <ID>`; to lift a freeze after one,
  answer, `/sdlc:next <ID>`, then unfreeze. `sdlc cost add --story <ID>`
  records a cost for a story not under way. (**Who:** agent; answers are the
  person's)
- **`sdlc sandbox`:** refused where this checkout holds no story, or does not
  hold the one being worked (`this checkout does not hold "<ID>"`). Run it from
  the worktree of the story being worked; an agent with no such worktree hands
  back blocked with this refusal. (**Who:** agent)

### SDLC-E0012

- **Means:** a story started in a checkout already working one.
- **Cause:** one story per checkout and per Claude Code session. `sdlc init
  --force` and `sdlc release` also print it while a story runs.
- **Fix:** start the second from the main checkout in a second session:
  `sdlc start <ID>`. Do not `sdlc stop` in a worktree to make room. With
  `git.worktrees` off, finish the story or `sdlc stop`. For `init --force`, run
  between stories. For `release`, `sdlc stop` in each checkout named, then
  release. (**Who:** person starts a second session)

### SDLC-E0013

- **Means:** unknown gate name.
- **Fix:** `sdlc gate --help`; use a listed name. (**Who:** agent)

### SDLC-E0014

- **Means:** `sdlc gate` outcome not `pass`, `fail` or `pending`.
- **Fix:** rerun with one of them. (**Who:** agent)

### SDLC-E0015

- **Means:** story id unusable as a directory name (separator, `..`, unsafe
  character), or `.sdlc/state/active does not name a story` (damaged note).
- **Fix:** rename the story: letters, digits, dots, dashes, underscores. For
  the `active` message, `sdlc stop` clears it; start the story again.
  (**Who:** person edits the backlog)

### SDLC-E0016

- **Means:** unknown document name for `sdlc artifact`.
- **Fix:** `sdlc artifact list`. `sdlc artifact diff` takes only `plan`.
  (**Who:** agent)

### SDLC-E0017

- **Means:** the document to store was empty.
- **Fix:** pipe content, or `--file <path>` with content; check the piping
  command printed something. (**Who:** agent)

### SDLC-E0018

- **Means:** the document could not be read.
- **Cause:** `--file` path missing or unopenable; piping command died midway.
- **Fix:** fix the path or pipe instead. (**Who:** agent)

### SDLC-E0019

- **Means:** document over 1 MiB.
- **Fix:** keep it short; link to the bulk (log, dataset, capture).
  (**Who:** agent)

### SDLC-E0020

- **Means:** a gate recorded `pass` before its documents were stored. Only a
  pass is held to this; a fail is recorded.
- **Fix:** in the worktree, `sdlc artifact write <name> --file <path>` for each
  missing document the message names, then `sdlc gate <gate> pass`.
  (**Who:** agent)

### SDLC-E0021

- **Means:** a git command `sdlc` ran did not finish; the message quotes it.
- **Fix:** check git is installed and the directory is a readable repository;
  `sdlc doctor`. If the reason says a gate failure or block was not recorded
  because the story could not be handed over, rerun the same command once git
  works (counted once). (**Who:** person fixes git)

### SDLC-E0022

- **Means:** `sdlc freeze` on frozen tests.
- **Cause:** a freeze exists; refreeze over it would accept anything.
- **Fix:** usually nothing. To change tests: a fresh test author corrects, then
  `sdlc refreeze` takes it where its conditions hold ([E0097](#sdlc-e0097)).
  Otherwise a person lifts the freeze: `/sdlc:unfreeze` or
  `sdlc unfreeze --reason "<why>"`, then the test author freezes again. With
  `freeze.allow_new_test_files`, `sdlc freeze` adds test files written since
  and refuses with this code only when there are none. Without it, a new file
  joins only via an accepted refreeze or after an unfreeze. A test reviewer
  must first approve the tests with the new files: until then
  [E0029](#sdlc-e0029) or [E0030](#sdlc-e0030). (**Who:** person unfreezes)

### SDLC-E0023

- **Means:** a command needed frozen tests and they are not frozen.
  `sdlc unfreeze` prints it when no freeze exists.
- **Fix:** with tests written and failing, `sdlc freeze` in the worktree.
  (**Who:** agent, Gate 3)

### SDLC-E0024

- **Means:** `sdlc freeze` found no test files.
- **Cause:** tests not written, or `paths.tests` does not describe them.
- **Fix:** test author writes them; or a person widens `paths.tests` on trunk.
  The agent cannot edit config: it names the missing directory or name and
  stops. (**Who:** test author; person for config)

### SDLC-E0025

- **Means:** a frozen test is not as frozen; message names each changed or
  missing file. Checked at the test, plan, implementation, verification and
  commit gates, and at landing.
- **Cause:** edit after the freeze. Variants:
  - `sdlc freeze` prints it: the freeze record went missing without an
    unfreeze; refreezing would accept the tests as they are;
  - at landing: a test only trunk changed is accepted; files named were changed
    by the story, or by both. A file both changed is accepted where it is
    byte for byte the clean `git merge-file` merge of the frozen copy and
    trunk's (no merge driver or attribute shapes it); hand-resolved conflicts
    or line-ending conversion are refused, each file with its cause;
  - the reason says the record has no list of the story's own commits, or names
    a commit of the story's that trunk holds: sdlc cannot tell trunk's test
    files from the story's (story began on an older sdlc, or trunk took a
    commit the story made).
- **Fix:** a test author's correction for a finding goes through the test
  reviewer and `sdlc refreeze`; the code clears once it does. Anything else is
  the person's: the session hands the story over and stops. The person either
  restores each file, or lifts the freeze (`/sdlc:unfreeze`,
  `sdlc unfreeze --reason "<why>"`), after which the test author freezes again.
  Where the story waits on the person, one act:
  `sdlc approve <ID> --unfreeze --reason "<why>"`. After a hand-over the person
  answers (`/sdlc:approve <ID>`), then `/sdlc:next <ID>`; `sdlc unfreeze` needs
  the story running ([E0011](#sdlc-e0011) otherwise). At landing: put changed
  files back on the branch and `sdlc stop` again, or reopen: answer, record
  `sdlc gate code_review fail --story <ID> --note "<why>"`, `/sdlc:next <ID>`,
  unfreeze. For the commit-list cause: check each file is trunk's and to stay,
  unfreeze once, freeze again. (**Who:** person)

### SDLC-E0026

- **Means:** a command needing `--reason` had none.
- **Cause:** `sdlc unfreeze` (name the criterion the test got wrong),
  `sdlc release` (why it moves), `sdlc staffing amend` / `assign` (reason blank
  or over 1,000 characters).
- **Fix:** rerun with one line `--reason "<why>"`. `unfreeze`, `release`,
  `assign` are the person's; project manager reruns `amend`.
  (**Who:** per command)

### SDLC-E0027

- **Means:** a review recorded for a role the gate does not take now.
  `sdlc finding list` / `close` and `sdlc artifact diff plan --since <role>`
  print it for a name the gate has no reviewer of. Nothing recorded; `finding
  list` takes the lower-case name as recorded.
- **Cause:** one of six:
  - the gate does not expect that role;
  - the agent is off (`team.agents.<agent>.enabled`);
  - staffing left it out of this story;
  - name past `team.agents.<agent>.instances` (second reviewer is `security-2`);
  - arbiter not due: `<role>-arbiter` reviews only after the reviewer blocked
    `loop.max_review_rounds` (or the agent's `max_rounds`) times; an advisory
    or turned-off agent has none;
  - the gate has gone to the arbiter (a fresh agent of the reviewer's kind
    records as `<role>-arbiter`); the reviewer returns only when a person
    answers a hand-over both raised at that gate.
- **Fix:** `sdlc review list --gate <gate>`; record under a listed role. Off:
  a person re-enables it on trunk. Left out: project manager runs
  `sdlc staffing amend <agent> --needed --model <model> --effort <effort>
  --reason "<why>"`. Past instances: use a name within, or raise the number.
  (**Who:** agent; person edits config)

### SDLC-E0028

- **Means:** unknown verdict for `sdlc review add`.
- **Fix:** `approve` (gate may pass), `block` (stops), `note` (finding without
  blocking). (**Who:** reviewer)

### SDLC-E0029

- **Means:** a gate cannot pass: a review is missing, or stale because the plan
  or code changed since.
- **Cause:** reviewer not yet run; work changed after review. From `sdlc
  freeze`: the test reviewer has not reviewed or approved the test files as
  they are. At landing: the branch is not the change reviewers saw (commit
  after the commit gate, hand rebase that changed what the commits do; a commit
  changing only root `CODEMAP.md` never causes it).
- **Fix:** `sdlc review list` names who is outstanding and, per stale review,
  the changed files or plan sections. The session delegates to them (or
  `test-reviewer-arbiter` where named) and reruns. A rebase that leaves the
  story's change line for line the same keeps the reviews; so does an edit to
  PLAN.md's `## Where each finding landed` alone. After a hand edit, `/sdlc:next
  <ID>`. At landing the fix line says which: reviews can be recorded again (the
  session has the verifier and code reviewers look, then `sdlc stop`), or it is
  the person's (trunk lost the reviewed base, or already holds the story in an
  unreviewed form): the person reads branch against trunk, replays only the
  story's commits onto trunk in the worktree and `sdlc stop`, or reopens the
  story. (**Who:** agent; person where the fix says)

### SDLC-E0030

- **Means:** a gate is blocked by a reviewer's latest `block`.
- **Cause:** the review policy. Recording the gate failed starts rework but
  does not clear the block.
- **Fix:** the session fixes the findings and the same reviewer reviews again;
  only its approval clears it. After `loop.max_review_rounds` (or the agent's
  `max_rounds`) blocks the gate goes to `<role>-arbiter`: the fix line names
  it; delegate to a fresh agent of that kind. If the arbiter blocks to its limit
  the loop hands the story to a person. From `sdlc freeze`: the test author
  corrects tests and test plan, the reviewer looks again. (**Who:** agent)

### SDLC-E0031

- **Means:** a gate recorded before the gates preceding it.
- **Fix:** `sdlc status`; record the earlier gate first. No skip flag; a failed
  earlier gate passes once it really does. (**Who:** agent)

### SDLC-E0032

- **Means:** commit gate recorded with uncommitted changes in the worktree.
- **Cause:** also at landing: uncommitted changes would be in place when
  commands run. `.sdlc/.gitignore` uncommitted: `sdlc start` wrote it; commit it
  with the story.
- **Fix:** commit the work; stash non-story files by path:
  `git stash push -- <path>`. A whole-tree stash is refused during a story. At
  landing: commit (reviewers look again) or stash by path, `sdlc stop` again.
  (**Who:** agent)

### SDLC-E0033

- **Means:** `sdlc start` on a story whose gates all passed.
- **Cause:** it waits to land, or it is done. `sdlc stop` also prints it when
  the latest answer to the story was a rejection.
- **Fix:** waiting: `sdlc stop` in its worktree. Done, needs to return:
  `sdlc gate code_review fail --story <ID> --note "<why>"` (reopens with
  reason). After a rejection reopen the same way, then `/sdlc:next <ID>`.
  (**Who:** agent)

### SDLC-E0034

- **Means:** a flag or argument unusable, or the command line unreadable;
  nothing recorded.
- **Cause by command:** `cost add --usd` empty, negative, non-numeric (empty
  usually a shell substitution printing nothing); `log --since` not a commit,
  or with `--all`; `ack` missing `--through` or commit not on this branch;
  `escalate` blank or missing type or `--message`; `approve --reject` with no
  reason; `trace` no id and no `--all`, several ids, or id with `--all`;
  `review add --important` / `--nits` negative, over 1,000,000 or non-numeric;
  `review add --finding` unreadable: no importance, empty text, absolute path or
  one leaving the repository, `pre-existing` mark misspelt (`Pre-existing`,
  `pre_existing`, Unicode dash, minus, combining accent, punctuation after it
  other than a colon) or given twice (reword text that merely starts with
  `pre-existing`); `sandbox` no `--agent`, an agent name that could not be a
  story id or is a Windows device name (`con`, `prn`, `aux`, `nul`, `com1` to
  `com9`, `lpt1` to `lpt9`, any case, with or without an extension), `--at`
  neither `base` nor `now`, or `--at base` for a story whose record names no
  base; any command: unknown command or flag, wrong argument count.
- **Fix:** `sdlc <command> --help`. `unknown flag: --important` means an `sdlc`
  older than the plugin: update (`sdlc version`). An `sdlc` older than the
  `pre-existing` mark does not refuse it: it records the mark in the text (or
  with a colon, as the path) and the path is lost. (**Who:** agent)

### SDLC-E0035

- **Means:** approval for a story not waiting for one; or `sdlc approve <ID>
  --ran` for a story owing no run. Nothing recorded.
- **Cause:** for `--ran`, one of: the story has not landed (a run is recorded
  once the backlog marks it `done`, or a gate put it back in progress after the
  commit gate passed and no checkout holds it); Gate 2 recorded no run as
  needed (analysed `not-needed`, or before `--real-run` existed, so `sdlc
  status` never listed it under `owed runs`); the run is already recorded
  (the message quotes it; write later findings as a new story).
- **Fix:** nothing to answer. `sdlc status` shows who waits. For a landed
  story owing a run: `sdlc approve <ID> --ran "<what you ran and what it
  showed>"`. (**Who:** person for `approve`)

### SDLC-E0036

- **Means:** the story was handed to a person with a question, unanswered.
  `sdlc stop` prints it too while a question waits and lands nothing.
- **Fix:** read the question (`sdlc status`, `waiting` line). In the worktree:
  `/sdlc:approve <ID>` or `sdlc approve <ID>`; to send back
  `sdlc approve <ID> --reject "<why>"`. Then `/sdlc:next <ID>`; at landing,
  `sdlc stop` again. (**Who:** person; the agent stops)

### SDLC-E0037

- **Means:** the story is held for a person's approval of the work as it stands.
- **Cause:** one of three:
  - risk tier in `human_gates.pre_commit_pause_tiers` (default `high`; no
    `risk_tier` is `low`);
  - a path the change touches matches `human_gates.pre_commit_pause_paths` (the
    reason names file and glob; main checkout's lists count, the story's copy
    cannot remove the pause);
  - something unreadable (settings or change) pauses, never read as no pause;
    `sdlc doctor` names the file. An unreadable backlog is [E0008](#sdlc-e0008).
  A change after approval needs approving again. A story passing the commit gate
  with no pause gets a `landed_without_pause` event (`sdlc log`: `no pause`).
- **Fix:** person reads the changes in the worktree, then `/sdlc:approve <ID>`
  or `sdlc approve <ID>`; then `/sdlc:next <ID>` and the session commits what
  was approved. The agent does not answer: `sdlc escalate pre_commit_approval
  --message 'ready for a person to approve before it is committed'` and stop.
  Work sent back stays back until it changes. A rebase leaving the change line
  for line the one approved keeps the approval. At landing: the work changed
  after approval (hand rebase, reviews recorded again after the commit gate, or
  the tier or path came to wait after the commit): approve in the worktree, then
  `sdlc stop`; a landing that only put it onto newer trunk with the same change
  keeps approval.
  - Refusal "has not been approved ... as its commits now stand" (or at commit
    gate "would no longer be held to its commits"): a commit was amended,
    reworded, squashed, reordered, rebased or added after the commit gate. Read
    with `git --no-replace-objects log --no-mailmap --format=fuller
    <trunk>..story/<ID>`, approve, `sdlc stop`. The answer must come from the
    `sdlc` version that refused. If changed by mistake and git still has the
    commit, `git reset --hard <commit>` (drops commits above it and uncommitted
    changes). With no session running, record `sdlc gate commit fail --story
    <ID> --note "<why>"`, then `/sdlc:next <ID>`.
  - Approval covers the files shown. It does not cover: the first message and
    author of a commit; commits added above the answered one before the commit
    gate passes again; later commits changing only root `CODEMAP.md`; a story
    without a worktree (`git.worktrees` false); a story whose commit gate
    printed `no range recorded`; a tier or path waiting only in trunk's
    committed settings; a commit gate by an older `sdlc`.
  (**Who:** person)

### SDLC-E0038

- **Means:** new story started while the checkout is off trunk. Checked only
  with `git.worktrees` false.
- **Fix:** `git switch <trunk>`, `sdlc start`. If the name is wrong, fix
  `git.trunk_branch`. A story under way is not held to this. (**Who:** person)

### SDLC-E0039

- **Means:** new story started with uncommitted work belonging to no story.
  Checked only with `git.worktrees` false; `.sdlc/` and the backlog do not
  count.
- **Fix:** commit, stash (`git stash --include-untracked`) or discard, then
  start. After `sdlc init`, commit the contract section added to `CLAUDE.md` /
  `AGENTS.md`. If `sdlc start` first said it passed over a story whose checkout
  is gone, discard nothing ([E0051](#sdlc-e0051)). Do not `git clean -x`: with
  `-f` twice it removes ignored worktrees under `.sdlc/worktrees/`, work
  included. (**Who:** person)

### SDLC-E0040

- **Means:** trunk is behind `origin` (checked with `git.remote` on).
- **Fix:** on trunk `git pull --rebase`; from another branch
  `git fetch origin <trunk>:<trunk>`; then start. An unreachable origin is
  not this; start proceeds. (**Who:** person)

### SDLC-E0041

- **Means:** `commands.smoke` failed on trunk before the story changed
  anything; refusal carries the end of its output.
- **Cause:** broken trunk, or the new worktree lacks what trunk does not commit
  (dependencies, `node_modules`, virtualenv, generated files).
- **Fix:** fix or revert trunk; or make the smoke command install what it
  needs (`"smoke": "npm ci && npm run build --silent"`) and commit it to trunk,
  since the new worktree reads trunk's `.sdlc/config.json`. Empty
  `commands.smoke` turns the check off. A failed check removes its worktree and
  branch; if it could not, see [E0053](#sdlc-e0053). (**Who:** person)

### SDLC-E0042

- **Means:** Retired. Refused a change over a size limit; the limit is gone.
  Never reassigned.

### SDLC-E0043

- **Means:** test files exist that the freeze does not cover; message names
  them. Gates that check the freeze refuse while one stands.
- **Cause:** also trunk's own test files named: the story changed or removed
  one; or the reason says the record has no list of the story's commits or names
  a commit of the story's that trunk holds (as [E0025](#sdlc-e0025)). A test
  only trunk changed is not held against the story.
- **Fix:** in the worktree, one of: remove the files; the test author adds them
  as a correction and `sdlc refreeze` takes them once they fail at the commit
  the story was cut from (whatever `freeze.allow_new_test_files` says); a person
  lifts the freeze (`/sdlc:unfreeze`, `sdlc unfreeze --reason "<why>"`; after a
  hand-over answer and `/sdlc:next <ID>` first) and tests are frozen again; or
  `sdlc freeze` again with `freeze.allow_new_test_files` (the test reviewer
  approves first, else [E0029](#sdlc-e0029) / [E0030](#sdlc-e0030)). Trunk's
  files changed by the story: `git checkout <trunk> -- <path>`, commit. Where
  the freeze must lift, one act: `sdlc approve <ID> --unfreeze --reason "<why>"`;
  an unfreeze does not clear a test file the story renamed or removed: restore
  it from trunk. At landing: take files off the branch and `sdlc stop`, or
  reopen as [E0025](#sdlc-e0025). (**Who:** person for unfreeze)

### SDLC-E0044

- **Means:** Gate 1 cannot pass: no acceptance criteria.
- **Cause:** none written; an empty `text` does not count.
- **Fix:** a person writes `acceptance_criteria` in the backlog, each an
  observable behaviour. Where unclear, the session records the gate failed and
  hands the question over. (**Who:** person)

### SDLC-E0045

- **Means:** valid JSON, but settings `sdlc` cannot use; the message names all.
- **Cause:** `version` above this sdlc (update sdlc, leave number) or `0` or
  less (set `1` or omit); `backlog.path` leaving the repository (relative,
  no `..`); negative limit, threshold or budget (`0` turns off);
  `budget.gate_hours` entry not a gate name spelled exactly with hours of 0 or
  more; a bad entry in a list of paths (`sdlc doctor` says what it takes);
  `human_gates.pre_commit_pause_paths` entry empty, starting `/`, with `\` or
  `..` (use forward slashes from the root, e.g. `internal/hook/**`). At
  landing: trunk is not a branch here (recreate it or set `git.trunk_branch`);
  the settings trunk commits cannot be read (commit a readable
  `.sdlc/config.json` to trunk).
- **Fix:** change each setting on trunk; `sdlc doctor`; at landing `sdlc stop`
  again in the worktree. (**Who:** person)

### SDLC-E0046

- **Means:** `HEAD has moved since the story started`: a commit before the
  commit gate.
- **Fix:** the session records the gate failed and hands over. The person
  decides whether the commits stay (a fix, or a rebase onto trunk, usually
  does), answers `/sdlc:approve <ID>` or `sdlc approve <ID>` in the worktree,
  and types `/sdlc:next <ID>`; the story resumes from the branch as it is. If
  the person moved the branch and nothing was handed over: `sdlc stop`, then
  `sdlc start <ID>`. The story's own commit after code review passes is not a
  move; a HEAD brought forward onto trunk in the story's worktree with no commit
  of its own becomes the base at the next gate. (**Who:** person)

### SDLC-E0047

- **Means:** `sdlc log` cannot find where the person read up to; the
  acknowledged commit is unknown to git (history rewritten, or clone lacks it).
- **Fix:** a person acknowledges a commit git has: `/sdlc:ack` or
  `sdlc ack --through <commit>`. Meanwhile `sdlc log --since <commit>` or
  `sdlc log --all`; removing `.sdlc/state/acknowledged` also restarts the log.
  (**Who:** person)

### SDLC-E0048

- **Means:** a story-changing command ran in a Claude Code session other than
  the one working it. Nothing changed. Guards accidents only.
- **Fix:** a person types `/sdlc:next` in the session that should hold it (the
  other is then refused), or answers via `/sdlc:approve`, `/sdlc:unfreeze`, or
  `sdlc approve` / `unfreeze` / `stop` in their own terminal. Agent: stop, tell
  the person the story is worked in another session; do not run `sdlc start`.
  (**Who:** person)

### SDLC-E0049

- **Means:** the commit gate's `--note` names a commit not among those the gate
  records. Nothing recorded.
- **Fix:** rerun with the hash corrected or dropped:
  `sdlc gate commit pass --note "..."` (gate records commits itself).
  (**Who:** agent)

### SDLC-E0050

- **Means:** story named in a checkout that does not hold it; the `why` names
  the holder. Nothing changed.
- **Cause:** a story is held by the checkout that started it (its worktree).
  Also: this session holds another story elsewhere (one session, one story:
  open a new session); this checkout names a story another holds (stale note:
  `sdlc stop` here); several checkouts name it and none holds it (keep the
  one whose session is recognised, `sdlc stop` in each other).
- **Fix:** run the command in the named checkout (`cd .sdlc/worktrees/<ID>`;
  slash commands in a session opened there; `/sdlc:next <ID>` works anywhere).
  To move it here, a person: `/sdlc:release <ID> --reason "<why>"` or
  `sdlc release <ID> --reason "<why>"`, then `sdlc start <ID>` here; release
  leaves behind what the other checkout has not committed. Agent: stop, tell
  the person which checkout holds it, run neither `start` nor `release`.
  (**Who:** person)
- **In a sandbox:** `this directory is a sandbox of "<ID>", not a checkout; it
  holds no story`. Every command that reads or changes the loop's state
  (`status` and `doctor` included; `version` excepted) is refused inside an
  agent's sandbox (`.git/sdlc/sandboxes/<ID>/<agent>`), before any reading:
  the sandbox holds a copy of the project and none of its state. Fix: run it
  from the checkout the `fix` names (`cd -- <checkout>`: the claim's checkout,
  else the story's worktree, else the main checkout); where none is named, from
  the checkout `sdlc status` there says holds the story. (**Who:** agent)

### SDLC-E0051

- **Means:** the checkout holding the story is gone (directory missing, not a
  checkout of this repository). No checkout can start or record anything for it
  until released.
- **Cause:** a deleted worktree; a checkout moved or copied while stopped (same
  state: uncommitted work found there is the story's, keep it). A story whose
  tests were frozen, started in a fresh checkout, treats every test file as
  frozen until unfrozen and refrozen there.
- **Fix:** `/sdlc:release <ID> --reason "<why>"` or `sdlc release <ID> --reason
  "<why>"` (any checkout), then the refused command (`/sdlc:next <ID>`, or the
  answer). Agent stops and tells the person. (**Who:** person)

### SDLC-E0052

- **Means:** no main checkout for the backlog; the message says which check.
- **Cause:** bare repository; linked worktree of a `git init --separate-git-dir`
  repository; a submodule's worktree. Every backlog-reading command refuses;
  `sdlc stop` still works.
- **Fix:** work in a clone made without `--bare`, or the main checkout of a
  separate-git-dir repository. (**Who:** person)

### SDLC-E0053

- **Means:** `sdlc start` could not make the worktree; nothing started, what it
  made was removed. First line names the cause.
- **Cause and fix:**
  - trunk has no committed `.sdlc/config.json` (usual first run): commit what
    init wrote, the fix line names the files, e.g. `git add .sdlc
    user_stories.json CLAUDE.md REVIEW.md` (or `AGENTS.md`), `git commit`;
  - the committed config is unreadable: correct and commit to trunk;
  - trunk is not a branch with a commit: create `git.trunk_branch` with a
    commit, or set it;
  - `story/<ID>` not a valid branch name (`A..B`, ending `.lock`): rename the
    story;
  - `.sdlc/worktrees` or the story's directory is a file or link: move it;
  - `.sdlc/worktrees/.gitignore` does not hide worktrees: contain `*`, nothing
    starting `!`, or remove the file;
  - story directory already has files: move them; `start` never overwrites;
  - backlog changed during creation: rerun;
  - branch or worktree already exists: remove the leftover, below.
  `git.worktrees` false gets past every cause (one story at a time).
- **Leftover:** check first: `git log --oneline <trunk>..story/<ID>` on trunk.
  If commits, `git merge --ff-only story/<ID>` (if it cannot fast-forward,
  `git rebase <trunk>` in the worktree, test, merge again), or keep them under
  another name: `git branch -m story/<ID> <new name>`. If none or on trunk:
  `git worktree remove .sdlc/worktrees/<ID>` and `git branch -d story/<ID>`;
  both refuse rather than lose work, read before `--force` or `git branch -D`.
  A worktree on no branch: `git -C .sdlc/worktrees/<ID> log --oneline
  <trunk>..HEAD`; keep commits on a branch first. On Windows a program with a
  file open may block removal: close it, remove as above, then follow the fix.
  (**Who:** person; agent stops and tells the person)

### SDLC-E0054

- **Means:** `sdlc stop` could not put the story onto trunk as now. Nothing
  landed; trunk unchanged; story waits in its worktree. (Commits that do not
  apply: [E0075](#sdlc-e0075).)
- **Cause:** one of:
  - trunk rewritten or went back: a plain rebase would carry commits not the
    story's;
  - the story's branch holds a merge commit;
  - trunk moved while the landing ran.
- **Fix:** first two, the person's: rebase `story/<ID>` onto trunk in the
  worktree (`.sdlc/worktrees/<ID>`), using the replay of only the story's own
  commits the fix line gives, then `sdlc stop` there, which runs the configured
  commands on the result; agent runs `sdlc escalate` and stops. Third: rerun
  `sdlc stop`; agent does so up to three times, and where the third is refused
  too, escalates. (**Who:** person; agent for reruns)

### SDLC-E0055

- **Means:** a landing check failed. Nothing landed; trunk unchanged.
- **Cause and fix:**
  - **a configured command failed** (message: command, how it ended, last
    output; for `coverage` and `mutation` the last number printed must reach
    the threshold): run the same command on trunk as it is in a checkout with
    trunk checked out and nothing uncommitted (usually the main checkout). It
    fails there: trunk's own, a person puts trunk right and `sdlc stop`
    lands the story as is. It passes there: the story is at fault; record
    `sdlc gate implementation fail --story <ID> --note "<why>"` in
    `.sdlc/worktrees/<ID>`, rework through the gates, `sdlc stop`. If a line
    above said a command "passed on tree ... at an earlier stop" and the failed
    command reads what that one leaves, rerun `sdlc stop` first: the failure
    cleared the kept results;
  - **a command could not be run** (never started, shell 126 or 127, or ended by
    a signal not from sdlc): not the story's fault, not sent back. A person
    installs the program or corrects the command on trunk, then `sdlc stop`;
  - **any other check** is the person's; fix, then `sdlc stop` in the worktree:
    commits cannot go onto trunk and git names no file: set `user.name` and
    `user.email`; worktree mid rebase, merge, cherry-pick, revert or bisect, or
    on no branch: finish or abort it (remove a named lock file if no git command
    runs); worktree could not be put back: `git rebase --abort`, `git status`,
    and if not at the commit the message gives, `git reset --hard <commit>`;
    worktree on another branch: keep what it holds, `git switch story/<ID>`;
    `story/<ID>` gone: if the worktree holds the work, `git branch story/<ID>`
    there and switch, else reopen; a command moved a branch or changed a
    tracked file: make it only check (formatters belong in `fmt`, not
    `fmt_check`); commits change `.sdlc/` or the backlog: take them out, make
    them on trunk; commits change the review policy: revert on the branch,
    change policy on trunk between stories; commits change root `CODEMAP.md`
    into a non-plain file: take that out; trunk holds the story's commits with a
    merge among them: the person decides what trunk holds; story "changed while
    this stop waited its turn": nothing to fix, `sdlc status`; worktree "is
    gone" and story not landed: `sdlc status`, `sdlc doctor` in the project,
    remove nothing.
  - **merge or diff drivers whose names hold `=`, `{sdlc-private}` or a byte
    that is not UTF-8:** a rule of sdlc's own, refused on every system. In the
    worktree find the file with `git config --show-origin --list` (may be
    `~/.gitconfig`), rename the driver (the message shows a bad byte as `\xff`;
    search the name before it; Latin-1 names are caught: save as UTF-8) or
    remove it, `sdlc stop`. Leave the `merge=`/`diff=` line in
    `.gitattributes` until it lands (a tracked edit would be unreviewed). A diff
    driver is refused by every stop; a merge driver only when the stop must move
    the story onto newer trunk. Agent: `sdlc escalate`, stop.
  To reopen instead of fixing in place: answer the hand-over, `sdlc gate
  implementation fail --story <ID> --note "<why>"` in the worktree,
  `/sdlc:next <ID>`. A person who runs `sdlc stop` runs the story's code and the
  repository's git settings with their privileges: read the changes first.
  (**Who:** person unless a row says the session)

### SDLC-E0056

- **Means:** a checkout with trunk checked out (usually the main checkout)
  holds something the landing would write over. Nothing landed or written.
- **Cause:** uncommitted changes or untracked files where the story's commits
  write; a merge, cherry-pick, revert, rebase or bisect left part-way; a
  locked index.
- **Fix:** in the named checkout stash or commit (a commit moves trunk; the next
  stop puts the story onto it), finish or abort the operation, remove the lock
  file if no git command runs; then `sdlc stop` in the worktree. Their changes:
  `sdlc escalate`, stop. (**Who:** person)

### SDLC-E0057

- **Means:** Retired. Printed by the removed `sdlc parallel` (unknown story
  id). Never reassigned.

### SDLC-E0058

- **Means:** Retired. Printed by the removed `sdlc parallel` (story could not
  start). Never reassigned.

### SDLC-E0059

- **Means:** Retired. Printed by the removed `sdlc parallel` (story worked by
  another checkout). Never reassigned.

### SDLC-E0060

- **Means:** Retired. Printed by the removed `sdlc parallel` (id named twice).
  Never reassigned.

### SDLC-E0061

- **Means:** Retired. Printed by the removed `sdlc parallel` (run inside a
  Claude Code session). Never reassigned.

### SDLC-E0062

- **Means:** Retired. Printed by the removed `sdlc parallel` (`git.worktrees`
  off). Never reassigned.

### SDLC-E0063

- **Means:** Retired. Printed by the removed `sdlc parallel` (bad `--max`).
  Never reassigned.

### SDLC-E0064

- **Means:** Retired. Printed by the removed `sdlc parallel` (story waiting for
  a person). Never reassigned.

### SDLC-E0065

- **Means:** Retired. Printed by the removed `sdlc parallel` (all gates
  passed). Never reassigned.

### SDLC-E0066

- **Means:** Retired. Printed by the removed `sdlc parallel` (tool list wider
  than the built-in one). Never reassigned.

### SDLC-E0067

- **Means:** a staffing command ran with the project manager turned off
  (`team.agents.project-manager.enabled` false). Nothing changed.
- **Cause:** no staffing exists; every enabled agent takes part in every story.
- **Fix:** nothing; to use staffing a person deletes that setting or sets it
  `true` on trunk. (**Who:** person)

### SDLC-E0068

- **Means:** the story has no staffing recorded and a command needed one;
  Gate 2 does not pass without it.
- **Fix:** delegate to `sdlc:project-manager`, which records it with
  `sdlc staffing set`. Until then every enabled agent is needed.
  (**Who:** agent)

### SDLC-E0069

- **Means:** an incomplete staffing was recorded, or one for a story that
  has one. Nothing recorded.
- **Cause:** a staffing names every enabled agent and instance once, needed or
  not with a reason, and a model, effort and reason for each needed one.
- **Fix:** project manager records the whole staffing again; an existing one
  changes one agent at a time: `sdlc staffing amend <agent> --model <model>
  --effort <effort> --reason "<why>"`. (**Who:** project manager)

### SDLC-E0070

- **Means:** a staffing left out an agent that is never left out.
- **Cause:** the agents doing a gate's work, the verifier, the code reviewer,
  and security on a security-sensitive story (security also stays until the
  analysis says the story is not).
- **Fix:** keep the agent; ask for a lower model or effort. (**Who:** project
  manager)

### SDLC-E0071

- **Means:** staffing asked for a model or effort outside `team.models` /
  `team.efforts`, or below the agent's `lowest` in `team.agents`. Names compare
  exactly; the message lists what is allowed.
- **Fix:** ask for a listed one; a person changes the lists in `team` on trunk
  to allow others. (**Who:** project manager; person for config)

### SDLC-E0072

- **Means:** a staffing would change something a person assigned. Nothing
  recorded.
- **Fix:** leave that agent out of the change. Only a person changes it:
  `/sdlc:assign` or `sdlc staffing assign`. (**Who:** person)

### SDLC-E0073

- **Means:** a staffing would leave out a reviewer whose latest review is a
  `block`, at a gate not passed.
- **Fix:** take its findings through rework and have it review again (the
  arbiter if the gate has gone to it; the fix line says), amend once its latest
  review is no longer a block. If the block is wrong: `sdlc escalate <type>
  --message ...`; the person answers the reviewer or records the gate failed.
  (**Who:** agent; person for a wrong block)

### SDLC-E0074

- **Means:** `sdlc staffing assign` ran inside a Claude Code session; nothing
  recorded.
- **Fix:** a person types `/sdlc:assign`, or runs `sdlc staffing assign` in
  their own terminal. Agent stops and says what it would have asked for.
  (**Who:** person)

### SDLC-E0075

- **Means:** `sdlc stop` could not land: trunk moved and the story's commits
  conflict in the files named. Nothing landed. The stop put the branch back as
  it was.
- **Fix:** person, in own terminal: `cd .sdlc/worktrees/<ID>`, `git rebase
  <trunk>`, resolve each file, `git add`, continue until done; then, if the
  session handed over, `sdlc approve <ID>` (after resolving, so approval is of
  the work as it is), then `sdlc stop` (runs configured commands). If the
  person ran the stop, no approval. The rebase runs hooks, merge drivers,
  editor and filters from the repository's configuration with the person's
  privileges: read `git config --show-origin --list` and `.gitattributes`
  first. Afterwards a story held by tier or path is approved again
  ([E0037](#sdlc-e0037)), and if the rebase changed what the commits do the
  reviewers look again ([E0029](#sdlc-e0029)). The session does not resolve
  conflicts nor abandon a rebase it finds part-way. (**Who:** person)

### SDLC-E0076

- **Means:** warning, `sdlc stop` still succeeds: the story landed but its
  change to root `CODEMAP.md` did not reach trunk. The kept sections are under
  `.git/sdlc/codemap/` in the project; until resolved every `sdlc` command
  begins with a line naming the story.
- **Fix:** a person reads the kept file (no reviewer has), then in the main
  checkout: `/sdlc:remap <ID>` / `sdlc remap <ID>` (make the change once what
  was in the way is put right); `--replace` (put kept sections over trunk's
  under the same headings); `--drop` (discard, commit nothing). Choose by the
  message:
  - a section no longer what the bookkeeper read: `--replace`, or edit by hand
    and `--drop`;
  - trunk holds every kept section: `--drop` loses nothing;
  - trunk holds one section of several: `--drop` would throw the others away;
  - a section of trunk's map cannot be delimited: `--replace` refused too; edit
    by hand, commit, `--drop`;
  - uncommitted `CODEMAP.md` changes, no committer, or a non-plain file in its
    place: put right, run plain form (`--replace` does not help; `--drop`
    discards the change);
  - kept file no longer a set of sections: put right and run plain form, or
    `--drop`.
  The agent reports what the stop printed; it does not stop again or hand
  over: the story is done. (**Who:** person)

### SDLC-E0077

- **Means:** `sdlc remap` for a story with nothing to repair (not landed, no
  change kept, or already on trunk).
- **Fix:** nothing. `sdlc status` lists each landed story whose change waits
  and the command for it. If a kept file is left from a commit already made,
  `--drop` removes it, committing nothing. (**Who:** person)

### SDLC-E0078

- **Means:** the story's sections for `CODEMAP.md` refused; nothing stored,
  earlier storage stays. The message names the section and fault.
- **Cause:** each section must be: a line exactly `<!-- sdlc:add -->` or
  `<!-- sdlc:replace -->`; a heading `##` + space + text; at least one line
  under it with no heading at that level or above, no open fenced block, no open
  comment, no conflict marker; no heading twice. CRLF is refused (PowerShell
  here-strings add it). A story with no worktree is refused regardless.
  `sdlc remap` prints it when the kept file changed after storage (`--replace`
  refused alike).
- **Fix:** bookkeeper resends the whole set on stdin from a Bash heredoc with a
  quoted delimiter; storing again replaces. For `remap`: put the file right and
  rerun, or `--drop`. (**Who:** bookkeeper)

### SDLC-E0079

- **Means:** a person-only command ran in a process Claude Code started;
  nothing read or changed. The `why` names the environment variable that gave
  it away (agent's shell and children; a `!` line in a session started from a
  terminal; a terminal app or `tmux` server Claude Code opened).
  `SDLC_ENFORCE=0` does not disable it.
- **Fix:** a person types the slash command with the same arguments, or in
  Claude Desktop a `!` line (`!sdlc approve US-001`), or runs it in a terminal
  they opened themselves:

  | Slash command | Own terminal |
  | --- | --- |
  | `/sdlc:approve <ID>` | `sdlc approve <ID>` |
  | `/sdlc:unfreeze` | `sdlc unfreeze --reason "<why>"` |
  | `/sdlc:ack` | `sdlc ack --through <commit>` |
  | `/sdlc:remap <ID>` | `sdlc remap <ID>` (`--replace` / `--drop` as its message says) |
  | `/sdlc:release <ID> --reason "<why>"` | `sdlc release <ID> --reason "<why>"` |
  | `/sdlc:promote <ID> <maturity>` | `sdlc promote <ID> <maturity>` |
  | `/sdlc:assign` | `sdlc staffing assign <agent> --model <model> --reason "<why>"` |

  Own terminal has no `sdlc`: `npx @bbsnly/sdlc install` (slash commands need
  nothing). Window opened yourself still marked: the terminal app was started
  from Claude Code; quit it fully and reopen from the Dock, Finder or Start
  menu, or end the `tmux` server, then confirm `printenv` lacks the named
  variable. A slash command that "did not run" is not this code
  ([hook messages](#hook-messages)). Agent: stop, say what it would have run,
  try no other route. (**Who:** person)

### SDLC-E0080

- **Means:** the story's commits add unresolved conflict markers to a file; the
  commit gate or `sdlc stop` refused; nothing recorded or landed.
- **Cause:** a real conflict, or intended lines (a doc showing a conflict, a
  fixture). Detected: the three markers, seven characters wide, in lines the
  story added to one file; not counted: one a later commit of the story
  removes, or already present. Not detected: other widths, indented markers,
  a missing marker, a wrong resolution without markers.
- **Fix:** person: resolve or remove lines in the worktree, commit (reviewers
  look again), rerun the gate or stop. If intended: list the file in
  `paths.conflict_markers_intended` in `.sdlc/config.json`, in a commit on trunk
  (a `.sdlc/` change cannot ride the story). Then at `sdlc stop` rerun in the
  worktree (it reads trunk's list); at the commit gate `git rebase <trunk>` in
  the worktree first (the gate reads the worktree's copy), and a gate then
  refused because the branch moved is [E0046](#sdlc-e0046). Agent: `sdlc
  escalate`, stop; does not resolve or edit the list. (**Who:** person)

### SDLC-E0081

- **Means:** hook refused a shell command: a path goes through too many
  symbolic links (over 64, or the system limit: about 32 macOS, 40 Linux; a
  link cycle too). Command did not run; the refusal quotes the path.
- **Fix:** name the place directly. Follow links one at a time: `readlink LINK`
  (macOS, Linux), `(Get-Item LINK).Target` (PowerShell); `realpath`
  and one-go resolvers fail on these. If the working directory is named, every
  command is refused there: `cd` to a shorter path. A chain you did not make:
  find who did before writing through it. Agent: ask the person to run it if it
  cannot. (**Who:** person or agent)

### SDLC-E0082

- **Means:** hook refused: the command's paths together go through more than 512
  links. Command did not run.
- **Fix:** split into several commands naming fewer linked paths, or name each
  place directly. A count of links, not a time. (**Who:** agent)

### SDLC-E0083

- **Means:** hook refused: a full path is longer than the system looks up in
  one go (about 1,024 bytes macOS, 4,096 Linux). Command did not run.
- **Fix:** shorten the full path from the disk root by moving or renaming
  directories. Running from a nearer directory does not help. If the working
  directory's path is that long, `cd` to a shorter one. Agent: ask the person to
  run it. (**Who:** person)

### SDLC-E0084

- **Means:** `sdlc artifact diff plan` cannot show what changed since a
  reviewer's last review; the copy it last saw is not there. Anything else could
  hide a change.
- **Fix:** nothing: give that reviewer the whole plan this round (start it
  afresh with the path to PLAN.md); its verdict counts the same. Expect one
  round after an `sdlc` update mid-story. If the `why` says `the file no longer
  holds the bytes its name is the hash of`, the kept copy was altered: find what
  changed it before trusting the round. (**Who:** agent)

### SDLC-E0085

- **Means:** `sdlc freeze` froze nothing, because a command it runs first
  failed: `commands.freeze_check`, or the run of new and changed tests with
  `commands.test_files` (else `commands.test`).
- **Cause and fix:** the message says which.
  - **check failed** (last 40 lines shown): test author corrects the named files
    and refreezes; no person needed. If a program is not found, or the check
    fails whatever the tests hold, a person installs it or changes
    `commands.freeze_check`;
  - **check changed a test file:** files must be the same after; a rewriting
    formatter belongs in the author's own run before the freeze; author reviews
    the change and refreezes; a check that rewrites every run never settles:
    change it (person);
  - **new tests passed:** a test written before its code must fail. Full output
    in `.sdlc/stories/<ID>/freeze-run.log`, last 20 lines after the message.
    Author makes each new test fail for its reason and refreezes. If the command
    runs tests beyond `SDLC_TEST_FILES`, other tests decide: a person corrects
    `commands.test_files`. A passing run is frozen only where a person's unfreeze
    came after the implementation gate was recorded (pass or fail): rows added
    after the code cannot be seen to fail; the test reviewer judges them. Read
    plain `sdlc status` before unfreezing: `implementation` shown `pass`, `fail`,
    or `pending` with a note starting "reopened" means the next freeze would take
    them. `sdlc unfreeze` ([commands](commands.md#sdlc-unfreeze)) names the two
    cases that look taken but are refused here (the safe outcome). Code written
    and freeze lifted before the implementation gate was recorded: no test change
    clears it and no freeze is left to lift; see
    [situations](situations.md);
  - **run could not be started**, or ended 126, 127 or by a signal: not taken
    for failing tests; put program, shell or command right, refreeze;
  - **a test file's name holds a line break** (or another line-splitting
    character): `git mv` rename, refreeze;
  - **no shell:** both commands run under `sh` or `bash`, neither on `PATH`
    (Windows: Git Bash);
  - **temporary directory:** not writable or full (`TMPDIR`; `TMP` / `TEMP` on
    Windows);
  - **a command ran `sdlc freeze` itself**, or `SDLC_FREEZE_FILES` /
    `SDLC_RUN_DIR` was set: remove it / unset it;
  - **story or freeze changed while the commands ran:** `sdlc status`, refreeze
    only if it is the intended story.
- **Who:** test author; person for config, programs, shell.

### SDLC-E0086

- **Means:** a `block` recorded without counting an important finding; nothing
  recorded.
- **Fix:** reviewer rerecords: block with `--important <n>` (n of important
  findings); a review of only nits is `approve --nits <n>` with the nits listed.
  `unknown flag: --important`: [E0034](#sdlc-e0034). (**Who:** reviewer)

### SDLC-E0087

- **Means:** `.sdlc/config.json` still holds a setting the `team` section
  replaced: something under `staffing`, or `reviews.gate7_advisory` `true`.
  Every reading command refuses.
- **Fix:** a person moves each named setting to its key under `team`
  ([configuration](configuration.md#upgrading-from-staffing) has
  the table) and deletes the old one; delete the whole `staffing` section (an
  empty `"staffing": {}` is still refused). Not `sdlc init --force` (overwrites
  settings). Edit on trunk, not in a story's worktree (that only moves the
  refusal to the landing). A long message stops near 2,000 characters
  ("; and 12 more"); fix and rerun for the rest. (**Who:** person)

### SDLC-E0088

- **Means:** the `team` section cannot be used; all problems listed.
- **Cause:** unknown or duplicate agent; `lowest` not in your lists; `retries`
  outside 0 to 20; `instances` outside 1 to 16; `max_rounds` below 1.
- **Fix:** correct each on trunk; `sdlc doctor`. Long messages truncate at
  about 2,000 characters; the rest show once fixed. (**Who:** person)

### SDLC-E0089

- **Means:** a review's findings do not match its counts; nothing recorded.
- **Cause:** at design and code review each counted finding is listed with
  `--finding` so it can be closed later.
- **Fix:** rerecord with `--finding "<important|nit> [path]: <text>"` for each:
  as many important as `--important` says, no more nits than `--nits`; or give
  `--important` and `--nits` the counts the review lists. (**Who:** reviewer)

### SDLC-E0090

- **Means:** a finding closed `--declined` or `--referred` without a reason.
- **Fix:** add `--reason "<why>"` (one line), or fix it and close `--fixed`.
  (**Who:** agent)

### SDLC-E0091

- **Means:** a finding about a file the story changes closed `--referred`.
  Scout rule: fixed in the story, or declined with a reason; `--referred` is for
  something outside the story's files that cannot wait.
- **Fix:** fix and `--fixed`, or `--declined --reason "<why>"`. The verification
  and commit gates ask again: a finding referred earlier is refused there if
  the story has since changed its file; close each named finding one of those
  ways, pass the gate again. (**Who:** agent)

### SDLC-E0092

- **Means:** a gate cannot pass while a review's finding is open (verification:
  design review's; commit: those and the code review's).
- **Fix:** `sdlc status` shows each finding. Fix where due, then:
  `sdlc finding close <gate> <role> <F-n> --fixed`, or `--declined --reason
  "<why>"`, or `--referred --reason "<why>"`. Pass the gate again.
  (**Who:** agent)

### SDLC-E0093

- **Means:** verification or commit gate found fewer findings on the record than
  the reviews listed.
- **Cause:** an older `sdlc` saved the record and dropped findings; the plugin's
  `sdlc` and the one on `PATH` are different releases.
- **Fix:** each reviewer named reruns `sdlc review add` with one `--finding` per
  finding listed (text in `.sdlc/stories/<ID>/reviews/`), then `sdlc finding
  close`. Align the command and plugin releases (`sdlc version`; plugin's is the
  `sdlc` in its bin directory). (**Who:** agent; person aligns versions)

### SDLC-E0094

- **Means:** `sdlc decide` refused; nothing recorded (no decision, no
  `DECISIONS.md` line).
- **Cause:** a part is missing or bad. Each value at most 1,000 bytes, no line
  break, control or invisible character:

  | Flag | Takes |
  | --- | --- |
  | `--question` | what was decided; not blank |
  | `--option` | once per option; 2 to 10, none blank, no duplicates |
  | `--chosen` | exactly one of the `--option` values |
  | `--reason` | why; not blank |
  | `--by` | the agent whose recommendation or ruling applied (e.g. `researcher`, `security-2`, `architect-arbiter`); never a person |

  Also: the story's commit is covered by `sdlc ack`; record on the story under
  way (`sdlc status`) and name the other story in `--question`.
- **Fix:** give the missing part, rerun. (**Who:** agent)

### SDLC-E0095

- **Means:** `sdlc gate implementation pass` recorded no pass. The gate runs the
  configured `fmt_check`, `lint`, `build`, `test`, `coverage`, `mutation` (those
  set, in that order) in the worktree; message line one names `commands.<key>`
  and how it ended.
- **Cause and fix:** output in `.sdlc/stories/<ID>/implementation-run.log` (up
  to 16 MiB; last 20 lines of the failing command follow the message; if the
  output could not go there, the message names the temporary file beside it;
  remove whatever stands at that name before the next run).
  - **counts as a failed gate** (counts toward `loop.max_rework_rounds`; at the
    limit the story is handed to a person): a command exited non-zero; a
    threshold unmet or coverage printed no figure. Implementer fixes in the
    worktree and records the gate again;
  - **records nothing, no rework round used:** no shell, program missing (127),
    not runnable (126) or ended by a signal (person fixes program, shell or
    `commands.<key>`); a command wrote a file of the tree it ran on (the message
    names the path; write to `$SDLC_RUN_DIR` or a git-ignored path; record again);
    the story changed while running (gate recorded, freeze retaken or lifted,
    frozen test changed, branch moved: another session or your own command; record
    again when done); `SDLC_RUN_DIR` already set (gate run from inside a
    configured command: unset it).
  A session meeting the same refusal twice hands over. `SDLC_RUN_DIR` is an empty
  per-run directory in the system temp, removed at the end; coverage reads what
  test wrote there: nothing found means run by hand or the test writes elsewhere.
  A second run while one goes: [E0006](#sdlc-e0006). (**Who:** implementer;
  person for programs and config)

### SDLC-E0096

- **Means:** `sdlc promote` did not raise maturity; nothing moved or written.
  Promote keeps the story's record under `.sdlc/stories/<ID>/<level>/` and
  restarts at Gate 1. A session running it is refused first with
  [E0079](#sdlc-e0079).
- **Cause (the `why` says):** maturity not one of `poc`, `mvp`, `production`;
  story not `done` (if already promoted, the story is `ready` at the new maturity
  and awaits work); this checkout has no record of it; backlog says `done` but
  the record has gates to pass (hand-edited: put status back); maturity not above
  the story's (order poc < mvp < production; nothing lowers it; a story done at
  `production` has none left); the story owes a real run (`sdlc status`
  `owed runs`).
- **Fix:** finish the story, or run promote in the checkout where it was
  worked; name a higher maturity: `/sdlc:promote <ID> <maturity>` or
  `sdlc promote <ID> <maturity>`; for an owed run first `/sdlc:approve <ID> --ran
  "..."` or `sdlc approve <ID> --ran "<what you ran and what it showed>"`, then
  promote (a run the raise makes moot is recorded saying so). (**Who:** person)

### SDLC-E0097

- **Means:** `sdlc refreeze` did not take a correction of frozen tests. Nothing
  written (lock, record, decisions unchanged). Message names each failed
  condition by letter.
- **Cause:**
  - **(a)** a criterion changed since the freeze, or the freeze took no snapshot
    of criteria (older freeze);
  - **(b)** the run of changed and new test files did not fail at the commit the
    story was cut from, by exit status: it passed, or could not run (log
    `refreeze-run.log` under `.sdlc/stories/<ID>/`). "Not run" if an earlier
    condition failed (the run is the slow one); a story with no worktree has no
    commit to run at. One exit status is all it reads: a whole-package runner can
    fail on another test, or on a build error (the log shows which; the test
    reviewer stands for the rest). Status above 128 (signal) counts as could not
    run, as does a log that no longer holds what the run printed (sdlc hashes the
    output as written and reads the log back);
  - **(c)** a frozen test no longer there by name (read with
    `paths.tests.name_pattern`); pattern empty or finds no name in frozen files;
    a frozen file gone or no longer listed;
  - **(d)** a staffed test reviewer has not approved the tests as they are, or
    takes no part (not enabled, or staffing left out every seat; a left-out seat
    is not waited for);
  - **(e)** corrections used up: `freeze.max_corrections` (3 if unset, none
    if 0).
- **Fix:** the fix line says who clears what.
  - names the test author, where only (b), (c) or (d) failed for a reason a
    correction clears (run passed at the cut; a file name cannot be handed to the
    run; frozen test gone by name or frozen file no longer held; reviewer has not
    approved): author corrects, reviewer looks again, rerun `sdlc refreeze`;
  - names a person where no correction clears it: (a) or (e); (b) with no
    commit to run at, no command, could not run, or the run changed the scratch
    tree or its log; (c) with `name_pattern` empty or blind, or a frozen copy git
    cannot read; (d) with the test reviewer taking no part;
  - a person's, or the same refusal twice: `sdlc escalate frozen_test_wrong
    --message "<each test, its criterion, the condition refused>"` and stop. Only
    a person lifts the freeze (`/sdlc:unfreeze`, `sdlc unfreeze --reason ...`);
    tests then go through Gate 3 and `sdlc freeze`;
  - no freeze stands (never taken, or lifted): Gate 3 and `sdlc freeze`, not
    refreeze;
  - lock and record disagree on frozen: broken freeze,
    `sdlc escalate freeze_broken --message`;
  - nothing changed: no correction to take;
  - another refreeze or freeze runs: wait, rerun;
  - anything else (`--reason` too long or multi-line, unusable temp directory,
    freeze moved during the run): the fix line is the whole answer and names who;
  - ran inside a configured command: remove `sdlc refreeze` from it.
  An accepted correction keeps its run as `refreeze-<n>.log`, never overwritten.
  (**Who:** test author or person per the fix line)

### SDLC-E0098

- **Means:** `sdlc stop` interrupted (Ctrl+C, terminate, terminal closed) while
  running configured commands at landing. It stopped the command and its
  children and released locks. Nothing failed, nothing landed. Exit 128 plus the
  signal (130 for Ctrl+C).
- **Fix:** rerun `sdlc stop` in the worktree; commands that passed on the same
  tree are on record and not rerun (one line says so). A session counts it among
  its three stops, then `sdlc escalate` and stop. After `kill -9` on macOS or
  Linux the commands run on and the landing lock is taken over two minutes
  later; on Windows the commands end with the stop. (**Who:** agent)

### SDLC-E0099

- **Means:** `sdlc staffing amend` raised an agent more than one step, or its
  effort past `team.effort_ceiling`; nothing recorded.
- **Cause:** one step at a time, named as the first word of the reason:
  `check` (a check the agent lacked; model and effort unchanged); `effort`
  (one step up `team.efforts`, no higher than `team.effort_ceiling`); `model`
  (one step up `team.models`, effort one lower where `lowest` allows). Model up
  with effort up, or either by two steps, skips one. The binary does not check
  that `check` or `effort` came before `model`. An agent a previous amendment
  left out is judged on return against what it last had. A lowering is not
  limited.
- **Fix:** amend again with the one step the message names (it spells the whole
  command). Where a person raised `lowest` above what is asked, the message
  first takes it to that `lowest`. At the top of `team.models` and the ceiling,
  or the person pinned the step, a check or lowering is still taken; only a
  person raises further: `/sdlc:assign` or `sdlc staffing assign`. Raise the
  ceiling for all stories: `team.effort_ceiling` on trunk. (**Who:** project
  manager; person to go further)

### SDLC-E0100

- **Means:** `sdlc gate verification pass` refused: the project sets
  `commands.run` and `VERIFICATION.md` has no `## Run` section naming a
  criterion by id. Nothing recorded. A fail is still recorded.
- **Fix:** the verifier runs `commands.run` in the worktree and writes under
  `## Run`: the command, its exit status and, per criterion exercised, what it
  showed, naming the criterion by id; if none exercised, `## Run` says so and
  names the criterion checked by hand. Store with `sdlc artifact write
  verification`, pass the gate again. The recording session does not run it.
  The heading is exactly `## Run` on its own line (not `## Run results` or
  `### Run`); headings inside fenced blocks are ignored; ids match whole
  (`AC-1` is not found in `AC-10`). (**Who:** verifier)

### SDLC-E0101

- **Means:** the hook refused a subagent of the session holding a story a
  repository of its own (rule `repository-of-its-own`): `git init`,
  `git init-db`, `git clone`, `git worktree add`, `git submodule add`,
  `git submodule init`, `git submodule update --init`,
  `git submodule--helper`, `git svn clone`, `git svn init`,
  `git svn multi-init`, `git p4 clone`, `git cvsimport`, `git archimport`,
  git's own programs for them (`git-init`, `git-svn` and the rest),
  `scalar clone` or `scalar register`, in any spelling the hook reads as one
  (an alias, a folded case, a subcommand the shell has yet to expand). Nothing
  ran. The main conversation is never refused this way.
- **Cause:** each repository an agent made for itself, per role and round,
  got a `git fsmonitor--daemon` of its own where git turns fsmonitor on, and
  nothing stopped them; hundreds filled a machine's memory.
- **Fix:** `sdlc sandbox --agent <name>` once a round, from the story's
  worktree, with the name the brief gives (`security`, or `security-2` for a
  second run of the role); work in the directory it prints, with git as it
  stands there. Inside the sandbox the same commands are refused too (a
  nested repository starts a daemon of its own); running `sdlc sandbox` again
  resets the sandbox. (**Who:** agent)

## Hook messages

Not codes. A warning starts `sdlc:`, appears only in the session working the
story, and the call goes through. The gates do not depend on the hook:
a changed frozen test is still refused with [E0025](#sdlc-e0025).

| Message | Cause | Fix |
| --- | --- | --- |
| `the sdlc binary was not found, so nothing is being enforced` | the plugin looks at `SDLC_BIN`, its own directory, the app's `PATH`, the installers' location; none has it | install per [setup](setup.md), or `/sdlc:next` offers to; check `/sdlc:doctor`. A desktop app keeps its start-time `PATH`: quit fully and reopen, or set `SDLC_BIN` to the full path (Claude Desktop: local environment editor). Setting `SDLC_BIN` turns the plugin's download off; offline the download takes about two minutes to give up each session start |
| `could not fetch sdlc <version> (<archive>) from the release` | offline, or no release for this platform | check the connection; new session retries |
| `the plugin's checksums.txt holds no checksum ...`, `the plugin carries no checksums.txt`, `the version of the plugin could not be read from its plugin.json` | not a release-published plugin | update from the plugin browser, new session; never point `SDLC_BIN` at a binary you did not install |
| `the download does not match the checksum the plugin pins for it, so it was neither installed nor run` | corrupt or tampered | new session once; if it recurs, do not run it, report |
| `no release of sdlc is built for this operating system and processor` | unsupported platform | build from source, set `SDLC_BIN` |
| `nothing here can check a download ...`, `the download could not be unpacked`, `the bin directory of the plugin could not be written to` | no tool or no permission | install yourself, set `SDLC_BIN` or `PATH`, reopen the app |
| `the command you typed did not run, because the sdlc binary was not found` | slash command with no binary | as the first row |
| `.sdlc/state/active could not be read` / `does not name a story` | note of the active story empty, unreadable or not an id (e.g. merge conflict left); hook enforces nothing | `sdlc doctor` (`loop state`), `sdlc stop`, `/sdlc:next <ID>` |
| `.sdlc/config.json could not be read, so tests are being recognised by the default patterns` | settings unreadable; protected paths and the freeze still hold; tests named only by your `paths.tests` are not recognised | fix as [E0004](#sdlc-e0004); `sdlc doctor` (`configuration`) |
| `every test file is being treated as frozen` | begins `.sdlc/state/tests.lock could not be read` (damaged); `... does not hold the freeze <ID>'s record says its tests are under` (missing without unfreeze); `the story's record is kept in the repository's main checkout, which could not be found`; `... could not be read, and nor could .sdlc/config.json` (every default-pattern test file treated frozen). Writes to anything test-like are refused | `sdlc doctor` (`loop state`); restore the file if kept; else a person lifts the freeze (`/sdlc:unfreeze`, `sdlc unfreeze --reason "<why>"`) and tests are refrozen. Deleting the file is not enough ([E0025](#sdlc-e0025)) |
| `the working tree could not be measured, so this commit was not checked` | hook could not read settings or ask git in time; commit went through | nothing lost: the commit gate rechecks. `sdlc doctor`. A story awaiting approval before commit gets a refusal instead (no approval matches unmeasured work): the person commits in their own terminal; the gate then checks it against the approval |
| `<sandbox> is not treated as your sandbox, because its git configuration sets a worktree, includes another file, turns on a per-worktree configuration or is too long to read whole ...` | the sandbox's own `.git/config` or `.git/config.worktree` sets a `worktree` key (any section), has an `[include]` or `[includeIf]` section, sets `worktreeConfig`, or is over 1 MiB; any can send git there into another checkout. Its writes and git commands are then judged as ones in the repository's git directory (refused under the rule each meets) | the agent runs `sdlc sandbox --agent <name>` again from the story's worktree, which makes the sandbox and its configuration afresh and drops what it left there |
| (no message) nothing enforced | no Claude Code session recorded as working the story | `/sdlc:next <ID>` in the session that should work it; `sdlc status` and `sdlc doctor` say so |
| refused under rule `not-checked-in-time` | not a warning: the hook could not finish reading a command or checking a change in time; no rule broken | retry a long command in shorter parts, or the file change as it is. Still refused: start Claude Code with `SDLC_DEBUG_FILE` set, repeat, read the `hook decision` line (with `SDLC_TRACE=1` the log gives each call's time). A deadline far below 25 seconds there means `SDLC_HOOK_DEADLINE_MS` is set where the session started. A hook killed before it learnt whether the call is checked, or just after allowing a commit, lets the call through silently |
| a slash command "did not run" | the hook runs the person-only commands only where it can tell Claude Code ran it for an attended session; the answer names the failing variable (never its value). Not [E0079](#sdlc-e0079) | by variable, below |
| `sdlc trace` says `no trace.jsonl for this story`, stops short, or runs have no tokens | recording never refuses or speaks: plugin not reloaded after an update (restart Claude Code); session does not hold the story (`/sdlc:next <ID>`); Claude Code older than 2.1.309; trace full (stops at 4 MiB, trace says so); non-file where the trace goes (move aside); command and plugin differ in release (align) | find which: start Claude Code with `SDLC_DEBUG_FILE`, run a turn, read lines starting `trace:` |

Variables a "did not run" answer names:

| Variable | Found | Fix |
| --- | --- | --- |
| `AI_AGENT` | not `claude-code_<version>_harness`; older Claude Code may use another label | update Claude Desktop or Claude Code; if set by hand, unset and restart |
| `CLAUDE_CODE_EXECPATH` | set, as for an agent's tools; usually the session started from a terminal Claude Code opened | quit it, start from a terminal opened yourself |
| `GIT_EDITOR` | exactly `true` (set for an agent's shell); other editors fine | if set by hand, unset and restart |
| `CLAUDE_CODE_SESSION_ATTENDED` | not `1` (`claude -p` from another session; older Claude Code) | type it in an interactive session opened yourself |

A hand-set variable lives in the shell that started Claude Code or in Claude
Desktop's local environment editor. Ways in: Claude Desktop `!sdlc approve
<ID>`; a terminal outside Claude Code (`npx @bbsnly/sdlc install`). The check
rests on what Claude Code 2.1.321 sets as read in Claude Desktop; later
releases keeping the four variables are expected to work, earlier ones were not
tried. (**Who:** person)
