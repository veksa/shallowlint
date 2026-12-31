export class FileStorage {
    size = 1;

    load(id: string): string {
        return `file ${id}`;
    }

    sync(): void {
        console.log('sync');
    }
}

export class MemoryStorage {
    size = 2;

    load(id: string): string {
        return `memory ${id}`;
    }

    sync(): void {
        console.log('nothing to sync');
    }
}
