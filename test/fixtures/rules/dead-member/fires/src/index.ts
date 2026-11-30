import { Store } from './cache/store';
import { Backlog } from './queue/backlog';

const store = new Store();
store.write('a', 1);
console.log(store.read('a'));

new Backlog().add('x');
