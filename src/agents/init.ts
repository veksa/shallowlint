/** `init --claude`: the gate's hooks in the project's `.claude/settings.json`, merged with what is there. */
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const HOOKS = {
  SessionStart: 'npx shallowlint hook session-start',
  Stop: 'npx shallowlint hook stop',
} as const;

interface HookEntry {
  matcher?: string;
  hooks?: { type?: string; command?: string }[];
}

/** Adds the hooks that are missing; returns the events it added, empty when both were there. */
export function initClaude(root: string): string[] {
  const file = path.join(root, '.claude', 'settings.json');
  const settings = existsSync(file) ? (JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>) : {};
  const hooks = (settings['hooks'] ?? {}) as Record<string, HookEntry[]>;
  const added: string[] = [];
  for (const [event, command] of Object.entries(HOOKS)) {
    const entries = hooks[event] ?? [];
    const present = entries.some((entry) => entry.hooks?.some((hook) => hook.command?.includes('shallowlint hook')));
    if (present) continue;
    hooks[event] = [...entries, { hooks: [{ type: 'command', command }] }];
    added.push(event);
  }
  if (added.length === 0) return added;
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, `${JSON.stringify({ ...settings, hooks }, null, 2)}\n`);
  return added;
}
