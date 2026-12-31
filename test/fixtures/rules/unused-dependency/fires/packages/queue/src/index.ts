import { now } from '@acme/clock';

const jobs: { id: string; at: number }[] = [];

export const add = (id: string): void => {
  jobs.push({ id, at: now() });
};

export const next = (): string | undefined => jobs.shift()?.id;
