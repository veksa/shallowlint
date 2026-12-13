import type { Entry, Shelf } from './shelf';

// The memory shelf keeps entries in a map, newest last, up to a limit.
export class MemoryShelf implements Shelf {
  private readonly entries = new Map<string, Entry>();

  constructor(private readonly limit: number) {}

  readEntry(key: string): Entry | undefined {
    const entry = this.entries.get(key);
    if (entry !== undefined) {
      this.entries.delete(key);
      this.entries.set(key, entry);
    }
    return entry;
  }

  writeEntry(entry: Entry): void {
    this.entries.delete(entry.key);
    this.entries.set(entry.key, entry);
    while (this.entries.size > this.limit) {
      const oldest = this.entries.keys().next().value as string;
      this.entries.delete(oldest);
    }
  }

  listEntries(prefix: string): string[] {
    const keys: string[] = [];
    for (const key of this.entries.keys()) {
      if (key.startsWith(prefix)) {
        keys.push(key);
      }
    }
    return keys.sort();
  }

  dropEntry(key: string): boolean {
    const dropped = this.entries.delete(key);
    if (dropped && this.entries.size === 0) {
      console.debug('memory shelf: empty after dropping', key);
    }
    return dropped;
  }
}
