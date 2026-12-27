import { useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faTerminal } from '@fortawesome/free-solid-svg-icons';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../ui/card';
import { Label } from '../ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { useAlerts } from '../../contexts';
import type { RuntimeInfo } from '../../lib/runtimeInfo';
import { requestJson } from '../../util/apiClient';
import { FixedBy } from './FixedSettingNote';

const LEVELS: { value: RuntimeInfo['log_level']; label: string }[] = [
  { value: 'debug', label: 'Debug (everything)' },
  { value: 'info', label: 'Info (normal)' },
  { value: 'warn', label: 'Warnings and errors' },
  { value: 'error', label: 'Errors only' },
];

/** How much MUM writes to its window or the Docker log. A choice applies at once. */
export function LogLevelCard({ level, fixedBy, refresh }: { level: RuntimeInfo['log_level']; fixedBy: string | null; refresh: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts();
  const [saving, setSaving] = useState(false);
  const save = async (next: string) => {
    setSaving(true);
    try {
      await requestJson('/api/settings/log-level', { method: 'PUT', body: JSON.stringify({ log_level: next }) });
      await refresh();
      success('Log level changed');
    } catch (err) {
      showError(`Couldn’t change the log level: ${(err as Error).message}`);
    } finally {
      setSaving(false);
    }
  };
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faTerminal} className="size-5 text-primary" />
          </div>
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Log</CardTitle>
            <CardDescription>What MUM writes to its window or the Docker log</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent>
        <div className="max-w-md space-y-2">
          <Label htmlFor="log_level">Log Level</Label>
          <Select value={level} onValueChange={(next) => void save(next)} disabled={saving || fixedBy !== null}>
            <SelectTrigger id="log_level" className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>{LEVELS.map(({ value, label }) => <SelectItem key={value} value={value}>{label}</SelectItem>)}</SelectContent>
          </Select>
          {fixedBy ? <FixedBy source={fixedBy} /> : <p className="text-xs text-muted-foreground">Use Debug while you look for a problem, then go back to Info. It changes right away.</p>}
        </div>
      </CardContent>
    </Card>
  );
}
