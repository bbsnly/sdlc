# sdlc reference for agents

Audience: a coding agent working in a project that uses `sdlc`. Complete and
terse. The pages for people are in [`docs/`](../README.md).

## Pages

| Page | Look here for |
| --- | --- |
| [setup.md](setup.md) | install, `sdlc init`, existing projects, Claude Desktop, updating, tuning commands |
| [stories.md](stories.md) | backlog file, story fields, statuses, acceptance criteria patterns |
| [loop.md](loop.md) | the nine gates, gate records, documents, escalation, rework, landing, worktrees |
| [team.md](team.md) | each agent: gate, model, what it reads and writes, whether it blocks |
| [commands.md](commands.md) | every command and flag, who may run it, output, exit status |
| [configuration.md](configuration.md) | every key in `.sdlc/config.json`: type, default, values, effect |
| [enforcement.md](enforcement.md) | every hook rule: what is refused, when, for whom, and the way through |
| [errors.md](errors.md) | every `SDLC-E` code: meaning, cause, fix |
| [situations.md](situations.md) | what to do when: a reviewer blocks, a frozen test is wrong, a refusal, a stop, trunk moved |
| [upkeep.md](upkeep.md) | cost tracking, reviewing what landed, consolidating retros |

## Conventions

- One heading per thing that can be looked up, named as `sdlc` spells it:
  `sdlc freeze`, `commands.run`, `SDLC-E0053`.
- Each entry is self-contained.
- **Who** says who may act: `person` (a human at the keyboard, never an agent),
  `agent` (any agent of the session), or a named agent such as `sdet`.
- `<ID>` is a story id. `trunk` is the branch named by `git.trunk_branch`.
- When an entry says an action is a person's, an agent stops and tells the
  person. It does not look for another route.

## Entry shapes

A command:

```markdown
## `sdlc freeze`

Locks the acceptance tests by content.

- **Who:** agent (the session, at Gate 3). Refused to: implementer.
- **Usage:** `sdlc freeze [--json]`
- **Needs:** ...
- **Does:** ...
- **Refuses with:** `SDLC-E0000` when ...
- **Exit:** 0 on success; 1 on refusal.
```

A setting:

```markdown
### `commands.run`

- **Type:** string. **Default:** unset.
- **Effect:** ...
- **Notes:** ...
```

An error code:

```markdown
### SDLC-E0053

- **Means:** ...
- **Cause:** ...
- **Fix:** ... (**Who:** person)
```
