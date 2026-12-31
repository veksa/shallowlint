import {actionCreatorFactory} from 'fsa-lite';

const create = actionCreatorFactory('panel');

export const closed = create('CLOSED');
export const opened = create('OPENED');
