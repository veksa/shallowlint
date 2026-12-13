import { reducerWithInitialState } from 'fsa-lite';
import { CartAction } from './cart.action';

export const cartReducer = reducerWithInitialState<string[]>([])
  .case(CartAction.add, (items, item) => [...items, item])
  // Nothing dispatches clear: this handler never runs.
  .case(CartAction.clear, () => []);
