import { useCallback, useEffect, useState } from 'react'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronDown, faCircleExclamation, faClockRotateLeft, faDatabase, faFileImport, type IconDefinition } from '@fortawesome/free-solid-svg-icons'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { useAccountDisplay } from '@/hooks/useAccountDisplay'
import { useAlerts } from '@/contexts'
import { scrollRowFade, useScrollRow } from '@/hooks/useScrollRow'
import { cn } from '@/lib/utils'
import {
  historyServiceName, importDaysAgo, importRunDuration, importRunMedia, importRunTitle, playHistorySummary, readHistoryImports, readPlayHistory, startPlayHistoryImport,
  type HistoryImportRun, type HistoryService, type PlayHistoryStatus,
} from '@/lib/playHistory'
import { ImportProgress, TautulliImportFooter, TautulliImportSection, useTautulliImport } from './TautulliImport'

type Section = 'import' | 'tautulli' | 'history'

const number = (n: number) => n.toLocaleString('en-US')

/**
 * A server's play history import, opened from its card on Media Servers, or
 * from its History page by those who can't open Media Servers: a
 * sidebar with the import itself, Tautulli for Plex, and every past run with
 * what it imported.
 */
export function HistoryImportDialog({ server, service, open, onOpenChange }: {
  server: { id: number; server_nickname: string }
  service: HistoryService
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const name = historyServiceName[service]
  const { display, formatTimestamp } = useImportDisplay()
  const { success, error: showError } = useAlerts()
  const [section, setSection] = useState<Section>('import')
  const sectionRow = useScrollRow('[aria-current=true]')
  const [status, setStatus] = useState<PlayHistoryStatus | null>(null)
  const [statusError, setStatusError] = useState<string | null>(null)
  const [starting, setStarting] = useState(false)
  const [run, setRun] = useState(0)
  const runs = useSWR(open ? ['play-history-imports', server.id] : null, () => readHistoryImports(server.id))
  const refreshRuns = runs.mutate
  const running = status?.state === 'running'

  // The status is read when the dialog opens and every 2 seconds while a run
  // is going; when it ends, the history is read again.
  useEffect(() => {
    if (!open) return
    let live = true
    let timer: ReturnType<typeof setTimeout> | undefined
    const load = async () => {
      try {
        const next = await readPlayHistory(server.id)
        if (!live) return
        setStatus(previous => {
          if (previous?.state === 'running' && next.state !== 'running') void refreshRuns()
          return next
        })
        setStatusError(null)
        if (next.state === 'running') timer = setTimeout(() => void load(), 2000)
      } catch {
        if (live) setStatusError('Play history status could not be read.')
      }
    }
    void load()
    return () => { live = false; if (timer) clearTimeout(timer) }
  }, [open, server.id, run, refreshRuns])

  const importStarted = useCallback(() => { setRun(n => n + 1); void refreshRuns() }, [refreshRuns])
  const tautulli = useTautulliImport({ server, open: open && section === 'tautulli', onImportStarted: importStarted })

  const startImport = async () => {
    if (starting || running) return
    setStarting(true)
    try {
      await startPlayHistoryImport(server.id)
      success(`Importing play history from ${server.server_nickname}.`)
      importStarted()
    } catch (err) {
      showError(err instanceof Error && err.message ? err.message : 'The import could not be started.')
    } finally {
      setStarting(false)
    }
  }

  const sections: { value: Section; label: string; icon: IconDefinition }[] = [
    { value: 'import', label: `Import from ${name}`, icon: faFileImport },
    ...(service === 'plex' ? [{ value: 'tautulli' as const, label: 'Import from Tautulli', icon: faDatabase }] : []),
    { value: 'history', label: 'Import history', icon: faClockRotateLeft },
  ]

  const footer = section === 'tautulli' ? <TautulliImportFooter tautulli={tautulli} running={running} onClose={() => onOpenChange(false)} /> : (
    <>
      <Button variant="outline" onClick={() => onOpenChange(false)}>Close</Button>
      {section === 'import' ? (
        <Button disabled={starting || running || !status} onClick={() => void startImport()}>
          {starting || running ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFileImport} />}
          {running ? 'Importing' : `Import from ${name}`}
        </Button>
      ) : null}
    </>
  )

  return (
    <ResponsiveDialog open={open} onOpenChange={onOpenChange} icon={faFileImport} title="Import play history" description={server.server_nickname}
      footer={footer} size="lg" contentClassName="flex h-[80vh] max-h-[80vh] flex-col">
      <div className="flex h-full min-h-0 flex-col gap-4 sm:flex-row sm:gap-6">
        <nav ref={sectionRow} aria-label="Import sections" className={cn('flex shrink-0 gap-1 overflow-x-auto rounded-lg bg-muted/20 p-2 sm:w-56 sm:flex-col sm:p-3', scrollRowFade)}>
          {sections.map(item => {
            const selected = item.value === section
            return (
              <button key={item.value} type="button" aria-current={selected ? 'true' : undefined} onClick={() => setSection(item.value)}
                className={cn('flex shrink-0 items-start gap-3 rounded-md px-3 py-2 text-left text-sm transition-colors sm:w-full',
                  selected ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground')}>
                <FontAwesomeIcon icon={item.icon} className={cn('mt-0.5 w-4 shrink-0', selected && 'text-primary')} />
                <span className="whitespace-nowrap sm:whitespace-normal">{item.label}</span>
              </button>
            )
          })}
        </nav>
        <div className="min-h-0 min-w-0 flex-1 overflow-y-auto pr-2">
          {section === 'import' ? (
            <Section title={`Import from ${name}`}>
              <p>
                Reads {server.server_nickname}&apos;s own play history so MUM&apos;s History, Last Streamed{service === 'plex' ? ' and purges' : ''} count plays from before MUM was watching.
                It only reads from {name}. Running it again adds only plays MUM doesn&apos;t have yet.
              </p>
              {status?.state === 'running' && !statusError ? <ImportProgress status={status} service={service} display={display} /> : <div className="rounded-lg border bg-muted/20 p-4">
                {statusError ? <p className="text-destructive">{statusError}</p>
                  : status ? <p>{playHistorySummary(status, service, display)}</p>
                    : <p className="flex items-center gap-2 text-muted-foreground"><Spinner className="size-4" />Reading the last import…</p>}
              </div>}
            </Section>
          ) : section === 'tautulli' ? (
            <Section title="Import from Tautulli">
              <TautulliImportSection tautulli={tautulli} status={status} lastRun={runs.data?.find(item => item.source === 'tautulli')} display={display} />
            </Section>
          ) : (
            <Section title="Import history">
              {runs.error ? <p className="text-destructive">The import history could not be read.</p>
                : !runs.data ? <p className="flex items-center gap-2 text-muted-foreground"><Spinner className="size-4" />Loading imports…</p>
                  : runs.data.length === 0 ? <p className="text-muted-foreground">{server.server_nickname} hasn&apos;t been imported yet.</p>
                    : (
                      <ul className="space-y-2">
                        {runs.data.map(item => <ImportRun key={item.id} run={item} service={service} formatTimestamp={formatTimestamp} />)}
                      </ul>
                    )}
            </Section>
          )}
        </div>
      </div>
    </ResponsiveDialog>
  )
}

function useImportDisplay() {
  const { current, formatTimestamp } = useAccountDisplay()
  return { display: current?.display, formatTimestamp }
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="space-y-3 text-sm">
      <h3 className="text-base font-semibold">{title}</h3>
      {children}
    </div>
  )
}

/** One past run: what it added and how long ago, opening to the details. */
function ImportRun({ run, service, formatTimestamp }: { run: HistoryImportRun; service: HistoryService; formatTimestamp: (value: string | null | undefined, style?: 'date' | 'datetime') => string }) {
  const [open, setOpen] = useState(false)
  const failed = run.state === 'failed' || run.state === 'stopped'
  const source = run.source === 'tautulli' ? 'Tautulli' : historyServiceName[service]
  const span = run.oldestPlay && run.newestPlay
    ? run.oldestPlay.slice(0, 10) === run.newestPlay.slice(0, 10) ? formatTimestamp(run.oldestPlay, 'date') : `${formatTimestamp(run.oldestPlay, 'date')} – ${formatTimestamp(run.newestPlay, 'date')}`
    : ''
  const details: [string, string][] = [
    ['Started', `${formatTimestamp(run.startedAt)}${run.startedBy ? ` by ${run.startedBy.name}` : ''}`],
    ['Took', importRunDuration(run)],
    ['Entries read', run.total ? `${number(run.read)} of ${number(run.total)}` : number(run.read)],
    ['Plays added', number(run.added)],
    ['Plays that gained details', run.updated ? number(run.updated) : ''],
    ['Plays from', span],
    ['Kinds', importRunMedia(run.media)],
    ['Accounts', run.added ? number(run.accounts) : ''],
    ['Already in MUM', run.alreadyStored ? number(run.alreadyStored) : ''],
    ['Already recorded by MUM', run.alreadyRecorded ? number(run.alreadyRecorded) : ''],
    ['From accounts MUM doesn’t know yet', run.unknownAccounts ? `${number(run.unknownAccounts)} play${run.unknownAccounts === 1 ? '' : 's'}` : ''],
  ]
  return (
    <li>
      <Collapsible open={open} onOpenChange={setOpen} className="overflow-hidden rounded-lg border">
        <CollapsibleTrigger className="flex w-full items-center gap-3 bg-muted/40 px-4 py-3 text-left transition-colors hover:bg-muted/70">
          <FontAwesomeIcon icon={failed ? faCircleExclamation : run.state === 'running' ? faClockRotateLeft : faFileImport} className={cn('size-4 shrink-0', failed ? 'text-destructive' : 'text-primary')} />
          <span className="min-w-0 flex-1">
            <span className="block truncate font-medium">{importRunTitle(run, service)}</span>
            <span className="block text-xs text-muted-foreground">From {source}</span>
          </span>
          <span className="shrink-0 text-xs text-muted-foreground" title={formatTimestamp(run.startedAt)}>{importDaysAgo(run.startedAt)}</span>
          <FontAwesomeIcon icon={faChevronDown} className={cn('size-3.5 shrink-0 text-muted-foreground transition-transform', open && 'rotate-180')} />
        </CollapsibleTrigger>
        <CollapsibleContent>
          <dl className="grid gap-x-6 gap-y-2 px-4 py-3 text-sm sm:grid-cols-[auto_1fr]">
            {details.filter(([, value]) => value).map(([label, value]) => (
              <div key={label} className="contents">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="font-medium">{value}</dd>
              </div>
            ))}
          </dl>
        </CollapsibleContent>
      </Collapsible>
    </li>
  )
}
