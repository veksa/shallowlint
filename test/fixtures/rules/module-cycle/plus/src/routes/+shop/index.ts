import { addLine, clearCart } from './cart';

export const lines: number[] = [];

export function open(): void {
  addLine(0);
}

export function close(): void {
  lines.length = 0;
  clearCart();
}

clearCart();
