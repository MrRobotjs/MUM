import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBarsStaggered, faLayerGroup, faMagnifyingGlass, faPlus, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useAuth } from '../contexts/AuthContext'
import { IssueList } from '../components/issues/IssueList'
import { PageHeader } from '../components/common/PageHeader'
import { useIssueCounts } from '../hooks/useIssues'
import type { IssueCounts, IssueFilter } from '../lib/issues'
import { appLinks } from '../router/appLinks'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'

const filters = [
  { id: 'open', label: 'Open', empty: 'No open issues.' },
  { id: 'active', label: 'Active', empty: 'No issues in progress or in review.' },
  { id: 'closed', label: 'Closed', empty: 'No closed issues yet.' },
  { id: 'mine', label: 'My issues', empty: 'You haven’t reported any issues.' },
] as const satisfies readonly { id: keyof IssueCounts; label: string; empty: string }[]

export const IssuesPage = () => {
  const { isAdministrator, hasPermission } = useAuth()
  const [selected, setSelected] = useState<(typeof filters)[number]>(filters[0])
  const [view, setView] = useState<'list' | 'cards'>('list')
  const [sort, setSort] = useState<NonNullable<IssueFilter['sort']>>('newest')
  const [draft, setDraft] = useState('')
  const [search, setSearch] = useState('')
  const counts = useIssueCounts(search)
  const filter: IssueFilter = {
    q: search || undefined,
    sort: sort === 'oldest' ? sort : undefined,
    ...(selected.id === 'mine' ? { scope: 'mine' } : { status: selected.id }),
  }
  const empty = search ? 'No matching issues.' : selected.empty
  return (
    <div className="space-y-6">
      <PageHeader title="Issues"
        description={isAdministrator ? 'Problems people reported with titles, servers and anything else. Reply, and mark them fixed.' : 'Report a problem with a title, a server or anything else, and follow what happens.'}
        actions={hasPermission('report_issues') ? <Button asChild><Link {...appLinks.newIssue()}><FontAwesomeIcon icon={faPlus} />New issue</Link></Button> : null} />
      <form aria-label="Search issues" role="search" className="flex items-center gap-2 rounded-lg border bg-surface p-1" onSubmit={event => {
        event.preventDefault()
        setSearch(draft.trim())
      }}>
        <Input type="text" aria-label="Search issues by subject, title or number" placeholder="Search issues" className="border-0 bg-transparent shadow-none dark:bg-transparent" value={draft}
          onChange={event => setDraft(event.target.value)} maxLength={300} />
        {draft || search ? <Button type="button" size="icon-sm" variant="ghost" aria-label="Clear issue search" onClick={() => { setDraft(''); setSearch('') }}><FontAwesomeIcon icon={faXmark} /></Button> : null}
        <Button type="submit" size="icon-sm" variant="secondary" aria-label="Search issues"><FontAwesomeIcon icon={faMagnifyingGlass} /></Button>
      </form>
      <section aria-label="Issue results" className="overflow-hidden rounded-xl border bg-surface">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b bg-surface-raised px-3 py-2">
          <div role="group" aria-label="Filter issues" className="flex flex-wrap items-center gap-1">
            {filters.map(filter => (
              <Button key={filter.id} size="sm" variant={selected.id === filter.id ? 'secondary' : 'ghost'} aria-pressed={selected.id === filter.id} onClick={() => setSelected(filter)}>
                {filter.label}
                {counts.data ? <Badge variant="outline" className="rounded-full tabular-nums">{counts.data[filter.id]}</Badge> : null}
              </Button>
            ))}
          </div>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            <Select value={sort} onValueChange={next => setSort(next === 'oldest' ? 'oldest' : 'newest')}>
              <SelectTrigger size="sm" aria-label="Sort issues"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value="newest">Newest</SelectItem><SelectItem value="oldest">Oldest</SelectItem></SelectContent>
            </Select>
            <div role="group" aria-label="Issue view" className="inline-flex gap-0.5 rounded-lg border bg-surface p-0.5">
              {([{ id: 'list', label: 'List view', icon: faBarsStaggered }, { id: 'cards', label: 'Card view', icon: faLayerGroup }] as const).map(option => (
                <Button key={option.id} type="button" size="icon-sm" variant={view === option.id ? 'secondary' : 'ghost'} aria-pressed={view === option.id} aria-label={option.label} title={option.label} onClick={() => setView(option.id)}>
                  <FontAwesomeIcon icon={option.icon} />
                </Button>
              ))}
            </div>
          </div>
        </div>
        {counts.error ? <p role="status" className="px-4 pt-3 text-sm text-muted-foreground">Issue counts are unavailable.</p> : null}
        <div className={cn(view === 'cards' && 'p-3 sm:p-4')}>
          <IssueList filter={filter} empty={empty} view={view} />
        </div>
      </section>
    </div>
  )
}

export default IssuesPage
