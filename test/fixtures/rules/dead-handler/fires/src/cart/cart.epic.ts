import { type Action, isTypeOf } from 'fsa-lite';
import { CartAction } from './cart.action';

export const isRestore = isTypeOf(CartAction.restore);

export function onCheckout(action: Action<unknown>): boolean {
  return CartAction.checkout.match(action);
}
