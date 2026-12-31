import * as asked from './asked';
import * as handed from './handed';
import * as listed from './listed';
import * as literal from './literal';
import * as narrowed from './narrowed';
import * as props from './props';
import * as spread from './spread';
import * as typed from './typed';
import * as whole from './whole';
import {connect, Panel, register, type Plugin} from './host';
import {tools} from './tools';

const name: string = process.argv[2] ?? '';
const which = name as 'start' | 'stop';

// A key of a known type names the exports it may read, the expected type of a place those it reads.
literal['open']();
narrowed[which]();
if ('ready' in asked) console.log('ready');
register(handed);
const plugin: Plugin = {...typed};
plugin.setup();

// Nothing says which of these are read: all may be.
for (const key in listed) console.log(key);
for (const tool of Object.values(tools)) tool();
connect({whole});

export const all = {...spread};
export const panel = <Panel {...props} />;
