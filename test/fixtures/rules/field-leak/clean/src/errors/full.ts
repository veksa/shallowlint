export class QueueFull extends Error {
  constructor(
    readonly size: number,
    readonly retryAfter?: number,
  ) {
    super(`The queue holds ${size} jobs.`);
    this.name = 'QueueFull';
  }
}
