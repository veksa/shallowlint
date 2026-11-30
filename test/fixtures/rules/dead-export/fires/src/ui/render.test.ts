import { debugRender, resetRendersForTest } from './render';

if (debugRender('a') !== '[a]') {
  throw new Error('debugRender');
}

resetRendersForTest();
