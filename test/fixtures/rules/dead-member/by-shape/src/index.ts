import {openStore, reopen, Scheduler} from './open';
import {FileStore, MemoryStore, ProxyStore, SharedStore} from './stores';
import {audit, AuditPlugin, limits, metrics, trace} from './plugins';
import {BoundQueue, ListedQueue} from './queues';
import {assemble, describe, provide, register, registerAll, serve} from './host';

// Each class goes where the interface is expected by another route; none of them names it.
const store = new MemoryStore();
serve({store});
serve({store: process.argv.length > 2 ? new FileStore() : new ProxyStore()});
register(new AuditPlugin());

const plugins = [audit];
registerAll(plugins);
registerAll([...limits]);
registerAll(metrics.values());

const create = () => new SharedStore();
provide(create);

void openStore().then((opened) => opened.load('a'));
reopen().load('b');
new Scheduler().tick();

// What asks for 'queue' gets a BoundQueue and does not say so; a ListedQueue is asked for by its own name.
assemble([ListedQueue, {provide: 'queue', useClass: BoundQueue}]);

// Code that takes an unknown value calls nothing of it.
describe(trace);
