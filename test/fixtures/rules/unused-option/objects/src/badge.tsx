import { forwardRef, memo } from 'react';

// The component is what memo makes of it: an element of one is an element of the other.
const BadgeBase = ({ text, tone = 'plain' }: { text: string; tone?: string }) => <b className={tone}>{text}</b>;

export const Badge = memo(BadgeBase);

type FieldProps = Readonly<{ label: string }> & { hint?: string };

export const Field = forwardRef<HTMLInputElement, FieldProps>(({ label, hint }, ref) => (
  <label title={hint}>
    {label}
    <input ref={ref} />
  </label>
));

interface IGap {
  gap?: number;
}

interface IRowProps extends IGap {
  left: string;
  right?: string;
}

export function Row(props: IRowProps) {
  return (
    <p style={{ gap: props.gap }}>
      {props.left}
      {props.right}
    </p>
  );
}
