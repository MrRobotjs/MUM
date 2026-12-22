import type { CSSProperties } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faDownload, faFilm, faHome, faTriangleExclamation, faTv, type IconDefinition } from '@fortawesome/free-solid-svg-icons';
import { Alert, AlertDescription, AlertTitle } from '../ui/alert';
import { Button } from '../ui/button';
import { Label } from '../ui/label';
import { Switch } from '../ui/switch';
import { Spinner } from '@/components/ui/spinner';
import { ChangedMark } from '@/components/common/ChangedMark';
import { ServerAccessCard } from './ServerAccessCard';
import { featureChanged, type FeatureChoices, type FeatureKey, type FeatureServer } from '../../lib/editFeatures';

const rows: Record<FeatureKey, { label: string; icon: IconDefinition; color: string; hint: string }> = {
  allow_downloads: { label: 'Allow Downloads', icon: faDownload, color: 'text-blue-400', hint: 'They can download media.' },
  allow_live_tv: { label: 'Live TV', icon: faTv, color: 'text-purple-400', hint: 'They can watch Live TV.' },
  plex_home: { label: 'Plex Home', icon: faHome, color: 'text-primary', hint: 'They are members of your Plex Home.' },
  allow_4k_transcode: { label: 'Allow 4K Transcode', icon: faFilm, color: 'text-primary', hint: 'When off, MUM stops a stream once if the server transcodes a 4K video. Direct play is never stopped.' },
};

/** The Features tab: one card per server with the switches that server can change. */
export function EditFeaturesSection({ servers, error, choices, onChoose, styleOf }: {
  servers: FeatureServer[] | null;
  error: string | null;
  choices: FeatureChoices;
  onChoose: (server: FeatureServer, key: FeatureKey, value: boolean | undefined) => void;
  styleOf: (server: FeatureServer) => CSSProperties | undefined;
}) {
  if (error) {
    return (
      <Alert variant="warning">
        <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
        <AlertTitle>Could not load the selected accounts</AlertTitle>
        <AlertDescription>{error}</AlertDescription>
      </Alert>
    );
  }
  if (!servers) return <div className="flex items-center justify-center py-6"><Spinner className="size-4" /></div>;
  if (!servers.length) {
    return (
      <div className="rounded-lg border border-border bg-muted/30 p-4 text-sm text-muted-foreground">
        None of the selected accounts are on servers with these settings.
      </div>
    );
  }
  return (
    <div className="space-y-4">
      {servers.map(server => {
        const chosen = choices[server.serverId] ?? {};
        const names = server.accounts.map(account => account.name);
        const accounts = server.accounts.map(account => ({ uuid: account.uuid, name: account.name, avatarUrl: account.avatarUrl, serviceType: account.serviceType }));
        return (
          <ServerAccessCard key={server.serverId} serviceType={server.serviceType} serverName={server.serverName} accounts={accounts} changed={featureChanged(choices, server)} style={styleOf(server)}>
            {names.length > 1 && (
              <p className="text-xs text-muted-foreground">
                A switch marked Mixed differs between them and changes nobody unless you flip it.
              </p>
            )}
            {server.settings.map(key => {
              const row = rows[key];
              const current = server.current[key];
              const value = chosen[key];
              const id = `feature-${server.serverId}-${key}`;
              const undecided = typeof current !== 'boolean';
              return (
                <div key={key} className="rounded-md border bg-background px-3 py-2">
                  <div className="flex items-center justify-between gap-3">
                    <Label htmlFor={id} className="flex cursor-pointer items-center gap-2 text-sm font-medium">
                      <FontAwesomeIcon icon={row.icon} className={row.color} />
                      {row.label}
                      {value !== undefined && <ChangedMark />}
                      {undecided && value === undefined && <span className="text-xs font-normal text-muted-foreground">{current === 'mixed' ? 'Mixed' : 'Unknown'}</span>}
                    </Label>
                    <div className="flex items-center gap-2">
                      {undecided && value !== undefined && (
                        <Button type="button" variant="ghost" size="sm" onClick={() => onChoose(server, key, undefined)}>Leave as is</Button>
                      )}
                      <Switch id={id} checked={value ?? current === true} onCheckedChange={checked => onChoose(server, key, checked === true)} />
                    </div>
                  </div>
                  <p className="mt-1 text-[11px] text-muted-foreground">{row.hint}</p>
                  {key === 'plex_home' && value === false && (
                    <p className="mt-1 text-[11px] text-destructive">Taking them out of Plex Home changes their Plex account: their Home profile and PIN go. They stay a friend with the same libraries.</p>
                  )}
                  {key === 'plex_home' && value === true && (
                    <p className="mt-1 text-[11px] text-muted-foreground">They get a Plex Home invitation to accept on plex.tv.</p>
                  )}
                </div>
              );
            })}
          </ServerAccessCard>
        );
      })}
    </div>
  );
}
