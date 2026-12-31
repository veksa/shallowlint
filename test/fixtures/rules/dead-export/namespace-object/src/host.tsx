export interface Plugin {
    setup(): void;
}

export function register(plugin: Plugin): void {
    plugin.setup();
}

export function connect(options: {whole: Record<string, unknown>}): string[] {
    return Object.keys(options.whole);
}

export function Panel(props: {title: string; size?: number}) {
    return <p>{props.title}{props.size}</p>;
}
