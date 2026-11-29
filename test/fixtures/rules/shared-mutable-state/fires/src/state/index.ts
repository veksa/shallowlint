// Globals the rest of the code changes and reads behind each other's backs.
export let counter = 0;
export const hooks: { onTap?: () => void } = {};
export const seen: string[] = [];
export const LIMIT = 3;

export function bump() {
  counter++;
}

export class Registry {
  static current: string | null = null;
  static readonly id = 1;
}
