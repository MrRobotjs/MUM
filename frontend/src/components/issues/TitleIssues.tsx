import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { useIssueList } from '../../hooks/useIssues'
import type { IssueFilter } from '../../lib/issues'
import { titleRef, type DescribedTitleRef, type TitleRef } from '../../lib/requests'
import { appLinks } from '../../router/appLinks'
import { IssueList } from './IssueList'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

/** Open issues about this title that you may read. Hidden when there are none. */
export const TitleIssues = ({ title }: { title: TitleRef }) => {
  const filter: IssueFilter = { ...titleRef(title), status: 'open' }
  const { issues } = useIssueList(filter)
  if (!issues?.length) return null
  return (
    <Card>
      <CardHeader><CardTitle>Open issues</CardTitle></CardHeader>
      <CardContent><IssueList filter={filter} empty="" /></CardContent>
    </Card>
  )
}

/** Opens the report form with the title chosen. */
export const ReportProblemButton = ({ title }: { title: DescribedTitleRef }) => (
  <Button variant="outline" size="icon" asChild>
    <Link {...appLinks.newIssue(title)} aria-label="Report a problem" title="Report a problem"><FontAwesomeIcon icon={faTriangleExclamation} /></Link>
  </Button>
)
