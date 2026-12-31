export function render(count: number, twice?: boolean): string {
    return String(twice ? count * 2 : count);
}
