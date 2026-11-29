import { accent } from './theme';

export function render(text: string): string {
  return `${accent}${text}`;
}

// Only the test calls it.
export function debugRender(text: string): string {
  return `[${text}]`;
}
