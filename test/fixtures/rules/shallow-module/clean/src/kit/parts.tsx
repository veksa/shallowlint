declare namespace JSX {
  interface IntrinsicElements {
    div: { children?: unknown };
  }
  type Element = unknown;
}

export function Page(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function Group(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function GroupLabel(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function Row(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function PressRow(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function Value(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function Note(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function Chevron(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}

export function Title(props: { children?: unknown }): JSX.Element {
  return <div>{props.children}</div>;
}
