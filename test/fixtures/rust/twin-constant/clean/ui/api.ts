declare function listen(name: string, handler: () => void): void;

// The other language has the name too. It has to be written on this side once, and it is.
export function onReady(handler: () => void): void {
  listen('worker:ready', handler);
}

// A mode of a screen, not the folder the other language has: the same phrase, by chance.
export const isSignIn = (mode: string): boolean => mode === 'sign-in';
