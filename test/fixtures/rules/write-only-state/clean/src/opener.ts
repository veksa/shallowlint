export class OpenError extends Error {
    code: string;

    constructor(code: string) {
        super('open failed');
        this.code = code;
    }
}

export class Opener {
    private ready?: Promise<number>;
    private nextId = 1;

    open(): Promise<number> {
        return (this.ready ??= Promise.resolve(this.take()));
    }

    private take(): number {
        if (this.nextId < 0) throw new OpenError('closed');
        return this.nextId++;
    }
}
