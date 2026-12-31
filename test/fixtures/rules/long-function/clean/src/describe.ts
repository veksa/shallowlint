export function describe(kind: string): string {
  switch (kind) {
    case 'added':
      return 'The job was added.';
    case 'removed':
      return 'The job was removed.';
    case 'moved':
      return 'The job was moved.';
    case 'swapped':
      return 'The job was swapped.';
    case 'cleared':
      return 'The job was cleared.';
    case 'failed':
      return 'The job was failed.';
    case 'stopped':
      return 'The job was stopped.';
    case 'started':
      return 'The job was started.';
    case 'paused':
      return 'The job was paused.';
    case 'resumed':
      return 'The job was resumed.';
    case 'lost':
      return 'The job was lost.';
    case 'found':
      return 'The job was found.';
    case 'sent':
      return 'The job was sent.';
    case 'read':
      return 'The job was read.';
    case 'written':
      return 'The job was written.';
    case 'copied':
      return 'The job was copied.';
    case 'merged':
      return 'The job was merged.';
    case 'split':
      return 'The job was split.';
    case 'sorted':
      return 'The job was sorted.';
    case 'checked':
      return 'The job was checked.';
    case 'signed':
      return 'The job was signed.';
    case 'opened':
      return 'The job was opened.';
    case 'closed':
      return 'The job was closed.';
    case 'locked':
      return 'The job was locked.';
    case 'freed':
      return 'The job was freed.';
    case 'named':
      return 'The job was named.';
    case 'counted':
      return 'The job was counted.';
    case 'measured':
      return 'The job was measured.';
    case 'weighed':
      return 'The job was weighed.';
    case 'packed':
      return 'The job was packed.';
    default:
      return 'Something happened to the job.';
  }
}
