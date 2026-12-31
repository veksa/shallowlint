import { hint, label, pause, stop } from './queue';

const jobs = pause([{id: 'a', state: 'running', log: []}], ['a']);
for (const job of stop(jobs, ['a'])) {
  console.log(label(job.state), hint(job.state), job.log.join());
}
