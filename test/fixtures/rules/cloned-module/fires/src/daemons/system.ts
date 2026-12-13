export interface Child {
  pid: number;
  output: string[];
}

export declare function spawnProcess(command: string, args: string[]): Child;
export declare function readText(file: string): string | undefined;
export declare function writeText(file: string, text: string): void;
export declare function removeFile(file: string): void;
export declare function processAlive(pid: number): boolean;
export declare function sendSignal(pid: number, signal: string): void;
export declare function sleep(ms: number): Promise<void>;
export declare function listProcesses(): { pid: number; command: string }[];
export declare function fetchStatus(url: string): Promise<number>;
