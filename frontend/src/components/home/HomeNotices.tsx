import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleInfo, faHourglassHalf, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useStripePage } from '../../hooks/useStripePage'
import { endingText, homeNotices, type Home } from '../../lib/home'
import { openPaymentsPage, openPayPage, unpaidText, type OwnMembership } from '../../lib/ownSubscription'
import { formatPrice, priceEvery } from '../../lib/plans'
import { ACCOUNT_PATH } from '../../router/appLinks'

const Notice = ({ icon, warning = false, title, text, action }: { icon: IconDefinition; warning?: boolean; title: string; text: string; action?: ReactNode }) => (
  <Alert variant={warning ? 'warning' : 'default'}>
    <FontAwesomeIcon icon={icon} />
    <AlertTitle className="line-clamp-none wrap-anywhere">{title}</AlertTitle>
    <AlertDescription><p>{text}</p>{action}</AlertDescription>
  </Alert>
)

const Unpaid = ({ member, refresh }: { member: OwnMembership; refresh: () => Promise<unknown> }) => {
  const { formatTimestamp } = useAccountDisplay()
  const { busy, open } = useStripePage(refresh)
  const { plan, pay_every: every } = member
  const price = every.length === 1 ? priceEvery(plan.values, every[0]) : null
  const button = (label: string, page: () => Promise<string>) => <Button type="button" size="sm" className="mt-2" disabled={busy} onClick={() => void open(page)}>{label}</Button>
  return (
    <Notice icon={faTriangleExclamation} warning title={`Your ${plan.values.name} plan isn’t paid`} text={unpaidText(member, formatTimestamp(member.access_ends_at, 'date'))}
      action={member.by_stripe ? button('Manage payment', openPaymentsPage)
        : price ? button(`Pay ${formatPrice(price)} now`, () => openPayPage(plan, price.every))
          : every.length ? <Button asChild size="sm" className="mt-2"><Link to={ACCOUNT_PATH} search={{ tab: 'subscription' }}>Pay now</Link></Button> : null} />
  )
}

/** What needs the signed-in person's attention: invitations, an unpaid plan, and access that ends soon. */
export const HomeNotices = ({ home, member, refresh }: { home: Home; member: OwnMembership | null; refresh: () => Promise<unknown> }) => {
  const { current, formatTimestamp } = useAccountDisplay()
  const notices = homeNotices(home, member, new Date().toISOString(), current?.display)
  if (!notices.length) return null
  return (
    <div className="space-y-3">
      {notices.map((notice) => {
        if (notice.kind === 'invited') return <Notice key={`invited-${notice.server.server_id}`} icon={faCircleInfo} title={`Accept your invitation to ${notice.server.server_name}`} text="It’s in your email. You can start watching once you accept it." />
        if (notice.kind === 'unpaid') return <Unpaid key="unpaid" member={notice.member} refresh={refresh} />
        return <Notice key={`${notice.what}-${notice.name}`} icon={faHourglassHalf} warning {...endingText(notice, formatTimestamp(notice.at, 'date'))} />
      })}
    </div>
  )
}
