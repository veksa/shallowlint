import { Opener } from './opener';
import { bodyOf } from './request';
import { keptKeys, label, opened, summary } from './session';

const state = opened({ name: '', theme: 'light', online: false, visits: 0 }, 'guest');
console.log(summary(state), label(state), keptKeys, bodyOf('note'), new Opener().open());
