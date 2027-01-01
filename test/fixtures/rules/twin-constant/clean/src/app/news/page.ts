export const dynamic = 'force-static';

declare function respond(body: string, type: string): void;

export function serveNews(items: string[]): void {
  // A media type, a word and a property name are written freely.
  respond(JSON.stringify({ items, sortBy: 'publishedAt' }), 'application/json');
  respond('password', 'text/plain');
  respond('Saved, thanks!', 'text/plain');
  // So are a text in another alphabet, the first half of a media type, the name a tool gives its file and a folder every
  // container has.
  respond('déjà-vu', 'audio/' + items[0]);
  respond('manifest.json', 'text/plain');
  respond('/data', 'text/plain');
}
