export class ConsoleSink {
  write(line: string): void {
    console.log(line);
  }
}

export class Point {
  constructor(readonly x: number, readonly y: number) {}

  toJSON(): string {
    return `${this.x},${this.y}`;
  }
}

export class LineBuffer {
  readonly #lines: string[] = [];

  flush(): string[] {
    return this.#lines.splice(0);
  }
}
