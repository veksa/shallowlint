import { plan } from './plan';

const ready = plan([{id: 'a', kind: 'mail', tries: 0, size: 1, due: 0}], 10, 5);
console.log(ready.now, ready.later, ready.dropped, ready.notes);
