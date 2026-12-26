import type { ReactNode } from 'react'
import { Poster } from '../library/LibraryOverview'
import { ServiceIcon } from '../services/ServiceIcon'
import { HomeSection } from './HomeSection'

export type PosterGridItem = { id: string | number; title: string; subtitle: string | null; when: string; poster_url: string | null; server_name: string; service_type: string }

/** A Home section of titles with their posters, hidden while there are none. */
export const PosterGrid = ({ title, items, more }: { title: string; items: PosterGridItem[]; more?: ReactNode }) =>
  items.length ? (
    <HomeSection title={title} more={more}>
      <ul className="grid grid-cols-3 gap-3 sm:gap-4 md:grid-cols-6">
        {items.map((item) => (
          <li key={item.id} className="min-w-0">
            <Poster key={item.poster_url} url={item.poster_url} title={item.title} className="aspect-2/3 w-full shadow-sm" />
            <p className="mt-2 truncate text-sm font-medium" title={item.title}>{item.title}</p>
            {item.subtitle ? <p className="truncate text-xs text-muted-foreground" title={item.subtitle}>{item.subtitle}</p> : null}
            <p className="flex items-center gap-1.5 text-xs text-muted-foreground"><span className="shrink-0" title={item.server_name}><ServiceIcon serviceType={item.service_type} className="size-3 text-xs" /></span><span className="truncate" title={item.when}>{item.when}</span></p>
          </li>
        ))}
      </ul>
    </HomeSection>
  ) : null
