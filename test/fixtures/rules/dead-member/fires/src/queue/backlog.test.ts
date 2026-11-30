import { Backlog } from './backlog';

export function checkBacklog(): boolean {
  const backlog = new Backlog();
  backlog.add('a');
  return backlog.peek() === 'a';
}
