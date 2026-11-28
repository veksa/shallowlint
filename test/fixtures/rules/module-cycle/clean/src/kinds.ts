import { send } from './socket';

export interface Kind {
  readonly name: string;
}

export const ping = send({ name: 'ping' });
