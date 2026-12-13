import { actionCreatorFactory } from 'fsa-lite';

// Another namespace of the same name: sending its clear sends nothing the cart handles.
export namespace CartAction {
  const create = actionCreatorFactory('LegacyCart');

  export const clear = create('CLEAR');
}
