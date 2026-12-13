import type { Action } from 'fsa-lite';
import { CartAction, refresh } from './cart.action';
import { dispatchOnIdle } from './subscription';

type Dispatch = (action: Action<unknown>) => void;

export function addItem(dispatch: Dispatch, item: string): void {
  dispatch(CartAction.add(item));
  dispatch(refresh());
}

// Handed to a function of the repository: it sends clear.
export function clearLater(dispatch: Dispatch): void {
  dispatchOnIdle(dispatch, CartAction.clear);
}

// Handed on in an object: the menu dispatches them.
export const menuActions = { restore: CartAction.restore, checkout: CartAction.checkout };
