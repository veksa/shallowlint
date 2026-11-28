import type { Handle } from '../state/types';

export function open(at: number): Handle {
  const handle: Handle = { leave: () => undefined };
  handle.offset = at;
  return handle;
}
