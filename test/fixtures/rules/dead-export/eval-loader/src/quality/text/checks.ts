export function hasWord(text: string, word: string): boolean {
  return text.includes(word);
}

export function unusedCheck(text: string): boolean {
  return text.length > 0;
}
