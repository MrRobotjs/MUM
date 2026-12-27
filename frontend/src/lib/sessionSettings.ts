import { requestJson } from '../util/apiClient';

/** A sign-in ends after idleDays without use, and maxDays after it began however active it is. */
export type SessionSettings = { idleDays: number; maxDays: number };
type Answer = { data: { session_idle_days: number; session_max_days: number } };

const fromAnswer = ({ data }: Answer): SessionSettings => ({ idleDays: data.session_idle_days, maxDays: data.session_max_days });

export const getSessionSettings = async () => fromAnswer(await requestJson<Answer>('/api/settings/sessions'));
export const saveSessionSettings = async ({ idleDays, maxDays }: SessionSettings) =>
  fromAnswer(await requestJson<Answer>('/api/settings/sessions', { method: 'PUT', body: JSON.stringify({ session_idle_days: idleDays, session_max_days: maxDays }) }));

/** What is wrong with the lengths as entered, or null. */
export function sessionLengthProblem({ idleDays, maxDays }: SessionSettings): string | null {
  if (!Number.isInteger(idleDays) || idleDays < 1 || idleDays > 90) return 'Use 1 to 90 whole days for inactivity.';
  if (!Number.isInteger(maxDays) || maxDays < 1 || maxDays > 365) return 'Use 1 to 365 whole days for the maximum length.';
  return idleDays > maxDays ? 'The inactivity limit can’t be longer than the maximum length.' : null;
}
