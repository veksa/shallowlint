import { FIRST_CHANNEL, channels, type Channel } from './channel';

declare function listen(channel: Channel, name: string): void;

const names: Record<Channel, string> = { 'orders:new': 'New', 'orders:paid': 'Paid' };

export function listenToAll(): void {
  for (const channel of channels) listen(channel, names[channel]);
  listen(FIRST_CHANNEL, 'First');
}
