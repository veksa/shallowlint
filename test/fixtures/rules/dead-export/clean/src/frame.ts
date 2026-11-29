// Not part of the package's surface, but the surface uses it.
export const frame = (text: string, pad: import('./pad').Pad = ''): string => `[${pad}${text}${pad}]`;
