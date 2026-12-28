import { Refused, Stalled, Malformed, Empty, Overflow, Limited, Rejected, Restricted, Offline } from './failures';

export function describe(error: unknown): string {
  if (error instanceof Refused) return 'refused';
  if (error instanceof Stalled) return 'stalled';
  if (error instanceof Malformed) return 'malformed';
  if (error instanceof Empty) return 'empty';
  if (error instanceof Overflow) return 'overflow';
  if (error instanceof Limited) return 'limited';
  if (error instanceof Rejected) return 'rejected';
  if (error instanceof Restricted) return 'restricted';
  if (error instanceof Offline) return 'offline';
  return 'unknown';
}
