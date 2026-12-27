import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleCheck, faCircleExclamation, faDatabase, faMagnifyingGlass } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { useAlerts } from '@/contexts'
import type { DisplayValues } from '@/lib/accountDisplay'
import { importRunTitle, playHistorySummary, type HistoryImportRun, type HistoryService, type PlayHistoryStatus } from '@/lib/playHistory'
import {
  checkTautulliFile, connectTautulli, discardTautulliCheck, elapsed, importTautulliPlays, readTautulliCheck, tautulliFailure, tautulliFound, tautulliOutcome, tautulliStep, type TautulliCheck, type TautulliProgress,
} from '@/lib/tautulliImport'

type Way = 'connection' | 'file'

const formId = 'tautulli-import'

/**
 * The Tautulli part of a Plex server's import dialog: connect to Tautulli or
 * choose its database file, look at what importing would do, then import.
 */
export function useTautulliImport({ server, open, onImportStarted }: { server: { id: number; server_nickname: string }; open: boolean; onImportStarted: () => void }) {
  const { success, error: showError } = useAlerts()
  const [way, setWay] = useState<Way>('connection')
  const [address, setAddress] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [check, setCheck] = useState<TautulliCheck | null>(null)
  const [unread, setUnread] = useState(false)
  const [busy, setBusy] = useState<'check' | 'back' | 'import' | null>(null)
  const reading = check?.state === 'reading'
  const ready = check?.state === 'ready'

  // Read when the dialog opens, and every second while MUM reads a history,
  // also while a file is still being sent.
  const sending = busy === 'check'
  const acting = busy !== null && !sending
  useEffect(() => {
    if (!open || acting) return
    let live = true
    let timer: ReturnType<typeof setTimeout> | undefined
    const load = async () => {
      try {
        const next = await readTautulliCheck(server.id)
        if (!live) return
        setCheck(next)
        setUnread(false)
        if (next.state === 'reading' || sending) timer = setTimeout(() => void load(), 1000)
      } catch {
        if (!live) return
        setUnread(true)
        timer = setTimeout(() => void load(), 5000)
      }
    }
    void load()
    return () => { live = false; if (timer) clearTimeout(timer) }
  }, [open, acting, sending, server.id])

  // The key and file are only kept while they may be needed again.
  useEffect(() => { if (!open || ready) { setApiKey(''); setFile(null) } }, [open, ready])

  const act = async (kind: 'check' | 'back' | 'import', work: () => Promise<void>, failed: string) => {
    if (busy) return
    setBusy(kind)
    try {
      await work()
    } catch (err) {
      showError(err instanceof Error && err.message ? err.message : failed)
    } finally {
      setBusy(null)
    }
  }

  return {
    server, way, setWay, address, setAddress, apiKey, setApiKey, file, setFile, check, unread, busy, reading, ready,
    submit: () => void act('check', async () => {
      if (way === 'file' && !file) return
      setCheck(way === 'file' && file ? await checkTautulliFile(server.id, file) : await connectTautulli(server.id, address.trim(), apiKey.trim()))
    }, 'The history couldn’t be checked.'),
    back: () => void act('back', async () => setCheck(await discardTautulliCheck(server.id)), 'The check couldn’t be stopped.'),
    importPlays: () => void act('import', async () => {
      await importTautulliPlays(server.id)
      success(`Importing ${server.server_nickname}’s history from Tautulli.`)
      onImportStarted()
    }, 'The import could not be started.'),
  }
}

/** What a running import has read, with a bar once its size is known. */
export function ImportProgress({ status, service = 'plex', display }: { status: PlayHistoryStatus; service?: HistoryService; display: DisplayValues | undefined }) {
  return (
    <div className="space-y-3 rounded-lg border bg-muted/20 p-4">
      <p className="flex items-center gap-2" role="status"><Spinner className="size-4" />{playHistorySummary(status, service, display)}</p>
      {status.total > 0 && <Progress value={Math.min(100, status.read / status.total * 100)} aria-label="Import progress" />}
    </div>
  )
}

/** The step a check is on, its bar and how long it has been going. */
function CheckProgress({ progress, source }: { progress: TautulliProgress; source: TautulliCheck['source'] }) {
  const step = tautulliStep(progress, source)
  return (
    <>
      <div className="flex items-start justify-between gap-3">
        <p className="flex items-center gap-2 font-medium" role="status"><Spinner className="size-4" />{step.title}</p>
        <span className="shrink-0 tabular-nums text-muted-foreground" title="Time so far">{elapsed(progress.seconds)}</span>
      </div>
      {step.percent !== null && <Progress value={step.percent} aria-label={step.title} />}
      {step.detail && <p className="flex justify-between gap-3 tabular-nums text-muted-foreground"><span>{step.detail}</span>{step.percent !== null && <span>{step.percent}%</span>}</p>}
    </>
  )
}

type TautulliImport = ReturnType<typeof useTautulliImport>

export function TautulliImportSection({ tautulli, status, lastRun, display }: { tautulli: TautulliImport; status: PlayHistoryStatus | null; lastRun: HistoryImportRun | undefined; display: DisplayValues | undefined }) {
  const { server, way, check, reading, ready, busy, unread } = tautulli
  if (status?.state === 'running') {
    return <ImportProgress status={status} display={display} />
  }
  if (unread) return <p className="text-destructive">The Tautulli import could not be read. Trying again…</p>
  if (!check) return <p className="flex items-center gap-2 text-muted-foreground"><Spinner className="size-4" />Loading…</p>
  if (reading) {
    return (
      <div className="space-y-3 rounded-lg border bg-muted/20 p-4">
        {check.progress && <CheckProgress progress={check.progress} source={check.source} />}
        <p className="text-muted-foreground">
          {check.progress?.step === 'waiting' && check.source === 'connection' ? 'Tautulli makes a copy before it sends anything. That can take a few minutes, and it doesn’t say how far it is. ' : ''}
          You can close this and come back. Nothing is imported yet.
        </p>
      </div>
    )
  }
  if (ready && check.summary) {
    return (
      <div className="space-y-3 rounded-lg border bg-muted/20 p-4">
        <p className="font-medium">{tautulliFound(check.summary, display)}</p>
        <p className="flex items-start gap-2"><FontAwesomeIcon icon={faCircleCheck} className="mt-0.5 size-4 shrink-0 text-primary" />This Tautulli watched {server.server_nickname}.</p>
        <ul className="list-disc space-y-1 pl-5">
          {tautulliOutcome(check.summary, server.server_nickname).map(line => <li key={line}>{line}</li>)}
        </ul>
        {!check.summary.newPlays && !check.summary.updatedPlays && <p>MUM already has everything, so there is nothing to import.</p>}
      </div>
    )
  }
  return (
    <>
      <p>
        Adds the plays Tautulli recorded for {server.server_nickname}, with how long they lasted and what played them. MUM checks the history first and shows what it found before anything is imported.
      </p>
      {check.state === 'failed' && (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertDescription>{tautulliFailure(check.errorCode, server.server_nickname)}</AlertDescription>
        </Alert>
      )}
      <form id={formId} className="space-y-4" onSubmit={event => { event.preventDefault(); tautulli.submit() }}>
        <div className="flex flex-wrap gap-2" role="group" aria-label="Where the history comes from">
          {([['connection', 'Connect to Tautulli'], ['file', 'Choose a database file']] as const).map(([value, label]) => (
            <Button key={value} type="button" size="sm" variant={way === value ? 'default' : 'outline'} aria-pressed={way === value} disabled={busy !== null} onClick={() => tautulli.setWay(value)}>{label}</Button>
          ))}
        </div>
        {way === 'connection' ? (
          <>
            <div className="space-y-2">
              <Label htmlFor={`${formId}-address`}>Address</Label>
              <Input id={`${formId}-address`} type="url" maxLength={512} required placeholder="http://192.168.1.10:8181" value={tautulli.address} disabled={busy !== null} onChange={event => tautulli.setAddress(event.target.value)} />
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${formId}-key`}>API key</Label>
              <Input id={`${formId}-key`} type="password" autoComplete="off" maxLength={128} required value={tautulli.apiKey} disabled={busy !== null} onChange={event => tautulli.setApiKey(event.target.value)} />
              <p className="text-xs text-muted-foreground">In Tautulli: Settings → Web Interface. MUM uses it once and doesn’t save it.</p>
            </div>
          </>
        ) : (
          <div className="space-y-2">
            <Label htmlFor={`${formId}-file`}>Database file</Label>
            <Input id={`${formId}-file`} type="file" accept=".db,.zip" required disabled={busy !== null} onChange={event => tautulli.setFile(event.target.files?.[0] ?? null)} />
            <p className="text-xs text-muted-foreground">The newest backup from Tautulli’s backups folder (.zip or .db), or tautulli.db after Tautulli was stopped. MUM deletes its copy afterwards.</p>
          </div>
        )}
      </form>
      {lastRun && <p className="text-muted-foreground">Last import from Tautulli: {importRunTitle(lastRun, 'plex')}.</p>}
    </>
  )
}

/** The dialog's buttons for the Tautulli section. */
export function TautulliImportFooter({ tautulli, running, onClose }: { tautulli: TautulliImport; running: boolean; onClose: () => void }) {
  const { check, reading, ready, busy } = tautulli
  if (running) {
    return <><Button variant="outline" onClick={onClose}>Close</Button><Button disabled><Spinner className="size-4" />Importing</Button></>
  }
  if (ready) {
    const nothing = !check?.summary?.newPlays && !check?.summary?.updatedPlays
    return (
      <>
        <Button variant="outline" disabled={busy !== null} onClick={tautulli.back}>Back</Button>
        <Button disabled={busy !== null || nothing} onClick={tautulli.importPlays}>{busy === 'import' ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faDatabase} />}Import plays</Button>
      </>
    )
  }
  return (
    <>
      {reading ? <Button variant="outline" disabled={busy !== null} onClick={tautulli.back}>Stop</Button> : <Button variant="outline" onClick={onClose}>Close</Button>}
      <Button type="submit" form={formId} disabled={!check || reading || busy !== null}>
        {reading || busy === 'check' ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faMagnifyingGlass} />}
        {reading ? 'Checking' : busy === 'check' ? tautulli.way === 'file' ? 'Sending the file' : 'Checking' : 'Check'}
      </Button>
    </>
  )
}
