import { bottom } from './border';
import { lower } from './cases';
import { columns } from './widths';

export { left, right, top } from './border';

export function title(text: string): string {
  return `${lower(text)}\n${bottom.repeat(columns)}`;
}
