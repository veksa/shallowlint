export interface Store {
    load(id: string): string;
}

export interface Plugin {
    setup(): void;
}

export function serve(deps: {store: Store}): string {
    return deps.store.load('main');
}

export function register<T extends Plugin>(plugin: T): T {
    plugin.setup();
    return plugin;
}

export function registerAll(plugins: Iterable<Plugin>): void {
    for (const plugin of plugins) plugin.setup();
}

export function provide(create: () => Store): string {
    return create().load('lazy');
}

type Built<T> = new () => T;

export function assemble(providers: (Built<any> | {provide: string; useClass: Built<any>})[]): void {
    console.log(providers.length);
}

export function describe(value: unknown): void {
    console.log(typeof value);
}
