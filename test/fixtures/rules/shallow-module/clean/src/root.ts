import { loadEpic } from './epics/load';
import { saveEpic } from './epics/save';
import { dropEpic } from './epics/drop';
import { shareEpic } from './epics/share';
import { openEpic } from './epics/open';
import { closeEpic } from './epics/close';
import { pickEpic } from './epics/pick';
import { keepEpic } from './epics/keep';

const combine = (...epics: ((input: number) => number)[]) => (input: number): number[] => epics.map((epic) => epic(input));

export const rootEpic = combine(loadEpic, saveEpic, dropEpic, shareEpic, openEpic, closeEpic, pickEpic, keepEpic);
