declare namespace JSX {
  interface IntrinsicElements {
    span: { className?: string; testID?: string; 'data-testid'?: string; children?: string };
  }
}

// What a class list names is a style, wherever it is written.
const tones = ['bg-note-soft', 'bg-alert-soft'];

export const badge = (tone: number) => <span className={`rounded-full bg-note-soft ${tones[tone]}`}>new</span>;

// An id for the tests names an element, not the value a constant happens to hold.
export const count = () => <span testID="orders-badge">1</span>;
export const shown = (empty: boolean) => <span data-testid={empty ? undefined : 'orders-badge'}>1</span>;
const row = { testID: 'orders-badge' };
export const last = () => <span {...row}>1</span>;
