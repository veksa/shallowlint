import {pad, trim} from './text';
import {panel} from './panel';
import {reducer} from './reducer';
import {routes} from './routes';
import {Store} from './store';

console.log(routes, new Store().open(), panel, reducer, pad('a'), trim('b'));
