import { useMemo, useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import {
  faBolt, faChevronDown, faCircleCheck, faCircleXmark, faClock, faCode, faEnvelopeOpen, faEye, faFilter, faFlag, faFont, faForward, faGear, faListCheck, faPaperPlane, faPause, faPlay, faPlus, faRotateLeft, faServer, faStop,
  faThumbsDown, faThumbsUp, faTrash, faTriangleExclamation, faXmark,
} from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmAction } from '../users/AccountSettings'
import { SwitchRow } from '../common/SwitchRow'
import { ParametersDialog } from './ParametersDialog'
import { TextPreviewDialog } from './TextPreviewDialog'
import { DestinationServersPicker, ReachTags, choiceReportsPlayback, serviceLabel, triggerReach, typeReach, typeReportsPlayback, type ServerChoice } from './DestinationServersPicker'
import { useAlerts } from '../../contexts'
import { useDiscoverFeature } from '../../hooks/useDiscoverFeature'
import { useUnsavedWarning } from '@/hooks/useUnsavedWarning'
import { useMediaQuery } from '../../store/mediaQueryStore'
import { requestJson } from '../../util/apiClient'
import { cn } from '@/lib/utils'
import { SearchInput } from '@/components/common/SearchInput'
import {
  OPERATOR_LABELS, destinationDraft, destinationPayload, createDestination, deleteDestination, draftProblems, duplicateDraft, hasProblems, insertParameter, newDestinationDraft, saveDestination, testDestination, triggerText,
  type InfoCard, type PosterSize, type TitleLink, type DestinationCondition, type DestinationDraft, type DestinationServer, type ConditionField, type ConditionOperator, type Destination, type DestinationSettings, type NotificationParameter, type NotificationTrigger,
} from '../../lib/destinations'

export type DestinationSection = 'configuration' | 'triggers' | 'conditions' | 'text' | 'test'

const SECTIONS: { value: DestinationSection; label: string; hint: string; icon: typeof faGear }[] = [
  { value: 'configuration', label: 'Configuration', hint: 'Where messages go and how they look', icon: faGear },
  { value: 'triggers', label: 'Triggers', hint: 'Which events post a message', icon: faBolt },
  { value: 'conditions', label: 'Conditions', hint: 'Only post events that match', icon: faFilter },
  { value: 'text', label: 'Text', hint: 'The title and message for each trigger', icon: faFont },
  { value: 'test', label: 'Test', hint: 'Send a sample message', icon: faPaperPlane },
]

/** Which sections differ from what's saved, for the dots beside them. */
function changedSections(draft: DestinationDraft, saved: DestinationDraft, triggers: NotificationTrigger[]): DestinationSection[] {
  const now = destinationPayload(draft, triggers), was = destinationPayload(saved, triggers)
  const same = (keys: (keyof typeof now)[]) => keys.every((key) => JSON.stringify(now[key]) === JSON.stringify(was[key]))
  const out: DestinationSection[] = []
  if (!same(['name', 'enabled', 'webhook_url', 'username', 'avatar_url', 'colour', 'poster', 'summary', 'title_link'])) out.push('configuration')
  if (JSON.stringify(now.triggers.map((t) => t.trigger)) !== JSON.stringify(was.triggers.map((t) => t.trigger)) || !same(['all_servers', 'service_types', 'servers'])) out.push('triggers')
  if (!same(['conditions', 'match_all'])) out.push('conditions')
  // Every trigger's text is compared, on or off, so turning one on or off
  // doesn't mark its text as changed.
  const text = (form: DestinationDraft) => JSON.stringify(triggers.map((t) => triggerText(form, t)))
  if (text(draft) !== text(saved)) out.push('text')
  return out
}

/**
 * The editor for one notification destination, built like Edit Users: sections in a
 * sidebar on a wide screen and in a dropdown on a phone. All sections save
 * together; closing with unsaved changes is held until they're saved or reset.
 * With a source destination, it adds a copy of that destination using its saved webhook.
 */
export function DestinationEditor({ open, destination, source = null, settings, onClose, onSaved }: {
  open: boolean
  destination: Destination | null // null adds a new destination
  source?: Destination | null // the destination a new one copies
  settings: DestinationSettings
  onClose: () => void
  onSaved: () => Promise<unknown>
}) {
  const { triggers, conditionFields } = settings
  const copyOf = destination ? null : source
  const saved = useMemo(() => (destination ? destinationDraft(destination, triggers) : copyOf ? duplicateDraft(copyOf, triggers) : newDestinationDraft(triggers)), [destination, copyOf, triggers])
  const hasWebhook = (destination ?? copyOf)?.hasWebhook ?? false
  const [draft, setDraft] = useState<DestinationDraft>(saved)
  const [section, setSection] = useState<DestinationSection>('configuration')
  const [busy, setBusy] = useState<'save' | 'delete' | null>(null)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const desktop = useMediaQuery('(min-width: 1024px)')
  const { success, error: showError } = useAlerts()

  const changed = changedSections(draft, saved, triggers)
  const dirty = !destination || changed.length > 0
  const problems = draftProblems(draft, triggers, conditionFields, hasWebhook)
  const anchor = useRef<HTMLDivElement>(null)
  const dialogTarget = useMemo(() => ({ get current() { return anchor.current?.closest<HTMLElement>('[role="dialog"]') ?? null } }), [])
  const { warning: closeWarning, warn: warnClose } = useUnsavedWarning(changed.length > 0, dialogTarget)

  const update = (patch: Partial<DestinationDraft>) => setDraft((prev) => ({ ...prev, ...patch }))
  const requestClose = () => {
    if (busy) return
    if (changed.length > 0) warnClose()
    else onClose()
  }

  const save = async () => {
    if (busy || !dirty || hasProblems(problems)) return
    setBusy('save')
    try {
      if (destination) await saveDestination(destination.id, destination.revision, draft, triggers)
      else await createDestination(draft, triggers, copyOf?.hasWebhook ? copyOf.id : null)
      await onSaved()
      success(`${draft.name.trim()} saved.`)
      onClose()
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const remove = async () => {
    if (!destination || busy) return
    setBusy('delete')
    try {
      await deleteDestination(destination)
      await onSaved()
      success(`${destination.name} deleted.`)
      setConfirmDelete(false)
      onClose()
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const problemIn: Record<DestinationSection, boolean> = {
    configuration: Boolean(problems.name || problems.webhook || problems.username || problems.avatar || problems.colour),
    triggers: Boolean(problems.triggers || problems.servers),
    conditions: Boolean(problems.conditions),
    text: Object.keys(problems.text).length > 0,
    test: false,
  }
  const current = SECTIONS.find((s) => s.value === section)!
  const panel = (
    <div className="space-y-4">
      <div>
        <h4 className="flex items-center gap-2 text-lg font-medium"><FontAwesomeIcon icon={current.icon} className="text-sm text-primary" />{current.label}</h4>
        <p className="text-sm text-muted-foreground">{current.hint}</p>
      </div>
      <div className="rounded-lg border border-border bg-surface p-4">
        {section === 'configuration' ? <ConfigurationSection draft={draft} update={update} problems={problems} hasWebhook={hasWebhook} webhookFrom={copyOf?.hasWebhook ? copyOf.name : null} />
          : section === 'triggers' ? <TriggersSection draft={draft} update={update} triggers={triggers} servers={settings.servers} problem={problems.servers} />
          : section === 'conditions' ? <ConditionsSection draft={draft} update={update} fields={conditionFields} triggers={triggers} problem={problems.conditions} />
          : section === 'text' ? <TextSection draft={draft} update={update} triggers={triggers} parameters={settings.parameters} problems={problems.text} />
          : <TestSection draft={draft} triggers={triggers} destination={destination ?? (copyOf?.hasWebhook ? copyOf : null)} blocked={problemIn.configuration} />}
      </div>
    </div>
  )

  const sectionMark = (value: DestinationSection, label: string) => problemIn[value]
    ? <span className="ml-auto mt-1 size-2 shrink-0 rounded-full bg-destructive" aria-label={`${label} needs attention`} />
    : changed.includes(value) ? <span className="ml-auto mt-1 size-2 shrink-0 rounded-full bg-primary" aria-label={`${label} has unsaved changes`} /> : null

  const body = desktop ? (
    <div className="flex h-full min-h-0 gap-6">
      <nav aria-label="Destination sections" className="w-56 shrink-0 space-y-1 overflow-y-auto rounded-lg bg-muted/20 p-3">
        {SECTIONS.map((item) => {
          const selected = item.value === section
          return (
            <div key={item.value}>
              {item.value === 'test' && <div className="my-2 border-t border-border" />}
              <button
                type="button"
                aria-current={selected ? 'true' : undefined}
                onClick={() => setSection(item.value)}
                className={cn('flex w-full items-start gap-3 rounded-md px-3 py-2 text-left text-sm transition-colors',
                  selected ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground')}
              >
                <FontAwesomeIcon icon={item.icon} className={cn('mt-0.5 w-4 shrink-0', selected && 'text-primary')} />
                <span className="min-w-0">{item.label}</span>
                {sectionMark(item.value, item.label)}
              </button>
            </div>
          )
        })}
      </nav>
      <div className="min-h-0 min-w-0 flex-1 overflow-y-auto pr-2">{panel}</div>
    </div>
  ) : (
    <div className="space-y-6 py-4">
      <div className="space-y-2">
        <Label htmlFor="destination-section"><FontAwesomeIcon icon={faListCheck} className="mr-2 text-sm text-primary" />Section</Label>
        <Select value={section} onValueChange={(value) => setSection(value as DestinationSection)}>
          <SelectTrigger id="destination-section" className="h-11"><SelectValue /></SelectTrigger>
          <SelectContent>
            {SECTIONS.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                <FontAwesomeIcon icon={item.icon} className="mr-2" />{item.label}{problemIn[item.value] ? ' · needs attention' : ''}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {panel}
    </div>
  )

  const showWarning = changed.length > 0
  const footer = [
    destination && <Button key="delete" type="button" variant="ghost" className="mr-auto text-destructive hover:text-destructive" disabled={busy !== null} onClick={() => setConfirmDelete(true)}><FontAwesomeIcon icon={faTrash} />Delete</Button>,
    showWarning && <span key="message" role="status" className={cn('self-center text-sm font-medium', closeWarning && 'text-destructive', !destination && 'mr-auto')}>{closeWarning ? 'Save or reset your changes before closing.' : 'Careful — you have unsaved changes!'}</span>,
    showWarning
      ? <Button key="reset" type="button" variant="ghost" disabled={busy !== null} onClick={() => setDraft(saved)}>Reset</Button>
      : <Button key="cancel" type="button" variant="outline" disabled={busy !== null} onClick={requestClose}>Cancel</Button>,
    <Button key="save" type="button" disabled={busy !== null || !dirty || hasProblems(problems)} onClick={() => void save()}>{busy === 'save' ? 'Saving…' : destination ? 'Save' : 'Add destination'}</Button>,
  ]

  return (
    <>
      <ResponsiveDialog
        open={open}
        onOpenChange={(value) => { if (!value) requestClose() }}
        title={
          <div className="flex items-center gap-3">
            <div className="flex size-9 items-center justify-center rounded-full bg-indigo-500/15"><FontAwesomeIcon icon={faDiscord} className="text-indigo-500" /></div>
            <span className="truncate">{destination ? destination.name : 'New Discord destination'}</span>
          </div>
        }
        description={destination ? `Edit the ${destination.name} destination.` : copyOf ? `Add a copy of ${copyOf.name}.` : 'Add a Discord destination.'}
        footer={footer}
        size="lg"
        contentClassName="flex h-[85vh] max-h-[85vh] flex-col"
        headerClassName="-mx-6 -mt-6 rounded-t-lg border-b border-border bg-surface-raised px-6 py-3 [&>p]:sr-only"
        footerClassName={`-mx-6 -mb-6 rounded-b-lg border-t px-6 py-3 transition-colors ${closeWarning ? 'border-destructive bg-destructive/10' : 'border-border bg-surface-raised'}`}
        bodyClassName={desktop ? 'min-h-0 max-h-none flex-1 overflow-hidden' : 'min-h-0 max-h-none flex-1 overflow-y-auto pt-2'}
      >
        <div ref={anchor} className="contents">{body}</div>
      </ResponsiveDialog>
      {destination && (
        <ConfirmAction open={confirmDelete} onOpenChange={setConfirmDelete} title={`Delete ${destination.name}?`} confirmLabel={busy === 'delete' ? 'Deleting…' : 'Delete destination'} busy={busy === 'delete'} destructive onConfirm={() => void remove()}>
          <p>The destination and any messages still waiting to be sent are removed. Discord keeps the messages already posted.</p>
        </ConfirmAction>
      )}
    </>
  )
}

type SectionProps = { draft: DestinationDraft; update: (patch: Partial<DestinationDraft>) => void }

function FieldError({ text }: { text?: string }) {
  return text ? <p className="text-sm text-destructive">{text}</p> : null
}

export function ConfigurationSection({ draft, update, problems, hasWebhook, webhookFrom = null }: SectionProps & {
  problems: ReturnType<typeof draftProblems>
  hasWebhook: boolean
  webhookFrom?: string | null // a copy uses this destination's saved webhook
}) {
  const swatch = /^#[0-9A-Fa-f]{6}$/.test(draft.colour.trim()) ? draft.colour.trim() : '#000000'
  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-0.5">
          <Label htmlFor="destination-enabled">On</Label>
          <p className="text-sm text-muted-foreground">A destination that’s off posts nothing and drops messages still waiting.</p>
        </div>
        <Switch id="destination-enabled" checked={draft.enabled} onCheckedChange={(enabled) => update({ enabled })} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="destination-name">Name</Label>
        <Input id="destination-name" maxLength={80} value={draft.name} onChange={(e) => update({ name: e.target.value })} aria-invalid={Boolean(problems.name)} />
        <FieldError text={problems.name} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="destination-webhook">Webhook URL</Label>
        <Input
          id="destination-webhook"
          type="password"
          autoComplete="off"
          spellCheck={false}
          placeholder={hasWebhook ? 'A webhook is saved; paste a new URL to replace it' : 'https://discord.com/api/webhooks/…'}
          value={draft.webhookUrl}
          onChange={(e) => update({ webhookUrl: e.target.value })}
          aria-invalid={Boolean(problems.webhook)}
        />
        {problems.webhook ? <FieldError text={problems.webhook} /> : webhookFrom && !draft.webhookUrl.trim() ? (
          <p className="text-sm text-muted-foreground">Uses the webhook saved on {webhookFrom}. Paste a new URL to post somewhere else.</p>
        ) : (
          <p className="text-sm text-muted-foreground">In Discord, open the channel’s settings, go to Integrations → Webhooks, create a webhook and copy its URL. MUM never shows it again after it’s saved.</p>
        )}
      </div>
      <div className="grid gap-5 sm:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor="destination-username">Name in Discord</Label>
          <Input id="destination-username" maxLength={80} placeholder="The webhook’s own name" value={draft.username} onChange={(e) => update({ username: e.target.value })} aria-invalid={Boolean(problems.username)} />
          <FieldError text={problems.username} />
        </div>
        <div className="space-y-2">
          <Label htmlFor="destination-colour">Colour</Label>
          <div className="flex items-center gap-2">
            <input type="color" aria-label="Pick a colour" value={swatch.toLowerCase()} onChange={(e) => update({ colour: e.target.value.toUpperCase() })} className="h-9 w-11 shrink-0 cursor-pointer rounded-md border bg-transparent p-1" />
            <Input id="destination-colour" maxLength={7} value={draft.colour} onChange={(e) => update({ colour: e.target.value })} aria-invalid={Boolean(problems.colour)} />
          </div>
          <FieldError text={problems.colour} />
        </div>
      </div>
      <div className="space-y-2">
        <Label htmlFor="destination-avatar">Avatar URL</Label>
        <Input id="destination-avatar" type="url" placeholder="The webhook’s own picture" value={draft.avatarUrl} onChange={(e) => update({ avatarUrl: e.target.value })} aria-invalid={Boolean(problems.avatar)} />
        <FieldError text={problems.avatar} />
      </div>
      <InfoCardFields card={draft} update={update} />
    </div>
  )
}

/** What messages about a title show: its poster, summary and links. */
function InfoCardFields({ card, update }: { card: InfoCard; update: (patch: Partial<InfoCard>) => void }) {
  return (
    <fieldset className="space-y-5 border-t border-border pt-5">
      <legend className="sr-only">Info card</legend>
      <div className="space-y-0.5">
        <p className="text-sm font-medium" aria-hidden="true">Info card</p>
        <p className="text-sm text-muted-foreground">What playback, request and issue messages show about the title. Posters and title pages come from TMDB, or MusicBrainz for music, never from your servers.</p>
      </div>
      <div className="grid gap-5 sm:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor="destination-poster">Poster</Label>
          <Select value={card.poster} onValueChange={(value) => update({ poster: value as PosterSize })}>
            <SelectTrigger id="destination-poster" className="h-9 w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="off">Off</SelectItem>
              <SelectItem value="small">Small, beside the text</SelectItem>
              <SelectItem value="large">Large, under the text</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-2">
          <Label htmlFor="destination-title-link">Title link</Label>
          <Select value={card.titleLink} onValueChange={(value) => update({ titleLink: value as TitleLink })}>
            <SelectTrigger id="destination-title-link" className="h-9 w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="none">None</SelectItem>
              <SelectItem value="info">TMDB or MusicBrainz page</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-0.5">
          <Label htmlFor="destination-summary">Summary</Label>
          <p className="text-sm text-muted-foreground">A short description under the message, with a View Details link.</p>
        </div>
        <Switch id="destination-summary" checked={card.summary} onCheckedChange={(summary) => update({ summary })} />
      </div>
    </fieldset>
  )
}

export function TriggersSection({ draft, update, triggers, servers, problem }: SectionProps & { triggers: NotificationTrigger[]; servers: DestinationServer[]; problem?: string }) {
  const { requests } = useDiscoverFeature()
  const choice: ServerChoice = { allServers: draft.allServers, serviceTypes: draft.serviceTypes, servers: draft.servers }
  // The open type narrows the list to what it can send and its tags to its
  // own servers; ticked triggers still apply to every chosen server.
  const [viewing, setViewing] = useState('')
  // When nothing chosen reports playback, there are no playback triggers.
  const playback = choiceReportsPlayback(servers, choice)
  const typePlayback = !viewing || typeReportsPlayback(servers, viewing)
  const offered = triggers.filter((t) => (playback && typePlayback) || t.servers !== 'playback')
  const groups = [...new Set(offered.map((t) => t.group))]
  const toggle = (id: string, on: boolean) => update({ triggers: on ? [...draft.triggers, id] : draft.triggers.filter((t) => t !== id) })
  const choose = (next: ServerChoice) => {
    const keep = choiceReportsPlayback(servers, next)
    update({ ...next, triggers: keep ? draft.triggers : draft.triggers.filter((id) => triggers.find((t) => t.id === id)?.servers !== 'playback') })
  }
  const chosen = triggerReach('any', servers, choice)
  const note = draft.allServers ? 'Every server, including ones you add later.'
    : `Only events from ${chosen.sources.map((s) => s.label).join(', ')}. Click a chosen one again to remove it. Requests and invitations aren’t tied to a server.`
  return (
    <div className="space-y-6">
      <div className="space-y-2 border-b border-border pb-5">
        <p className="text-sm font-medium">Servers</p>
        {servers.length === 0 ? <p className="text-sm text-muted-foreground">No media servers yet. Playback and server events come from the servers on Media Servers.</p> : (
          <DestinationServersPicker servers={servers} value={choice} onChange={choose} viewing={viewing} onView={setViewing} />
        )}
        {problem ? <FieldError text={problem} /> : <p className="text-sm text-muted-foreground">{note}</p>}
        {!playback ? <p className="text-sm text-muted-foreground">None of the chosen servers report playback, so there are no playback triggers.</p>
          : !typePlayback ? <p className="text-sm text-muted-foreground">{serviceLabel(viewing)} doesn’t report playback, so its playback triggers aren’t shown.</p> : null}
        {viewing ? <p className="text-sm text-muted-foreground">Showing what {serviceLabel(viewing)} can send. Ticked triggers apply to every chosen server; close {serviceLabel(viewing)} to see them all.</p> : null}
      </div>
      {groups.map((group) => (
        <fieldset key={group} className="space-y-3">
          <legend className="mb-3 text-sm font-medium">{group}</legend>
          {group === 'Requests' && !requests ? <p className="text-sm text-muted-foreground">Turn on requests in Settings → Discover to get these.</p> : null}
          {offered.filter((t) => t.group === group).map((t) => {
            const reach = triggerReach(t.servers, servers, choice)
            const shown = viewing ? typeReach(t.servers, servers, choice, viewing) : reach
            const checked = draft.triggers.includes(t.id)
            return (
              <div key={t.id} className={cn('flex items-start gap-3', shown.off && 'opacity-60')}>
                <Checkbox id={`trigger-${t.id}`} checked={checked} disabled={reach.off && !checked} onCheckedChange={(on) => toggle(t.id, on === true)} className="mt-0.5" />
                <div className="min-w-0 flex-1 space-y-0.5">
                  <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                    <Label htmlFor={`trigger-${t.id}`}>{t.label}</Label>
                    <ReachTags reach={shown} kind={t.servers} />
                  </div>
                  {t.note ? <p className="text-sm text-muted-foreground">{t.note}</p> : null}
                </div>
              </div>
            )
          })}
        </fieldset>
      ))}
    </div>
  )
}

type PersonOption = { uuid: string; name: string }

/** Finds a person by name for a User condition. */
function PersonPicker({ value, label, onPick }: { value: string; label: string | null; onPick: (uuid: string, name: string) => void }) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<PersonOption[] | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  const sequence = useRef(0)
  const search = async (text: string) => {
    setQuery(text)
    const turn = ++sequence.current
    if (text.trim().length < 1) { setResults(null); return }
    try {
      const params = new URLSearchParams({ search: text.trim(), people: 'true', page: '1', page_size: '8' })
      const body = await requestJson<{ data: Array<{ uuid: string; display_name?: string; username?: string }> }>(`/api/users?${params}`)
      if (turn !== sequence.current) return
      setProblem(null)
      setResults((Array.isArray(body.data) ? body.data : []).filter((u) => typeof u?.uuid === 'string').map((u) => ({ uuid: u.uuid, name: u.display_name || u.username || u.uuid })))
    } catch (err) {
      if (turn === sequence.current) setProblem((err as Error).message)
    }
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type="button" variant="outline" className={cn('h-9 w-full justify-start truncate font-normal', !value && 'text-muted-foreground')}>
          {value ? label ?? 'An account that no longer exists' : 'Choose a person…'}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-72 space-y-2 p-2">
        <SearchInput autoFocus placeholder="Search by name" value={query} onChange={(text) => void search(text)} aria-label="Search people" />
        {problem ? <p className="px-1 text-sm text-destructive">{problem}</p> : null}
        <div className="max-h-60 overflow-y-auto">
          {results?.length === 0 ? <p className="px-1 py-2 text-sm text-muted-foreground">No one matches.</p> : null}
          {results?.map((person) => (
            <button key={person.uuid} type="button" onClick={() => { onPick(person.uuid, person.name); setOpen(false) }} className="flex w-full rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted">
              <span className="truncate">{person.name}</span>
            </button>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  )
}

function ConditionValue({ condition, field, change }: { condition: DestinationCondition; field: ConditionField | undefined; change: (patch: Partial<DestinationCondition>) => void }) {
  if (field?.id === 'user') return <PersonPicker value={condition.value} label={condition.label} onPick={(value, label) => change({ value, label })} />
  if (field?.options) {
    return (
      <Select value={condition.value || undefined} onValueChange={(value) => change({ value })}>
        <SelectTrigger aria-label={field.label} className="h-9 w-full"><SelectValue placeholder="Choose…" /></SelectTrigger>
        <SelectContent>{field.options.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}</SelectContent>
      </Select>
    )
  }
  return <Input aria-label={field?.label ?? 'Value'} maxLength={256} placeholder="Library name" value={condition.value} onChange={(e) => change({ value: e.target.value })} className="h-9" />
}

export function ConditionsSection({ draft, update, fields, triggers, problem }: SectionProps & { fields: ConditionField[]; triggers: NotificationTrigger[]; problem?: string }) {
  const setRow = (index: number, patch: Partial<DestinationCondition>) => update({ conditions: draft.conditions.map((c, i) => (i === index ? { ...c, ...patch } : c)) })
  const appliesTo = (field: string) => {
    const groups = [...new Set(triggers.filter((t) => t.fields.includes(field)).map((t) => t.group))]
    return groups.length ? `Applies to ${groups.join(', ')}` : ''
  }
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">With no conditions, every event from the chosen triggers is posted. A condition is skipped for events that don’t have its detail.</p>
      {draft.conditions.length > 1 ? (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <span>Post when</span>
          <Select value={draft.matchAll ? 'all' : 'any'} onValueChange={(value) => update({ matchAll: value === 'all' })}>
            <SelectTrigger aria-label="Match" className="h-9 w-24"><SelectValue /></SelectTrigger>
            <SelectContent><SelectItem value="all">all</SelectItem><SelectItem value="any">any</SelectItem></SelectContent>
          </Select>
          <span>of these match</span>
        </div>
      ) : null}
      <ul className="space-y-3">
        {draft.conditions.map((condition, index) => {
          const field = fields.find((f) => f.id === condition.field)
          const operators: ConditionOperator[] = field?.text ? ['is', 'is_not', 'contains'] : ['is', 'is_not']
          return (
            <li key={index} className="grid gap-2 rounded-lg border border-border p-3 sm:grid-cols-[10rem_7rem_1fr_auto] sm:items-start sm:border-0 sm:p-0">
              <div className="space-y-1">
                <Select value={condition.field} onValueChange={(value) => setRow(index, { field: value, operator: 'is', value: '', label: null })}>
                  <SelectTrigger aria-label="Detail" className="h-9 w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>{fields.map((f) => <SelectItem key={f.id} value={f.id}>{f.label}</SelectItem>)}</SelectContent>
                </Select>
                <p className="text-xs text-muted-foreground">{appliesTo(condition.field)}</p>
              </div>
              <Select value={condition.operator} onValueChange={(value) => setRow(index, { operator: value as ConditionOperator })}>
                <SelectTrigger aria-label="Operator" className="h-9 w-full"><SelectValue /></SelectTrigger>
                <SelectContent>{operators.map((o) => <SelectItem key={o} value={o}>{OPERATOR_LABELS[o]}</SelectItem>)}</SelectContent>
              </Select>
              <ConditionValue condition={condition} field={field} change={(patch) => setRow(index, patch)} />
              <Button type="button" variant="ghost" size="icon" aria-label="Remove condition" onClick={() => update({ conditions: draft.conditions.filter((_, i) => i !== index) })}>
                <FontAwesomeIcon icon={faXmark} />
              </Button>
            </li>
          )
        })}
      </ul>
      <FieldError text={problem} />
      <Button type="button" variant="outline" disabled={draft.conditions.length >= 20 || fields.length === 0}
        onClick={() => update({ conditions: [...draft.conditions, { field: fields[0].id, operator: 'is', value: '', label: null }] })}>
        <FontAwesomeIcon icon={faPlus} />Add condition
      </Button>
    </div>
  )
}

const TRIGGER_ICONS: Record<string, typeof faGear> = {
  PLAYBACK_START: faPlay, PLAYBACK_STOP: faStop, PLAYBACK_PAUSE: faPause, PLAYBACK_RESUME: faForward,
  SERVER_DOWN: faCircleXmark, SERVER_UP: faServer,
  REQUEST_PENDING: faClock, REQUEST_APPROVED: faThumbsUp, REQUEST_DECLINED: faThumbsDown, REQUEST_AVAILABLE: faCircleCheck, REQUEST_FAILED: faTriangleExclamation,
  ISSUE_OPENED: faFlag, INVITATION_USED: faEnvelopeOpen,
}

export function TextSection({ draft, update, triggers, parameters, problems }: SectionProps & { triggers: NotificationTrigger[]; parameters: NotificationParameter[]; problems: Record<string, string> }) {
  const [showAll, setShowAll] = useState(false)
  const [opened, setOpened] = useState<string | null>(null)
  const [previewing, setPreviewing] = useState<NotificationTrigger | null>(null)
  const isOn = (t: NotificationTrigger) => draft.triggers.includes(t.id)
  // Text that stops the form saving is always listed, so it can be found.
  const listed = triggers.filter((t) => showAll || isOn(t) || problems[t.id])
  return (
    <div className="space-y-4">
      <SwitchRow id="text-show-all" label="Show all triggers" hint="Also list triggers that are off. Their text is saved and used once you turn them on." checked={showAll} onChange={setShowAll} />
      {listed.length === 0 ? <p className="text-sm text-muted-foreground">No triggers are on. Choose some in Triggers, or show all triggers to write their text first.</p> : (
        <ul className="divide-y divide-border overflow-hidden rounded-lg border border-border">
          {listed.map((t) => (
            <li key={t.id}>
              <Collapsible open={opened === t.id} onOpenChange={(open) => setOpened(open ? t.id : null)}>
                <CollapsibleTrigger className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-muted/60">
                  <FontAwesomeIcon icon={TRIGGER_ICONS[t.id] ?? faBolt} className={cn('w-4 shrink-0', isOn(t) ? 'text-primary' : 'text-muted-foreground')} />
                  <span className={cn('min-w-0 flex-1 font-medium', !isOn(t) && 'text-muted-foreground')}>{t.label}</span>
                  {problems[t.id] ? <span className="text-xs text-destructive">Needs attention</span> : null}
                  {isOn(t) ? null : <span className="text-xs text-muted-foreground">Off</span>}
                  <FontAwesomeIcon icon={faChevronDown} className={cn('shrink-0 text-xs text-muted-foreground transition-transform', opened === t.id && 'rotate-180')} />
                </CollapsibleTrigger>
                <CollapsibleContent className="border-t border-border bg-muted/20 p-4">
                  <TriggerTextFields trigger={t} parameters={parameters} text={draft.text[t.id]} problem={problems[t.id]} onChange={(text) => update({ text: { ...draft.text, [t.id]: text } })} onPreview={() => setPreviewing(t)} />
                </CollapsibleContent>
              </Collapsible>
            </li>
          ))}
        </ul>
      )}
      {previewing ? <TextPreviewDialog draft={draft} trigger={previewing} onClose={() => setPreviewing(null)} /> : null}
    </div>
  )
}

/** One trigger's title and message, with its parameters to pick from a list. */
export function TriggerTextFields({ trigger, parameters, text, problem, onChange, onPreview }: {
  trigger: NotificationTrigger
  parameters: NotificationParameter[]
  text: { title: string; message: string }
  problem?: string
  onChange: (text: { title: string; message: string }) => void
  onPreview: () => void
}) {
  const [choosing, setChoosing] = useState(false)
  const title = useRef<HTMLInputElement>(null)
  const message = useRef<HTMLTextAreaElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const lastField = useRef<'title' | 'message' | null>(null)
  // Where the cursor goes once the list has closed after a pick.
  const caretAfter = useRef<number | null>(null)
  // A parameter goes in at the cursor of the field last used, or at the end
  // of the message when neither has been.
  const insert = (name: string) => {
    const which = lastField.current ?? 'message'
    const element = lastField.current === 'title' ? title.current : lastField.current ? message.current : null
    const next = insertParameter(text[which], name, element?.selectionStart ?? undefined, element?.selectionEnd ?? undefined)
    caretAfter.current = next.caret
    onChange({ ...text, [which]: next.text })
    setChoosing(false)
  }
  const returnFocus = (event: Event) => {
    event.preventDefault()
    const caret = caretAfter.current
    caretAfter.current = null
    if (caret === null) return button.current?.focus()
    const element = lastField.current === 'title' ? title.current : message.current
    element?.focus()
    element?.setSelectionRange(caret, caret)
  }
  const isDefault = text.title === trigger.defaultTitle && text.message === trigger.defaultMessage
  return (
    <div className="space-y-5">
      <div className="space-y-2">
        <Label htmlFor={`title-${trigger.id}`}>Title</Label>
        <Input id={`title-${trigger.id}`} ref={title} maxLength={256} value={text.title} onFocus={() => { lastField.current = 'title' }} onChange={(e) => onChange({ ...text, title: e.target.value })} />
      </div>
      <div className="space-y-2">
        <Label htmlFor={`message-${trigger.id}`}>Message</Label>
        <Textarea id={`message-${trigger.id}`} ref={message} rows={4} maxLength={4096} value={text.message} onFocus={() => { lastField.current = 'message' }} onChange={(e) => onChange({ ...text, message: e.target.value })} />
      </div>
      <FieldError text={problem} />
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" size="sm" disabled={isDefault} onClick={() => onChange({ title: trigger.defaultTitle, message: trigger.defaultMessage })}><FontAwesomeIcon icon={faRotateLeft} />Default</Button>
        <Button type="button" variant="outline" size="sm" onClick={onPreview}><FontAwesomeIcon icon={faEye} />Preview</Button>
        <Button ref={button} type="button" variant="outline" size="sm" onClick={() => setChoosing(true)}><FontAwesomeIcon icon={faCode} />Parameters</Button>
      </div>
      <ParametersDialog open={choosing} onOpenChange={setChoosing} parameters={parameters} trigger={trigger} onPick={insert} onCloseAutoFocus={returnFocus} />
    </div>
  )
}

export function TestSection({ draft, triggers, destination, blocked }: { draft: DestinationDraft; triggers: NotificationTrigger[]; destination: Destination | null; blocked: boolean }) {
  const { success, error: showError } = useAlerts()
  const choices = triggers.filter((t) => draft.triggers.includes(t.id))
  const options = choices.length ? choices : triggers
  const [picked, setPicked] = useState('')
  const [sending, setSending] = useState(false)
  const trigger = options.find((t) => t.id === picked) ?? options[0]
  const webhook = draft.webhookUrl.trim() !== '' || Boolean(destination?.hasWebhook)
  const send = async () => {
    if (sending || !trigger) return
    setSending(true)
    try {
      await testDestination(draft, trigger, destination?.id ?? null)
      success('Test message sent. Check the Discord channel.')
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setSending(false)
    }
  }
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">Sends one message with sample details, using what’s filled in now, even before it’s saved.</p>
      <div className="space-y-2">
        <Label htmlFor="test-trigger">Trigger</Label>
        <Select value={trigger?.id} onValueChange={setPicked}>
          <SelectTrigger id="test-trigger" className="h-9 w-full sm:w-72"><SelectValue /></SelectTrigger>
          <SelectContent>{options.map((t) => <SelectItem key={t.id} value={t.id}>{t.label}</SelectItem>)}</SelectContent>
        </Select>
      </div>
      {!webhook ? <p className="text-sm text-destructive">Add a webhook URL in Configuration to send a test.</p>
        : blocked ? <p className="text-sm text-destructive">Fix the problems in Configuration to send a test.</p> : null}
      <Button type="button" disabled={sending || !webhook || blocked || !trigger} onClick={() => void send()}>
        <FontAwesomeIcon icon={faPaperPlane} />{sending ? 'Sending…' : 'Send test'}
      </Button>
    </div>
  )
}
