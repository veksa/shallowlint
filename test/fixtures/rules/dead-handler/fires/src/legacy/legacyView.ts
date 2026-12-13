import type { Action } from 'fsa-lite';
import { CartAction } from './cart.action';

export function reset(dispatch: (action: Action<unknown>) => void): void {
  dispatch(CartAction.clear());
}
