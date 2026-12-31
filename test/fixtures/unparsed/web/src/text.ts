export function pad(text: string, size?: number): string {
    return size ? text.padStart(size) : text;
}

export function trim(text: string, all?: boolean): string {
    return all ? '' : text.trim();
}
