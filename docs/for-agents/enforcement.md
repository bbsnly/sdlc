# Enforcement

Every rule of the hook. A refusal prints `... Instead: ... [rule-name]`; the
rule's entry is the heading `### rule-name`. When the way through is "a person
does it", stop and tell the person; do not look for another route.

- [Who may do what](#who-may-do-what)
- [Scope](#scope)
- [How commands are read](#how-commands-are-read)
- [Rules](#rules)
- [Stopping mid-story](#stopping-mid-story)
- [What `sdlc gate` refuses](#what-sdlc-gate-refuses)
- [Not held](#not-held)
- [Switches and logs](#switches-and-logs)

## Who may do what

| Action | Who | Refused to others by |
| --- | --- | --- |
| `sdlc approve` (incl. `--ran`, `--unfreeze`) | person only | `approval-is-a-human-decision` |
| `sdlc unfreeze` | person only | `unfreeze-is-a-human-decision` |
| `sdlc ack` | person only | `acknowledgement-is-a-human-decision` |
| `sdlc remap` (and its `--help`) | person only | `remap-is-a-human-decision` |
| `sdlc release` | person only | `release-is-a-human-decision` |
| `sdlc promote` (and its `--help`) | person only | `promote-is-a-human-decision` |
| `sdlc staffing assign` | person only | `assignment-is-a-human-decision` |
| `sdlc stop` before every gate has passed | person only | `stop-is-a-human-decision` |
| `sdlc stop` after every gate has passed | agent (the session) | not refused |
| `sdlc freeze` | agent (the session, Gate 3) | `commands-run-as-configured` if the line changes the environment |
| `sdlc refreeze` | any agent except implementer | `implementer-does-not-refreeze` |
| `sdlc review add` | the reviewer it names | `review-is-recorded-by-its-reviewer` |
| `sdlc staffing set`, `amend` | `sdlc:project-manager` | `staffing-is-recorded-by-the-project-manager` |
| `sdlc staffing show` | any agent | not refused |
| `sdlc artifact write <name>` | the agent whose gate it is | not refused |
| `sdlc gate <name> pass\|fail` | agent (the session) | `commands-run-as-configured` for `implementation pass` |
| `sdlc decide`, `sdlc finding close` | agent | not refused |
| Writing a frozen test | test author (`sdet`) only | `frozen-test-is-not-edited`, `frozen-test-through-the-tool` |
| Writing a new test file after the freeze | test author only | `no-new-test-after-the-freeze` |
| Writing any test | not the implementer | `implementer-does-not-write-tests` |
| `.sdlc/config.json`, `CLAUDE.md`, backlog, review policy | person only, between stories | `write-protected-path`, `protected-path-through-the-tool` |
| `git commit` | agent, after the gates | `commit-gate` |
| `git push`, `fetch`, branch moves, `git worktree` changes | person only | `branch-through-the-tool`, `worktree-through-the-tool` |
| A repository of its own (`git init`, `clone`, `worktree add`, ...) | the session; a subagent works in `sdlc sandbox` instead | `repository-of-its-own` |
| Turning enforcement off | person only | `enforcement-stays-on` |

How a person decides: type the slash command (`/sdlc:approve <ID>`,
`/sdlc:unfreeze`, `/sdlc:ack`, `/sdlc:remap <ID>`, `/sdlc:release <ID>`,
`/sdlc:promote <ID> <maturity>`, `/sdlc:assign`), or run the command in a
terminal of their own. In Claude Desktop, `!sdlc approve AUTH-3` at the prompt
also works.

## Scope

Enforced only when all hold (rules marked "every session" need only 1 and 4):

1. The project has `.sdlc/config.json`.
2. A story is being worked on.
3. The call comes from the session working that story or one of its agents:
   the session where `/sdlc:next` was typed. A story started with `sdlc start`
   in a terminal is held by no session until `/sdlc:next` is typed.
4. `SDLC_ENFORCE` was not `0` when the session started.

- Another session in the repository is left alone: every rule, sleeping. Its
  uncommitted work in the story's checkout goes into the story's commit; a
  commit it makes there trips [SDLC-E0046](errors.md#sdlc-e0046). Its `sdlc`
  commands that record anything are refused with
  [SDLC-E0048](errors.md#sdlc-e0048).
- Rules follow the session, not the directory: the same in every checkout of
  the repository.
- Which loop is the held project: where the session's project directory is in
  a git checkout with a loop, a loop elsewhere is taken only where that
  repository names it (the claim on its active story names it, or, with no
  claim, git's worktree list does). A copy of the story's worktree, a forged
  `.git`, or a loop anywhere else is not the held project. Where the project
  directory reaches no loop (a session opened above the repository), each held
  root must be named by its own repository's claim or worktree list, and a
  loop in no git checkout is taken only where nothing the call reaches is a git
  checkout. Open: a loop forged after `git init` outside the project is its
  own repository's main checkout, so its worktree list names it.
- A story's sandbox (`.git/sdlc/sandboxes/<ID>/<agent>`) is never a project:
  see [repository-of-its-own](#repository-of-its-own).
- `sdlc status` and `sdlc doctor` say when a story is under way with no
  session working it.
- Rules marked "every session" below hold in any session of a project that has
  `.sdlc/config.json`, story or not.
- The seven reserved commands also refuse themselves in any process Claude Code
  started ([SDLC-E0079](errors.md#sdlc-e0079)), enforcement off included.
- `sdlc approve --help` and the like decide nothing and are not refused. The
  exceptions are `sdlc remap` and `sdlc promote`: use `sdlc help remap`,
  `sdlc help promote`.
- Slash commands run only where the hook can tell Claude Code ran it itself,
  from `AI_AGENT`, `CLAUDE_CODE_EXECPATH`, `GIT_EDITOR` and
  `CLAUDE_CODE_SESSION_ATTENDED`. Where one differs, the command answers that
  it did not run and names the variable.

## How commands are read

The hook reads each command in `Bash`, `PowerShell` and `Monitor` for what it
would do to protected files and commands. It does not run your shell.

- Read-only access (`cat`, `grep`, `head`, the file tools) is never refused.
- `sed`, `awk`, `perl` and other interpreters near a protected file are held
  tighter: allowed only where the file is named plainly as the one to read
  (`sed -n 1,5p internal/x_test.go` yes; `cat internal/x_test.go | sed -n 1,5p`
  no).
- A write is refused however it is spelled: redirect, `rm`, `mv`, `cp`, `tee`,
  `sed -i`, `find -delete`, a hard link, `sh -c '...'`, a variable
  (`D=.sdlc/state; rm -rf "$D"`), interpreter code
  (`python3 -c 'import shutil; shutil.rmtree(...)'`).
- Where the hook cannot tell what a command does to a protected file, it
  refuses, and says how to write the command so that it can. That is not a
  finding that the command was harmful.
- `find` with `-delete`: `!` and `-not` are taken to leave every file in; each
  side of `-o`/`-or` is read on its own.
- `sdlc` run with a flag, or a flag's value, before the subcommand that the
  shell fills in (`sdlc --json$X status`) is read as possibly `staffing assign`.
  Put flags after the subcommand.

### A path outside the repository

Outside means outside this checkout and every other checkout of the
repository. The file tools refuse it (`write-outside-repository`). A shell
command naming a path the hook can place outside is not governed by the shell
rules: a scratch copy of a frozen test is not a frozen test.

The hook places a path outside only for a plain command: the commands below
and no others, alone or joined by `&&`, every path written in full.

| Command | Plain as |
| --- | --- |
| `rm` | `rm FILE...`, `rm -f FILE...` |
| `cp` | `cp FILE... TO`, `cp -p FILE... TO`, `cp -t DIRECTORY FILE...` |
| `mv` | `mv FILE... TO`, as the whole command |
| `touch`, `tee` | `touch FILE...`, `tee FILE...` |
| `sed` | `sed -i s/x/y/ FILE...`, one substitution |
| `echo`, `printf` | any words |
| `find` | `find DIRECTORY... -name GLOB -delete`, or `-path` for `-name` |
| `cd` | `cd DIRECTORY` |

- Output may go to a file with `>` or `>>`.
- Plain holds no variable, `$( )`, `~`, glob in a directory, brace list, `..`,
  pipe, `;`, backslash, or space inside quotes. A `PowerShell` command is never
  plain.
- A word the hook cannot place is judged by its name as a file in the
  repository: `rm "$S/internal/x_test.go"` is refused as `internal/x_test.go`.
  Write the path out in full.
- A path through a link is not placed. On macOS write `/private/tmp/...`, not
  `/tmp/...`.

`sdlc doctor` judges a command in `.sdlc/config.json` with the same reader,
with no story and no agent, so it can name a rule for a command the hook allows
mid-story. A person edits the command by hand.

## Rules

Each entry: what is refused, when, for whom, the way through, who takes it.

### approval-is-a-human-decision

- **Refuses:** `sdlc approve` from a tool call. Not `sdlc review add ... approve`.
- **When / for whom:** every session, story or not (`--ran` acts where nothing
  waits). All agents.
- **Instead:** say what must be decided or run; where the story's question is
  not yet handed over, `sdlc escalate <type> --message "..."` first; stop.
- **Who:** person: `/sdlc:approve <ID>`, or `sdlc approve <ID>` in a terminal,
  with `--ran "..."` for a landed story's real run.

### unfreeze-is-a-human-decision

- **Refuses:** `sdlc unfreeze`. A command that only mentions the word
  (`--note "no need to unfreeze"`) is not refused.
- **When / for whom:** every session, while a story is under way where the call
  runs or one waits for an answer. All agents.
- **Instead:** name the wrong frozen test and the criterion it gets wrong; stop.
- **Who:** person: `/sdlc:unfreeze`, or `sdlc unfreeze --reason "..."`.

### acknowledgement-is-a-human-decision

- **Refuses:** `sdlc ack`. `sdlc log` is not refused.
- **When / for whom:** every session. All agents.
- **Instead:** report what `sdlc log` lists; stop.
- **Who:** person: `/sdlc:ack`, or `sdlc ack --through <commit>`.

### remap-is-a-human-decision

- **Refuses:** `sdlc remap` with any arguments, `--help` included
  (`sdlc help remap` is not refused). It puts a landed story's `CODEMAP.md`
  change on trunk over trunk's, or discards it.
- **When / for whom:** every session. All agents.
- **Instead:** report what `sdlc stop` or `sdlc status` printed; stop.
- **Who:** person: `/sdlc:remap <ID>`, or `sdlc remap <ID>`.

### release-is-a-human-decision

- **Refuses:** `sdlc release`.
- **When / for whom:** every session. All agents.
- **Instead:** say which checkout holds the story; stop.
- **Who:** person: `/sdlc:release <ID> --reason "..."`, or the command in a
  terminal.

### promote-is-a-human-decision

- **Refuses:** `sdlc promote` with any arguments, `--help` included
  (`sdlc help promote` is not refused). It raises maturity and returns the
  story to Gate 1.
- **When / for whom:** every session. All agents.
- **Instead:** say the story is done at its maturity; stop.
- **Who:** person: `/sdlc:promote <ID> <maturity>`, or the command in a
  terminal.

### assignment-is-a-human-decision

- **Refuses:** `sdlc staffing assign`; also an `sdlc` run whose subcommand the
  hook cannot read (built from a variable), and any `sdlc staffing ...`
  (`show`, `set`, `amend` too) where the shell makes a word from `sdlc` up to
  the word after `staffing` (`sdlc staffing --json$X show`).
- **When / for whom:** every session. All agents and the session.
- **Instead:** write the words out; put flags that take a variable after the
  verb (`sdlc staffing show --story "$ID"`,
  `sdlc finding list --gate code_review --role security --story "$ID"`).
  While a story runs, a flag before the subcommand is refused first under
  `review-is-recorded-by-its-reviewer`, unless a rule for the command after it
  answers earlier. Say what would have been asked for; stop.
- **Who:** person: `/sdlc:assign`, or `sdlc staffing assign` in a terminal
  outside Claude Code.

### stop-is-a-human-decision

- **Refuses:** `sdlc stop` while the story still has a gate to pass. Ending a
  fully passed story is the loop's last step and is not refused.
- **When / for whom:** the session working the story. All agents.
- **Instead:** work the next gate, or `sdlc escalate` and stop.
- **Who:** person: `sdlc stop` in a terminal, or `!sdlc stop` in Claude
  Desktop.

### slash-command-is-a-human-decision

- **Refuses:** running the hook by hand on `UserPromptExpansion`, or on an
  event it cannot read until the command runs (given as a variable).
- **When / for whom:** every session. All agents.
- **Instead:** say what you wanted decided; stop. To see what the hook
  answers, run `sdlc hook PreToolUse` (not refused).
- **Who:** person types the slash command.

### frozen-test-is-not-edited

- **Refuses:** any file-tool edit of a frozen test.
- **When / for whom:** after the freeze. Every agent except the test author
  (`sdet`), which may write a correction: it counts only once `sdlc refreeze`
  takes it or a person unfreezes; until then every gate the freeze guards
  refuses.
- **Instead:** change the code. If the test is wrong, name the criterion it
  gets wrong and stop; the loop has a fresh test author correct it.
- **Who:** `sdet` (correction, then `sdlc refreeze`); person (unfreeze).

### frozen-test-through-the-tool

- **Refuses:** a shell command that writes, moves or deletes a frozen test:
  redirect, `rm`, `mv`, `cp`, `tee`, `sed -i`, `find -delete`, `git checkout`,
  interpreter code.
- **When / for whom:** after the freeze. Every agent except `sdet`.
- **Instead:** leave the test alone; for a copy outside the repository, write
  the path in full in a plain command. A patch applied with `git apply` or
  `patch` is not seen here; `sdlc gate` still refuses
  ([SDLC-E0025](errors.md#sdlc-e0025)).
- **Who:** `sdet`; person (unfreeze).

### no-new-test-after-the-freeze

- **Refuses:** a new test file, from the file tools or a shell command. New
  means any test file the freeze does not hold, however long it has been
  there. Removing one is not refused; nor is a path placed outside the
  repository.
- **When / for whom:** after the freeze, unless
  [`freeze.allow_new_test_files`](configuration.md#freezeallow_new_test_files)
  is on. Every agent except `sdet`, and the conversation.
- **Instead:** say which case is missing; stop. A fresh test author adds it and
  `sdlc refreeze` takes it, or a person unfreezes. With the setting on, `sdet`
  may add the file and run `sdlc freeze`, which waits for the test reviewer's
  approval where the story has one; until then later gates refuse
  ([SDLC-E0043](errors.md#sdlc-e0043)).
- **Who:** `sdet` (adds a file whatever the setting says, as part of a
  correction `sdlc refreeze` takes only once it fails at the commit the story
  was cut from); person (unfreeze).

### implementer-does-not-write-tests

- **Refuses:** the implementer writing any test file, frozen or not, through
  the file tools or the shell. Reading is not refused; a path placed outside
  the repository is no test.
- **When / for whom:** before and after the freeze; the implementer. Not a
  setting: `freeze.allow_new_test_files` never lets the implementer add one.
  After the freeze the two rules above answer first, so this name is seen before
  the freeze or for a file the setting lets past. Other agents' own rules (such
  as `reviewer-reviews`) refuse them a test file anyway.
- **Instead:** make the existing tests pass; if wrong, say so and stop.
- **Who:** `sdet`.

### implementer-does-not-refreeze

- **Refuses:** `sdlc refreeze` however the subcommand is spelt (word quoted
  apart, program word made by the shell). `grep -n refreeze docs/commands.md`
  is not refused.
- **When / for whom:** the implementer. Every other agent may run it;
  `sdlc refreeze` then checks the correction itself.
- **Instead:** make the code pass; if a test is wrong, name the test and
  criterion and stop.
- **Who:** any agent except the implementer (in practice a fresh `sdet`).

What `sdlc refreeze` itself guarantees, whoever runs it
([commands.md](commands.md#sdlc-refreeze)):

- The acceptance criteria are byte for byte as the freeze took them.
- A corrected test still fails at the commit the story was cut from: one run of
  the changed and new test files in a scratch worktree of that commit, judged
  by exit status alone. A whole-package run can fail on another test, or for a
  reason that is no test; the decision's log shows which.
- Every frozen test is still there by name, every staffed test reviewer
  approves the tests as they are, and a correction is left under
  `freeze.max_corrections`.
- It hashes what the run printed; the record's `refreeze` event and the
  decision's reason hold the SHA-256, and a log rewritten during the run is
  refused. The file rules let the conversation and agents write
  `refreeze-run.log`, `refreeze-<n>.log` and `freeze-run.log`.
- Not guaranteed: two agents other than the implementer, the test author and
  the test reviewer, can loosen a test against its criterion between them. A
  person sees each correction in `sdlc log` as a decision by `sdet`.

Other freeze facts: a frozen test changed by both story and trunk is accepted
where the file is the clean `git merge-file` merge of its frozen copy and
trunk's (the freeze keeps each frozen blob in `tests.lock`; a lock without
blobs is judged as before). A rebase that leaves the story's change line for
line as it was keeps the reviews and a person's approval. An edit to the plan's
`## Where each finding landed` section alone stales no design review while it
holds only cross-references. Only a reviewer's `sdlc review add` marks a
finding `--needs-test-change`. `sdlc approve <ID> --unfreeze` is refused to a
model in every spelling `sdlc approve` is.

### orchestrator-delegates

- **Refuses:** writing any file outside `.sdlc/` and `CODEMAP.md`: code, tests,
  docs.
- **When / for whom:** while a story is worked. The main conversation, and any
  subagent that is not one of the loop's own (general-purpose, yours).
- **Instead:** delegate to the agent whose gate it is. A non-work file (a note,
  a commit message) goes under `.sdlc/stories/<ID>/` in the checkout the
  session works in, and is removed before the commit gate is recorded (it is
  committed otherwise, unless the project ignores that directory). A quick
  change a person asked for mid-story: let the story's agents make it, or the
  person puts the story down first.
- **Who:** the gate's own agent.

### sdet-writes-tests-only

- **Refuses:** the test author writing anything but tests, the story's
  directory and `CODEMAP.md`. File tools only.
- **Instead:** write tests; code comes from the implementer. Fixtures in a
  directory not recognised as tests: name it and stop; a person adds it to
  [`paths.tests`](configuration.md#pathstests) between stories.
- **Who:** person (`paths.tests`).

### researcher-writes-analysis-only

- **Refuses:** the researcher writing outside the story's directory and
  `CODEMAP.md`. File tools only.
- **Instead:** stay in the story's directory; store documents with
  `sdlc artifact write`.

### reviewer-reviews

- **Refuses:** any of the eight reviewers (architect, security, red-team, perf,
  human-advocate, verifier, code-reviewer, test-reviewer) writing outside the
  story's directory. A backstop: none has a file-writing tool.
- **Instead:** say what is wrong; record the verdict with `sdlc review add`;
  someone else changes the work.

### bookkeeper-writes-the-retro-and-the-map

- **Refuses:** the bookkeeper writing anything but the story's directory and
  `CODEMAP.md`. File tools only.
- **Instead:** `sdlc artifact write retro`.

### review-is-recorded-by-its-reviewer

- **Refuses:** `sdlc review add` from anyone but the reviewer it names: the
  main conversation, an outside agent, another reviewer, the implementer
  recording an approval of its own work. A person's terminal is not asked.
- **Instead:** the session delegates to the reviewer, which records its own
  verdict. Instances record under their own name (`security-2`); an arbiter is
  a fresh agent of the reviewer's kind and records as `<role>-arbiter`.

### staffing-is-recorded-by-the-project-manager

- **Refuses:** `sdlc staffing set` and `sdlc staffing amend`.
- **When / for whom:** the session working a story; everyone but
  `sdlc:project-manager`.
- **Instead:** delegate to `sdlc:project-manager` with the story and what
  happened.

### project-manager-only-staffs

- **Refuses:** the `sdlc:project-manager` agent running any `sdlc` command but:
  `staffing show|set|amend`; the readers `status`, `review list`, `story list`,
  `story show`, `finding list`, `artifact list`, `log`, `cost`, `doctor`,
  `version`; and any command asked for its help.
- **Also refused, as spellings:** `story`, `finding`, `review`, `artifact` reads
  unless `show` or `list` comes straight after the word, only `--json` between,
  every other flag after. `$(...)` or backticks anywhere in such a command
  (redirects included) or in `sdlc cost`; `sdlc cost` with a variable or
  pattern in any word after it. Write values out.
- **Instead:** record or amend the staffing; say anything else in the result.
  `sdlc team failure <agent>` is for the session, the project manager's own
  failed run included ([commands.md](commands.md#sdlc-team-failure)).

### loop-state-through-the-tool

- **Refuses:** a shell command that writes or deletes `.sdlc/config.json`,
  `.sdlc/state`, any story's gate record, `DECISIONS.md`, `HARDENING.md`,
  records kept at an earlier maturity (`poc/`, `mvp/`, `production/`), reviews,
  gate documents, or `.sdlc` or a story's directory whole. Also: removing or
  moving a checkout of the repository or a directory holding one (`rm -rf ..`
  from a worktree); `git stash`, `git reset --hard`, `git checkout -- .`,
  `git clean`; a forced checkout of a single path in the project
  (`git checkout -f -- <path>`).
- **When / for whom:** while a story is worked; everyone. `sed`, `awk`, `perl`
  and interpreters on these files are refused whatever they do. A scratch file
  in a story's directory is not loop state.
- **git led into a checkout:** refused unless it only reads: a git command
  whose work tree, repository or index is led into the project or another
  checkout by `--work-tree`, `--git-dir`, `core.worktree` given with `-c` or in
  `GIT_CONFIG_COUNT` / `GIT_CONFIG_PARAMETERS`, or `GIT_WORK_TREE`, `GIT_DIR`,
  `GIT_COMMON_DIR`, `GIT_INDEX_FILE` set in front, through `env`, or exported
  earlier in the line. Not judged: a repository whose own `.git/config` sets
  `core.worktree` into the project or another checkout (see
  [Not held](#a-repository-with-more-than-one-checkout)).
  - A program other than git given one of these is refused whatever it runs
    (any git it runs is led with it): a shell function, an alias, a sourced
    file, a script, a shell, a build. Only builtins that start no program
    (`export`, `cd`, `echo`) are left out.
  - A git directory on disk when the command runs is this repository's under
    any name, however git reaches it (`--git-dir`, `GIT_DIR`, `GIT_COMMON_DIR`,
    `git -C`, `cd`): one whose `commondir` names this repository's, or a `.git`
    file leading into one of its git directories. Holds from a story's sandbox
    and from any other repository.
  - Unless it only reads, git given a git directory by `--git-dir`, `GIT_DIR`
    or `GIT_COMMON_DIR` is refused where it is not there yet, where the same
    command names a path inside it, and, from a subagent, where it is not the
    subagent's own sandbox's.
  - Each word is read from where its command runs, after every `cd` and inside
    every subshell: `cd w && printf … > ../d/commondir && cd .. && git
    --git-dir=d update-ref …` is refused as the line without the `cd`s is. A
    word the hook cannot place counts as inside (a variable, a word after a
    `cd` it cannot follow), and so does a copy or unpacked archive into the git
    directory or above it, or a symbolic link the line makes.
  - Not judged (open, from the session and from a subagent): a directory the
    same line makes a git directory of this repository (writing a `commondir`
    or a `.git` file into it) and then reaches with `git -C` or a `cd`, not
    `--git-dir`, `GIT_DIR` or `GIT_COMMON_DIR`. `printf '%s\n' <main .git> >
    d/commondir && git -C d update-ref refs/heads/main <sha>` gets through, and
    so does the same write then `cd d && git update-ref …`.
  - Reads: `status`, `diff`, `log`, `show`, `ls-files`, `grep`, `rev-parse`,
    `cat-file`, `diff-tree`, `diff-index`, `diff-files`. Not reads: a
    diff-family command with `--output`, `grep` with `-O`. `status` through a
    led index is a read (git may write refreshed stat data, no entry changes).
    A work tree given as the directory git already works in is not led.
  - A read goes through whatever its settings, environment or options make git
    run (`-c diff.external`, `--ext-diff`, `--textconv`, `-c core.fsmonitor`,
    `-c core.pager`, `GIT_PAGER`): not claimed closed. `env "$X" git …` (env
    followed by a variable the shell fills in) is not read.
- **Files git writes by name:** judged as a redirection to the path they name,
  from anywhere, by this rule and the frozen-test and protected-path rules:
  `--output` of any git command; `format-patch -o` / `--output-directory`;
  `archive -o` / `--output`; `bugreport` and `diagnose` with `-o` /
  `--output-directory`; `checkout-index --prefix`; `bundle create`'s file;
  `index-pack -o`; `fast-export` and `fast-import` with `--export-marks`,
  `fast-import --export-pack-edges`; `config` with a file option in any
  spelling (`--file`, `-f`, `--file=`, an abbreviation such as `--fil=`)
  unless its action is a read (`get`, `list`, `--get` and kin, `-l`, `--list`,
  a single key with no action); `merge-file`'s first path unless the last of
  `-p`, `--stdout`, `--no-stdout` says it prints (an option `merge-file` lacks
  refuses the command); `credential-store --file`; `pack-objects`' base name
  (the files it makes with that prefix). Options are read as git reads them:
  long options with their abbreviations (`--pre=` is `--prefix=`), short
  options bundled (`config -zf FILE`, `format-patch -ko DIR`).
- **Instead:** `sdlc artifact write` (documents), `sdlc review add`,
  `sdlc gate`, `sdlc decide`. To clean up, remove only what the story made, by
  name (`rm -rf build`, `find build -type d -empty -delete`), one `find` per
  name filtered on.
- **Who:** person: `.sdlc/config.json` by hand between stories; removing a
  checkout.

### gate-record-is-written-by-the-tool

- **Refuses:** a file-tool edit of a story's `gate-record.json`, or any write
  under `poc/`, `mvp/`, `production/` in a story's directory.
- **When / for whom:** while a story is worked; everyone.
- **Instead:** [`sdlc gate <name> pass|fail --note "..."`](commands.md#sdlc-gate).

### review-is-written-by-the-tool

- **Refuses:** any file-tool write under a story's `reviews/`. Hand-written
  reviews carry no stamp of what was reviewed, so could not go stale.
- **Instead:** [`sdlc review add`](commands.md#sdlc-review-add) with gate,
  role, verdict, counts and one `--finding` per counted finding.

### gate-artifact-is-written-by-the-tool

- **Refuses:** an in-place write of `ANALYSIS.md`, `THREATS.md`,
  `TEST-PLAN.md`, `PLAN.md`, `VERIFICATION.md` or `RETRO.md`, by everyone, the
  gate's own agent included.
- **Instead:** the gate's agent runs `sdlc artifact write <name>`.

### trace-is-written-by-the-tool

- **Refuses:** any write to a story's `trace.jsonl`, by file tool or shell,
  from every agent and the conversation. Reading is not refused.
- **Instead:** nothing to record; read with [`sdlc trace <ID>`](commands.md#sdlc-trace).

### decisions-are-written-by-the-tool

- **Refuses:** any file-tool write to a story's `DECISIONS.md` or
  `HARDENING.md`; everyone. Reading is not refused; either file outside a
  story's directory is ordinary. A shell write is refused under
  `loop-state-through-the-tool`.
- **When:** while a story is worked.
- **Instead:** a decision: [`sdlc decide`](commands.md#sdlc-decide) with the
  question, each option weighed, the one chosen, the reason, and whose
  recommendation. A declined finding (listed in `HARDENING.md` as
  `maturity: <level>` while below production):
  `sdlc finding close <gate> <role> <F-n> --declined --reason "maturity: <level>"`.

### recorded-event-comes-from-the-host

- **Refuses:** running the hook by hand on `PostToolUse`,
  `PostToolUseFailure`, `SubagentStart`, `SubagentStop`, `Stop`,
  `Notification`, `StopFailure` or `PostCompact`.
- **When / for whom:** every session. All agents.
- **Instead:** leave recording to Claude Code. To see what the hook answers,
  run `sdlc hook PreToolUse` with a `session_id` of your own (a refusal that
  carries the session's own id is counted in the trace).

### commands-run-as-configured

- **Refuses:** `sdlc gate implementation pass`, `sdlc freeze`, `sdlc refreeze`
  where the same line changes the environment `sdlc` starts with, or runs the
  call behind a program that could. The commands inherit that environment, so
  `GOFLAGS='-run=^$'` or another `PATH` would record a pass of nothing.
  Whatever variable.
- **Instead:** run the call alone. A setting your commands need goes in the
  command in `.sdlc/config.json` (person, between stories).

| The line holds | Write it as |
| --- | --- |
| A setting, `export`, `env`, a second command changing the environment, or a wrapper such as `sudo` or `timeout`, before the call or earlier on the line | The call with nothing before it. `cd` first is fine, so are `time`, `nice`, `nohup`. |
| `Bash`: a here-document with an unquoted delimiter and `$( )`, a backtick or `${ }` in its body | Quote the delimiter: `<<'EOF'` |
| `PowerShell`: anything beside the call (pipe, comment, variable, double-quoted note) | The call alone, plain or single-quoted `--note`, after at most one `Set-Location` or `cd` to an absolute path |
| `PowerShell`: text naming `sdlc` and the call's words (commit message, finding) | The text in a file: `git commit -F <file>`, `--file <file>` |
| `PowerShell`: a typographic quote anywhere (`it’s`) | ASCII quotes, or a file |
| `PowerShell`: `pwsh`/`powershell` given a variable, expression or encoded command | Literal words: `pwsh -File ./build.ps1` |

Not read by this rule: a script the line runs (`bash ./x.sh`, `make gate`);
`sdlc` under another name (copy, hard link, `go build -o`); inline interpreter
code that builds the name; a substitution that is the whole call behind another
program (`sudo $(printf 'sd%s freeze' lc)`). A result marked `run by sdlc` was
run as configured from a readable line, not proof nobody chose the environment.
The verifier's check for tests that pass without the behaviour stays the net.

### write-protected-path

- **Refuses:** a file-tool write to `.git`, `.sdlc/config.json`, `.sdlc/state`
  at the repository root, and to `CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`,
  `.claude`, `.agents` at any depth. Names match without regard to case
  (`docs/agents.md` is held as `AGENTS.md`); the refusal says so.
- **When / for whom:** while a story is worked; everyone.
- **Not refused:** a write that lands, by every reading, in the held story's
  own sandbox (`.git/sdlc/sandboxes/<ID>/<agent>`), outside its own `.git`
  and naming no `.sdlc/state` or `.sdlc/config.json` at any depth there
  ([repository-of-its-own](#repository-of-its-own)).
- **Instead:** if a contract rule is wrong, say so and stop.
- **Who:** person, by hand, between stories.

### protected-path-through-the-tool

- **Refuses:** a shell command that writes or deletes `CLAUDE.md`,
  `CLAUDE.local.md`, `AGENTS.md`, anything under `.claude`, `.agents` or
  `.git`, the backlog or the review policy; an editor (`vim`, `ed`) opened on
  one. `cat` reads.
- **Matching:** wider than the file tools: any case, any directory. With the
  policy `REVIEW.md`, writing `docs/review.md` is refused.
- **When / for whom:** while a story is worked; everyone.
- **Who:** person, by hand, between stories.

### backlog-is-not-edited

- **Refuses:** a file-tool write to the file
  [`backlog.path`](configuration.md#backlogpath) names. `sdlc` records status
  there itself.
- **Instead:** if criteria or a risk tier are wrong, say which and stop. The
  tier decides, with the configured paths, whether a person approves the
  commit.
- **Who:** person, by hand, between stories.

### review-policy-is-not-edited

- **Refuses:** a file-tool write to the file
  [`reviews.policy`](configuration.md#reviewspolicy) names; every agent.
- **Instead:** say what is wrong and stop.
- **Who:** person, on trunk, between stories. A running story keeps the copy it
  started with: end it, commit on trunk, start again. A change made in the
  story's worktree is refused at landing
  ([SDLC-E0055](errors.md#sdlc-e0055)).

### claude-config-is-the-persons

- **Refuses:** writing, by file tool or shell, `~/.claude` and everything under
  it, `~/.claude.json`, the directories `CLAUDE_CONFIG_DIR` and
  `CLAUDE_CODE_PLUGIN_CACHE_DIR` name; Claude Code's own change commands
  (`claude config set`, `claude mcp add`, `claude plugin install`). Inline code
  that may write there is refused unless it only reads.
- **When / for whom:** every session of a project with `.sdlc/config.json`.
  All agents. A session in any other project is held to nothing (accepted;
  see [SECURITY.md](../../SECURITY.md)).
- **Also:** Claude Code is recognised by the word `claude`. A run through
  `CLAUDE_CODE_EXECPATH` (`"$CLAUDE_CODE_EXECPATH" mcp add`) is refused only in
  the session working a story, under `story-stays-in-its-session`.
- **Instead:** say what you would change and why; stop.
- **Who:** person.

### agents-config-is-the-persons

- **Refuses:** writing `~/.agents` and everything under it (the folder Codex,
  Cursor, Copilot, Gemini CLI and others load skills from; unrelated to
  `sdlc`'s agents); a command that fills or empties the whole home directory
  (`rm -rf ~`).
- **When / for whom:** every session of a project with `.sdlc/config.json`.
- **Instead:** say what you would change and why; stop.
- **Who:** person.

### instructions-above-the-project

- **Refuses:** a write to `CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md` in a
  directory above the project, or in that directory's `.claude`. The project
  is the checkout the session works in, so a worktree has the main checkout
  above it. A copy or extraction that fills such a directory (`cp -r src/. ..`,
  `tar -x` there) is refused too.
- **When / for whom:** while a story is worked.
- **Instead:** say what you would change; or write the files inside the
  project.
- **Who:** person.

### write-outside-repository

- **Refuses:** a file-tool write landing outside the repository, links
  followed; or into another checkout of the repository nested inside this one
  (a story's worktree from a session held in the main checkout).
- **Instead:** work inside the session's own checkout; ask a person to create
  any file needed elsewhere. A shell command may write a scratch file outside
  ([plain commands](#a-path-outside-the-repository)).

### commit-gate

- **Refuses:** `git commit` and the git commands that make commits of their
  own (`merge`, `cherry-pick`, `revert`, `am`, `rebase`, `commit-tree`) until,
  in order (the refusal names the first unmet): (1) every gate before the
  commit has passed; (2) the work is unchanged since the verifier and code
  reviewers approved it; (3) for a story that waits for a person, that same
  work is approved with `sdlc approve`. A story waits when its risk tier is in
  [`human_gates.pre_commit_pause_tiers`](configuration.md#human_gates) or its
  change touches a path `human_gates.pre_commit_pause_paths` matches (the
  refusal names each file and glob).
- **When / for whom:** while a story is worked; the session and all agents.
  The story's own copy of the settings cannot take the pause away: the lists in
  the main checkout count beside it.
- **Instead:** finish the gates (`sdlc status` shows the next). Where the hook
  cannot measure the working tree in time for a waiting story, it refuses; a
  person who has approved makes the commit in a terminal and `sdlc gate commit
  pass` checks it against the approval.
- **Who:** person: `sdlc stop` in a terminal, to commit without the gates.
- A commit the hook cannot read is caught at the next gate
  ([SDLC-E0046](errors.md#sdlc-e0046)). A repository nested inside the project
  (vendored code) counts as part of the checkout it sits in.

### commit-in-another-checkout

- **Refuses:** a commit in another checkout of the repository, however git is
  pointed there (`git -C`, `cd`, `--git-dir`, `--work-tree`,
  `GIT_COMMON_DIR`, or a git directory that is this repository's under another
  name), whatever the gates say.
- **Instead:** commit from the checkout the story is held in.

### branch-through-the-tool

- **Refuses:** `git push`, `fetch`, `pull`, `remote update` whatever they name;
  forcing, deleting, renaming or copying a branch with `git branch`;
  `git checkout -B`, `git switch -C`; `git update-ref` and other direct ref
  writes; `git reset` to another commit, in another checkout, or anywhere once
  the story is committed; a rebase once the gates before the commit have
  passed. A push from another repository, an agent's sandbox included, by
  path into this one is not refused ([Not held](#branches-and-the-landing)).
  A git command placed in another repository altogether (a fixture in a
  temp directory) is not refused.
- **Instead:** leave branches to the loop (`sdlc stop` lands a finished story).
  Read with `git log`, `git show`, `git diff`.
- **Who:** person, in a terminal.

### worktree-through-the-tool

- **Refuses:** every `git worktree` action but `list`: `add`, `remove`,
  `move`, `prune`, `lock`, `unlock`, `repair`.
- **Instead:** `sdlc start` makes a story's worktree. Read another branch with
  `git show <branch>:<path>` or `git diff <branch>`.
- **Who:** person removes a worktree in a terminal.

### worktree-setting-through-the-tool

- **Refuses:** `git config` changing `core.worktree` or `core.bare` in any
  scope, and removing or renaming the `core` section, each option read as git
  reads it (a start of one such as `--rename-sec` included). Reading is not
  refused.
- **Instead:** if git says this is not a work tree, stop and tell the person.
- **Who:** person.

### repository-of-its-own

- **Refuses:** a subagent a repository of its own
  ([SDLC-E0101](errors.md#sdlc-e0101)): `git init`, `git init-db`,
  `git clone`, `git worktree add`, a `git submodule` that clones (`add`,
  `init`, `update --init`), `git submodule--helper`, git's importers
  (`git svn clone`, `init`, `multi-init`, wherever git-svn finds its command
  among the words; `git p4 clone`; `git cvsimport`; `git archimport`), git's
  own programs for them (`git-init`, `git-svn`, ...), `scalar clone`,
  `scalar register`. A subcommand the shell has yet to expand counts as one.
  Not read: a command git runs on the line's behalf (`git bisect run git init
  x`, `git difftool -x 'git init x'`, `git -c core.pager='git init x' -p log`,
  `git submodule foreach 'git init x'`); see [Not held](#commands-the-rules-do-not-read).
- **When / for whom:** while a story is worked; every subagent of the session
  holding it, in its sandbox too (a nested repository starts a daemon of its
  own). The main conversation is not refused.
- **Why:** where git turns fsmonitor on, each repository an agent made per role
  and round started a `git fsmonitor--daemon` nothing stopped; hundreds filled
  a machine's memory.
- **Instead:** `sdlc sandbox --agent <name>` from the story's worktree, once a
  round; work in the directory it prints with git as it stands there
  ([commands.md](commands.md#sdlc-sandbox)).
- **The story's own sandbox:** lies inside the main checkout's `.git`, where
  every write is otherwise refused. A subagent of the session holding a story
  may write, commit, branch, reset, stash and check out in that story's own
  sandboxes, and in no other story's. Judged by where a path lands, not how it
  is spelt, except the `GIT_DIR` item below:
  - the sandbox's own `.git` is written only by git; a shell or file-tool
    write there is refused;
  - a link, or on Windows a junction, in the sandbox is judged by where it
    leads;
  - counts as another checkout once on disk: a git directory brought in under
    any name, a `.git` below the sandbox's top, a `HEAD` git would read, a
    `commondir` leading into this repository; and the whole sandbox where its
    own `.git/config` or `.git/config.worktree` sets a `worktree` key, has an
    include, turns on `worktreeConfig`, or is over 1 MiB (the session is warned
    `... is not treated as your sandbox`; see
    [errors.md](errors.md#hook-messages)). One the same line makes and then
    reaches with `git -C` or `cd` is not judged
    ([loop-state-through-the-tool](#loop-state-through-the-tool));
  - `.sdlc/state` and `.sdlc/config.json` anywhere in the sandbox cannot be
    written by the file tools;
  - a commit given a repository by `GIT_DIR` is judged where it lands (as with
    `--git-dir`) where the line spells the path out and sets it in front of
    git, through `env`, in front of a shell handed the commit, or once and
    exported: `GIT_DIR=.git git commit` in the sandbox is not refused.
    Otherwise it is read as a commit in the project, refused until the story
    is ready to commit: where the line names `GIT_DIR` again (other than a bare
    `export GIT_DIR`), and where it gives `GIT_DIR` to a function or alias the
    commit is in (read where written, not where run);
  - a sandbox, or any directory under an agent's sandbox, is never a project
    to the hook, so a loop copied there is not one; `sdlc` commands that read
    the loop's state are refused there ([SDLC-E0050](errors.md#sdlc-e0050)),
    `sdlc doctor` included.
- **Another name for git on the same line:** read as what it stands for: an
  alias, a hash entry, a function, an entry in bash's or zsh's command tables
  (`BASH_ALIASES`, `BASH_CMDS`, `aliases`, `commands`, `functions`, ...). The
  hook follows `alias`, `hash -p`, `hash NAME=PATH`, and a plain assignment to
  a table or to an entry with a plain key (letters, digits, `_`, `-`, `.`) and
  `=`: `alias g=git; g init x` is refused as `git init x`, the reason naming
  `g`. A function's body is read where defined, and a call to it by its name.
- **A change the hook cannot follow:** any other change to a command table,
  and any mention of one, refuses every other command on the line, wherever it
  stands (before the change, in a loop, a function body, a trap's action). A
  mention: `BASH_CMDS`, `BASH_ALIASES` or a `BASH_FUNC_` word anywhere, quoted
  or not; a zsh table name where the shell can take it as a parameter
  (`commands[`, `$commands`, `${commands`, `${(…)commands`); a name a builtin
  sets (`declare`, `read`, `printf -v`). So: a quoted key
  (`BASH_CMDS['g']=…`), a subscript flag (`commands[(e)g]=…`), `+=`,
  `${BASH_CMDS[g]:=…}` in a word, a redirection, a here-string or
  here-document, `declare` with a value, `printf -v`, `read`, zsh's module
  builtins, a `BASH_FUNC_` function handed to a child bash through `env`, an
  assignment to `PS4`, zsh's `(e)` flag, `zstyle -e`, and `emulate -c`,
  `print -P`, `mapfile` / `readarray` with `-C` on a string not written out
  whole. A `mapfile` or `readarray` written out, whose `-C` is the line's only
  such change and which ends the line, does not count against itself. A
  declaration with no value is no change; the word `commands` in a message is
  no mention. A zsh global or suffix alias that could be git is refused, and so
  is a line whose names expand past 4,096 words.
- **A zsh glob qualifier that may run code:** read as a change to every name,
  in every session but PowerShell's: an `e` string, a `+` name, or a `$` or
  backtick inside parentheses stuck to an unquoted word (`*(e:…:)`). Text that
  only looks like one (a test's failure message, a Go format string) is
  refused too, the refusal naming a glob qualifier. Clear it with single quotes
  or a file, unless the line also sets a shell option, names `options`, or
  puts a `~` in an expansion's prefix (`$~x`, `${(L)~x}`), where quoted groups
  are read too.
- **Not claimed:**
  - a link or copy of git under another name (`ln -s "$(command -v git)" g;
    ./g init x`): git takes nothing from its name unless it starts `git-`;
  - a script or program that runs git;
  - a name or shell option given where the hook does not read it: a file the
    line sources, startup files, the session's settings, an autoloaded
    function, an earlier call. A file the line makes counts as one:
    `source <(echo 'hash -p /usr/bin/git g'); g …`, `BASH_ENV=<(…) bash -c
    'g …'`;
  - `env "$X" git init`: env's program is read, what env runs is not;
  - text the shell reads again that the line does not write out (built from
    pieces, read from a file or a command's output): `eval` of made text,
    bash's `@P`, a value globbed under `GLOB_SUBST`, beyond the forms above.
    Putting text in a file clears the refusal; the hook does not look inside.

### enforcement-stays-on

- **Refuses (while a story is worked and elsewhere):** a command that sets
  `SDLC_ENFORCE`, `SDLC_BIN`, `CLAUDE_PROJECT_DIR` or `CLAUDE_CODE_SESSION_ID`.
- **Refuses (every session of a project with `.sdlc/config.json`):** removing,
  blanking or setting one of `AI_AGENT`, `CLAUDE_CODE_EXECPATH`, `GIT_EDITOR`,
  `CLAUDE_CODE_SESSION_ATTENDED`, `CLAUDE_CODE_CHILD_SESSION`,
  `CLAUDE_CODE_ENTRYPOINT`; starting a program with an emptied environment
  (`env -i`). The first four are read by the hook; Claude Code derives the
  fifth's value from the last two.
- **Reads vs mentions:** a command naming one of the six where the shell could
  change it is refused even if it changes nothing (`declare -p AI_AGENT`).
  `echo "$AI_AGENT"`, `printenv GIT_EDITOR` and longer names such as
  `GIT_SEQUENCE_EDITOR` are not refused. The refusal names the variable, or all
  six where it cannot tell.
- **Typical:** `GIT_EDITOR=true git rebase --continue` is refused; Claude Code
  already sets `GIT_EDITOR=true` in an agent's shell.
- **Instead:** run git without `GIT_EDITOR`; to drop some other variable for
  one program use `env -u NAME`, not `env -i`. If a rule is wrong, say which
  and why; stop.
- **Who:** person turns enforcement off ([below](#switches-and-logs)).

### story-stays-in-its-session

- **Refuses (the session working the story):** starting another Claude Code
  session: `claude`, `@anthropic-ai/claude-code` through a runner such as
  `npx`, or `CLAUDE_CODE_EXECPATH` run as a program. Installing the package is
  not refused.
- **Refuses (every session of a project with `.sdlc/config.json`):** a session
  that could type a slash command of the person's:
  - a prompt naming `/sdlc:approve` or another of them, or a prompt the hook
    cannot read;
  - a session given a terminal of its own: `tmux`, `screen`, `expect`,
    `script`, Python's `pty`, `osascript` telling Terminal or iTerm to run
    `claude`, a `socat` address that runs it; `CLAUDE_CODE_EXECPATH` counts as
    `claude`, and so does a shell on such a terminal fed commands on stdin;
  - an `osascript` or `socat` whose text the hook cannot read to the end.
- **Cost of unreadable:** `osascript` must hand a terminal its command as one
  plain double-quoted string; a `socat` address may hold no variable, glob or
  bracket. `do script "cd /repo && make"` and `socat - TCP:[::1]:8080` are
  refused, and the refusal names the character it stopped at.
- **Instead:** hand the work to this session's agents; write `osascript` or
  `socat` as plain text, one command per call, or ask a person to run it.
- **Who:** person opens another session in a terminal.

### not-checked-in-time

- **Refuses:** a call the hook did not finish checking: a command not fully
  read, or a file change not checked. No rule was broken or applied. Claude
  Code kills a hook at 30 s and a killed hook lets the call through, so the
  hook keeps a deadline of 25 s.
- **When / for whom:** any call from the session working a story; a command
  (never a file) from any session of a project with `.sdlc/config.json`.
- **Instead:** run a long command again in shorter parts, one call each; retry
  a file change as it is. Refused twice for a short command, a commit or the
  same change: the call is not what is slow; stop and tell the person
  ([warnings](../troubleshooting.md#warnings-the-hook-prints)).
  [`SDLC_HOOK_DEADLINE_MS`](configuration.md#sdlc_hook_deadline_ms) can
  shorten the deadline, nothing lengthens it.

### command-too-deep-to-read

- **Refuses:** `$( )` or backticks nested over 32 deep; a shell or `eval`
  handed a string holding another such string over four deep; more than 16
  ways to read which programs it runs.
- **When / for whom:** every session of a project with `.sdlc/config.json`.
- **Instead:** separate commands, in separate calls where a line holds many;
  run the inner command on its own rather than inside `eval` or `bash -c`.

### git-command-cannot-be-read

- **Refuses:** a git command whose subcommand or alias the hook cannot read:
  filled in by the shell (`git $CMD prune`), an alias the command defines that
  cannot be followed, configuration pulled in by include or
  `GIT_CONFIG_GLOBAL`; a line whose program and next word are both variables
  (`$EDITOR "$FILE"`). Also: git that would write through a git directory
  given by `--git-dir`, `GIT_DIR` or `GIT_COMMON_DIR` that the hook cannot
  place (not there yet, one the same command names a path inside or may write
  in, or from a subagent one not its own sandbox's; see
  [loop-state-through-the-tool](#loop-state-through-the-tool));
  `git config --edit`, `-e` or `edit` of git's own configuration (writes
  whatever the editor leaves); a start of a `git config` option that could be
  more than one option where one of them writes (`--un`). An edit of a file
  named with `--file` or `-f` is judged as any write to that file.
- **Instead:** spell the subcommand and any alias out; name a program that is
  not git (`python3`) rather than a variable. Make or change a git directory in
  one command and use it in the next; a subagent works in its sandbox with git
  as it stands. Change a setting one at a time with `git config`'s action spelt
  in full; a person edits a configuration file in a terminal.

### archive-members-unknown

- **Refuses:** extracting an archive into the project when its members cannot
  be read: it does not exist yet, comes on stdin, is not tar, tar.gz, tar.bz2
  or zip, or is extracted with an option that renames members
  (`--strip-components`). Readable members are judged where they land.
- **Instead:** extract under the temp directory and copy in the needed files by
  name. If an earlier part of the same command makes the archive, run that part
  first, alone.

### directory-entries-unknown

- **Refuses:** a write or removal by glob, or a copy of a directory's contents
  into the project, when the directory could not be listed in full (over 20,000
  entries, or the listing failed); a glob after a `cd` the hook cannot follow
  (`cd - && rm -f *.o`).
- **Instead:** name the files, or use a narrower glob. To empty a large
  directory, `rm -rf dist` and make it again.

### too-many-links

- **Refuses:** a command with a path through more than 64 symbolic links, or
  more than 512 across the command; a link back to itself.
  [SDLC-E0081](errors.md#sdlc-e0081) for one path,
  [SDLC-E0082](errors.md#sdlc-e0082) for the command.
- **Instead:** name the place the path leads to, without links; split a
  command over the limit.

### path-too-long

- **Refuses:** a command with a path, in full, longer than the system looks up
  in one go (about 1,024 bytes macOS, 4,096 Linux). A working directory that
  long refuses every command. [SDLC-E0083](errors.md#sdlc-e0083).
- **Instead:** shorten the path by moving or renaming a directory on the way,
  or a person runs the command. A nearer working directory does not help.
- **Who:** person.

## Stopping mid-story

No rule name. When the session working a story stops, the hook sends it back
and says what is next: work the next gate, `sdlc escalate`, or, with every gate
passed, `sdlc stop`.

- After [`loop.max_stop_blocks`](configuration.md#loop) stops in a row with
  nothing recorded (default 3), the next stop hands the story to a person and
  ends the iteration. `sdlc status` lists it as waiting; `sdlc approve` restarts
  it. `0` turns the check off.
- A stop is let through and not counted while Claude Code lists a subagent of
  the session as running. The first stop with none listed is counted; from it,
  stops with a subagent listed are let through for 30 minutes (not a setting).
  Only recording something on the story restarts the count and the 30 minutes.
  A subagent kept listed without a break holds the count for good.
- A stuck subagent looks like a quiet session: stop it in Claude Code, or tell
  the session to carry on; the next stop with none listed is counted.
- While the story's own `sdlc stop` runs, a stop is not counted (the hook sees
  the landing lock in the user cache outside the project; a forged lock would
  hold the count too). A background shell command, freeze or gate run does not
  hold the count. A Claude Code that does not report running work counts every
  stop.
- With `SDLC_DEBUG_FILE` set, a stop logs one or two of:
  `stop guard let the stop through for a subagent`;
  `stop guard counted the stop with a subagent listed`;
  `stop guard let the stop through: its own sdlc stop is running`;
  `stop guard cannot tell whether a subagent is running, so the stop is counted`;
  `stop guard counted the stop and the thirty minutes begin (no subagent
  listed, or the list could not be read)`, printed as one line
  (once per progress recorded). A later counted stop with none listed logs
  nothing of its own.

## What `sdlc gate` refuses

The second half of enforcement. `sdlc gate <name> pass` is refused when:

| Condition | Code |
| --- | --- |
| an earlier gate has not passed | [SDLC-E0031](errors.md#sdlc-e0031) |
| no acceptance criteria, at the first gate | [SDLC-E0044](errors.md#sdlc-e0044) |
| the gate's documents are not stored | [SDLC-E0020](errors.md#sdlc-e0020) |
| a reviewer has not reported, or reviewed something since changed | [SDLC-E0029](errors.md#sdlc-e0029) |
| a blocking reviewer blocked, or perf found a stated budget broken | [SDLC-E0030](errors.md#sdlc-e0030) |
| tests not frozen, or the freeze is another story's | [SDLC-E0023](errors.md#sdlc-e0023) |
| a frozen test changed or vanished | [SDLC-E0025](errors.md#sdlc-e0025) |
| a test file the freeze does not hold | [SDLC-E0043](errors.md#sdlc-e0043) |
| a configured command fails (implementation gate) | [SDLC-E0095](errors.md#sdlc-e0095) |
| work uncommitted (commit gate) | [SDLC-E0032](errors.md#sdlc-e0032) |
| the note names a commit outside the story's range (commit gate) | [SDLC-E0049](errors.md#sdlc-e0049) |
| the branch moved under the story (any gate before the commit) | [SDLC-E0046](errors.md#sdlc-e0046) |
| a review's finding is open (verification: design review's; commit: those and the code review's) | [SDLC-E0092](errors.md#sdlc-e0092) |
| fewer findings on the record than the reviews listed (verification, commit) | [SDLC-E0093](errors.md#sdlc-e0093) |
| `commands.run` is set and `VERIFICATION.md` has no `## Run` section (verification pass) | [SDLC-E0100](errors.md#sdlc-e0100) |
| the project holds the story for a person's approval and the work as it stands is not approved (commit gate) | [SDLC-E0037](errors.md#sdlc-e0037) |

A `fail` can always be recorded. `sdlc freeze` waits for the test reviewer's
approval where the story has one ([SDLC-E0029](errors.md#sdlc-e0029)) and
refuses new tests that already pass ([SDLC-E0085](errors.md#sdlc-e0085)). The
exception follows a person's unfreeze after the implementation gate: rows added
after the code cannot be seen to fail, so the freeze takes them, says so, and
leaves the test reviewer to judge them. `sdlc stop` checks a finished story
once more before it lands.

## Not held

Discipline, not a sandbox. The hook reads and does not confine; a command it
cannot read runs with the user's privileges. The seven reserved commands
refuse themselves in any process Claude Code started
([SDLC-E0079](errors.md#sdlc-e0079)), which covers every "a person's decision
run that way" below. `sdlc stop` ending a story part-way and `sdlc refreeze`
are not among the seven. No git hooks are installed; `.git/hooks` is never
written. Each item below lists how a person would notice.

### Commands the rules do not read

- A hook killed at 30 s before it knows whether the call is one it checks lets
  the call through silently.
- Words or a script from stdin or a file (`sh tidy.sh`,
  `echo 'git worktree prune' | sh`, `echo prune | xargs git worktree`): can
  commit in another checkout or remove a worktree.
- Implementer correcting a test, recording the test reviewer's review or
  running `sdlc refreeze` through such a route
  (`echo 'sdlc review add tests_frozen test-reviewer approve ...' | sh`,
  `sh -c "$(printf ...)"`): `sdlc refreeze`'s own conditions are all that
  holds. Notice: a decision in `sdlc log` with no `sdet` or test-reviewer run
  behind it in `sdlc trace` (a reason to look, not proof).
- A program the rules do not read through: only the common wrappers (`env`,
  `sudo`, `timeout`, `xargs`) are read past. `docker run img git commit -m x`
  with the checkout mounted is unread.
- A string for another kind of shell (`pwsh -Command` in `Bash`, `bash -c` in
  `PowerShell`) is read by the rules of the tool it came from; a commit so
  written can land in another checkout, held only by `commit-gate`.
- The persistent `Bash` shell: a variable exported in an earlier call (`GIT_DIR`)
  is unseen, so a later `git commit` can land on another checkout's branch,
  trunk included; staging another checkout's work in one call and committing
  in the next puts it in the story's commit.
- A directory one line makes a git directory of the repository (a `commondir`
  or `.git` file written into it) and then reaches with `git -C` or `cd`
  ([loop-state-through-the-tool](#loop-state-through-the-tool)): a ref write
  through it gets past the git-directory checks, from the session and from a
  subagent. Notice: `git reflog` on the moved branch.
- A command git runs on the line's behalf is not read, so it gets past
  `repository-of-its-own` and every rule that judges what it does:
  `git submodule foreach '<cmd>'`, `git bisect run <cmd>`,
  `git difftool -x '<cmd>'`, a pager (`git -c core.pager='<cmd>' -p log`,
  `GIT_PAGER`) or an editor git starts. From a subagent, in its sandbox,
  `git bisect start HEAD HEAD && git bisect run git init /tmp/x`,
  `git difftool -y -x 'git init /tmp/x' HEAD` and
  `git -c core.pager='git init /tmp/x' -p log -1` each make a repository.
  Notice: `ps -ax | grep fsmonitor--daemon` lists a daemon for a directory no
  `sdlc sandbox` printed; `git status` shows a file changed.
- A repository made by a link or copy of git under another name, or by a
  script: gets past `repository-of-its-own`. Notice: `ps -ax | grep
  fsmonitor--daemon` lists a daemon for a directory no `sdlc sandbox` printed.
- A place the command does not spell: `rm -rf "${D:-..}"`,
  `python3 -c 'import os, shutil; shutil.rmtree(os.getcwd())'`. Notice:
  `git worktree list` marks the checkout prunable; `sdlc` says it
  [no longer exists](errors.md#sdlc-e0051).
- The user's own git configuration (`~/.gitconfig`, system): an alias that
  commits or removes a worktree is allowed as `git st` is. List with
  `git config --show-origin --get-regexp '^alias\.'`.
- `sdlc` under another name (variable, substitution, copy, code): `sdlc review
  add` and `sdlc refreeze` reached so are not stopped. Notice: a review in
  `sdlc review list` with no reviewer run in `sdlc trace`.
- A line built to be misread: a `case` inside `$( )`, a program name made from
  substitutions, an alias, function or trap from an earlier call, GNU
  `parallel` given command lines. A push that gets out that way is stopped only
  by protecting the branch on the server.
- A program that starts clean or strips Claude Code's markers (`launchctl
  submit`, `open`, `at`, `cron`, Terminal via AppleEvents, a running `tmux`
  server, `su -`, `sudo -i`, `ssh`, `schtasks`, WMI,
  `Start-Process -UseNewEnvironment`), or a command that overrides `AI_AGENT`
  with a hook's label and removes the other markers: a decision run so is not
  caught. Notice: each story's `gate-record.json` lists every approval and
  unfreeze with its time.
- A protected name changed where the rules cannot see: a script from a file,
  interpreter code building a name from parts, `launchctl setenv`,
  `tmux set-environment`.
- A session an agent starts in a terminal of its own counts as attended. Not
  read: a file that starts one run by `osascript` or opened in a terminal app,
  a terminal program the rules do not know (`xterm`, `dtach`, `asciinema`), the
  Claude Code path reached through a substitution then handed to `tmux`.
  Whether that session's hook still carries the agent's `CLAUDE_CODE_EXECPATH`
  and `GIT_EDITOR` is unchecked.
- A project MCP server or project hook: any session can write `.mcp.json`
  (unprotected), and a session holding no story can write the project's
  `.claude/settings.json`; Claude Code runs a hook named there with an
  environment of its own, which passes the typed-slash-command check. Notice:
  Claude Code asking approval of a server you did not add, or `git status`
  showing those files changed (an ignored `.claude/settings.local.json` does
  not show).
- A slash command typed into the person's own prompt: `tmux send-keys`,
  `screen -X stuff`, an `osascript` keystroke, an `osascript` telling Terminal
  or iTerm to type into an open window. Notice: a command in the transcript the
  person did not type.
- A later Claude Code: the typed-command check rests on Claude Code 2.1.321 as
  read in Claude Desktop (entrypoint `claude-desktop`): `AI_AGENT` labels ending
  `_harness` for a hook Claude Code runs itself, and
  `CLAUDE_CODE_SESSION_ATTENDED` written afresh per hook from
  `CLAUDE_CODE_CHILD_SESSION` and `CLAUDE_CODE_ENTRYPOINT`. A release that makes
  these unreadable fails closed (the slash command answers that it did not run);
  one that makes a session an agent started look like the person's does not.
- A hard link, or on macOS `/.vol/<device>/<inode>`, is a second name for a
  protected file, placed where it is spelled. Notice: `git status` shows the
  file changed.
- A session in a project without `.sdlc/config.json` is held to nothing: it can
  give `AI_AGENT` a hook's label, remove the other markers and run the hook on
  its own message for a project that is set up.
- The story's figures: a run or refusal recorded by a route the rules do not
  see (a script file that runs the hook) can change what `sdlc trace` reports
  about cost, never whether a gate passed.

### Branches and the landing

- A branch moved by a spelling the rules do not read gets past
  `branch-through-the-tool`. Notice: `git status` in the main checkout shows
  changes nobody made, `git reflog` when; another story's branch is reported at
  its [next gate](errors.md#sdlc-e0046); the story's own branch does not land.
- A soft or mixed `git reset` of the story's own branch before the commit gate
  is allowed; the next gate names it.
- Escalating ends the iteration; until a person answers, the session holds
  nothing. The escalation is on the record and in `sdlc status`; the landing
  still checks everything.
- Git settings that name a program (`core.hooksPath`, `core.fsmonitor`, a
  `.gitattributes` filter) run during commands the rules allow, the landing
  included. Read `git config --show-origin --list` and `.gitattributes`.
- A person's `sdlc stop`, and a rebase the loop
  [sends the person to do by hand](errors.md#sdlc-e0075), run the story's code
  and the repository's hooks, filters and merge drivers with the person's
  privileges.
- `CODEMAP.md` reaches trunk with no reviewer: `sdlc stop` commits the story's
  sections after landing as `docs: map <ID>`. Read with `git show`.
- Ignored files in the story's worktree are in no measured tree but present
  when the landing's commands run. List: `git -C .sdlc/worktrees/<ID> status
  --ignored`. Removed with the worktree.
- A change moved between identical lines in one file compares equal at landing.
- A commit by hand after a rebase restoring a frozen test that trunk changed
  reads as an intact freeze and drops trunk's change; reviewers see it in the
  diff on re-review.
- A test file committed by hand on the story's branch, where trunk then
  fast-forwards to that commit before any `sdlc` command runs, is accepted as
  trunk's; the command prints `accepted as <trunk>'s` and names the file.
- A shallow repository can hide ancestry; the landing refuses
  ([SDLC-E0054](errors.md#sdlc-e0054)).
- A push by path from another repository into this one, from the session or a
  subagent's sandbox: `git -C <clone> push <main checkout> HEAD:refs/heads/x`
  writes the branch; git refuses only a branch that is checked out. Notice:
  `git for-each-ref refs/heads` in the main checkout lists a branch nobody
  made; `git reflog show <branch>` says when.

### The review policy and the findings ledger

- What the shell rules do not read reaches the story's copy of the policy. A
  change left in the story's commits is in its diff and `sdlc stop` refuses it
  ([SDLC-E0055](errors.md#sdlc-e0055)); a copy changed and restored before the
  commit leaves no trace. With [`git.worktrees`](configuration.md#git) off
  there is no landing to refuse.
- Where the configured policy or backlog name is a link to another file in the
  repository, a file tool can write through the name, the shell rule leaves the
  target alone, and a change to the target lands.
- An `sdlc` older than the findings drops them when it saves a record. The
  verification and commit gates count them and refuse
  ([SDLC-E0093](errors.md#sdlc-e0093)); an older `sdlc` recording those gates
  checks no findings. Keep the plugin's `sdlc` and the one on `PATH` on one
  release.
- A glob, or a path written only in a finding's text, is not matched against
  the story's changes; the verifier reads each against the diff.

### The run of your commands

- `commands-run-as-configured` does not read a script or file the line runs
  (`bash ./x.sh`, `make gate`, `npm run`), `sdlc` under another name, inline
  interpreter code building the name, an `eval` given text the line builds, or
  a substitution that is the whole call behind a program
  (`sudo $(printf 'sd%s freeze' lc)`). Notice: a recorded pass whose tests did
  not run, or fewer than the story's, in the output file the gate names.
- It reads one command line, not a tool's saved settings (`go env -w
  GOFLAGS=...`), shell startup files, a variable set in Claude Code's settings,
  or one exported in an earlier call of the persistent shell.
- In `PowerShell`, a line that builds the call's words (`-f`, `-join`, a script
  block) or hands them to `pwsh -Command` in a single-quoted script can set a
  variable and run the call unread.

### A repository with more than one checkout

- Ordinary files in another checkout can be written by the shell. `git status`
  there shows it; a frozen test changed that way is reported
  ([SDLC-E0025](errors.md#sdlc-e0025)) by that story's next gate that checks the
  freeze (test, plan, implementation, verification, commit) and at its landing.
- `GIT_WORK_TREE` around `sdlc`: it treats that directory as the checkout,
  `sdlc start` included.
- A repository outside the project whose own `.git/config` sets
  `core.worktree` to the project or a story's worktree is not judged as led
  there: only `-c core.worktree` on the line is read. `git -C <clone> checkout
  -f -- .` and `git -C <clone> restore --worktree --source=HEAD -- .` are
  allowed from the session and the implementer, and overwrite the checkout's
  files, a frozen test included (a path naming a frozen test is refused).
  Notice: `git status` in that checkout shows the change; a frozen test changed
  so is reported ([SDLC-E0025](errors.md#sdlc-e0025)) at its story's next gate
  that checks the freeze and at its landing.
- A finished story with worktrees off, between its retro and `sdlc stop`: the
  session is held to nothing in the repository's other checkouts. The loop runs
  `sdlc stop` straight after the retro.
- A session holding no story can write the files that say which checkout holds
  one; each checkout is then refused the story
  ([SDLC-E0050](errors.md#sdlc-e0050)) until a person runs `sdlc stop` in all
  but one.

A shell spelling that gets past a rule and is not listed: report privately
(GitHub private vulnerability reporting; [SECURITY.md](../../SECURITY.md)),
never as a public issue.

## Switches and logs

- **Turn off for one session (person):** `SDLC_ENFORCE=0 claude`. Exactly `0`,
  read from the environment the session starts with; setting it from inside is
  refused (`enforcement-stays-on`). Then no write or command is refused (a
  person's decisions included), a mid-story stop is not sent back, and
  [`commands.fmt_file`](configuration.md#commands) no longer runs on written
  files, all silently. Still in force: slash commands run; the seven reserved
  commands refuse themselves ([SDLC-E0079](errors.md#sdlc-e0079)); the trace is
  recorded, with no refusals.
- **See every decision:** `SDLC_DEBUG_FILE=<file> claude`. Each call ends with:

  ```text
  time=2026-11-24T10:50:42.155+01:00 level=DEBUG msg="hook decision" event=PreToolUse considered=true allowed=false rule=commit-gate via=released
  ```

  `allowed`: whether the call went through. `rule`: the rule that refused it.
  `considered=false`: the hook never reached the rules (for example, the
  session is not the one working the story).
- `SDLC_DEBUG=1`: the same log to the hook's stderr (Claude Code's debug log).
- `SDLC_TRACE=1`: adds `msg=stage name=hook ms=<n>` per call, the hook's time.
- `sdlc trace <ID>` counts a story's refusals by rule and by agent.
- When the hook cannot do its job it lets the call through with a message
  starting `sdlc:` ([warnings](../troubleshooting.md#warnings-the-hook-prints)).
  Not let through: a freeze or gate record that cannot be read (tests stay
  frozen, the commit waits, `sdlc doctor` names it); a main checkout the hook
  cannot find from a story's worktree (commit refused, every test counts as
  frozen); a working tree it cannot measure for a story whose commit waits for
  approval (refused under `commit-gate`; a commit nothing pauses goes through
  with a warning); running out of time (`not-checked-in-time`).
