import { produce } from 'immer-lite';
import type { CartState } from './cart.state';

export const started = (state: CartState) =>
    produce(state, draft => {
        draft.loading = true;
    });

export const loaded = (state: CartState, items: string[], errorCode?: string) =>
    produce(state, draft => {
        draft.items = items;
        draft.loading = false;
        draft.errorCode = errorCode;
    });
