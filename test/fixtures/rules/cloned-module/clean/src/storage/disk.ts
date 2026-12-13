import type { Entry, Shelf } from './shelf';

declare function readFileText(path: string): string;
declare function writeFileText(path: string, text: string): void;
declare function listFolder(path: string): string[];
declare function deletePath(path: string): void;

// The disk shelf keeps one JSON file per entry.
export class DiskShelf implements Shelf {
  constructor(private readonly folder: string) {}

  readEntry(key: string): Entry | undefined {
    try {
      const parsed = JSON.parse(readFileText(`${this.folder}/${encodeURIComponent(key)}.json`)) as Entry;
      return parsed.key === key ? parsed : undefined;
    } catch {
      return undefined;
    }
  }

  writeEntry(entry: Entry): void {
    const text = JSON.stringify({ ...entry, savedAt: Date.now() }, null, 2);
    writeFileText(`${this.folder}/${encodeURIComponent(entry.key)}.json`, text);
  }

  listEntries(prefix: string): string[] {
    return listFolder(this.folder)
      .filter((name) => name.endsWith('.json'))
      .map((name) => decodeURIComponent(name.slice(0, -'.json'.length)))
      .filter((key) => key.startsWith(prefix))
      .sort();
  }

  dropEntry(key: string): boolean {
    const known = this.readEntry(key) !== undefined;
    if (known) {
      deletePath(`${this.folder}/${encodeURIComponent(key)}.json`);
    }
    return known;
  }
}
