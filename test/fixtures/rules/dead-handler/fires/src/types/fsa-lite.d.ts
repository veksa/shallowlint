// A message library outside the repository: its action creators can be called and carry a type and a match.
declare module 'fsa-lite' {
  export interface Action<P> {
    type: string;
    payload: P;
  }
  export interface ActionCreator<P> {
    (payload: P): Action<P>;
    type: string;
    match(action: Action<unknown>): action is Action<P>;
  }
  export function actionCreatorFactory(prefix: string): <P = void>(type: string) => ActionCreator<P>;
  export function isTypeOf(...creators: ActionCreator<any>[]): (action: Action<unknown>) => boolean;
  export function reducerWithInitialState<S>(state: S): Reducer<S>;
  export interface Reducer<S> {
    case<P>(creator: ActionCreator<P>, handler: (state: S, payload: P) => S): Reducer<S>;
  }
}
