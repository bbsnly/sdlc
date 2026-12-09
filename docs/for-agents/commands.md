# Commands

Every `sdlc` command, subcommand and flag. Error codes are in [errors.md](errors.md).

- [Common behaviour](#common-behaviour)
- [Who may run what](#who-may-run-what)
- Set-up: [`init`](#sdlc-init), [`doctor`](#sdlc-doctor)
- Looking: [`status`](#sdlc-status), [`story`](#sdlc-story), [`story list`](#sdlc-story-list),
  [`story show`](#sdlc-story-show), [`log`](#sdlc-log), [`cost`](#sdlc-cost),
  [`cost add`](#sdlc-cost-add), [`trace`](#sdlc-trace), [`version`](#sdlc-version),
  [`completion`](#sdlc-completion)
- The loop: [`start`](#sdlc-start), [`stop`](#sdlc-stop), [`gate`](#sdlc-gate),
  [`artifact`](#sdlc-artifact), [`codemap`](#sdlc-codemap), [`review`](#sdlc-review),
  [`finding`](#sdlc-finding), [`decide`](#sdlc-decide), [`staffing`](#sdlc-staffing),
  [`team`](#sdlc-team), [`freeze`](#sdlc-freeze), [`refreeze`](#sdlc-refreeze),
  [`escalate`](#sdlc-escalate), [`sandbox`](#sdlc-sandbox), [`hook`](#sdlc-hook)
- A person's: [`approve`](#sdlc-approve), [`unfreeze`](#sdlc-unfreeze), [`ack`](#sdlc-ack),
  [`release`](#sdlc-release), [`promote`](#sdlc-promote), [`remap`](#sdlc-remap),
  [`staffing assign`](#sdlc-staffing-assign)

## Common behaviour

- `--json` (global): one JSON line on stdout instead of prose. A refusal is JSON too:
  `ok:false`, `error`, `why`, `fix`, `code`, `docs`.
- A refusal prints on stderr, exits 1, and changes nothing unless the entry says otherwise. It
  has the shape `sdlc: <what>`, `why`, `fix`, `SDLC-E<n>` plus a docs URL. Exception: a missing
  required flag prints `required flag(s) "<flag>" not set`, no code.
- `--story <ID>` (where offered) names a story other than the one being worked on. The id must
  be in the backlog.
- A command acts on the story of the checkout it runs in. Stories are worked in
  `.sdlc/worktrees/<ID>` (branch `story/<ID>`) unless `git.worktrees` is `false`. From a worktree,
  a command reads the main checkout's backlog and records.
- Another checkout holding the story: `SDLC-E0050`. Another Claude Code session: `SDLC-E0048`.
- `sdlc <command> --help` or `sdlc help <command>` prints the built-in help.

## Who may run what

| Who | Commands |
| --- | --- |
| person only (hook refuses an agent; `SDLC-E0079` if run in a process Claude Code started) | `approve`, `unfreeze`, `ack`, `release`, `promote`, `remap`, `staffing assign` |
| agent (the session) | `start`, `stop` (see entry), `gate`, `freeze`, `refreeze`, `escalate`, `decide`, `finding close`, `team failure`, read commands |
| any agent of the story | `sandbox`, from the story's worktree |
| named agents | `staffing set`, `staffing amend`: project-manager. `codemap write`: bookkeeper. `artifact write`: the gate's agent. `review add`: the reviewer. |
| anyone | `init`, `doctor`, `status`, `story *`, `log`, `cost`, `trace`, `version`, `completion`, `artifact list`, `artifact diff`, `review list`, `finding list`, `staffing show` |

A person types the slash command in Claude Code or Claude Desktop (`/sdlc:approve`,
`/sdlc:unfreeze`, `/sdlc:ack`, `/sdlc:release`, `/sdlc:promote`, `/sdlc:remap`, `/sdlc:assign`),
or runs the command in their own terminal. When a slash command answers that it did not run, the
person types `!sdlc <command>` in Claude Desktop. An agent never looks for another route.

## `sdlc init`

Sets a repository up for the loop.

- **Who:** anyone; a person at set-up. `/sdlc:init` runs it.
- **Usage:** `sdlc init [--force]`
- **Flags:** `--force` restores default settings over an existing setup, keeping stories.
- **Does:** writes `.sdlc/config.json` (commands guessed from the stack), the story schema
  `.sdlc/templates/story.schema.json`, a backlog `user_stories.json` with one example story, the
  `## SDLC Contract` section in `CLAUDE.md` (appended if present, created if not), `REVIEW.md`, and
  `.sdlc/.gitignore` (not listed in its output). Never overwrites a file written by a person or the
  user's `.gitignore`; an existing `REVIEW.md` is `kept`.
- **Stack:** tried in order at the repo root: Go (`go.mod`), Rust (`Cargo.toml`), Node
  (`package.json`; one that does not parse is still Node, no commands filled in), Python
  (`pyproject.toml`, `setup.py` or `requirements.txt`). Anything else: no commands, common test
  directories.
- **Contract:** found only by a `## SDLC Contract` heading on its own line (`###` or a mention does
  not count; `init` then appends its own). With `AGENTS.md` and no `CLAUDE.md`, or a `CLAUDE.md`
  that links to `AGENTS.md`, the section goes in `AGENTS.md` (`created  AGENTS.md (appended to)`)
  and no `CLAUDE.md` is made.
- **`--force`:** rewrites config and schema. Keeps stories, `backlog.path`, `git.trunk_branch`,
  `reviews.policy`, `.sdlc/.gitignore`; appends the contract only if missing.
- **Refuses with:** `SDLC-E0003` when already set up and no `--force`; `SDLC-E0012` with `--force`
  while a story is being worked on.
- **Next:** commit what `init` wrote before starting a story (worktrees are cut from trunk's
  commits).

## `sdlc doctor`

Checks the project and prints the fix for each problem. Changes nothing, runs none of the
project's commands.

- **Who:** anyone. `/sdlc:doctor` runs it.
- **Usage:** `sdlc doctor [--json]`. No flags of its own.
- **Output:** one line per check (`ok`, `warning` or `problem`; a `problem` has a `fix:` line),
  then a count. Exits 1 when there is a problem. A `warning` is not a problem: it changes neither
  the last line nor the exit status.
- **Checks:**

| Check | Looks at |
| --- | --- |
| `git repository` | inside one |
| `git command` | git installed, 2.17 or later (worktrees) |
| `configuration` | `.sdlc/config.json` reads; every unknown setting and refused value (`SDLC-E0045`); second line lists `paths.conflict_markers_intended` (this checkout's copy; `sdlc stop` reads trunk's) or `none` |
| `backlog` | reads; how many stories could start |
| `loop state` | every story record, the freeze and the acknowledged commit read; which checkout holds each story |
| `review policy` | file the reviewers read. Can `warning`: `reviews.policy` names a missing file, a directory or a link out of the repo; with worktrees on, a policy trunk does not hold, or one that reached trunk after the worktree was cut. Unset and no `REVIEW.md`: `ok`, `no review policy` |
| `story worktrees` | shown only when something needs doing (below) |
| `story sandboxes` | shown only where a story no checkout holds still has a [sandbox](#sdlc-sandbox) (a failed removal, or a story dropped since the last `sdlc start`). A `warning`, one line per sandbox, each with its fix (below) |
| `project contract` | file carrying the `## SDLC Contract` section. With `AGENTS.md` and no `CLAUDE.md`, says Claude Code 2.1.277 or later reads it. Problem where a `CLAUDE.md` or root `CLAUDE.local.md` is read in its place without an `@AGENTS.md` import, and where both files carry the section |
| `project instructions` | shown only where the contract is in `AGENTS.md`. Reads Claude Code's Project instructions user setting (never writes it). Problem for `claude-md` or `managed-only`. Managed settings are not checked |
| `commands` | programs started by configured commands are installed (first word, and first word after `&&`, `\|`, `;`) and the hook would let each run, judged as the main conversation from the project root with no story. Names a refused command by key and rule; never prints or runs it. Cannot see programs a script calls; can miss one inside a compound command |
| `freeze check` | whether `commands.freeze_check` is set; never what it holds |
| `run command` | whether `commands.run` is set. Unset is a `warning` (verifier checks one criterion by hand at Gate 6); the command is never printed |
| `sdlc on PATH` | where the shell finds `sdlc` |

- **`story worktrees` findings and fixes:**

| Found | Fix |
| --- | --- |
| trunk has no `.sdlc/config.json` committed (`SDLC-E0053`) | commit it and the contract file to trunk |
| trunk tracks files under `.sdlc/state` (`SDLC-E0055`) | `git rm -r --cached .sdlc/state`, add `/.sdlc/state/` to `.gitignore`, commit both |
| a worktree's directory is gone | `git worktree prune` in the main checkout |
| worktree no checkout holds, uncommitted changes | keep what is wanted (commit on `story/<ID>` or copy) before removing anything |
| `story/<ID>` holds commits trunk lacks | with trunk checked out: `git merge --ff-only story/<ID>`; if not possible, rebase in the worktree and run the tests first |
| worktree on another branch or none, with commits trunk lacks | `git -C .sdlc/worktrees/<ID> log --oneline <trunk>..HEAD`; keep what is wanted on a branch first |
| worktree has nothing trunk lacks | `git worktree remove .sdlc/worktrees/<ID>`, then `git branch -d story/<ID>` |

- **`story sandboxes` line:** `<ID>, which no checkout holds, left a sandbox for <agent> at
  "<path>"`, fix: `an assistant stops and tells the person, and removes nothing; a person removes
  it with: git -C <path> fsmonitor--daemon stop; rm -rf <path>` (Windows: `Remove-Item -Recurse
  -Force '<path>'` in place of `rm -rf`). The path is quoted for the shell; the stop reports an
  error where no daemon runs, and the removal goes on. An agent never runs the removal.
- Never suggests `git branch -D` or `--force`; never counts the loop's own files as changes.
- In a story's worktree it reads the backlog and records from the main checkout, and says so
  when the repository has none (`SDLC-E0052`).
- Inside a sandbox it checks nothing and is refused (`SDLC-E0050`), sent to the checkout that
  holds the story: a sandbox holds a copy of the project without its state.

## `sdlc status`

Shows which story is being worked on, its gates, and the backlog. Changes nothing.

- **Who:** anyone. **Usage:** `sdlc status [--json]`. No flags of its own.
- **Lines (plain):**

| Line | Says |
| --- | --- |
| first | the story, `in progress` or `finished` (every gate passed; wants `sdlc stop`) |
| gates | each recorded gate, outcome, note. A reopened gate reads `pending` with why |
| `maturity` | `poc`, `mvp` or `production` |
| `tests` | frozen or not, file count, since when |
| `cost` | spend against budget |
| `staffing` | recorded or not, which agents are left out |
| `next` | the gate to work now; says where `team` turns an agent off or stops security, verifier or code reviewer blocking |
| `pause` | whether the commit waits for a person, and why: the risk tier against `pre_commit_pause_tiers`, and each touched file with the `pre_commit_pause_paths` pattern it matched. Shown until the commit gate has passed, in the story's own checkout. Once the person approved the work as it stands: will not pause again. Unreadable input: says what and that it will pause |
| `finding`, `to close` | each open design/code review finding; how to close the first |
| `declined`, `referred` | each declined or referred finding with its reason |
| `backlog` | count per status |
| `waiting` | a story handed to a person, with its question |
| `held` | which checkout holds each story |
| `hardening` | each done story below `production`: HARDENING.md entry count and the `sdlc promote` that raises it |
| `landing`, `to land` | the story landing now (`sdlc stop`, pid, since); each stop waiting after it. A `landing` line starting `none:` means no story is landing: a stop ended unfinished (the next takes over) or `sdlc remap` is at work |
| `next up` | the story `sdlc start` would pick |
| `Decisions:` | decisions not yet acknowledged: every decision of a story under way, and those of a committed story until `sdlc ack` covers its commit. Names up to three stories under way with file. Dropped stories not counted. Unreadable record: `at least`, story named on stderr. No line when none |
| `sandbox` | one line per sandbox of the active story: `sandbox  <agent>  <path>` |
| `owed runs:` | each landed story whose Gate 2 recorded `--real-run needed` until `sdlc approve <ID> --ran`. Listed in every checkout; a landed story a gate put back in progress stays listed while no checkout holds it. Does not stop the next story. Unreadable: `not known for` that story, named on stderr |
| last | what to do next |

- Also: an active story gone from the backlog reads `(not in the backlog)` (put it back or
  `sdlc stop`). One stderr line when agents have spent longer at a gate than `budget.gate_hours`.
- **Consolidation reminder:** after `consolidate.nudge_after` stories (default 3) have finished
  since the last `/sdlc:consolidate`, ends with `<n> stories have finished since the last
  consolidation on <date>: a person can run /sdlc:consolidate ...`. Below the threshold, or with
  the setting `0`, no line and no JSON field.
- **JSON fields:**

| Field | Holds |
| --- | --- |
| `active`, `title` | story being worked on; absent when none |
| `gates` | each recorded gate's outcome |
| `next_gate` | gate to work now; absent when all passed or no story |
| `next` | story `sdlc start` would pick; only when nothing is active |
| `backlog` | count per status |
| `freeze`, `cost`, `staffing` | freeze (`intact`), spend and budget, `none` or `recorded` |
| `findings`, `referred` | every finding of the active story with closings; the referred ones again |
| `waiting` | every story handed to a person, with its question |
| `held` | every held story, `checkout`, `here` for this one |
| `disabled` | agents `team` turns off |
| `pre_commit_pause` | `will_pause`; `approved`; `tier`, `tier_pauses`; `paths` (each `file`, `glob`); `reasons`. Absent after the commit gate passed and in a checkout that does not work the story |
| `commands` | result recorded at the implementation gate: `current` (true while for the files and commands as now), `tree_hash`, `results` (`name`, `exit`, `duration_ms`). Absent until recorded |
| `decisions_unread` | always present, `0` included |
| `decisions_unknown` | stories whose record could not be read; absent otherwise |
| `real_run` | Gate 2's answer, `needed` or `not-needed`; absent until recorded |
| `owed_runs`, `owed_runs_unknown` | landed stories owing a run; done stories whose record could not be read. Absent where none |
| `landing` | `story`, `command`, `since`, `pid`; `gone` if the process no longer runs |
| `waiting_to_land` | each stop waiting, with `for` |
| `consolidate` | `finished`, `last` (`null` for none) |
| `not_in_backlog` | true when the active story left the backlog |
| `sandboxes` | the active story's sandboxes, each `agent`, `path`; absent where none |
| `maturity`, `below_production` | active story's maturity; each done story below production (`story`, `maturity`, `hardening_entries`) |

## `sdlc story`

Groups `list` and `show`. `sdlc story` alone prints their help.

## `sdlc story list`

Lists the backlog and what holds each story back.

- **Who:** anyone. **Usage:** `sdlc story list [--json]`. No flags of its own.
- **Line:** `> <id> <status> <priority> <title>`. `>` marks what `sdlc start` would pick. A
  story waiting on another names it, and says so when that one is dropped or missing.
- **Held suffix:** `(held in "<checkout>")` another checkout; `(held in "<checkout>", this
  checkout)`; `(held in "<checkout>", gone: see /sdlc:release ...)` (`SDLC-E0051`); `(held by
  none: more than one checkout names it ...)` (run `sdlc stop` in all but one).
- When nothing can start: no mark, and last lines give the counts (done, blocked, waiting on a
  dependency), who holds what, how many `todo` stories a bare start passed over (it takes only
  `ready`), and how to go on.
- **JSON:** each story in `stories` has `next` (the one that would start), `blocked_by`,
  `held_by`.

## `sdlc story show`

Prints one story as the backlog holds it.

- **Who:** anyone. **Usage:** `sdlc story show ID [--json]`. No flags of its own.
- **Does:** prints every key in the file's order and spelling, indentation included, unknown
  keys too; a control character is spelled out. `--json`: the story, compacted, under `story`
  beside `ok`.
- **Refuses with:** `SDLC-E0009` for an id the backlog does not have (matched as written); a
  missing or unreadable backlog.

## `sdlc start`

Marks a story as the one being worked on and begins an iteration.

- **Who:** agent (the session) or person. `/sdlc:next` runs it.
- **Usage:** `sdlc start [STORY] [--json]`. No flags of its own.
- **Picks:** with no id, a story already under way; otherwise the highest-priority `ready` story
  whose `depends_on` are done, by priority then id. Never a `todo` story: with only `todo` left it
  refuses, says how many it passed over and names up to five. A named story is chosen over the
  priority order and nothing else: dropped, blocked, done, or waiting on a story that is not done
  is refused (`SDLC-E0010`).
- **New story:** worktree `.sdlc/worktrees/<ID>`, branch `story/<ID>` cut from trunk; both are
  printed; the main checkout is untouched. With `git.worktrees` off the story is worked in the
  checkout `start` ran in.
- **Again on a story under way:** prints `Resumed`, lists recorded gates, changes nothing.
- **Dropped stories' sandboxes:** removes the [sandboxes](#sdlc-sandbox) of every dropped story
  no checkout holds, once it has let go of the project's lock; prints no line for them. One it
  could not remove is logged, and `sdlc doctor` lists it.
- **Session:** notes the Claude Code session it ran in; that session and its agents are held to
  the story and any other is refused commands that change it (`SDLC-E0048`). Starting again in
  another session moves it.
- **Holding:** the checkout that starts a story holds it until finished or `sdlc release`. A bare
  start passes over what another checkout holds. Naming such a story is refused, except a story in
  its own `.sdlc/worktrees/` worktree, picked up there from anywhere.
- **Checks before a new story** (not a resumed one): trunk not behind `origin` when `git.remote`
  is on (`SDLC-E0040`); the worktree can be made (`SDLC-E0053`); `commands.smoke` passes in the new
  worktree (`SDLC-E0041`). A refused start removes its worktree and branch, or says what it could
  not. Worktrees off: HEAD on trunk (`SDLC-E0038`); nothing uncommitted outside `.sdlc/` and the
  backlog (`SDLC-E0039`); trunk not behind `origin`; smoke passes.
- **Refuses with:** `SDLC-E0009` no such id; `SDLC-E0010` nothing can start, or the named story
  cannot; `SDLC-E0012` an iteration is running on another story in this checkout; `SDLC-E0033`
  every gate passed, waits to land; `SDLC-E0036` waits for a person's answer; `SDLC-E0050` /
  `SDLC-E0051` another checkout holds it, or the one that held it is gone.
- **JSON:** `story`, `title`, `resume`, `next_gate`, `session`; for a worktree story also
  `worktree`, `branch`, `main` (the main checkout's path).

## `sdlc stop`

Ends the iteration. In a finished story's worktree it lands the story on trunk.

- **Who:** a person at any time, in their own terminal. The session working a story is refused
  while the story still has a gate to pass. Any other Claude Code session is refused
  (`SDLC-E0048`).
- **Usage:** `sdlc stop [--json]`. No flags of its own.
- **Unfinished story:** records nothing, changes no gate; the story stays in progress, tests
  frozen; `sdlc start` resumes. No iteration running: prints `No iteration was running.`, exit 0.
- **Consolidation reminder:** where the stop ended an iteration, the same line `status` prints,
  counting the story just finished. Text only: no JSON field, never on stderr.
- **JSON:** `ok`, `story`, `was_active`, `done` (true for a finished story). While landing, the
  prose goes to stderr; stdout also has `codemap_commit` where the map was committed and
  `codemap_kept: true` where it could not be.
- **Landing** (in `.sdlc/worktrees/<ID>` with every gate passed; also with no iteration running
  for a finished story the worktree holds, such as one answered after an escalation): checks the
  branch against trunk, runs the configured commands where needed, fast-forwards trunk to the
  story's commits, marks the story done, removes the worktree and branch. To put a finished story
  down without landing it, `sdlc escalate`.
- **Sandboxes:** the landing removes the story's [sandboxes](#sdlc-sandbox), first stopping any
  git fsmonitor daemon watching one; prints no line for them. One it could not remove is logged
  as a warning, changes nothing about the landing, and `sdlc doctor` lists it.
- **Output lines:** `main moved from <a> to <b> by fast-forward ...` (ends `so only the branch
  moved` when no checkout has trunk checked out); `Landed on the result sdlc recorded at Gate 5 for
  tree <hash> ...` (commands not re-run; absent where the landing ran them); `The backlog and
  <ID>'s record are changed in the main checkout and not committed` (the person commits them);
  `Ended the iteration ...`; `CODEMAP.md on <trunk> is up to date at <hash>, in a commit of its
  own after the story's` (commit `docs: map <ID>`; absent if none stored); `Removed ...` (a
  worktree with uncommitted changes is kept and its files named).
- **Commands run again** when the files that land differ from those the implementation gate ran on,
  or trunk's commands or thresholds differ (`configuration.md` "At landing"). Prints `sdlc: the
  configured commands run again because ...` then a `running` line per command.
- **Cut short:** each command that passes is recorded with its tree at once. A later stop on the
  same tree, command and threshold prints `sdlc: commands.<name> passed on tree <hash> at an
  earlier stop; not running it again`. With `commands.coverage` set, `test` runs again unless
  `coverage` passed too (the run directory does not outlive a stop). A failing command clears what
  was kept.
- **Interrupt** (Ctrl+C, terminate, terminal closed) while running configured commands: kills the
  command and all it started, releases its locks, never moves trunk after; prints `SDLC-E0098`,
  exits 128 plus the signal (130 for Ctrl+C). Interrupted elsewhere (e.g. while putting the story
  on trunk): exits 128 plus the signal, may print no code; run again. `kill -9` on macOS or Linux:
  commands run on and the landing lock is taken over after two minutes. Windows: commands
  end with it.
- **Trunk moved on:** replays the story's commits onto the newer trunk and runs the configured
  commands on the result; prints `Replayed <old> ... <new>`. Replaying runs the repository's git
  filters with the privileges of whoever runs the stop, and the new commits are unsigned.
- **Another story landing:** waits its turn, names the story on stderr; gives up after eight
  minutes (`SDLC-E0006`). A stop that died part-way is taken over after two minutes.
- **Map does not apply:** the story has landed and exit is 0; prints `SDLC-E0076` as a warning on
  stderr; every `sdlc` command reminds until `sdlc remap` is run.
- **Refuses with** (each ends `Nothing landed` and leaves trunk where it was): `SDLC-E0075` commits
  do not apply onto a moved trunk; `SDLC-E0054` trunk rewritten or moved during landing;
  `SDLC-E0006` another stop landing this story, or another story still landing after eight
  minutes; `SDLC-E0055` worktree, commits or a configured command not fit to land; `SDLC-E0098`
  the stop was interrupted before landing; `SDLC-E0056` the trunk checkout has changes the
  fast-forward would overwrite; `SDLC-E0029` the change is not the one the reviewers saw;
  `SDLC-E0080` the commits add unresolved conflict markers.

## `sdlc log`

Lists stories whose commit gate has passed, oldest first. Changes nothing.

- **Who:** anyone. `/sdlc:trunk-review` goes through it with a person.
- **Usage:** `sdlc log [--since <commit>] [--all] [--json]`

| Flag | Does |
| --- | --- |
| `--since` | list stories committed after this commit (hash, tag, `HEAD~20`) instead of after the last acknowledged |
| `--all` | list every committed story, whatever is acknowledged. Not with `--since` |

- **Start:** after the commit last given to `sdlc ack`; with none, every story. Up to date:
  `No story has been committed since <hash>, the last commit acknowledged. ...`.
- **First line:** `<base>..<end>  <ID>  <title>`. The range is what the loop saw the story
  land: for a worktree landing, the commits that reached trunk; `inferred` from commit messages;
  `unknown` when not found (never guessed). A list to read, not to revert: other commits may sit
  in it.
- **Lines:**

| Line | Says |
| --- | --- |
| `rounds`, `blocks` | review rounds per gate; every block |
| `counts` | important findings and nits per review round |
| `finding` | each finding, how closed, reason if declined or referred |
| `reopened` | gates sent back to pending, why |
| `failed` | each failed agent run |
| `no pause` | committed with no pause for a person: the tier, no `pre_commit_pause_paths` match; says so and when if a person approved after |
| `decided` | each `sdlc decide`: gate, who, question, choice, reason (options are in `DECISIONS.md`) |
| `declined` | findings declined as `maturity: <level>` below production: gate, reviewer, number, file, text; a `code_review` one adds that no agent reviewed after |
| `escalated` | each question to a person, answered or not |
| `staffing` | what each agent was asked for or why left out, then each change with when |
| `spent` | cost |

- Also: a line for a freeze lifted with `sdlc unfreeze`; a `held` line for an unfinished story with
  more than one checkout.
- **JSON:** `since_source` (`acknowledged`, `flag`, `all`, `none`); `entries`, each with `story`,
  `title`, `committed_at`, `commit_base`, `commit`, `range_source` (`record`, `message`,
  `unknown`), `rounds`, `blocks`, `review_counts`, `findings`, `reopened`, `escalations`,
  `failures`, `landed_without_pause`, `decisions`, `staffing`, `staffing_events`,
  `maturity_declines` (`gate`, `role`, `id`, `file`, `text`), `spent_usd`. A story kept at an
  earlier maturity is listed once per record. An unreadable kept record is left out with a stderr
  warning.
- **Refuses with:** `SDLC-E0034` `--all` with `--since`, or a `--since` git cannot read;
  `SDLC-E0047` an acknowledgement naming no commit git has (run `sdlc ack` again).

## `sdlc cost`

Reports what a story has cost against its budget.

- **Who:** anyone. **Usage:** `sdlc cost [--story <ID>] [--json]`
- **Flags:** `--story` the story to report on, when not the one being worked on.
- **Output:** `<ID>  $<spent> spent of $<budget> (<pct>%)`. Budget is `budget.per_story_usd`.
  JSON: `story`, `spent_usd`, `budget_usd`, `fraction`.
- **Refuses with:** `SDLC-E0011` with no story being worked on and none named.
- Nothing about cost ever blocks.

## `sdlc cost add`

Records an amount spent on a story. `sdlc` does not measure money; the runner reports it.

- **Who:** anyone. Run in the checkout that holds the story (for a worktree story, the
  worktree; from the main checkout `SDLC-E0050`).
- **Usage:** `sdlc cost add --usd <amount> [--note <text>] [--story <ID>] [--json]`

| Flag | Does |
| --- | --- |
| `--usd` | amount spent, US dollars. Required |
| `--note` | what it was spent on |
| `--story` | story it was spent on, when no iteration runs on it |

- **Alerts:** when the spend crosses a fraction in `budget.alert_fractions`, says so once on stderr
  on the entry that crosses it: `sdlc: 50% of the $60.00 budget for this story is spent ($32.84)`.
  The entry that uses the budget up names `sdlc stop`; the story carries on.
- **JSON:** `story`, `added_usd`, `spent_usd`, `budget_usd`, `fraction`, `alerts` (also on stderr).
- **Refuses with:** `SDLC-E0034` an empty, negative or non-numeric `--usd`; `SDLC-E0011` no story
  being worked on and none named; `SDLC-E0050` from the main checkout for a worktree story.

## `sdlc trace`

Shows where a story's time and tokens went. Reads the gate record and `trace.jsonl`; writes
nothing.

- **Who:** anyone. **Usage:** `sdlc trace <ID> [--json]` or `sdlc trace --all [--json]`,
  never both.
- **Flags:** `--all` every story with a record, side by side, with the median of each column.
- **Report for one story**, three parts:
  - Time by gate: `wall` (time working towards that gate; a reopened gate takes it back), `agents`
    (agent running time; two at once count once), `waiting on a person`, `between iterations`, and
    the unaccounted remainder; `in all` row. A gate whose agents ran past `budget.gate_hours` ends
    its row `<- past budget.gate_hours`. An agent that started and never ended is `unfinished` and
    left out of the times.
  - A block per kind of agent: runs, time, responses, largest context, cache-read share; tokens
    per model; tool counts; `asked for` (the story's staffing) against what the host reported ran
    (model names printed as the host gives them); `handed back` done and blocked.
  - The main conversation by gate; shell commands by class; test runs; refusals by rule, agent and
    code; the change at the commit gate (files, lines, and the frozen tests' share); reviews
    by gate
    (rounds, blocks); important findings by reviewer and round; `maturity`;
    `frozen test rows` (test
    files new or changed at the first freeze, `not recorded` if none recorded); findings declined
    for maturity. A `tests_frozen` row under reviews where tests were reviewed before the freeze.
    `Gate 5 commands, run by sdlc at the implementation gate: <n>, <time> in all` after
    `test runs`.
  - Reviewer lines: `<role> at <gate> approved in <n> rounds` or `not approved after <n>` (a
    reviewer whose latest review is a block); a note is not a block. Per round, important findings
    only (nits are not counted): `new`; `repeated` (same reviewer, earlier round, same path and
    text, or naming it by number); `pre-existing` (marked, not repeated); `not listed` (counted
    with `--important` but not listed); `none`. Worked out on read and stored nowhere; a record
    saved by an older `sdlc` has lost the mark, so marked findings count as new or repeated.
- A story raised with `sdlc promote` gets a block per earlier record, headed `earlier, at <level>`:
  `maturity`, `frozen test rows`, `findings declined for maturity`, `time <total>; spent $<usd>`. A
  promoted story nobody restarted is traced from its kept record.
- **No trace:** a story with no `trace.jsonl` prints `no trace.jsonl for this story: it predates
  tracing, or nothing was recorded ...` and `not recorded`, never 0. The report also says when
  lines could not be read or the trace hit its limit.
- **`--all`:** a row per story (`start`, `end`, `wall`, `agents`, `waiting on a person`, `design
  review to end`, `tokens`, `largest context`, `test time`, `refusals`, `diff files`, `diff
  lines`, `first pass`); under it a line of escalations, decisions, re-staffings, unfreezes,
  review rounds, whether a gate failed after the commit gate; and the reviewers line. Then the
  median row (a story in progress is left out), and `first-pass success, of the stories that
  ended: <pct>`. `first pass` = no block at the verifier's review or the code review and no
  failure at Gates 6 and 7; a story in progress reads `not yet`. A re-staffing is a `check`,
  `effort` or `model` step `sdlc staffing amend` took for a needed agent; lowering, leaving out,
  bringing back and a person's assign do not count, nor does an amendment recorded before the
  order had steps. Ends with the `owed runs:` line where a landed story owes a run. No story has a
  record: `no story has a record yet: ...`, exit 0.
- **JSON (one story):** times in seconds, `null` for unrecorded.

| Part | Key |
| --- | --- |
| story | `story`, `traced`, `skipped_lines`, `truncated`, `truncated_at` |
| time by gate | `gates` (`gate`, `wall`, `agents`, `person`, `between`, `unaccounted`, `past_gate_hours`), `total` |
| unfinished | `unfinished` (`agent_type`, `agent_id`, `start`) |
| agents | `agent_types` (`agent_type`, `runs`, `time`, `models`, `responses`, `peak_context`, `cache_read_ratio`, `tools`, `asked`, `observed_models`, `observed_efforts`, `done`, `blocked`) |
| main conversation | `main` (`gate`, `models`) |
| shell | `shell` (`class`, `count`, `total`, `longest`) |
| tests | `tests` (`count`, `time`, `passes`, `failures`) |
| Gate 5 commands | `implementation_commands` (`count`, `time`); absent if none |
| refusals | `refusals` (`rule`, `agent_type`, `code`, `count`) |
| diff | `diff` (`files`, `added`, `removed`, `test_files`, `test_added`, `test_removed`) |
| reviews | `reviews` (`gate`, `rounds`, `blocks`) |
| reviewers | `reviewers` (`gate`, `role`, `rounds`, `approved`, `by_round` of `round`, `new`, `repeated`, `pre_existing`, `not_listed`); empty array if no review |
| maturity | `maturity`, `frozen_test_rows` (`null` if unrecorded), `maturity_declines` (count); same on each `--all` row |
| earlier | `earlier` (`maturity`, `frozen_test_rows`, `maturity_declines`, `total`, `spent_usd`), lowest level first; absent if none |

- **JSON (`--all`):** `stories`, each with `story`, `start`, `end`, `wall`, `agents`, `person`,
  `escalations`, `decisions`, `restaffings`, `unfreezes`, `review_rounds`, `reviewers`,
  `first_pass`,
  `design_to_end`, `failed_after_commit`, `tokens`, `peak_context`, `test_time`, `refusals`,
  `diff_files`, `diff_lines`; then `medians`, `first_pass_share`, `owed_runs`.
- **Refuses with:** `SDLC-E0034` no id and no `--all`, more than one id, or both; `SDLC-E0009` a
  story the backlog does not hold or never started; `SDLC-E0005` an unreadable trace.
- **`trace.jsonl`:** in `.sdlc/stories/<ID>/`, one JSON object per line, up to 4 MiB. Times,
  counts, exit codes and short names only: no prompt, response, command argument, path or error
  text. Each line has `at` and `kind`:

| Kind | Written when | Holds |
| --- | --- | --- |
| `agent_run` | an agent stops | type, start, end, models, tokens, tool calls, effort the host reported, `asked_model`, `asked_effort` (the staffing after any `assign`; left out for agents outside the loop, such as `Explore`) |
| `turn` | the main turn ends | models, tokens, responses, tool calls |
| `handback` | an agent hands back | agent, `done` or `blocked` |
| `refusal` | the hook refuses a call | rule, agent, tool, `SDLC-E` code |
| `shell` | a shell command ends | duration, class (`test`, `build`, `lint`, `git`, `sdlc`, `other`), program, a test run's outcome |
| `diff` | the commit gate passes | files and lines changed; the frozen tests' share |
| `notification` | the host asks permission or goes idle | which |
| `api_error` | a turn ends on a provider error | kind, such as `rate_limit` |
| `compaction` | the host compacts | `auto` or `manual` |
| `truncated` | the limit is reached | size; nothing is written after |

  `agent_start` and `agent_end` sit in the gate record, not the trace.

## `sdlc version`

Prints the running version.

- **Who:** anyone. **Usage:** `sdlc version [--short] [--json]`
- **Flags:** `--short` prints only the semantic version.
- **JSON:** `version`, `commit`, `date`, `dirty`; with `--short`, `version` alone.

## `sdlc completion`

Prints a shell completion script.

- **Who:** anyone. **Usage:** `sdlc completion bash|zsh|fish|powershell [--no-descriptions]`
- **Flags:** `--no-descriptions` leaves the descriptions out. `sdlc completion <shell> --help` says
  how to load the script.

## `sdlc gate`

Records the outcome of one gate. Records a decision; does not make one.

- **Who:** agent (the session). A person may reopen a gate or record one done by hand.
- **Usage:** `sdlc gate GATE STATUS [--note <text>] [--story <ID>] [--security-sensitive]
  [--real-run needed|not-needed] [--json]`
- **STATUS:** `pass`, `fail`, `pending`. **GATE** (eleven names; Gates 4 and 6 record work and
  review): `dor`, `analysis`, `tests_frozen`, `plan`, `design_review`, `implementation`,
  `verification`, `verifier_review`, `code_review`, `commit`, `retro`. Gate 4 = `plan`, then
  `design_review`; Gate 6 = `verification`, then `verifier_review`; Gate 7 = `code_review`; Gate 8
  = `commit`; Gate 9 = `retro`.

| Flag | Does |
| --- | --- |
| `--note` | why the gate came out this way, in one line |
| `--story` | record against this story instead; must be in the backlog |
| `--security-sensitive` | the story touches a trust boundary, so the security review blocks. Set at the analysis gate; assumed true until set |
| `--real-run` | `needed` or `not-needed`: whether a person must run the story for real after it lands, as `## Real run` in `ANALYSIS.md` says. `sdlc gate analysis pass` only; optional (none recorded: never listed as owing a run) |

- **Pass:** refuses a pass that is not true (what each pass needs: [loop.md](loop.md)). A `fail`
  can always be recorded.
- **Reopening:** a `fail` sends every later gate back to pending and names them
  (`reopened: ...`; `--json` `reopened`). A gate that fails `loop.max_rework_rounds` times since a
  person last answered hands the story to a person as `sdlc escalate` would (`handed_over`
  in JSON).
- **`implementation pass`:** before recording, runs the configured `fmt_check`, `lint`, `build`,
  `test`, `coverage`, `mutation` (those set), in that order, at the root of the story's worktree.
  Each must exit 0; `coverage` and `mutation` must reach their thresholds. `fail` and `pending`
  run nothing, nor does a gate with none set.
  - stderr before each: `sdlc: running commands.<name> for <ID>'s implementation gate in <dir>;
    its output is put in <main>/.sdlc/stories/<ID>/implementation-run.log when the run ends`.
  - Output: `ran commands.fmt_check (0.009s), ... on tree <hash>`. `--json`: `commands`,
    `tree_hash`.
  - The pass records each command's name, exit status and time against the tree hash (the same
    measure reviews are stamped with). While `sdlc status --json` shows `commands.current`, the
    verifier and the landing use it and do not re-run. Recording the gate again clears it.
  - Commands share a new empty directory, `SDLC_RUN_DIR`, so `coverage` can read what `test` left.
  - A command that exits non-zero, misses its threshold or prints no figure: `SDLC-E0095`, gate
    recorded `fail` (counts towards `loop.max_rework_rounds`). The refusal names the first command
    that did not pass, the last 20 lines it printed, and `implementation-run.log`; begins `sdlc:
    commands.test ended with status 1 and did not pass, so the implementation gate is recorded as
    failed`.
  - A run that proves nothing records nothing and spends no rework round (also `SDLC-E0095`): a
    command that could not be started, one that wrote to a file of the tree, or a story that
    changed
    while it ran.
  - One run at a time per story: a second `gate implementation pass` or `sdlc freeze`, or one run
    from inside a command, is refused at once (`SDLC-E0006`). Other stories and `status` proceed.
  - The result is as configured from a line the rule could read; the hook refuses a command line
    that sets the environment (`commands-run-as-configured`). Not proof the environment was not
    chosen another way ([enforcement.md](enforcement.md) `Not held`).
- **`commit pass`:** records the story's commits and prints `committed on story/<ID> in
  <a>..<b>` (worktrees off: `landed in <a>..<b>`; somebody else's commit among the story's:
  `no range recorded`; the work is fine). A commit hash in `--note` must be one of those commits
  (`SDLC-E0049`).
- **`retro pass`:** the last gate; prints `Every gate on <ID> has passed. sdlc stop in
  .sdlc/worktrees/<ID> lands it on <trunk>.` A worktree story is done when `sdlc stop` lands it. A
  gate recorded `fail` after that puts the story back in progress.
- **`--real-run`:** records `real_run` in the gate record (`sdlc status --json` shows it). Refused
  with nothing recorded (`SDLC-E0034`) on any other gate or outcome, for another value, for
  `not-needed` once the record says `needed`, and once the commit gate has passed, except `needed`
  while a gate before commit has reopened a story that is not done. A session corrects `## Real
  run` towards `needed` only; recording Gate 2 again reopens the gates after it. A story analysed
  before this release has no `real_run`, so the verifier, or the human advocate at Gate 4 or 7,
  blocks it as missing: record Gate 2 again with `--real-run`, and record each reopened gate again
  on its standing reviews, with the reviewer who raised the finding asked again. A story whose
  commit gate passed earlier can record only `needed`, once a gate before commit has reopened it.
- **`verification pass`:** with `commands.run` set, refused (`SDLC-E0100`) until `VERIFICATION.md`
  has a `## Run` section naming a story acceptance criterion by id. `fail` is recorded anyway; with
  `commands.run` unset or empty nothing is asked.
- **Findings:** `verification pass` reads the design review's findings; `commit pass` the
  design and
  code reviews'. Refused while a finding is open (`SDLC-E0092`, names every one) until
  `sdlc finding close`. A finding referred to a person also holds the gate where the story has
  since changed its file (`SDLC-E0091`).
- **Refuses with:** `SDLC-E0013` unknown gate; `SDLC-E0014` unknown status; `SDLC-E0031` an earlier
  gate has not passed; `SDLC-E0100`; `SDLC-E0034` `--real-run` misuse; `SDLC-E0030` a reviewer
  blocks (names the arbiter where the gate went to one); `SDLC-E0095`; `SDLC-E0006`; `SDLC-E0068`
  `analysis pass` with no staffing recorded; `SDLC-E0092` / `SDLC-E0091`; `SDLC-E0080` commits add
  conflict markers; `SDLC-E0050` / `SDLC-E0048` another checkout or session holds the story.
- One stderr line when agents spent longer than `budget.gate_hours` at the gate; the decision is
  unchanged.

## `sdlc artifact`

Stores the documents a gate produces. Loop state is written by `sdlc`, not edited in place.
Subcommands: `list`, `write`, `diff`. Files are written only this way: an agent that edits one in
place is refused, the gate's own agent included.

## `sdlc artifact list`

- **Who:** anyone. **Usage:** `sdlc artifact list [--json]`. No flags.
- **Output:** per document its name, file in the story directory, gate that needs it, agent that
  writes it. JSON: `artifacts` (`name`, `file`, `gate`, `role`).

| Name | File | Gate | Written by |
| --- | --- | --- | --- |
| `analysis` | `ANALYSIS.md` | `analysis` | researcher |
| `threats` | `THREATS.md` | `analysis` | researcher |
| `test_plan` | `TEST-PLAN.md` | `tests_frozen` | sdet |
| `plan` | `PLAN.md` | `plan` | implementer |
| `verification` | `VERIFICATION.md` | `verification` | verifier |
| `retro` | `RETRO.md` | `retro` | bookkeeper |

## `sdlc artifact write`

- **Who:** the agent whose gate it is.
- **Usage:** `sdlc artifact write NAME [--file <path>] [--story <ID>] [--json]`; the document on
  stdin or `--file`.
- **Flags:** `--file` read from this path instead of stdin; `--story` store against this
  story (must
  be in the backlog).
- **Does:** stores under `.sdlc/stories/<ID>/`; prints `<ID>  <name>  <path> (<n> bytes)`. Writing
  again replaces it. Storing the plan also keeps that revision, named by its content hash, for
  `artifact diff`. Claude Code refuses a subagent's direct write of a report-like file name, so
  this is the only route.
- **Refuses with:** `SDLC-E0016` unknown name; `SDLC-E0017` empty document; `SDLC-E0019` over one
  megabyte (never cut short); `SDLC-E0011` no story being worked on and none named.

## `sdlc artifact diff`

Only `plan` is accepted: `sdlc artifact diff plan`.

- **Who:** a design reviewer asked to look again.
- **Usage:** `sdlc artifact diff plan --since <reviewer> [--json]`
- **Flags:** `--since` the design reviewer whose latest review the diff starts from. Required.
- **Does:** prints a unified diff (three lines of context) from the plan that review read to the
  current `PLAN.md`; each side named by its content hash. Records nothing: the reviewer still
  records a verdict on the plan as it now stands. Prints nothing, exit 0, where the plan is
  unchanged (the review is current). Every revision is kept, one per distinct plan, never removed;
  a project that commits `.sdlc/stories` commits them.
- **JSON:** `story`, `role`, `reviewed_subject`, `subject`, `diff`.
- **Refuses with:** `SDLC-E0084` the plan that review read cannot be given (revision not kept, or
  no design review yet): read the whole plan this round; `SDLC-E0005` no `PLAN.md`; `SDLC-E0016` a
  name other than `plan`; `SDLC-E0027` a `--since` naming no design reviewer.

## `sdlc codemap`

Group for `write`. A story worked in a worktree does not edit the root `CODEMAP.md`.

## `sdlc codemap write`

Stores the sections a story adds to `CODEMAP.md`, or replaces in it.

- **Who:** bookkeeper, at the retro, in the story's worktree.
- **Usage:** `sdlc codemap write [--json] < sections.md`. No flags of its own.
- **Format:** each section is a line that is exactly `<!-- sdlc:add -->` or
  `<!-- sdlc:replace -->`,
  then `## <heading>`, then at least one line of text. A replaced section takes the place of the
  section with that heading, deeper headings included; an added one goes at the end. Headings
  match without regard to case.
- **Does:** keeps the set for the story until `sdlc stop` lands it and puts it on trunk in its own
  commit. Writing again replaces it. Nothing in the working tree changes. The set lasts as long as
  the attempt: `sdlc release` drops it, and so does a start that begins the story afresh.
- **Output:** `Stored <n> sections for <ID>: adds "...", replaces "...". ...`. JSON: `story`,
  `sections`.
- **Refuses with:** `SDLC-E0078` (the set reaches trunk with no reviewer, so it is refused, never
  repaired): not starting with a directive, a body heading at the section's level or above, an open
  fenced block, a conflict marker, an empty section, a heading given twice, text that is not plain
  UTF-8 with line feeds; also a story with no worktree of its own (no stop lands it; the
  bookkeeper edits `CODEMAP.md` in place there). `SDLC-E0011` no story being worked on.

## `sdlc review`

Records what a reviewer concluded, stamped with what they reviewed, so a later change makes the
approval stale. Subcommands: `list`, `add`.

## `sdlc review list`

Shows which reviews each gate expects and where they stand: the quickest way to see why a gate
waits.

- **Who:** anyone. **Usage:** `sdlc review list [--gate <gate>] [--story <ID>] [--json]`
- **Flags:** `--gate` only this gate's reviews; `--story` for this story.
- **Output:** first line `Review policy: <path>` (or `no review policy`); then per expected
  review: gate, reviewer, kind, latest verdict.

| Reads | Means |
| --- | --- |
| `blocking` | must approve before the gate passes |
| `advisory` | only has to report |
| `on budget` | perf: blocks only when a performance budget in the contract is breached |
| `not reviewed` | the gate waits for this review |
| `left out by the staffing` | with its reason; the gate does not wait |
| `stale` | what was reviewed has changed; names what changed where it can (story fields, test files, plan sections, files of the work). A stale design review names the plan revision it read and `see sdlc artifact diff plan --since <role>` |
| `stands across a rebase (base <a> to <b>)` | the rebase left the change line for line as reviewed |
| `the gate has gone to <role>-arbiter, which reviews it next` | a reviewer blocked as often as allowed; its row still shows its own block until the arbiter reviews; then shows the arbiter's (`approve (by architect-arbiter, round 1)`) |
| `; pre-existing: F-2` | findings the reviewer marked pre-existing, from every round of that gate; text via `sdlc finding list` |

- **JSON:** `policy` (empty if none); `reviews`, each with `gate`, `role`, `blocking`, `verdict`,
  `round`, `pre_existing`; `left_out`, `reason`; `brought_back_by` (a reviewer a changed path
  brought back to the code review); `reviewed_subject` (plan hash, stale design review);
  `gone_to`; `reviewed_by` (arbiter's review); `changed` (stale); `carried` with `from`, `to`.

## `sdlc review add`

Records one reviewer's conclusion.

- **Who:** the reviewer, when it has finished. The document on stdin or `--file`.
- **Usage:** `sdlc review add GATE ROLE VERDICT [--file <path>] [--note <text>] [--important <n>]
  [--nits <n>] [--finding <text>]... [--needs-test-change <text>]... [--story <ID>] [--json]`
- **VERDICT:** `approve`, `block`, `note`. A blocking reviewer's approve is what lets the
  gate pass;
  a note is recorded and stands in no one's way. **ROLE:** the reviewer's name, or an instance's
  (`security-2`) where `team` seats more than one; once a gate has gone to an arbiter, the
  arbiter's (`architect-arbiter`, `security-2-arbiter`). Every round is kept.

| Flag | Does |
| --- | --- |
| `--file` | read the review from this path instead of stdin |
| `--note` | headline finding, one line |
| `--important` | how many important findings the review names |
| `--nits` | how many nits |
| `--finding` | one finding, `"<important\|nit> [pre-existing] [path]: <text>"`; once per finding the review counts; left out at 0 |
| `--needs-test-change` | a finding only a change to a frozen test fixes, same form as `--finding`, counted with the others. It only marks the finding: the loop has the test author correct the test and runs `sdlc refreeze`, asking a person only where that refuses |
| `--story` | record against this story instead; must be in the backlog |

- **Stores:** `.sdlc/stories/<ID>/reviews/<gate>-<role>-<round>.md`; prints `<ID>  <gate>  <role>
  <verdict> (round <n>)`.
- **A block needs an important finding:** `block` with no `--important`, or 0, records nothing
  (`SDLC-E0086`): nits only is an approve. Counts are the reviewer's own; negative, above 1,000,000
  or non-numeric: `SDLC-E0034`.
- **Findings:** `<important|nit>`, then a repo-root path where the finding is about one file, a
  colon, a space, the text. A line number after the path is fine. A path with a space is read as
  text. Single-quote values holding backticks, `$` or `"`. Numbered F-1, F-2 per gate and
  reviewer across all rounds. At `design_review` and `code_review` the findings listed must match
  the counts (as many important as `--important`, no more nits than `--nits`), or nothing is
  recorded (`SDLC-E0089`). Limits: a finding over 1,000 bytes, with a line break or an invisible
  character, or more than 100 findings: `SDLC-E0034`.
- **pre-existing:** a defect already there at the commit the story was cut from is marked straight
  after the importance: `"important pre-existing internal/session.go: the error is swallowed"` or
  with no path `"nit pre-existing: the names are long"`. A colon straight after the mark is taken
  off with it. The mark is kept apart from the text; `review list`, `finding list`, `status` and
  `log` show it, `trace` counts it, no gate reads it, and it lifts nothing: a pre-existing finding
  in a file the story changes is still fixed or declined with a reason (scout rule). A text whose
  first word is `pre-existing` is read as the mark: reword. Other spellings (`Pre-existing`,
  `pre_existing`, `preexisting`, a Unicode dash, a minus sign, a combining accent, punctuation
  after it other than a colon) and the mark given twice are refused (`SDLC-E0034`).
- **Stale:** a review is tied to what was in front of the reviewer: the story at `dor`, the plan at
  `design_review`, the working tree at `verifier_review` and `code_review`. A change makes it
  `stale`.
- **Too many rounds:** a block that stops the gate, recorded `loop.max_review_rounds` times by the
  same reviewer since a person last answered for the story (the agent's own `max_rounds` replaces
  the limit where set), sends the gate to the reviewer's arbiter: a fresh agent of the same kind
  that rules on the open findings. The command prints four explanatory lines; JSON has `arbiter`.
  From that block `review add` takes the arbiter at that gate and refuses the reviewer
  (`SDLC-E0027`); before it, the arbiter is the one refused. The arbiter is asked for one step
  above the reviewer. A disabled agent has no arbiter: its block at the limit hands the story to a
  person as `review_not_converging` (`handed_over`), as does the arbiter's own block at the limit.
- **Converging block:** a block that repeats none of the reviewer's earlier findings at that gate
  and names fewer important ones than its last block there does not count towards the limit. Prints
  `this block repeats none of <role>'s earlier findings ... so it does not count towards
  loop.max_review_rounds`; JSON `converging: true`, `compared` (`important`, `previous`).
- **Reviewer's turn again:** before the arbiter's first review, any answer a person gives the story
  starts the reviewer's count again (reviewer taken, arbiter refused until the limit comes
  round). From the arbiter's first review, only a person's answer to a `review_not_converging`
  hand-over raised by that reviewer or its arbiter at that gate does; an answer for another
  reviewer or gate, or `sdlc unfreeze`, does not (after an unfreeze the test reviewer's arbiter
  reviews the corrected tests).
- **Refuses with:** `SDLC-E0086`, `SDLC-E0089`, `SDLC-E0034` as above; `SDLC-E0027` a role not
  expected at the gate, the reviewer after an arbiter took over, or the arbiter before;
  `SDLC-E0093`
  a reviewer whose earlier findings an older `sdlc` dropped from the record: run again with its
  `--finding` flags.

## `sdlc finding`

Findings a review lists with `--finding` stay open until closed (fixed, declined with a reason, or
referred to a person with a reason). A design review's open finding stops the verification gate;
a design or code review's stops the commit gate. Subcommands: `list`, `close`.

## `sdlc finding list`

Reads one reviewer's findings of one gate, in every round, and nothing else.

- **Who:** anyone (a reviewer asked to look again reads its own).
- **Usage:** `sdlc finding list --gate <gate> --role <role> [--story <ID>] [--json]`

| Flag | Does |
| --- | --- |
| `--gate` | gate whose findings to list. Required |
| `--role` | name the review is recorded under (`security-2`, `architect-arbiter`). Required |
| `--story` | for this story instead of the one being worked on |

- **Output:** `finding  <gate> <role> F-<n> <state>, <importance>[, pre-existing][, path]: <text>
  [; reason: ...]` in the order recorded; a line holds the latest closing and `(closed 2 times)` or
  more where closed again. A reviewer with none: `<ID>  <gate> <role> has listed no finding`.
- **JSON:** `ok`, `story`, `gate`, `role`, `findings` (as `status --json`; every closing under
  `closings`; `pre_existing` true on a marked one; an empty array if none).
- A disabled or staffed-out reviewer can still be read, and so can any instance number whether or
  not the team seats it (the record keeps the findings of a seat the team no longer has): check a
  number you typed before reading an empty list as nothing found.
- **Refuses with:** `SDLC-E0034` `--gate` or `--role` missing; `SDLC-E0013` no such gate;
  `SDLC-E0027` the gate has no reviewer of that name, as the record has it; `SDLC-E0009` `--story`
  not in the backlog; `SDLC-E0011` no `--story` and none being worked on.

## `sdlc finding close`

Closes one finding on the story being worked on.

- **Who:** agent (the session), once the finding is dealt with.
- **Usage:** `sdlc finding close GATE ROLE F-N (--fixed | --declined | --referred) [--reason
  <text>] [--json]`. ROLE is the name the review was recorded under.

| Flag | Does |
| --- | --- |
| `--fixed` | fixed in the story |
| `--declined` | declined, with `--reason` |
| `--referred` | outside the story's files, cannot wait, goes to a person, with `--reason` |
| `--reason` | why, one line |

- **Exactly one** of the three closings. Closing again replaces the earlier closing as the
  finding's state; both stay on the record. The reason must not contain `$`, backticks or double
  quotes (the shell expands them).
- **Output:** `<ID>  <gate> <role> F-<n>  <state>; <k> finding(s) of design_review or code_review
  still open: <first>`. A referral is read by a person when the story ends (`status`, `log`).
- **Maturity decline:** a decline whose reason starts `maturity: <level>` where the level is the
  story's own (below `production`) is written to `HARDENING.md` and prints that the review's block
  is lifted once every important finding it lists is declined so (`... is lifted once every other
  important finding it lists is declined so` while others remain; says so where the review did not
  block). A decline for maturity never lifts: security's block on a security-sensitive story, the
  verifier's block, a block at `tests_frozen`; the line names it and says it stops the gate until
  that reviewer reviews again. Another level, or a story at `production`: an ordinary decline.
- **JSON:** `closing` with `at`, `as`, `reason`, `session` (the Claude Code session; the record is
  tracked, so the id goes into history).
- **Refuses with:** `SDLC-E0090` `--declined` or `--referred` without a reason; `SDLC-E0091`
  `--referred` on a finding in a file the story changes (fix it or decline with a reason);
  `SDLC-E0034` a reason over 1,000 bytes or over one line.

## `sdlc decide`

Records an implementation decision the loop made, and why. A product decision is a person's:
`sdlc escalate`.

- **Who:** agent (the session or the deciding agent).
- **Usage:** `sdlc decide <ID> --question <q> --option <o> --option <o>... --chosen <o>
  --reason <r>
  --by <agent> [--json]`

| Flag | Does |
| --- | --- |
| `--question` | what was decided, as a question |
| `--option` | one option weighed; once each; at least two, at most ten, no two the same |
| `--chosen` | the option chosen, word for word as one `--option` |
| `--reason` | why |
| `--by` | the agent whose recommendation or ruling was applied: an agent (`researcher`), an instance (`security-2`) or an arbiter (`architect-arbiter`); never a person; the loop takes it on trust |

- Every flag required; each value one line of at most 1,000 bytes.
- **Does:** adds a `decision` event to the story's record and rewrites
  `.sdlc/stories/<ID>/DECISIONS.md`
  from it, every decision under its number, in order. Prints `<ID>  <gate>  D-<n> by <agent>
  recorded in <path>`. Listed by `sdlc log` (`decided`), counted by `sdlc status` (`Decisions:`,
  `decisions_unread`) until `sdlc ack` covers the story's commit, and by `sdlc trace --all`.
- Changes no gate, review, freeze, staffing or approval and answers nothing a person was asked; can
  be recorded while a story waits and it still waits. The same command twice records two
  decisions. A refusal records nothing.
- **JSON:** `story`, `gate`, `by`, `number`, `path`.
- **Exit:** 0 recorded; 1 refused.
- **Refuses with:** `SDLC-E0094` a flag missing or blank, a value over 1,000 bytes or with a line
  break or invisible character, fewer than two or more than ten options, a repeated option,
  `--chosen` not one of the options, `--by` no agent the loop knows, or the person's `sdlc ack`
  already covers the story's commit (record it on the story under way and name the other story in
  `--question`); `SDLC-E0009` / `SDLC-E0011` no such story or never started; `SDLC-E0050` another
  checkout holds it.

## `sdlc staffing`

Records, for one story, which agents it needs and the model and effort each is asked for. A gate
waits only for the reviewers the story needs. On unless `team.agents.project-manager.enabled` is
false: then there is no staffing, `set`, `amend` and `assign` are refused (`SDLC-E0067`), and every
enabled agent takes part in every story. What is recorded is what was asked for; the
environment can
override model and effort. `sdlc staffing` alone prints its commands: `show`, `set`, `amend`,
`assign`.

## `sdlc staffing show`

- **Who:** anyone. **Usage:**
  `sdlc staffing show [--gate <gate>] [--story <ID>] [--brief] [--json]`

| Flag | Does |
| --- | --- |
| `--gate` | who to delegate to at this gate instead of the one the story is at |
| `--story` | for this story instead of the one being worked on |
| `--brief` | with `--json`, only `ok`, `story`, `gate`, `at_gate`, `by_hand`; without `--json`: `SDLC-E0034` |

- **Output:** `<ID>  staffing, at <gate>`; `maturity`; the models and efforts allowed, lowest
  first; per agent what it is asked for (`, a person chose` where assigned) with the need reason
  and the model/effort reason, or `left out` with its reason; then each amendment (when, change,
  reason, by).
- **JSON:** `maturity`; `agents` rows (`needed`, `reason`, `asked_model`, `asked_effort`,
  `asked_reason`, `set_by` where `assign` wrote it); `at_gate` (who to delegate to at the gate: the
  gate's agent and each reviewer it waits for, a reviewer a changed path brought back
  included, with
  what each is asked for); `amendments` (`at`, `agent`, `change`, `reason`, `by`; `step` for a
  project-manager amendment: `check`, `effort`, `model`, or `lower` for one that lowers and raises
  nothing the order judges; a raise the order does not judge has no `step` on its own; bringing an
  agent back has none; one that left an agent out has `had_model`, `had_effort`). `by_hand` only
  where the gate's work is a person's.
- **Arbiter:** where a gate has gone to an arbiter, `--gate` lists the arbiter in the reviewer's
  place, asked for one step above: the next effort in `team.efforts`, or the next model in
  `team.models` where the effort is already highest.
- Before a staffing is recorded: `SDLC-E0068`. Project manager off: exit 0, says there is no
  staffing.

## `sdlc staffing set`

Records the story's staffing.

- **Who:** `project-manager`, once, when the story is found ready.
- **Usage:** `sdlc staffing set [--file <path>] [--story <ID>] [--json] < staffing.json`

| Flag | Does |
| --- | --- |
| `--file` | read the staffing from this path instead of stdin |
| `--story` | the story being worked on; the only one a staffing is recorded for |

- **Document:**
  `{"agents": [{"agent": "<name>", "needed": <bool>, "reason": "..."}, ...]}`. One row
  for every enabled agent (project manager included; each instance of a reviewer `team` seats more
  than once), each once. An agent the story needs also has `asked_model`, `asked_effort`,
  `asked_reason`. An agent the project turned off needs no row. Nothing else is read.
- `sdlc gate analysis pass` waits for a staffing while the project manager is enabled.
- **Prints:** `<ID>  staffing recorded: <n> agents needed, <m> left out`.
- **Refuses with:** `SDLC-E0069` an agent left out of the document, named twice, no reason, or a
  staffing already recorded; `SDLC-E0070` leaving out an agent never left out (one that does a
  gate's work, the verifier, the code reviewer, security on a security-sensitive story);
  `SDLC-E0071` a model or effort outside the project's lists, or below the agent's lowest;
  `SDLC-E0072` disagreeing with what a person assigned.

## `sdlc staffing amend`

Changes one agent of a recorded staffing, with the reason.

- **Who:** `project-manager`, when the analysis is recorded and whenever an agent's work fell short
  or the work turned out other than expected.
- **Usage:** `sdlc staffing amend AGENT [--needed | --left-out] [--model <m>] [--effort <e>]
  --reason <why> [--story <ID>] [--json]`. AGENT may be an instance (`security-2`).

| Flag | Does |
| --- | --- |
| `--needed` | the story needs the agent after all; give `--model` and `--effort` |
| `--left-out` | the story does not need the agent |
| `--model` | model to ask for, one of `team.models` |
| `--effort` | effort to ask for, one of `team.efforts` |
| `--reason` | why, from what happened or what the work is. Required |
| `--story` | the story being worked on; the only one amended |

- **The order** (the first word of the reason names the step; `staffing show` lists the step worked
  out from what changed): `check` (reason starts `check`, no other flag: model and effort stay;
  the agent gets that check in its next brief), `effort` (one step up `team.efforts`, no
  higher than
  `team.effort_ceiling`), then `model` (one step up `team.models`, effort kept or one step lower).
  Refused: a raise of more than one step up either list, of both at once, or of effort past the
  ceiling (`SDLC-E0099`; the message spells the command for the one step it would take, or for
  taking the agent up to a `lowest` raised mid-story, or says no raise is left and a person raises
  the agent). It does not check `check` or `effort` was tried before `model`. A lowering is not
  limited; neither is what a person assigns.
- An agent an amendment left out is judged, when brought back with `--needed`, against what it was
  last asked for; one the staffing left out is not.
- A passed gate stays passed when a reviewer is brought in: it is waited for from the next gate it
  reviews, or at the commit gate when brought in after the code review passed.
- Held to everything `staffing set` is. What a person assigned is not amended. A reviewer whose
  latest review is a block at a gate that has not passed cannot be left out (`SDLC-E0073`).
- **Prints:** `<ID>  staffing amended: <agent>: <old> -> <new>`. Kept with when and why;
  `staffing show` and `log` print it.

## `sdlc staffing assign`

Pins the model or effort an agent is asked for on one story.

- **Who:** person only, in their own terminal outside Claude Code (refused wherever a Claude Code
  session id is set: `SDLC-E0074`; and in any process Claude Code started: `SDLC-E0079`).
  `/sdlc:assign` runs it.
- **Usage:** `sdlc staffing assign AGENT [--model <m>] [--effort <e>] --reason <why> [--story <ID>]
  [--json]`

| Flag | Does |
| --- | --- |
| `--model` | model to ask for, one of `team.models` |
| `--effort` | effort to ask for, one of `team.efforts` |
| `--reason` | why. Required |
| `--story` | a story that has been started, instead of the one being worked on |

- **Does:** the agent is needed at every gate it has a part in, and no staffing or
  amendment changes
  what was assigned; running it again changes it. Before a staffing is recorded, or for an
  agent the
  staffing leaves out, give both `--model` and `--effort`. Held to the project's limits; cannot
  leave an agent out. Records `set_by` person.
- **Prints:** `<ID>  assigned by a person: <agent>: <old> -> <new>`.
- **Refuses with:** `SDLC-E0074`, `SDLC-E0079`; `SDLC-E0071` a model or effort outside the lists;
  `SDLC-E0067` project manager off.

## `sdlc team`

Reports what happened to an agent of the team. The team itself is the `team` section of
`.sdlc/config.json`, edited by a person. One subcommand: `failure`.

## `sdlc team failure`

Records that a run of an agent failed at the gate the story is at (nothing usable, or broke off).

- **Who:** agent (the session).
- **Usage:** `sdlc team failure AGENT --reason <text> [--json]`
- **Flags:** `--reason` what went wrong with the run, in a sentence. Required.
- **Does:** the session runs the agent again while `team.retries` allows; the failure after that
  hands the story to a person (`handed_over` in JSON). The count is the agent's at that gate
  since a
  person last decided on the story. With `team.retries` 2, the third failure hands over. Records
  nothing else: no gate, review, staffing or freeze changes; no other agent substitutes.
- **Prints:** `<ID>  <gate>  <agent> failed: <n> failure(s) at this gate, and a person is asked at
  <m>; run it again`, then the reason.
- **JSON:** `story`, `agent`, `gate`, `failures`, `handed_over`.

## `sdlc freeze`

Locks the acceptance tests by content, so the implementer cannot change them.

- **Who:** agent (the session, at Gate 3), after the tests are written and the test reviewer has
  approved them. Refused to: implementer.
- **Usage:** `sdlc freeze [--json]`. No flags of its own.
- **Freezes:** every file `paths.tests` calls a test; afterwards any agent other than the
  test author
  is refused a change to them. A correction by the test author counts only once `sdlc refreeze`
  takes it; only a person lifts the freeze (`sdlc unfreeze`).
- **Prints:** `<ID>  <n> test file(s) frozen`, the files, and a last line on the run.
- **Waits for the test reviewer:** refuses (`SDLC-E0029`: `the freeze waits for the test
  reviewer's review of the tests as they are`) until the reviewer approves the files as they are. A
  test changed, added or renamed after the approval makes it stale. Where the tests have gone to
  `test-reviewer-arbiter`, its review is read in the test reviewer's place and the refusal
  names it.

| Test reviewer is | The freeze |
| --- | --- |
| staffed, or the staffing does not mention it, or the project manager is off | waits for its approval |
| left out by the staffing, or disabled in `team` | waits for no review |
| advisory (`can_block` false) | waits only until it has reviewed |

- **Freeze check:** where `commands.freeze_check` is set, runs it from the repository root first,
  with the new or changed test files in `SDLC_FREEZE_FILES`, one per line. Takes the freeze only if
  it exits 0 and leaves every test file as found. Otherwise refuses with the last 40 lines
  (`SDLC-E0085`); the test author corrects the files named and runs again; no person needed.
- **New tests must fail:** a story's first freeze runs `commands.test_files` over the new
  and changed
  test files from the repo root, with `SDLC_TEST_FILES` naming a file that lists them (empty:
  the whole of `commands.test`; neither set: nothing is run). One stderr line names the command
  and its output file; everything the run printed is in `.sdlc/stories/<ID>/freeze-run.log`.

| Run | Freeze |
| --- | --- |
| fails | taken; `--json` `run` |
| passes, after a person's unfreeze that came after the implementation gate | taken; last line names the files and says they pass against code written before them; `--json` `passed` |
| passes, anywhere else | refused: those tests test nothing yet (`SDLC-E0085`) |
| could not run (e.g. program not found) | refused; a person puts it right |
| changes a test file | refused |

A taken first freeze proves only that the command exited non-zero, not why (a runner that
found no tests, or a wrong `commands.test_files`, exits non-zero too). The test author's run and
the test reviewer show each test failing for the right reason. A freeze after the implementation
gate proves nothing about failing; the test reviewer's reading is the check.

- **After an unfreeze:** the next freeze runs only test files added or changed since the
  freeze that
  was lifted, among those changed since the story's cut; with no record of what was lifted
  (a freeze
  that went missing), every test file changed since the cut. A run that passes is taken where the
  implementation gate was recorded (pass or fail) since the cut and before the latest
  unfreeze, with
  no `pending` for it between that outcome and the unfreeze. Rows added after the code cannot be
  seen to fail, so the test reviewer judges them; with none staffed, nothing does. Otherwise a
  passing run is refused, and a first freeze always is. The record keeps the same note with the
  freeze, after the unfreeze and its reason.
- **Adding files later:** with `freeze.allow_new_test_files` on, running `sdlc freeze` again adds
  test files written since, provided no frozen one changed, and lists them (`added` in JSON). The
  test reviewer reads the added files first, the freeze check runs again, the new tests are not run
  a second time.
- **Refuses with:** `SDLC-E0022` already frozen; `SDLC-E0024` `paths.tests` names nothing
  to freeze;
  `SDLC-E0025` a freeze was taken and has gone missing without being lifted (lift with `sdlc
  unfreeze --reason`, then freeze again); `SDLC-E0029` the test reviewer has not approved as the
  tests are; `SDLC-E0030` the test reviewer or its arbiter blocked; `SDLC-E0085` freeze check
  fails or changes a test file, new tests pass where no implementation gate preceded the unfreeze,
  could not be run, or the run changed a test file; `SDLC-E0006` the story's commands are already
  running.

## `sdlc refreeze`

Takes a fresh test author's correction of the frozen tests into the freeze, without a person.

- **Who:** agent (the session), after the test author corrected the tests and the test reviewer
  approved them. Refused to: implementer (rule `implementer-does-not-refreeze`).
- **Usage:** `sdlc refreeze <ID> --reason <text> [--json]`
- **Flags:** `--reason` the findings the correction answers, one line, at most 1000 bytes, no line
  break, control or invisible character. Required.
- **Takes it only where all hold:**
  - **(a)** the acceptance criteria are byte for byte as the freeze took them. A freeze from a
    release older than this command kept no copy: refused; lift that freeze and freeze again.
  - **(b)** the changed and new test files still fail at the commit the story was cut from: run
    once with `commands.test_files` (or `commands.test` if empty) in a scratch worktree of
    that commit
    in the temporary directory, every test file the freeze is to hold copied in; judged by exit
    status alone (another test, or a non-test reason such as a build error, can be what fails; the
    log shows which, and the test reviewer stands for the rest). A run that passes, or could not
    run, is refused; status above 128 (a signal) and a log that no longer holds the output count as
    could not run. `commands.freeze_check`, where set, runs first over changed and new files.
  - **(c)** every frozen test is still there by name, as `paths.tests.name_pattern` reads names. A
    test may move file; none may be removed or renamed. `name_pattern` empty: every correction
    refused here. A frozen file in which the pattern finds no name is held only against deletion.
  - **(d)** every test reviewer staffed for the story, or its arbiter, approves the tests as they
    now are.
  - **(e)** fewer corrections than `freeze.max_corrections` (3 if unset).
- Needs a story begun in a worktree of its own (the cut commit is where (b) runs): with
  `git.worktrees` false every correction is refused and goes to a person.
- **A refusal** names every failed condition and writes nothing. Where (a), (c), (d) or (e) failed,
  (b) is not run and says so. The fix says who acts next: the test author changes what the message
  names and the loop runs it once more, or the story goes to a person with `sdlc escalate
  frozen_test_wrong --message "..."`. With no freeze standing: `<ID> has no freeze standing,
  so there
  is no freeze to correct`.
- **Accepted:** prints the story, the correction's number, the files taken, the gates reopened.
  `--json`: `ok`, `story`, `files`, `count`, `reopened`. The new freeze holds the corrected
  files and
  keeps the first freeze's copy of the criteria. The story goes back to Gate 3 as after `sdlc
  unfreeze`. The record gets a `refreeze` event and a decision by `sdet` (open findings
  answered, the
  reason, what each condition found, the run's exit status, files), shown in `DECISIONS.md`
  and, once
  landed, `sdlc log`. `log` does not show the text replaced: read the diff of the files named.
- **Logs:** one stderr line names the command; output in `.sdlc/stories/<ID>/refreeze-run.log`; an
  accepted correction keeps it as `refreeze-<n>.log` (head: every file taken with old and new
  SHA-256), and the record holds that log's SHA-256. A later run never overwrites it.
- **Not guaranteed:** two agents other than the implementer, the test author and the test reviewer,
  could loosen a test against its criterion between them; the log and the diff show it
  ([enforcement.md](enforcement.md) `Not held`).
- **Refuses with:** `SDLC-E0026` no `--reason`; `SDLC-E0011` no story being worked on; `SDLC-E0097`
  `--reason` too long or with a line break, control or invisible character; a condition (a) to (e)
  failed, no freeze stands, nothing changed, run inside a command sdlc runs; the story's commands
  already running.

## `sdlc escalate`

Hands the story to a person and ends the iteration.

- **Who:** agent (the session), when it needs a decision it should not make.
- **Usage:** `sdlc escalate <type> --message <text> [--json]`
- **Flags:** `--message` what the person is asked to decide. Required.
- **Type:** one word for the kind of question, such as `pre_commit_approval`, `spec_unclear`,
  `loop_stalled`, `product_decision`, `design_decision`, `frozen_test_wrong` or
  `review_not_converging`. [situations.md](situations.md) lists when each is used.
- **Does:** records the question on the story, bound to the work as it stands. The story becomes
  `awaiting_human` and the iteration ends; `sdlc status` lists it as waiting; `sdlc start` refuses
  it (`SDLC-E0036`) until a person answers with `sdlc approve`. In its own worktree the story is
  held there, so a bare `sdlc start` in the main checkout passes over it; with worktrees
  off, nothing
  else starts in that checkout until answered.
- **`product_decision`:** the one escalation Gate 2 makes for a story's product decisions; carries
  every product question, each with two or three options and a recommendation, so a person answers
  all at once. `spec_unclear` and `design_decision` are for a product decision too. An
  implementation decision is never escalated: `sdlc decide`.
- **Prints:** `<ID>  waiting for a person: <type>`, the message, `The iteration has ended. ...` and
  how to answer (`/sdlc:approve <ID>`, `sdlc approve <ID> --reject "why"`).

## `sdlc sandbox`

Gives an agent a repository of its own to prototype, reproduce or compare in, and prints its path.

- **Who:** any agent of the story, from the story's worktree (the checkout that holds it). A
  subagent makes no repository any other way; the spellings the hook refuses are in
  [`repository-of-its-own`](enforcement.md#repository-of-its-own) (`SDLC-E0101`).
- **Usage:** `sdlc sandbox --agent NAME [--at base|now] [--json]`

| Flag | Does |
| --- | --- |
| `--agent` | the agent's role as its brief names it, such as `sdet`, or `security-2` for a second run. Required. A leading `sdlc:` or `sdlc-` is taken off and the name is lower-cased |
| `--at` | `now` (default): the story's worktree as it is, uncommitted changes included. `base`: the commit the story was started from |

- **Does:** a clone sharing the repository's objects at `.git/sdlc/sandboxes/<ID>/<agent>` in the
  repository's git directory (outside every checkout), with no remote and `core.fsmonitor` off.
  One sandbox per agent per story. Every call makes it afresh at the state asked for and drops
  whatever the agent left in it, so an agent calls it once a round and keeps the path.
- **Prints:** the path, e.g. `/home/<user>/src/billing/.git/sdlc/sandboxes/AUTH-4/sdet`. JSON:
  `agent`, `path`.
- **In the sandbox:** the agent may write, commit, branch, reset, stash and check out (see
  [enforcement.md](enforcement.md#repository-of-its-own)). It makes no repository inside it.
- **Lifetime:** `sdlc status` lists it (`sandbox  <agent>  <path>`). The landing removes the
  story's sandboxes with its worktree; `sdlc release` removes them and keeps the worktree; the
  next `sdlc start` removes those of a dropped story no checkout holds. One that cannot be
  removed is logged, and `sdlc doctor` lists it with the line that removes it.
- **Inside a sandbox:** every `sdlc` command that reads or changes the loop's state, `status` and
  `doctor` included, is refused and sent to the checkout that holds the story (`SDLC-E0050`): a
  reading there would be a false one. `sdlc version` runs.

| It refuses when | Code |
| --- | --- |
| no `--agent`; the name could not be a story id; the name is a Windows device name (`con`, `prn`, `aux`, `nul`, `com1` to `com9`, `lpt1` to `lpt9`, any case, with or without an extension); `--at` neither `base` nor `now` | `SDLC-E0034` |
| this checkout holds no story, or not the one being worked | `SDLC-E0011` |
| `--at base` for a story whose record names no base | `SDLC-E0034` |
| no git repository to make it from | `SDLC-E0001` |
| the directory could not be made, or a directory on the way is a link | `SDLC-E0006` |
| run inside a sandbox | `SDLC-E0050` |

## `sdlc hook`

`sdlc hook EVENT` is what the plugin runs on every tool call. Claude Code runs it; nobody types it.
Its stdout is JSON Claude Code parses; it fails open on its own bugs (`{"continue":true}`). Rules:
[enforcement.md](enforcement.md).

## `sdlc approve`

Answers an escalation, or records a landed story's real run.

- **Who:** person only. Refused from a tool call in every session of a project set up for the loop,
  whether or not a story waits (`SDLC-E0079`). `/sdlc:approve` runs it.
- **Usage:** `sdlc approve [story] [--reject <why>] [--unfreeze --reason <why>] [--ran <text>]
  [--json]`

| Flag | Does |
| --- | --- |
| `--reject` | send the work back instead, saying why (required text; whoever works next reads it) |
| `--unfreeze` | approve, start the story again and lift its freeze, in that order, in one act |
| `--reason` | with `--unfreeze`, why the tests have to change, one line. Refused without `--unfreeze`, nothing recorded |
| `--ran` | record a landed story's real run: what you ran and what it showed. Kept as `real_run` in `gate-record.json`: never put a secret in it |

- **Approve:** name the story. Without an id it answers for the story being worked on, and an
  escalation ends the iteration so there is none (`SDLC-E0011`). The answer goes on the record with
  the tree it was given for; the story returns to `in_progress`; `sdlc start` picks it up. Prints
  `<ID>  approved (<type>)`.
- **`--unfreeze`:** for a frozen test that is wrong: approve, start, lift the freeze, each its own
  save in that order, so the story is never unfrozen while unapproved. Where a step after the first
  fails it says what was done and the commands left to run in that checkout: `sdlc start <ID>` then
  `sdlc unfreeze --reason ...` where starting failed; `sdlc unfreeze --reason ...` alone where
  lifting failed. `/sdlc:next` then resumes at Gate 3.
- **`--ran`:** a story whose Gate 2 recorded `--real-run needed` owes a run by a person once landed
  (named under `## Real run` in `ANALYSIS.md`). Prints `<ID>  real run recorded: <text>`; the story
  leaves the `owed runs:` line of `status` and `trace --all`. Backlog status unchanged; the
  story under
  way is untouched. A failing run is recorded the same way (the repair is a new story). Recorded
  once, on a story that landed and owes one. Line breaks print as `\n`; text kept as typed. JSON:
  `ok`, `story`, `ran`. Refused (`SDLC-E0034`) without an id, with no text, or with `--reject`,
  `--unfreeze` or `--reason`; `SDLC-E0035` on a story that has not landed, owes no run, or
  whose run
  is recorded.
- **Covers:** once a story is committed in its worktree, the answer records the commit the
  branch is
  at. Where the story pauses before the commit (tier or touched path), an approving answer prints
  that commit and says so when it is not the one the story was held to before.
- **`work_by_hand`:** where the gate's work belongs to an agent the project turned off, approving
  does not do the work: `approve` says which gate is open; record it with `sdlc gate <gate> pass
  --story <ID>` after doing it by hand. Neither that answer nor one after an agent failed stands in
  for the pause before the commit; a story that pauses is still asked, and `approve` says so
  (or that
  the question may still be asked, where it cannot tell from where it runs).
- **Refuses with:** `SDLC-E0035` nothing waiting for a decision, or `--ran` as above; `SDLC-E0034`
  `--ran` misuse, `--reject` with no reason; `SDLC-E0050` another checkout holds the story (run it
  there); `SDLC-E0079` run in a process Claude Code started.

## `sdlc unfreeze`

Lifts the freeze on a story's tests, on the record.

- **Who:** person only (`SDLC-E0079` otherwise). `/sdlc:unfreeze` runs it.
- **Usage:** `sdlc unfreeze --reason <why> [--json]`
- **Flags:** `--reason` why the frozen tests have to change. Required.
- **Does:** run in the checkout that holds the story. `tests_frozen` and every gate passed
  after it go
  back to pending with the reason as their note; prints `<ID>  freeze lifted on <n> test files`,
  the reason and `reopened: ...` (also `--json`). Works on the story being worked on: after an
  escalation (which ends the iteration), `sdlc approve <ID>` and `sdlc start <ID>` first.
- **What the next freeze takes:** see `sdlc freeze` "After an unfreeze". A passing run is
  taken only
  where the implementation gate was recorded (pass, fail, or pending with a note beginning
  "reopened") since the story's cut and before this unfreeze. Check the plain `sdlc status`
  (`--json` gives no gate's note). `implementation` shown `pass`, `fail`, or `pending` with a note
  beginning "reopened": yes, with two exceptions below; `pending` with another note, or not listed:
  no.
- **Two cases that look like yes but are refused (`SDLC-E0085`, the safe outcome):** a `pending` a
  session recorded with a note beginning "reopened"; an earlier attempt's outcome still shown after
  the story was begun afresh from a new cut.
- **Before lifting where the code is written** (a test wrong at Gate 5): record the implementation
  outcome first with `sdlc gate implementation fail --note "<why>"` (a `fail` runs none of the
  commands), whatever `status` shows. If this attempt had no outcome before the unfreeze, one
  recorded after counts for nothing: the corrected test, which passes against the code, is refused
  (`SDLC-E0085`), and with no freeze standing there is none to lift again. To recover: record the
  gate, put the test files back as the lifted freeze held them (move aside any added since), run
  `sdlc freeze`, lift again with `sdlc unfreeze`.
- **Refuses with:** `SDLC-E0026` no `--reason`; `SDLC-E0023` no freeze to lift, or it belongs to
  another story; `SDLC-E0011` no iteration running; `SDLC-E0079`.

## `sdlc ack`

Marks how far a person has read the log.

- **Who:** person only (`SDLC-E0079` otherwise). `/sdlc:ack` runs it.
- **Usage:** `sdlc ack --through <commit> [--json]`
- **Flags:** `--through` the commit read up to: `HEAD`, or one in its history. Required; no
  default.
- **Does:** the next `sdlc log` starts after that commit; the decisions of stories up to it stop
  counting as unread in `status`. Writes only `.sdlc/state/acknowledged`: a note of how far the
  person has read in this clone, left uncommitted (committing it makes `doctor` report a `story
  worktrees` problem and no story can land until it is taken out).
- **Prints:** `Acknowledged through <hash>. sdlc log starts after it.` A commit before the previous
  one is allowed, and the output says the log lists the stories in between again. JSON: `through`,
  `previous` (full commits), `back` (true when moved backwards).
- **Refuses with:** `SDLC-E0034` missing `--through`, a commit git cannot read, or one not on this
  branch; `SDLC-E0079`.

## `sdlc release`

Lets a story go from the checkout holding it, so any checkout can start it.

- **Who:** person only (`SDLC-E0079` otherwise). `/sdlc:release` runs it.
- **Usage:** `sdlc release STORY --reason <why> [--json]`
- **Flags:** `--reason` why the story is moving to another checkout. Required; goes on the record.
- **Does:** nothing is moved: what the old checkout did not commit stays there, and so does
  a freeze
  (a checkout that picks the story up without one: `sdlc unfreeze --reason ...` lifts it and `sdlc
  freeze` takes it again). The sections of `CODEMAP.md` stored for the story are dropped, and its
  [sandboxes](#sdlc-sandbox) removed; the worktree is kept. Then
  `sdlc start <ID>` picks it up in any checkout. A story nothing holds: prints
  `Nothing to release`,
  changes nothing, not an error. JSON: `story`, `checkout`.
- **Refuses with:** `SDLC-E0026` no `--reason`; `SDLC-E0012` an iteration is running on the story
  (run `sdlc stop` in that checkout first); `SDLC-E0079`.

## `sdlc promote`

Raises a done story's maturity so it is worked again from Gate 1.

- **Who:** person only (`SDLC-E0079` otherwise). `/sdlc:promote` runs it.
- **Usage:** `sdlc promote ID MATURITY [--json]`. MATURITY: `mvp` or `production`, above
  the level the
  story was done at (`poc` to `mvp` or `production`, `mvp` to `production`). No flags of its own.
- **Does:** in one write sets the story's `maturity` in the backlog and its status to
  `ready`. Moves
  the record the story was done with, and everything else of that iteration, into
  `.sdlc/stories/<ID>/<level>/` (named for the level it was done at), where `log` and `trace` still
  read it. `HARDENING.md` stays; the next Gate 2 turns its entries into proposed criteria (a
  `carried` line appears only where the story has one). Changes nothing else: the `Experimental
  (maturity: <level>)` mark in documentation is the story's to take out.
- A promote stopped part way is finished by running it again (it reads the kept record, which still
  holds the level the backlog says the story was done at). Nothing changes on a refusal,
  except where
  a move fails part way.
- **Prints:** `<ID>  maturity <from> -> <to>, status ready: ...`, `kept
  .sdlc/stories/<ID>/<level>/
  ...`, `carried  ...`. JSON: `story`, `from`, `to`, `status`, `kept`, `carried`.
- **Refuses with:** `SDLC-E0096` the story is not done, its record has gates left, this
  checkout holds
  no record of it; it owes a real run (record it first with `sdlc approve <ID> --ran "<...>"`, then
  promote; a run the raise makes moot is recorded saying so); the maturity is not above the one it
  was done at (no command lowers one) or is not `poc`, `mvp` or `production`; `SDLC-E0009` no such
  story; `SDLC-E0006` a link or file stands where the record is to be kept; `SDLC-E0079`.

## `sdlc remap`

Puts a landed story's kept change to `CODEMAP.md` on trunk, or drops it.

- **Who:** person only (`SDLC-E0079` otherwise). `/sdlc:remap` runs it. `sdlc remap --help` is
  refused in a session as the command is; `sdlc help remap` prints the help.
- **Usage:** `sdlc remap STORY [--replace | --drop] [--json]`. Needed only after a stop warned with
  `SDLC-E0076`: the story landed and its stored sections did not go into the map.

| Flag | Does |
| --- | --- |
| `--replace` | put the kept sections over whatever trunk's map holds under their headings (what trunk held stays in history) |
| `--drop` | discard the kept change and commit nothing (after editing `CODEMAP.md` yourself, or when no longer wanted) |

- **Plain form:** makes the change `stop` would have made: one commit of `CODEMAP.md`
  alone, only where
  every section still applies. Refuses with `SDLC-E0076` again naming each section that does not
  apply (an added one whose heading trunk's map now has; a replaced one whose text on trunk changed
  since the bookkeeper read it); nothing committed, the change stays kept however often it is run.
  Where something else was in the way (e.g. uncommitted changes to `CODEMAP.md` in the
  checkout that
  has trunk checked out), put that right and run the plain form: `--replace` does not help and
  `--drop` discards the change.
- Read the kept change first: the warning prints the file's full path, the commit is made from it,
  nobody reviewed it. The commit is made by `sdlc`, unsigned, runs no repository hook, and its
  message says no reviewer read it. It moves trunk (a story held in a checkout of trunk then has to
  take it in before landing).
- `/sdlc:remap` first waits for another story's landing; Claude Code gives a slash command 60
  seconds, so after a long landing the model may say the command did not run (true): type it again.
- **Prints:** `CODEMAP.md on <trunk> is up to date at <hash>, in a commit of its own after the
  story's (adds "...", replaces "...")`. JSON: `story`, `codemap_commit` or `dropped`.
- **Refuses with:** `SDLC-E0076` a section does not apply; `SDLC-E0077` the story has not
  landed, has
  nothing kept, or its change is already on trunk; `SDLC-E0078` the kept file is no longer a set of
  sections (`--drop` still removes it); `SDLC-E0079`.
