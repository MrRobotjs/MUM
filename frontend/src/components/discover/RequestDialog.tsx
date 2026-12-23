import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronDown, faCircleInfo } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { useRequesters } from '../../hooks/useRequesters'
import { useRequestOptions } from '../../hooks/useRequestOptions'
import type { DiscoverDetails } from '../../lib/discover'
import { formatBytes } from '../../lib/plexResources'
import { allowanceFor } from '../../lib/requestLimits'
import {
  advancedChoices, autoApproves, behalfInput, createRequest, optionsStart, seasonChoices,
  type RequestMediaType, type RequestableAlbum, type RequestedOptions, type Requester,
} from '../../lib/requests'
import { AvatarName } from '../users/AccountAvatar'
import { SeasonTable, useTitleRequest } from './TitleRequest'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'

const pickerRow = (picked: boolean) => cn('flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50', picked && 'bg-muted font-semibold')
const MAX_TAGS = 20

/** What the window's title calls each type, and what its limit counts. */
const TYPE_WORDS = { movie: { name: 'movie', counted: 'movie' }, tv: { name: 'show', counted: 'season' }, album: { name: 'album', counted: 'album' } } as const satisfies Record<RequestMediaType, unknown>

/**
 * The request window: the title over its backdrop, whether the request is
 * approved straight away or reviewed, and a show's seasons. People who may
 * request for others pick who it's for ("Request as" starts on you);
 * administrators can let it past that person's limit. Request Advanced
 * holders can choose the app, quality profile, root folder and tags where
 * there is more than one choice.
 */
export const RequestDialog = ({ details, fourK = false, open, onOpenChange }: {
  details: DiscoverDetails | RequestableAlbum
  fourK?: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
}) => {
  const { user, isAdministrator, hasPermission } = useAuth()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const show = details.media_type === 'tv' ? details : undefined
  const self = useTitleRequest(details, show, fourK)
  const [person, setPerson] = useState<Requester | null>(null)
  const [listOpen, setListOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [seasons, setSeasons] = useState<number[]>([])
  const [ignoreLimit, setIgnoreLimit] = useState(false)
  const [chosen, setChosen] = useState<RequestedOptions | null>(null)
  const [sending, setSending] = useState(false)
  const { data: found, error: searchError } = useRequesters(details.media_type, fourK, search, open && self.forOthers)
  const advanced = hasPermission('request_advanced')
  const { data: servers, error: optionsError, isLoading: optionsLoading } = useRequestOptions(details.media_type, fourK, open && advanced)
  const listed = found?.filter((p) => p.uuid !== user?.uuid)
  // The picked person stays in view when a new search no longer finds them.
  const people = person && listed && !listed.some((p) => p.uuid === person.uuid) ? [person, ...listed] : listed
  const { setSelected } = self
  // Every opening starts on you and on the default app; lists are asked for again, so allowances are fresh.
  useEffect(() => {
    if (!open) return
    setPerson(null)
    setSearch('')
    setSeasons([])
    setIgnoreLimit(false)
    setChosen(null)
    setSelected([])
  }, [open, setSelected])
  const isShow = show !== undefined
  const words = TYPE_WORDS[details.media_type]
  const kind = words.counted
  const myName = user?.display_name || user?.username || 'You'
  const mine = (fourK ? details.request_4k : details.request)?.mine

  const { options, server, fields: pick, shown, changed } = advancedChoices(servers ?? [], chosen)
  const showAdvanced = advanced && shown
  const setOption = <K extends keyof RequestedOptions>(key: K, value: RequestedOptions[K]) => options && setChosen({ ...options, [key]: value })
  const toggleTag = (id: number) => options && setOption('tags', options.tags.includes(id) ? options.tags.filter((t) => t !== id) : [...options.tags, id])

  const choose = (next: Requester | null) => {
    setPerson(next)
    setSeasons([])
    setIgnoreLimit(false)
    setListOpen(false)
  }
  // You can't pick yourself when you can't request it yourself.
  const forYou = person === null && self.canRequest
  const theirLimit = person ? allowanceFor(person.allowance, kind) : null
  const limit = person ? theirLimit : self.limit
  const picked = person ? seasons : self.selected
  const cost = isShow ? picked.length : 1
  const over = limit !== null && !ignoreLimit && cost > limit.left
  const auto = autoApproves(hasPermission, details.media_type, fourK)
  const base = person && !over ? behalfInput(details, seasons, person.uuid, { fourK, ignoreLimit }) : forYou ? self.input : null
  // Options go with the request only when they differ from what the default app would do.
  const input = base && showAdvanced && changed && options ? { ...base, options } : base

  const submit = async () => {
    if (!input) return
    setSending(true)
    try {
      await createRequest(input)
      const name = fourK ? `${details.title} in 4K` : details.title
      const made = auto ? 'requested and approved' : 'requested'
      success(person ? `${name} ${made} for ${person.name}.` : `${name} ${made}.`)
      await refresh()
      onOpenChange(false)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setSending(false)
    }
  }
  const count = picked.length
  const waiting = advanced && optionsLoading
  const label = over && limit ? (limit.left === 0 ? 'No requests left' : `Only ${limit.left} left`)
    : person ? `Request for ${person.name}` : !self.canRequest ? 'Choose someone'
    : !isShow ? (fourK ? 'Request in 4K' : 'Request') : count === 0 ? 'Select seasons' : `Request ${count} ${count === 1 ? 'season' : 'seasons'}`
  const you = (
    <AvatarName url={null} name={myName}>
      {myName} <span className="text-xs font-normal text-muted-foreground">{self.canRequest ? '(you)' : mine ? '(you already requested this)' : '(you can’t request this)'}</span>
    </AvatarName>
  )

  return (
    <ResponsiveDialog open={open} onOpenChange={(next) => { if (!sending) onOpenChange(next) }} size="md" backdrop={details.media_type === 'album' ? null : details.backdrop_url}
      title={`Request ${words.name}${fourK ? ' in 4K' : ''}`} description={`${details.title}${details.media_type === 'album' && details.artist ? ` by ${details.artist}` : ''}${details.year ? ` (${details.year})` : ''}`}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={sending}>Cancel</Button>
          <Button onClick={() => void submit()} disabled={!input || sending || waiting}>{sending ? <Spinner className="size-4" /> : null}{label}</Button>
        </>
      }>
      <div className="space-y-4">
        <Alert>
          <FontAwesomeIcon icon={faCircleInfo} className="h-4 w-4" />
          <AlertDescription>{auto && !over ? 'This request will be approved automatically.' : 'An administrator reviews requests before they’re sent.'}</AlertDescription>
        </Alert>
        {self.forOthers ? (
          <div className="space-y-2">
            <Label>Request as</Label>
            <Popover open={listOpen} onOpenChange={setListOpen}>
              <PopoverTrigger asChild>
                <Button variant="outline" className="h-auto w-full justify-between py-1.5 font-normal" aria-label="Request as">
                  {person ? <AvatarName url={null} name={person.name} /> : you}
                  <FontAwesomeIcon icon={faChevronDown} className="text-muted-foreground" />
                </Button>
              </PopoverTrigger>
              <PopoverContent align="start" className="w-(--radix-popover-trigger-width) space-y-1 p-1">
                <Input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search for someone by name" maxLength={100} autoComplete="off" aria-label="Search for someone" />
                <ul className="max-h-56 space-y-1 overflow-y-auto" role="listbox" aria-label="Request as">
                  <li>
                    <button type="button" role="option" aria-selected={person === null} disabled={!self.canRequest} onClick={() => choose(null)} className={pickerRow(person === null)}>{you}</button>
                  </li>
                  {people?.map((p) => (
                    <li key={p.uuid}>
                      <button type="button" role="option" aria-selected={person?.uuid === p.uuid} onClick={() => choose(p)} className={pickerRow(person?.uuid === p.uuid)}>
                        <AvatarName url={null} name={p.name} />
                      </button>
                    </li>
                  ))}
                </ul>
                {searchError ? <p className="px-2 py-1 text-sm text-destructive">{(searchError as Error).message}</p>
                  : people?.length === 0 && search.trim() ? <p className="px-2 py-1 text-sm text-muted-foreground">Nobody who can request this matches.</p> : null}
              </PopoverContent>
            </Popover>
          </div>
        ) : null}
        {limit ? <p className={cn('text-sm', over ? 'text-destructive' : 'text-muted-foreground')}>{person ? `${person.name}: ${limit.text}` : limit.text}</p> : null}
        {isAdministrator && person && theirLimit ? (
          <Label className="flex cursor-pointer items-center gap-2 font-normal">
            <Checkbox checked={ignoreLimit} onCheckedChange={(on) => setIgnoreLimit(on === true)} />Ignore their limit
          </Label>
        ) : null}
        {show ? (
          person ? (
            <SeasonTable choices={seasonChoices(show, fourK)} selected={seasons} setSelected={setSeasons}
              pickable={(c) => c.state === 'open'} />
          ) : (
            <SeasonTable choices={seasonChoices(show, fourK)} selected={self.selected} setSelected={self.setSelected} pickable={(c) => c.state === 'open'} />
          )
        ) : null}
        {waiting ? <p className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading apps</p> : null}
        {advanced && optionsError ? <p className="text-sm text-destructive">{(optionsError as Error).message}</p> : null}
        {showAdvanced && server && options ? (
          <div className="space-y-4">
            <p className="text-sm font-semibold">Advanced</p>
            <div className="grid gap-4 sm:grid-cols-2">
              {pick.server ? (
                <div className="space-y-2">
                  <Label>App</Label>
                  <Select value={String(server.id)} onValueChange={(v) => { const next = servers?.find((s) => s.id === Number(v)); if (next) setChosen(optionsStart(next)) }}>
                    <SelectTrigger className="w-full" aria-label="App"><SelectValue /></SelectTrigger>
                    <SelectContent>{servers?.map((s) => <SelectItem key={s.id} value={String(s.id)}>{s.is_default ? `${s.name} · Default` : s.name}</SelectItem>)}</SelectContent>
                  </Select>
                </div>
              ) : null}
              {pick.profile ? (
                <div className="space-y-2">
                  <Label>Quality profile</Label>
                  <Select value={String(options.quality_profile_id)} onValueChange={(v) => setOption('quality_profile_id', Number(v))}>
                    <SelectTrigger className="w-full" aria-label="Quality profile"><SelectValue /></SelectTrigger>
                    <SelectContent>{server.quality_profiles.map((p) => <SelectItem key={p.id} value={String(p.id)}>{p.name}</SelectItem>)}</SelectContent>
                  </Select>
                </div>
              ) : null}
              {pick.folder ? (
                <div className="space-y-2">
                  <Label>Root folder</Label>
                  <Select value={options.root_folder} onValueChange={(v) => setOption('root_folder', v)}>
                    <SelectTrigger className="w-full" aria-label="Root folder"><SelectValue /></SelectTrigger>
                    <SelectContent>{server.root_folders.map((f) => <SelectItem key={f.path} value={f.path}>{f.path} ({formatBytes(f.free_space)} free)</SelectItem>)}</SelectContent>
                  </Select>
                </div>
              ) : null}
            </div>
            {pick.tags ? (
              <div className="space-y-2">
                <Label>Tags (optional)</Label>
                <div className="flex flex-wrap gap-x-4 gap-y-2">
                  {server.tags.map((t) => (
                    <Label key={t.id} className="flex cursor-pointer items-center gap-2 font-normal">
                      <Checkbox checked={options.tags.includes(t.id)} onCheckedChange={() => toggleTag(t.id)} disabled={!options.tags.includes(t.id) && options.tags.length >= MAX_TAGS} />
                      {t.label}
                    </Label>
                  ))}
                </div>
              </div>
            ) : null}
          </div>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
