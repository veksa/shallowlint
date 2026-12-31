import { loadUser } from './api.generated';
import { routes } from './generated/routes';

console.log(await loadUser('1'), routes);
