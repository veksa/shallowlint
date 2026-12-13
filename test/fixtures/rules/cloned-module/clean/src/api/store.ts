export interface Order {
  id: string;
  customer: string;
  total: number;
  state: 'open' | 'paid' | 'cancelled' | 'refunded';
}

const orders = new Map<string, Order>();

export function loadOrders(customer: string, limit: number): Order[] {
  const found: Order[] = [];
  for (const order of orders.values()) {
    if (order.customer === customer && found.length < limit) {
      found.push(order);
    }
  }
  found.sort((a, b) => b.total - a.total);
  return found;
}

export function saveOrder(order: Order): Order {
  const known = orders.get(order.id);
  if (known !== undefined && known.state !== 'open') {
    throw new Error(`order ${order.id} is ${known.state} and cannot change`);
  }
  orders.set(order.id, { ...order });
  return order;
}

export function cancelOrder(id: string, reason: string): boolean {
  const order = orders.get(id);
  if (order === undefined || order.state !== 'open') {
    return false;
  }
  orders.set(id, { ...order, state: 'cancelled' });
  console.info('cancelled', id, reason.trim().slice(0, 200));
  return true;
}

export function refundOrder(id: string, amount: number): number {
  const order = orders.get(id);
  if (order === undefined || order.state !== 'paid') {
    return 0;
  }
  const refunded = Math.min(order.total, Math.max(0, amount));
  orders.set(id, { ...order, total: order.total - refunded, state: refunded === order.total ? 'refunded' : 'paid' });
  return refunded;
}
