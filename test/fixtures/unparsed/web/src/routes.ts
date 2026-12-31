import {before} from './names';
import Settings from './settings';
import {render} from './render';
import {Store} from './store';

export const unusedInHere = 1;

export function table(store: Store): string[] {
    store.reopen();
    const cells = [before(), Settings(), render(1, true)
    return cells;
}

import {after} from './names';

export const routes = {
    late: after(),
    profile: () => import('./profile').then((page) => page.default),
};

export * from './shapes';
