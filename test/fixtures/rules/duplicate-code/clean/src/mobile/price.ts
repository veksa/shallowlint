export interface Row {
  cost: number;
  amount: number;
  rebate?: number;
}

export function cartTotal(rows: Row[], rate: number): number {
  let sum = 0;
  for (const row of rows) {
    const value = row.cost * row.amount;
    sum += row.rebate ? value - value * row.rebate : value;
  }
  if (sum > 250) {
    sum = sum - 10;
  }
  return Math.round(sum * (1 + rate) * 100) / 100;
}

export function clamp(value: number, low: number, high: number): number {
  return Math.min(Math.max(value, low), high);
}
