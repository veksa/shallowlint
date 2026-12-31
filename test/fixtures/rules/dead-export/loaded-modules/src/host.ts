export interface Screen {
    show(): void;
}

interface Plugin {
    setup(): void;
}

export function lazy<T>(load: () => Promise<{default: T}>): () => Promise<T> {
    return async () => (await load()).default;
}

export function createRouter(options: {routes: {path: string; component: () => Promise<{default: unknown}>}[]}): void {
    console.log(options.routes);
}

export function register(plugin: Plugin): void {
    plugin.setup();
}

export async function mount<T extends Plugin>(load: () => Promise<T>): Promise<void> {
    (await load()).setup();
}

export function start(options: unknown): void {
    console.log(options);
}

export function prefetch(load: () => void): void {
    load();
}
