import type {Line} from '../web/price';

export function cartTotal(rows: Line[], rate: number): number {
  let sum = 0;
  for (const row of rows) {
    const value = row.price * row.count;
    sum += row.discount ? value - value * row.discount : value;
  }
  if (sum > 250) {
    sum = sum - 10;
  }
  return Math.round(sum * (1 + rate) * 100) / 100;
}
