import { produce } from 'immer-lite';
import type { Palette, Row, State } from './state';

const action =
    <Payload>(type: string) =>
    (payload: Payload) => ({ type, payload });

// The type of a payload says what an action is made with: no state goes there.
export const opened = action<{ unreadPayload: string }>('opened');

export const open = (state: State, { payload }: ReturnType<typeof opened>, value: string) =>
    produce(state, draft => {
        draft.direct = value;
        draft.nested = value;
        draft.kept = value;
        draft.checked = value;
        draft.shown = value;
        draft.bounded = value;
        draft.picked = value;
        draft.spread = value;
        draft.unreadPayload = payload.unreadPayload;
        draft.unreadProps = value;
        draft.unreadOther = value;
        draft.unreadTotal = draft.total;
    });

export const note = (row: Row, text: string) =>
    produce(row, draft => {
        draft.size = text.length;
        draft.unreadNote = text;
    });

export const paint = (palette: Palette, tint: string) =>
    produce(palette, draft => {
        draft.tint = tint;
    });
