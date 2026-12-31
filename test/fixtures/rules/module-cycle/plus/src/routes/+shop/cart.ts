import { close, lines, open } from './index';

export function addLine(price: number): void {
  lines.push(price);
  if (lines.length > 9) close();
}

export function clearCart(): void {
  if (lines.length === 0) open();
}

export const room = 10 - lines.length;
