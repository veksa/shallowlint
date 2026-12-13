import { config } from './config';

export const reportRegion = config.region === 'us' ? 'us-east' : 'eu-west';
export const verbose = process.env.NODE_ENV === 'development';
export const tmp = process.env.HOME;
