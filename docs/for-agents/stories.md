# Stories

- [Backlog file](#backlog-file)
- [Story fields](#story-fields)
- [Statuses](#statuses)
- [Acceptance criteria](#acceptance-criteria)
- [Validation](#validation)
- [Dependencies, priority and selection](#dependencies-priority-and-selection)
- [Maturity](#maturity)
- [Who edits the backlog](#who-edits-the-backlog)

## Backlog file

- **Path:** `backlog.path` in `.sdlc/config.json`; default `user_stories.json` at
  the repository root. Read from the checkout; no commit needed to start.
- **Shape:** `{"_schema": "...", "stories": [ ... ]}`.
- **Schema:** `.sdlc/templates/story.schema.json` (written by `sdlc init`).
  `sdlc` checks less than the schema does; see [Validation](#validation).
- **Missing file:** `SDLC-E0007`. **Bad JSON, a missing or unknown status, a missing
  title or a bad `maturity`:** `SDLC-E0008`. **An id with unusable characters:**
  `SDLC-E0015`.
  Every command reads the backlog, so one mistake stops them all.
- **Inspect:** `sdlc story list` (`>` marks the story `sdlc start` would pick, and
  each line says what holds a story back), `sdlc story show <ID>`.

## Story fields

| Field | Type | Required | Values and notes |
| --- | --- | --- | --- |
| `id` | string | yes | schema pattern `^[A-Z][A-Z0-9]*-[0-9]+(\.[0-9]+)*$`, e.g. `AUTH-3`; names the story in commands, commits and `.sdlc/stories/<ID>/` |
| `title` | string | yes | used by the commit and the retro |
| `status` | string | yes | see [Statuses](#statuses) |
| `acceptance_criteria` | array | yes | at least one `{id, text}`; see [Acceptance criteria](#acceptance-criteria) |
| `priority` | integer, >= 0 | no | lowest runs first; `0` = urgent fix-forward, `1` = highest normal |
| `depends_on` | array of ids | no | story ids that must be `done` before this one starts |
| `risk_tier` | `low`, `medium`, `high` | no | absent counts as `low`; `high` pauses at Gate 8 for a person (see `human_gates.pre_commit_pause_tiers`) |
| `maturity` | `poc`, `mvp`, `production` | no | see [Maturity](#maturity) |
| `as_a`, `i_want`, `so_that` | string | no | user-story sentence |
| `non_goals` | array of strings | no | out of scope; every agent reads them |
| `notes` | string | no | free text |
| `decisions` | array of `{at, by, text}` | no | choices a person made about the story; agents read them |
| `created`, `updated` | string | no | timestamps; `sdlc` sets `updated` on a status change |

Unknown fields are kept untouched. A `risk_tier` of any value is also paused
where the change touches a path in `human_gates.pre_commit_pause_paths`.

## Statuses

| Status | Meaning | Set by |
| --- | --- | --- |
| `todo` | written, not ready; never taken by a bare start; `sdlc start <ID>` starts it | person |
| `ready` | may be started | person |
| `in_progress` | being worked | `sdlc` |
| `awaiting_human` | escalated; waits for a person's answer | `sdlc` |
| `blocked` | cannot go on; `sdlc start <ID>` refuses it (`SDLC-E0010`: set its status back to `ready`) | person |
| `done` | landed on trunk | `sdlc` |
| `dropped` | abandoned; `sdlc start <ID>` refuses it (`SDLC-E0010`) | person |

Any other spelling is `SDLC-E0008`. Only a person sets `todo`, `ready`, `blocked`
and `dropped`, by editing the backlog. `sdlc promote <ID> <maturity>` (person) sets
a done story back to `ready` at a higher maturity.

## Acceptance criteria

Object `{"id": "AC-n", "text": "...", "type": "..."}`. Only `id` and `text` are
required; `id` matches `^AC-[0-9]+$`. The loop reads `text` alone: a criterion
split into `given`/`when`/`then` fields of your own is empty to it. Tests carry
the id in their name (`AC-1`, or `AC1`/`AC_1` in a subtest name).

`sdlc` does not check the pattern; Gate 1 reads each criterion as a test author
would.

| Pattern | Use for | Form |
| --- | --- | --- |
| `WHEN` | event | `WHEN <trigger>, the <system> shall <response>.` |
| `WHILE` | state | `WHILE <state>, the <system> shall <response>.` |
| `IF ... THEN` | failure | `IF <condition>, THEN the <system> shall <response>.` |
| `WHERE` | option | `WHERE <feature is on>, the <system> shall <response>.` |
| ubiquitous | always true | `The <system> shall <response>.` |

Testable: names an outcome a caller can observe (status, error value, stored
state), one behaviour per criterion, no implementation names. A criterion only
about what a document says gets no test; reviewers and the verifier read the
text ([loop.md](loop.md#gate-3-frozen-tests)). Keep ids stable;
renumbering breaks the trail from test to criterion. Boundary cases are the test
author's to add.

A criterion that names an implementation or cannot become a failing test fails
Gate 1: `sdlc gate dor fail`, then `sdlc escalate spec_unclear --message "..."`.
A story with no criterion `text` cannot pass Gate 1: `SDLC-E0044`.

## Validation

`sdlc` insists on:

- Valid JSON.
- Every story has `id`, `title` and a known `status`.
- Each id is letters, digits, dots, dashes and underscores, starting with a letter
  or digit.
- `maturity`, where present, is one of the three values.

A failure names the story, as `SDLC-E0008` and `SDLC-E0015` do. Unknown id given to
a command: `SDLC-E0009`.

## Dependencies, priority and selection

`sdlc start` with no id takes a story already under way (`in_progress` or
`awaiting_human`) if there is one, whatever its status or `depends_on`, unless
another checkout holds it. Otherwise it takes, from `ready` stories whose
`depends_on` are all `done`, the lowest `priority`. No priority counts as 999.
Ties go to the lower id, numbers compared as numbers (`AUTH-2` before `AUTH-10`).
A `todo` story is never taken without a name. A story under way but
`awaiting_human` is refused (`SDLC-E0036`) until a person answers.

- `sdlc start <ID>` (`/sdlc:next <ID>`) puts a story ahead of priority order and is
  the only way to start a `todo` story.
- A story that is `blocked` or `dropped`, or waits on an id not `done`, is refused
  with `SDLC-E0010`, which names why; a `todo` story starts. A dependency on an id
  absent from the backlog, or on a `dropped` story, waits for ever;
  `sdlc story list` says so.
- A finished story is refused with `SDLC-E0033`. A story waiting for a person is
  refused with `SDLC-E0036` until a person answers. A story held by another checkout
  is refused with `SDLC-E0050`; its worktree is `.sdlc/worktrees/<ID>`, and other
  checkouts pass over it.

## Maturity

A story's `maturity` is read once, when its first gate begins, and kept on its
record. Without one, `backlog.default_maturity` applies (`production` unless set).
Editing it in the backlog while the story runs changes nothing.

| Value | Proves |
| --- | --- |
| `poc` | the happy path and the cases the criteria name |
| `mvp` | that, plus each failure in the analysis's `## Likely failures`, with a message saying what to do |
| `production` | everything |

To raise it on a done story: `sdlc promote <ID> <mvp|production>` (person; also
`/sdlc:promote`). It refuses a story that is not done, one that owes a real run, and
a maturity not above the one it was done at.

## Who edits the backlog

- **Person:** any field, between stories.
- **`sdlc`:** `status` and `updated` as a story moves; `maturity` via `promote`.
  Key order, indentation and unknown fields are preserved.
- **Agent:** never. The hook refuses a write (`backlog-is-not-edited`), so the
  criteria and tier a story started with stay fixed. A person edits a running
  story only to answer a hand-over.
