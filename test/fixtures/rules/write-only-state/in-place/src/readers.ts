// What a value is taken for: types written in place — a parameter’s, inside another type, in a function.
export const direct = (state: { direct: string; total: number }) => `${state.direct}: ${state.total}`;

interface Segments {
    main: { nested: string };
}
export const nested = (segments: Segments) => segments.main.nested;

export const kept = (state: Readonly<{ kept: string }> | null) => state?.kept ?? '';

export class Guard {
    check(state: { checked: string }) {
        return state.checked;
    }
}

export class Label {
    readonly text: string;
    constructor(state: { shown: string }) {
        this.text = state.shown;
    }
}

export const bounded = <T extends { bounded: string }>(state: T) => state.bounded;

export const sizes = (rows: readonly { size: number }[]) => rows.map(row => row.size);

// Only literals are given to it.
export const totals = (rows: { unreadTotal: number }[]) => rows.map(row => row.unreadTotal);
