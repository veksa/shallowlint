export interface Line {
  price: number;
  count: number;
  discount?: number;
}

// The same shape as the mobile one, but it reads other fields: not a copy.
export function totalOf(lines: Line[], tax: number): number {
  let total = 0;
  for (const line of lines) {
    const cost = line.price * line.count;
    total += line.discount ? cost - cost * line.discount : cost;
  }
  if (total > 1000) {
    total = total - 50;
  }
  return Math.round(total * (1 + tax) * 100) / 100;
}

// Short bodies are copied freely.
export function clamp(value: number, low: number, high: number): number {
  return Math.min(Math.max(value, low), high);
}
