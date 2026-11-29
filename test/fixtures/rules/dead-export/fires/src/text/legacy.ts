// The old greeting: its two exports only call each other, and nothing alive reaches either.
export function oldGreet(name: string): string {
  return oldShout(name);
}

export function oldShout(name: string): string {
  return `HI ${name}`;
}
