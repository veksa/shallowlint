export interface Line {
  price: number;
  count: number;
  discount?: number;
}

// Copied into the mobile app with other names: the same body.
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
