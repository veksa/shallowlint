export abstract class MailChannel {
  abstract readonly name: string;
  protected sent = 0;

  count(): number {
    return ++this.sent;
  }
}
