import { Shape } from '.';

const injectable = (): ClassDecorator => () => undefined;

@injectable()
export class Store {
  constructor(readonly shape: Shape) {}
}
