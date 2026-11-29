import { greet } from '../text/greet';
import { render } from '../ui/render';
import { AppAction } from './action';

export function start(): string {
  return render(greet(AppAction.started('cold')));
}
