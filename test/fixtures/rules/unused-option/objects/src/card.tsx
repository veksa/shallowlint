import type { FC, ReactNode } from 'react';

interface ICardProps {
  title: string;
  note?: string;
  children?: ReactNode;
  // No element gives it one.
  footer?: ReactNode;
}

const Card: FC<ICardProps> = ({ title, note, children, footer }) => (
  <section>
    {title}
    {note}
    {children}
    {footer}
  </section>
);

Card.displayName = 'Card';

export default Card;
