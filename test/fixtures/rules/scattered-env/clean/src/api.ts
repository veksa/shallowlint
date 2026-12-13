import { config } from './config';

export const apiBase = config.apiUrl;
export const inProduction = process.env.NODE_ENV === 'production';
