declare module 'immer-lite' {
    export function produce<S>(state: S, recipe: (draft: S) => void): S;
}

declare module 'view' {
    export type Component<Props> = (props: Props) => JSX.Element;
    export function useSelector<State = unknown, Value = unknown>(selector: (state: State) => Value): Value;
}

declare namespace JSX {
    interface Element {}
    interface IntrinsicElements {
        text: { children?: unknown };
    }
    interface ElementChildrenAttribute {
        children: {};
    }
}
