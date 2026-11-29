export abstract class MailChannel {
  abstract name: string;
  protected sent = 0;

  count(): number {
    return ++this.sent;
  }
}
