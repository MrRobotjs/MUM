import { useState, type ReactNode } from 'react'
import { Link, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faArrowRight, faArrowUpRightFromSquare, faBan, faCircleExclamation, faDownload, faFilm, faStar, faTag, faThumbsUp, faTriangleExclamation, faUserPlus, faUsers } from '@fortawesome/free-solid-svg-icons'
import { DISCOVER_ROW_ITEM, DiscoverRowItem, MediaTypeBadge, PersonCard, StatusPill } from '../components/discover/DiscoverPosters'
import { DiscoverSearchBar } from '../components/discover/DiscoverSearch'
import { AvailabilityList, RequestSeasonsDialog, RequestState, useTitleRequest } from '../components/discover/TitleRequest'
import { RequestForSomeoneDialog } from '../components/discover/RequestForSomeoneDialog'
import { BlockTitleDialog, useUnblockTitle } from '../components/discover/BlockTitleDialog'
import { IssueList } from '../components/issues/IssueList'
import { useAuth } from '../contexts/AuthContext'
import { useDiscoverFeature } from '../hooks/useDiscoverFeature'
import { behalfSeasons } from '../lib/requests'
import { SeasonList } from '../components/discover/SeasonList'
import { Poster, PosterCarousel } from '../components/library/LibraryOverview'
import { useDiscoverDetails } from '../hooks/useDiscover'
import { useIssueList } from '../hooks/useIssues'
import type { IssueFilter } from '../lib/issues'
import { describeMoney, describeRuntime, featuredCast, featuredCrew, describeSeasons, externalLinks, languageName, titleStatuses, tmdbScore, type DiscoverCollectionRef, type DiscoverDetails } from '../lib/discover'
import { formatCalendarDate } from '../util/calendarDates'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'

const BackToDiscover = () => (
  <Button variant="ghost" size="sm" asChild>
    <Link to={appPaths.discover}><FontAwesomeIcon icon={faArrowLeft} />Discover</Link>
  </Button>
)

/** Open issues about this title that you may read. Hidden when there are none. */
const TitleIssues = ({ details }: { details: DiscoverDetails }) => {
  const filter: IssueFilter = { media_type: details.media_type, tmdb_id: details.tmdb_id, status: 'open' }
  const { issues } = useIssueList(filter)
  if (!issues?.length) return null
  return (
    <Card>
      <CardHeader><CardTitle>Open issues</CardTitle></CardHeader>
      <CardContent><IssueList filter={filter} empty="" /></CardContent>
    </Card>
  )
}

/** The movie series this title belongs to, opening its page. */
const CollectionCard = ({ collection }: { collection: DiscoverCollectionRef }) => (
  <div className="relative overflow-hidden rounded-xl border bg-surface">
    {collection.backdrop_url ? <img src={collection.backdrop_url} alt="" className="absolute inset-0 h-full w-full object-cover opacity-50" /> : null}
    <div className="absolute inset-0 bg-linear-to-r from-surface via-surface/70 to-surface/20" />
    <div className="relative flex min-h-20 items-center justify-between gap-3 p-4">
      <span className="min-w-0 font-semibold wrap-break-word">{collection.name}</span>
      <Button size="sm" variant="secondary" asChild><Link {...appLinks.discoverCollection(collection.id)}>View</Link></Button>
    </div>
  </div>
)

const Fact = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="flex justify-between gap-4 px-4 py-2.5">
    <span className="font-semibold whitespace-nowrap">{label}</span>
    <span className="min-w-0 text-right text-muted-foreground wrap-break-word">{children}</span>
  </div>
)

const FactSection = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="space-y-2 px-4 py-3">
    <p className="font-semibold">{label}</p>
    {children}
  </div>
)

/** The panel beside the overview: score, facts, streaming services, where it
 * already is and links to the title elsewhere. */
const Facts = ({ details }: { details: DiscoverDetails }) => {
  const seasons = describeSeasons(details.seasons)
  const score = tmdbScore(details.rating)
  const language = languageName(details.original_language)
  const isShow = details.media_type === 'tv'
  // Without TMDB only the IMDb link is known to be right.
  const links = externalLinks(details).filter((l) => details.source === 'tmdb' || l.label === 'IMDb')
  return (
    <Card className="gap-0 overflow-hidden py-0 text-sm">
      <div className="divide-y divide-border/70">
        {score ? (
          <div className="flex items-center gap-2 px-4 py-3" title="TMDB user score">
            <FontAwesomeIcon icon={faStar} className="text-yellow-400" />
            <span className="font-semibold">{score}</span>
            <span className="text-muted-foreground">TMDB</span>
          </div>
        ) : null}
        {details.status ? <Fact label="Status">{details.status}</Fact> : null}
        {details.release_date ? <Fact label={isShow ? 'First aired' : 'Release date'}>{formatCalendarDate(details.release_date, 'full')}</Fact> : null}
        {seasons ? <Fact label="Seasons">{seasons}</Fact> : null}
        {describeMoney(details.revenue) ? <Fact label="Revenue">{describeMoney(details.revenue)}</Fact> : null}
        {describeMoney(details.budget) ? <Fact label="Budget">{describeMoney(details.budget)}</Fact> : null}
        {language ? <Fact label="Original language">{language}</Fact> : null}
        {details.countries.length ? <Fact label={details.countries.length === 1 ? 'Production country' : 'Production countries'}>{details.countries.map((c) => <span key={c} className="block">{c}</span>)}</Fact> : null}
        {details.studios.length ? <Fact label={isShow ? 'Network' : 'Studios'}>{details.studios.map((s) => <span key={s} className="block">{s}</span>)}</Fact> : null}
        {details.streaming.length ? (
          <FactSection label="Currently streaming on">
            <ul className="flex flex-wrap gap-2">
              {details.streaming.map((p) => (
                <li key={p.name} title={p.name}>
                  {p.logo_url ? <img src={p.logo_url} alt={p.name} className="size-10 rounded-lg ring-1 ring-border" loading="lazy" /> : <Badge variant="outline">{p.name}</Badge>}
                </li>
              ))}
            </ul>
          </FactSection>
        ) : null}
        <FactSection label="Available on"><AvailabilityList availability={details.availability} /></FactSection>
        {links.length ? (
          <div className="flex flex-wrap gap-x-4 gap-y-1 px-4 py-3">
            {links.map((l) => (
              <a key={l.label} href={l.href} target="_blank" rel="noopener noreferrer" className="text-xs font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
                {l.label} <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="size-2.5" />
              </a>
            ))}
          </div>
        ) : null}
      </div>
    </Card>
  )
}

const PageSkeleton = () => (
  <div className="space-y-6">
    <Skeleton className="h-9 w-full" />
    <Skeleton className="h-80 w-full rounded-xl" />
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
      <div className="space-y-3"><Skeleton className="h-6 w-1/3" /><Skeleton className="h-24 w-full" /></div>
      <Skeleton className="h-64 w-full" />
    </div>
  </div>
)

/**
 * One movie or show from Discover: its backdrop, facts and credits from TMDB,
 * which media servers already have it, and requesting it when the account may.
 */
export const DiscoverTitlePage = () => {
  const { mediaType, tmdbId } = useParams({ strict: false }) as { mediaType?: string; tmdbId?: string }
  const { tvdb } = useSearch({ strict: false }) as { tvdb?: number }
  // A new title starts with nothing picked.
  return <DiscoverTitleView key={`${mediaType}/${tmdbId}`} mediaType={mediaType} tmdbId={tmdbId} tvdb={tvdb} />
}

const DiscoverTitleView = ({ mediaType, tmdbId, tvdb }: { mediaType?: string; tmdbId?: string; tvdb?: number }) => {
  const id = Number(tmdbId)
  const valid = (mediaType === 'movie' || mediaType === 'tv') && Number.isSafeInteger(id) && id > 0 && id <= 2147483648
  const { details, error, loading } = useDiscoverDetails(valid ? { media_type: mediaType, tmdb_id: id, tvdb_id: tvdb } : null)
  const request = useTitleRequest(details, details)
  const request4K = useTitleRequest(details, details, true)
  const [picking, setPicking] = useState<'standard' | '4k' | 'someone' | 'block' | null>(null)
  const { unblock, unblocking } = useUnblockTitle()
  const { isAdministrator, hasPermission, hasAnyPermission } = useAuth()
  const { allows } = useDiscoverFeature()

  if (!valid) return <div className="space-y-4"><DiscoverSearchBar /><BackToDiscover /><p className="text-sm text-muted-foreground">There is no such title.</p></div>
  if (loading && !details) return <PageSkeleton />
  if (error || !details) {
    return (
      <div className="space-y-4">
        <DiscoverSearchBar />
        <BackToDiscover />
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>This title can’t be shown</AlertTitle>
          <AlertDescription>{error ? (error as Error).message : 'No details.'}</AlertDescription>
        </Alert>
      </div>
    )
  }

  const runtime = describeRuntime(details)
  const crew = featuredCrew(details.crew)
  const credits = (part: 'crew' | 'cast') => appLinks.discoverCredits(details, part)
  const isShow = details.media_type === 'tv'
  // A show's seasons are picked in the request dialog; a movie is requested straight away.
  const heroRequest = (fourK: boolean) => (isShow ? setPicking(fourK ? '4k' : 'standard') : void (fourK ? request4K : request).send())
  const sending = request.sending || request4K.sending
  // Both buttons share one allowance; with none left there's nothing to open.
  const limit = request.canRequest ? request.limit : request4K.canRequest ? request4K.limit : null
  const noneLeft = limit?.left === 0
  // Administrators can ask for someone else while any of it is missing.
  const forSomeone = isAdministrator && !details.blocked && allows(details.media_type) && (isShow ? behalfSeasons(details).length > 0 : details.availability.length === 0)
  // Problems can be reported for what's on a media server, by anyone who may request it.
  const onServer = details.availability.length > 0
  const canReport = onServer && hasPermission('report_issues')

  return (
    <div className="space-y-6">
      <DiscoverSearchBar />
      {isShow && request.canRequest ? <RequestSeasonsDialog details={details} request={request} open={picking === 'standard'} onOpenChange={(open) => setPicking(open ? 'standard' : null)} /> : null}
      {isShow && request4K.canRequest ? <RequestSeasonsDialog details={details} request={request4K} open={picking === '4k'} onOpenChange={(open) => setPicking(open ? '4k' : null)} /> : null}
      {forSomeone ? <RequestForSomeoneDialog details={details} open={picking === 'someone'} onOpenChange={(open) => setPicking(open ? 'someone' : null)} /> : null}
      {isAdministrator && !details.blocked ? <BlockTitleDialog title={details} open={picking === 'block'} onOpenChange={(open) => setPicking(open ? 'block' : null)} /> : null}
      <div className="relative overflow-hidden rounded-xl border bg-surface">
        {details.backdrop_url ? <img src={details.backdrop_url} alt="" className="absolute inset-0 h-full w-full object-cover opacity-40" /> : null}
        <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
        <div className="relative flex min-h-80 flex-col items-center gap-6 p-6 sm:flex-row sm:items-end sm:p-8">
          <Poster url={details.poster_url} title={details.title} className="aspect-2/3 w-40 shrink-0 shadow-lg sm:w-48" />
          <div className="min-w-0 flex-1 space-y-2 text-center sm:text-left">
            <div className="flex flex-wrap justify-center gap-2 sm:justify-start">
              <MediaTypeBadge kind={details.media_type} className="px-3 py-1 text-sm" />
              {titleStatuses(details).map((s) => <StatusPill key={s.label} status={s.status} label={s.label} />)}
            </div>
            <h1 className="text-3xl font-bold wrap-break-word sm:text-4xl">
              {details.title}{details.year ? <span className="ml-2 text-2xl font-normal text-muted-foreground">({details.year})</span> : null}
            </h1>
            <p className="text-sm text-muted-foreground">{[runtime, details.genres.join(', ')].filter(Boolean).join(' · ')}</p>
            {limit ? <p className={noneLeft ? 'text-sm text-status-warning' : 'text-sm text-muted-foreground'}>{limit.text}</p> : null}
            {details.blocked ? <p className="text-sm text-muted-foreground">Blocked from requests{details.blocked_reason ? `: ${details.blocked_reason}` : ''}. Members don’t see it.</p> : null}
          </div>
          <div className="flex flex-wrap justify-center gap-2">
            {details.trailer_url ? (
              <Button variant="outline" asChild>
                <a href={details.trailer_url} target="_blank" rel="noopener noreferrer"><FontAwesomeIcon icon={faFilm} />Watch trailer</a>
              </Button>
            ) : null}
            {request.canRequest ? (
              <Button onClick={() => heroRequest(false)} disabled={sending || noneLeft}>
                {request.sending ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faDownload} />}Request
              </Button>
            ) : null}
            {request4K.canRequest ? (
              <Button variant={request.canRequest ? 'outline' : 'default'} onClick={() => heroRequest(true)} disabled={sending || noneLeft}>
                {request4K.sending ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faDownload} />}Request in 4K
              </Button>
            ) : null}
            {forSomeone ? (
              <Button variant={request.canRequest || request4K.canRequest ? 'outline' : 'default'} onClick={() => setPicking('someone')} disabled={sending}>
                <FontAwesomeIcon icon={faUserPlus} />Request for someone
              </Button>
            ) : null}
            {canReport ? (
              <Button variant="outline" asChild>
                <Link {...appLinks.newIssue(details)}><FontAwesomeIcon icon={faTriangleExclamation} />Report a problem</Link>
              </Button>
            ) : null}
            {isAdministrator ? (
              details.blocked ? (
                <Button variant="outline" onClick={() => void unblock(details)} disabled={unblocking}>{unblocking ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faBan} />}Unblock</Button>
              ) : (
                <Button variant="outline" onClick={() => setPicking('block')}><FontAwesomeIcon icon={faBan} />Block requests</Button>
              )
            ) : null}
          </div>
        </div>
      </div>

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <div className="min-w-0 space-y-6">
          {details.tagline ? <p className="text-lg italic text-muted-foreground">{details.tagline}</p> : null}
          <section className="space-y-2">
            <h2 className="text-xl font-semibold">Overview</h2>
            <p className="text-sm leading-relaxed">{details.overview || 'No overview.'}</p>
          </section>
          {crew.length ? (
            <div className="space-y-3">
              <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3">
                {crew.map((c) => (
                  <div key={`${c.job}|${c.name}`}>
                    <dt className="text-sm font-semibold">{c.job}</dt>
                    <dd className="text-sm text-muted-foreground">
                      {c.id > 0 ? <Link {...appLinks.discoverPerson(c.id)} className="underline-offset-4 hover:text-foreground hover:underline">{c.name}</Link> : c.name}
                    </dd>
                  </div>
                ))}
              </dl>
              {details.crew.length > crew.length ? (
                <div className="flex justify-end">
                  <Button variant="ghost" size="sm" asChild><Link {...credits('crew')}>View full crew<FontAwesomeIcon icon={faArrowRight} /></Link></Button>
                </div>
              ) : null}
            </div>
          ) : null}
          {details.keywords.length ? (
            <ul className="flex flex-wrap gap-2" aria-label="Tags">
              {details.keywords.map((k) => (
                <li key={k.id}>
                  <Badge variant="outline" className="rounded-full px-3 py-1 transition-colors hover:border-foreground/30 hover:bg-accent" asChild>
                    <Link {...appLinks.discoverKeyword(k.id, details.media_type)} className="gap-1.5"><FontAwesomeIcon icon={faTag} className="size-3" />{k.name}</Link>
                  </Badge>
                </li>
              ))}
            </ul>
          ) : null}
          {details.request ? <RequestState title={details} /> : null}
          {details.request_4k ? <RequestState title={details} fourK /> : null}
          {onServer && hasAnyPermission('view_issues', 'report_issues') ? <TitleIssues details={details} /> : null}
          {isShow ? (
            <Card>
              <CardHeader><CardTitle>Seasons</CardTitle></CardHeader>
              <CardContent>
                <SeasonList details={details} />
              </CardContent>
            </Card>
          ) : null}
        </div>
        <div className="space-y-4 self-start">
          {details.collection ? <CollectionCard collection={details.collection} /> : null}
          <Facts details={details} />
        </div>
      </div>

      {details.cast.length ? (
        <PosterCarousel icon={faUsers} title="Cast" label="cast"
          action={details.cast.length > featuredCast(details.cast).length ? <Button variant="ghost" size="sm" asChild><Link {...credits('cast')}>View full cast<FontAwesomeIcon icon={faArrowRight} /></Link></Button> : undefined}>
          {featuredCast(details.cast).map((c, i) => <PersonCard key={`${c.name}-${i}`} personId={c.id} name={c.name} role={c.character} photo={c.profile_url} className={`${DISCOVER_ROW_ITEM} py-2`} />)}
        </PosterCarousel>
      ) : null}

      {details.recommendations.length ? (
        <PosterCarousel icon={faThumbsUp} title="Recommended" label="recommended titles">
          {details.recommendations.map((t) => <DiscoverRowItem key={`${t.media_type}-${t.tmdb_id}`} title={t} />)}
        </PosterCarousel>
      ) : null}

      <p className="border-t pt-4 text-xs text-muted-foreground">
        {details.source === 'tmdb' ? 'This product uses the TMDB API but is not endorsed or certified by TMDB.' : `Details come from ${isShow ? 'Sonarr' : 'Radarr'} because TMDB isn’t available.`}
        {details.streaming.length ? ' Streaming services come from JustWatch.' : ''}
      </p>
    </div>
  )
}

export default DiscoverTitlePage
