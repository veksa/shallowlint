import { money } from '@acme/kit/src/money';

export const price = (cents: number): string => `${money(cents)} €`;
