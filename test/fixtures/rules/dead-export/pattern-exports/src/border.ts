import { edgesOf } from './edgesOf';

// The package hands out both names.
export const { left, right } = edgesOf('|');

// Exported apart, one of them under another name.
const { top, bottom: base } = edgesOf('-');

export { top, base as bottom };
