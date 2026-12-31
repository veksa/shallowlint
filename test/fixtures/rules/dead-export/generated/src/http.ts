export const request = (path: string, token: string) => fetch(path, { headers: { token } });

export const upload = (path: string, body: string) => fetch(path, { method: 'PUT', body });

export class Client {
  token() {
    return 'token';
  }

  expire() {
    return 'expired';
  }
}
