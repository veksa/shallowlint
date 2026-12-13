declare function listen(name: string, handler: () => void): void;

// The window's side of the events the worker sends.
export function onReady(handler: () => void): void {
  listen('worker:ready', handler);
}
