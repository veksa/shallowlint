import type { Badge } from './badge';

export const title = (badge: Badge): string => badge.label.toUpperCase();
