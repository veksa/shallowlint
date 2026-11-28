export class ProtocolError extends Error {
  readonly code: number;
  readonly description: string;

  constructor(code: number, description: string) {
    super(description);
    Object.setPrototypeOf(this, ProtocolError.prototype);
    this.code = code;
    this.description = description;
  }

  toJSON(): { code: number; description: string } {
    return { code: this.code, description: this.description };
  }
}
