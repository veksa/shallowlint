import type { Action } from 'fsa-lite';
import { CartAction } from './cart.action';

export function addItem(dispatch: (action: Action<unknown>) => void, item: string): void {
  dispatch(CartAction.add(item));
}
