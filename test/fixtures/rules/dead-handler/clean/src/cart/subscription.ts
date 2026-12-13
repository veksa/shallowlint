import type { Action, ActionCreator } from 'fsa-lite';

// A function of the repository that dispatches the creator it is given, later.
export function dispatchOnIdle(dispatch: (action: Action<unknown>) => void, creator: ActionCreator<void>): void {
  setTimeout(() => dispatch(creator()), 1000);
}
