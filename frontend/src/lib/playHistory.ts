import { requestJson } from '../util/apiClient';
import { formatDisplayTimestamp, type DisplayValues } from './accountDisplay';

// Importing a server's own play history from Plex,
// Jellyfin, Emby or Audiobookshelf, and how imports went (Tautulli's too). The import only reads from the server and
// can run again at any time: later runs add only plays MUM does not have yet.
// The History tab and Last Streamed show these plays; the Plex purge counts
// them with MUM's own.

export type HistoryService = 'plex' | 'jellyfin' | 'emby' | 'audiobookshelf';
export const historyServices: readonly HistoryService[] = ['plex', 'jellyfin', 'emby', 'audiobookshelf'];
export const historyServiceName: Readonly<Record<HistoryService, string>> = { plex: 'Plex', jellyfin: 'Jellyfin', emby: 'Emby', audiobookshelf: 'Audiobookshelf' };
export const importsHistory = (serviceType: string): serviceType is HistoryService => historyServices.includes(serviceType as HistoryService);

export type PlayHistoryStatus = {
  server_id: number;
  state: 'never' | 'running' | 'completed' | 'failed' | 'stopped';
  total: number;
  read: number;
  added: number;
  // Plays from the server's own history that gained Tautulli's details.
  updated: number;
  already_stored: number;
  already_recorded: number;
  unknown_accounts: number;
  error_code: string | null;
  stored_plays: number;
  oldest_play: string | null;
  // When MUM first recorded a play on this server, if it has.
  mum_since: string | null;
};

const states = ['never', 'running', 'completed', 'failed', 'stopped'];
const counts = ['total', 'read', 'added', 'updated', 'already_stored', 'already_recorded', 'unknown_accounts', 'stored_plays'] as const;
const validServer = (id: number) => Number.isInteger(id) && id > 0;

export async function readPlayHistory(serverId: number): Promise<PlayHistoryStatus> {
  if (!validServer(serverId)) throw new Error('Invalid server');
  const { data } = await requestJson<{ data?: Record<string, unknown> }>(`/api/servers/${serverId}/play-history`);
  if (!data || data.server_id !== serverId || !states.includes(data.state as string) || counts.some(key => !Number.isInteger(data[key]) || (data[key] as number) < 0) ||
      !(data.error_code === null || typeof data.error_code === 'string') || !(data.oldest_play === null || typeof data.oldest_play === 'string') ||
      !(data.mum_since === null || typeof data.mum_since === 'string')) throw new Error('Invalid play history status');
  const out = { server_id: serverId, state: data.state as PlayHistoryStatus['state'], error_code: data.error_code as string | null, oldest_play: data.oldest_play as string | null,
    mum_since: data.mum_since as string | null } as PlayHistoryStatus;
  for (const key of counts) out[key] = data[key] as number;
  return out;
}

// Sent once; a refused or failed start is reported, never repeated.
export async function startPlayHistoryImport(serverId: number): Promise<void> {
  if (!validServer(serverId)) throw new Error('Invalid server');
  const { data } = await requestJson<{ data?: { state?: unknown } }>(`/api/servers/${serverId}/play-history/import`, { method: 'POST' });
  if (data?.state !== 'running') throw new Error('The server returned an unexpected answer');
}

const number = (n: number) => n.toLocaleString('en-US');
const reasons = (name: string): Record<string, string> => ({
  server_read_failed: `${name} could not be read`, page_mismatch: `${name} returned an unexpected page`, store_failed: 'MUM could not save the plays',
  file_unreadable: 'Tautulli’s history could not be read', server_removed: 'the server was removed', interrupted: 'was interrupted when MUM stopped', shutdown: 'was interrupted when MUM stopped',
});

// A day in the account's timezone, or null before the display settings are read.
const day = (value: string | null, settings: DisplayValues | undefined) => formatDisplayTimestamp(value, settings, 'date', '') || null;

export function playHistorySummary(s: PlayHistoryStatus, service: HistoryService, settings?: DisplayValues): string {
  const name = historyServiceName[service];
  if (s.state === 'never') return 'Not imported yet.';
  if (s.state === 'running') return s.total ? `Importing: ${number(s.read)} of ${number(s.total)} entries read.` : 'Importing: starting.';
  const oldest = day(s.oldest_play, settings);
  const held = s.stored_plays && oldest ? ` MUM holds ${number(s.stored_plays)} ${name} plays from ${oldest}.` : '';
  const plays = (n: number) => `${number(n)} play${n === 1 ? '' : 's'}`;
  if (s.state === 'completed') {
    const recorded = s.already_recorded ? ` (${number(s.already_recorded)} already recorded by MUM)` : '';
    const gained = s.updated ? ` and details to ${plays(s.updated)}` : '';
    return `Last import added ${plays(s.added)}${gained}${recorded}.${held}`;
  }
  const reason = reasons(name)[s.error_code ?? ''] ?? 'of an error';
  const why = reason.startsWith('was ') ? `The last import ${reason}` : `The last import stopped because ${reason}`;
  return `${why}; ${plays(s.added)} ${s.added === 1 ? 'was' : 'were'} added before that.${held}`;
}

// The purge dialog's notice for a Plex server whose history has not been
// imported (never, or the last run did not finish); null when none is needed.
export function playHistoryNotice(s: PlayHistoryStatus, serverName: string, settings?: DisplayValues): { title: string; body: string } | null {
  if (s.state === 'completed') return null;
  if (s.state === 'running') return { title: `${serverName}: importing play history`, body: playHistorySummary(s, 'plex') };
  const since = day(s.mum_since, settings);
  const known = since ? `MUM only knows plays it has seen since ${since}` : 'MUM has not recorded any plays on this server yet';
  const title = s.state === 'never' ? `${serverName}: play history not imported` : `${serverName}: play history import did not finish`;
  return { title, body: `${known}, so people who watched before then may look inactive. Importing the server's own play history fixes this; it only reads from Plex.` };
}

// Every import run of a server, newest first: who started it, how it ended,
// what it read and added, and the span, accounts and kinds of the plays it
// added. The import dialog's history lists them.
export type HistoryImportRun = {
  id: number;
  source: 'server' | 'tautulli';
  state: 'running' | 'completed' | 'failed' | 'stopped';
  startedAt: string;
  finishedAt: string | null;
  startedBy: { uuid: string; name: string } | null;
  total: number;
  read: number;
  added: number;
  updated: number;
  alreadyStored: number;
  alreadyRecorded: number;
  unknownAccounts: number;
  accounts: number;
  media: Record<string, number>;
  oldestPlay: string | null;
  newestPlay: string | null;
  errorCode: string | null;
};

const runStates = ['running', 'completed', 'failed', 'stopped'];
const runCounts = { total: 'total', read: 'read', added: 'added', updated: 'updated', alreadyStored: 'already_stored', alreadyRecorded: 'already_recorded', unknownAccounts: 'unknown_accounts', accounts: 'accounts' } as const;
const count = (value: unknown): value is number => Number.isInteger(value) && (value as number) >= 0;
const text = (value: unknown): value is string | null => value === null || typeof value === 'string';

function readRun(row: Record<string, unknown>): HistoryImportRun {
  const by = row.started_by as Record<string, unknown> | null;
  const media = row.media as Record<string, unknown> | null;
  if (!Number.isInteger(row.id) || (row.source !== 'server' && row.source !== 'tautulli') || !runStates.includes(row.state as string) || typeof row.started_at !== 'string' ||
      !text(row.finished_at) || !text(row.oldest_play) || !text(row.newest_play) || !text(row.error_code) ||
      !(by === null || (typeof by === 'object' && typeof by.uuid === 'string' && typeof by.name === 'string')) ||
      !media || typeof media !== 'object' || Array.isArray(media) || !Object.values(media).every(count) ||
      Object.values(runCounts).some(key => !count(row[key]))) throw new Error('Invalid play history import');
  const out = { id: row.id as number, source: row.source, state: row.state, startedAt: row.started_at, finishedAt: row.finished_at, startedBy: by ? { uuid: by.uuid, name: by.name } : null,
    media: { ...media }, oldestPlay: row.oldest_play, newestPlay: row.newest_play, errorCode: row.error_code } as HistoryImportRun;
  for (const [key, field] of Object.entries(runCounts)) out[key as keyof typeof runCounts] = row[field] as number;
  return out;
}

export async function readHistoryImports(serverId: number): Promise<HistoryImportRun[]> {
  if (!validServer(serverId)) throw new Error('Invalid server');
  const { data } = await requestJson<{ data?: { server_id?: unknown; imports?: unknown } }>(`/api/servers/${serverId}/play-history/imports`);
  if (!data || data.server_id !== serverId || !Array.isArray(data.imports)) throw new Error('Invalid play history imports');
  return data.imports.map(row => readRun(row as Record<string, unknown>));
}

/** How many calendar days ago a run started, in the viewer's own time zone: Today, 1 day ago, N days ago. */
export function importDaysAgo(startedAt: string, now = new Date()): string {
  const started = new Date(startedAt);
  if (Number.isNaN(started.getTime())) return '';
  const day = (d: Date) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate());
  const days = Math.round((day(now) - day(started)) / 86_400_000);
  if (days < 1) return 'Today';
  return days === 1 ? '1 day ago' : `${days} days ago`;
}

/** A run in one line: what it added, or why it ended early. */
export function importRunTitle(run: HistoryImportRun, service: HistoryService): string {
  if (run.state === 'running') return 'Importing';
  const plays = (n: number) => `${number(n)} play${n === 1 ? '' : 's'}`;
  if (run.state === 'completed') return run.added ? `Added ${plays(run.added)}${run.updated ? ` and details to ${number(run.updated)}` : ''}` : run.updated ? `Added details to ${plays(run.updated)}` : 'Nothing new to add';
  const reason = reasons(historyServiceName[service])[run.errorCode ?? ''] ?? 'of an error';
  return reason.startsWith('was ') ? reason.replace(/^was i/, 'I') : `Stopped: ${reason}`;
}

const mediaNames: Record<string, [string, string]> = {
  movie: ['movie', 'movies'], episode: ['episode', 'episodes'], track: ['track', 'tracks'], book: ['book', 'books'], podcast: ['podcast episode', 'podcast episodes'],
};

/** The kinds of plays a run added, largest first and "other" last: "1,000 movies · 234 episodes". */
export function importRunMedia(media: Record<string, number>): string {
  const last = (kind: string) => kind === 'other' ? 1 : 0;
  return Object.entries(media).filter(([, n]) => n > 0).sort((a, b) => last(a[0]) - last(b[0]) || b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([kind, n]) => { const [one, many] = mediaNames[kind] ?? [kind, kind]; return `${number(n)} ${n === 1 ? one : many}`; }).join(' · ');
}

/** How long a finished run took: "2m 5s". */
export function importRunDuration(run: HistoryImportRun): string {
  if (!run.finishedAt) return '';
  const seconds = Math.round((Date.parse(run.finishedAt) - Date.parse(run.startedAt)) / 1000);
  if (!Number.isFinite(seconds) || seconds < 0) return '';
  const h = Math.floor(seconds / 3600), m = Math.floor(seconds % 3600 / 60), s = seconds % 60;
  return [h ? `${h}h` : '', m ? `${m}m` : '', h ? '' : `${s}s`].filter(Boolean).join(' ');
}
