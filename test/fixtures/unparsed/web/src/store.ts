export class Store {
    public hits = 0;

    public misses = 0;

    private last = 0;

    public open(): number {
        this.hits = 1;
        this.misses = 1;

        return this.last;
    }

    public reopen(): void {
        this.last = 1;
    }

    public refresh(): void {
        this.last = 2;
    }

    public forget(): void {
        this.last = 3;
    }
}
