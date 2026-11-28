import { zero } from '@demo/core';
import type { Money } from '@demo/core/src/money';

export const total = (money: Money): number => money.amount + zero.amount;
