import {counts, onEnd, type Outcome, pick} from 'job-kit';

const final = new Set<Outcome>(['sent-off']);

export const isFinal = (outcome: Outcome): boolean => final.has(outcome) || outcome === 'sent-off';

export const after = (outcome: Outcome): Outcome => {
    switch (outcome) {
        case 'sent-off':
            return 'put-back';
        default:
            return pick(counts, 'sent-off') > 0 ? 'sent-off' : 'put-back';
    }
};

onEnd('sent-off', {then: 'put-back'});
