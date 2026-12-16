import { stamp } from './text';

if (stamp('a', 1) !== '1 a') throw new Error('stamp');
