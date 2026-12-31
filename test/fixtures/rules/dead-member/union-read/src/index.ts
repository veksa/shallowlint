import * as native from './native';
import * as web from './web';
import {ExportJob, ImportJob} from './jobs';
import {LengthRule, PatternRule} from './checks';
import {FileStorage, MemoryStorage} from './storage';

const first = process.argv.length > 2;

// A member read through a union is one of each type in it; a narrowed one, only of the type it is narrowed to.
const storage = first ? new FileStorage() : new MemoryStorage();
storage.load('a');
const {size} = storage;
console.log(size);
if (storage instanceof FileStorage) storage.sync();

// The first call passes the optional parameter of both.
const job = first ? new ImportJob() : new ExportJob();
job.run(5);
new ImportJob().run();
new ExportJob().run();

// Two modules with the same exports, and two classes with the same members, are one type where they meet.
const api = first ? web : native;
api.open();
for (const Rule of [LengthRule, PatternRule]) new Rule().check('text');
