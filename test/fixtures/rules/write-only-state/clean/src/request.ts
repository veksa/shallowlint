// A value built for someone else: the server reads its fields.
export interface RequestBody {
    title?: string;
    draft?: boolean;
}

export function bodyOf(title: string): string {
    const body: RequestBody = {};
    body.title = title;
    body.draft = true;
    return JSON.stringify(body);
}
