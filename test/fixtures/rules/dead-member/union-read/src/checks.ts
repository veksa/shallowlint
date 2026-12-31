export class LengthRule {
    check(text: string): boolean {
        return text.length > 1;
    }
}

export class PatternRule {
    check(text: string): boolean {
        return text.startsWith('a');
    }

    explain(): string {
        return 'starts with a';
    }
}
