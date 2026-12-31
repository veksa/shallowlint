import {Page} from './page';
import {Row, type State} from './row';

const row: Row = Row('first');
const state: State = 'open';

export const app = [<Page />, row, state];
