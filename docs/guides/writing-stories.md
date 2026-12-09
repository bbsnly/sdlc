# Writing stories

- [Introduction](#introduction)
- [The backlog](#the-backlog)
- [Acceptance criteria](#acceptance-criteria)
  - [Sentence patterns](#sentence-patterns)
  - [What makes a criterion testable](#what-makes-a-criterion-testable)
- [More about a story](#more-about-a-story)
- [Order and dependencies](#order-and-dependencies)
- [When a story is turned away](#when-a-story-is-turned-away)

## Introduction

A story tells the loop what you want built and how you will know it is done.
Tests are written from its criteria, and the plan and the code are checked
against them. A title and one good criterion are enough to start.

## The backlog

Stories live in `user_stories.json` at the root of your repository. `sdlc init`
puts one example in it. Replace it with a story of your own:

```json
{
  "_schema": ".sdlc/templates/story.schema.json",
  "stories": [
    {
      "id": "AUTH-3",
      "title": "Reject expired sessions",
      "status": "ready",
      "acceptance_criteria": [
        {
          "id": "AC-1",
          "text": "WHEN a request carries a session token whose expiry is in the past, the API shall respond 401 and shall not read the session store."
        }
      ]
    }
  ]
}
```

Use a prefix and a number for the `id`, such as `AUTH-3`. `ready` means the
loop may start the story. Each criterion has an id, `AC-1`, `AC-2` and so on,
and a `text`. `sdlc story list` shows what `sdlc` makes of the file.

## Acceptance criteria

Every criterion becomes a failing test before any code exists, so it has to say
something a test can see from outside.

### Sentence patterns

Each pattern makes you name a trigger and an outcome. `sdlc` does not check
the pattern.

| Pattern | Use it for | Example |
| --- | --- | --- |
| `WHEN` | an event | WHEN a token has expired, the API shall respond 401. |
| `WHILE` | a state | WHILE two keys are active, the API shall accept either. |
| `IF ... THEN` | a failure | IF a token cannot be parsed, THEN the API shall respond 401. |

### What makes a criterion testable

- Name the outcome. A status code, an error value or a stored state can be
  checked. "Handle bad tokens gracefully" cannot.
- Describe behaviour, not construction. "The handler shall use
  `TokenValidator`" can only be tested by reading the code.
- Keep to one behaviour per criterion, all of it in `text`, the only part the
  loop reads.
- Keep ids stable. Tests carry their criterion's id in their name.
- A criterion that is only about what a document says gets no test. The
  reviewers and the verifier read the text instead.

## More about a story

Everything else is optional:

| Field | What it does |
| --- | --- |
| `priority` | a whole number; the lowest runs first, `0` is urgent |
| `depends_on` | ids of stories that must be `done` first |
| `risk_tier` | `low`, `medium` or `high` |
| `maturity` | `poc`, `mvp` or `production`: how hard it is tested |

A `high` story waits for your approval before its commit, and so does a story
of any tier whose change touches a path listed in
[`human_gates`](../configuration.md#human_gates). `.sdlc/templates/story.schema.json`
lists every field.

## Order and dependencies

`/sdlc:next` takes the `ready` story with the lowest `priority`. A story with
none goes last. A `todo` story is never picked, so use it for stories you are
still shaping.

A story with `depends_on` waits until every id listed is `done`, and never
starts if an id is not in the backlog. `sdlc story list` says what holds each
story back. Leave a story's entry alone while it runs. To change a waiting
story's criteria, edit `user_stories.json` in your project, not in the
worktree.

## When a story is turned away

If a criterion names an implementation, or cannot become a failing test, Gate 1
hands the story to you with a question. Fix the criterion in
`user_stories.json`, then answer with `sdlc approve AUTH-3` and type
`/sdlc:next AUTH-3`. [Approvals](human-approval-gates.md) shows where and how.
