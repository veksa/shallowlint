import { readdirSync } from 'fs';
import { join } from 'path';

// The runner finds its suites by their names and loads each one by its path.
const SUITE_SUFFIX = '.eval.ts';

async function main(): Promise<void> {
  const folder = join(__dirname, 'text', 'suites');
  for (const name of readdirSync(folder)) {
    if (name.endsWith(SUITE_SUFFIX)) {
      const suite = await import(join(folder, name));
      console.log(suite.toneSuite.name);
    }
  }
}

void main();
