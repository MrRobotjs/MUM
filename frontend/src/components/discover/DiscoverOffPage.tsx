import { type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCompass } from '@fortawesome/free-solid-svg-icons'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Button } from '@/components/ui/button'
import { useAuth } from '../../contexts/AuthContext'
import { useDiscoverFeature } from '../../hooks/useDiscoverFeature'
import { appPaths } from '../../router/appLinks'

/** Shown in place of Discover and Requests while Discover is off. */
export function DiscoverOffPage() {
  const canTurnOn = useAuth().hasPermission('discover_settings')
  return (
    <Empty className="border border-dashed border-border/60 bg-muted/30 py-10 sm:py-12">
      <EmptyHeader>
        <EmptyMedia variant="icon"><FontAwesomeIcon icon={faCompass} /></EmptyMedia>
        <EmptyTitle>Discover is turned off</EmptyTitle>
        <EmptyDescription>{canTurnOn ? 'Turn it on in Settings → Discover to browse movies, shows and music and take requests.' : 'An administrator hasn’t turned on Discover.'}</EmptyDescription>
      </EmptyHeader>
      {canTurnOn ? <EmptyContent><Button asChild><Link to={appPaths.discoverSettings}>Open Settings → Discover</Link></Button></EmptyContent> : null}
    </Empty>
  )
}

/** Shows its children only while Discover is on. */
export function DiscoverGate({ children }: { children: ReactNode }) {
  const { discover } = useDiscoverFeature()
  return discover ? children : <DiscoverOffPage />
}
