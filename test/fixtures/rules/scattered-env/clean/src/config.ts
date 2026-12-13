// One module reads the environment and hands the values on.
export const config = {
  apiUrl: process.env.API_URL ?? 'http://localhost:8080',
  region: process.env.APP_REGION || 'eu',
};
