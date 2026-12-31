export interface Job {
  id: string;
  kind: 'mail' | 'report' | 'sync';
  tries: number;
  size: number;
  due: number;
  owner?: string;
}

export interface Plan {
  now: Job[];
  later: Job[];
  dropped: Job[];
  notes: string[];
}

export function plan(jobs: Job[], limit: number, now: number): Plan {
  const result: Plan = {now: [], later: [], dropped: [], notes: []};
  const seen = new Set<string>();
  const perOwner = new Map<string, number>();
  let room = limit;
  for (const job of jobs) {
    if (seen.has(job.id)) {
      result.notes.push(`${job.id} is here twice`);
      continue;
    }
    seen.add(job.id);
    if (job.tries > 3) {
      result.dropped.push(job);
      result.notes.push(`${job.id} failed too often`);
      continue;
    }
    if (job.due > now && job.kind !== 'sync') {
      result.later.push(job);
      continue;
    }
    let size = job.size;
    if (job.kind === 'report') {
      size = size * 2;
      if (now % 24 < 6) {
        size = Math.ceil(size / 2);
      }
    } else if (job.kind === 'mail' && job.tries > 0) {
      size = size + job.tries;
    }
    const owner = job.owner ?? 'nobody';
    const used = perOwner.get(owner) ?? 0;
    if (used + size > limit / 2 && owner !== 'nobody') {
      result.later.push(job);
      result.notes.push(`${owner} has had their half`);
      continue;
    }
    if (size > room) {
      if (job.due < now - 60 || job.tries === 3) {
        const last = result.now.pop();
        if (last) {
          result.later.push(last);
          room = room + last.size;
        }
      }
      if (size > room) {
        result.later.push(job);
        continue;
      }
    }
    room = room - size;
    perOwner.set(owner, used + size);
    result.now.push(job);
  }
  if (result.now.length === 0 && result.later.length > 0) {
    const first = result.later.shift();
    if (first) {
      result.now.push(first);
      result.notes.push(`${first.id} goes first, though there is no room for it`);
    }
  }
  result.later.sort((one, other) => (one.due === other.due ? one.size - other.size : one.due - other.due));
  if (result.dropped.length > jobs.length / 2) {
    result.notes.push('more than half of the jobs failed');
  }
  return result;
}
