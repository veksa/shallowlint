// The reducer writes every field. Code reads most of them off a type with no name that it takes a value of these types
// for; nothing reads the `unread` ones.
export interface Row {
    id: string;
    size: number;
    unreadNote: string;
}

export interface State {
    rows: Row[];
    total: number;
    direct: string;
    nested: string;
    kept: string;
    checked: string;
    shown: string;
    bounded: string;
    picked: string;
    spread: string;
    unreadPayload: string;
    unreadProps: string;
    unreadOther: string;
    unreadTotal: number;
}

export interface Palette {
    tint?: string;
}

// An object of another state has a field of the same name.
export interface Upload {
    failure?: { unreadOther: string };
}
