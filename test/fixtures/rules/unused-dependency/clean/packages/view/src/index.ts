import { theme } from '@acme/theme';

export const view = (text: string): string => `<p style="color: ${theme.text}">${text}</p>`;
