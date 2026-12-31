# `stale-doc`

A Markdown document points to what is gone: a file, a script, a page, the files an agent's rule is for.

One finding for each document, listing what it points to in vain: globs, links and scripts, then files, the last deleted one
first, so what a change has just broken is at the top of a long list.

## What counts

- **A file** git once had: a path in inline code — `` `src/queue/ring.ts` ``, also with a line (`ring.ts:12`) — with a
  folder and an extension people write by hand (code, configs, Markdown). It is looked for next to the document, from
  the root, and as the end of any path of the repository, because a document may leave out where a path begins. A path
  is reported only when there is no such file **and** git's history says there was one: a path nobody ever had is an
  example, or a file to make. When exactly one file of the same name is left, the message says where.
- **A script** a `package.json` of the repository once had and none has now, in a command that runs it: `yarn check-db`,
  `npm run check-db`, `pnpm check-db`, `bun run check-db`, in inline code or in a code block.
- **A link** to a file or a folder of the repository: `[setup](docs/setup.md)`, an image, a reference
  (`[setup]: docs/setup.md`). The anchor is not checked.
- **A glob of an agent's rule** that matches no file: one under `paths` at the top of `.claude/rules/*.md` or of a skill
  in `.claude/skills`. The agent reads the rule when it opens a file one of them matches, so it never reads it on
  account of this one. Globs start from the folder that holds `.claude`. One of files git ignores is left alone.
- Left alone:
  - links to a site, to an anchor, from the root of a site (`/pricing`), or out of the repository;
  - paths in code blocks, with a pattern or a placeholder (`src/*.ts`, `<app>/main.ts`), in `node_modules`, and files
    git ignores that are on the disk;
  - changelogs and histories, by their name, and the documents in `rules.stale-doc.history`;
  - documents in `node_modules`, `vendor`, `dist`, `Pods`, `third_party`, `fixtures`, `testdata`, and excluded ones.

What a document says in words is not checked: only a person or an agent can tell whether it still holds.

Git's history is needed for files and scripts. In a shallow clone, as CI makes by default, only links are checked and
the rest of a recorded finding counts as better, never as worse.

## Why

An agent believes what a document says. It looks for the file that is gone, does not find it, and searches the whole
repository, or worse, makes the file again. A person stops trusting the document. Both read it on every task, so a
wrong line costs more than a missing one.

## The message

```text
warning[stale-doc]: docs/map.md points to 3 things that are gone
  --> docs/map.md:9:1
   = note: line 9: no package.json has the script check-db any more
   = note: line 4: the file src/ring.ts is gone; core/ring.ts has its name
   = note: line 12: the link retries.md leads nowhere
   = help: say what holds now, or delete it; a document about the past goes in rules.stale-doc.history
   = key: stale-doc:docs/map.md
```

The key is the document; the metric is the number of things that are gone, each counted once.

## How to fix

- Point a glob to where the files are now, or delete it; a rule with no files left goes too.
- Say what holds now. If the document only lists files, scripts or tests, ask whether it is needed: the code lists them
  itself and does not go stale. A sentence on why the code is cut that way is worth more than the list.
- Delete the document when it tells of code that is gone.
- A plan that was carried out, or notes on a migration, tell about the past: put them in `rules.stale-doc.history`.
