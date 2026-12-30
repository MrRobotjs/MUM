import { requestJson } from '../util/apiClient';

// The Backups page. Everyone who may make backups sees the list; the
// settings, the folder and restoring come only for the owner.

export const BACKUPS_PATH = '/api/settings/backups';

export type BackupReason = 'scheduled' | 'manual' | 'before_update' | 'before_restore';
export type Backup = { id: string; made_at: string; reason: BackupReason; version: string; size_bytes: number; protected: boolean; pictures: boolean };
export type BackupLocation = { folder: string; default: boolean; docker: boolean; same_disk: boolean; problem: string | null };
export type BackupSettings = { automatic: boolean; frequency: 'day' | 'week'; time: string; keep: number; pictures: boolean; protected: boolean; revision: number };
export type BackupRestore = { state: 'checking' | 'ready' | 'failed'; problem: string | null; made_at: string; version: string };
export type Backups = {
  backups: Backup[];
  making: boolean;
  next_run_at: string | null;
  last_failure: { at: string; reason: BackupReason; problem: string } | null;
  last_downloaded_at: string | null;
  /** The backup sent as a file, until it is restored. */
  file: Backup | null;
  restore: BackupRestore | null;
  location: BackupLocation | null;
  settings: BackupSettings | null;
};

export type BackupForm = { automatic: boolean; frequency: 'day' | 'week'; time: string; keep: string; folder: string; pictures: boolean; protected: boolean; password: string; again: string };

export const REASONS: Record<BackupReason, string> = {
  scheduled: 'Scheduled', manual: 'Made by hand', before_update: 'Before an update', before_restore: 'Before a restore',
};

const PROBLEMS: Record<string, string> = {
  disk_full: 'The disk is full. Free some space.',
  folder_missing: 'The backup folder isn’t there. Check that its disk is connected.',
  folder_not_writable: 'MUM can’t save files in the backup folder. Check who may write in it.',
  check_failed: 'The finished backup didn’t pass MUM’s check, so it wasn’t kept.',
  password_key_missing: 'backup.key is missing from MUM’s data folder, or was changed. Choose the backup password again below.',
};
const RESTORE_PROBLEMS: Record<string, string> = {
  newer_version: 'It was made by a newer version of MUM. Update MUM first, then restore it.',
  invalid: 'The file is damaged or incomplete. Nothing was changed.',
  disk_full: 'There isn’t enough space in MUM’s data folder to unpack it.',
};

export const backupProblem = (problem: string) => PROBLEMS[problem] ?? 'Something went wrong. MUM’s log may say more.';
export const restoreProblem = (problem: string | null) => RESTORE_PROBLEMS[problem ?? ''] ?? 'MUM couldn’t unpack it. MUM’s log may say more.';

/** What failed, as the title of the warning. */
export const failureTitle = (reason: BackupReason) => ({
  scheduled: 'The last scheduled backup failed',
  manual: 'The last backup failed',
  before_update: 'MUM updated without a backup first',
  before_restore: 'The backup wasn’t restored',
})[reason];

/** The backup as a job. Only the owner reads when it is set to run; others see the next time. */
export const backupJob = ({ settings, next_run_at, backups, last_failure }: Backups) => {
  const newest = backups.length ? backups[0].made_at : null;
  return {
    schedule: settings ? !settings.automatic ? 'Run now only' : `${settings.frequency === 'week' ? 'Every Monday' : 'Daily'} at ${settings.time}` : next_run_at ? 'Set by the owner' : 'Run now only',
    outcome: last_failure ? 'Failed' : newest ? 'Succeeded' : 'Never run',
    lastRun: last_failure?.at ?? newest,
  };
};

export const backupForm = (settings: BackupSettings, location: BackupLocation): BackupForm => ({
  automatic: settings.automatic, frequency: settings.frequency, time: settings.time, keep: String(settings.keep), folder: location.folder,
  pictures: settings.pictures, protected: settings.protected, password: '', again: '',
});

/** What is wrong with the form, by field. Empty when it can be saved. */
export function backupProblems(form: BackupForm, saved: BackupSettings): Partial<Record<'time' | 'password', string>> {
  const newPassword = form.protected && (!saved.protected || form.password !== '' || form.again !== '');
  return {
    ...(/^([01]\d|2[0-3]):[0-5]\d$/.test(form.time) ? {} : { time: 'Choose a time.' }),
    ...(!newPassword ? {} : [...form.password].length < 12 ? { password: 'Use at least 12 characters.' } : form.password !== form.again ? { password: 'The two passwords aren’t the same.' } : {}),
  };
}

export const backupPayload = (form: BackupForm, settings: BackupSettings, location: BackupLocation) => ({
  automatic: form.automatic, frequency: form.frequency, time: form.time, keep: Number(form.keep), pictures: form.pictures, protected: form.protected,
  ...(form.protected && form.password ? { password: form.password } : {}),
  // In Docker the folder is chosen in the compose file.
  ...(location.docker ? {} : { folder: form.folder.trim() }),
  revision: settings.revision,
});

type Answer = { data: Backups };
const send = (action: string, method: string, body?: unknown) =>
  requestJson<Answer>(`${BACKUPS_PATH}${action}`, { method, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });
const one = (id: string) => `/${encodeURIComponent(id)}`;

export const fetchBackups = (path = BACKUPS_PATH) => requestJson<Answer>(path);
export const makeBackup = () => send('', 'POST');
export const saveBackups = (body: ReturnType<typeof backupPayload>) => send('', 'PUT', body);
export const deleteBackup = (id: string) => send(one(id), 'DELETE');
export const restoreBackup = (id: string, currentPassword: string, backupPassword: string) =>
  send(`${one(id)}/restore`, 'POST', { current_password: currentPassword, ...(backupPassword ? { backup_password: backupPassword } : {}) });
export const cancelRestore = () => send('/restore', 'DELETE');

/** Sends a backup from this device, so it can be restored. */
export async function sendBackupFile(file: Blob) {
  // Renews an expired session first, so a large file is only sent once.
  await fetchBackups();
  return requestJson<Answer>(`${BACKUPS_PATH}/file`, { method: 'POST', body: file, headers: { 'Content-Type': 'application/octet-stream' }, retryAuthentication: false });
}

/** Lets the browser download a backup. It can be large, so it isn't read into the page. */
export async function downloadBackup(id: string, currentPassword: string): Promise<void> {
  const { data } = await requestJson<{ data: { download_url: string } }>(`${BACKUPS_PATH}${one(id)}/download`, { method: 'POST', body: JSON.stringify({ current_password: currentPassword }) });
  if (!data.download_url.startsWith(`${BACKUPS_PATH}/download/`)) throw new Error('The server returned an unexpected answer');
  const link = document.createElement('a');
  link.href = data.download_url;
  link.download = id;
  document.body.append(link);
  link.click();
  link.remove();
}
