# `orphan-doc`

Nothing in the repository points to a Markdown document.

One finding for each document.

## What counts

- **A document is pointed to** when another file of the repository names it — its file name, its path without the
  extension as the menu of a site has it (`guides/start`) — or names the folder it is in as a whole (`docs/plans/`,
  `docs/plans/*.md`, `'letters'` in code). Any text file counts: another document, code, a config, a script. The baseline,
  which has the names of the documents found, does not.
- A path of another file in the same folder does not count, and a document that names itself does not either.
- Left alone:
  - documents people and tools find by their name: `README`, `CLAUDE`, `AGENTS`, `GEMINI`, `SKILL`, `CHANGELOG`,
    `HISTORY`, `LICENSE`, `NOTICE`, `CONTRIBUTING`, `SECURITY`, `SUPPORT`, `CODE_OF_CONDUCT`, `index` and the like;
  - documents found by their place: in a folder whose name starts with a dot (`.github`, `.claude`), in `skills`,
    `agents`, `commands`, `prompts`, `references`, and pages a site or an app shows (`content`, `posts`, `blog`,
    `legal`, `locales`);
  - documents in `node_modules`, `vendor`, `dist`, `Pods`, `third_party`, `fixtures`, `testdata`, and excluded ones;
  - what `rules.orphan-doc.entry` names.

## Why

A document nobody can find helps nobody. Agents leave such files behind: a summary of what was done, a report, a plan
for one session. Later another agent finds it by chance in a search and takes it for the truth.

## The message

```text
warning[orphan-doc]: nothing in the repository points to docs/retries.md
  --> docs/retries.md:1:1
   = help: link it from the document its reader starts with, or delete it. One that is found from outside the repository goes in rules.orphan-doc.entry
   = key: orphan-doc:docs/retries.md
```

The key is the document.

## How to fix

- Delete it if it tells what a commit message already says.
- If someone needs it, link it from where they start: the README, `CLAUDE.md`, the document on the same subject.
- A document something outside the repository leads to, such as a wiki or a store page, goes in `rules.orphan-doc.entry`.
