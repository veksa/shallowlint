export class Queue {
    private items: string[] = [];

    add(item: string, first = false): number {
        this.items = first ? [item, ...this.items] : [...this.items, item];
        return this.items.length;
    }
}
