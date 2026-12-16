import { readFileSync } from 'fs';
import { join } from 'node:path';
import { open } from 'declared-lib/open';
import { extra } from 'missing-kit';
import { fonts } from 'private-fonts';
import { kit } from 'shared-kit';
import type { Node } from 'tree-types';

export const view = (node: Node) => [readFileSync(join('a', kit)), open(node), fonts, extra];
