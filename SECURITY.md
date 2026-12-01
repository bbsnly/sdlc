# Security policy

## Reporting a vulnerability

Please report security issues through GitHub's private vulnerability reporting:
[open a report](https://github.com/bbsnly/sdlc/security/advisories/new). That
keeps the details private until there is a fix to ship.

Please do not open a public issue for a vulnerability.

You should get an acknowledgement within a week. This is a single-maintainer
project, so please read that as a good-faith commitment rather than an SLA.

## Which versions get fixes

The latest release, and only that. This is a single-maintainer project before
1.0: there are no maintenance branches, and a fix ships as the next release
rather than as a patch to an older one.

| Version | Supported |
| --- | --- |
| the latest release | yes |
| anything older | no — upgrade |
| `main` | yes, and that is where a fix lands first |

## What is in scope

`sdlc` installs a binary, registers hooks with Claude Code, and decides whether
a command a model proposed is allowed to run. The parts where a defect is a
security defect rather than a bug:

- **The shell policy.** A command that should have been denied and was allowed.
  Spellings that evade classification are exactly the class of report that is
  most useful here.
- **The installer.** Anything that lets a downloaded artifact be replaced,
  or that places a binary without verifying its checksum against the pins
  shipped in the package.
- **Privilege of the model caller.** Anything that lets a model-driven session
  perform an action reserved for a human in a terminal.
- **The person's slash commands.** `/sdlc:approve` and the others run a
  person's decision from inside Claude Code. Anything that lets a model start
  one, or have one run as if a person typed it: a payload the hook takes for a
  person's that is not, a second Claude Code session started to type one, or a
  write to the person's Claude Code configuration (`~/.claude`,
  `~/.claude.json`) from a session in a project that takes part. The hook runs
  a typed slash command only where four things about its own environment hold:
  `AI_AGENT` holds the label Claude Code gives a hook it runs itself, ending `_harness`,
  `CLAUDE_CODE_EXECPATH` is absent, `GIT_EDITOR` is not exactly `true`, and
  `CLAUDE_CODE_SESSION_ATTENDED` is exactly `1`. It trusts Claude Code to set
  those for its own hooks and not for a model's tools, and the shell rules to
  refuse a command that changes them; a way past either is in scope. A session
  in a project that does not take part is held to nothing, and can write that
  configuration, this plugin's launcher, binary and checksums included; that
  residual is accepted, and [enforcement](docs/enforcement.md#claude-config-is-the-persons)
  says so.
- **Story ids and the file names the store builds from what a record says.** A
  story id or a review's `subject` becomes a path under `.sdlc/stories/`. A
  spelling that reaches a path outside the story's directory, or a kept plan
  revision printed that does not match its name, is in scope. Changing or
  deleting a kept revision is not: the diff is then refused, and that reviewer
  reads the whole plan.
- **The plugin's own fetch.** `plugin/checksums.txt` and the launcher's
  fetch, verify and run path: anything that gets a binary run that does not
  match the checksum the plugin pins, or that has the launcher trust a checksums
  file served beside the archive. The pins are committed by a person, after the
  release is published, and reviewed against the release's attested checksums.
- **What `release.yml` builds.** It accepts a tag whose commit is on trunk, or
  exactly one commit on top of trunk on `release/<tag>`, counted, so a merge
  that brings other commits is refused. Anything that gets it to build
  a commit with more than that release commit outside trunk.
- **What the hook writes down about commits.** Each commit the hook allows, it
  writes down the HEAD the commit is made on, in the repository's git directory
  at `<git-dir>/sdlc/commits/<story>/`, and the commit gate works out the
  story's range of commits from those. A range is what the hook saw the session
  land, not proof of it: what is written down is a claim, the commit gate
  believes it, and it is protected from the session only by the same
  classification that protects `.git/hooks`. A way for a session to write or
  remove one, or to make the gate record a commit the session did not land
  without one of the limits below, is in scope.
- **What a landing puts into `CODEMAP.md`.** A story's bookkeeper stores
  sections of the root `CODEMAP.md`, kept in the repository's git directory at
  `<git-dir>/sdlc/codemap/<ID>.md`, and `sdlc stop` commits them to trunk after
  the story has landed, with no reviewer. `sdlc` makes that commit itself: it
  is not signed and runs no hook of the repository. The text is a model's, so
  what is in scope is anything that lets it be more than text in that one
  file: a way to make the commit change another path, to get a heading or a
  body past the form `sdlc codemap write` holds it to, or for a session to run
  `sdlc remap`, which is a person's. That form is held as `sdlc` reads the
  map, not as every Markdown renderer does: a fenced block inside a list item
  or an HTML block is a known difference, and a report says how it goes past
  `sdlc`'s own reading. The kept file is
  protected from a session only while that session holds a story, by the
  classification that protects `.git/hooks`, and then not where the path is
  built by a substitution, which is not placed; a session that holds none can
  already commit to trunk, and the limits `docs/enforcement.md` lists under
  "Not held" are known.
- **Which checkout holds a story.** In a repository with linked worktrees, the
  checkout that starts a story holds it, and a claim at
  `<git-dir>/sdlc/claims/<ID>.json`, in the git directory every checkout
  shares, names that checkout's path. Git never shows, commits or pushes it,
  and the path in it is only compared, printed and used to find that
  checkout's session; it is not written to any record. A session held in one
  checkout is held to the same rules in every other checkout of the repository.
  A way for a held session to write another checkout's backlog, records or
  claims, to commit there, or to leave the hook's reach by adding worktrees, is
  in scope; the limits `docs/enforcement.md` lists under "A repository with more
  than one checkout" are known.
- **The hook's deadline.** Claude Code kills a hook that outlasts the 30 seconds
  it gives a tool call, and a killed hook lets the call through with no rule
  applied. So the hook answers first: a command the hook cannot finish reading
  in time, or a change to a file it cannot check in time, is refused 25 seconds
  after the hook starts. A way to get a call the hook has learnt it checks past
  that deadline without a refusal is in scope. So is a way to make the hook
  refuse for time in a session that holds no story, other than for a command
  in a project that takes part.

What the commit gate checks is that its range holds exactly the commits it was
told about, except in the case the last limit below describes, never that it
holds every commit the story made. The known limits, so that a report can say
which one it goes past:

- A commit the hook did not watch is missing from the range and leaves no sign,
  except in the last limit below; and one made straight on a HEAD the hook wrote
  down joins it with no sign either, when it is the last commit before the gate.
- Some commands are written down though they commit nothing, because nothing in
  their words tells them from a commit: one git refuses, `git merge` of an
  ancestor, `git rebase` onto a branch it is already up to date with, `git am`
  on an empty mailbox. So is a command the person denies at Claude Code's
  permission prompt, or another hook refuses, because the hook is asked before
  either. A person's commit made on that HEAD is then read as the story's.
- The flags are read from the words as written, not as the shell expands them.
  `git commit -m x $'--dry-run'` and `git commit -m x --dry-\run` are both
  `--dry-run` to the shell, and `$DRY`, `$(echo --dry-run)` or a variable set
  earlier in the line can be anything; each is written down though it commits
  nothing.
- Nothing is written down for a commit whose repository the words do not
  identify as this one: a directory reached through a variable, a glob, `~-`,
  `cd -`, `popd`, a script run by `source` or `eval`, or CDPATH; a `-C` or
  `--git-dir` the shell expands; any assignment to `GIT_DIR`; or a repository
  nested inside the project. The commit is allowed or refused exactly as
  before, and the story loses that observation, so its range can come out
  shorter or as no range. That is the direction chosen: the refusal assumes
  this project when unsure, and the recorder taking the same guess wrote down
  this project's HEAD for a commit made elsewhere.
- An inline alias's expansion (`git -c alias.x='commit --dry-run' x`) is split on
  spaces rather than read as a shell would, so quotes inside it are kept and a
  flag in quotes is not seen. The command is then written down though it commits
  nothing.
- History rewritten under the loop — a rebase, a force-push, a squash — can put a
  person's commit in a story's range and leave the story's own out. Dropping
  what was written down on a rewrite — recording no range once a HEAD it names
  is no longer reachable — was considered and not taken: it catches only
  `git rebase` spelled that way, misses
  `git pull --rebase`, and turns every `git commit --amend` story into one with
  no range.
- Anyone who can write into the git directory can plant a HEAD, and what that
  buys is an unrelated commit already on trunk read as the story's.
- A story waits for a person where its tier is in `pre_commit_pause_tiers` or
  its change touches a path `pre_commit_pause_paths` lists. The change is
  measured from where a worktree story's branch left trunk, so a branch moved
  past the shell rules (refs, trunk) shifts what is measured, as it shifts the
  freeze and the range. In one checkout it is measured from the commit the
  record names as the start of the story's commits, and every `sdlc start`,
  a resume included, moves the record's base to HEAD: a commit the hook did not
  see, made before a restart, is folded into that base, and the pause and every
  reviewer miss it. That needs a hook bypass first, and closing it needs a start
  commit on the record that no command moves. In one checkout the configuration
  committed where the story started counts as well as the file on disk, its
  tiers as well as its paths, so a git operation that rewrites the file without
  naming it (`git apply`, `git cherry-pick -n`, `git merge --squash`) narrows
  neither, and a person who narrows a list commits that before the story
  starts. The pause reads paths, not content: a change through a link is
  matched by the link's own path.
- Where a story waits, by its tier or a path, a story in its own worktree is
  held at the stop to the commit its range ends at: a commit amended or added after the
  commit gate is refused until a person approves it. A story with no range is
  not held at all, which a commit the hook did not write down can bring about
  on the first pass; a range that stops short of HEAD is refused at the stop
  unless only commits that change the root `CODEMAP.md` alone follow it, and any
  number of those pass, with any author and message. The first message and
  author a session gives a commit are read by nobody.
- A story in its own worktree that is put onto a later trunk commit than the one
  it was cut from, by a person's rebase, by the one rebase the hook allows a
  session or by the stop's own replay, has its range start at that trunk commit,
  and the commits from there up to the first one the hook watched being made are
  the story's with nothing naming them: the rebase made them again, on commits
  that did not exist before. A person's commit made right on that trunk commit,
  or on the rebased story before the session's next commit, is read as the
  story's, and a story whose range was "no range recorded" because a person's
  commit sat among its own can read as a clean range once it has been put onto a
  later trunk commit. The change the reviewers saw and the warning of the loop's
  own files do not depend on it: they cover everything from that trunk commit to
  HEAD, and where trunk has been pointed at one of the story's own commits, that
  commit and those before it are outside both.

The deadline has a known limit of its own. The hook refuses only a call it has
learnt it checks, so a hook that Claude Code kills before it has learnt whether
the call is one it checks still lets the call through and says nothing. Before
it knows, the hook looks for the project from every path a command names, and
that search is not bounded; nor is a call that never finishes arriving.
`docs/enforcement.md` describes the limit under `not-checked-in-time`. A report
that gets the same result with a shorter command, or after the hook has learnt
it checks the call, is a new finding and not this known limit.

`SDLC_HOOK_DEADLINE_MS` can only shorten the deadline. It is read from the
environment the session was started in, which nothing run inside the session
changes, and it is not among the settings a command is refused for naming: the
most it can do is have a call refused sooner.

### The correction of a frozen test

`sdlc refreeze` takes a fresh test author's correction of a frozen test into
the freeze without a person, so it is not one of a person's commands, and it
is not one of the commands that refuse themselves. What it guarantees,
whoever runs it: a correction cannot move the acceptance criteria, which must
be byte for byte as the freeze took them; a corrected test still fails at the
commit the story was cut from, by the one exit status of one run of the
changed and new test files, so where the runner runs a whole package another
test, or a reason that is no test at all, can be what fails, and the log shows
which; no frozen test is removed or renamed, as the configured name pattern
reads names; and every staffed test reviewer approved the tests as they are.
The implementer cannot correct a test or run `sdlc refreeze` through any
command the hook reads. What it does not guarantee: two agents other than the
implementer, the test author and the test reviewer, could still loosen a test
against its criterion between them.

The line between the implementer and its tests is the hook's, and is not held
where the hook does not read. Through words or a script from standard input, a
substitution or a file, `sdlc` reached under another name, or a line built to
be misread, an implementer can write a test, record the test reviewer's
approve with `sdlc review add`, and run `sdlc refreeze`, each in one line. A
script the hook does not read reaches `sdlc refreeze` that way. That is a
known limit, which `docs/enforcement.md` lists under "Not held", and a report
of it is not in scope; a way past the five conditions of `sdlc refreeze`
itself, or past a rule the hook does read, is. A person notices such a
correction in `sdlc log`, as a decision with no run of the test author or the
test reviewer behind it in `sdlc trace`; a missing run is a reason to look,
not proof.

## What is out of scope

- The behaviour of Claude Code itself. Report those to Anthropic.
- A model writing bad code that this tool then dutifully runs through its
  gates. The loop is a process, not a sandbox.
- A test corrected and taken in by `sdlc refreeze` through a command the hook
  does not read, as [the correction of a frozen test](#the-correction-of-a-frozen-test)
  says.
