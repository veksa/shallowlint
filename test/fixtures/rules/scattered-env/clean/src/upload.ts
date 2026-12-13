import { config } from './config';

export const uploadTarget = config.apiUrl + '/upload';

// Modes and the operating system's variables are read where they are needed.
export const debug = process.env.NODE_ENV !== 'production';
export const home = process.env.HOME;
