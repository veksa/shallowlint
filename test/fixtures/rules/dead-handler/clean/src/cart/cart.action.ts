import { actionCreatorFactory } from 'fsa-lite';

export namespace CartAction {
  const create = actionCreatorFactory('Cart');

  export const add = create<string>('ADD');
  export const clear = create('CLEAR');
  export const restore = create('RESTORE');
  export const checkout = create('CHECKOUT');
}

const createTop = actionCreatorFactory('Top');

export const refresh = createTop('REFRESH');
