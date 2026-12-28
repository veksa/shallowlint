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

// A value kept behind functions of its own, `set` among them: a call to it, not a change of `level` itself.
function gauge() {
  let value = 0;
  return { set: (next: number) => void (value = next), get: () => value };
}
export const level = gauge();
