# `doc-size`

A Markdown document is longer than its reader takes in.

One finding for each document, and one for a skill's description.

## What counts

| Document | Limit | Why |
|---|---|---|
| `CLAUDE.md`, `CLAUDE.local.md` | 40,000 characters | Claude Code warns about a longer one: it is read in full at the start of every session. |
| `AGENTS.md`, `AGENTS.override.md` | 32,768 bytes | Codex reads no more than that by default (`project_doc_max_bytes`) and leaves out the rest. |
| The `description` of a `SKILL.md` | 1,024 characters | It is what an agent sees of a skill when it chooses one. |
| What `rules.doc-size.limits` names | as set, in characters | Your own rule. It holds instead of the limits of the first two rows. |

```json
{
  "rules": {
    "doc-size": { "limits": { "/CLAUDE.md": 15000, "*/**/CLAUDE.md": 5000, "docs/agents/": 20000 } }
  }
}
```

A limit with a wildcard holds for documents to come too; one for a certain document or folder that is not there is a
config warning. A document no limit names may have any length. Documents in `node_modules`, `vendor`, `dist`, `Pods`,
`third_party`, `fixtures`, `testdata`, and excluded ones are not read.

## Why

An instruction file is read on every task, whether it helps or not. What is in it takes the place of the code the agent
has to keep in mind, and the more rules it has, the fewer are followed. It grows by a paragraph at a time, and nobody
sees the day it gets too long.

## The message

```text
warning[doc-size]: CLAUDE.md is 16,204 characters long; the limit is 15,000
  --> CLAUDE.md:1:1
   = help: keep what every reader needs; move the rest to documents of their own, each with a line here that says when to read it
   = key: doc-size:CLAUDE.md
```

The key is the document, with `#description` for a skill's description; the metric is its length. A document that is
recorded in the baseline as too long may get shorter, but not longer.

## How to fix

- Keep what every reader needs on every task: the layout, the hard rules, the commands.
- Move a procedure, the detail of a subsystem and the history to documents of their own, each with one line here that
  says when to read it. Agents load such a document only when the task needs it.
- Drop what the code, the config or the git history says already.
