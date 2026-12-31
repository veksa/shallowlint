export function marksOf(language: string): [string, string] {
  return language === 'en' ? ['“', '”'] : ['«', '»'];
}
