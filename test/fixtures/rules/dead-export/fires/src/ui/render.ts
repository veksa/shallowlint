import { accent } from './theme';

let renders = 0;

export function render(text: string): string {
  renders += 1;
  return `${accent}${text}`;
}

// Only the test calls it.
export function debugRender(text: string): string {
  return `[${text}]`;
}

// A door into the module's state that only the test opens.
export function resetRendersForTest(): void {
  renders = 0;
}
