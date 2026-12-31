import { widthsOf } from './widthsOf';

// The module keeps one name to itself: what declares them both is no export alone.
const { narrow, wide } = widthsOf(80);

export { wide };

export const columns = narrow / 2;
