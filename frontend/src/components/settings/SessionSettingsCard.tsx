import { useCallback, useEffect, useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faClock } from '@fortawesome/free-solid-svg-icons';
import { getSessionSettings, saveSessionSettings, sessionLengthProblem, type SessionSettings } from '../../lib/sessionSettings';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../ui/card';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { Spinner } from '../ui/spinner';

/** The session lengths as part of a page's form, like the sign-in settings. */
export const useSessionSettingsForm = (enabled = true) => {
  const [saved, setSaved] = useState<SessionSettings | null>(null);
  const [value, setValue] = useState<SessionSettings>({ idleDays: 7, maxDays: 30 });
  const [loadError, setLoadError] = useState<string | null>(null);

  useEffect(() => {
    if (!enabled) return;
    let current = true;
    getSessionSettings().then((settings) => {
      if (!current) return;
      setSaved(settings);
      setValue(settings);
    }, (err) => { if (current) setLoadError((err as Error).message); });
    return () => { current = false; };
  }, [enabled]);

  const changed = saved !== null && (value.idleDays !== saved.idleDays || value.maxDays !== saved.maxDays);
  const save = useCallback(async () => {
    const settings = await saveSessionSettings(value);
    setSaved(settings);
    setValue(settings);
  }, [value]);
  const reset = useCallback(() => { if (saved) setValue(saved); }, [saved]);

  return { saved, value, setValue, loadError, changed, problem: sessionLengthProblem(value), save, reset };
};

/** The Sessions card; its changes are saved by the page's save bar. */
export const SessionSettingsCard = ({ form, disabled }: { form: ReturnType<typeof useSessionSettingsForm>; disabled: boolean }) => {
  const { saved, value, setValue, loadError, problem } = form;
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faClock} className="size-5 text-primary" />
          </div>
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Sessions</CardTitle>
            <CardDescription>How long people stay signed in</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        {loadError ? (
          <p className="text-sm text-destructive">Failed to load the session settings: {loadError}</p>
        ) : saved === null ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading session settings...</div>
        ) : (
          <>
            <div className="grid gap-4 md:grid-cols-2">
              <div className="space-y-2">
                <Label htmlFor="session_idle_days">Sign out after inactivity (days)</Label>
                <Input id="session_idle_days" type="number" min={1} max={90} disabled={disabled} value={value.idleDays} onChange={(e) => setValue({ ...value, idleDays: Number(e.target.value) })} />
                <p className="text-xs text-muted-foreground">A device that isn’t used for this long is signed out. 1 to 90 days.</p>
              </div>
              <div className="space-y-2">
                <Label htmlFor="session_max_days">Maximum sign-in length (days)</Label>
                <Input id="session_max_days" type="number" min={1} max={365} disabled={disabled} value={value.maxDays} onChange={(e) => setValue({ ...value, maxDays: Number(e.target.value) })} />
                <p className="text-xs text-muted-foreground">Even an active device signs in again after this long. 1 to 365 days, and at least the inactivity limit.</p>
              </div>
            </div>
            {problem ? <p className="text-xs text-destructive">{problem}</p> : null}
            <p className="text-xs text-muted-foreground">
              Changes apply to devices already signed in. People can see and sign out their devices in Account Settings, and administrators can sign a user out from the user’s Settings tab.
            </p>
          </>
        )}
      </CardContent>
    </Card>
  );
};
