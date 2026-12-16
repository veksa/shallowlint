import { open } from 'declared-lib';
import { slot } from '@acme/slot';
import type { Node } from 'tree-types';

export const view = (node: Node) => slot(open(node));
