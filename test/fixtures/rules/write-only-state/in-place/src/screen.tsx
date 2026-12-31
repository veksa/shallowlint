import { useSelector } from 'view';
import type { Component } from 'view';
import { Guard, Label, bounded, direct, kept, nested, sizes, totals } from './readers';
import type { State, Upload } from './state';

interface PaletteSegment {
    palette: { tint?: string };
}

const Badge: Component<{ spread: string }> = ({ spread }) => <text>{spread}</text>;
const Title = ({ unreadProps }: { unreadProps: string }) => <text>{unreadProps}</text>;

const pick = (state: State, read: (state: State) => string) => read(state);

export const Screen = ({ state, upload }: { state: State; upload: Upload }) => {
    // Nothing says whose value the selector is given.
    const tint = useSelector((root: PaletteSegment) => root.palette.tint);
    return (
        <text>
            {tint}
            {direct(state)}
            {nested({ main: state })}
            {kept(state)}
            {new Guard().check(state)}
            {new Label(state).text}
            {bounded(state)}
            {pick(state, (view: { picked: string }) => view.picked)}
            {sizes(state.rows)}
            {totals([{ unreadTotal: 1 }])}
            {upload.failure?.unreadOther}
            <Badge {...state} />
            <Title unreadProps="title" />
        </text>
    );
};
