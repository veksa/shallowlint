import { Cache, Labels, Queue } from 'cachelib';

// A class of a package has operations of its own, whatever their names: these values never change here.
export const queue = new Queue();
export const cache = new Cache<string, number>();

// The language's collections are changed by these methods, a package's class built on one of them too.
export const sizes = new Map<string, number>();
export const seen: Set<string> = new Set();
export const labels = new Labels();
// So is what a package declares for every program: a platform's own class.
export const headers = new Headers();
export const either: Cache<string, number> | Map<string, number> = Math.random() > 1 ? cache : new Map();

// The repository's own class: its operation, not a change of `clock`.
class Clock {
  private now = 0;
  set(now: number) {
    this.now = now;
  }
  get() {
    return this.now;
  }
}
export const clock = new Clock();
