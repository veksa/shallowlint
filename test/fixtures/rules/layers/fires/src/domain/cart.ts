import { load } from '../data/store';
import { theme } from '../ui/screen';

// The domain reaches up into the screen for a colour.
export function total() {
  return load().length + theme.accent.length;
}
