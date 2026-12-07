import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faCircleMinus, faFilm, faGear, faTv } from '@fortawesome/free-solid-svg-icons'
import { useNavigate } from '@tanstack/react-router'
import { ARR_APPS, type ArrKind, type ArrServer } from '../../lib/arrServers'
import { appLinks } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { SettingIcon } from '../users/AccountSettings'
import { cn } from '@/lib/utils'

/** Each app's icon and colour, used on its card and page. */
export const ARR_LOOK: Record<ArrKind, { icon: typeof faFilm; tint: string }> = {
  radarr: { icon: faFilm, tint: 'bg-amber-500/10 text-amber-500' },
  sonarr: { icon: faTv, tint: 'bg-sky-500/10 text-sky-500' },
}

/**
 * Radarr or Sonarr on the Integrations page: its servers, which one is the
 * default, and the way into its settings.
 */
export const ArrIntegrationCard = ({ kind, servers }: { kind: ArrKind; servers: ArrServer[] }) => {
  const navigate = useNavigate()
  const app = ARR_APPS[kind]
  const own = servers.filter((s) => s.kind === kind)
  const on = own.filter((s) => s.enabled)
  const summary = own.length === 0 ? 'Not set up' : `${own.length} server${own.length === 1 ? '' : 's'} · ${on.length} on`
  return (
    <Card className="h-full">
      <CardHeader>
        <div className="flex items-start justify-between gap-4">
          <div className="flex min-w-0 items-center gap-3">
            <SettingIcon className={ARR_LOOK[kind].tint}><FontAwesomeIcon icon={ARR_LOOK[kind].icon} /></SettingIcon>
            <div className="min-w-0">
              <h2 className="text-lg font-semibold">{app.name}</h2>
              <p className="truncate text-sm text-muted-foreground" title={summary}>{summary}</p>
            </div>
          </div>
          <span className={cn('shrink-0 text-sm', on.length ? 'text-foreground' : 'text-muted-foreground')}>{on.length ? 'On' : 'Off'}</span>
        </div>
      </CardHeader>
      <CardContent className="flex flex-1 flex-col gap-4">
        <p className="text-sm text-muted-foreground">Send approved {app.item} requests to {app.name} and keep it searching for what’s missing.</p>
        {own.length > 0 ? (
          <ul className="space-y-1 rounded-lg border border-border/70 bg-muted/40 p-4 text-sm">
            {own.map((s) => (
              <li key={s.id} className={cn('flex items-center gap-2', !s.enabled && 'text-muted-foreground')}>
                <FontAwesomeIcon icon={s.enabled ? faCircleCheck : faCircleMinus} className={s.enabled ? 'h-3 w-3 text-primary' : 'h-3 w-3 opacity-50'} />
                <span className="truncate">{s.name}</span>
                {s.is_default ? <span className="text-xs text-muted-foreground">Default</span> : null}
                <span className="sr-only">{s.enabled ? '(on)' : '(off)'}</span>
              </li>
            ))}
          </ul>
        ) : null}
        <div className="mt-auto flex flex-wrap gap-2">
          <Button size="sm" onClick={() => navigate(appLinks.arrServers(kind))}>
            <FontAwesomeIcon icon={faGear} />{own.length ? `Manage ${app.name}` : `Set up ${app.name}`}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}

export default ArrIntegrationCard
