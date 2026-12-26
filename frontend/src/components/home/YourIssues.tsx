import { Link } from '@tanstack/react-router'
import { useIssueList } from '../../hooks/useIssues'
import type { IssueFilter } from '../../lib/issues'
import { appPaths } from '../../router/appLinks'
import { IssueRow } from '../issues/IssueRow'
import { HomeSection, seeAllClass } from './HomeSection'

const SHOWN = 3
const OPEN: IssueFilter = { scope: 'mine', status: 'open' }

/** The open issues the signed-in person reported. */
export const YourIssues = () => {
  const { issues } = useIssueList(OPEN)
  if (!issues?.length) return null
  return (
    <HomeSection title="Your issues" more={<Link to={appPaths.issues} className={seeAllClass}>See all</Link>}>
      <ul className="divide-y overflow-hidden rounded-xl border bg-surface shadow-sm">{issues.slice(0, SHOWN).map((issue) => <IssueRow key={issue.id} issue={issue} />)}</ul>
    </HomeSection>
  )
}
