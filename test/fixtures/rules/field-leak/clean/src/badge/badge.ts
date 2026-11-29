export class Badge {
  private hits = 0;

  constructor(readonly label: string) {}

  bump(): number {
    return ++this.hits;
  }
}
