// Loaded lazily with `require`: the names read off it are uses.
export const lazyFrame = (text: string): string => `<${text}>`;
export const lazyPad = ' ';
export const lazyTrim = (text: string): string => text.trim();
