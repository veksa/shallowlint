import { frame } from './frame';

declare const require: (specifier: string) => any;

export function render(text: string): string {
  const { lazyPad } = require('./lazy');
  // A name bound to the module: what is read off it is used too.
  const lazy = require('./lazy');
  return frame(require('./lazy').lazyFrame(lazyPad + lazy.lazyTrim(text)));
}
