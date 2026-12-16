import { Meter } from './meter';

const meter = new Meter();
meter.add(2);
if (meter.peak !== 2) throw new Error('peak');
