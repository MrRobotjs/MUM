import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { ServiceIcon } from '@/components'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { LibraryAccessPicker, type PickerLibrary } from '../common/LibraryAccessPicker'
import { SwitchRow } from '../common/SwitchRow'
import { invitationServerLimits } from '../../lib/invitationConstraints'
import { liveTVServiceTypes, transcodePolicyServiceTypes } from '../../lib/invitations'
import { capacityTone, readMemberCapacity } from '../../lib/memberCapacity'
import { newPlanServer, type PlanServer, type PlanServerInfo } from '../../lib/plans'

// How many more people a server can take, or that it has no limit.
const Places = ({ server }: { server: PlanServerInfo }) => {
  if (!server.effective_active) return <span className="text-status-warning">Turned off</span>
  const capacity = readMemberCapacity(server.member_capacity)
  if (!capacity) return 'No member limit'
  const left = Math.max(capacity.limit - capacity.members, 0)
  return <span className={capacityTone(capacity.state)}>{left === 0 ? 'No places left' : `${left} ${left === 1 ? 'place' : 'places'} left`}</span>
}

/** What the plan gives on one server, by what its service can do. */
function ServerAccess({ server, given, libraries, onChange }: { server: PlanServerInfo; given: PlanServer; libraries: PickerLibrary[]; onChange: (given: PlanServer) => void }) {
  const kind = server.service_type.toLowerCase()
  if (kind === 'romm') return <p className="text-xs text-muted-foreground">RomM gives every platform, including ones added later, and downloads.</p>
  const id = (name: string) => `plan-server-${server.id}-${name}`
  // Libraries that are gone are dropped once the choice changes.
  const known = given.library_ids.filter((l) => libraries.some((o) => o.id === l))
  const pick = (library_ids: string[]) => onChange({ ...given, all_libraries: false, library_ids })
  return (
    <div className="space-y-4">
      {invitationServerLimits(kind).allLibraries ? (
        <SwitchRow id={id('all')} label="All libraries" hint="Includes libraries added later." checked={given.all_libraries} onChange={(all) => onChange({ ...given, all_libraries: all, library_ids: [] })} />
      ) : null}
      {given.all_libraries ? null : (
        <div className="space-y-3">
          <LibraryAccessPicker libraries={libraries} isSelected={(l) => given.library_ids.includes(l)} onToggle={(l) => pick(known.includes(l) ? known.filter((o) => o !== l) : [...known, l])}
            onAll={() => pick(libraries.map((l) => l.id))} onNone={() => pick([])} />
        </div>
      )}
      {kind === 'tofa' ? null : <SwitchRow id={id('downloads')} label="Allow downloads" hint="People can download media." checked={given.allow_downloads} onChange={(on) => onChange({ ...given, allow_downloads: on })} />}
      {liveTVServiceTypes.includes(kind) ? <SwitchRow id={id('live-tv')} label="Live TV" hint="People can watch Live TV." checked={given.allow_live_tv} onChange={(on) => onChange({ ...given, allow_live_tv: on })} /> : null}
      {transcodePolicyServiceTypes.includes(kind) ? (
        <SwitchRow id={id('4k')} label="Allow 4K transcoding" hint="Off, MUM stops streams that convert 4K. People can always play 4K at full quality from a library they have, so keep 4K in its own library."
          checked={given.allow_4k_transcode} onChange={(on) => onChange({ ...given, allow_4k_transcode: on })} />
      ) : null}
    </div>
  )
}

/** A switch for each media server, and for the ones in the plan what it gives there. */
export function PlanServersFields({ servers, libraries, given, onChange }: {
  servers: readonly PlanServerInfo[]
  libraries: ReadonlyMap<number, PickerLibrary[]>
  given: PlanServer[]
  onChange: (given: PlanServer[]) => void
}) {
  if (!servers.length) return <p className="text-sm text-muted-foreground">Add a media server in Settings first.</p>
  return (
    <ul className="divide-y">
      {servers.map((server) => {
        const current = given.find((s) => s.server_id === server.id)
        const id = `plan-server-${server.id}`
        return (
          <li key={server.id} className="space-y-4 py-4 first:pt-0 last:pb-0">
            <div className="flex items-center gap-3">
              <ServiceIcon serviceType={server.service_type} className="size-5 shrink-0" />
              <div className="min-w-0 flex-1">
                <Label htmlFor={id} className="cursor-pointer wrap-break-word">{server.server_nickname}</Label>
                <p className="text-xs text-muted-foreground"><Places server={server} /></p>
              </div>
              <Switch id={id} checked={Boolean(current)} disabled={!current && !server.effective_active}
                onCheckedChange={(on) => onChange(on ? [...given, newPlanServer(server)].sort((a, b) => a.server_id - b.server_id) : given.filter((s) => s.server_id !== server.id))} />
            </div>
            {current ? (
              <div className="rounded-lg border border-border/70 bg-muted/40 p-4">
                <ServerAccess server={server} given={current} libraries={libraries.get(server.id) ?? []} onChange={(next) => onChange(given.map((s) => (s.server_id === server.id ? next : s)))} />
              </div>
            ) : null}
          </li>
        )
      })}
    </ul>
  )
}

/** The warning a plan with a price and a Plex server needs accepted, once per plan. */
export const PlexTermsWarning = ({ checked, onChange }: { checked: boolean; onChange: (accepted: boolean) => void }) => (
  <Alert variant="warning">
    <FontAwesomeIcon icon={faTriangleExclamation} />
    <AlertTitle className="line-clamp-none">Charging for Plex can cost you your Plex account</AlertTitle>
    <AlertDescription>
      <p>Plex’s terms allow personal, non-commercial use only.</p>
      <label className="mt-2 flex cursor-pointer items-center gap-2 text-foreground">
        <Checkbox checked={checked} onCheckedChange={(on) => onChange(on === true)} />
        I understand and want to include Plex anyway
      </label>
    </AlertDescription>
  </Alert>
)
