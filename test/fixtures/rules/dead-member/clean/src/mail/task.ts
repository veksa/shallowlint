export abstract class Task {
  abstract run(): void;

  start(): void {
    this.run();
  }
}

export class PrintTask extends Task {
  run(): void {
    console.log('print');
  }
}
