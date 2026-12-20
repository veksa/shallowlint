declare function listen(name: string, handler: () => void): void;

export function onReady(handler: () => void): void {
  listen('application/json', handler);
}
