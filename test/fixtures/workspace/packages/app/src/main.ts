import { Store } from '@example/core';

export function bump(store: Store): void {
  store.value = store.value + 1;
}
