import { money } from '@acme/kit/src/money';

import { totalOf } from './total';

test('a total', () => {
  expect(money(totalOf([{ price: 2, count: 2 }], 0))).toBe('0.04');
});
