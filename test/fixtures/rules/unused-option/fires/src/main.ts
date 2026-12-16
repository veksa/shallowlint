import { Queue } from './queue';
import { pad, shorten } from './text';

const queue = new Queue();
console.log(shorten('a long text'), shorten('another'), pad('a', 4), queue.add('tea'));
