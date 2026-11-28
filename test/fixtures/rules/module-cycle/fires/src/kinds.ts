import { send } from './socket';

export const KINDS = ['ping', 'pong'];
export const ping = send('ping');
