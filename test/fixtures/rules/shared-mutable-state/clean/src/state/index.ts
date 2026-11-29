// State its own module keeps: others reach it only through functions.
let counter = 0;
const seen: string[] = [];

export function bump() {
  counter++;
  seen.push(String(counter));
}

export function count() {
  return counter;
}

// Values nothing changes once they are built: a constant, a table, a binding set where it is declared.
export const LIMIT = 3;
export const NAMES: readonly string[] = ['a', 'b'];
export let started = Date.now();

export class Registry {
  static readonly id = 1;
}
