import { Square, total } from './shape';
import { join, shorten, stamp, upper } from './text';

const parts: [string, string] = ['a', 'b'];
console.log(shorten('text'), shorten('text', 2), ['a'].map(text => [text].map(upper)), join(...parts), stamp('b'));
console.log(total([new Square(2)]), new Square(3).area());
