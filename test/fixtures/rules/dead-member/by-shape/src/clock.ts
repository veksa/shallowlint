export class SystemClock {
    now(): number {
        return Date.now();
    }

    reset(): void {}
}
