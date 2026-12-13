export interface Entry {
  key: string;
  value: string;
}

export interface Shelf {
  readEntry(key: string): Entry | undefined;
  writeEntry(entry: Entry): void;
  listEntries(prefix: string): string[];
  dropEntry(key: string): boolean;
}
