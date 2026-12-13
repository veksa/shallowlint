// Each module falls back to its own idea of where the server is.
export const apiUrl = process.env.API_URL ?? 'http://localhost:8080';

export const region = process.env['APP_REGION'] || 'eu';
