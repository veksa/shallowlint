export function casesOf(language: string) {
  return {
    upper: (text: string) => text.toLocaleUpperCase(language),
    lower: (text: string) => text.toLocaleLowerCase(language),
  };
}
