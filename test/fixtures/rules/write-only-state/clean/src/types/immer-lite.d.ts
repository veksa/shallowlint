declare module 'immer-lite' {
    export function produce<S>(state: S, recipe: (draft: S) => void): S;
}
