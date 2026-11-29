import { total } from '../domain/cart';

export const theme = { accent: 'blue' };

export function render() {
  return `${total()}`;
}
