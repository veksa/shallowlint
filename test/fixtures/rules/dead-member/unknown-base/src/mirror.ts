import { Traced } from './traced';

export class Mirror extends Traced {
  flush(): void {
    console.log('flushed');
  }
}
