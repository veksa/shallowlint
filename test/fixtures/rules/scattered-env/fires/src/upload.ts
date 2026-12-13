export function uploadTarget(): string {
  return (process.env.API_URL ?? 'http://localhost:9000') + '/upload';
}

export const uploadRegion = process.env.APP_REGION || 'eu';
