import { frame } from './frame';

declare const require: (specifier: string) => any;

export function render(text: string): string {
  const { lazyPad } = require('./lazy');
  return frame(require('./lazy').lazyFrame(lazyPad + text));
}
