// What each kind of server has to show about its libraries: streaming
// servers their plays and watch time, book and comic servers their series and
// reads, game servers their platforms and ROMs. The server's Libraries table,
// a library's Overview and its tabs all follow this.

export type Column = 'library' | 'type' | 'items' | 'parents' | 'children' | 'reads' | 'lastRead' | 'scanned' | 'lastStreamed' | 'lastPlayed' | 'plays' | 'watch';
export const columnLabels: Record<Column, string> = { library: 'Library', type: 'Type', items: 'Items', parents: 'Seasons / Albums', children: 'Episodes / Tracks', reads: 'Reads', lastRead: 'Last Read', scanned: 'Last Scanned', lastStreamed: 'Last Streamed',
  lastPlayed: 'Last Played', plays: 'Plays', watch: 'Watch Time' };
// recorded: MUM records this server's plays live, so its libraries have watch
// time, stats and recent activity. library and item are the singular and
// plural words the description uses.
// children names what a sync with children adds ("Episodes/Tracks").
export type Layout = Readonly<{ columns: readonly Column[]; labels?: Partial<Record<Column, string>>; library: [string, string]; item: [string, string]; recorded?: boolean; children?: string }>;
const streamingLayout: Layout = { columns: ['library', 'type', 'items', 'parents', 'children', 'lastStreamed', 'lastPlayed', 'plays', 'watch'], library: ['library', 'libraries'], item: ['item', 'items'], recorded: true, children: 'Episodes/Tracks' };
const layouts: Record<string, Layout> = {
  kavita: { columns: ['library', 'type', 'items', 'children', 'reads', 'lastRead', 'scanned'], labels: { items: 'Series', children: 'Books' }, library: ['library', 'libraries'], item: ['series', 'series'], children: 'Books' },
  komga: { columns: ['library', 'items', 'children'], labels: { items: 'Series', children: 'Books' }, library: ['library', 'libraries'], item: ['series', 'series'], children: 'Books' },
  audiobookshelf: { columns: ['library', 'type', 'items', 'scanned', 'lastStreamed', 'lastPlayed', 'plays'], labels: { lastStreamed: 'Last Listened' }, library: ['library', 'libraries'], item: ['item', 'items'], children: 'Episodes' },
  romm: { columns: ['library', 'items'], labels: { library: 'Platform', items: 'ROMs' }, library: ['platform', 'platforms'], item: ['ROM', 'ROMs'] },
};
export const serverLayout = (serviceType: string | null | undefined) => layouts[serviceType ?? ''] ?? streamingLayout;
/** A column's name in a layout, as a table header ("Last Listened"). */
export const columnLabel = (layout: Layout, column: Column) => layout.labels?.[column] ?? columnLabels[column];
/** The same name as an Overview tile writes it ("Last listened"); ROMs keeps its capitals. */
export const tileLabel = (layout: Layout, column: Column) => columnLabel(layout, column).replace(/ ([A-Z])([a-z])/g, (_, first: string, next: string) => ` ${first.toLowerCase()}${next}`);
