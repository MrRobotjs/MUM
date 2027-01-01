import { useState } from 'react'
import { ScrollButtons } from '../common/ScrollButtons'
import { DiscoverPoster } from './DiscoverPosters'
import { useCarousel } from '../../hooks/useCarousel'
import { useDiscoverStreamingServices, usePopularOnStreaming } from '../../hooks/useDiscover'
import { scrollRowFade } from '../../hooks/useScrollRow'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { type DiscoverMediaType, type DiscoverTitle } from '../../lib/discover'
import { popularServicesIn, type PopularService } from '../../lib/streamingServices'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

const PLACES = 10
const POSTER = 'relative ml-auto w-36 md:w-44'

/** A place in the ranking: its number, outlined, with the poster over the number's edge. */
const Place = ({ place, title }: { place: number; title?: DiscoverTitle }) => (
  <li className={cn('relative flex-none snap-start', place > 9 ? 'w-58 md:w-71' : 'w-50 md:w-61')}>
    <span aria-hidden="true" className={cn('absolute bottom-1.5 left-0 select-none text-right text-[6.65rem] leading-[0.74] font-extrabold text-background [paint-order:stroke] [-webkit-text-stroke:4px_var(--muted-foreground)] md:bottom-2 md:text-[8.15rem]',
      place > 9 ? 'w-26 tracking-[-0.1em] md:w-32' : 'w-17 tracking-[-0.06em] md:w-21')}>{place}</span>
    {title ? <><span className="sr-only">Number {place}</span><DiscoverPoster title={title} className={POSTER} /></> : <Skeleton className={cn(POSTER, 'aspect-2/3 rounded-lg')} />}
  </li>
)

const Ranking = ({ type, genre, services }: { type: DiscoverMediaType; genre?: number; services: PopularService[] }) => {
  const [picked, setPicked] = useState(services[0])
  const service = services.includes(picked) ? picked : services[0]
  const { titles, error } = usePopularOnStreaming(type, service, genre)
  const { row, edges, measure, scroll } = useCarousel(titles)
  return (
    <section aria-labelledby="popular-on-streaming">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 id="popular-on-streaming" className="text-xl font-semibold">Popular on streaming</h2>
          <p className="text-sm text-muted-foreground">Popular on {service.name} right now</p>
        </div>
        <div className="flex shrink-0 items-center gap-1"><ScrollButtons label="popular on streaming" edges={edges} scroll={scroll} /></div>
      </div>
      <Tabs value={service.id} onValueChange={(id) => setPicked(services.find((s) => s.id === id) ?? service)} className="mt-3 gap-0">
        <TabsList aria-label="Streaming service" className="-mx-1 flex h-auto w-auto justify-start gap-2 overflow-x-auto overflow-y-hidden rounded-none bg-transparent p-1 [scrollbar-width:none]">
          {services.map(({ id, name }) => (
            <TabsTrigger key={id} value={id} className="h-11 flex-none rounded-lg bg-muted px-3.5 text-foreground hover:bg-muted-foreground/25 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground md:h-9 dark:text-foreground dark:data-[state=active]:border-transparent dark:data-[state=active]:bg-primary dark:data-[state=active]:text-primary-foreground">{name}</TabsTrigger>
          ))}
        </TabsList>
        <TabsContent key={service.id} value={service.id}>
          {error || titles?.length === 0 ? (
            <p className="py-6 text-sm text-muted-foreground">{error ? `What’s popular on ${service.name} can’t be loaded right now.` : `TMDB lists no ${genre ? 'such ' : ''}${type === 'movie' ? 'movies' : 'TV shows'} on ${service.name} in your country.`}</p>
          ) : (
            <div ref={row} data-more={edges} onScroll={measure} className={cn('snap-x snap-proximity overflow-x-auto overflow-y-hidden scroll-smooth motion-reduce:scroll-auto py-4 [scrollbar-width:none]', scrollRowFade)}>
              <ol className="flex w-max gap-3 pr-2">
                {Array.from({ length: titles?.length ?? PLACES }, (_, i) => <Place key={titles?.[i].tmdb_id ?? `place-${i}`} place={i + 1} title={titles?.[i]} />)}
              </ol>
            </div>
          )}
        </TabsContent>
      </Tabs>
    </section>
  )
}

/** The ten most popular movies or TV shows on a streaming service in the viewer's country, with a tab per service; of one genre on its page. */
export const PopularOnStreaming = ({ type, genre }: { type: DiscoverMediaType; genre?: number }) => {
  const available = useDiscoverStreamingServices(type, useAccountDisplay().country)
  const services = popularServicesIn(available ?? [])
  return services.length ? <Ranking type={type} genre={genre} services={services} /> : null
}
