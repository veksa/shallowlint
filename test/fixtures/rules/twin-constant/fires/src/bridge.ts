declare function emit(name: string, payload?: unknown): void;

// Written again instead of imported: a rename of the event misses these.
export function announce(version: string): void {
  emit('app:ready', { version });
}

export function subscribeUpdates(): void {
  emit('subscribe', { channel: 'channel-updates' });
}
