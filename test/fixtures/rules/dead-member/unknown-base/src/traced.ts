import { WireClient } from 'wire-client';

// The package is not installed: it may call send and close, and cannot call a private member.
export class Traced extends WireClient {
  protected send(line: string): void {
    console.log(line);
  }

  close(): void {
    console.log('closed');
  }

  private retry(): void {
    console.log('again');
  }

  #count(): number {
    return 1;
  }
}
