import { opened, open } from './reducer';
import type { State } from './state';

// A test that takes the state for a type with no name keeps nothing alive.
const payloadOf = (state: { unreadPayload: string }) => state.unreadPayload;
declare const state: State;
if (payloadOf(open(state, opened({ unreadPayload: 'a' }), 'b')) !== 'a') throw new Error('payload');
