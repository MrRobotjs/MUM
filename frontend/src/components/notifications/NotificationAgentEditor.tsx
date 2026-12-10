import { useMemo, useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import { faBolt, faFilter, faFont, faGear, faListCheck, faPaperPlane, faPlus, faTrash, faXmark } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmAction } from '../users/AccountSettings'
import { AgentServersPicker, ReachTags, choiceReportsPlayback, serviceLabel, triggerReach, typeReach, typeReportsPlayback, type ServerChoice } from './AgentServersPicker'
import { useAlerts } from '../../contexts'
import { useDiscoverFeature } from '../../hooks/useDiscoverFeature'
import { useUnsavedWarning } from '@/hooks/useUnsavedWarning'
import { useMediaQuery } from '../../store/mediaQueryStore'
import { requestJson } from '../../util/apiClient'
import { cn } from '@/lib/utils'
import {
  OPERATOR_LABELS, agentDraft, agentPayload, createAgent, deleteAgent, draftProblems, duplicateDraft, hasProblems, newAgentDraft, saveAgent, testAgent,
  type AgentCondition, type AgentDraft, type AgentServer, type ConditionField, type ConditionOperator, type NotificationAgent, type NotificationSettings, type NotificationTrigger,
} from '../../lib/notificationAgents'

export type AgentSection = 'configuration' | 'triggers' | 'conditions' | 'text' | 'test'

const SECTIONS: { value: AgentSection; label: string; hint: string; icon: typeof faGear }[] = [
  { value: 'configuration', label: 'Configuration', hint: 'Where messages go and how they look', icon: faGear },
  { value: 'triggers', label: 'Triggers', hint: 'Which events post a message', icon: faBolt },
  { value: 'conditions', label: 'Conditions', hint: 'Only post events that match', icon: faFilter },
  { value: 'text', label: 'Text', hint: 'The title and message for each trigger', icon: faFont },
  { value: 'test', label: 'Test', hint: 'Send a sample message now', icon: faPaperPlane },
]

/** Which sections differ from what's saved, for the dots beside them. */
function changedSections(draft: AgentDraft, saved: AgentDraft, triggers: NotificationTrigger[]): AgentSection[] {
  const now = agentPayload(draft, triggers), was = agentPayload(saved, triggers)
  const same = (keys: (keyof typeof now)[]) => keys.every((key) => JSON.stringify(now[key]) === JSON.stringify(was[key]))
  const out: AgentSection[] = []
  if (!same(['name', 'enabled', 'webhook_url', 'username', 'avatar_url', 'colour'])) out.push('configuration')
  if (JSON.stringify(now.triggers.map((t) => t.trigger)) !== JSON.stringify(was.triggers.map((t) => t.trigger)) || !same(['all_servers', 'service_types', 'servers'])) out.push('triggers')
  if (!same(['conditions', 'match_all'])) out.push('conditions')
  // Text is compared for the same triggers, so choosing a trigger alone
  // doesn't mark its default text as changed.
  const text = (p: typeof now) => JSON.stringify(p.triggers.map((t) => [t.trigger, t.title, t.message]))
  if (text(now) !== text(agentPayload({ ...saved, triggers: draft.triggers }, triggers))) out.push('text')
  return out
}

/**
 * The editor for one notification agent, built like Edit Users: sections in a
 * sidebar on a wide screen and in a dropdown on a phone. All sections save
 * together; closing with unsaved changes is held until they're saved or reset.
 * With a source agent, it adds a copy of that agent using its saved webhook.
 */
export function NotificationAgentEditor({ open, agent, source = null, settings, onClose, onSaved }: {
  open: boolean
  agent: NotificationAgent | null // null adds a new agent
  source?: NotificationAgent | null // the agent a new one copies
  settings: NotificationSettings
  onClose: () => void
  onSaved: () => Promise<unknown>
}) {
  const { triggers, conditionFields } = settings
  const copyOf = agent ? null : source
  const saved = useMemo(() => (agent ? agentDraft(agent, triggers) : copyOf ? duplicateDraft(copyOf, triggers) : newAgentDraft(triggers)), [agent, copyOf, triggers])
  const hasWebhook = (agent ?? copyOf)?.hasWebhook ?? false
  const [draft, setDraft] = useState<AgentDraft>(saved)
  const [section, setSection] = useState<AgentSection>('configuration')
  const [busy, setBusy] = useState<'save' | 'delete' | null>(null)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const desktop = useMediaQuery('(min-width: 1024px)')
  const { success, error: showError } = useAlerts()

  const changed = changedSections(draft, saved, triggers)
  const dirty = !agent || changed.length > 0
  const problems = draftProblems(draft, triggers, conditionFields, hasWebhook)
  const anchor = useRef<HTMLDivElement>(null)
  const dialogTarget = useMemo(() => ({ get current() { return anchor.current?.closest<HTMLElement>('[role="dialog"]') ?? null } }), [])
  const { warning: closeWarning, warn: warnClose } = useUnsavedWarning(changed.length > 0, dialogTarget)

  const update = (patch: Partial<AgentDraft>) => setDraft((prev) => ({ ...prev, ...patch }))
  const requestClose = () => {
    if (busy) return
    if (changed.length > 0) warnClose()
    else onClose()
  }

  const save = async () => {
    if (busy || !dirty || hasProblems(problems)) return
    setBusy('save')
    try {
      if (agent) await saveAgent(agent.id, agent.revision, draft, triggers)
      else await createAgent(draft, triggers, copyOf?.hasWebhook ? copyOf.id : null)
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
    if (!agent || busy) return
    setBusy('delete')
    try {
      await deleteAgent(agent)
      await onSaved()
      success(`${agent.name} deleted.`)
      setConfirmDelete(false)
      onClose()
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const problemIn: Record<AgentSection, boolean> = {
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
        {section === 'configuration' ? <ConfigurationSection draft={draft} update={update} problems={problems} hasWebhook={hasWebhook} webhookFrom={copyOf?.hasWebhook ? copyOf.name : null} publicAddress={settings.publicAddress} />
          : section === 'triggers' ? <TriggersSection draft={draft} update={update} triggers={triggers} servers={settings.servers} problem={problems.servers} />
          : section === 'conditions' ? <ConditionsSection draft={draft} update={update} fields={conditionFields} triggers={triggers} problem={problems.conditions} />
          : section === 'text' ? <TextSection draft={draft} update={update} triggers={triggers} problems={problems.text} />
          : <TestSection draft={draft} triggers={triggers} agent={agent ?? (copyOf?.hasWebhook ? copyOf : null)} blocked={problemIn.configuration} />}
      </div>
    </div>
  )

  const sectionMark = (value: AgentSection, label: string) => problemIn[value]
    ? <span className="ml-auto mt-1 size-2 shrink-0 rounded-full bg-destructive" aria-label={`${label} needs attention`} />
    : changed.includes(value) ? <span className="ml-auto mt-1 size-2 shrink-0 rounded-full bg-primary" aria-label={`${label} has unsaved changes`} /> : null

  const body = desktop ? (
    <div className="flex h-full min-h-0 gap-6">
      <nav aria-label="Agent sections" className="w-56 shrink-0 space-y-1 overflow-y-auto rounded-lg bg-muted/20 p-3">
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
        <Label htmlFor="agent-section"><FontAwesomeIcon icon={faListCheck} className="mr-2 text-sm text-primary" />Section</Label>
        <Select value={section} onValueChange={(value) => setSection(value as AgentSection)}>
          <SelectTrigger id="agent-section" className="h-11"><SelectValue /></SelectTrigger>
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
    agent && <Button key="delete" type="button" variant="ghost" className="mr-auto text-destructive hover:text-destructive" disabled={busy !== null} onClick={() => setConfirmDelete(true)}><FontAwesomeIcon icon={faTrash} />Delete</Button>,
    showWarning && <span key="message" role="status" className={cn('self-center text-sm font-medium', closeWarning && 'text-destructive', !agent && 'mr-auto')}>{closeWarning ? 'Save or reset your changes before closing.' : 'Careful — you have unsaved changes!'}</span>,
    showWarning
      ? <Button key="reset" type="button" variant="ghost" disabled={busy !== null} onClick={() => setDraft(saved)}>Reset</Button>
      : <Button key="cancel" type="button" variant="outline" disabled={busy !== null} onClick={requestClose}>Cancel</Button>,
    <Button key="save" type="button" disabled={busy !== null || !dirty || hasProblems(problems)} onClick={() => void save()}>{busy === 'save' ? 'Saving…' : agent ? 'Save' : 'Add agent'}</Button>,
  ]

  return (
    <>
      <ResponsiveDialog
        open={open}
        onOpenChange={(value) => { if (!value) requestClose() }}
        title={
          <div className="flex items-center gap-3">
            <div className="flex size-9 items-center justify-center rounded-full bg-indigo-500/15"><FontAwesomeIcon icon={faDiscord} className="text-indigo-500" /></div>
            <span className="truncate">{agent ? agent.name : 'New Discord agent'}</span>
          </div>
        }
        description={agent ? `Edit the ${agent.name} agent.` : copyOf ? `Add a copy of ${copyOf.name}.` : 'Add a Discord agent.'}
        footer={footer}
        size="lg"
        contentClassName="flex h-[85vh] max-h-[85vh] flex-col"
        headerClassName="-mx-6 -mt-6 max-md:mx-0 max-md:mt-0 max-md:px-4 rounded-t-lg border-b border-border bg-surface-raised px-6 py-3 [&>p]:sr-only"
        footerClassName={`-mx-6 -mb-6 max-md:mx-0 max-md:mb-0 max-md:px-4 rounded-b-lg border-t px-6 py-3 transition-colors ${closeWarning ? 'border-destructive bg-destructive/10' : 'border-border bg-surface-raised'}`}
        bodyClassName={desktop ? 'min-h-0 max-h-none flex-1 overflow-hidden' : 'min-h-0 max-h-none flex-1 overflow-y-auto pt-2 max-md:px-4'}
      >
        <div ref={anchor} className="contents">{body}</div>
      </ResponsiveDialog>
      {agent && (
        <ConfirmAction open={confirmDelete} onOpenChange={setConfirmDelete} title={`Delete ${agent.name}?`} confirmLabel={busy === 'delete' ? 'Deleting…' : 'Delete agent'} busy={busy === 'delete'} destructive onConfirm={() => void remove()}>
          <p>The agent and any messages still waiting to be sent are removed. Discord keeps the messages already posted.</p>
        </ConfirmAction>
      )}
    </>
  )
}

type SectionProps = { draft: AgentDraft; update: (patch: Partial<AgentDraft>) => void }

function FieldError({ text }: { text?: string }) {
  return text ? <p className="text-sm text-destructive">{text}</p> : null
}

export function ConfigurationSection({ draft, update, problems, hasWebhook, webhookFrom = null, publicAddress }: SectionProps & {
  problems: ReturnType<typeof draftProblems>
  hasWebhook: boolean
  webhookFrom?: string | null // a copy uses this agent's saved webhook
  publicAddress: boolean
}) {
  const swatch = /^#[0-9A-Fa-f]{6}$/.test(draft.colour.trim()) ? draft.colour.trim() : '#000000'
  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-0.5">
          <Label htmlFor="agent-enabled">On</Label>
          <p className="text-sm text-muted-foreground">An agent that’s off posts nothing and drops messages still waiting.</p>
        </div>
        <Switch id="agent-enabled" checked={draft.enabled} onCheckedChange={(enabled) => update({ enabled })} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="agent-name">Name</Label>
        <Input id="agent-name" maxLength={80} value={draft.name} onChange={(e) => update({ name: e.target.value })} aria-invalid={Boolean(problems.name)} />
        <FieldError text={problems.name} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="agent-webhook">Webhook URL</Label>
        <Input
          id="agent-webhook"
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
          <Label htmlFor="agent-username">Name in Discord</Label>
          <Input id="agent-username" maxLength={80} placeholder="The webhook’s own name" value={draft.username} onChange={(e) => update({ username: e.target.value })} aria-invalid={Boolean(problems.username)} />
          <FieldError text={problems.username} />
        </div>
        <div className="space-y-2">
          <Label htmlFor="agent-colour">Colour</Label>
          <div className="flex items-center gap-2">
            <input type="color" aria-label="Pick a colour" value={swatch.toLowerCase()} onChange={(e) => update({ colour: e.target.value.toUpperCase() })} className="h-9 w-11 shrink-0 cursor-pointer rounded-md border bg-transparent p-1" />
            <Input id="agent-colour" maxLength={7} value={draft.colour} onChange={(e) => update({ colour: e.target.value })} aria-invalid={Boolean(problems.colour)} />
          </div>
          <FieldError text={problems.colour} />
        </div>
      </div>
      <div className="space-y-2">
        <Label htmlFor="agent-avatar">Avatar URL</Label>
        <Input id="agent-avatar" type="url" placeholder="The webhook’s own picture" value={draft.avatarUrl} onChange={(e) => update({ avatarUrl: e.target.value })} aria-invalid={Boolean(problems.avatar)} />
        <FieldError text={problems.avatar} />
      </div>
      {!publicAddress ? <p className="text-sm text-muted-foreground">Set MUM’s public address in General settings to link request messages to MUM.</p> : null}
    </div>
  )
}

export function TriggersSection({ draft, update, triggers, servers, problem }: SectionProps & { triggers: NotificationTrigger[]; servers: AgentServer[]; problem?: string }) {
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
          <AgentServersPicker servers={servers} value={choice} onChange={choose} viewing={viewing} onView={setViewing} />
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
        <Input autoFocus placeholder="Search by name" value={query} onChange={(e) => void search(e.target.value)} aria-label="Search people" />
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

function ConditionValue({ condition, field, change }: { condition: AgentCondition; field: ConditionField | undefined; change: (patch: Partial<AgentCondition>) => void }) {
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
  const setRow = (index: number, patch: Partial<AgentCondition>) => update({ conditions: draft.conditions.map((c, i) => (i === index ? { ...c, ...patch } : c)) })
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

export function TextSection({ draft, update, triggers, problems }: SectionProps & { triggers: NotificationTrigger[]; problems: Record<string, string> }) {
  const chosen = triggers.filter((t) => draft.triggers.includes(t.id))
  const [picked, setPicked] = useState<string>('')
  const trigger = chosen.find((t) => t.id === picked) ?? chosen[0]
  const title = useRef<HTMLInputElement>(null)
  const message = useRef<HTMLTextAreaElement>(null)
  const lastField = useRef<'title' | 'message'>('message')
  if (!trigger) return <p className="text-sm text-muted-foreground">Choose triggers first; each one gets its own title and message.</p>
  const text = draft.text[trigger.id]
  const setText = (patch: Partial<{ title: string; message: string }>) => update({ text: { ...draft.text, [trigger.id]: { ...text, ...patch } } })
  // A placeholder goes in at the caret of the field last used.
  const insert = (name: string) => {
    const which = lastField.current
    const element = which === 'title' ? title.current : message.current
    const value = text[which]
    const start = element?.selectionStart ?? value.length, end = element?.selectionEnd ?? value.length
    const token = `{${name}}`
    setText({ [which]: value.slice(0, start) + token + value.slice(end) })
    requestAnimationFrame(() => { element?.focus(); element?.setSelectionRange(start + token.length, start + token.length) })
  }
  const isDefault = text.title === trigger.defaultTitle && text.message === trigger.defaultMessage
  return (
    <div className="space-y-5">
      <div className="space-y-2">
        <Label htmlFor="text-trigger">Trigger</Label>
        <Select value={trigger.id} onValueChange={setPicked}>
          <SelectTrigger id="text-trigger" className="h-9 w-full sm:w-72"><SelectValue /></SelectTrigger>
          <SelectContent>
            {chosen.map((t) => <SelectItem key={t.id} value={t.id}>{t.label}{problems[t.id] ? ' · needs attention' : ''}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-2">
        <Label htmlFor="text-title">Title</Label>
        <Input id="text-title" ref={title} maxLength={256} value={text.title} onFocus={() => { lastField.current = 'title' }} onChange={(e) => setText({ title: e.target.value })} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="text-message">Message</Label>
        <Textarea id="text-message" ref={message} rows={4} maxLength={4096} value={text.message} onFocus={() => { lastField.current = 'message' }} onChange={(e) => setText({ message: e.target.value })} />
      </div>
      <FieldError text={problems[trigger.id]} />
      <div className="space-y-2">
        <p className="text-sm font-medium">Placeholders</p>
        <div className="flex flex-wrap gap-2">
          {trigger.placeholders.map((name) => (
            <button key={name} type="button" onMouseDown={(e) => e.preventDefault()} onClick={() => insert(name)} className="rounded-md border border-border bg-muted/40 px-2 py-1 font-mono text-xs hover:bg-muted">
              {`{${name}}`}
            </button>
          ))}
        </div>
        <p className="text-xs text-muted-foreground">Click one to add it where the cursor is. Names and titles are posted as plain text, so they can’t ping anyone.</p>
      </div>
      <Button type="button" variant="outline" size="sm" disabled={isDefault} onClick={() => setText({ title: trigger.defaultTitle, message: trigger.defaultMessage })}>Use the default text</Button>
    </div>
  )
}

export function TestSection({ draft, triggers, agent, blocked }: { draft: AgentDraft; triggers: NotificationTrigger[]; agent: NotificationAgent | null; blocked: boolean }) {
  const { success, error: showError } = useAlerts()
  const choices = triggers.filter((t) => draft.triggers.includes(t.id))
  const options = choices.length ? choices : triggers
  const [picked, setPicked] = useState('')
  const [sending, setSending] = useState(false)
  const trigger = options.find((t) => t.id === picked) ?? options[0]
  const webhook = draft.webhookUrl.trim() !== '' || Boolean(agent?.hasWebhook)
  const send = async () => {
    if (sending || !trigger) return
    setSending(true)
    try {
      await testAgent(draft, trigger, agent?.id ?? null)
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
