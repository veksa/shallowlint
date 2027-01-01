export function actionOf(gesture: string): string {
  switch (gesture) {
    case 'a':
      return 'archive';
    case 'c':
      return 'compose';
    case 'd':
      return 'delete';
    case 'f':
      return 'forward';
    case 'up':
      return 'next';
    case 'down':
      return 'previous';
    case 'r':
      return 'reply';
    case 'hold':
      return 'star';
    case 'shake':
      return 'undo';
    default:
      return 'none';
  }
}
