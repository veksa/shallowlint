export const report = (text: string) => import('./log').then((log) => log.write(text));
