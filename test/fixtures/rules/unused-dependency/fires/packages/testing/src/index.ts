export const later = (ms: number): Promise<void> => new Promise(done => setTimeout(done, ms));
