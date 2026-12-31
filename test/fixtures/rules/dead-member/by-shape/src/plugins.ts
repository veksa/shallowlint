export class AuditPlugin {
    setup(): void {
        console.log('audit');
    }

    stop(): void {}
}

class LimitsPlugin {
    setup(): void {
        console.log('limits');
    }

    stop(): void {}
}

class MetricsPlugin {
    setup(): void {
        console.log('metrics');
    }

    stop(): void {}
}

class TracePlugin {
    setup(): void {
        console.log('trace');
    }
}

export const audit = new AuditPlugin();
export const limits = new Set([new LimitsPlugin()]);
export const metrics = new Map([['app', new MetricsPlugin()]]);
export const trace = new TracePlugin();
