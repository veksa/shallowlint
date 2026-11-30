export function greet(name: string): string {
  return `Hello, ${name}`;
}

// Nothing calls it.
export function shout(name: string): string {
  return greet(name).toUpperCase();
}

// A value and a type of one name, both unused: one finding.
export const Tone = { loud: 'loud' } as const;
export type Tone = (typeof Tone)[keyof typeof Tone];

// A value and an interface of one name that do not use each other: still one finding, one key.
export const Cfg = 1;
export interface Cfg {
  size: number;
}
