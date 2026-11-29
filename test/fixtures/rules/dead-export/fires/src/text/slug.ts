// Only the seed script uses it: a script is an entry point, so it is alive.
export const slug = (text: string): string => text.toLowerCase().replace(/\s+/g, '-');
