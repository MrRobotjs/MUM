import { useEffect, useId, useRef, useState } from 'react'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faCircleExclamation, faFileImport, faMagnifyingGlass } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Progress } from '@/components/ui/progress'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'
import { useAlerts } from '../../contexts/AlertContext'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useRefreshRequests } from '../../hooks/useRequests'
import { elapsed } from '../../lib/tautulliImport'
import {
  SEERR_IMPORT_PATH, checkSeerr, discardSeerrCheck, fetchSeerrImport, lastImportText, nobodyMatches, nobodyMatchesText, seerrFailure, seerrFound, seerrKinds, seerrMatched, seerrStep,
  skippedCounts, skippedReason, startSeerrImport, type SeerrChoice, type SeerrImport, type SeerrProgress, type SeerrSummary,
} from '../../lib/seerrImport'

const everything: SeerrChoice = { requests: true, issues: true, blockedTitles: true }
const chosenCount = (summary: SeerrSummary, choice: SeerrChoice) => seerrKinds(summary).reduce((sum, kind) => sum + (choice[kind.key] ? kind.new : 0), 0)

function ProgressBox({ progress, children }: { progress: SeerrProgress; children: React.ReactNode }) {
  const step = seerrStep(progress)
  return (
    <div className="space-y-3 rounded-lg border bg-muted/20 p-4">
      <div className="flex items-start justify-between gap-3">
        <p className="flex items-center gap-2 font-medium" role="status"><Spinner className="size-4" />{step.title}</p>
        <span className="shrink-0 tabular-nums text-muted-foreground" title="Time so far">{elapsed(progress.seconds)}</span>
      </div>
      {step.percent !== null && <Progress value={step.percent} aria-label={step.title} />}
      {step.percent !== null && <p className="flex justify-between gap-3 tabular-nums text-muted-foreground"><span>{step.detail}</span><span>{step.percent}%</span></p>}
      <p className="text-muted-foreground">{children}</p>
    </div>
  )
}

function Problem({ children }: { children: React.ReactNode }) {
  return (
    <Alert variant="destructive">
      <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
      <AlertDescription>{children}</AlertDescription>
    </Alert>
  )
}

/** What the check found: how much there is to add, and whose is left out. */
function Found({ summary, choice, onChoice, disabled }: { summary: SeerrSummary; choice: SeerrChoice; onChoice: (choice: SeerrChoice) => void; disabled: boolean }) {
  const { current } = useAccountDisplay()
  const id = useId()
  const skipped = summary.skippedPeople
  return (
    <>
      <p>{seerrFound(summary, current?.display)}</p>
      <div className="divide-y rounded-lg border" role="group" aria-label="What to import">
        {seerrKinds(summary).map(kind => (
          <div key={kind.key} className="flex items-start gap-3 px-4 py-3">
            <Checkbox id={`${id}-${kind.key}`} className="mt-0.5" checked={kind.new > 0 && choice[kind.key]} disabled={disabled || !kind.new} aria-describedby={kind.detail ? `${id}-${kind.key}-detail` : undefined}
              onCheckedChange={checked => onChoice({ ...choice, [kind.key]: checked === true })} />
            <div className="min-w-0 flex-1 space-y-1">
              <Label htmlFor={`${id}-${kind.key}`} className="flex cursor-pointer justify-between gap-3">
                <span>{kind.title}</span><span className="tabular-nums">{kind.new ? `${kind.new.toLocaleString('en-US')} to add` : 'Nothing to add'}</span>
              </Label>
              {kind.detail && <p id={`${id}-${kind.key}-detail`} className="text-xs text-muted-foreground">{kind.detail}</p>}
            </div>
          </div>
        ))}
      </div>
      {nobodyMatches(summary) && <Problem>{nobodyMatchesText(summary)}</Problem>}
      {summary.people > 0 && (
        <div className="divide-y rounded-lg border">
          <div className="space-y-1 px-4 py-3">
            <p><span className="font-medium">{seerrMatched(summary)}</span> <span className="text-muted-foreground">by their linked Plex, Jellyfin or Emby account</span></p>
            {skipped.length > 0 && <p className="text-xs text-status-warning">{skipped.length === 1 ? 'This person is' : 'These people are'} skipped. Link them to a MUM account and import again to add theirs.</p>}
          </div>
          {skipped.length > 0 && (
            <ul className="max-h-56 divide-y overflow-y-auto">
              {skipped.map((person, n) => (
                <li key={n} className="flex items-center gap-3 px-4 py-2.5">
                  <Avatar className="size-8"><AvatarFallback className="text-xs">{person.name.slice(0, 1).toUpperCase()}</AvatarFallback></Avatar>
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">{person.name}</p>
                    <p className="text-xs text-muted-foreground">{skippedReason(person)}</p>
                  </div>
                  <span className="shrink-0 text-right text-xs tabular-nums text-muted-foreground">{skippedCounts(person)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      {summary.leftOut > 0 && <p className="text-xs text-muted-foreground">{summary.leftOut.toLocaleString('en-US')} {summary.leftOut === 1 ? 'entry' : 'entries'} can’t be imported, such as requests for music or books.</p>}
      <p className="flex items-start gap-2 text-muted-foreground">
        <FontAwesomeIcon icon={faCircleCheck} className="mt-0.5 size-4 shrink-0 text-primary" />
        <span>
          Nothing is sent to your Arr apps, and nobody gets a notification.
          {summary.requests.pending > 0 && ` The ${summary.requests.pending === 1 ? 'pending request waits' : `${summary.requests.pending.toLocaleString('en-US')} pending requests wait`} for you on the Requests page.`}
          {summary.requests.failed > 0 && ' Approved requests your Arr apps don’t have count as failed; you can send them from the Requests page.'}
        </span>
      </p>
    </>
  )
}

function SeerrImportDialog({ open, onOpenChange, state, unread, onState }: { open: boolean; onOpenChange: (open: boolean) => void; state: SeerrImport | undefined; unread: boolean; onState: (next: SeerrImport) => void }) {
  const { error: showError } = useAlerts()
  const formId = useId()
  const [address, setAddress] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [choice, setChoice] = useState<SeerrChoice>(everything)
  const [busy, setBusy] = useState<'check' | 'back' | 'import' | null>(null)
  const ready = state?.state === 'ready' && state.summary
  const running = state?.state === 'reading' || state?.state === 'importing'
  const total = ready ? chosenCount(ready, choice) : 0

  // The key is only kept while it may be needed again.
  const done = !open || Boolean(ready)
  useEffect(() => { if (done) setApiKey('') }, [done])

  const act = async (kind: 'check' | 'back' | 'import', work: () => Promise<SeerrImport>, failed: string) => {
    if (busy) return
    setBusy(kind)
    try {
      onState(await work())
      if (kind === 'check') setChoice(everything)
    } catch (err) {
      showError(err instanceof Error && err.message ? err.message : failed)
    } finally {
      setBusy(null)
    }
  }
  const back = () => void act('back', discardSeerrCheck, 'The check couldn’t be stopped.')
  const close = <Button variant="outline" onClick={() => onOpenChange(false)}>Close</Button>

  const footer = ready ? (
    <>
      <Button variant="outline" disabled={busy !== null} onClick={back}>Back</Button>
      <Button disabled={busy !== null || !total} onClick={() => void act('import', () => startSeerrImport(choice), 'The import could not be started.')}>
        {busy === 'import' ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFileImport} />}{total ? `Import ${total.toLocaleString('en-US')}` : 'Import'}
      </Button>
    </>
  ) : state?.state === 'importing' ? (
    <>{close}<Button disabled><Spinner className="size-4" />Importing</Button></>
  ) : (
    <>
      {state?.state === 'reading' ? <Button variant="outline" disabled={busy !== null} onClick={back}>Stop</Button> : close}
      <Button type="submit" form={formId} disabled={!state || running || busy !== null}>
        {running || busy === 'check' ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faMagnifyingGlass} />}{running || busy === 'check' ? 'Checking' : 'Check'}
      </Button>
    </>
  )

  return (
    <ResponsiveDialog open={open} onOpenChange={onOpenChange} icon={faFileImport} title="Import from Seerr" description="Requests, issues and blocked titles" hideDescription size="md" footer={footer}>
      <div className="space-y-4 text-sm">
        {unread && !state ? <p className="text-destructive">The import could not be read. Trying again…</p>
          : !state ? <p className="flex items-center gap-2 text-muted-foreground"><Spinner className="size-4" />Loading…</p>
            : state.progress ? <ProgressBox progress={state.progress}>{state.state === 'importing' ? 'You can close this. The import goes on.' : 'You can close this and come back. Nothing is imported yet.'}</ProgressBox>
              : ready ? <Found summary={ready} choice={choice} onChoice={setChoice} disabled={busy !== null} />
                : (
                  <>
                    <p>Brings the requests, issues and blocked titles from Seerr into MUM. MUM checks first and shows what it found before anything is imported.</p>
                    {state.state === 'failed' && <Problem>{seerrFailure(state.errorCode)}</Problem>}
                    <form id={formId} className="space-y-4" onSubmit={event => { event.preventDefault(); void act('check', () => checkSeerr(address.trim(), apiKey.trim()), 'Seerr couldn’t be checked.') }}>
                      <div className="space-y-2">
                        <Label htmlFor={`${formId}-address`}>Address</Label>
                        <Input id={`${formId}-address`} type="url" maxLength={512} required placeholder="http://192.168.1.10:5055" value={address} disabled={busy !== null} onChange={event => setAddress(event.target.value)} />
                      </div>
                      <div className="space-y-2">
                        <Label htmlFor={`${formId}-key`}>API key</Label>
                        <Input id={`${formId}-key`} type="password" autoComplete="off" maxLength={256} required value={apiKey} disabled={busy !== null} onChange={event => setApiKey(event.target.value)} />
                        <p className="text-xs text-muted-foreground">In Seerr: Settings → General. MUM uses it once and doesn’t save it.</p>
                      </div>
                    </form>
                    <p className="text-xs text-muted-foreground">Works with Seerr, Overseerr and seerr-ng. From seerr-ng, movies and shows only.</p>
                  </>
                )}
      </div>
    </ResponsiveDialog>
  )
}

/** Settings → Discover: brings over what people requested in Seerr, Overseerr or seerr-ng. */
export function SeerrImportCard() {
  const { success, error: showError } = useAlerts()
  const { current } = useAccountDisplay()
  const refreshRequests = useRefreshRequests()
  const [open, setOpen] = useState(false)
  // Asked every second while something runs, also with the dialog closed.
  const { data, error, mutate } = useSWR(SEERR_IMPORT_PATH, fetchSeerrImport, { refreshInterval: latest => latest?.progress ? 1000 : 0 })
  const last = data?.lastImport

  const importing = data?.state === 'importing'
  const wasImporting = useRef(false)
  useEffect(() => {
    if (!data) return
    if (wasImporting.current && !importing) {
      setOpen(false)
      if (last?.state === 'completed') success('Imported from Seerr.')
      else showError('The import from Seerr stopped early. Import again to add the rest.')
      void refreshRequests()
    }
    wasImporting.current = importing
  }, [data, importing, last, success, showError, refreshRequests])

  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faFileImport} className="size-5 text-primary" />
          </div>
          <div className="min-w-0 flex-1">
            <CardTitle className="mb-1 text-xl font-semibold">Import from Seerr</CardTitle>
            <CardDescription>Bring over what people already requested in Seerr, Overseerr or seerr-ng</CardDescription>
          </div>
          <Button type="button" variant="outline" size="sm" className="basis-full sm:basis-auto" onClick={() => setOpen(true)}>
            {data?.progress && <Spinner className="size-4" />}{importing ? 'Importing' : data?.state === 'reading' ? 'Checking' : last ? 'Import again' : 'Import'}
          </Button>
        </div>
      </CardHeader>
      <CardContent className="space-y-2">
        {last && (
          <p className="flex items-start gap-2 text-sm">
            <FontAwesomeIcon icon={last.state === 'completed' ? faCircleCheck : faCircleExclamation} className={last.state === 'completed' ? 'mt-0.5 size-4 shrink-0 text-primary' : 'mt-0.5 size-4 shrink-0 text-status-warning'} />
            <span>{lastImportText(last, current?.display)}</span>
          </p>
        )}
        <p className="text-xs text-muted-foreground">Keeps the original dates and who asked. Importing again only adds what’s new.</p>
      </CardContent>
      <SeerrImportDialog open={open} onOpenChange={setOpen} state={data} unread={Boolean(error)} onState={next => void mutate(next, { revalidate: false })} />
    </Card>
  )
}
