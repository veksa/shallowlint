export type State = 'waiting' | 'running' | 'done' | 'failed' | 'stopped' | 'lost';

interface Job {
  id: string;
  state: State;
  log: string[];
}

export function pause(jobs: Job[], ids: string[]): Job[] {
  const chosen = new Set(ids);
  return jobs.map(job => {
    if (!chosen.has(job.id) || job.state === 'done') {
      return job;
    }
    return {...job, state: 'waiting' as State, log: [...job.log, `${job.id} was ${job.state}`]};
  });
}

export function stop(rows: Job[], wanted: string[]): Job[] {
  const picked = new Set(wanted);
  return rows.map(row => {
    if (!picked.has(row.id) || row.state === 'done') {
      return row;
    }
    return {...row, state: 'stopped' as State, log: [...row.log, `${row.id} was ${row.state}`]};
  });
}

// Two tables of the same form: every value in them is another one.
export function label(state: State): string {
  switch (state) {
    case 'waiting':
      return 'Waiting';
    case 'running':
      return 'Running';
    case 'done':
      return 'Done';
    case 'failed':
      return 'Failed';
    case 'stopped':
      return 'Stopped';
    case 'lost':
      return 'Lost';
    default:
      return 'Unknown to us so far, ask again later';
  }
}

export function hint(state: State): string {
  switch (state) {
    case 'waiting':
      return 'It starts when there is room.';
    case 'running':
      return 'It takes a minute.';
    case 'done':
      return 'Nothing is left to do.';
    case 'failed':
      return 'Look at the log.';
    case 'stopped':
      return 'Start it again by hand.';
    case 'lost':
      return 'The machine is gone.';
    default:
      return 'There is no hint for it.';
  }
}
