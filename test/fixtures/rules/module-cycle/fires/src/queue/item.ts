export interface Item {
  readonly id: number;
}

export function makeItem(id: number): Item {
  return { id };
}
