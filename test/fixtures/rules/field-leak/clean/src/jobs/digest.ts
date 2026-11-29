import type { MailTransport } from '../mail/transport';

export function canSendDigest(transport: MailTransport): boolean {
  return transport.configured;
}
