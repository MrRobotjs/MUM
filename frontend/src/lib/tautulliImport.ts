import { requestJson } from '../util/apiClient';
import { formatBytes } from './plexResources';
import { formatDisplayTimestamp, type DisplayValues } from './accountDisplay';

// Importing the play history a Tautulli install recorded for a Plex server.
// MUM first reads a copy of Tautulli's database, fetched with an address and
// API key or sent as a file, and says what importing it would do; nothing is
// stored until the import is started. The API key is used once.

export type TautulliSummary = Readonly<{
  plays: number; people: number; unknownPeople: number; oldestPlay: string | null; newestPlay: string | null;
  newPlays: number; updatedPlays: number; alreadyStored: number; alreadyRecorded: number; skipped: number; otherServers: boolean;
}>;
/** What a running check is doing: Tautulli making the copy, the copy arriving (in bytes) or MUM reading the plays. */
export type TautulliProgress = Readonly<{ step: 'waiting' | 'receiving' | 'reading'; done: number; total: number | null; seconds: number }>;
export type TautulliCheck = Readonly<{ state: 'none' | 'reading' | 'ready' | 'failed'; source: 'connection' | 'file' | null; errorCode: string | null; progress: TautulliProgress | null; summary: TautulliSummary | null }>;

const states = ['none', 'reading', 'ready', 'failed'];
const counts = { plays: 'plays', people: 'people', unknownPeople: 'unknown_people', newPlays: 'new_plays', updatedPlays: 'updated_plays', alreadyStored: 'already_stored', alreadyRecorded: 'already_recorded', skipped: 'skipped' } as const;
const time = (v: unknown) => v === null || typeof v === 'string' && Number.isFinite(Date.parse(v));

const path = (serverId: number, action = '') => {
  if (!Number.isInteger(serverId) || serverId < 1) throw new Error('Invalid server');
  return `/api/servers/${serverId}/play-history/tautulli${action}`;
};

function readCheck(data: Record<string, unknown> | undefined, serverId: number): TautulliCheck {
  const s = data?.summary as Record<string, unknown> | null | undefined;
  const p = data?.progress as Record<string, unknown> | null | undefined;
  const count = (v: unknown) => Number.isSafeInteger(v) && (v as number) >= 0;
  if (!data || data.server_id !== serverId || (data.state === 'reading') !== Boolean(p) ||
      p && (!['waiting', 'receiving', 'reading'].includes(p.step as string) || !count(p.done) || !count(p.seconds) || !(p.total === null || count(p.total) && (p.total as number) >= (p.done as number))) || !states.includes(data.state as string) || !(data.source === null || data.source === 'connection' || data.source === 'file') ||
      !(data.error_code === null || typeof data.error_code === 'string') || (data.state === 'ready') !== Boolean(s) ||
      s && (!Object.values(counts).every(key => Number.isInteger(s[key]) && (s[key] as number) >= 0) || !time(s.oldest_play) || !time(s.newest_play) || typeof s.other_servers !== 'boolean')) throw new Error('Invalid Tautulli check');
  const summary = s ? Object.freeze({ ...Object.fromEntries(Object.entries(counts).map(([key, field]) => [key, s[field]])), oldestPlay: s.oldest_play, newestPlay: s.newest_play, otherServers: s.other_servers }) as TautulliSummary : null;
  return Object.freeze({ state: data.state, source: data.source, errorCode: data.error_code,
    progress: p ? Object.freeze({ step: p.step, done: p.done, total: p.total, seconds: p.seconds }) : null, summary }) as TautulliCheck;
}

async function send(serverId: number, action = '', init: Parameters<typeof requestJson>[1] = {}): Promise<TautulliCheck> {
  const { data } = await requestJson<{ data?: Record<string, unknown> }>(path(serverId, action), init);
  return readCheck(data, serverId);
}

export const readTautulliCheck = (serverId: number) => send(serverId);
export const connectTautulli = (serverId: number, address: string, apiKey: string) =>
  send(serverId, '/connect', { method: 'POST', body: JSON.stringify({ address, api_key: apiKey }) });
/** Forgets the check and deletes MUM's copy of the database. */
export const discardTautulliCheck = (serverId: number) => send(serverId, '', { method: 'DELETE' });

export async function checkTautulliFile(serverId: number, file: Blob): Promise<TautulliCheck> {
  // Renews an expired session first, so a large file is only sent once.
  await readTautulliCheck(serverId);
  return send(serverId, '/file', { method: 'POST', body: file, headers: { 'Content-Type': 'application/octet-stream' }, retryAuthentication: false });
}

/** Stores the checked plays. Sent once; its progress is the server's play history status. */
export async function importTautulliPlays(serverId: number): Promise<void> {
  const { data } = await requestJson<{ data?: { state?: unknown } }>(path(serverId, '/import'), { method: 'POST' });
  if (data?.state !== 'running') throw new Error('The server returned an unexpected answer');
}

const failures: Record<string, string> = {
  tautulli_unreachable: 'Tautulli didn’t answer. Check the address, including the port, and that MUM can reach it.',
  key_refused: 'Tautulli refused the API key.',
  no_download: 'Tautulli didn’t hand over its history. Check that its API is turned on, or choose its database file instead.',
  too_large: 'The database is larger than the 4 GB MUM can import.',
  not_tautulli: 'That isn’t a Tautulli database, or it is damaged.',
  not_saved: 'MUM couldn’t save the copy. Check that there is enough free space where MUM keeps its data.',
  timed_out: 'Reading the history took too long.',
  shutdown: 'MUM stopped before the check finished.',
};

export function tautulliFailure(code: string | null, serverName: string): string {
  if (code === 'other_server') return `This Tautulli watched a different Plex server, not ${serverName}.`;
  if (code === 'server_read_failed') return `${serverName} didn’t answer, so MUM couldn’t check that this Tautulli belongs to it.`;
  return failures[code ?? ''] ?? 'The history couldn’t be checked.';
}

/** A running check in words: the step, how far it is, and the bar's percentage (null while it can't be known). */
export function tautulliStep(p: TautulliProgress, source: TautulliCheck['source']): { title: string; detail: string; percent: number | null } {
  const percent = p.total ? Math.floor(p.done / p.total * 100) : null;
  if (p.step === 'waiting') return { title: source === 'file' ? 'Getting ready' : 'Waiting for Tautulli to copy its history', detail: '', percent };
  if (p.step === 'receiving') return { title: source === 'file' ? 'Receiving the file' : 'Downloading Tautulli’s history', detail: p.total ? `${formatBytes(p.done)} of ${formatBytes(p.total)}` : formatBytes(p.done), percent };
  return { title: 'Comparing the plays with what MUM has', detail: p.total ? `${number(p.done)} of ${number(p.total)} plays` : '', percent };
}

/** How long something has been going: "0:45", "12:03". */
export const elapsed = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;

const number = (n: number) => n.toLocaleString('en-US');
const plays = (n: number) => `${number(n)} play${n === 1 ? '' : 's'}`;
const people = (n: number) => `${number(n)} ${n === 1 ? 'person' : 'people'}`;

/** What a check found in one line: "18,240 plays by 23 people, Mar 1, 2019 – Dec 27, 2026". */
export function tautulliFound(s: TautulliSummary, settings?: DisplayValues): string {
  if (!s.plays) return 'No plays found';
  const day = (value: string | null) => formatDisplayTimestamp(value, settings, 'date', '');
  const from = day(s.oldestPlay), to = day(s.newestPlay);
  const span = !from || from === to ? from : `${from} – ${to}`;
  return `${plays(s.plays)} by ${people(s.people)}${span ? `, ${span}` : ''}`;
}

/** What importing would do, leaving out what doesn't apply. */
export function tautulliOutcome(s: TautulliSummary, serverName: string): string[] {
  const known = s.people - s.unknownPeople;
  return [
    s.newPlays ? `${plays(s.newPlays)} will be added.` : '',
    s.updatedPlays ? `${plays(s.updatedPlays)} came from ${serverName}’s own history and will gain details.` : '',
    s.alreadyRecorded ? `${plays(s.alreadyRecorded)} ${s.alreadyRecorded === 1 ? 'was' : 'were'} already recorded by MUM and will be skipped.` : '',
    s.alreadyStored ? `${plays(s.alreadyStored)} ${s.alreadyStored === 1 ? 'was' : 'were'} imported before and will be skipped.` : '',
    s.people ? `${people(known)} ${known === 1 ? 'has' : 'have'} an account in MUM${s.unknownPeople ? `, ${number(s.unknownPeople)} ${s.unknownPeople === 1 ? 'doesn’t' : 'don’t'}. Their plays are kept and show up if the account is added.` : '.'}` : '',
    s.skipped ? `${number(s.skipped)} ${s.skipped === 1 ? 'entry has' : 'entries have'} impossible times and will be left out.` : '',
    s.otherServers ? 'This Tautulli also watched another Plex server. It doesn’t say which plays belong to which, so plays from that server may be included.' : '',
  ].filter(Boolean);
}
