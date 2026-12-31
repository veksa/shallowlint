import { cloneElement, type ReactNode } from 'react';

// An element spreads an object into it.
export const Chip = ({ text, tone, size }: { text: string; tone?: string; size?: number }) => (
  <i className={tone} data-size={size}>
    {text}
  </i>
);

// Handed on as a value.
export const Tile = ({ name, wide }: { name: string; wide?: boolean }) => <u data-wide={wide}>{name}</u>;

// Gives its children props of its own.
export const Menu = ({ children }: { asChild?: boolean; children?: ReactNode }) => (
  <ul>{cloneElement(children, { active: true })}</ul>
);

export const MenuItem = ({ name, active }: { name: string; active?: boolean }) => <li data-active={active}>{name}</li>;

// The menu around it hands it what a click does.
export const Trigger = ({ onClick }: { onClick?: () => void }) => <button onClick={onClick}>Open</button>;

// A test gives it the time.
export const Clock = ({ now = Date.now() }: { now?: number }) => <time>{now}</time>;
