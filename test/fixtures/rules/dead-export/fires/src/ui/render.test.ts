import { debugRender } from './render';

if (debugRender('a') !== '[a]') {
  throw new Error('debugRender');
}
