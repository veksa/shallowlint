export interface Line {
  price: number;
  count: number;
  discount?: number;
}

export function updateTotal(lines: Line[], tax: number): number {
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
