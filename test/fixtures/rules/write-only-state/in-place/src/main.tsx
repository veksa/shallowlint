import { note, open, opened, paint } from './reducer';
import { Screen } from './screen';
import type { State } from './state';

declare const state: State;

const next = open(state, opened({ unreadPayload: 'a' }), 'b');
console.log(note({ id: '1', size: 1, unreadNote: '' }, 'c'), paint({}, 'd'), <Screen state={next} upload={{}} />);
