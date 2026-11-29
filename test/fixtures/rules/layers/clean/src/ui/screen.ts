import { total } from '../domain/cart';

export interface Theme {
  accent: string;
}

export function render() {
  return `${total()}`;
}
