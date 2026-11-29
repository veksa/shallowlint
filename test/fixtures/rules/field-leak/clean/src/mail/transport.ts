export interface Letter {
  to: string;
  body: string;
}

export abstract class MailTransport {
  abstract readonly configured: boolean;
  abstract send(letter: Letter): Promise<boolean>;
}
