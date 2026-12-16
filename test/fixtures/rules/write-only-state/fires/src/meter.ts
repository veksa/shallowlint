export class Meter {
    peak = 0;
    private total = 0;

    add(value: number): number {
        this.peak = Math.max(value, 1);
        this.total += value;
        return this.total * 2;
    }
}
