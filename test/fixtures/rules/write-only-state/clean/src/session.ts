import { produce } from 'immer-lite';

export interface SessionState {
    name: string;
    // Read by its name, as a string.
    theme: string;
    // Read through another type of the same shape.
    online: boolean;
    visits: number;
}

export interface Presence {
    online: boolean;
}

export const opened = (state: SessionState, name: string) =>
    produce(state, draft => {
        draft.name = name;
        draft.theme = 'dark';
        draft.online = true;
        draft.visits += 1;
    });

export const keptKeys = ['theme'];

export const label = (presence: Presence) => (presence.online ? 'on' : 'off');

export const summary = ({ name, visits }: SessionState) => `${name}: ${visits}`;
