export interface Sender {
  send(to: string): void;
}

export class SmtpSender implements Sender {
  send(to: string): void {
    console.log(`smtp ${to}`);
  }
}
