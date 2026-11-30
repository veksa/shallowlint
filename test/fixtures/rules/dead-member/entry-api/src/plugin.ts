// A host loads this file by its path and calls the plugin's public methods: they are its API.
export class Plugin {
  activate(): string {
    return this.label();
  }

  deactivate(): void {}

  private label(): string {
    return 'plugin';
  }

  private unusedHelper(): number {
    return 1;
  }
}
