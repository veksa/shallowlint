export const retry = (times: number) => times * 2;

export const forTests = () => retry(1);
