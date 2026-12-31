import { describe } from './describe';
import { createQueue } from './queue';
import { settings } from './settings';

const queue = createQueue(3);
queue.add('a');
queue.move('a', 0);
queue.swap(0, 0);
queue.drop('b');
console.log(queue.peek(0), queue.report(), queue.longest(), queue.trim(1), describe('added'), settings(true));
queue.clear();
