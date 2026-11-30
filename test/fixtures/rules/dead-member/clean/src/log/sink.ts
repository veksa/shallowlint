export interface Sink {
  write(line: string): void;
}

export function attach(sink: Sink): void {
  sink.write('up');
}
