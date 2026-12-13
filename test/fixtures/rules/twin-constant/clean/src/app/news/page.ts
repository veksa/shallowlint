export const dynamic = 'force-static';

declare function respond(body: string, type: string): void;

export function serveNews(items: string[]): void {
  // A media type, a word and a property name are written freely.
  respond(JSON.stringify({ items, sortBy: 'publishedAt' }), 'application/json');
  respond('password', 'text/plain');
  respond('Saved, thanks!', 'text/plain');
}
