class Base {
  open(): void {
    console.log('open');
  }
}

export class Plain extends Base {
  flush(): void {
    console.log('flushed');
  }
}
