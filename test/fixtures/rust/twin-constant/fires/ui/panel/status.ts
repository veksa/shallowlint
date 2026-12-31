declare function listen(name: string, handler: () => void): void;

// The name is Rust's, and this side writes it a second time: it has no constant of its own.
export function showReady(light: { on(): void }): void {
  listen('worker:ready', () => light.on());
}
