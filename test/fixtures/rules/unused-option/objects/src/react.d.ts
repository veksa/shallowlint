declare module 'react' {
  export type ReactNode = unknown;
  export type FC<P> = ((props: P) => ReactNode) & { displayName?: string };
  export function memo<P>(component: FC<P>): FC<P>;
  export function forwardRef<R, P>(render: (props: P, ref: R) => ReactNode): FC<P & { ref?: R }>;
  export function cloneElement(element: ReactNode, props: object): ReactNode;
  export function createElement<P>(component: FC<P>, props: P): ReactNode;
}

declare namespace JSX {
  interface IntrinsicElements {
    [name: string]: unknown;
  }
}
