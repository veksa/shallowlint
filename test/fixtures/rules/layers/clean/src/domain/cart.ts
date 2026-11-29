import { load } from '../data/store';
import type { Theme } from '../ui/screen';

// A use only as a type, which the config lets through.
export function total(theme?: Theme) {
  return load().length + (theme?.accent.length ?? 0);
}
