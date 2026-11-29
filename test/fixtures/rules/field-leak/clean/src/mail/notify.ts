import type { MailTransport } from './transport';

export async function notify(transport: MailTransport, to: string): Promise<boolean> {
  if (!transport.configured) return false;
  return transport.send({ to, body: 'hello' });
}
