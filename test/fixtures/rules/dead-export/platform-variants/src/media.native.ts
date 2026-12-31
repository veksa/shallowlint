let slow = 0;

export const save = (name: string): void => console.log('native', name, slow);
export const holdMedia = (ms: number): void => {
    slow = ms;
};
export const dropMedia = (): void => {
    slow = 0;
};
