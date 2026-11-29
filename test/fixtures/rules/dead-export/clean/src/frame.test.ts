import { frame } from './frame';

if (frame('a') !== '[a]') {
  throw new Error('frame');
}
