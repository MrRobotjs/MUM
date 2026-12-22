import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faCircleMinus, faGear } from '@fortawesome/free-solid-svg-icons'
import { useNavigate } from '@tanstack/react-router'
import { ARR_APPS, type ArrKind, type ArrServer } from '../../lib/arrServers'
import { appLinks } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Badge } from '@/components/ui/badge'
import { SettingIcon } from '../users/AccountSettings'
import { cn } from '@/lib/utils'

/**
 * Each app's icon and colour, used in Discover settings, the sidebar and its
 * page. disc: the icon's dark outline needs a light disc behind it to show on
 * a dark theme; Sonarr's icon has its own.
 */
export const ARR_LOOK: Record<ArrKind, { image: string; tint: string; disc: boolean }> = {
  radarr: { image: '/images/arr/radarr.png', tint: 'bg-amber-500/10 text-amber-500', disc: true },
  sonarr: { image: '/images/arr/sonarr.png', tint: 'bg-sky-500/10 text-sky-500', disc: false },
}

/** An app's own icon at the size className gives, the same in either theme. */
export const ArrMark = ({ kind, className }: { kind: ArrKind; className?: string }) =>
  ARR_LOOK[kind].disc ? (
    <span className={cn('inline-flex shrink-0 items-center justify-center rounded-full bg-[#ececec]', className)}>
      <img src={ARR_LOOK[kind].image} alt="" className="size-3/4 object-contain" />
    </span>
  ) : (
    <img src={ARR_LOOK[kind].image} alt="" className={cn('shrink-0 object-contain', className)} />
  )

export const ArrIcon = ({ kind }: { kind: ArrKind }) => (
  <SettingIcon className={ARR_LOOK[kind].tint}><ArrMark kind={kind} className="size-6" /></SettingIcon>
)

type Props = { kind: ArrKind; servers: ArrServer[]; loading: boolean; error?: unknown }

/**
 * Settings → Discover → Requests: the Radarr or Sonarr servers a request
 * type sends to, which one is the default, and the way into its settings.
 */
export const RequestServers = ({ kind, servers, loading, error }: Props) => {
  const navigate = useNavigate()
  const app = ARR_APPS[kind]
  const own = servers.filter((s) => s.kind === kind)
  const on = own.filter((s) => s.enabled)
  const summary = own.length === 0 ? 'Not set up' : `${own.length} server${own.length === 1 ? '' : 's'} · ${on.length} on`
  return (
    <div className="flex flex-wrap items-start gap-4 p-4 sm:flex-nowrap">
      <ArrIcon kind={kind} />
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <h3 className="font-semibold">{app.name}</h3>
          {loading || error ? null : <p className="text-sm text-muted-foreground">{summary}</p>}
        </div>
        {error ? (
          <p className="text-sm text-destructive">Couldn’t load {app.name} servers: {(error as Error).message}</p>
        ) : loading ? (
          <Skeleton className="h-5 w-40" />
        ) : own.length > 0 ? (
          <ul className="space-y-1 text-sm">
            {own.map((s) => (
              <li key={s.id} className={cn('flex items-center gap-2', !s.enabled && 'text-muted-foreground')}>
                <FontAwesomeIcon icon={s.enabled ? faCircleCheck : faCircleMinus} className={s.enabled ? 'h-3 w-3 text-primary' : 'h-3 w-3 opacity-50'} />
                <span className="truncate">{s.name}</span>
                {s.is_4k ? <Badge variant="secondary" className="px-1.5 py-0 text-[11px]">4K</Badge> : null}
                {s.is_default ? <span className="text-xs text-muted-foreground">Default</span> : null}
                <span className="sr-only">{s.enabled ? '(on)' : '(off)'}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-sm text-muted-foreground">Add a server to send approved {app.item} requests to {app.name} and keep it searching for what’s missing.</p>
        )}
      </div>
      <Button type="button" variant="outline" size="sm" className="basis-full sm:basis-auto" onClick={() => navigate(appLinks.arrServers(kind))}>
        <FontAwesomeIcon icon={faGear} />{own.length ? `Manage ${app.name}` : `Set up ${app.name}`}
      </Button>
    </div>
  )
}

export default RequestServers
