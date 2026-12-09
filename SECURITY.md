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
| anything older | no, upgrade |
| `main` | yes, and that is where a fix lands first |

## What counts as a vulnerability

`sdlc` installs a binary, registers hooks with Claude Code, and decides whether
a command a model proposed may run. A defect is a security defect when it
breaks one of these:

- **The line between a person and an agent.** Anything that lets a model-driven
  session do what only a person may: `approve`, `unfreeze`, `ack`, `remap`,
  `release`, `promote`, `staffing assign`, or the matching slash command such
  as `/sdlc:approve`. That includes a second Claude Code session started to
  type one, and a write to your Claude Code configuration (`~/.claude`,
  `~/.claude.json`) from a project that uses `sdlc`.
- **The shell policy.** A command that should have been denied and was allowed.
  Spellings that evade classification are the most useful reports.
- **The test freeze.** A way for the agent that writes the code to change a
  frozen test, or for `sdlc refreeze` to take in a correction that moves the
  acceptance criteria.
- **Getting the binary onto a machine.** The installer, the plugin launcher and
  the checksum pins: anything that runs a binary that does not match its pin.
- **The release build.** Anything that gets a release built from a commit that
  is not on trunk.
- **Story ids and paths.** A story id or review subject that reaches a path
  outside the story's directory.
- **The hook's deadline.** A way to get a call the hook checks past its
  25-second deadline without a refusal.
- **Commit records.** The hook writes down each commit it allows, in the git
  directory under `sdlc/commits/<story>/`, and the commit gate reads them. A
  way for a session to write or remove one, or to make the gate record a
  commit the session did not land, is in scope.
- **The `CODEMAP.md` landing.** A story's bookkeeper keeps sections of
  `CODEMAP.md` in the git directory under `sdlc/codemap/<ID>.md`, and
  `sdlc stop` commits them to trunk. A way to make that commit change another
  path, to get past the form `sdlc codemap write` holds the text to, or for a
  session to run `sdlc remap`, is in scope.
- **Checkout claims.** Which checkout holds a story is a claim in the git
  directory under `sdlc/claims/<ID>.json`. A way for a session to write
  another checkout's backlog, records or claims, or to leave the hook's reach
  by adding worktrees, is in scope.
- **Corrections of a frozen test.** `sdlc refreeze` takes a correction only
  if the acceptance criteria are unchanged, the corrected test still fails on
  the original code, no frozen test is removed or renamed, and every staffed
  test reviewer approved the tests, and a correction is left under
  `freeze.max_corrections`. A way past one of these is in scope.

The hook's known limits are listed in
[Enforcement](https://github.com/bbsnly/sdlc/blob/main/docs/enforcement.md).
A report that goes past a rule the hook reads is in scope. A report of a limit
listed there is not.

## What is out of scope

- The behaviour of Claude Code itself. Report those to Anthropic.
- A model writing bad code that this tool then runs through its gates. The loop
  is a process, not a sandbox.
- The limits that
  [Enforcement](https://github.com/bbsnly/sdlc/blob/main/docs/enforcement.md)
  lists as not held.
