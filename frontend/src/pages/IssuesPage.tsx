import { useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBarsStaggered, faChevronDown, faLayerGroup, faMagnifyingGlass, faPlus, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../contexts/AlertContext'
import { useAuth } from '../contexts/AuthContext'
import { IssueResults } from '../components/issues/IssueList'
import { ISSUE_CLOSE_ICONS, ISSUE_PROGRESS_ICONS } from '../components/issues/issueIcons'
import { PageHeader } from '../components/common/PageHeader'
import { useIssueCounts, useIssueList, useRefreshIssues } from '../hooks/useIssues'
import { markIssues, type BulkIssueStatus, type IssueCounts, type IssueFilter } from '../lib/issues'
import { appLinks } from '../router/appLinks'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'

const filters = [
  { id: 'open', label: 'Open', empty: 'No open issues.' },
  { id: 'active', label: 'Active', empty: 'No issues in progress or in review.' },
  { id: 'closed', label: 'Closed', empty: 'No closed issues yet.' },
  { id: 'mine', label: 'My issues', empty: 'You haven’t reported any issues.' },
] as const satisfies readonly { id: keyof IssueCounts; label: string; empty: string }[]

const bulkOptions = [
  { status: 'open', label: 'Open', icon: ISSUE_PROGRESS_ICONS.backlog, color: 'text-status-success' },
  { status: 'fixed', label: 'Completed', icon: ISSUE_CLOSE_ICONS.fixed, color: 'text-purple-500' },
  { status: 'not_planned', label: 'Not planned', icon: ISSUE_CLOSE_ICONS.not_planned, color: 'text-muted-foreground' },
] as const

export const IssuesPage = () => {
  const { user, hasPermission } = useAuth()
  const isModerator = hasPermission('review_issues')
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const [selected, setSelected] = useState<(typeof filters)[number]>(filters[0])
  const [view, setView] = useState<'list' | 'cards'>('list')
  const [sort, setSort] = useState<NonNullable<IssueFilter['sort']>>('newest')
  const [draft, setDraft] = useState('')
  const [search, setSearch] = useState('')
  const [checked, setChecked] = useState<Set<number>>(new Set())
  const [busy, setBusy] = useState(false)
  const counts = useIssueCounts(search)
  const filter: IssueFilter = {
    q: search || undefined,
    sort: sort === 'oldest' ? sort : undefined,
    ...(selected.id === 'mine' ? { scope: 'mine' } : { status: selected.id }),
  }
  const empty = search ? 'No matching issues.' : selected.empty
  const result = useIssueList(filter)
  const issues = result.issues ?? []
  const canSelect = isModerator && view === 'list'
  const chosen = canSelect ? issues.filter(issue => checked.has(issue.id)) : []
  const count = chosen.length
  const clear = () => setChecked(new Set())

  useEffect(() => { setChecked(new Set()) }, [user?.uuid, isModerator])

  const toggleIssue = (id: number, value: boolean) => setChecked(current => {
    const next = new Set(current)
    if (value) next.add(id)
    else next.delete(id)
    return next
  })

  async function applyMark(status: BulkIssueStatus) {
    if (!canSelect || busy || !count) return
    setBusy(true)
    try {
      const updated = await markIssues(chosen, status)
      clear()
      success(updated === 0 ? 'The selected issues already have that status.' : `Updated ${updated} ${updated === 1 ? 'issue' : 'issues'}.`)
    } catch (error) {
      showError(error instanceof Error ? error.message : 'Couldn’t update the selected issues.')
    } finally {
      await Promise.all([result.refresh(), refresh()]).catch(() => showError('Couldn’t refresh the issues list.'))
      setBusy(false)
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title="Issues"
        description={isModerator ? 'Problems people reported with titles, servers and anything else. Reply, and mark them fixed.' : 'Report a problem with a title, a server or anything else, and follow what happens.'}
        actions={hasPermission('report_issues') ? <Button asChild><Link {...appLinks.newIssue()}><FontAwesomeIcon icon={faPlus} />New issue</Link></Button> : null} />
      <form aria-label="Search issues" role="search" className="flex items-center gap-2 rounded-lg border bg-surface p-1" onSubmit={event => {
        event.preventDefault()
        clear()
        setSearch(draft.trim())
      }}>
        <Input type="text" aria-label="Search issues by subject, title or number" placeholder="Search issues" className="border-0 bg-transparent shadow-none dark:bg-transparent" value={draft}
          onChange={event => setDraft(event.target.value)} maxLength={300} />
        {draft || search ? <Button type="button" size="icon-sm" variant="ghost" aria-label="Clear issue search" onClick={() => { clear(); setDraft(''); setSearch('') }}><FontAwesomeIcon icon={faXmark} /></Button> : null}
        <Button type="submit" size="icon-sm" variant="secondary" aria-label="Search issues"><FontAwesomeIcon icon={faMagnifyingGlass} /></Button>
      </form>
      <section aria-label="Issue results" className="overflow-hidden rounded-xl border bg-surface">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b bg-surface-raised px-3 py-2">
          {canSelect ? <Checkbox className="ml-1 sm:ml-2" aria-label="Select all loaded issues"
            checked={count > 0 && (count === issues.length ? true : 'indeterminate')}
            disabled={busy || !issues.length}
            onCheckedChange={value => setChecked(value === true ? new Set(issues.map(issue => issue.id)) : new Set())} /> : null}
          {count ? <span role="status" className="text-sm font-medium">{count} of {issues.length} selected</span>
            : <div role="group" aria-label="Filter issues" className="flex flex-wrap items-center gap-1">
            {filters.map(filter => (
              <Button key={filter.id} size="sm" variant={selected.id === filter.id ? 'secondary' : 'ghost'} aria-pressed={selected.id === filter.id} onClick={() => { clear(); setSelected(filter) }}>
                {filter.label}
                {counts.data ? <Badge variant="outline" className="rounded-full tabular-nums">{counts.data[filter.id]}</Badge> : null}
              </Button>
            ))}
          </div>}
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {count ? <DropdownMenu>
              <DropdownMenuTrigger asChild><Button type="button" size="sm" variant="outline" disabled={busy}>
                {busy ? 'Marking…' : 'Mark as'} <FontAwesomeIcon icon={faChevronDown} />
              </Button></DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {bulkOptions.map(option => <DropdownMenuItem key={option.status}
                  disabled={chosen.every(issue => issue.status === option.status && (option.status !== 'open' || issue.progress === 'backlog'))}
                  onSelect={() => void applyMark(option.status)}>
                  <FontAwesomeIcon icon={option.icon} className={option.color} />{option.label}
                </DropdownMenuItem>)}
              </DropdownMenuContent>
            </DropdownMenu> : <Select value={sort} onValueChange={next => { clear(); setSort(next === 'oldest' ? 'oldest' : 'newest') }}>
              <SelectTrigger size="sm" aria-label="Sort issues"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value="newest">Newest</SelectItem><SelectItem value="oldest">Oldest</SelectItem></SelectContent>
            </Select>}
            <div role="group" aria-label="Issue view" className="inline-flex gap-0.5 rounded-lg border bg-surface p-0.5">
              {([{ id: 'list', label: 'List view', icon: faBarsStaggered }, { id: 'cards', label: 'Card view', icon: faLayerGroup }] as const).map(option => (
                <Button key={option.id} type="button" size="icon-sm" variant={view === option.id ? 'secondary' : 'ghost'} aria-pressed={view === option.id} aria-label={option.label} title={option.label} onClick={() => { if (view !== option.id) clear(); setView(option.id) }}>
                  <FontAwesomeIcon icon={option.icon} />
                </Button>
              ))}
            </div>
          </div>
        </div>
        {counts.error ? <p role="status" className="px-4 pt-3 text-sm text-muted-foreground">Issue counts are unavailable.</p> : null}
        <div className={cn(view === 'cards' && 'p-3 sm:p-4')}>
          <IssueResults result={result} empty={empty} view={view}
            selection={canSelect ? { ids: checked, disabled: busy, toggle: toggleIssue } : undefined} />
        </div>
      </section>
    </div>
  )
}

export default IssuesPage
