import { greet } from '../text/greet';
import { render } from '../ui/render';

export function start(): string {
  return render(greet('demo'));
}
