import { caption } from './caption';

if (caption('a') !== 'A') {
  throw new Error('caption');
}
