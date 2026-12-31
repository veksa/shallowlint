import {bullet} from './parts';
import {State} from './states';
import type {Row} from './types';

function Row(text: string): Row {
    return {text: bullet(text)};
}

type State = (typeof State)[number];

export {Row};
export type {State};
