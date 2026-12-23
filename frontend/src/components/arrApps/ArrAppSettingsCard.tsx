import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChartLine, faGear } from '@fortawesome/free-solid-svg-icons'
import { arrRequestsSummary, takesRequests, type ArrApp } from '../../lib/arrApps'
import { KEEP_SEARCHING_STATES, type KeepSearching } from '../../lib/keepSearching'
import { STUCK_STATES, type StuckDownloads } from '../../lib/stuckDownloads'
import { appLinks } from '../../router/appLinks'
import { ArrMark } from './ArrMark'
import { Row } from '../library/LibraryOverview'
import { ArrAppStatusLine } from './ArrAppStatusLine'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'

/**
 * One Arr app on Settings → Arr Apps: what it is, whether it's reachable,
 * what each job is doing, and the ways to its activity and its settings.
 */
export const ArrAppSettingsCard = ({ app, slug, search, stuck }: { app: ArrApp; slug: string; search?: KeepSearching; stuck?: StuckDownloads }) => (
  <Card className="h-full">
    <CardHeader>
      <div className="flex min-w-0 items-center gap-3">
        <ArrMark kind={app.kind} className="size-9 shrink-0" />
        <div className="min-w-0">
          <h2 className="truncate text-lg font-semibold">{app.name}</h2>
          <ArrAppStatusLine app={app} className="text-muted-foreground" />
        </div>
      </div>
    </CardHeader>
    <CardContent className="flex flex-1 flex-col gap-4">
      <div className="space-y-2 text-sm">
        {takesRequests(app.kind) ? <Row label="Requests">{arrRequestsSummary(app)}</Row> : null}
        <Row label="Keep searching">{search ? KEEP_SEARCHING_STATES[search.state] : '…'}</Row>
        <Row label="Stuck downloads">{stuck ? `${STUCK_STATES[stuck.state]}${stuck.enabled && stuck.dry_run ? ' · dry run' : ''}` : '…'}</Row>
      </div>
      <div className="mt-auto flex flex-wrap gap-2">
        <Button size="sm" variant="outline" asChild><Link {...appLinks.arrApp(slug)}><FontAwesomeIcon icon={faChartLine} />View activity</Link></Button>
        <Button size="sm" asChild><Link {...appLinks.arrAppSettings(slug)}><FontAwesomeIcon icon={faGear} />Settings</Link></Button>
      </div>
    </CardContent>
  </Card>
)

export default ArrAppSettingsCard
