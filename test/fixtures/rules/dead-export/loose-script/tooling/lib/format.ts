export function hex(value: number): string {
  return '#' + value.toString(16).padStart(6, '0');
}

export function unusedFormat(value: number): string {
  return String(value);
}
