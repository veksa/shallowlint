export function reportRegion(): string {
  return process.env.APP_REGION === 'us' ? 'us-east' : 'eu-west';
}
