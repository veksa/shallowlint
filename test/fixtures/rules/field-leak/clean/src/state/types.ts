export interface State {
  count: number;
}

export interface Handle {
  offset?: number;
  leave(): void;
}
