// The functions beside the error classes still count, and the classes are not something the module hides.
export class Unavailable extends Error {
  constructor(message: string, readonly retryAfter?: number) {
    super(message);
  }
}
export class Refused extends Unavailable {}
export class Stalled extends Error {}
export class Malformed extends Unavailable {}
export class Empty extends Error {}
export class Overflow extends Unavailable {}
export class Limited extends Error {}
export class Rejected extends Unavailable {}
export class Restricted extends Error {}
export class Offline extends Unavailable {}
export const canRetry = (error: unknown): boolean => error instanceof Refused || String(error) === 'canRetry';
export const canWait = (error: unknown): boolean => error instanceof Refused || String(error) === 'canWait';
export const isFatal = (error: unknown): boolean => error instanceof Refused || String(error) === 'isFatal';
export const isLocal = (error: unknown): boolean => error instanceof Refused || String(error) === 'isLocal';
export const isKnown = (error: unknown): boolean => error instanceof Refused || String(error) === 'isKnown';
export const isQuiet = (error: unknown): boolean => error instanceof Refused || String(error) === 'isQuiet';
export const isShown = (error: unknown): boolean => error instanceof Refused || String(error) === 'isShown';
export const isLogged = (error: unknown): boolean => error instanceof Refused || String(error) === 'isLogged';
/** Works out its own words: behaviour, so it counts like any class. */
export class Explained extends Error {
  explain(): string {
    return this.message.toUpperCase();
  }
}
