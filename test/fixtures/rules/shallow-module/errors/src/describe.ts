import { canRetry, canWait, isFatal, isLocal, isKnown, isQuiet, isShown, isLogged, Explained, Refused, Stalled, Malformed, Empty, Overflow, Limited, Rejected, Restricted, Offline } from './failures';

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
  if (error instanceof Explained) return error.explain();
  return [canRetry(error), canWait(error), isFatal(error), isLocal(error), isKnown(error), isQuiet(error), isShown(error), isLogged(error)].join();
}
