import type { ReactNode } from 'react'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { playTitle, type HomePlay } from '../../lib/home'
import { Poster } from '../library/LibraryOverview'
import { ServiceIcon } from '../services/ServiceIcon'
import { HomeSection } from './HomeSection'

/** The titles the signed-in person played last. */
export const RecentlyWatched = ({ plays, more }: { plays: HomePlay[]; more?: ReactNode }) => {
  const { formatRelative } = useAccountDisplay()
  if (!plays.length) return null
  return (
    <HomeSection title="Recently watched" more={more}>
      <ul className="grid grid-cols-3 gap-3 sm:gap-4 md:grid-cols-6">
        {plays.map((play) => {
          const { title, episode } = playTitle(play), when = formatRelative(play.played_at)
          return (
            <li key={play.id} className="min-w-0">
              <Poster key={play.poster_url} url={play.poster_url} title={title} className="aspect-2/3 w-full shadow-sm" />
              <p className="mt-2 truncate text-sm font-medium" title={title}>{title}</p>
              {episode ? <p className="truncate text-xs text-muted-foreground" title={episode}>{episode}</p> : null}
              <p className="flex items-center gap-1.5 text-xs text-muted-foreground"><span className="shrink-0" title={play.server_name}><ServiceIcon serviceType={play.service_type} className="size-3 text-xs" /></span><span className="truncate" title={when}>{when}</span></p>
            </li>
          )
        })}
      </ul>
    </HomeSection>
  )
}
