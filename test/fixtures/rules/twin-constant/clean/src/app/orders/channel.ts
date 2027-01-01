// The list a union type is made of is the home of its values, as a union written out is.
export const channels = ['orders:new', 'orders:paid'] as const;
export type Channel = (typeof channels)[number];

export const FIRST_CHANNEL: Channel = 'orders:new';
