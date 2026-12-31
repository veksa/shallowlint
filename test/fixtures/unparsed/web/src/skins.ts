import type {Skin} from './panel';

export class DarkSkin implements Skin {
    public paint(): string {
        return 'dark';
    }
}
