import { useEffect, useEffectEvent, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faMagnifyingGlass } from '@fortawesome/free-solid-svg-icons'
import type { RequestMediaType } from '../../lib/requests'
import { REQUEST_STAGE_LABELS } from '../../lib/requestStage'
import { REVIEW_FILTERS, type ReviewFilter } from '../../lib/requestReview'
import { REQUEST_SEARCH_MAX, REQUEST_TYPES, requestSearchText, type RequestsQuery } from '../../lib/requestsPage'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

const STATUS_LABELS: Record<ReviewFilter, string> = { ...REQUEST_STAGE_LABELS, all: 'All statuses' }

/** The search, type, status and order of the list below; onChange gets what changed. */
export const RequestsToolbar = ({ query, people, status, onChange }: {
  query: RequestsQuery
  /** Whether a search also looks through people's names. */
  people: boolean
  /** Whether requests can be filtered by status. */
  status: boolean
  onChange: (change: Partial<RequestsQuery>) => void
}) => {
  const [input, setInput] = useState(query.q ?? '')
  const [seen, setSeen] = useState(query.q)
  // Back and Forward change the search in the address; the box follows.
  if (seen !== query.q) {
    setSeen(query.q)
    if (requestSearchText(input) !== query.q) setInput(query.q ?? '')
  }
  const runSearch = (text: string) => {
    const q = requestSearchText(text)
    if (q !== query.q) onChange({ q })
  }
  // Search once typing pauses.
  const searchLater = useEffectEvent(runSearch)
  useEffect(() => {
    const timer = window.setTimeout(() => searchLater(input), 400)
    return () => window.clearTimeout(timer)
  }, [input])
  const label = people ? 'Search titles or people' : 'Search titles'
  // Three fit in one line on a phone.
  const select = 'min-w-0 flex-1 max-sm:gap-1 max-sm:px-2 max-sm:text-[13px] sm:flex-none'

  return (
    <div className="flex min-w-0 flex-1 basis-full flex-wrap gap-2 sm:basis-96">
      <form role="search" className="relative min-w-0 flex-1 basis-full sm:basis-44" onSubmit={(e) => { e.preventDefault(); runSearch(input) }}>
        <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        <Input type="search" placeholder={label} aria-label={label} className="pl-9" maxLength={REQUEST_SEARCH_MAX} value={input} onChange={(e) => setInput(e.target.value)} />
      </form>
      <Select value={query.type ?? 'all'} onValueChange={(type) => onChange({ type: type === 'all' ? undefined : type as RequestMediaType })}>
        <SelectTrigger className={select} aria-label="Type"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem value="all">All types</SelectItem>
          {REQUEST_TYPES.map((t) => <SelectItem key={t.id} value={t.id}>{t.label}</SelectItem>)}
        </SelectContent>
      </Select>
      {status ? (
        <Select value={query.status ?? 'all'} onValueChange={(next) => onChange({ status: next === 'all' ? undefined : next as RequestsQuery['status'] })}>
          <SelectTrigger className={select} aria-label="Status"><SelectValue /></SelectTrigger>
          <SelectContent>{REVIEW_FILTERS.map((f) => <SelectItem key={f} value={f}>{STATUS_LABELS[f]}</SelectItem>)}</SelectContent>
        </Select>
      ) : null}
      <Select value={query.sort ?? 'newest'} onValueChange={(sort) => onChange({ sort: sort === 'oldest' ? 'oldest' : undefined })}>
        <SelectTrigger className={select} aria-label="Sort by"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem value="newest">Newest first</SelectItem>
          <SelectItem value="oldest">Oldest first</SelectItem>
        </SelectContent>
      </Select>
    </div>
  )
}
