export interface Sale {
  day: number;
  amount: number;
  region: string;
}

// Three helpers alike in the monthly report: too few to call the modules copies.
export function totalsByRegion(sales: Sale[]): Map<string, number> {
  const totals = new Map<string, number>();
  for (const sale of sales) {
    totals.set(sale.region, (totals.get(sale.region) ?? 0) + sale.amount);
  }
  return totals;
}

export function bestRegion(sales: Sale[]): string | undefined {
  let best: string | undefined;
  let top = -1;
  for (const [region, total] of totalsByRegion(sales)) {
    if (total > top) {
      best = region;
      top = total;
    }
  }
  return best;
}

export function formatAmount(amount: number): string {
  const rounded = Math.round(amount * 100) / 100;
  return rounded.toLocaleString('en', { minimumFractionDigits: 2 }) + ' per week';
}

export function weekOf(day: number): number {
  return Math.floor(day / 7) + 1;
}
