import {closed} from './actions';
import {Store} from './store';
import {pad} from './text';

const heading = `The rest of this file is one string for the parser;

export interface Skin {
    paint(): string;
}

export function panel(store: Store, send: (action: unknown) => void): string {
    store.refresh();
    send(closed());
    return heading + store.hits + pad('x', 4);
}
