import { loaded, started } from './cart/cart.reducer';
import { Meter } from './meter';
import { Poller } from './poller';

const state = loaded(started({ items: [], loading: false }), ['tea'], 'none');
console.log(state.items, new Poller().tick(1), new Meter().add(2));
