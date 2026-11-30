import type { MailChannel } from '../mail/channel';

export function digestChannel(channel: MailChannel): string {
  channel.count();
  return channel.name;
}
