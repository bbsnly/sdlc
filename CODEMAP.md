# CODEMAP

Facts about this codebase's modules, boundaries and entry points that are not
obvious from a directory listing. Added to by the analysis and retro agents.
Nothing here is an opinion, and nothing restates what a file's own comments
already say.

## internal/config/checkout.go

Package `config`. Defines `Checkout`, one working tree of a git repository, and
`FindCheckout(root) (Checkout, error)`, which locates the repository's main
checkout — where the backlog and `.sdlc/stories/` are kept — from git's own
on-disk files (`.git`, `commondir`, the common `config`), with no subprocess and
no `GIT_*` variable. Also defines `(Checkout) Worktrees()`, `(Checkout)
Candidates()` (the common-git-directory candidates `internal/hook` protects,
chosen without reading `core.bare`), and `SamePath(a, b)`. Imports `pathrules`
and `sdlcerr`.

## internal/store/claim.go

Package `store`. Defines the claim file format `sdlc/claim/1`, one file per
held story at `<git common dir>/sdlc/claims/<ID>.json` — outside `.sdlc/`, so
git never shows, commits or pushes it. A claim holds only the story id and the
holding checkout's absolute path; no session id. Defines `Holders()`, which
resolves who holds each story from claims plus `.sdlc/state/active` adoption,
and `SessionHolder`, which finds which checkout a Claude Code session is bound
to across a repository's checkouts. Imports `config`, `fsx`, `model`,
`sdlcerr`.

## internal/hook/checkouts.go

Package `hook`. Defines `place`, where a project sits among its repository's
checkouts, derived once per hook call from `config.FindCheckout`, and the
`State.Shared` mechanism: for a word a shell command or a file tool would
touch, finds which checkout of the repository — other than the session's own —
it lands in, by walking up from the word's resolved location to the nearest
ancestor directory whose `.git` leads into a candidate common git directory.
Backs the hook's refusal of a held session's writes to another checkout's
backlog, records, `.git`, `.claude` and `CLAUDE.md`, and the
`commit-in-another-checkout` rule. Imports `config`, `model`, `pathrules`,
`shellpolicy`.

## internal/cli/held.go

Package `cli`. Defines `decideStart`, the one function both `sdlc start` and
`checkTrunkForNewWork` call to decide what a checkout's next `sdlc start`
does, given `store.Holders()`: resume, begin a story, or refuse one held
elsewhere (SDLC-E0050) or whose holder is gone (SDLC-E0051). Defines
`refuseIfHeldElsewhere`, called by every writer (`gate`, `artifact write`,
`review add`, `cost add`, `approve`, `escalate`, `freeze`, `unfreeze`) before
its own write.

## internal/cli/release.go

Package `cli`. Adds the `sdlc release STORY --reason "..."` command: a
person-only command, refused to a Claude Code session by
`internal/shellpolicy`'s `release-is-a-human-decision` rule, that ends a
checkout's claim on a story so any checkout can start it. Refuses while any
checkout is still running an iteration on the story (SDLC-E0012). Writes a
`release` event to the story's record, carrying the person's reason and no
path.

## internal/gitx/worktree.go

Package `gitx`. Holds the binary's only git commands that change a
repository. `AddWorktree(ctx, root, dir, branch, trunk)` cuts `branch` from the
commit `refs/heads/<trunk>` is on with a create-only `update-ref`, then runs
`git worktree add` without `-b`. When that fails, it takes away only what the
call made. It refuses with SDLC-E0053 (`WorktreeNotMade`), wrapping
`ErrInTheWay`, `ErrNotADirectory`, `ErrBranchName` or `ErrNoTrunk` for
`errors.Is`. `RemoveWorktree` removes a linked worktree git lists on the given
branch, and deletes that branch only at the commit git lists for it. It refuses
the main checkout and any directory git does not list. Also defines `Ahead`,
`HeadAhead`, `Holds`, `Worktrees`, and `Version` with `MinimumVersion` 2.17.
Every git call goes through `gitInput` in `gitx.go`, which passes
`--work-tree=<root>` and removes git's location variables from the environment
(`Environ`). Imports `sdlcerr`.

## internal/store/storyworktree.go

Package `store`. The layout of story worktrees. `StoryWorktree(id)` is
`.sdlc/worktrees/<ID>` in the main checkout, whichever checkout asks, and the
worktree is on `StoryBranch(id)`, which is `story/<ID>`. `StoryWorktreeOf` and
`IsStoryWorktree` tell a story worktree from one made by hand. `At(root)` opens
another checkout of the same repository, with that checkout's configuration.
`LockStory(id)` is the project lock keyed on the story's worktree path.
`sdlc start` holds it from making the worktree until the start is recorded, and
it exists in the user's cache only while held. `EnsureWorktreesIgnored` writes
`.sdlc/worktrees/.gitignore` holding `*`, but only where none exists and only
into a real directory. `CheckWorktreesIgnored` reports one that does not hide
everything. Imports `config`, `sdlcerr`.

## internal/cli/storyworktree.go

Package `cli`. Defines `startInWorktree`, `sdlc start` with `git.worktrees` on,
which the start command in `loop.go` calls. A new story's worktree is made and
smoke-checked before the project lock is taken, under `store.LockStory`. Start
then decides again under the lock, at most `startRounds` (2) times. Under the
lock it writes `active` first, then `session`, and claims the story for the
worktree through a store opened at the worktree. The backlog status and the
record go to the main checkout. Also builds:

- SDLC-E0053's fix for each cause (`notMadeFor`, `inTheWayFix`);
- the worktree texts of SDLC-E0040 and SDLC-E0041;
- what a failed start leaves (`rolledBack`, `leftBegun`).

`lookAt`, `keepOn` and `shellWord` build the commands that `doctor.go` and
E0053 tell a person to run. They use only the checked story id and the
configured trunk. A branch name git lists is only displayed, through
`shellWord`. Imports `config`, `gitx`, `model`, `sdlcerr`, `store`.

## internal/hook/checkoutset.go

Package `hook`. Builds the `shellpolicy.CheckoutSet` for a command that could
take something away. The set lists the project first, then the main checkout
and every linked worktree git has an entry for, each with its links resolved.
Its `Place` reads a word through links and by name, as `land` does. Where the
main checkout cannot be found, the set is what could be read, the project at
least. `hook.go` hands the set to shellpolicy as `State.Checkouts`, built at
most once per call. Beside it goes `State.Carried`, the environment the session
started with. This story added both callbacks to the hook-to-shellpolicy seam,
and shellpolicy still reads nothing from the disk or the environment itself.
Imports `config`, `pathrules`, `shellpolicy`.

## internal/shellpolicy/decode.go

Package `shellpolicy`. Defines two decoders:

- `decoded`, a POSIX command as the shell reads `$'...'` escapes and a
  backslash before an ordinary character outside quotes;
- `bracesExpanded`, a command with its brace lists expanded.

`readings` in `shellpolicy.go` adds each as a reading of its own, beside the
released reading. It does so only where the text differs, and never for
PowerShell. Standard library only.

## internal/shellpolicy/gitcalls.go

Package `shellpolicy`. Reads a git command as git will run it.

- **Aliases** come from `-c`, `--config-env`, `GIT_CONFIG_COUNT` with
  `GIT_CONFIG_KEY_n` and `GIT_CONFIG_VALUE_n`, and `GIT_CONFIG_PARAMETERS`.
  They also come from the session's starting environment through
  `State.Carried`, which resolves aliases and never refuses on its own.
- **`!` aliases:** their command lines are read to `maxGitDepth` (4), and up to
  `maxAliasText` (64 KB) per reading. Going over is refused.
- **Git's place:** tracks where `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`
  and `core.worktree` point git, from anywhere earlier in the command
  (`environment`, `pointedAt`).

Emits `worktree-through-the-tool`, `worktree-setting-through-the-tool` and
`git-command-cannot-be-read`. Decides whether a commit meets `commit-gate` or
`commit-in-another-checkout`, whose finding `commands.go` builds. Standard
library only.

## internal/shellpolicy/takeaway.go

Package `shellpolicy`. Defines `CheckoutSet`: the checkouts the hook finds, and
a function that places a word on disk. The package reads nothing from the disk
itself. Refuses, under `loop-state-through-the-tool`, a command that takes away
a checkout of the repository or a directory holding one. The checkout can be
reached:

- by name;
- by the shell's names for where it is;
- through `..`;
- by glob and brace words, matched against `checkoutTree`, a tree of the
  checkouts and every directory above them. At most `maxStates` (256) states
  are followed, and going over counts as a match.

The words come from removers and movers, `rsync`'s delete options, `find`'s
removers, and removers in inline code. Imports `pathrules`.

## internal/shellpolicy/wrappers.go

Package `shellpolicy`. Works out what `env`, `flock`, `script`, `xargs`, `exec`
and macOS's `arch` run, so that `program` in `shellpolicy.go` reads through to
the command behind them. For `env`, that covers its options that take a value,
and `-S` or `--split-string`, whose string is read as a command line. Each
reader also keeps on `invocation` what `checkProtectedEnv` and the slash route
read:
`cleared` (`env -i`, `exec -c`, `arch -c`), `unsets` (`env -u`, `arch -d`) and
`replace`, the string `xargs -I`, `-J`, `-i` or `--replace` fills in, which
`find -exec` sets to `{}` in `commands.go`. `unwrap` in `shellpolicy.go` takes
zsh's `noglob`, `nocorrect`, `-` and `repeat N` off the front. Standard library
only.

## internal/shellpolicy/cdpath.go

Package `shellpolicy`. Reads the CDPATH a relative `cd` searches: what the
line, the command and the session's environment set it to. `cdpathAssigned`,
called from `considered.go`, reads the line's assignments, and says when the
line names CDPATH in a way the hook does not read as a value. `unplaced.go`
then leaves such a cd unplaced (`lostPlace`), through `searchesCdpath` and
`anywhereAfter`, with the reason `cdpathUnread` and the fix `cdpathFix`.
Standard library only.

## internal/shellpolicy/script.go

Package `shellpolicy`. Follows a script handed to a shell, such as
`sh -c 'cd x && rm y'`, whose cds move the rest of the script and not the
command around it. `scriptScope` is where the walk in `shellpolicy.go` was when
the script began; the walk goes back there where the script's quote closes. A
shell handed a script inside a script is not followed. `unquotedWalk` keeps
where the walk would be had it not read the quotes, and judges each segment
from there as well, so that a misread quote costs a refusal and not an allow.
`quotesLeftOpen` and `quoteAfter` are the quote reader. Standard library only.

## internal/shellpolicy/wordreading.go

Package `shellpolicy`. Adds the reading the path rules need where the shell
keeps a word whole that they split at its text. `addWordReadings`, called from
`readings` in `shellpolicy.go`, adds one text per reading that holds a quote, a
`${`, a process substitution, a carriage return or an escaped backslash before a
newline. `wordsScan` reads the line as the shell splits it into commands and
words, in the common forms and not the shell's whole grammar, and rewrites
characters by their index:

- a separator inside a quoted word, a `${...}` or a `$'...'` is written as
  `kept` (U+FFFD), unless the command hands the word to a shell, `eval` or
  `trap`, whose script is then read whole (`scripts`);
- a process substitution, `<(...)` or `>(...)` anywhere in a word, or zsh's
  `=(...)` at a word's start, is written as the `$(...)` the path rules read;
- a blank goes in front of a newline that escapedSeparators would otherwise
  take out with an escaped carriage return or an escaped backslash, and in
  front of a separator just after a quote.

The reading is added to the others, so it can only add refusals. Each
substitution's text is read once (`wordsScan.read`). Standard library only.

## internal/cli/landing.go

Package `cli`. Runs the landing a finished worktree story's `sdlc stop`
performs: `(*lander).land()` works through checks L0 to L12 — `check` (trunk,
range and change), `runLandingCommands` (trunk's committed `fmt_check`, `lint`,
`build`, `test`, `coverage` and `mutation` commands, cheapest first, each through
`shellx.InGroup`), `move` (the fast-forward and the record write) and
`cleanUp` (worktree and branch removal). `landIfFinished`, called from `stop`,
is the entry point; it applies only where `store.StoryWorktreeOf` names the
story's own worktree. `mainSettingsOf` reads the trunk's name and the
backlog's path from the main checkout's own configuration, never the story
branch's. `codemapCheck`, backed by `gitx.ModeAt`, refuses any change at or
under the root `CODEMAP.md` other than a plain or executable file there, so
the fingerprint's exclusion of that path (`leftOut`) cannot carry anything
else to trunk unreviewed. Builds the landing-specific `WithFix` text for
`SDLC-E0054`, `SDLC-E0055` and `SDLC-E0056`, and for reused codes reopened at
landing. `diffDriversOverridable`, the first statement of `changeChecks`,
refuses a diff driver whose key `gitx.Unoverridable` picks, on every `check`;
`notReplayed` begins by recognising `Replay`'s `*gitx.DriverNamesError`; and
`driverNamesRefusal` builds the words for both, showing at most five keys of 64
characters each. Imports `config`, `gitx`, `model`, `sdlcerr`, `shellx`, `store`. The
`landingCommands` list (`coverage`, `mutation` among them) is
the only caller of `commands.coverage`/`commands.mutation` from
`.sdlc/config.json` (`sdlc doctor` reads each command's text and runs none);
`./task check` in `Taskfile.yml` does not run either.

Where trunk moved after the story was cut, `ontoTrunk` is the stop's own
replay: `gitx.Replay` (`internal/gitx/replay.go`) puts the story's commits onto
trunk's tip in the worktree, and where the result is the reviewed change line
for line it saves `Record.Replay` (`replay` in `gate-record.json`) with a
`replayed` event in one write. `move` sets `Record.Landing` (the `landing`
mark) before the fast-forward and takes it off again where the fast-forward is
refused; `finish` clears it, records the `landed` event, and calls
`recordAccepted` (`internal/cli/trunktests.go`), which writes the test files
the landing took as trunk's to `Record.TrunkTests` (`trunk_tests`).
`landingTurn` takes the landing lock as `stop` or `remap`
(`store.LandingCommand`); where it is held, it records the wait with
`WaitToLandAs` before it prints the line that says whom it waits for, and lets
the record go when its wait ends. For a holder that is not running, that line
says so and when its lock is taken (`store.ErrLandingLeft`).

## internal/model

Package `model`. The gate record, `gate-record.json`, is `model.Record`
(`internal/model/model.go`). Three of its fields are the landing's:
`Record.Landing` (`landing`, a `Mark` of trunk's `from` and `to`) is the mark
`move` in `internal/cli/landing.go` leaves between moving trunk and writing the
record, so that a landing cut short there is finished by the next stop;
`Record.Replay` (`replay`, a `Replay` of `from`, `to` and `onto`) is written by
`ontoTrunk` in the same file with its `replayed` event, and names the one tip
the stop made itself; `Record.TrunkTests` (`trunk_tests`, a `TrunkTests` of a
trunk `commit`, its `files` and the frozen ones `gone`) is written by
`recordAccepted` in `internal/cli/trunktests.go`, from the gates before the
commit gate and from the landing's `finish`. `forgetCommit` drops `landing`
and `replay` whenever the commit gate no longer stands passed, and
`trunk_tests` only where it stood until that call; lifting the freeze drops
`trunk_tests` too (`internal/cli/freeze.go`).

## internal/cli/commitcover.go

Package `cli`. Added by US-092. Holds a story to the commits the commit gate
recorded, in a tier that waits for a person and a story in its own worktree.
The stop's `check` and `sdlc gate commit pass` refuse with `SDLC-E0037` when
the tip is not held to the recorded commit (`commit` in `gate-record.json`) or
to the commit on the person's latest approving answer; a tip is held when the
commits between it and that commit are a line of commits changing only the root
`CODEMAP.md` (judged per commit with `gitx.ModeAt`). The stop's own replays are
accepted by walking the record's `replayed` events back to a held tip, and
`sameWords` compares each replayed commit's author name, author email and whole
message (`parseWritten`, over `gitx.Written` in `internal/gitx/landing.go`).
`sdlc approve` (`approve.go`) records the story branch's tip on the answer and
prints it; the record gains an optional `commit` on an approval and a
`commit_recorded` event (`internal/model/model.go`). Imports `gitx`, `model`,
`sdlcerr`, `store`.

## internal/cli/trunktests.go

Package `cli`. Decides which of a story's test files are trunk's own, so that
trunk's tests a story has picked up by landing on a moved trunk do not count
against its freeze. `sittingOn` is the merge base of trunk's tip and the story's
head, with trunk named by the main checkout's configuration; it is `""` where
that cannot be told. `settleFreezeAt` lowers it to the trunk commit that the
story's list of its own commits names (`forks.go`, through `trunkPart`), so
trunk's branch pointed at one of the story's commits does not make that commit
trunk's. `heldTests` returns the frozen files still broken, the test files the
freeze does not hold, trunk's files the story changed or took away, and the
`model.TrunkTests` it accepted. A path is accepted only where trunk changed it
between the cut and the commit the story is judged to sit on, the story's
commits did not, trunk's mode for it is `100644` or `100755`, and the SHA-256 of
the file on disk equals that of trunk's blob (`judge.asTrunkHasIt`); `git
status` is not asked. A story whose record has no usable list accepts no path.
A frozen file is accepted only where the lock's hash for it is the cut's blob.
`acceptedLine` builds the line a gate prints; `recordAccepted` sets the record's
field. Imports `gitx`, `model`, `store`, `testset`.

## internal/cli/forks.go

Package `cli`. The story's list of its own commits, the record's top-level
`forks` key (`model.Record.Forks`, a list of `model.Fork{From, First}`). `From`
is a trunk commit the story has sat on; `First` is the lowest commit above it on
the story's first-parent line (`gitx.FirstAbove`), and is empty in the entry
`sdlc start` seeds at the cut (`storyworktree.go`). Written by `noteForks` at
every `sdlc gate` run in a story worktree, refused runs too (`loop.go`), by
`saveNoted` at the stop's replay (`ontoTrunk` in `landing.go`), and by
`restartForks` at a freeze after a person's unfreeze (`freeze.go`).
`liftedByTheStop` tells the stop's own unfreeze from a person's, by its event
sentence. `forksOf` reads the list whole or returns nil. `under` asks
`gitx.HasCommit` first: a commit git no longer has is a no, and a failed call is
returned. `trunkPart` takes the entry noted on the lowest trunk commit whose
`First` the commit the story sits on holds, and `settleFreezeAt` in
`trunktests.go` is its only caller.

## Tests of the landing on trunk

Added by US-088, in the packages above. `internal/gitx/replay_test.go` runs the
sealed replay, its abandon, `Unmerged` and `LinesFingerprint` against real
repositories, including the git behaviour the landing rests on (conflicts listed,
an abandoned rebase restored, a missing committer). `internal/store/landings_test.go`
covers `LockLandings`: one holder, the wait, the refusal naming the holder, and
release on a signal. `internal/cli/landing_ontrunk_test.go` drives the stop and
its commands through AC-1 to AC-13 in sandbox repositories.
`internal/cli/landing_ontrunk_review_test.go` holds the cases the first design
review found no test held. `internal/cli/landing_ontrunk_wait_test.go` covers a
stop waiting for another landing, and a replay that is not the reviewed change.
`test/e2e/landing_ontrunk_test.go` runs the built binary through the plugin
launcher: three stories landing one after another, two stops at once, the hook
still refusing a write to a test file, and the pages a person reads.

US-090 adds `internal/cli/landing_conditions_test.go`, which holds the stop's
conditions that the tests above did not: the replay mark, both line-for-line
comparisons, reviews and approval recorded again after the commit gate, a
failed command, a worktree gone before the story landed, and the conflicts git
reports as a directory against a file or a rename against a delete.
`internal/gitx/replay_conditions_test.go` holds the replay's attribute and
merge-driver cases, and `test/e2e/landing_conditions_test.go` runs the failed
command's route through the built binary. One test in
`internal/cli/landing_ontrunk_test.go` was tightened to one wording.

US-093 adds the tests of the refusal for a driver's name:
`internal/cli/landing_driverkeys_test.go` and
`internal/cli/landing_driverkeys_review_test.go` (the words, the bound, the
order, the page, the locale and the cases its design review found),
`internal/gitx/driver_names_test.go` and
`internal/gitx/driver_names_locale_test.go` (which keys the measures and the
replay find, in the C locale and a UTF-8 one), and
`test/e2e/landing_driverkeys_test.go` through the built binary.

## internal/cli/doctor.go: configured commands

Package `cli`. `commandChecks(root, cfg)` reads every non-empty command in
`commands` twice and runs none. `programsIn` is the best-effort PATH reader: the
first word of each part, skipping builtins (`trap` among them) and any part that
starts with `VAR=value`, which hides the program after it (US-003). The command
is split only outside quotes, by `splitCommand` in `internal/cli/doctor.go`.
Then each command goes through `shellpolicy.Inspect` with `State{Backlog}` only, and a
refusal is a `commands and hook` problem naming the key and `Finding.Rule`, never
the command or the reason. That state leaves out the agent's role, the directory,
the freeze, `Resolve`, `Shared`, `Checkouts` and `CommitReady`, so a rule that
turns on them can be reported for a command the hook allows (`commit-gate` on a
`git commit`) and missed for one it refuses. `fmt_file` is skipped there: the
hook runs it itself, outside the classifier. The profile that init's coverage
commands write goes to `mktemp` and an `EXIT` trap removes it; a run killed by a
signal leaves the file in the OS temp directory.

## internal/gitx/landing.go and internal/gitx/fastforward.go

Package `gitx`. `landing.go` defines every sealed git call the landing uses to
read the repository: `sealed`/`sealedCall` run each one in its own
`os.MkdirTemp` directory, with no hooks, no replacement objects, the
commit-graph and filesystem monitor off, and the variables in `unsealed`
stripped from the environment. `BranchTip`, `IsAncestor`, `MergeBase`,
`HasMerges`, `ChangedUnder`, `ModeAt`, `FileAt`, `Uncommitted`, `InProgress`,
`ResolvesTo`, `CheckedOut`, `FirstAbove` and `HasCommit` are sealed reads;
`Fingerprint` hashes the patch between two commits with `leaveOut` turned into
literal exclude pathspecs (`.sdlc`, the root `CODEMAP.md`) and every
diff-shaping git option fixed on the command line.
`DriverKind` (`MergeDrivers`, `DiffDrivers`) and its `Keys`
list the `merge.<name>.driver` or `diff.<name>.algorithm` keys the
configuration holds, from `git config -z --list --name-only` with the choice
made in Go, each key once, the empty name included; `Replay` and `fingerprint`
both build their overrides from it. `Unoverridable` picks the keys a `-c`
setting cannot name. `fastforward.go` defines `FastForward(ctx, root, trunk,
from, to)`, the package's only function that moves a branch: `checkCheckout`
inspects every checkout that has trunk checked out for anything in the way
before any write; the write phase takes in paths already holding the target
content, then moves each checkout's index and working tree from `from` to
`to` by a two-tree read-tree merge; the ref itself moves by one
compare-and-swap, and `putBack` reverses every checkout already written if a
later one refuses. `RemoveLandedWorktree` removes a landed worktree and
deletes its branch only where that branch is exactly at the landed commit.
Neither file runs a hook, a merge commit or a push.

## internal/gitx/replay.go

Package `gitx`. The one rebase the tool runs itself: `Replay(ctx, checkout, onto,
upstream)`, called by `ontoTrunk` in `internal/cli/landing.go` when `sdlc stop`
puts a finished story's commits onto a trunk that moved. It runs `rebase --merge
--no-fork-point --onto` through `sealedCall` with `replaySettings` as `-c`
settings: the rebase's and rerere's own options off, `merge.default=text`,
`commit.gpgSign=false`, both editors `true`, `attr.tree` empty, and
`core.attributesFile` pointed at a file the call's private directory does not
create. Every `merge.<name>.driver` the repository configures is overridden to
`exit 1`, so a configured driver ends as a conflict and runs nothing; a name
holding `=`, the private directory's placeholder or a byte that is not UTF-8 is
refused before git runs, with a `*DriverNamesError` (the kind and the keys) as
the refusal's cause. The keys come from `DriverKind.Keys` in `landing.go`.
The repository's filter drivers and committer are left to it. `AbandonReplay` is
`rebase --abort`. `Unmerged` lists the conflicted paths with `diff --name-only -z
--no-renames --diff-filter=U`. `nulSeparated` is the NUL-splitting helper both
it and `ChangedBetween` use. `LinesFingerprint`, the context-free measure the
landing compares from both sides, is in `landing.go` beside `Fingerprint`.

## internal/shellpolicy/refs.go

Package `shellpolicy`. Defines the rule `branch-through-the-tool`
(`branchRule`), asked from `gitRules.judge` for every git command a held
session runs: refuses forcing, deleting, renaming or copying a branch, a
checkout or switch that creates one over an existing one or ignores another
worktree, symbolic-ref's writing forms, a reset naming a commit elsewhere, and
`worktree add` with a forced branch, in every placement `gitcalls.go` already
reads. Its finding is held in a `branchHold` value made fresh for each
`Inspect` call, not package state, until every earlier rule has passed the
whole command; `maxHeldWork` (1<<20 work units, charged by run, segment and
reading) bounds how much more of the command is read once a finding is held,
so past that bound `Inspect` answers the held finding without reading
further. `rebaseAllowed`, called from `checkCommit`, admits exactly two forms
once the commit gate has passed: the plain rebase of the session's own
checkout onto trunk's branch ref (`isTrunk`), and a bare `git rebase
--abort`.

## internal/shellx/group_other.go and internal/shellx/group_windows.go

Package `shellx`. Each defines `InGroup(cmd *exec.Cmd)` under its own build
tag (`!windows` / `windows`); `Run` calls it before starting a command so the
whole tree the command spawns stops when the command does. On `!windows`,
`InGroup` sets `cmd.SysProcAttr.Setpgid` and a `cmd.Cancel` that sends
`SIGKILL` to the process group. On Windows, `InGroup` makes a kill-on-close
job object (`newJob`), with the `kernel32` procedures it needs looked up
lazily inside the function rather than held as package-level values, and the
process is assigned to the job only once `Run` has started it (`joinGroup`);
a child the command starts in the gap between `Start` and that assignment is
not in the job and outlives a stop. `shellx.StopAll()` cancels every
registered group; `cmd/sdlc/main.go`'s signal handler calls it, through
`shellx.Interrupt`, before `store.ReleaseHeld`, so a second stop cannot take
the landing lock while the first one's commands still run. Once interrupted,
`Run` starts no command (`ErrInterrupted`).

## internal/pathrules/pathrules.go

Package `pathrules`. `Resolver.Place(p)` is where `p` lands on disk,
absolute, with every link on the way followed the way the filesystem follows
it: `.` and `..` are read by the walk itself, never handed to the OS, so a
`..` straight after a link takes the parent of where the link leads, not the
parent of the link's own name. `follow`/`followFrom`/`walkLinks`
(`final_windows.go`'s `finalPath` first, Go's `filepath.EvalSymlinks`-style
walk otherwise) bound the links one word may follow at `maxLinks` (64,
`pathrules.go`), counting every link crossed including ones inside a
resolve; past the bound the rest of the word is read by name, so `Place`
still answers rather than refuse. A `Resolver.Memoised()` resolver caches
`Lstat`, resolve and follow answers per path so a repeated prefix in one
command costs one syscall. `final_windows.go` and `final_other.go` each
define `normalise(p string) string`, which spells a `p` already known to
hold no symlink the way `resolve` would spell it (case and long names on
Windows; unchanged elsewhere).

## internal/cli/reading.go

Package `cli`. Defines `type reading`, one command's lazily-filled, memoised
answer to "what tree is this review stamped against, and what is HEAD": a
`*store.Store`, the subject and HEAD each with a "known" flag. `readingOf(s)`
makes one; `(*reading).subject(ctx)` and `.headOf(ctx)` call
`store.ReviewSubject`/`gitx.Head` at most once each, and never keep a failure,
so a caller that asks again after an error makes git run again. It is a local
built inside one `RunE`, never package state, never given a `context.Context`
to hold, and never read again once the command has written the tree or moved
HEAD. `readingOf` is called at exactly four sites: `gate` (loop.go), `review
add`, `review list` and the landing's `changeChecks`; the landing's
deliberate re-reads (`requireApprovalAgain`, `unmoved`) and the other direct
callers of `ReviewSubject`/`gitx.Head` (`approve`, `log`, `ack`, `doctor`,
`start`) keep their own calls (US-055). Imports `gitx`, `store`.

## internal/cli/leave_windows.go and internal/cli/leave_other.go

Package `cli`. Each defines `leaveWorktree(main, worktree string)` under its
own build tag. On Windows, a directory cannot be removed while it is a
process's current one, so `leaveWorktree` reads the process's working
directory (`os.Getwd`) and, only when it is `worktree` or under it
(`config.PathKey`), moves the process into `main` with `os.Chdir`, logging at
debug level if that fails. Elsewhere it does nothing, because a directory
that is a process's current one can still be removed. Called from the
landing path around worktree removal, after `ExecuteIn` let a command share
the process across invocations. Imports `config`.

## internal/cli/docs_test.go

Package `cli`. Doc-text tests: every drift between a shipped page and the code
it describes that this suite has caught so far. `page(t, name)` reads
`docs/<name>` relative to the module root. Each test's "what should be
true" side is derived from running code rather than from a second copy of the
same fact kept in the test: `model.Gates`, `model.Artifacts`, `policy.Rules`
and the rules `shellpolicy.Inspect` actually produces (`shellRules`),
`config.Default()` reflected into JSON field names, `scaffold.StackNames()`.
`project` and `mustRun` (`internal/cli/commands_test.go`) drive the command
tree in-process through `New(...)`, never forking the compiled binary, so
this package cannot observe a process being signalled or killed.

## test/e2e package

Package `e2e`. `build(t)` compiles the real `cmd/sdlc` binary with `go build`
into the calling test's own temporary directory, so each test that calls it
builds again (its comment says once per package; it is not); every other
helper (`runTool`, `tool`,
`runToolWithInput`, `launcher`) drives that binary with `exec.CommandContext`,
so this is the only package here that forks the real binary and can send it
an OS signal, or that exercises `plugin/bin/sdlc-hook`, the launcher script
Claude Code actually calls. `analysed`, `walk` and `review` take a fresh
story through Gate 1/2, up to but not including the commit gate, and record
a review verdict from each named role, for a test that needs a story already
at a particular gate.

The three `sandbox_*_test.go` files work differently. `sandboxProgram` builds
`internal/tools/sandbox` and `newSandbox` runs its `create` with a home and a
temp directory of the test's own (`programEnv`), so the sdlc under test is the
one that program built, not `build(t)`'s. `sandbox.env` points the home, the
cache and the temp directory of every command at the sandbox's `home` and
`tmp`. `sandbox.does` puts a command to the hook and then runs it as the
session under test; `sandbox.person` runs one with no session and never puts
it to the hook, and refuses a directory outside the sandbox the same process
made. The steps the loop keeps for a person exist nowhere else: `person` is
test code, and no task or program performs them. Before these files no test
here ran `sdlc ack`, or held the hook's refusal of `approve`, `unfreeze` or
`ack` end to end.

`codemap_test.go` is a sandbox test of the same kind: stories in three
worktrees each store sections with `sdlc codemap write` and land with `sdlc
stop`, and a person's `sdlc remap` ends a map step that was refused.

## test/e2e/zcommands_test.go: the command guard

Package `e2e`. `TestAC1EveryCommandAndTheHookHaveACaseThatRanItToTheResultItExpected`
fails, naming each command and the hook, that no case in the package ran to the
result the case expected. The file's name is part of how it works: Go runs a
package's tests in file-name order, so the guard runs after every test that can
record a run. Runs are recorded by `noteRun` and `noteHook` at the launch sites.
A command counts when it exited 0 where it was started, or when a case expected
another exit and compared its streams (`sandbox.holds`, which covers `doctor`'s
exit 1). The hook counts when it answered. A refusal does not count, and nor
does a command spelled inside a payload handed to the hook. A command only a
person may run counts when a case runs it through `sandbox.person`, which the
single `approve --reject` case in `sandbox_reject_test.go` does.

`knownGaps()` lists the commands no case runs, each with its reason:
`story`, `artifact`, `review` and `staffing` print their help only. The guard
skips with a reason under `-run`, `-skip`, `-shuffle` and `-list`, because the
package has then not run whole.

## internal/testscan

Package `testscan`. Development tooling that reads this repository's command
tree and Go sources without running either. Only `test/e2e` and
`internal/tools/testreport` import it; `go list -deps ./cmd/sdlc` does not name
it. It imports `internal/cli` (for the tree `cli.New` builds), `internal/model`
(for `Gates`) and cobra.

- `Commands()` is the commands as typed after `sdlc`, plus `hook`. It walks the
  tree and skips hidden commands, `help` and `completion`; nothing is listed by
  hand.
- `Resolve(args)` is the command an argument list runs, by cobra's `Find` on a
  fresh tree, or `hook` when the first word is `hook`. It is false for a single
  word holding a whole command line, an unknown word, `help` and `completion`.
  Flags after the command do not change the answer, so `freeze --help` resolves
  to `freeze`.
- `Unrun(ran, gaps)` gives the guard's failure lines: first the commands in
  neither set, then each gap that names no such command, has no reason, or was
  run by a case after all.
- `Report(root, w)` writes what `testreport` prints (below).
- `Sleeps(root)` and `CheckSleeps(root, allowed)` find every `time.Sleep` call in
  a test function under `root`, and match them against a list by file and
  function. Only a call through the file's own import of `time` counts.

Files are parsed with `go/parser`, not searched. The walk (`files`) skips
`.git`, `.sdlc`, `node_modules` and `dist` only at the module root, and
`testdata` at any depth. A directory that cannot be read is an error.

The sleep list is `allowedSleeps` in `internal/testscan/sleeps_test.go`: six
entries, one per function, each with its reason. Four are in
`internal/store/guard_test.go`, one in `internal/hook/stop_test.go` and one in
`internal/fsx/fsx_test.go`. The key is the function, so a new sleep inside a
listed function is not reported. `time.After`, `time.NewTimer`, `time.Tick` and
a dot import are not seen.

## internal/tools/testreport

Package `main`, run by `./task test-report` as `go run ./internal/tools/testreport`.
The task is silent, takes no words, and is not a leg of `check`. The tool's one
flag is `-C <dir>`, the module to read (default `.`); any other word
exits 2. Exit 1 means the directory cannot be read. Exit 0 means the report was
written, however long it is. Stdout holds one line per fact:

- `command <name>` for each of `Commands()` that no test in `test/e2e` runs;
- `gate <key>` for each key in `model.Gates` that no test in `test/e2e` passes;
- `<class> <count> <dir>` for each directory holding tests. The class is `e2e`
  for `test/e2e`, `other` for any other directory under `test/` and for a
  directory with a `.test.js` file, and `unit` for the rest. The count is the
  top-level `Test` functions, `TestMain` excluded; a JavaScript file counts its
  `test(` lines.

It reads sources only and runs nothing, so it can differ from the guard. It
credits a literal in an expected-text list as a run (`staffing`, in
`staffing_test.go`), and skips refusal helpers by callee name, any name
beginning `refus`.

## Taskfile.yml's `check` legs: what each reads, and whether `.gitignore` applies

`check` runs eighteen tasks in sequence, `hook-time` last. What a leg reads decides whether it can
fail on a file a clean clone would not have, so each is listed by how it finds
its files.

- `markdownlint` runs the markdownlint-cli2 installed by its own `npm ci` under
  `.github/tools/markdownlint`. `.markdownlint-cli2.jsonc` sets `"gitignore":
  true`, so the tool drops what `.gitignore` names, including this
  repository's own gate documents, even though its glob walks into
  dot-directories.
- `secrets` runs two gitleaks scans. `gitleaks git` reads history. `gitleaks
  dir` has no flag that reads `.gitignore`, so it is pointed at a snapshot: git
  builds a tree from its own file set (tracked plus untracked and not ignored)
  using a throwaway index and a throwaway object directory, with the real
  object store only an alternate, and `git archive` extracts that tree into a
  temporary directory. The leg fails closed, with an instruction, if the real
  store's loose-object count changed while the snapshot was built or if the
  extracted file count is below what the snapshot's index names, so an empty
  copy never reads as a clean scan.
- `shellcheck` builds its file list from `git ls-files --cached --others
  --exclude-standard`: `--exclude-standard` drops anything `.gitignore` names,
  while `--others` still lints a script that is written but not yet `git add`ed,
  by design (the task's own comment).
- `internal/tools/linkcheck`'s link mode walks the whole tree (`markdownFiles`)
  but skips every dot-directory other than `.github`, so it never walks into
  the loop's own records; its hygiene mode (`checkHygiene`, also run as
  `no-internal-docs`) reads only `git ls-files` output, so every file it can
  object to is already tracked by construction.
- `release-check` (`internal/release.Check`) reads a fixed short list of named
  files plus a glob of `docs/*.md`; none of those paths are gitignored.
- `fmt-check` walks the filesystem directly with `find` (not `git`), pruning
  only the worktrees directory; no `.go` file is gitignored today, so it is not
  currently exposed to the same failure.

A shared helper in Taskfile.yml's `vars` (`ANNOTATE_AWK`) is run over the
failing output of `fmt-check`, `vet`, `lint`, `test`, `npm-test`, `actionlint`,
`shellcheck`, `markdownlint`, `linkcheck` and `secrets`. After each line that
names a file it adds a line saying whether git tracks it, has it untracked (CI
would report it once it is added), or ignores it (a clean clone does not have
it and CI would not report it). It skips markdownlint's `Finding:` line, which
echoes an ignored glob and not a file. `test` instead says it per failing
package, because `go test` names a test file only by its bare name.
`no-internal-docs` says every file it names is tracked, as it reads nothing
else.

`test/checklegs` holds the tests for `markdownlint`, `secrets` and `shellcheck`.
Each runs the leg's task through the `task` CLI in a disposable fixture git
repository, with the pinned tool resolved from the local module or npm cache;
the secrets test builds its AWS-shaped key at run time so that gitleaks does
not report the test source itself.

`commands.coverage` and `commands.mutation` in `.sdlc/config.json` are read
only by `internal/cli/landing.go`'s `landingCommands` (landing.go:222), during
a story's own landing (Gate 9); no leg of `./task check` runs either.

## cmd/sdlc/main.go signal handler

`exitOnInterrupt` handles `os.Interrupt`, `SIGTERM` and `SIGHUP`. `SIGHUP` is
there so that closing the terminal a landing runs in calls
`shellx.Interrupt`, which ends the commands the landing started, each in a
process group of its own. `Interrupt` marks the process interrupted
(`shellx.Interrupted`), stops every command, waits up to two seconds for the
main path to report the one it stopped, then calls `store.ReleaseHeld` and
returns 128 plus the signal. `run` ends through `shellx.Finished`, which gives
the same status whichever of the two ends the process.

## internal/shellpolicy/find.go

Package `shellpolicy`. What `find` picks by a glob, for three rules.
`findArguments` splits find's arguments into its roots (`findRoots`, `.` when
none) and the globs given to the six options `globOptions` lists, `-name` and
`-iname` by name, `-path`, `-ipath`, `-wholename` and `-iwholename` by the
whole path, each unquoted. `findPattern` reads a glob the way find reads its
classes (a leading `]`, negation, ranges, POSIX named classes, escapes) into
two readings, as written and folded, and is nil when it cannot: nil means
cannot be read, not no match. A range between two ASCII lower-case letters,
upper-case letters or digits (`plainRange`) holds what is between its ends by
code point or by letter, in either case, and any character beyond ASCII; any
other range, like an equivalence class, holds any one character. A negated part
leaves out only what every reading holds. `matchParts` matches without
backtracking, folding the name for the folded reading. `nameMatches` and
`segmentMatches` (glob.go) share the reader. `foundBy` reads each glob once and
skips a nil read; `takeAway.find` in `takeaway.go` counts one as a match.
`literals` keeps a glob the bracket scan in `hasLiteral` keeps or in which the
reader finds a character of its own (`ownRune`). The four callers of the flat
reading are `checkLoopState` (roots filtered by `reaches`, shapes
`protectedShapes` plus the five `stateFiles`), `checkFrozenTests` (every root,
`literals` of both lists, shapes `frozenShapes`), `takeAway.find`, and the
no-name `find` case of `takenAway`. `unreadGlob` finds the first glob word the
hook cannot read, by its place in the segment (`spelledFields`, shared with the
expression reader), and why (`unreadCause`); both find blocks refuse it with
`unreadFinding` when the command changes files from a root that `couldHold` says
could hold loop state or a frozen test, and `placedRoot` says whether the
refusal can name where the root is. `findOperator` is the words `findRoots`
stops at, so an operator is never read as a directory. `unfollowedFinding`
refuses an expression the reader could not follow, under the same roots as
`unreadFinding`, with a reason and a route chosen by the `findCause`; `leftIn`
adds to a refusal that a find's operators leave the file in, and only to one
the flat reading does not make; `ruleWayOut` is the sanctioned route the find
refusals end with. `printedTo` lists the targets of `-fprint`, `-fprint0`,
`-fprintf` and `-fls` for `writtenTo`, `changesAFile` and `changesFiles`.
"find changes files" is two predicates: the narrow `-delete`/`runsAWriter`,
which gates what the expression picks, and the wide `changesFiles` (it adds
`printedTo`), which gates the unread-glob and cannot-follow refusals. Imports
`pathrules`.

## internal/shellpolicy/findexpression.go

Package `shellpolicy`. The expression find parses, read beside the flat reading
of find.go so a negated or alternated name test is judged by what it leaves in.
`inspectReading` (shellpolicy.go) makes one `findScan` for a reading, the first
time a segment runs find, and asks it to `read` each find once; the three path
rules and `takeAway` are handed the `findExpression`.

- `newFindScan` cuts `findSpelling`'s text into `findPiece`s where
  `splitSegments` cuts `pathText`'s (`separatorAt` is its table, in its order),
  following quotes across the whole text once with `quoting`: two `quoteLevel`s,
  the shell the command is given to and a shell handed one of its quoted words
  as a script. `lineUp` proves the pieces against the plain segments, one for
  one and word for word (`sameWords`); where they do not line up, no find in the
  reading is followed.
- `read` finds the find's program word, how deep in quotes it stands (outside
  them, or one quote deep in a script; an `eval` only with its script as one
  quoted word), and its `end`: the first piece end outside every quote, so a
  separator inside a quoted word does not end it. Where the find runs past its
  own segment, `foundFind` carries its whole words and `inspectReading` asks the
  rules a second time with them, from the same directory. Where `read` gives
  up, its one `fail` exit hands over the segment and every word after it to the
  end of the command instead (`toEnd`), charged to the scan's budget; past the
  budget it makes no words (`spent`) and `inspectReading` refuses the find with
  `spentFinding` (find.go), asking no rule. `laterAction` (find.go) says so
  where a find that only reads is refused for an action later on the line.
- `tokens` makes the reader's words from that stretch and accounts for every
  parsed word of the find with exactly one token (`fieldWords`, built on
  `spacedFields` as `parse` is); a marker byte (`markClose`, `markSemi`) is
  accepted only alone or in quotes of its own at the find's level. `asSplit` is
  the same text with markers as spaces, at the same offsets, for `parse`.
- `readFind`, `readExpression`, `readPrimary` and `readExec` read the roots and
  the expression into a postfix list with an operator stack and no recursion.
  `followed` is set by the last statement of `readExpression` and nowhere else.
  `findTakes` is the table of how many values each option is given and whether
  the option is known at all; an expression holding an unknown one is not
  followed. `shellFill` reports whether the shell fills in or could split a
  word. `maxFindWords` (512) bounds the expression.
- `picks` evaluates the postfix for one file: a negation always answers "could
  pick" (never the complement of the wide glob reader), narrowing comes only
  from a positive glob beside it under AND, and an action in a branch counts.
  `pickedShapes` is the shapes `checkLoopState` and `checkFrozenTests` judge
  after the flat reading's own; `takeAway.find` ORs `picks` into its `passes`,
  with `-empty` and a non-`d` `-type` answering false.

`findSpelling` and `pathText` (shellpolicy.go) change together, and so do
`separatorAt` and `splitSegments`: a change to one not made to the other shows
as every find in a command being refused. `spacedFields` (shellpolicy.go) is
the field splitter `parse` and the reader share: a descriptor number written
against a redirect is no word. `programUnderEval` (readings.go) takes the
`eval` builtin off an invocation for the path rules alone, which read and judge the
command under it; `program` and the rules that turn on which program runs are
handed the builtin as before.

## internal/shellpolicy/glob.go

Package `shellpolicy`. The shell's own globs and brace lists, read without
listing a directory. `withGlobs` adds every protected shape that a word with
`*?[{` in it can name (`globbed`, `matchShape`), reading each segment of the
word once for every shape (`globSegment`). `segmentMatches` uses the same
reader as find's `-name`, matches a leading dot only to a pattern that has one,
and gives `pathMatches` (`path.Match`) for a segment the reader cannot read. In
`matchShape`, a first segment names a shape through the reader only when the
reader finds a character of its own in it (`ownRune`, `globSegment.first`); any
other keeps the bracket scan in `hasLiteral` and `pathMatches`, as before the
reader.
`globHolding` in `directory.go` and the checkout tree in `takeaway.go` use
`segmentMatches` as well. `braces` expands at most `maxBraces` (64) words.

## internal/tools/sandbox

Package `main`, run by `go run` from `Taskfile.yml` like `linkcheck` and
`release`; goreleaser does not build it and nothing `cmd/sdlc` links imports
it (a test in `test/e2e` fails if the binary's dependencies name it). Two
words, `create` and `remove <dir>`, with `-C <checkout>` before the word;
anything else is exit 2. `create` refuses a temp directory that is the
checkout or inside it, before it makes anything, then makes `sdlc-sandbox-*`
directly under `os.TempDir()` with `os.MkdirTemp`'s mode, and in it `.sdlc-sandbox` (the
marker), `home`, `tmp`, `bin/sdlc` (`go build` in the checkout) and `repo`
(`git init` on `config.Default().Git.TrunkBranch`, `protocol.allow=never`, the
built `sdlc init`, one commit). Its children get an environment built from
nothing: home, cache and temp inside the sandbox, `GOFLAGS` empty,
`GOWORK=off`, `GOPROXY=off`, and from the caller only the names in `passed`.
It prints three lines, which `CONTRIBUTING.md` quotes and a test compares. A
create that fails deletes the directory `MkdirTemp` returned. `remove` decides
every refusal before it deletes: the path resolves, its parent is the resolved
temp directory and its name has the prefix, neither the working directory nor
the `-C` checkout is inside it (the working-directory check holds for the
program run directly; through `./task sandbox-remove` the working directory is
always the checkout, so it never fires there), and what `os.OpenRoot` opened is the same file
as the path and holds the marker as a regular file by `Lstat` (the marker is
never read). Deletion is by name through that root, the marker after every
other entry, then `os.Remove` of the empty directory. A failure while the
marker is still there says to run the same remove again, which finishes it; a
failure of that last `os.Remove` has a message of its own, because the marker
is gone and a second remove would refuse: it names the empty directory for the
person to delete. The place and the marker guard against a
slip; the temp directory is the caller's variable and anyone can write the
marker. Imports `config`. No `SDLC-E` code: `internal/tools/` is outside the
packages the linter holds to `sdlcerr`.

## internal/tools/hooktime

Package `main`, run by `./task hook-time` through `GOFLAGS= go run`; `check`
runs that task as its last leg, so a failure it gives on a busy machine hides no
other leg. Like `sandbox`, goreleaser does not build it and nothing
`cmd/sdlc` links imports it. It times `shellpolicy.Inspect` in process on
eleven commands of at most 8,192 bytes (`shapes`): a `perl` call with one long
single-dash word, a here-string, a removal through a deep dot-glob, four tools
each given one long single-dash word, fifty words through chains of links,
`CDPATH` read on many `cd`s, and the two readings shapes of US-112, a command
past the 16 other readings it may have (`readings-script`, refused) and one
read the 16 ways (`dashBehind`). `state`
copies the `shellpolicy.State` wiring that `internal/hook` builds for a session
holding a story with frozen tests, over an empty temporary directory the
program makes; the copy can drift from the hook's, and three comments in
`internal/hook/hook.go` point at it. Its `Outside` answers no without asking
the disk, and none of the commands calls it. `timeShapes` takes the shapes
in turn for five rounds and keeps each shape's fastest run.
`readBudgets` refuses a missing or unparseable `-perl`, `-here-string` or
`-dot-glob` before the directory is made. The leg fails when a fastest run is
over its budget, and when a shape's answer (`answer`) differs from the one
expected. Its tests sit beside it and in `test/checklegs`. Imports `config`,
`pathrules`, `shellpolicy` and `testset`. No `SDLC-E` code.

## Taskfile.yml `hook-time`

The three budgets are `HOOK_PERL_BUDGET_MS` (3000), `HOOK_HERESTRING_BUDGET_MS`
(1000) and `HOOK_DOTGLOB_BUDGET_MS` (1000) in `vars`, passed as flags to the
program. `CONTRIBUTING.md` says how to tell a busy machine from a slower
classifier, and that a person raises a figure only after two failures on a quiet
one. `init-time` is the other timing leg; it measures package init through the
shell, and this one cannot see init.

## Taskfile.yml `sandbox` and `sandbox-remove`

Neither is a leg of `check`. `sandbox` sets `GOCACHE`, `GOMODCACHE` and
`GOPATH` from `go env` in the task's `env:`, because the program gives its
children a home inside the sandbox and any `go` command, `go env` included,
writes telemetry under the home it is given; the program cannot ask from
inside. Both tasks pass the words after `--` as
`{{range .CLI_ARGS_LIST}}{{shellQuote .}} {{end}}` and empty `GOFLAGS` for
their own `go run`. The `task` wrapper is itself a `go run`, so a caller's
`GOFLAGS` still reaches that one. Through `go run` and Task the program's exit
codes 1 and 2 both reach the caller as 1. `task` and `task.cmd` start Task with
`--dir <checkout>`, so the program's working directory is the checkout and the
task cannot tell whether the caller's shell is inside the sandbox.

## cmd/sdlc test binary

`cmd/sdlc/testenv_test.go`'s `TestMain` re-executes the test binary two ways
under `SDLC_TEST_HELPER_MAIN`: `1` runs `main()`, and `panic:<NAME>` (or
`panic:*`) runs `run` with an environment reader that panics when that
variable is read. The second is how a hook's reply after a panic is checked in
a real process; the released binary has no way to cause one.

## Where commands lock, and which command reads the session

Every command that writes takes its lock under
`os.UserCacheDir()/sdlc/locks/` (`internal/store/guard.go`), outside the
project, and under `os.TempDir()` where there is no cache directory.
`testenv.Run` (`internal/testenv`) gives the tests a home and a cache
directory of their own: `HOME` and `USERPROFILE` point at `home` and
`XDG_CACHE_HOME` and `LocalAppData` at `cache`, both in the directory it makes
and removes. `GOCACHE`, `GOMODCACHE`, `GOPATH` and `GOENV` keep their values,
taken from `go env` once when one is unset, before the redirection; a go that
cannot say stops the run. `npm_config_cache` keeps its value too, or becomes
the `.npm` under the home the machine had (`npm-cache` under `LocalAppData` on
Windows), named and not made; if either spelling is set, or no home can be
found, nothing is exported and the run carries on. `~/.npmrc` is not read
while the tests run. It writes `off` to go's telemetry mode file under
that home where go's configuration directory is there, since a go process
writing into the directory as it is removed left a `sdlc-testenv-*` behind.
After the tests it names everything in `cache` but the empty `sdlc/locks` and
fails the run, keeping a failing run's own exit code; a lock left held is a
directory in `sdlc/locks`. On Windows the `Microsoft` directory at the top of
`cache` is left out (`systemOwned`), since the system's own programs keep it
under `LocalAppData`; `leftoversOn` takes the system's name so the tests reach
that on any machine. `run` is `Run` with the tests handed in, which is
how the tests reach what happens after `m.Run`. In `internal/cli` only
`staffing.go` reads the session variable to refuse. `approve`, `unfreeze`,
`ack` and `remap` are refused to a session by the hook alone.

The landing takes one more, `LockLandings` (`internal/store/guard.go`), at the
project lock's path with `-landing` added. A stop takes it before it reads trunk
and holds it through the replay, the commands and the fast-forward. Where it is
held, the stop lets the project's lock go before it waits, up to `landingWait`
(eight minutes, `internal/cli/landing.go`). `sdlc remap` takes the same lock
through the same function, `landingTurn`, with words of its own, and its lock is
labelled `remap <ID>`, a stop's `stop <ID>` (`LockLandingsAs`, with a
`store.LandingCommand`). A stop or remap that waits for it records the wait at
`<project>-waiting-<ID>-<pid>` beside the locks, a lock-shaped record of its own
that `ReleaseHeld` lets go of and that the next command to take the landing
lock removes where its waiter has gone (`internal/store/landingqueue.go`).
`LandingQueue` there is what `sdlc status` shows of both, read and never
written; a refusal or status prints of a lock's owner file only a label this
code writes, an RFC 3339 time and a pid (`holderWords`, `commandLabel`,
`landingLabel` in `guard.go`). A lock's age is read on the real clock, or on a
copy's from `lockAgesOn`, which only a test calls. `LockLanding`, the story's
own landing lock, is taken at once from a holder that is not running where this
process holds the landing lock, because it is only ever taken inside it; a lock
with no readable owner is still judged by its age.

## internal/hook/deadline.go

Package `hook`. Holds the hook's own deadline for a PreToolUse call: `hookDeadline`
(25 s from the moment `run` starts, five short of the PreToolUse timeout in
`plugin/hooks/hooks.json`), the rule name `deadlineRule` (`not-checked-in-time`) and
the variable `deadlineEnv` (`SDLC_HOOK_DEADLINE_MS`). `deadlineIn(getenv)` returns the
deadline in force: a whole number of milliseconds above 0 and below the fixed figure,
otherwise the fixed figure. `deadlineVerdict(shell)` returns the refusal for a shell
command or for a file change; both texts are constants and take nothing from the call.
`clock` is the seam (`now`, `after`, `spawn`): `Run` passes `time.Now`, `time.After` and
a goroutine, and `run` takes the same struct, which is how a test moves time. `warnings`
is the locked list `run` answers with, closed by `taken()`. `outcome` is what the rest of
a decision returns to `run`: a verdict, an ok flag, the `record` closure for an allowed
commit's head, and a recovered panic. Imports `policy`. Nothing runs in `init`.

`internal/hook/deadline_test.go` drives `run` through a fake `clock`.
`test/e2e/hookdeadline_test.go` drives the built binary through the plugin launcher.

## The Stop guard and its count file

`internal/hook/stop.go` holds the whole Stop guard: `decideStop`,
`ownStopRuns`, `applySubagentWait`, `waitFrom`, `stopReason` and `handOver`,
and the reply type `turnReply`. The panic answer for a hook is in
`cmd/sdlc/main.go`'s `crash`, not here. `decideStop` takes the clock and the
host's reader of the task list (`hook.Subagents`) as arguments; `RunHosted`
carries `Host.Subagents` to it on the `clock`, and `hook.Run` has none, so it
counts every stop it would ask about. `ownStopRuns` reads
`store.LandingQueue()` for a live `stop <ID>` holder or waiter of the landing
lock, and never a task's text.

The Stop event's `background_tasks` is read only in
`claudecode.SubagentListed`, by a second unmarshal of the raw event. The
`payload` type in `hook.go` does not hold it, on purpose: a typed field would
let a malformed list fail the one unmarshal that every other check shares. An
entry is a `map[string]json.RawMessage` and only its `type` is looked up.

`internal/store/stop.go` holds the count file `.sdlc/state/stop-blocks.json`
(`story`, `blocks`, `progress`, and the optional `unlisted_since`), with
`RecordProgress`, and `Escalate` with `HandOver`, the unit it is a call of: a
story handed to a person with what the command was recording, or nothing
written. `unlisted_since` is kept as the text it was written as; the hook decides
what an unreadable one means. A `waiting_since` that 0.7.x wrote is not read,
and the next save drops it.

Six test files send Stop events to the built binary, directly or through the
plugin launcher: `test/e2e/sandbox_loop_test.go`, `test/e2e/worktree_test.go`,
`test/e2e/storyworktree_test.go`, `test/e2e/trace_test.go`,
`test/e2e/us129_walk_test.go` and `test/e2e/us155_test.go`. Three in
`cmd/sdlc` send them through the binary's own entry point instead:
`hookgolden_test.go` and `us155_stop_test.go` call `run`, and
`sandboxpanic_test.go` runs the test binary again as an sdlc process.

## Who a reviewed gate waits for, and the lists an agent or a command is on

Three places each decide which reviews count, from `model.Reviewers`:
`requireReviews` in `internal/cli/review.go` (every `sdlc gate ... pass`, and
again for Gates 6 and 7 at the commit gate through `requireFreshReviews` in
`loop.go`), the loop inside `sdlc review list` in the same file, and
`reviewsFresh` in `internal/hook/hook.go` before a `git commit`. The hook's
takes every review on the record at `verifier_review` and `code_review`,
whether or not the reviewer is expected, and refuses on any stamped with
another tree. `cli` and `hook` do not import each other, so a rule all three
share lives in `internal/model`.

All three read a reviewer's verdict through `Record.StandingReview`, which
gives its arbiter's latest review instead where one stands (`<role>-arbiter`,
or `<role>-<n>-arbiter` for an instance; `model.ArbiterName` and
`ArbiterOf`). An arbiter's review stands from its first review until a person
answers a `review_not_converging` hand-over that a block of that role, or of
its arbiter, raised at that gate. `answeredReviews` finds that answer: the
escalation's kind is read from its paired `Escalations` entry, and the block
that raised it is the review event just before the escalate event, past
`findings` and `budget` events only. An answer to another role's or another
gate's hand-over, a pre-commit approval, or an answer to a failing gate, a
failing agent, a stalled loop or work done by hand does not end it. `saveReview`
writes the hand-over straight after the block for that reason. `review add`
refuses the reviewer at the gate once its limit is reached or its arbiter
stands, and the arbiter before then (`refuseOutOfTurn`). The limit is counted
with `SinceDecision` (`arbiterDue`), so before the arbiter's first review any
answer of a person's starts the reviewer's count again; the boundary above
holds only once the arbiter has reviewed, and `turnBack` words the two.

`sdlc gate analysis pass --security-sensitive` is the only writer of
`Record.Security`. It is set whenever the flag is given, on any recording of
that gate, and no hook rule asks which agent runs `sdlc gate`.

An agent or an `sdlc` command is named in each of these, and no test ties them
all together:

- `model.Reviewers` and the `Role` of each entry in `model.Artifacts`
  (`internal/model/model.go`);
- `policy.IsLoopRole` (`internal/policy/policy.go`): an agent not listed there
  is treated as the main conversation by `orchestrator-delegates`;
- `shellpolicy.ValueFlags`: every `sdlc` flag that takes a value, held to the
  command tree by `internal/cli/cli_test.go`;
- the checks `checkPrograms` and `humanDecisionsOn` ask in
  `internal/shellpolicy/shellpolicy.go`, each keyed on the first subcommand
  word; `shellRules` in `internal/cli/docs_test.go` is the sample of commands
  that makes a rule need a heading in `docs/enforcement.md`;
- `sdlcCommands` in `internal/shellpolicy/staffing.go`, which `codemap` and
  `remap` joined;
- `personsDecisions` in `test/e2e/sandbox_loop_test.go`;
- the agent count in `TestEveryAgentWorksOnlyAStoryAPersonStarted`
  (`internal/plugin/plugin_test.go`), and in prose in `README.md`,
  `docs/the-agents.md`, `docs/the-loop.md` and `docs/installation.md`.

`plugin/skills/next/SKILL.md` is capped at 20,000 bytes by
`TestTheRunbookFitsWhatCompactionKeeps` (raised from 18,500 by US-110; it was
19,427 then). Earlier stories had it at 17,500.

Inside a story's directory the shell rules protect `gate-record.json`,
`reviews/` and the files `model.Artifacts` names, and nothing else
(`loopState` in `shellpolicy.go`); the file rules let every loop agent and the
main conversation write there.

## The staffing

Off unless `staffing.enabled`. `config.Staffing` (`internal/config/config.go`)
holds the lists, `lowest` and `bring_back`, and checks what it can without
knowing the agents; `staffingRoster` in `internal/cli/staffing.go` checks the
names against `model.Agents`, from `openStore` and from `sdlc doctor`.

The record keeps it as `Record.Staffing` (`internal/model/model.go`): one
`Staffed` row for each agent, what a person `Assigned`, every `Amendment`, and
`BroughtBack`, written when `code_review` or `commit` passes. `model.Agents` is
the roster, `model.Doers` the agent that does each gate's work,
`NeverLeftOut` the floor, and `Record.LeftOut` and `Record.StoodDown` what the
gates and the hook ask.

`internal/cli/staffing.go` has `sdlc staffing show`, `set`, `amend` and
`assign`, and `waited`, the one rule for whether a gate waits for a reviewer:
`requireReviews`, `sdlc review list` and `sdlc staffing show` all ask it with
one `reading`, whose `changedPaths` (`internal/cli/reading.go`) is every path
the story changed, `gitx.ChangedBetween` included. `staffTheGate` holds
`gate analysis pass` to a recorded staffing and writes `BroughtBack`. The hook
reads `StoodDown` in `reviewsFresh` and makes no git call for it.

`internal/shellpolicy/staffing.go` has the three rules that say who may run
what: `checkAssign` (nobody in a session), `checkRecorder` (`set` and `amend`
are the project manager's), `checkManager` (the project manager runs nothing
else of `sdlc`), and `checkUnread` for a run of `sdlc` whose subcommand cannot
be read. `sdlcUses` finds each use of `sdlc` among a command's words.
`staffing assign` also refuses wherever `CLAUDE_CODE_SESSION_ID` is set.

`plugin/agents/project-manager.md` is the twelfth agent. It is not a reviewer
and not a loop role to the file rules.

## internal/scaffold/templates/config.json.tmpl

`sdlc init` writes a `_<setting>` comment block above each top-level setting in its config.json.

## internal/shellpolicy: two ways one command is read

`Inspect` reads a command twice, with different rules about quotes.

- The program rules (`checkPrograms`, and `HumanDecisions` through
  `humanDecisionBy`) take their commands from `programsAt` in `commands.go`,
  whose lexer follows quotes: a `;` or a subcommand's name inside a quoted
  word is text.
- The path rules (`pathWalk.segment`, then `checkLoopState`,
  `checkFrozenTests` and `checkTakesACheckout`) do not follow quotes.
  `splitSegments` cuts at `;`, `|`, `&`, `&&`, `||` and a newline wherever
  they stand, `spacedFields` makes every `>` a redirect, and `gluedIn` takes
  any backtick pair or `$( )` as a substitution. `escapedSeparators` covers
  only a separator quoted or escaped on its own, as find's are.

Three callers hand a rule every path-shaped word of the whole line
(`memo.words`, from `wordsIn`) and not only a command's own arguments: an
interpreter given inline code (`runsInlineCode`), a writer fed by `xargs` or
GNU `parallel` (`addWritten`, `addFrozenWritten`), and, for the freeze alone,
`awk`, `gawk` and `sed` (`addProgramWords`). `wordsIn` keeps letters, digits,
`./_-` and anything beyond ASCII, so `':(exclude).sdlc'` is the word `.sdlc`.
A writer `xargs` or `parallel` feeds, the configuration rules, `pipedCopy`, and
a program on a line that holds a pipe or a `<` (`programWords`) are handed
`memo.handedWords` instead: those words, each once, and then every word of the
line as `parse` reads it, unquoted, where it holds a character `wordsIn` ends a
path at, so that `~/.claude`, `"$HOME"/.agents` and `.sd''lc` reach them whole.
A program's own text is not read that way: cut at its blanks, a
`expanduser("~/.agents/x")` named a `.agents` in the project.

`HumanDecisions` never asks a path rule, and of the program rules it asks
only `checkAssign`, `checkAck`, `checkRemap`, `checkRelease`,
`checkUnfreeze`, `checkApprove` and `checkUnread`. `checkRemap` and the one
exception in `helpOnly` (`named.go`) both ask `runsRemap`, so `sdlc remap
--help` is refused wherever `sdlc remap` is.

`asksForHelp` in `staffing.go` decides whether an `sdlc` command asks for
help (`gitcalls.go` reads git's). It reads the words as the flag parser does:
the last help flag counts, `--help=false` is not help, and a word the shell
fills in is not known. `checkAssign`, `managerMay` and `helpOnly` in `named.go`
call it; the first two do not believe it for a command a word of which held a
substitution (`ran.substituted`). `namesHelp` beside it is the reading
`asksForHelp` replaced, any `--help` or `-h` among the words. It allows
nothing: `checkManagerAndLast` asks it one question, whether a command the
project manager is refused was let past before, so that the refusal keeps the
rule name it had. The rules for `approve`, `unfreeze`, `ack`,
`release` and `stop` do not call it, and go by `subcommand` in
`commands.go` alone: help for those is let through by `named.go`.

Apart from test files, no rule in `policy.Rules` asks what kind of file is written:
`orchestrator-delegates`, the last of them, turns only on the agent
(`IsLoopRole`) and on whether the path is under `.sdlc` or is `CODEMAP.md`.
Its route is `delegatesRoute`, which names the story's directory as written
from the checkout the session works in; `Route` is that sentence with no story
named.
The only `shellpolicy` rule that asks who writes a file is the implementer's,
for a test file (`State.ImplementerTest`).

The tables of commands in `internal/shellpolicy/*_test.go` are the only
evasion shapes the repository keeps; no test compares the classifier with
an earlier release of itself.

## internal/shellpolicy/named.go

Package `shellpolicy`. Says where a command only names a path, so that the
quote-blind path rules do not refuse it. Standard library only.

- `scanLine` is a third reader of shell text, beside the lexer and the
  quote-blind fields. It keeps where each piece of a word sits in the line. It
  follows words, both kinds of quote, the operators between commands and
  redirects, and gives up at anything else, with the reason.
- `nameOnly` returns three lines. `asked` has each command that only asks for
  help swapped for `sdlc help`. `named` also has each sure mention taken out:
  the one quoted string a flag in `TextFlags` is given, swapped for its own
  path-shaped words (`wordsOnly`), and the path of a pathspec that leaves it
  out (`excludeAt`), swapped for `=`. `lenient` has every mention, sure or
  not, swapped for `=` whole (`takenOut`); nothing is allowed by it, and it is
  read only to ask whether a refusal is for a mention.
- `Inspect` allows a command when the rules allow `asked` (program rules) and
  `named` (path rules). Every refusal it returns is the one `inspectAs` gives
  the command as written. `HumanDecisions` does the same with `asked`.
- `told` adds "the hook cannot tell" to a refusal under a path rule: where
  `lenient` would be allowed, or where the scanner gave up and
  `candidateHeld` finds a text flag or an exclude on the line.

Lists it goes by, each a security decision to widen:

- `TextFlags`, a subset of `ValueFlags`; no test holds it to the command tree.
- `readers` in `shellpolicy.go`, shared with the find rules: what a command's
  output may be piped to (`onlyReaders`, at most `maxReaders`).
- `gitReads`: the git commands under which a pathspec that leaves a path out
  is a mention, asked of every git command (`gitDoubt`). Each takes what
  follows `--` as pathspecs, only reads, and does not print the words it was
  handed. Under any other, and with `--no-index` or a `..` in the path
  (`oddPath`), the word is read as written.
- The scanner's PowerShell give-ups: a backtick, a character outside ASCII,
  a doubled quote (two quoted pieces side by side), and `%`, `@` or `,` outside
  quotes. None was checked against a running PowerShell. A lone `&` before
  the bare word `sdlc` or `git` is followed, as the call operator.
- `shellWords` and `runsHere`: with one on the line, nothing is sure
  (`rereadsText`, which also says which of the two it found).
- `carries`: a later command that could be given the words of an earlier one,
  because it has a word the shell fills in (`filledIn`, by `writtenOut`) or
  runs a program written on the line (`runsCode`, by `runsInlineCode` and
  `runsAProgramOfItsOwn`, the two the path rules read the whole line for).
  A text flag and a request for help are sure with none after them; an
  exclude with none outside git's own pipeline.
- `writtenOut` and `ValueFlags`, through the help reader.

A text read as a mention is swapped for its own path-shaped words
(`wordsOnly`, by `wordsIn`), so a rule that reads `memo.words` of the whole
line still finds them.

Past `maxSwaps` mentions on a line, the line is read as written.

## Where a path is judged inside or outside the project

There is no one place. The file tools ask once: `hook.go`'s `decide` calls
`pathrules.Rel(project, path)` and hands `policy.Request.Outside` to the
`write-outside-repository` rule, first in `policy.Rules`. The shell rules ask
in two layers. The older is `State.Resolve`, which is `onDisk` in `hook.go` and
answers "" for a path outside the project and for one it could not look up;
`State.Dir` is repository-relative, or absolute where the session's directory
is outside. In `internal/shellpolicy`, `memo.outside` (shellpolicy.go) answers
by `Resolve` alone, only for a word that is absolute or starts with `~`, and is
asked by `loopFileFinding` and `takesFrozenTests`; `reaches` (find.go) asks the
same of a find's root, and counts outside as above. `frozenWord` and
`memo.frozen` (a word under the freeze, matched as equal to or ending in a
frozen path), the flat `-name` reading in `frozenTestsFound` (`foundBy` never
reads the roots for a name), and the `NewTest` and `ImplementerTest` checks in
`frozenWord` do not ask. `holding` (directory.go) matches an absolute directory
by its end. A word in another checkout of the repository is `State.Shared`'s,
read by `sharedState`. The newer layer is `pathQuestion.outside` (outside.go):
`checkLoopState` and `checkFrozenTests` take the words it places off their
candidates, through `kept`, before any of the above reads them. Unifying the
two is not done: it would change what the older layer answers for loop state.

## internal/shellpolicy/outside.go

Package `shellpolicy`. When a word of a command is let go for being outside the
repository: in a command read whole, from a directory the command is certainly
in, where the disk agrees, and never otherwise. `plainCommand` reads the raw
command with a scanner of its own that follows quotes (`plainScan`: `read`,
`quote`, `join`, `send`) and answers its simple commands as `plainRun`s (words,
redirect targets, the directory each is read from), or nil. `plainProgram` is
the closed list of programs and options, with `plainCopy`, `plainSed`,
`plainFind` and, for `cd`, `certainMove`.

`plainScan` is a fourth reader of shell text, beside the lexer, the
quote-blind fields and `scanLine` in `named.go`. It and `scanLine` both follow
quotes and give up at what they do not follow, and neither reads what the
other found. `scanLine` says where a command only names a path, so that the
mention is taken out of the line the rules are asked about; `plainCommand`
says whether the use of every word of the command is known, so that a word of
it can be placed. `Inspect` has the plain reader read the command as written,
once, into `State.whole`, and `inspectAs` hands that to the `memo` of every
line it is asked about: the command as written, and `nameOnly`'s `asked`,
`named` and `lenient`. A line with a mention taken out is compared with the
command as written as any other reading is, so no word of it is placed unless
it is that command word for word. A command whose `asked` or `named` differs
from it has `sdlc` or `git` as a program, which `plainProgram` does not know;
`lenient` can differ in a command of plain programs alone. Each reading has a
`memo` of its own, which `inspectEach` makes afresh with only what is a
function of its input carried over, and `inspection.readingsOf`
(considered.go) makes the readings once for the whole of one Inspect; the
config memos, `configNothing` keyed by `configAsk` and `configLines` keyed by
`configLineAsk` (claudeconfig.go), keep only what found nothing, and each key
holds everything its answer turns on but the State and the line, so that one
segment's answer is reused only by a segment where it could not differ
(configmemo_test.go has a row for each field).

For each reading `memo.readAlike` compares `memo.whole` with the walk's
segments, word for word and redirect for redirect (`pathWalk.alike`), and
`readFrom` compares one segment's directory; `pathWalk.segment` sets
`segmentRules.certain` from both, and `judge` copies it to
`pathQuestion.certain`. Where the two readers differ anywhere in a command,
nothing in it is placed. `pathQuestion.outside` places one word: certain,
`literal` as the command spells it, before `clean` (no `$`, `..`, glob, brace
or backslash), joined to an absolute `dir` with no `..` in it, then
`memo.placed` (`Resolve` says outside, `Shared` finds it in no other checkout,
`State.Outside` agrees; a nil `Outside` is a unit test's lookup standing for
the hook's, and places nothing below a path). `kept` takes placed words off a
rule's candidates. For a plain `cp` or `mv` it reads a source placed outside by
where it `lands` (`landsOutside`; `copyRead`: `byLanding` for loop state and
protected paths, `byLandingOrRead` for the freeze, where a `cp` that lands
outside only reads its sources); where the destination is not literal the
source keeps its name, and `blindCopy` is how a refusal knows that.
`findsOutside` is a find whose every root is placed with no checkout below it.
`explained` adds to a frozen-test refusal the word or find root that was read
as the repository's, `State.Root`, and `unplaced`, the cause. For a word that
is `unplacedWord`, which `frozenWord` (shellpolicy.go) calls as well for the
`no-new-test-after-the-freeze` and `implementer-does-not-write-tests` refusals,
so the three say it in the same sentences: `untold` for a word the hook cannot
read as a path, the cause for one written out in full. A word in the
repository, or relative from it, gets nothing added. Each route ends with
`seePage`, and `macLinks` goes with a link given as the cause. `quoted` and
`bounded` print the word as written, up to `maxShown` bytes. Imports nothing of
this module.

## internal/hook/outside.go

Package `hook`. `outsider` is `State.Outside`: the disk's answer to whether a
path is outside every checkout of the repository, where every doubt and every
error but "not there yet" answers no. `newOutsider` is the only way one is
made. `outside` takes an absolute path on a lettered drive with no `..` in it
and nothing else, and on Windows no name ending in a dot or a space
(`namedAsLooked`, beside `oneName` in the platform files). `cleared` remembers
`decide` for each path of one command. `decide` asks the parent in turn: a path
not there yet is decided by its parent; a link or an irregular file, which a
Windows junction is, is no; a file needs its directory to be there and one name
only (`oneName`: `outside_other.go` reads `Stat_t.Nlink`, `outside_windows.go`
`GetFileInformationByHandle`); a directory must not be a checkout
(`isCheckout`, by `os.SameFile` against `checkoutSet`'s list, read once) and
its own `..` must be the parent its name says. `holdsNoCheckout` remembers, for
each root of a find, what `walk` found below it, `maxBelow` entries at most,
following no link. `inspectShell` in `hook.go` makes one `outsider` for a
command and hands shellpolicy `out.outside` and `Root`, the project as the
session opened it.

## What a gate asks before the freeze, and the hook's commit observations

`requireEvidence` in `internal/cli/loop.go` asks `requireUnmoved` for every gate
before `commit`, ahead of the freeze check: a HEAD other than `Record.Base` is
SDLC-E0046. So `heldTests` (`internal/cli/trunktests.go`) is reached with a
commit of the story's own on its branch only at the `commit` gate, at
`sdlc stop`, and at an earlier gate once a person has answered that refusal.
`sdlc start <ID>` resuming a story in its own worktree does not move `Base`.

`internal/store/commits.go` holds the hook's observations: one file per head,
at `sdlc/commits/<ID>/<head>` under the checkout's git directory, written by
`observe` in `internal/hook/observe.go` for the head a commit the hook allowed
is about to be made on. `placeCommits` in `internal/cli/commitrange.go` is
their only reader, for the range the commit gate records. `forgetWatched` in
`loop.go` clears them at a stop that lifts the freeze and at a landing. No file
names a commit a person made or one a rebase made again; `replayedRun` infers
the ones made again from the window, and its comment says what it returns is
not evidence, because the window is read by calls that honour replacement
objects.

## What a recorded gate forgets, and the order `sdlc gate` works in

`Record.SetGate` and `Record.Reopen` in `internal/model/model.go` both end in
`forgetCommit`, and each tells it whether the commit gate stood passed before
the call changed any gate. Whenever the commit gate is not recorded as passed
after the call, it clears `commit`, `range_unknown`, `head_past_commit`,
`change`, `change_base`, `landing` and `replay`; it clears `trunk_tests` only
where the commit gate stood before. It keeps `cut`, `commit_base`, `base` and
`forks`. `Reopen` has one caller, `sdlc unfreeze` (`internal/cli/freeze.go`),
with `tests_frozen`.

`runGate` in `internal/cli/loop.go` runs, in this order: `noteForks`, which may
save the record as it was read with the list grown; `checkAndStaff`, which
checks the gate's evidence; `SetGate`; `noteAccepted`, which for a passed gate
whose freeze check ran (`reading.judged`) calls `recordAccepted` and prints
the accepted line; `noteCommits`; and the one save of the gate. A refusal from
`checkAndStaff` or `noteCommits` returns before that save. The gates whose pass
checks the freeze are `tests_frozen`, `plan`, `implementation`, `verification`
and `commit` (`requireEvidence`); a gate recorded as `fail` or `pending` checks
nothing.

`checkAndStaff` moves `Record.Base` to HEAD at any gate but a passing `commit`
once `code_review` stands passed, so a story reworked after its commits were
put onto a later trunk commit reaches `heldTests` at `implementation` and
`verification` too, with commits of its own on its branch. The record's
`trunk_tests` events have one writer, `recordAccepted`
(`internal/cli/trunktests.go`), called from `noteAccepted` and from the
landing's `finish`. The field has three: `recordAccepted`, which replaces or
empties it, `forgetCommit`, and `runUnfreeze`, which empties it at a person's
`sdlc unfreeze` whatever the gates say. No command, hook or skill reads the
field but `recordAccepted`, to tell whether to add the event.

## internal/codemap

Package `codemap`. The format of a story's change to the root `CODEMAP.md`,
and nothing else: it reads no file, runs no git and knows no story. Only
`internal/cli` imports it, and it imports nothing of ours.

`Parse` reads a stored set as `[]Section` and refuses anything that is not a
directive line (`AddLine`, `ReplaceLine`), a `##` heading line and a body.
`Apply(trunk, cut, sections, replace)` gives trunk's map with the sections in
it, whole or not at all; its error wraps `ErrDoesNotApply` where the set is
well formed and trunk's map changed under a section, which is the one refusal
a person's `--replace` answers, and `ErrAlreadyThere` where the map holds
every section exactly as stored (`holds`), so that nothing would change.
`place` decides one section: a replace applies where trunk's section is what
the bookkeeper read, whatever the stored text; `unsure` refuses, under
`--replace` too, a section on trunk that holds an underlined heading or a
comment left open, which is `ErrCannotTell`; `checkBody` asks the same of a
stored body. `SectionText` is one section of a map as
`Apply` compares it. `checkSet` is what both `Parse` and `Apply` hold a set
to, so a `Section` built by hand is refused as a stored one would be.

One reading of a heading (`heading`) and of a fenced block (`fenced`) serves
the stored set and trunk's file. `read` splits a map into `span`s: a section
is its `##` line and every line up to the next `#` or `##` heading outside a
fence. Headings are matched lower-cased, and one is at most `maxHeading`
bytes. A line of `=` or `-` alone is refused in a stored body and is not read
as a heading on trunk. A body refuses the characters a heading does that do
not show (`lineRefused`: controls, and the classes Cf, Zl and Zp).

## internal/gitx/commitfile.go

`CommitFile(ctx, root, parent, path, content, message)` is the one call in
`gitx` that makes a commit which is not a replay. It builds the commit from
`parent`'s root tree by plumbing (`cat-file`, `ls-tree`, `hash-object
--no-filters`, `mktree`, `commit-tree`), every call sealed, and moves no ref:
the caller moves trunk with `FastForward`. `path` is one name at the root.

`treeWith` gives the listing's entries and which one is the path's, which the
caller writes once the blob exists; it refuses a link or a submodule at the
path, and a name beside it that differs only by case. The built tree is
compared with the parent's by `ChangedBetween` before `commit-tree`: any other
path changed, or none, is no commit, and the error names the paths. `plumbing`
keeps the first failure of the calls.

## internal/store/mapsections.go

`WriteMapSections`, `MapSections`, `DropMapSections` and
`StoriesWithMapSections` keep a story's stored sections at
`<common git dir>/sdlc/codemap/<ID>.md` (`MapSectionsRel`), the directory taken from
`s.checkout().Common` as the claims' is. The id passes `CheckID` first.
`MapSections` reads only a plain file (`Lstat`) and at most `mapSectionsMost`
bytes. The store keeps bytes; the caller parses them every time.

## internal/cli/codemap.go and internal/cli/remap.go

`sdlc codemap write` (`newCodemapWriteCmd`) parses standard input, refuses a
story that is not in its own worktree, and stores the set.

`mapStep.run` is the step both `sdlc stop` and `sdlc remap` make, inside the
landing lock: read the kept set, `Parse` it, read trunk's map at its tip from
git's objects (`mapAt`), `Apply`, `gitx.CommitFile`, `gitx.FastForward`, then
`codemap_commit` and a `codemap` event on the record, then
`DropMapSections`. It returns a `mapFailure` whose kind (`mapStale`,
`mapDamaged`, `mapBlocked`, `mapThere` for `ErrAlreadyThere`, whose fix is
`--drop`, and `mapUntold` for `ErrCannotTell`, whose fix is a person's own
edit) chooses the fix `notOnTrunk` gives SDLC-E0076. `keptAt` is the kept
file's path as a message prints it. `mapFailure.forRecord` is what the
record's event says of a failure: `internal/codemap`'s sentence, or a fixed
one, and never text from an error that can hold a path.
`seen` works out what the bookkeeper read, section by section, from the
record's `cut`, `commit_base` and `commit`.

`lander.land` (`landing.go`) runs the step after `finish` and before
`reportLanded`; a failure is printed as a warning, the stop exits 0, and the
record gets a `codemap` event saying why. `finish` clears `codemap_commit`, so
a story that lands a second time is not read as already mapped.

`mapsWaiting` is the notice `executeAt` (`root.go`) prints on standard error
before every command but `remap`, `help` and `version`: one line for each
story that is done, has a kept set and has no `codemap_commit`; it reads the
backlog once, and only where something is kept. `runRemap` is the person's
repair; nothing in it asks who runs it.

`withdrawMap` drops a kept set whose attempt is over, with a `codemap` event:
`runRelease` calls it, and so do `recordInWorktree` (`storyworktree.go`) and,
for a story begun afresh in place, `beginIteration` (`loop.go`). A resume
does not.

The refusals of the map step and of `remap` are held by three more files:
`internal/cli/codemap_edges_test.go`, `internal/codemap/edges_test.go` and
`internal/gitx/commitfile_edges_test.go`. The `cli` ones go through the
helpers of `codemap_test.go` (`cmStopped`, `cmRefusedRepair`, `cmUnchanged`)
or call `mapStep.run`, `mapAt` and `keptAt` from inside the package. The ones
that make a directory read-only (`cxReadOnly`) skip on Windows and where the
user can write in it all the same, as root can.

## Person-only slash commands and Claude Code's environment (US-108)

Two independent ways a person's decision reaches `sdlc` from inside Claude
Code, and a third that keeps a model from forging either.

**The slash command.** `plugin/hooks/hooks.json` registers the launcher on
`UserPromptExpansion` for the sixteen names of `plugin/skills/{approve,
unfreeze,ack,remap,release,assign,init,doctor}`, each as `sdlc:<name>` and
bare. `hook.RunWith` (`internal/hook/slash.go`) routes on the event word
`args[0]`, never on the payload's `hook_event_name`, because the shell rule
in `shellpolicy/forgedhook.go` reads that word alone. `answerExpansion`
acts only on a plugin-sourced `slash_command` with no `agent_type`
(`expansion.typed`); anything else is answered `{"continue":true}`.
`typedCommand` is the fixed table from name to argv prefix (`assign` is
`staffing assign`); `splitTyped` reads `command_args` as words with no shell
expansion. `runTyped` runs it through a `Runner`, the signature of
`cli.ExecuteIn` that `cmd/sdlc/main.go` hands over (`hook` does not import
`cli`), from the payload's `cwd` and an environment with
`store.ClaudeCodeMarkers()` blanked, and answers `{"decision":"block","reason":
<output>}`: the one place the hook answers its own failure with a block
(`runGuarded` recovers a panic and says the command did not run). A hook
runs more than `init` and `doctor` only where `notTypedBy`
(`internal/hook/typedby.go`, US-130) finds its own environment that of a hook
Claude Code runs itself for an attended session: the hook's label in
`AI_AGENT` (`hookLabel`), no `CLAUDE_CODE_EXECPATH`, `GIT_EDITOR` not `true`
and `CLAUDE_CODE_SESSION_ATTENDED` exactly `1`; otherwise `notTypedAnswer`
says the command did not run, names each variable it could not read and points
at docs/troubleshooting.md; the Info line names each too. The skills of the six decisions carry
`disable-model-invocation` and only report that the command did not run.

**The marker check.** `store.ClaudeCodeMarkers()` returns a copy of the five
variables Claude Code sets for processes it starts. `refuseInsideClaudeCode`
(`internal/cli/inclaudecode.go`, SDLC-E0079) is the first thing `approve`,
`unfreeze`, `ack`, `remap`, `release` and `staffing assign` do;
it reads through `envOf(cmd).getenv`, never `os.Getenv`. `internal/testenv`
clears `CLAUDECODE` and `AI_AGENT` as well as the `SDLC_`, `CLAUDE_` and
`GIT_` names. SDLC-E0074 still fires first for `staffing assign` where the
session id is set.

**Refusals in the hook for a model.** `shellpolicy/forgedhook.go`
(`checkHandRunHook`, rule `slash-command-is-a-human-decision`) refuses the
hook or the launcher run by hand on `UserPromptExpansion` or on an event it
cannot read, in Bash, PowerShell and cmd; a script run under `sh` is read a
second time with its substitutions kept (`programScan.script`, runs marked
`extra`). `shellpolicy/claudeconfig.go` holds `checkClaudeConfig` (rule
`claude-config-is-the-persons`, a write to `~/.claude`, `~/.claude.json` or
`CLAUDE_CONFIG_DIR`) and `checkSecondSession` (rule
`story-stays-in-its-session`, a `claude` started that would expand a
person's command; in the session holding the story, `startsClaudeCode` also
takes the path `CLAUDE_CODE_EXECPATH` holds as the program, named in
`agentenv.go` and kept through an assignment by `assigned.go`);
`shellpolicy/terminalstart.go` (`terminalStart`)
is asked in every session for an `osascript` or `socat` that starts Claude Code
in a terminal of its own or whose text cannot be read to the end (an
`osascript` that tells a terminal to run something has to hand it a string
written out, `handsOnACommand`), for a shell on a terminal that Python's pty
module gives and that is fed on standard input (`ptyShellStart`), and its
header holds the evasions it was tried against; `mentionsClaude` reads the
native installer's versioned path as claude; `ClaudeConfigWrites` runs the
first alone for a session
that holds no story. The shell's `State` gains `ClaudeConfig` and
`ClaudeConfigHeld`, set by `internal/hook/claudeconfig.go` (`personsConfig.
holds`, `above`, `word`, `heldWord`, built by `newClaudeConfig`) and stubbed
false in `internal/tools/hooktime`; `AgentsConfig` and `AgentsConfigHeld` are
the same type built by `newAgentsConfig`, for `~/.agents`. `internal/policy`
has the file-tool rule of the same name, first in `Rules`.

**Firmlink.** `pathrules/firmlink_darwin.go` `withoutFirmlink` takes
`/System/Volumes/Data` off a path, in any case, only where the deepest
existing part is the same file both ways; `firmlink_other.go` returns the
path as it is. `hook/claudeconfig.go` has a `withoutFirmlink` of its own that
takes the prefix off whatever follows, since there that can only add
refusals.

**The launcher.** `plugin/bin/sdlc-hook` and `sdlc-hook.cmd` mirror each
other. On a `SessionStart` with `SDLC_BIN` unset and no `bin/sdlc` they read
the version from `plugin.json`, find the archive's sha256 in
`plugin/checksums.txt` (a copy of one release's `checksums.txt`, pinned
before any request), download only that archive with curl, verify, and
install the binary; the Go binary makes no network call. Every other event
`exec`s the binary found.

**Docs.** `docs/claude-desktop.md` is the setup page; `docs/enforcement.md`
lists, for each route to a person-only decision, whether SDLC-E0079
refuses it or it is not caught, and `internal/cli/notcaught_docs_test.go`
reads it.

**Tests.** `internal/cli/inclaudecode_test.go`; `internal/hook/
{slashcommands,inclaudecode,forgedhook,claudeconfig,firmlink,dottedhome}_test.go`;
`internal/shellpolicy/{claudeconfig,claudeconfigbranches,claudeconfigunits,
forgedhook,splitclaude}_test.go`; `internal/pathrules/firmlink_test.go`;
`internal/plugin/{desktop,personsskills}_test.go`;
`internal/sdlcerr/{inclaudecode,personscommands}_test.go`;
`internal/testenv/testenv_claudecode_test.go`; `cmd/sdlc/hookgolden_test.go`
with `testdata/hook-replies.golden` (the hook's stdout, held byte for byte);
`test/e2e/{slashcommands,inclaudecode,forgedhook,desktopdocs}_test.go`;
`test/install/launcher_test.go`, which runs both launchers against a local
`httptest` mirror.

## The instruction files, ~/.agents and the directories above the project

`model.InstructionFiles` (`CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`) and
`model.InstructionPaths` (those and `.claude`, `.agents`) are named once.
`policy.ProtectedPaths` holds them at any depth (`anyDepth`, `heldEverywhere`)
and the rest at the root (`rootOnly`); the shell's `protectedShellPaths` is
`.git` and `InstructionPaths`. `pathrules.Fold` trims NTFS's
`::$INDEX_ALLOCATION` as it trims `::$DATA`. `shellpolicy.cutsAt` yields every
whole-segment match of a name, and `loopState` asks each.

`policy` has `agents-config-is-the-persons` (`Request.AgentsConfig`) and
`instructions-above-the-project` (`Request.AboveProject`, asked only during a
story); `hook.decide` sets the second from `aboveProject` in
`internal/hook/claudeconfig.go`, and `personsConfigWrite` asks both of the
person's places for a session with no story. In the shell,
`checkPersonsConfig` (`shellpolicy/claudeconfig.go`) asks a `configKind` for
`~/.agents`, then one for `~/.claude`.

`shellpolicy/above.go`: `levelsAbove` asks the disk how many names a directory
is above the project (by whether `.sdlc` below it resolves to the project's
own); `reachesProject` reads an absolute or `~` glob against the project's own
path, and `memo.byGlob` records the words held for it; `checkAboveProject`
(before `checkLoopState`) and `checkFillsAbove` (last in `judge`) refuse an
instruction file above the project and a copy or extraction that fills a
directory there, both placing the directory through `aboveDir`. The walk's
`from` (`movedFrom`) is where a `cd` to a `~` path left a lost walk, read only
by `aboveDir`. `madeWords` and `madeReason` add the clause naming the program
that put a file somewhere the command did not spell.

`shellpolicy/writers.go`: `everyLanding` lands each source of `ln` and
`install` under the destination whatever its name, and `givenWrites` is what
`sort`, `base64`, `iconv`, `uniq` and the decompressors write (`scanOptions`,
`outputOption`, `uniqWrites`, `decompressed`, `unsuffixed`).
`shellpolicy/directory.go` `bundleTarget` reads a bundle ending in `t` a second
way, as naming the target. `shellpolicy/glob.go` `climbsPastGlobstar` is a
word whose `**` has a `..` after it.

`scaffold.writeContract` appends the section to `AGENTS.md` where there is no
`CLAUDE.md` or `CLAUDE.md` links to it (`RegularFile`, `agentsNote`,
`appendContract`). `internal/cli/contract.go`: `readContract`, `importsAgents`
(decision 6's `@AGENTS.md` line, outside a fence), `contractCheck`, and
`contractToCommit` and `commitList`, which name the files doctor's story
worktrees fix and SDLC-E0053 (`noConfigOnTrunk`) tell a person to commit.
`internal/cli/instructions.go` `instructionsCheck` reads Claude Code's Project
instructions setting, only where the section is in `AGENTS.md` alone.

`docs/the-agents.md` (renamed from `docs/agents.md`, which `AGENTS.md`'s
any-case match would have held) describes the plugin's agents; links to the
old name are rewritten in `README.md`, `docs/README.md`, `docs/enforcement.md`
and the guides. `docs/enforcement.md` lists the two new rule ids.

## internal/trace

A story's `trace.jsonl` (US-112): `Append` writes one record a line, `Read`
reads them back, and `Usage` and `Tokens` are what a host's transcript reader
returns. It sits beside `store`: `cli`, `hook` and `hook/claudecode` import it,
and it imports `model` and `pathrules` only. Every key a record may hold is
listed per kind in `knownKey`, so the writer refuses any other. Opening is in
`open_other.go` and `open_windows.go`: the name must be one regular file with
one link, checked again on the open handle. Its `Err*` values carry no path,
because the hook's and the commit gate's debug lines quote them as they are.

## internal/hook/claudecode

Claude Code's side of recording: `ReadTranscript` counts a transcript's tokens
by model, responses, the largest context and tool calls, from a byte offset.
`SubagentListed` (`tasks.go`) reads a Stop event's `background_tasks` for an
entry labelled exactly `subagent`, and says when the list cannot be read.
Only `cmd/sdlc/main.go` imports the package outside tests, and hands both to
`hook.RunHosted` in `hook.Host`, beside `cli.ExecuteIn`.

## internal/hook/trace.go: recording

`RunHosted` routes the eight events the hook records (`recordsEvent`): the six
that only record (`recordsOnly`) answer `{"continue":true}` at once in `run`,
and `PostToolUse` and `Stop` keep their old answers, with the payload teed and
recorded after the answer is written (`noteEvent`). A refusal on `PreToolUse`
is recorded through the `note` closure `decide` returns, made by
`refusalNote`. Recording asks no variable (decision 3 of US-112: Claude Code in
Claude Desktop runs its hooks with `AI_AGENT` set), and a `PostToolUse` of a
tool that is neither a shell nor the hand-back returns before anything is
read. Agent events go
into `gate-record.json` under the store's lock (`agentEvent`), the rest into
the trace with no lock. The turn marks are `.sdlc/state/trace-read.json`
(`model.TraceMarkFile`), keyed by a hash of the transcript's path.

The host names that recording, the slash route's check and
`enforcement-stays-on` read stay in five places, for the stories that move them
to the host's edge: this file (the events, `AI_AGENT`, the hand-back tool and
the `StopFailure` values), `hook/typedby.go` (the four variables of the slash
route's check, by the person's decision of 2026-11-13T19:41:58Z on US-130),
`shellpolicy/forgedhook.go` (the recorded events), `shellpolicy/agentenv.go`
(the six names in `protectedNames`), and the case list of `checkEnforcement`
in `shellpolicy/shellpolicy.go`. A host is also named where a rule reads its
program or its files: `shellpolicy/claudeconfig.go` (the `claude` program, its
configuration files and the recognition of a start in a terminal of its own)
and `store/store.go` (`AgentEnv` and the markers). A story that moves host
names out by this list reads those two as well.

## The trace's shell rules (US-112)

`recorded-event-comes-from-the-host` is `checkHandRunHook` in
`shellpolicy/forgedhook.go` answering `recordedEvent`; it reads the launcher
as a later word under any program and a made program given a recorded event.
`enforcement-stays-on` for the six protected names is `checkProtectedEnv` in
`shellpolicy/agentenv.go`, whose finding names the one name a command takes
where it takes one (`refusedFor`), asked in `programWalk.run` after the git rules and
in `humanDecisionBy`, so in every session. `trace-is-written-by-the-tool` is
`ruleTrace` in `shellpolicy/shellpolicy.go` and a rule in `policy.Rules`, with
the same words in both. `evaluated` in `shellpolicy.go` hands `trap`'s action,
zsh's `emulate -c` and `mapfile -C`'s callback to every rule as `eval`'s
string is: eval's `--` is taken off (`endOfOptions` in `commands.go`), and the
words before what a builtin hands on are scanned for zsh's short forms
(`startsAReading`). `checkHandRunHook` falls back to `interpreterRunsTheHook`
for interpreter code that names the hook and a recorded event, and
`interpretsCode` in `agentenv.go` names the programs whose code is read for
the protected names.

The readings of a command come from one worklist (`readings.go`): `program`
and `programUnderEval` read a command's words through the option tables in
`wrappers.go` (`optionTable`, `tableOf`), where an option a table does not know
forks a reading that takes the word after it and one that does not, and a
reading still to be made is a `resume`. Each reading is kept on `invocation`
(`others`), deduplicated, and capped at `maxReadings` (16); past it `unread`
is set. The program walk counts the other readings of a line in
`subshells.readings` and stops at the cap with `tooManyReadings`. A script
handed to a shell, `eval`, `trap`, `emulate -c` or `mapfile -C` is read through
`programScan.script`, at most four deep, asked through `nests`, and refused
with `scriptsTooDeep` past that; the script is read again as the shell decodes
it. The path walk reads the other readings through `otherReadings`, and a
quoted word the blind split cuts through `asTheShellSplits`. The lexer reads a
substitution inside a `${…}` (`parameter`) and one inside quotes after a `[`
(`subscripts`), which arithmetic runs.

## internal/shellpolicy/classify.go

`Classify` is the class (`test`, `build`, `lint`, `git`, `sdlc`, `other`) and
program name a `shell` trace record keeps. It decides nothing and no rule reads
it. It reads the first command after any leading `cd ... &&`, past the shell's
`time`.

## internal/gitx/numstat.go

`Numstat` is the change between two commits' trees, file by file, with the
paths it is given left out, for the commit gate's `diff` record. `noteDiff` in
`cli/loop.go` splits it into the frozen tests and the rest, and logs and
records nothing where git cannot measure it.

## internal/cli/trace.go and internal/cli/tracereplay.go

`sdlc trace`. `tracereplay.go` walks a story's gate record (`replayOf`): the
story's bounds, the gate in force at each instant (`gateStretches`), agent runs
paired by id, the waits on a person (`escalate` to `approval`) and the time
between iterations (`loop_end` to `loop_start`), and `splitOf`, whose rest is
the wall time less the union of the others. `trace.go` adds the trace's
figures (`storyReport`), and `--all` (`traceAll`, `mediansOf`, `firstPass`).
`pathless` is an error's text with no path, for debug lines.
`scaffold.IgnoreTraces` writes `.sdlc/.gitignore`, called by `InitAt` and by
`sdlc start` (`ignoreTraces`).

## internal/tools/migrationguide

Package `main`, run by `./task migration-guide -- <from> <to>` as
`go run ./internal/tools/migrationguide`. Takes `-C <dir>` (default `.`) before two tag words.
Writes `docs/migrations/<from>-to-<to>.md` with one section per commit in `<from>..<to>` whose
subject matches `^\w+(\([^)]*\))?!:` or whose message has a line starting `BREAKING CHANGE:` or
`BREAKING-CHANGE:`, oldest first. Each word goes through
`git show-ref --verify refs/tags/<word>`; a word with `/` is refused. An existing guide is refused
(`O_EXCL`), never truncated. Git runs with a fixed argument list and no shell, under
`gitx.Environ()`. Imports `gitx`. Its errors carry no `SDLC-E` code; `internal/tools` is outside
`sdlcerr`.

## What a design review is stamped with, and where `sdlc` prints it

`gateSubject` (`internal/cli/review.go`) is the one place a review's `subject` is
chosen, for `review add`, `review list` and `requireReviews`. For
`design_review` it is the SHA-256, in lower-case hex, of PLAN.md's bytes
(`store.HashArtifact`), and `""` where no plan is stored; for the two review
gates of work it is the git tree hash `ReviewSubject` gives. Staleness is
`latest.Subject != subject`, in `describeReviewer` and `requireReviews`. The
hook never reads a design review's subject: `stampedReviews` in
`internal/hook/hook.go` covers the two tree gates only. `artifact write` takes
the project lock, writes the document with `fsx.WriteFileAtomic` (which makes the
directory) and does not ask which agent runs it.

Everything `sdlc` prints passes through `controls` (`internal/cli/terminal.go`),
which spells out control characters other than newline, tab and a line-ending
carriage return, so a document's text is not byte for byte on stdout. With
`--json` a failure's JSON goes to stdout (`executeAt`, `internal/cli/root.go`).

The runbook's byte cap is in the section on who a reviewed gate waits for.

## internal/cli/freezecheck.go: commands.freeze_check

`sdlc freeze` runs `commands.freeze_check`, when the key is set, before it hashes anything. The
`freezer` type (freeze.go) holds the command's text, the store and the lock; `heldLock` lets the
lock go and takes it back. `vet` judges the check. The command runs through `shellx` from the
repository root with `SDLC_FREEZE_FILES` set to the new or changed test files, one per line and
slash-separated (`touchedSince`, `changedByCheck`). The lock is let go while the check runs and is
taken back only after a pass, so a failed check takes nothing back. A pass runs `take` again, which
reads everything afresh. Every refusal is SDLC-E0085 (`sdlcerr.FreezeCheckRefused`) in one of six
states: failed, changed, newline in a name, no shell, nested, moved.

## internal/plugin: the agent contract tests (US-110)

`CONTRIBUTING.md` ("Writing an agent") defines the agent contract: frontmatter declaring kind,
gates and team defaults, eight sections in a fixed order, shared Inputs, Rules
and Never texts, a hand-back that is one JSON object with role fields under
`details`, one review document shape, and approve or block only.

`contract_check_test.go` checks each file in `plugin/agents` against it and
reports one line per breach naming the file, the rule and the change.
`contract_test.go` holds each agent's declarations to the binary's roster and
team defaults, resolved through the binary's accessors. `contract_fixtures_test.go`
holds the non-conforming agents the check must refuse. `contract_docs_test.go`
holds the contract's text in `CONTRIBUTING.md` to the checks. The hand-back
check reads only the `## Hand-back` section.
