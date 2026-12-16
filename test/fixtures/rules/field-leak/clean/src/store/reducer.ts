import type { Media } from '../media/types';

interface State {
  media: Media | null;
  positionMs: number;
}

declare function produce<T>(base: T, recipe: (draft: T) => void): T;

export function leave(state: State): State {
  return produce(state, (draft) => {
    if (draft.media !== null) draft.media.startMs = draft.positionMs;
  });
}

export function startOf(media: Media): number {
  return media.startMs;
}
