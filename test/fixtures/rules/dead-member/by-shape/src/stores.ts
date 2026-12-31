export class MemoryStore {
    load(id: string): string {
        return `memory ${id}`;
    }

    purge(): void {}
}

export class FileStore {
    load(id: string): string {
        return `file ${id}`;
    }

    purge(): void {}
}

export class ProxyStore {
    load(id: string): string {
        return `proxy ${id}`;
    }

    purge(): void {}
}

export class SharedStore {
    load(id: string): string {
        return `shared ${id}`;
    }

    purge(): void {}
}
