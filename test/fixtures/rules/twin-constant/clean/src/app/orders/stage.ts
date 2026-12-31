// A union type lists the values: the compiler checks every place that is typed by it.
export type Stage = 'draft:open' | 'draft:sent';

export function isOpen(stage: Stage): boolean {
  return stage === 'draft:open';
}

// A label with a hyphen of its own is a word of a text.
export const title = (stage: Stage): string => (isOpen(stage) ? 'Sign-in' : 'Sent');
