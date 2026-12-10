import { useEffect, useState } from 'react'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshRequests } from '../../hooks/useRequests'
import type { DiscoverDetails } from '../../lib/discover'
import { behalfInput, behalfSeasons, createRequest, findRequestUsers, seasonChoices, type RequestUser } from '../../lib/requests'
import { AvatarName } from '../users/AccountAvatar'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'

/**
 * Request for someone (administrators): pick the person, and for a show the
 * seasons. The request is theirs, as if they had asked; when they or someone
 * else already asked, they follow that request instead.
 */
export const RequestForSomeoneDialog = ({ details, open, onOpenChange }: { details: DiscoverDetails; open: boolean; onOpenChange: (open: boolean) => void }) => {
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshRequests()
  const [query, setQuery] = useState('')
  const [users, setUsers] = useState<RequestUser[] | null>(null)
  const [searchError, setSearchError] = useState<string | null>(null)
  const [person, setPerson] = useState<RequestUser | null>(null)
  const [seasons, setSeasons] = useState<number[]>([])
  const [sending, setSending] = useState(false)

  useEffect(() => {
    if (!open) return
    setQuery('')
    setPerson(null)
    setSeasons([])
  }, [open])

  // Searches as the name is typed, a moment after typing stops.
  useEffect(() => {
    if (!open) return
    let current = true
    const timer = setTimeout(() => {
      findRequestUsers(query)
        .then((found) => { if (current) { setUsers(found); setSearchError(null) } })
        .catch((err) => { if (current) setSearchError(err instanceof Error ? err.message : 'Couldn’t search accounts') })
    }, 300)
    return () => { current = false; clearTimeout(timer) }
  }, [open, query])

  const pickable = details.media_type === 'tv' ? behalfSeasons(details) : []
  const input = person ? behalfInput(details, seasons, person.uuid) : null
  const toggle = (n: number, on: boolean) => setSeasons(on ? [...seasons, n].sort((a, b) => a - b) : seasons.filter((s) => s !== n))

  const submit = async () => {
    if (!input || !person) return
    setSending(true)
    try {
      const { created } = await createRequest(input)
      success(created ? `${details.title} requested for ${person.name}.` : `${person.name} now follows the request for ${details.title}.`)
      await refresh()
      onOpenChange(false)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setSending(false)
    }
  }

  return (
    <ResponsiveDialog open={open} onOpenChange={(next) => { if (!sending) onOpenChange(next) }} size="md" title="Request for someone" description={details.title}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={sending}>Cancel</Button>
          <Button onClick={() => void submit()} disabled={!input || sending}>
            {sending ? <Spinner className="size-4" /> : null}
            {person ? `Request for ${person.name}` : 'Choose someone'}
          </Button>
        </>
      }>
      <div className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="request-for-search">Person</Label>
          <Input id="request-for-search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search by name" maxLength={100} autoComplete="off" />
          {searchError ? <p className="text-sm text-destructive">{searchError}</p> : null}
          {users === null && !searchError ? (
            <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Searching…</div>
          ) : users && users.length === 0 ? (
            <p className="text-sm text-muted-foreground">No accounts match.</p>
          ) : users ? (
            <ul className="max-h-56 space-y-1 overflow-y-auto rounded-lg border p-1" role="listbox" aria-label="Accounts">
              {users.map((u) => (
                <li key={u.uuid}>
                  <button type="button" role="option" aria-selected={person?.uuid === u.uuid} onClick={() => setPerson(u)}
                    className={cn('flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted', person?.uuid === u.uuid && 'bg-muted font-semibold')}>
                    <AvatarName url={u.avatar_url} name={u.name} />
                  </button>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
        {details.media_type === 'tv' ? (
          <div className="space-y-2">
            <Label>Seasons</Label>
            {pickable.length === 0 ? <p className="text-sm text-muted-foreground">Every season is already on a media server.</p> : (
              <div className="flex flex-wrap gap-x-4 gap-y-2">
                {seasonChoices(details).filter((c) => pickable.includes(c.season_number)).map((c) => (
                  <Label key={c.season_number} className="flex cursor-pointer items-center gap-2 font-normal">
                    <Checkbox checked={seasons.includes(c.season_number)} onCheckedChange={(on) => toggle(c.season_number, on === true)} />
                    {c.name}{c.state === 'requested' ? ' · requested' : ''}
                  </Label>
                ))}
              </div>
            )}
          </div>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}

export default RequestForSomeoneDialog
