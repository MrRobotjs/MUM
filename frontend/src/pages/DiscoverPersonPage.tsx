import { useEffect, useState } from 'react'
import { Link, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faArrowUpRightFromSquare, faCircleExclamation, faUser } from '@fortawesome/free-solid-svg-icons'
import { DISCOVER_GRID, DiscoverPoster } from '../components/discover/DiscoverPosters'
import { DiscoverSearchBar } from '../components/discover/DiscoverSearch'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { useDiscoverPerson } from '../hooks/useDiscover'
import { describeLifespan, type DiscoverCredit, type DiscoverMediaType } from '../lib/discover'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

type Filter = 'all' | DiscoverMediaType

/** The header's backdrops, fading from one to the next; one stays put when motion is reduced. */
const BackdropFader = ({ urls }: { urls: string[] }) => {
  const [shown, setShown] = useState(0)
  useEffect(() => {
    if (urls.length < 2 || window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return
    const timer = window.setInterval(() => setShown((i) => (i + 1) % urls.length), 6000)
    return () => window.clearInterval(timer)
  }, [urls.length])
  return urls.map((url, i) => (
    <img key={url} src={url} alt="" className={cn('absolute inset-0 h-full w-full object-cover transition-opacity duration-1000', i === shown % urls.length ? 'opacity-40' : 'opacity-0')} />
  ))
}

const Credits = ({ heading, credits, filter, cast }: { heading: string; credits: DiscoverCredit[]; filter: Filter; cast: boolean }) => {
  const shown = credits.filter((c) => filter === 'all' || c.media_type === filter)
  if (shown.length === 0) return null
  return (
    <section className="space-y-4">
      <h2 className="text-xl font-semibold">{heading}</h2>
      <div className={DISCOVER_GRID}>
        {shown.map((c) => (
          <div key={`${c.media_type}-${c.tmdb_id}`} className="min-w-0">
            <DiscoverPoster title={c} />
            {c.role ? <p className="mt-2 truncate text-center text-xs text-muted-foreground" title={c.role}>{cast ? `as ${c.role}` : c.role}</p> : null}
          </div>
        ))}
      </div>
    </section>
  )
}

/** An actor's or crew member's page: who they are and what they worked on. */
export const DiscoverPersonPage = () => {
  const { personId } = useParams({ strict: false }) as { personId?: string }
  const id = Number(personId)
  const valid = Number.isSafeInteger(id) && id > 0 && id <= 2147483648
  const { person, error, loading } = useDiscoverPerson(valid ? id : null)
  useBreadcrumbNames({ title: person?.name })
  const [filter, setFilter] = useState<Filter>('all')
  const [fullBio, setFullBio] = useState(false)
  const [photoFailed, setPhotoFailed] = useState(false)

  if (!valid || error) {
    return (
      <div className="space-y-6">
        <DiscoverSearchBar />
        <Button variant="ghost" size="sm" asChild><Link to={appPaths.discover}><FontAwesomeIcon icon={faArrowLeft} />Discover</Link></Button>
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>This person can’t be shown</AlertTitle>
          <AlertDescription>{error ? (error as Error).message : 'There is no such person.'}</AlertDescription>
        </Alert>
      </div>
    )
  }
  if (loading || !person) {
    return (
      <div className="space-y-6">
        <DiscoverSearchBar />
        <div className="flex flex-col items-center gap-6 rounded-xl border bg-surface p-6 sm:p-8 lg:flex-row lg:items-start">
          <Skeleton className="size-36 shrink-0 rounded-full lg:size-44" />
          <div className="w-full space-y-3"><Skeleton className="h-10 w-72" /><Skeleton className="h-4 w-56" /><Skeleton className="h-24 w-full" /></div>
        </div>
        <div className={DISCOVER_GRID}>{Array.from({ length: 12 }).map((_, i) => <Skeleton key={i} className="aspect-2/3 w-full rounded-lg" />)}</div>
      </div>
    )
  }

  const facts = [describeLifespan(person), person.place_of_birth].filter(Boolean).join(' | ')
  const links = [{ label: 'TMDB', href: `https://www.themoviedb.org/person/${person.id}` }, ...(person.imdb_id ? [{ label: 'IMDb', href: `https://www.imdb.com/name/${person.imdb_id}/` }] : [])]
  const appearances = <Credits key="cast" heading="Appearances" credits={person.cast} filter={filter} cast />
  const crew = <Credits key="crew" heading="Crew" credits={person.crew} filter={filter} cast={false} />

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      <div className="relative overflow-hidden rounded-xl border bg-surface">
        <BackdropFader urls={person.backdrops} />
        <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
        <div className={cn('relative flex flex-col items-center gap-6 p-6 sm:p-8 lg:flex-row', person.biography && 'lg:items-start')}>
          <div className="flex size-36 shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted/40 ring-1 ring-border lg:size-44">
            {person.profile_url && !photoFailed ? <img src={person.profile_url} alt="" className="h-full w-full object-cover" onError={() => setPhotoFailed(true)} />
              : <FontAwesomeIcon icon={faUser} className="text-6xl text-muted-foreground/50" />}
          </div>
          <div className="w-full min-w-0 space-y-3 text-center lg:text-left">
            <div className="flex flex-col items-center gap-3 lg:flex-row lg:justify-between">
              <h1 className="text-3xl font-bold wrap-break-word lg:text-4xl">{person.name}</h1>
              <Tabs value={filter} onValueChange={(next) => setFilter(next as Filter)}>
                <TabsList>
                  <TabsTrigger value="all">All</TabsTrigger>
                  <TabsTrigger value="movie">Movies</TabsTrigger>
                  <TabsTrigger value="tv">TV Shows</TabsTrigger>
                </TabsList>
              </Tabs>
            </div>
            <div className="flex flex-wrap justify-center gap-x-3 gap-y-1 lg:justify-start">
              {links.map((l) => (
                <a key={l.label} href={l.href} target="_blank" rel="noopener noreferrer" className="text-xs font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
                  {l.label} <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="size-2.5" />
                </a>
              ))}
            </div>
            {facts ? <p className="text-sm">{facts}</p> : null}
            {person.also_known_as.length ? <p className="text-sm text-muted-foreground">Also known as: {person.also_known_as.join(', ')}</p> : null}
            {person.biography ? (
              <button type="button" onClick={() => setFullBio((open) => !open)} aria-expanded={fullBio} title={fullBio ? 'Show less' : 'Show more'}
                className="block w-full cursor-pointer rounded-md text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                <p className={cn('text-sm leading-relaxed whitespace-pre-line lg:text-base', !fullBio && 'line-clamp-6')}>{person.biography}</p>
              </button>
            ) : null}
          </div>
        </div>
      </div>
      {person.known_for_department === 'Acting' ? [appearances, crew] : [crew, appearances]}
      {[...person.cast, ...person.crew].some((c) => filter === 'all' || c.media_type === filter) ? null
        : <p className="text-sm text-muted-foreground">TMDB lists no {filter === 'movie' ? 'movies' : filter === 'tv' ? 'TV shows' : 'movies or TV shows'} for this person.</p>}
      <p className="border-t pt-4 text-xs text-muted-foreground">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
    </div>
  )
}

export default DiscoverPersonPage
