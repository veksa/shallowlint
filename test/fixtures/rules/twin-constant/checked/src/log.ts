import {mark} from 'job-kit';

export const isSent = (name: string): boolean => name === 'sent-off';

export const sent = mark('sent-off');
