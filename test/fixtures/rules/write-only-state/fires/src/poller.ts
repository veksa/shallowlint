export class Poller {
    private runs = 0;
    private lastRun = 0;

    tick(now: number): number {
        this.lastRun = now;
        this.runs += 1;
        return now;
    }
}
