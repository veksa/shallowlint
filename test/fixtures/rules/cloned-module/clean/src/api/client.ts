import * as store from './store';

// Each operation is passed on to the store, timed: the same names, not the same bodies.
export function loadOrders(customer: string, limit = 20): store.Order[] {
  const started = Date.now();
  console.debug('client: load orders of', customer, 'limit', limit);
  const result = store.loadOrders(customer, limit);
  console.debug('client: took', Date.now() - started, 'ms');
  return result;
}

export function saveOrder(order: store.Order): store.Order {
  const started = Date.now();
  console.debug('client: save order', order.id, 'for', order.customer);
  const result = store.saveOrder(order);
  console.debug('client: took', Date.now() - started, 'ms');
  return result;
}

export function cancelOrder(id: string, reason = 'asked by the customer'): boolean {
  const started = Date.now();
  console.debug('client: cancel order', id, 'because', reason);
  const result = store.cancelOrder(id, reason);
  console.debug('client: took', Date.now() - started, 'ms');
  return result;
}

export function refundOrder(id: string, amount: number): number {
  const started = Date.now();
  console.debug('client: refund order', id, 'amount', amount);
  const result = store.refundOrder(id, amount);
  console.debug('client: took', Date.now() - started, 'ms');
  return result;
}
