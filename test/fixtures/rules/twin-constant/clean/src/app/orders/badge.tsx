declare namespace JSX {
  interface IntrinsicElements {
    span: { className?: string; children?: string };
  }
}

// What a class list names is a style, wherever it is written.
const tones = ['bg-note-soft', 'bg-alert-soft'];

export const badge = (tone: number) => <span className={`rounded-full bg-note-soft ${tones[tone]}`}>new</span>;
