import { useState } from 'react'
import { useNavigate, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faCircleExclamation, faClockRotateLeft, faHourglassHalf, faMagnifyingGlass, faPen, faPlus, faServer, faSliders, faTrash } from '@fortawesome/free-solid-svg-icons'
import { useArrServers } from '../hooks/useArrServers'
import { useKeepSearching } from '../hooks/useKeepSearching'
import { useStuckDownloads } from '../hooks/useStuckDownloads'
import { useAccountDisplay } from '../hooks/useAccountDisplay'
import { useAlerts } from '../contexts'
import { ARR_APPS, MINIMUM_AVAILABILITY, SERIES_TYPES, arrOpenURL, deleteArrServer, isArrKind, type ArrKind, type ArrServer } from '../lib/arrServers'
import { KEEP_SEARCHING_STATES, RUN_OUTCOMES, describeKeepSearching, searchNow, type KeepSearching } from '../lib/keepSearching'
import { STUCK_RUN_OUTCOMES, STUCK_STATES, checkStuckNow, describeStuckDownloads, type StuckDownloads } from '../lib/stuckDownloads'
import { appPaths } from '../router/appLinks'
import { ARR_LOOK } from '../components/discover/RequestServers'
import { ArrServerDialog } from '../components/discover/ArrServerDialog'
import { KeepSearchingDialog } from '../components/discover/KeepSearchingDialog'
import { StuckDownloadsDialog } from '../components/discover/StuckDownloadsDialog'
import { ConfirmAction, SettingIcon, TabHeading } from '../components/users/AccountSettings'
import { Row } from '../components/library/LibraryOverview'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Spinner } from '@/components/ui/spinner'

/**
 * Settings → Discover → Radarr or Sonarr: its servers, each with its
 * address, version and the defaults MUM uses when adding a title, and Add,
 * Edit and Remove, its Keep searching schedule with the latest runs, and its
 * Stuck downloads check.
 */
export const AdminSettingsArrServersPage = () => {
  const { kind } = useParams({ strict: false }) as { kind?: string }
  const navigate = useNavigate()
  const { success, error: showError } = useAlerts()
  const { servers, loading, error, refresh } = useArrServers()
  const [editing, setEditing] = useState<ArrServer | 'new' | null>(null)
  const [removing, setRemoving] = useState<ArrServer | null>(null)
  const [busy, setBusy] = useState(false)
  const { searches, error: searchError, refresh: refreshSearches } = useKeepSearching()
  const { formatRelative, formatTimestamp } = useAccountDisplay()
  const [tuning, setTuning] = useState<ArrServer | null>(null)
  const [starting, setStarting] = useState<number | null>(null)
  const { stuck, error: stuckError, refresh: refreshStuck } = useStuckDownloads()
  const [checking, setChecking] = useState<ArrServer | null>(null)
  const [checkingNow, setCheckingNow] = useState<number | null>(null)

  if (!isArrKind(kind)) {
    return (
      <Alert variant="destructive">
        <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
        <AlertTitle>Unknown app</AlertTitle>
        <AlertDescription>Choose Radarr or Sonarr from Settings → Discover.</AlertDescription>
      </Alert>
    )
  }
  const app = ARR_APPS[kind]
  const own = servers.filter((s) => s.kind === kind)
  const label = (options: readonly { value: string; label: string }[], value: string | null) => options.find((o) => o.value === value)?.label ?? value ?? ''

  const remove = async () => {
    if (!removing) return
    const server = removing
    setBusy(true)
    try {
      await deleteArrServer(server)
      success(`${server.name} removed.`)
      await refresh()
    } catch (err) {
      showError(`Couldn’t remove ${server.name}: ${(err as Error).message}`)
    } finally {
      // The dialog closes either way so the reason shows; nothing is retried.
      setRemoving(null)
      setBusy(false)
    }
  }

  const searchOf = (server: ArrServer) => searches.find((s) => s.server_id === server.id)
  const stuckOf = (server: ArrServer) => stuck.find((s) => s.server_id === server.id)

  const startSearch = async (server: ArrServer, search: KeepSearching) => {
    setStarting(server.id)
    try {
      await searchNow(search)
      success(`${server.name} will search shortly.`)
    } catch (err) {
      showError(`Couldn’t start a search on ${server.name}: ${(err as Error).message}`)
    } finally {
      setStarting(null)
      void refreshSearches()
    }
  }

  const checkNow = async (server: ArrServer, view: StuckDownloads) => {
    setCheckingNow(server.id)
    try {
      await checkStuckNow(view)
      success(`${server.name} will check its downloads shortly.`)
    } catch (err) {
      showError(`Couldn’t start a check on ${server.name}: ${(err as Error).message}`)
    } finally {
      setCheckingNow(null)
      void refreshStuck()
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center">
        <Button variant="ghost" size="sm" onClick={() => navigate({ to: appPaths.discoverSettings })}>
          <FontAwesomeIcon icon={faArrowLeft} className="mr-2 size-4" />
          Back to Discover
        </Button>
      </div>

      <div className="flex items-center gap-3">
        <SettingIcon className={ARR_LOOK[kind].tint}><FontAwesomeIcon icon={ARR_LOOK[kind].icon} /></SettingIcon>
        <div>
          <h1 className="text-2xl font-bold">{app.name}</h1>
          <p className="text-sm text-muted-foreground">MUM sends approved {app.item} requests here and keeps {app.name} searching for what’s missing. Only {app.name} {kind === 'radarr' ? '5' : '4'} and newer are supported.</p>
        </div>
      </div>

      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-start justify-between gap-4">
            <TabHeading icon={faServer} title="Servers"
              description={own.length ? `${own.length} server${own.length === 1 ? '' : 's'} · ${own.filter((s) => s.enabled).length} on` : `No ${app.name} servers yet`} />
            <Button size="sm" onClick={() => setEditing('new')}><FontAwesomeIcon icon={faPlus} />Add server</Button>
          </div>
        </CardHeader>
        <CardContent>
          {error ? (
            <Alert variant="destructive">
              <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
              <AlertTitle>Failed to load servers</AlertTitle>
              <AlertDescription>{(error as Error).message}</AlertDescription>
            </Alert>
          ) : loading && !own.length ? (
            <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading servers…</div>
          ) : own.length === 0 ? (
            <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">
              Add a {app.name} server so requests for {app.media} have somewhere to go.
            </div>
          ) : (
            <div className="grid gap-4 lg:grid-cols-2">
              {own.map((server) => (
                <div key={server.id} className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
                  <div className="flex items-start justify-between gap-4">
                    <div className="min-w-0">
                      <h3 className="truncate font-semibold">{server.name}</h3>
                      <p className="truncate text-sm text-muted-foreground">{server.is_4k ? (server.is_default ? 'Default 4K server' : '4K server') : (server.is_default ? 'Default server' : 'Not the default')}</p>
                    </div>
                    <span className={server.enabled ? 'shrink-0 text-sm' : 'shrink-0 text-sm text-muted-foreground'}>{server.enabled ? 'On' : 'Off'}</span>
                  </div>
                  <div className="space-y-2 text-sm">
                    <Row label="Address"><a className="text-primary underline-offset-4 hover:underline wrap-break-word" href={arrOpenURL(server)} target="_blank" rel="noopener noreferrer">{arrOpenURL(server)}</a></Row>
                    <Row label="Version">{server.version}</Row>
                    <Row label="Root folder">{server.root_folder}</Row>
                    {kind === 'radarr'
                      ? <Row label="Minimum availability">{label(MINIMUM_AVAILABILITY, server.minimum_availability)}</Row>
                      : <Row label="Series type">{label(SERIES_TYPES, server.series_type)}{server.season_folders ? ' · season folders' : ''}</Row>}
                    <Row label="Search when added">{server.search_on_add ? 'Yes' : 'No'}</Row>
                    <Row label="Tag requests">{server.tag_requests ? 'Yes' : 'No'}</Row>
                  </div>
                  <KeepSearchingSummary kind={kind} search={searchOf(server)} failed={searchError !== undefined} formatRelative={formatRelative} formatTimestamp={formatTimestamp} />
                  <StuckDownloadsSummary stuck={stuckOf(server)} failed={stuckError !== undefined} formatRelative={formatRelative} formatTimestamp={formatTimestamp} />
                  <div className="flex flex-wrap gap-2">
                    <Button size="sm" variant="outline" onClick={() => setEditing(server)}><FontAwesomeIcon icon={faPen} />Edit</Button>
                    <Button size="sm" variant="outline" onClick={() => setTuning(server)} disabled={!searchOf(server)}><FontAwesomeIcon icon={faSliders} />Keep searching</Button>
                    <Button size="sm" variant="outline" onClick={() => { const search = searchOf(server); if (search) void startSearch(server, search) }}
                      disabled={searchOf(server)?.state !== 'scheduled' || starting === server.id}>
                      {starting === server.id ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faMagnifyingGlass} />}Search now
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => setChecking(server)} disabled={!stuckOf(server)}><FontAwesomeIcon icon={faHourglassHalf} />Stuck downloads</Button>
                    <Button size="sm" variant="outline" onClick={() => { const view = stuckOf(server); if (view) void checkNow(server, view) }}
                      disabled={stuckOf(server)?.state !== 'scheduled' || checkingNow === server.id}>
                      {checkingNow === server.id ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faClockRotateLeft} />}Check now
                    </Button>
                    <Button size="sm" variant="ghost" className="text-destructive" onClick={() => setRemoving(server)} disabled={busy}><FontAwesomeIcon icon={faTrash} />Remove</Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <ArrServerDialog kind={kind} open={editing !== null} onOpenChange={(open) => { if (!open) setEditing(null) }}
        server={editing && editing !== 'new' ? editing : undefined} others={own.filter((s) => editing === 'new' || s.id !== editing?.id)} onSaved={() => void refresh()} />

      {tuning ? (
        <KeepSearchingDialog kind={kind} server={tuning} search={searchOf(tuning)} open onOpenChange={(open) => { if (!open) setTuning(null) }} onSaved={() => void refreshSearches()} />
      ) : null}

      {checking ? (
        <StuckDownloadsDialog kind={kind} server={checking} stuck={stuckOf(checking)} open onOpenChange={(open) => { if (!open) setChecking(null) }} onSaved={() => void refreshStuck()} />
      ) : null}

      <ConfirmAction open={removing !== null} onOpenChange={(open) => { if (!open) setRemoving(null) }} title={`Remove ${removing?.name ?? 'server'}?`}
        confirmLabel="Remove server" destructive busy={busy} onConfirm={() => void remove()}>
        <p>MUM stops using this server and forgets its API key. Nothing changes on {app.name} itself.{removing?.is_default && own.length > 1 ? ' Another server becomes the default.' : ''}</p>
      </ConfirmAction>
    </div>
  )
}

/** A server's Keep searching state, what each run does and the latest runs. */
const KeepSearchingSummary = ({ kind, search, failed, formatRelative, formatTimestamp }: {
  kind: ArrKind
  search: KeepSearching | undefined
  failed: boolean
  formatRelative: (value: string) => string
  formatTimestamp: (value: string) => string
}) => {
  if (!search) {
    return <p className="text-sm text-muted-foreground">{failed ? 'Couldn’t load Keep searching.' : 'Loading Keep searching…'}</p>
  }
  const last = search.runs[0]
  return (
    <div className="space-y-2 border-t border-border/70 pt-4 text-sm">
      <Row label="Keep searching">{KEEP_SEARCHING_STATES[search.state]}</Row>
      {search.enabled ? <Row label="Each run">{describeKeepSearching(kind, search)}</Row> : null}
      {search.next_run_at && search.state === 'scheduled' ? <Row label="Next run">{formatTimestamp(search.next_run_at)}</Row> : null}
      {last ? (
        <Row label="Last run">
          {RUN_OUTCOMES[last.code]} · {formatRelative(last.finished_at)}
          {last.message ? <span className="block text-xs text-muted-foreground">{last.message}</span> : null}
          {last.titles.length ? <span className="block text-xs text-muted-foreground wrap-break-word">{last.titles.join(', ')}</span> : null}
        </Row>
      ) : null}
      <Row label="Searches, last 24 hours">{search.searches_24h}</Row>
    </div>
  )
}

/** A server's Stuck downloads state, what each check does and the latest check. */
const StuckDownloadsSummary = ({ stuck, failed, formatRelative, formatTimestamp }: {
  stuck: StuckDownloads | undefined
  failed: boolean
  formatRelative: (value: string) => string
  formatTimestamp: (value: string) => string
}) => {
  if (!stuck) {
    return <p className="text-sm text-muted-foreground">{failed ? 'Couldn’t load Stuck downloads.' : 'Loading Stuck downloads…'}</p>
  }
  const last = stuck.runs[0]
  const struck = stuck.items.filter((i) => i.strikes > 0).length
  const failedImports = stuck.items.filter((i) => i.failed_import).length
  return (
    <div className="space-y-2 border-t border-border/70 pt-4 text-sm">
      <Row label="Stuck downloads">{STUCK_STATES[stuck.state]}{stuck.enabled && stuck.dry_run ? ' · dry run' : ''}</Row>
      {stuck.enabled ? <Row label="Each check">{describeStuckDownloads(stuck)}</Row> : null}
      {stuck.next_run_at && stuck.state === 'scheduled' ? <Row label="Next check">{formatTimestamp(stuck.next_run_at)}</Row> : null}
      {last ? (
        <Row label="Last check">
          {STUCK_RUN_OUTCOMES[last.code]} · {formatRelative(last.finished_at)}
          <span className="block text-xs text-muted-foreground">{last.checked} checked · {last.struck} stuck · {last.removed} removed</span>
          {last.message ? <span className="block text-xs text-muted-foreground">{last.message}</span> : null}
        </Row>
      ) : null}
      {struck || failedImports ? <Row label="Right now">{struck} stuck · {failedImports} failed import{failedImports === 1 ? '' : 's'}</Row> : null}
    </div>
  )
}

export default AdminSettingsArrServersPage
