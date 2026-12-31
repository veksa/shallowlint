import {badge, frame, icon, plain} from './parts';
import type {Badge, Card, Label} from './types';

// A component with the name of the type of what it shows.
const Card = ({card}: {card: Card}) => <p>{icon(card.title)}</p>;

// The type is used, the value is not.
const Label = (text: string): string => plain(text);
const label: Label = {text: 'label'};

// The value is used, the type is not.
const Badge = (): string => badge('new');

export function Page() {
    return <div title={frame(label.text)}><Card card={{title: 'one'}} />{Badge()}</div>;
}
