// Two functions take it: what either is given is in use, and `step` is given to neither.
export interface IRange {
  list: number[];
  from?: number;
  step?: number;
}

export const first = ({ list, from = 0, step = 1 }: IRange): number => list[from * step];

export const last = ({ list, from = 0, step = 1 }: IRange): number => list[list.length - 1 - from * step];
