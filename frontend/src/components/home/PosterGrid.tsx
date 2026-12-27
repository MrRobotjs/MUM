import type { ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faLock } from '@fortawesome/free-solid-svg-icons'
import { Poster } from '../library/LibraryOverview'
import { ServiceIcon } from '../services/ServiceIcon'
import { HomeSection } from './HomeSection'

export type PosterGridItem = {
  id: string | number
  title: string
  subtitle: string | null
  when: string
  poster_url: string | null
  /** The server it is on, left out on profiles. */
  server_name?: string
  service_type?: string
  /** Only the person themselves sees it on their profile. */
  private?: boolean
}

/** Marks a title that other people don't see on your profile. */
export const PrivateMark = () => (
  <span role="img" aria-label="Only you see this" title="From a private library, so only you see it" className="absolute top-2 right-2 flex size-7 items-center justify-center rounded-full bg-black/75 text-white"><FontAwesomeIcon icon={faLock} className="size-3" /></span>
)

/** A section of titles with their posters, hidden while there are none. */
export const PosterGrid = ({ title, items, more }: { title: string; items: PosterGridItem[]; more?: ReactNode }) =>
  items.length ? (
    <HomeSection title={title} more={more}>
      <ul className="grid grid-cols-3 gap-3 sm:gap-4 md:grid-cols-6">
        {items.map((item) => (
          <li key={item.id} className="min-w-0">
            <div className="relative">
              <Poster key={item.poster_url} url={item.poster_url} title={item.title} className="aspect-2/3 w-full shadow-sm" />
              {item.private ? <PrivateMark /> : null}
            </div>
            <p className="mt-2 truncate text-sm font-medium" title={item.title}>{item.title}</p>
            {item.subtitle ? <p className="truncate text-xs text-muted-foreground" title={item.subtitle}>{item.subtitle}</p> : null}
            <p className="flex items-center gap-1.5 text-xs text-muted-foreground">{item.service_type ? <span className="shrink-0" title={item.server_name}><ServiceIcon serviceType={item.service_type} className="size-3 text-xs" /></span> : null}<span className="truncate" title={item.when}>{item.when}</span></p>
          </li>
        ))}
      </ul>
    </HomeSection>
  ) : null
