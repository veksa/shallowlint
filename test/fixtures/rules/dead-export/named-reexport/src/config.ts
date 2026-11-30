let state: string | undefined;

export const configure = (value: string): void => {
    state = value;
};

export const current = (): string | undefined => state;

/** Tests only: forget the configuration. */
export const resetConfigForTests = (): void => {
    state = undefined;
};
