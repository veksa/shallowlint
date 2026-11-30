import {resetConfigForTests} from '../src/config';
import {configure, current} from '../src';

resetConfigForTests();
configure('x');
console.log(current());
