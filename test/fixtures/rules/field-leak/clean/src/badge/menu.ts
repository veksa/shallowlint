import type { Badge } from './badge';

export const menu = (badge: Badge): string => `${badge.label} (${badge.bump()})`;
