import type { MailChannel } from './channel';

export function label(channel: MailChannel): string {
  return `via ${channel.name}`;
}
