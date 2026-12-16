export function shorten(text: string, limit = 80, ending = '…'): string {
    return text.length > limit ? text.slice(0, limit) + ending : text;
}

export const pad = (text: string, width: number, fill?: string): string => text.padEnd(width, fill ?? ' ');
