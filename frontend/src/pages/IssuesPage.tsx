import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faPlus } from '@fortawesome/free-solid-svg-icons'
import { useAuth } from '../contexts/AuthContext'
import { IssueList } from '../components/issues/IssueList'
import { PageHeader } from '../components/common/PageHeader'
import { appLinks } from '../router/appLinks'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

/**
 * Issues people reported, newest first: every issue the person may read (all
 * of them for administrators), or only their own. New issue opens the form.
 */
export const IssuesPage = () => {
  const { isAdministrator, hasPermission } = useAuth()
  const [scope, setScope] = useState<'all' | 'mine'>('all')
  const [status, setStatus] = useState<'open' | 'closed'>('open')
  const canReport = hasPermission('report_issues')
  const empty = status === 'open' ? 'No open issues.' : 'No closed issues yet.'
  const statusPicker = (
    <Select value={status} onValueChange={(next) => setStatus(next as typeof status)}>
      <SelectTrigger className="w-auto" aria-label="Issue status"><SelectValue /></SelectTrigger>
      <SelectContent><SelectItem value="open">Open</SelectItem><SelectItem value="closed">Fixed and won’t fix</SelectItem></SelectContent>
    </Select>
  )
  return (
    <div className="space-y-6">
      <PageHeader title="Issues"
        description={isAdministrator ? 'Problems people reported with titles, servers and anything else. Reply, and mark them fixed.' : 'Report a problem with a title, a server or anything else, and follow what happens.'}
        actions={canReport ? <Button asChild><Link {...appLinks.newIssue()}><FontAwesomeIcon icon={faPlus} />New issue</Link></Button> : null} />
      <Tabs value={scope} onValueChange={(next) => setScope(next as typeof scope)} className="space-y-6">
        <TabsList>
          <TabsTrigger value="all">All issues</TabsTrigger>
          <TabsTrigger value="mine">My issues</TabsTrigger>
        </TabsList>
        <TabsContent value="all" className="space-y-4">
          {statusPicker}
          {scope === 'all' ? <IssueList key={status} filter={{ status }} empty={empty} /> : null}
        </TabsContent>
        <TabsContent value="mine" className="space-y-4">
          {statusPicker}
          {scope === 'mine' ? <IssueList key={status} filter={{ scope: 'mine', status }} empty={status === 'open' ? 'You have no open issues.' : 'None of your issues are closed yet.'} /> : null}
        </TabsContent>
      </Tabs>
    </div>
  )
}

export default IssuesPage
