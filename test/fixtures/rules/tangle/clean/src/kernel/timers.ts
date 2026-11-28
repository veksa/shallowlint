export function schedule(pending: number[], at: number, full: () => void): void {
  pending.push(at);
  if (pending.length > 9) full();
}

export function tick(pending: readonly number[], idle: () => void): void {
  if (pending.length === 0) idle();
}
