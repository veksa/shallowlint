interface IOpenOptions {
  flag?: string;
  mode?: number;
}

export function open(path: string, { flag = 'r', mode = 0o644 }: IOpenOptions = {}): string {
  return `${path} ${flag} ${mode}`;
}

export class Pool {
  constructor(private readonly options: { size: number; idle?: number }) {}

  toString(): string {
    return `${this.options.size} ${this.options.idle ?? 10}`;
  }
}

// Its options come from elsewhere: which of them they hold is not written at the call.
export const connect = (options: { host: string; port?: number; secure?: boolean }): string =>
  `${options.secure ? 'https' : 'http'}://${options.host}:${options.port ?? 80}`;

// The type is also what another function gives back, and `high` is read there.
export interface ILimits {
  low: number;
  high?: number;
}

export const setLimits = (limits: ILimits): number => limits.low + (limits.high ?? 0);

export const readLimits = (): ILimits => ({ low: 1, high: 2 });
