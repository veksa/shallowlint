export class RunQueue {
  items: number[] = [];
  #size = 0;
  private limit = 10;

  push(item: number): void {
    if (this.#size >= this.limit) return;
    this.items.push(item);
    this.#size++;
  }
}
