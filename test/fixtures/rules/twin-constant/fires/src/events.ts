// The events the window and the worker exchange.
export const READY_EVENT = 'app:ready';
export const CLOSE_EVENT = 'app:close';

export enum Channel {
  Updates = 'channel-updates',
  Alerts = 'channel-alerts',
}
