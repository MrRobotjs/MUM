import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleInfo } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import { useRequesters } from '../../hooks/useRequesters'
import type { DiscoverDetails, DiscoverTitle } from '../../lib/discover'
import { allowanceFor } from '../../lib/requestLimits'
import { behalfCost, behalfInput, behalfSeasons, createRequest, seasonChoices, type Requester } from '../../lib/requests'
import { AvatarName } from '../users/AccountAvatar'
import { SeasonTable, useTitleRequest } from './TitleRequest'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'

const pickerRow = (picked: boolean) => cn('flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50', picked && 'bg-muted font-semibold')

/**
 * The request window for people who may request for others: "Request as"
 * starts on you, and any of the people found who could request the title
 * themselves can be picked instead. A show lists its seasons; for someone
 * else a season already requested is joined. Administrators can let a
 * request past the person's limit.
 */
export const RequestDialog = ({ title, details, fourK = false, open, onOpenChange }: {
  title: DiscoverTitle
  /** Needed for a show's seasons. */
  details?: DiscoverDetails
  fourK?: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
}) => {
  const { user, isAdministrator } = useAuth()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const self = useTitleRequest(details ?? title, details, fourK)
  const [person, setPerson] = useState<Requester | null>(null)
  const [search, setSearch] = useState('')
  const [seasons, setSeasons] = useState<number[]>([])
  const [ignoreLimit, setIgnoreLimit] = useState(false)
  const [sending, setSending] = useState(false)
  const { data: found, error: searchError } = useRequesters(title.media_type, fourK, search, open)
  const listed = found?.filter((p) => p.uuid !== user?.uuid)
  // The picked person stays in view when a new search no longer finds them.
  const people = person && listed && !listed.some((p) => p.uuid === person.uuid) ? [person, ...listed] : listed
  const { setSelected } = self
  // Every opening starts on you; the list is asked for again when it opens, so allowances are fresh.
  useEffect(() => {
    if (!open) return
    setPerson(null)
    setSearch('')
    setSeasons([])
    setIgnoreLimit(false)
    setSelected([])
  }, [open, setSelected])
  const isShow = title.media_type === 'tv'
  const kind = isShow ? 'season' : 'movie'
  const myName = user?.display_name || user?.username || 'You'
  const mine = (fourK ? title.request_4k : title.request)?.mine

  const pick = (next: Requester | null) => {
    setPerson(next)
    setSeasons([])
    setIgnoreLimit(false)
  }
  // You can't pick yourself when you can't request it yourself.
  const forYou = person === null && self.canRequest
  const theirLimit = person ? allowanceFor(person.allowance, kind) : null
  const limit = person ? theirLimit : self.limit
  const picked = person ? seasons : self.selected
  // For someone else only new requests count; following an open one is free.
  const cost = person ? behalfCost(title, seasons, fourK) : isShow ? picked.length : 1
  const over = limit !== null && !ignoreLimit && cost > limit.left
  const input = person && !over ? behalfInput(title, seasons, person.uuid, { fourK, ignoreLimit }) : forYou ? self.input : null

  const submit = async () => {
    if (forYou) {
      if (await self.send()) onOpenChange(false)
      return
    }
    if (!input || !person) return
    setSending(true)
    try {
      const { created } = await createRequest(input)
      const name = fourK ? `${title.title} in 4K` : title.title
      success(created ? `${name} requested for ${person.name}.` : `${person.name} now follows the request for ${name}.`)
      await refresh()
      onOpenChange(false)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setSending(false)
    }
  }
  const busy = sending || self.sending
  const count = picked.length
  const label = person ? `Request for ${person.name}` : !self.canRequest ? 'Choose someone'
    : !isShow ? (fourK ? 'Request in 4K' : 'Request') : count === 0 ? 'Select seasons' : `Request ${count} ${count === 1 ? 'season' : 'seasons'}`

  return (
    <ResponsiveDialog open={open} onOpenChange={(next) => { if (!busy) onOpenChange(next) }} size="md"
      title={`${isShow ? 'Request show' : 'Request movie'}${fourK ? ' in 4K' : ''}`} description={title.title}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>Cancel</Button>
          <Button onClick={() => void submit()} disabled={!input || busy}>{busy ? <Spinner className="size-4" /> : null}{label}</Button>
        </>
      }>
      <div className="space-y-4">
        <Alert>
          <FontAwesomeIcon icon={faCircleInfo} className="h-4 w-4" />
          <AlertDescription>An administrator reviews requests before they’re sent.</AlertDescription>
        </Alert>
        <div className="space-y-2">
          <Label htmlFor="request-as-search">Request as</Label>
          <ul className="max-h-56 space-y-1 overflow-y-auto rounded-lg border p-1" role="listbox" aria-label="Request as">
            <li>
              <button type="button" role="option" aria-selected={person === null} disabled={!self.canRequest} onClick={() => pick(null)} className={pickerRow(person === null)}>
                <AvatarName url={null} name={myName}>
                  {myName} <span className="text-xs font-normal text-muted-foreground">{self.canRequest ? '(you)' : mine ? '(you already requested this)' : '(you can’t request this)'}</span>
                </AvatarName>
              </button>
            </li>
            {people?.map((p) => (
              <li key={p.uuid}>
                <button type="button" role="option" aria-selected={person?.uuid === p.uuid} onClick={() => pick(p)} className={pickerRow(person?.uuid === p.uuid)}>
                  <AvatarName url={p.avatar_url} name={p.name} />
                </button>
              </li>
            ))}
          </ul>
          <Input id="request-as-search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search for someone by name" maxLength={100} autoComplete="off" />
          {searchError ? <p className="text-sm text-destructive">{(searchError as Error).message}</p>
            : people?.length === 0 && search.trim() ? <p className="text-sm text-muted-foreground">Nobody who can request this matches.</p> : null}
        </div>
        {limit ? <p className={cn('text-sm', over ? 'text-destructive' : 'text-muted-foreground')}>{person ? `${person.name}: ${limit.text}` : limit.text}</p> : null}
        {isAdministrator && person && theirLimit ? (
          <Label className="flex cursor-pointer items-center gap-2 font-normal">
            <Checkbox checked={ignoreLimit} onCheckedChange={(on) => setIgnoreLimit(on === true)} />Ignore their limit
          </Label>
        ) : null}
        {isShow && details ? (
          person ? (
            <SeasonTable choices={seasonChoices(details, fourK)} selected={seasons} setSelected={setSeasons}
              pickable={(c) => behalfSeasons(details, fourK).includes(c.season_number)} />
          ) : (
            <SeasonTable choices={seasonChoices(details, fourK)} selected={self.selected} setSelected={self.setSelected} pickable={(c) => c.state === 'open'} />
          )
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
