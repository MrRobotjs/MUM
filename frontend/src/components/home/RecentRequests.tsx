import { Link } from '@tanstack/react-router'
import { useMyRequests } from '../../hooks/useRequests'
import { appPaths } from '../../router/appLinks'
import { MyRequestRow, RowList } from '../discover/RequestRow'
import { HomeSection, seeAllClass } from './HomeSection'

const SHOWN = 3

/** The signed-in person's latest requests and how far they are. */
export const RecentRequests = () => {
  const { requests } = useMyRequests({})
  if (!requests?.length) return null
  return (
    <HomeSection title="Recent requests" more={<Link to={appPaths.requests} className={seeAllClass}>See all</Link>}>
      <RowList>{requests.slice(0, SHOWN).map((request) => <MyRequestRow key={request.id} request={request} />)}</RowList>
    </HomeSection>
  )
}
