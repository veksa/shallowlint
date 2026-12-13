import { STORAGE_KEY } from '../storage';

// A framework reads these options from each route file: each file writes its own.
export const dynamic = 'force-static';

export const FEED_MIME = 'application/json';

declare function read(key: string): string | null;

export function loadFeed(): string | null {
  // The same module may write its own value again.
  return read(STORAGE_KEY) ?? read('feed-cache:v2');
}

export const FEED_CACHE_KEY = 'feed-cache:v2';
