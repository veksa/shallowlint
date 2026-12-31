declare function push(queue: string): void;

export function retry(): void {
  push('jobs-retry');
  push('jobs-retry');
}
