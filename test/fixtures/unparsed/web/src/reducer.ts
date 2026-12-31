import {reducerWithInitialState} from 'fsa-lite';

import {closed, opened} from './actions';

export const reducer = reducerWithInitialState(0)
    .case(closed, () => 0)
    .case(opened, () => 1);
