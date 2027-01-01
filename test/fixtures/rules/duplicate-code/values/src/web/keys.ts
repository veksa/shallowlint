// A copy with a few values of its own: most of the table is the same.
export function commandOf(key: string): string {
  switch (key) {
    case 'a':
      return 'archive';
    case 'c':
      return 'compose';
    case 'd':
      return 'delete';
    case 'f':
      return 'forward';
    case 'j':
      return 'next';
    case 'k':
      return 'previous';
    case 'r':
      return 'reply';
    case 's':
      return 'star';
    case 'z':
      return 'undo';
    default:
      return '';
  }
}
