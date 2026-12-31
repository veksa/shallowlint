export class Player {
    play(): void {
        console.log('native play');
    }

    seek(to: number): void {
        console.log('native', to);
    }
}
