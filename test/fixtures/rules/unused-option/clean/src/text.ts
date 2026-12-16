// One call passes the limit.
export function shorten(text: string, limit = 80): string {
    return text.slice(0, limit);
}

// Handed on as a value: whoever calls it may pass the second one.
export const upper = (text: string, locale?: string): string => text.toLocaleUpperCase(locale);

// Called with a spread: what it passes is not known.
export function join(first: string, second = '', third = ''): string {
    return first + second + third;
}

// Only a test passes the clock.
export function stamp(text: string, now = Date.now()): string {
    return `${now} ${text}`;
}
