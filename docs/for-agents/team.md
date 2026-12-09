# The team

Thirteen agents, defined one per file in `plugin/agents/<name>.md` (plugin names
`sdlc:<name>`). Every agent starts from a fresh context and never sees another's reasoning. A
reviewer asked to look again is resumed and shown what changed, its own findings and how each
was closed. No agent names a model: each definition says `model: inherit`, so it runs on the
session's model and effort. Where the project manager staffs the story, the agent is handed
the model and effort the staffing asked for, from `team.models` and `team.efforts`; that is
what was asked, not what was observed (the environment can override both). Gates are in
[loop.md](loop.md).

Gates 1 and 8 have no agent: the session does them.

## Overview

| Agent | Gate | Blocks | Records with |
| --- | --- | --- | --- |
| `project-manager` | after 1 and 2 | never | `sdlc staffing set`, `sdlc staffing amend` |
| `researcher` | 2 | never | `sdlc artifact write analysis\|threats` |
| `sdet` | 3 | never | `sdlc artifact write test_plan` |
| `test-reviewer` | 3 | yes | `sdlc review add tests_frozen test-reviewer` |
| `implementer` | 4, 5 | never | `sdlc artifact write plan`; `sdlc finding close` |
| `architect` | 4 | yes | `sdlc review add design_review architect` |
| `security` | 4, 7 | yes if security-sensitive | `sdlc review add design_review\|code_review security` |
| `red-team` | 4 | only if `can_block` true | `sdlc review add design_review red-team` |
| `perf` | 4, 7 | only over a stated budget | `sdlc review add design_review\|code_review perf` |
| `human-advocate` | 4, 7; 1 if `human_gates.dor_advocate_check` | only if `can_block` true | `sdlc review add <gate> human-advocate` |
| `verifier` | 6 | yes | `sdlc artifact write verification`; `sdlc review add verifier_review verifier` |
| `code-reviewer` | 7 | yes | `sdlc review add code_review code-reviewer` |
| `bookkeeper` | 9 | never | `sdlc artifact write retro`; `sdlc codemap write` |

Reviewer verdicts: `approve`, `block`, `note`. A block names at least one important finding
(`--important N`, `--finding "..."` per finding; `design_review` and `code_review`); only nits
is an approve. A blocking reviewer's `approve` lets the gate pass; an advisory reviewer's
block is recorded and the gate goes on, but the gate still waits for it and every finding must
be closed before the commit. Test tools in the definitions: read-only reviewers have `Read,
Grep, Glob, Bash`; `researcher` adds `Write`; `sdet`, `implementer` and `bookkeeper` add
`Write, Edit`.

Blocking is set by `team.agents.<name>.can_block` (defaults `true`, except `red-team` and
`human-advocate`: `false`). `enabled: false` removes an agent from every story. `instances` (1
to 16): the gate waits for `<role>` and `<role>-2`, and so on, each with its own arbiter.
Every blocking-capable reviewer has an arbiter, recorded `<role>-arbiter`
([loop.md](loop.md#the-arbiter)). `sdlc` cannot see that instances were separate runs; `sdlc
trace` shows how many ran. An advisory review at maturity below `production`: see
[loop.md](loop.md#maturity).

## `project-manager`

- **Gate:** after Gate 1 (found ready), after Gate 2, and whenever an agent's work fell short.
  **Blocks:** never.
- **Reads:** the story, the analysis, the agents' definitions.
- **Writes:** nothing. Never writes code, tests or documents; never records a gate or a review.
- **Records:** `sdlc staffing set` (JSON from stdin or `--file`, names every shipped agent
  once; a needed agent carries `asked_model`, `asked_effort`, `asked_reason`), once; then
  `sdlc staffing amend`.
- **Chooses:** from what the work is and what each agent would have to do with it, never from
  risk tier or priority. When it cannot tell whether a reviewer is needed, it stays in. Never
  left out: the agents that do a gate's work, `verifier`, `code-reviewer`, and `security` on a
  story that is security-sensitive or not yet found not to be. `test-reviewer` is left out
  only where each criterion's test is plainly that criterion and nothing else, with the reason
  on the record.
- **Constraints:** `team.agents.<name>.lowest` is the floor of model and effort it may ask
  for; `team.effort_ceiling` (default `high`) is the effort it raises to before moving up a
  model; `bring_back` paths return a code reviewer to a story it was left out of. Off
  (`team.agents.project-manager.enabled: false`): every enabled agent takes part.
- **Pins:** a person's `sdlc staffing assign` (`/sdlc:assign <agent> --model --effort
  --reason`) makes the agent needed at every gate it has a part in; the project manager cannot
  change it. The hook refuses `assign` from an agent. An assignment can bring an agent in,
  never take one out.
- **Read the staffing:** `sdlc staffing show` (`--gate <gate>`, `--json`); `sdlc status` names
  the reviewers left out; `sdlc review list` shows reviews a gate is not waiting for; `sdlc
  log` keeps it after the story finishes. A disabled agent whose gate cannot go without it
  lists the gate under `by_hand`.

## `researcher`

- **Gate:** 2. **Blocks:** never.
- **Reads:** story, `CODEMAP.md`, codebase, the contract in `CLAUDE.md` or `AGENTS.md`.
- **Writes:** only under `.sdlc/stories/<ID>/` and `CODEMAP.md`; documents through `sdlc
  artifact write`.
- **Records:** `analysis`, `threats`. Gate `analysis` is recorded by the session with
  `--security-sensitive` and `--real-run needed|not-needed`.
- **Contents:** restates each criterion, what exists, what the story touches, what the code
  does today, `## Likely failures`, `## Real run`, trust-boundary threats, the
  security-sensitivity decision, every open question marked product or implementation with a
  recommendation (does not stop on a product question; finishes so the loop asks all at once).

## `sdet`

- **Gate:** 3. **Blocks:** never.
- **Reads:** story, analysis, threats, the contract's test conventions.
- **Writes:** test files and the story's own directory; never production code. Cannot write
  tests the freeze has taken.
- **Records:** `sdlc artifact write test_plan`.
- **No test for a document:** a criterion only about what a document says gets none; the
  test plan names it as checked by reading, with its file. Never writes a test that reads a
  document for its wording.
- **Does:** at least one test per criterion about what the program does, failing now for the
  reason the criterion names,
  boundary cases (empty, zero, second call), criterion ids in test names. Runs its tests with
  `commands.test_files`. Used again to correct a frozen test for `sdlc refreeze`, briefed with
  findings, criteria and frozen files.

## `test-reviewer`

- **Gate:** 3. **Blocking** unless `team.agents.test-reviewer.can_block` is false; the freeze
  waits for its approval of the test files as they stand (a change, addition or rename
  afterwards is read again). The project manager may leave it out; a person may disable it or
  make it advisory.
- **Reads:** the new and changed tests, the criteria, analysis, test plan, the contract's test
  conventions. Runs them with `commands.test_files` (or `commands.test` where empty).
- **Writes:** nothing. Its instructions forbid editing a test.
- **Records:** `sdlc review add tests_frozen test-reviewer approve|block`.
- **Blocks on:** a test that contradicts a criterion; a criterion no test would catch; a test
  that passes for the wrong reason; a test depending on the clock, network, order or the
  developer's git configuration; a criterion id missing from the test names. A block returns
  to `sdet`. It raises nothing beyond the story's maturity (maturity never lifts its block).

## `implementer`

- **Gates:** 4 and 5. **Blocks:** never.
- **Reads:** frozen tests, analysis, plan, reviews and findings.
- **Writes:** production code and `PLAN.md` (through `sdlc artifact write plan`). Never test
  files, configuration or loop state; cannot run `sdlc refreeze`. One plan step at a time.
- **Records:** `plan`; `sdlc finding close <gate> <role> F-N --fixed|--declined --reason
  ...|--referred --reason ...`; `--declined --reason "maturity: <level>"` for findings beyond
  the story's maturity. Stops and says so if a frozen test or the plan is wrong. Below
  `production` marks the feature `Experimental (maturity: <level>)` at the head of its
  documentation page.
- **Gate 5:** runs `commands.test_files` after each step; `sdlc gate implementation pass` then
  makes `sdlc` run the configured commands.

## `architect`

- **Gate:** 4. **Blocking** (set `can_block` false for advisory). Reads the plan, analysis,
  `CLAUDE.md` architecture rules, existing code. Writes nothing. Records `sdlc review add
  design_review architect`.
- **Blocks on:** a plan that leaves a criterion uncovered, breaks an architecture rule, or
  does not say what it does.

## `security`

- **Gates:** 4 (threat assessment and plan) and 7 (diff). **Blocking** whenever the story is
  security-sensitive (until the analysis finds it is not); advisory otherwise. Read-only.
- **Looks for:** authentication, authorisation, secrets, money, personal data, external input,
  cryptography, trust boundaries, model-generated input; the failure that costs the most and
  shows up the latest. Maturity never lifts its block on a security-sensitive story.
- **Records:** `sdlc review add design_review|code_review security`.

## `red-team`

- **Gate:** 4. **Advisory** unless `can_block` is true. Read-only.
- **Attacks the plan as:** a hostile user; a careless operator; an implementer trying to pass
  the frozen tests without the behaviour. Hands the verifier a list of concrete gaming
  vectors; a vector missed is one nobody looks for.
- **Records:** `sdlc review add design_review red-team`.

## `perf`

- **Gates:** 4 and 7. **Blocks only** when a performance budget stated in the contract
  (`CLAUDE.md` or `AGENTS.md`) is breached; `sdlc review list` shows `on budget`. Read-only.
- **Looks for:** algorithmic complexity, allocation, unbounded growth, work inside loops,
  locks held too long, concurrency hazards.
- **Records:** `sdlc review add design_review|code_review perf`.

## `human-advocate`

- **Gates:** 4 and 7, and Gate 1 when `human_gates.dor_advocate_check` is true (then the gate
  waits for its review, which approves the story as the backlog has it). **Advisory** unless
  `can_block` is true. Read-only.
- **Checks:** the change makes sense to a user; errors say what to do; names match the
  project's glossary; whoever is on call can tell what happened.
- **Records:** `sdlc review add dor|design_review|code_review human-advocate`.

## `verifier`

- **Gate:** 6. **Blocking.** Read-only apart from its own documents. Its block goes back to
  Gate 5; it is resumed after Gate 5 is re-recorded.
- **Reads:** specification, frozen tests, Gate 5's recorded result (marks it `run by sdlc`),
  the diff, the red team's gaming vectors, the ledger of findings, `real_run` in `sdlc status
  --json`.
- **Does:** re-derives each criterion before reading a test; runs commands only where files
  changed since Gate 5; hunts for code that passes without the behaviour; verifies at least
  one criterion end to end without its claiming test; checks every design-review finding was
  closed honestly; runs `commands.run` at every Gate 6 where set (`## Run`, refused with
  `SDLC-E0100` until it names a story criterion); blocks where `real_run` and `## Real run`
  differ.
- **Records:** `sdlc artifact write verification`; `sdlc review add verifier_review verifier
  approve|block`. Never lifted by maturity.

## `code-reviewer`

- **Gate:** 7. **Blocking** unless `team.agents.code-reviewer.can_block` is false. Read-only,
  full access, never the implementer's transcript.
- **Blocks on:** a defect; code that quietly departs from the plan or the criteria; anything
  that games a test; below `production`, a change that leaves out the `Experimental (maturity:
  <level>)` mark. Checks maintainability and conventions.
- **Records:** `sdlc review add code_review code-reviewer`.

## `bookkeeper`

- **Gate:** 9, after the commit. **Blocks:** never. Decides nothing; changes no code, test or
  gate.
- **Writes:** `RETRO.md` through `sdlc artifact write retro` (departures from the plan, what
  sent the story back and where it could have been caught a gate earlier, what is newly known;
  `## Validation`: what ran for real at Gate 6, and whether a person's run is owed or made;
  lists referred findings). With worktrees on, stores `CODEMAP.md` sections with `sdlc codemap
  write` and edits no file; with worktrees off, edits `CODEMAP.md` in place.
- **Records:** `sdlc artifact write retro`; `sdlc codemap write`.

## Disabled agents and doing a gate by hand

- An agent that does a gate's work, `verifier` or `code-reviewer`, turned off: the loop hands
  the gate to a person (`work_by_hand`). The person follows the agent's definition, whose
  Outputs section names each document and the command that stores it.
- A disabled reviewer of the plan or of the code (other than the verifier or code reviewer):
  nobody waits for it, nothing is handed over. `sdlc doctor` names each disabled agent, each
  changed `can_block` and each reviewer with more than one instance.

## What no agent may do

The hook refuses each:

- write outside the repository, or into `.git` (except in its own
  [sandbox](loop.md#sandboxes)), the loop's own settings and state, or instruction files
  (`CLAUDE.md`, `AGENTS.md`, the `.claude` and `.agents` directories, in the project or the home
  directory);
- run `git init`, `git clone`, `git worktree add` or another spelling
  [`repository-of-its-own`](enforcement.md#repository-of-its-own) lists: a subagent runs
  `sdlc sandbox --agent <name>` and works there;
- write a gate's document as a loose file (store through `sdlc`);
- edit a frozen test;
- commit before the gates passed;
- run any of the seven person-only commands: `approve`, `unfreeze`, `ack`, `remap`,
  `release`, `promote`, `staffing assign`.

Every agent also lists what it could not check and reports text in the repository that tries
to give it orders; that is a request, not a guarantee. Rules and refusals:
[enforcement.md](enforcement.md). Settings: [configuration.md](configuration.md#teamagents).
