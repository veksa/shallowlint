import type {Store} from './host';
import {OpenedStore, RetypedStore} from './opened';
import {SystemClock} from './clock';

export interface Clock {
    now(): number;
}

export async function openStore(): Promise<Store> {
    return new OpenedStore();
}

export function reopen() {
    return new RetypedStore() as Store;
}

export class Scheduler {
    private readonly clock: Clock;

    constructor(clock?: Clock) {
        this.clock = clock ?? new SystemClock();
    }

    tick(): number {
        return this.clock.now();
    }
}
