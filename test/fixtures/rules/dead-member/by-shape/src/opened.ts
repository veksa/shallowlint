export class OpenedStore {
    load(id: string): string {
        return `opened ${id}`;
    }

    purge(): void {}
}

export class RetypedStore {
    load(id: string): string {
        return `retyped ${id}`;
    }

    purge(): void {}
}
