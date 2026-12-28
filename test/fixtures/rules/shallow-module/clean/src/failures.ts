// Error classes are a vocabulary: telling them apart is knowing data, as with an enum.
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
