import { type Kind } from './kinds';
import type * as kinds from './kinds';

export function send(kind: Kind): kinds.Kind {
  return kind;
}
