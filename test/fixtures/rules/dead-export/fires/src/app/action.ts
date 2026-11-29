import type { Reason } from './reason';

export namespace AppAction {
  const prefix = 'app/';

  export const started = (reason: Reason): string => prefix + reason;
}
