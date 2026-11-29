export function greet(name: string): string {
  return `Hello, ${name}`;
}

// Nothing calls it.
export function shout(name: string): string {
  return greet(name).toUpperCase();
}
