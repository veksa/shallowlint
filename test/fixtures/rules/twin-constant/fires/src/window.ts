import { CLOSE_EVENT, READY_EVENT } from './events';

declare function listen(name: string, handler: () => void): void;

export function watchWindow(onReady: () => void, onClose: () => void): void {
  listen(READY_EVENT, onReady);
  listen(CLOSE_EVENT, onClose);
}
