import {
  contextMax,
  idPattern,
  kinds,
  messageMax,
  ratePerMinute,
  ratePrefix,
  releaseMax,
  seenTtl,
  stackMax,
} from './limits';

export function accepts(kind: string, id: string, message: string, stack: string, context: string, release: string): boolean {
  return (
    (kinds as readonly string[]).includes(kind) &&
    idPattern.test(id) &&
    message.length <= messageMax &&
    stack.length <= stackMax &&
    context.length <= contextMax &&
    release.length <= releaseMax
  );
}

export const rateKey = (id: string): [string, number, number] => [`${ratePrefix}:${id}`, ratePerMinute, seenTtl];
