import { reducerWithInitialState } from 'fsa-lite';
import { CartAction, refresh } from './cart.action';

export const cartReducer = reducerWithInitialState<string[]>([])
  .case(CartAction.add, (items, item) => [...items, item])
  .case(CartAction.clear, () => [])
  .case(refresh, (items) => [...items]);
