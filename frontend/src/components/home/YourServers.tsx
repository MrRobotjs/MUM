import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowUpRightFromSquare } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { getServiceChipClass, getServiceMeta } from '@/config/mediaServiceMetadata'
import type { HomeServer } from '@/lib/home'
import { serverColorStyle } from '@/lib/serverColor'
import { cn } from '@/lib/utils'
import { ServiceIcon } from '../services/ServiceIcon'
import { HomeSection } from './HomeSection'

const about = (server: HomeServer) => server.state === 'invited' ? 'Accept your invitation first' : server.state === 'turned_off' ? 'Your access is turned off' : server.username

const ServerCard = ({ server }: { server: HomeServer }) => {
  const { label } = getServiceMeta(server.service_type)
  return (
    <li style={serverColorStyle(server.service_type, server.server_color)}>
      <Card className="h-full gap-0 py-0">
        <CardContent className="flex h-full items-center gap-3 p-4 sm:flex-col sm:items-stretch sm:gap-4">
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <span className={cn('flex size-10 shrink-0 items-center justify-center rounded-full border', getServiceChipClass(server.service_type))}><ServiceIcon serviceType={server.service_type} className="size-5" /></span>
            <div className="min-w-0"><p className="font-medium wrap-anywhere">{server.server_name}</p><p className="text-sm wrap-anywhere text-muted-foreground">{about(server)}</p></div>
          </div>
          {server.state === 'ready' && server.url ? (
            <Button asChild variant="outline" size="sm" className="shrink-0 sm:w-full">
              <a href={server.url} target="_blank" rel="noopener noreferrer" aria-label={`Open ${server.server_name} in ${label}`}><span>Open<span className="hidden sm:inline"> {label}</span></span><FontAwesomeIcon icon={faArrowUpRightFromSquare} className="size-3" /></a>
            </Button>
          ) : null}
        </CardContent>
      </Card>
    </li>
  )
}

/** The servers the signed-in person has an account on, each with a button to open it. */
export const YourServers = ({ servers }: { servers: HomeServer[] }) => servers.length ? (
  <HomeSection title="Your servers">
    <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">{servers.map((server) => <ServerCard key={`${server.server_id}-${server.username}`} server={server} />)}</ul>
  </HomeSection>
) : null
