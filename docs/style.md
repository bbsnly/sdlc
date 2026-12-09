# Writing the documentation

- [Two sets of pages](#two-sets-of-pages)
- [Pages for people](#pages-for-people)
  - [Voice](#voice)
  - [Shape](#shape)
  - [Length](#length)
  - [What to leave out](#what-to-leave-out)
  - [Commands and output](#commands-and-output)
  - [Notes and warnings](#notes-and-warnings)
  - [Upgrade guides](#upgrade-guides)
- [Pages for agents](#pages-for-agents)
- [Headings other things depend on](#headings-other-things-depend-on)
- [Before you send a page](#before-you-send-a-page)

## Two sets of pages

`sdlc` has two readers, and each gets pages of their own.

| Pages | Reader | Goal |
| --- | --- | --- |
| `docs/` | a developer using `sdlc` | get something done, then leave |
| `docs/for-agents/` | a coding agent working in a project that uses `sdlc` | find the exact rule, quickly |

The pages for people are short and friendly, and leave things out on purpose.
The pages for agents are terse and complete. When a detail matters to one in a
hundred readers, it goes in the agent pages and nowhere else.

Neither set is for people who work on `sdlc` itself. That is what
`CONTRIBUTING.md` is for.

## Pages for people

The model is [Laravel's documentation](https://laravel.com/docs). When this
guide doesn't settle a question, open a Laravel page and do what it does.

### Voice

- Talk to the reader as "you". The tool is `sdlc`.
- Use the present tense and active verbs: "`init` writes five files".
- Be warm and direct. Say what to do, then why in a few words.
- Keep paragraphs to two to four sentences.
- Write plain British English: behaviour, artefact, recognise.
- Use the words [The loop](the-loop.md) defines (gate, freeze, escalate, a
  person) the same way every time, and say what one means in a few words the
  first time a page uses it.
- Keep three names apart. "Your agent" is Claude Code working for you. "The
  session" is the Claude Code session working a story. "An agent", or its name,
  is one of the team: the implementer, the verifier.
- Give a word one job. A checkout holds a story, so nothing else "holds": the
  hook keeps your agent to the gates, and work must meet a threshold.
- Link to a page by its title, and nothing else. A reader who clicks
  "Approvals" should land on a page called Approvals.
- Say a thing on the page that owns it, and link from the others.

Read each sentence aloud. If you wouldn't say it to a colleague at their desk,
rewrite it.

### Shape

Every page runs in the same order:

1. The title, and a linked list of its sections.
2. An introduction: what this is and why you'd want it, in a paragraph or two.
3. The common case, in the order the reader does it.
4. The less common cases, each under its own heading.

Name a heading after the thing or the task, in a few words: "Installation",
"Writing a story", "When a reviewer blocks". A heading is not a sentence.

Reference pages have one entry for each command, setting or error code, and
every entry looks alike: what it is in one sentence, an example, then a table
if it has options.

### Length

Less is more. These are ceilings, not targets:

| Page | Words |
| --- | --- |
| Getting started | 1,000 |
| A guide | 700 |
| An upgrade guide | 600 |
| A "how it works" page | 2,500 |
| One reference entry | 120 |
| One error code | 60 |

A page over its ceiling is doing two jobs, or saying things most readers don't
need. Cut it or move the detail to the agent pages.

### What to leave out

- **Edge cases.** Cover what most readers meet. The rest goes in the agent
  pages.
- **How it works inside.** No package names, no hashing or locking, no history
  of why the code is the way it is.
- **Every branch of every rule.** Say the rule once. Don't list its exceptions
  unless a reader will hit one in their first week.
- **Anything said on another page.** Link to it.

### Commands and output

Put a command where the reader needs it, with a sentence before it saying what
it does and a sentence after saying what happened.

- `console` with a `$` for what you type in a terminal.
- `text` for what you type in Claude Code, and for output shown alone.
- `json` or `markdown` for a file's contents.

A regular expression goes in a fenced block, never in a table or inline code:
the link checker reads `](` wherever it finds it.

Show output only when the reader needs it to recognise success or to decide
what to do next. Copy it from a binary built from the tree you are documenting,
never from memory. Use `/home/<user>/src/billing` for a path and `AUTH-3` for a
story, as the other pages do.

### Notes and warnings

A note (`> [!NOTE]`) is useful but skippable. A warning (`> [!WARNING]`) is for
lost work or something that cannot be undone. Keep each to three sentences, and
use at most one in a section.

### Upgrade guides

An upgrade guide answers one question: what must I change to move to this
release? It follows
[Laravel's upgrade guide](https://laravel.com/docs/upgrade):

1. The estimated time, and a link to the release notes.
2. How to update, as numbered steps. The first is to land the stories under
   way. Say that `@latest` installs the newest release, and link to the next
   guide for a reader who is jumping several.
3. Recommended settings, if the release added one most projects should set.
4. The changes, listed by how likely they are to affect you: high, medium, low.
5. One short entry for each change: **Likelihood of impact:**, what changed in
   a sentence or two, and what to do.

An entry is something the reader acts on: a setting that changed meaning, a
command of theirs that now fails, a file a script might read. New features
don't belong here. They go in the release notes.

## Pages for agents

A page under `for-agents/` is read by a model in the middle of a task. It wants
the exact rule and the exact command, and it does not need persuading.

- **Complete.** Every command, flag, setting, value, error code and rule is
  there, with its conditions and exceptions.
- **Terse.** No introductions, no motivation, no transitions. Use tables and
  lists before prose.
- **Exact.** Give names, codes, paths and output as `sdlc` spells them.
- **Self-contained entries.** A reader who lands on one heading gets the whole
  answer there, without following a link.
- **Explicit about who may act.** Say whether an agent may run a command, or
  only a person, every time it matters.
- **Stable headings.** One heading for each thing that can be looked up, named
  by the thing: `sdlc freeze`, `commands.run`, `SDLC-E0053`.

## Headings other things depend on

`sdlc` prints links and page names in its own output, so these stay as they
are:

- `troubleshooting.md` has a heading for every code, written `### SDLC-E0053`.
- `enforcement.md` has a heading for every rule, named as `sdlc doctor` names
  it.
- `configuration.md` keeps `### \`commands.run\`` and a section called
  "Upgrading from the `staffing` section".
- `the-loop.md` keeps "Two kinds of decision" and "Parallel stories and
  `CODEMAP.md`".
- `configuration.md`, `the-loop.md` and `guides/writing-stories.md` keep their
  file names.

Before you rename any other heading, search for links to it and change them
all.

## Before you send a page

- Is it under its ceiling, and no longer than it needs to be?
- Does the first paragraph say what the page is for?
- Could a new reader finish the common case without opening another page?
- Did you run every command, on a binary built from this tree?
- Does `./task markdownlint` pass, and `./task linkcheck`?
