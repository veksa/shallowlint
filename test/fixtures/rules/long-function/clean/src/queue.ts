export function createQueue(limit: number) {
  const items: string[] = [];

  function add(item: string): void {
    if (items.length < limit && item !== '') {
      items.push(item);
    }
  }

  function drop(item: string): void {
    const at = items.indexOf(item);
    if (at >= 0) {
      items.splice(at, 1);
    }
  }

  function peek(at: number): string {
    if (at < 0 || at >= items.length) {
      return '';
    }
    return items[at] ?? '';
  }

  function clear(): void {
    while (items.length > 0) {
      items.pop();
    }
  }

  function move(item: string, to: number): void {
    const at = items.indexOf(item);
    if (at < 0 || at === to) {
      return;
    }
    items.splice(at, 1);
    items.splice(to, 0, item);
  }

  function swap(one: number, other: number): void {
    const kept = items[one];
    const moved = items[other];
    if (kept === undefined || moved === undefined) {
      return;
    }
    items[one] = moved;
    items[other] = kept;
  }

  function report(): string {
    let text = '';
    for (const item of items) {
      text = text === '' ? item : `${text}, ${item}`;
    }
    return text === '' ? 'nothing' : text;
  }

  function trim(most: number): string[] {
    const gone: string[] = [];
    while (items.length > most) {
      const item = items.pop();
      if (item !== undefined && item !== '') {
        gone.push(item);
      }
    }
    return gone;
  }

  function longest(): string {
    let found = '';
    for (const item of items) {
      if (item.length > found.length || (item.length === found.length && item < found)) {
        found = item;
      }
    }
    return found;
  }

  return {add, drop, peek, clear, move, swap, report, trim, longest};
}
