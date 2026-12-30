import { useState } from 'react'
import { Link, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faArrowUpRightFromSquare, faCircleExclamation, faDownload } from '@fortawesome/free-solid-svg-icons'
import { AlbumTypeBadge, StatusPill } from '../components/discover/StatusBadges'
import { AlbumArtists, MoreByArtist } from '../components/discover/AlbumArtists'
import { BlockTitleButton, BlockedNote } from '../components/discover/BlockTitleDialog'
import { Fact, FactSection } from '../components/discover/Facts'
import { FollowRequestButton } from '../components/discover/FollowRequestButton'
import { ManageTitleButtons } from '../components/discover/ManageTitlePanel'
import { RequestDialog } from '../components/discover/RequestDialog'
import { RequestTracker } from '../components/discover/RequestTracker'
import { AvailabilityList, useTitleRequest } from '../components/discover/TitleRequest'
import { ReportProblemButton, TitleIssues } from '../components/issues/TitleIssues'
import { Poster } from '../components/library/LibraryOverview'
import { useAuth } from '../contexts/AuthContext'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { useDiscoverAlbum } from '../hooks/useDiscover'
import { albumDiscs, albumId, describeTracks, trackLength, type AlbumTrack, type DiscoverAlbumDetails } from '../lib/music'
import { requestedStatus } from '../lib/discover'
import { requestableAlbum } from '../lib/requests'
import { formatCalendarDate } from '../util/calendarDates'
import { appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'

const BackToMusic = () => (
  <Button variant="ghost" size="sm" asChild>
    <Link to={appPaths.discoverMusic}><FontAwesomeIcon icon={faArrowLeft} />Music</Link>
  </Button>
)

const Tracks = ({ tracks }: { tracks: AlbumTrack[] }) => {
  const discs = albumDiscs(tracks)
  return (
    <div className="divide-y">
      {discs.map(({ disc, tracks: listed }) => (
        <div key={disc}>
          {discs.length > 1 ? <h3 className="bg-muted/50 px-4 py-2 text-xs font-semibold text-muted-foreground sm:px-6">Disc {disc}</h3> : null}
          <ol className="divide-y">
            {listed.map((track) => (
              <li key={track.position} className="flex items-center gap-4 px-4 py-3 sm:px-6">
                <span className="w-6 shrink-0 text-right text-sm text-muted-foreground tabular-nums">{track.position}</span>
                <span className="min-w-0 flex-1">
                  <span className="block font-medium wrap-break-word">{track.title}</span>
                  {track.artist ? <span className="block text-xs text-muted-foreground wrap-break-word">{track.artist}</span> : null}
                </span>
                <span className="shrink-0 text-sm text-muted-foreground tabular-nums">{track.duration_ms ? trackLength(track.duration_ms) : '—'}</span>
              </li>
            ))}
          </ol>
        </div>
      ))}
    </div>
  )
}

/** The panel beside the tracks: facts, where the album already is and its page elsewhere. */
const Facts = ({ album }: { album: DiscoverAlbumDetails }) => (
  <Card className="gap-0 self-start overflow-hidden py-0 text-sm">
    <div className="divide-y divide-border/70">
      {album.release_date ? <Fact label="Release date">{formatCalendarDate(album.release_date, 'full')}</Fact> : album.year ? <Fact label="Released">{album.year}</Fact> : null}
      <Fact label="Type">{[album.type || 'Album', ...album.kinds].join(', ')}</Fact>
      {album.label ? <Fact label="Label">{album.label}</Fact> : null}
      <FactSection label="Available on"><AvailabilityList availability={album.availability} /></FactSection>
      <div className="flex flex-wrap gap-x-4 gap-y-1 px-4 py-3">
        {[{ label: 'MusicBrainz', href: `https://musicbrainz.org/release-group/${album.id}` }, { label: 'ListenBrainz', href: `https://listenbrainz.org/album/${album.id}/` }].map((l) => (
          <a key={l.label} href={l.href} target="_blank" rel="noopener noreferrer" className="text-xs font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
            {l.label} <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="size-2.5" />
          </a>
        ))}
      </div>
    </div>
  </Card>
)

const PageSkeleton = () => (
  <div className="space-y-6">
    <BackToMusic />
    <Skeleton className="h-72 w-full rounded-xl" />
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]"><Skeleton className="h-96 w-full" /><Skeleton className="h-64 w-full" /></div>
  </div>
)

/** One album from the Music page: its cover, tracks and facts, which media servers already have it, and requesting it when the account may. */
export const DiscoverAlbumPage = () => {
  const { albumId: id } = useParams({ strict: false }) as { albumId?: string }
  const valid = albumId(id)
  const { album, error, loading } = useDiscoverAlbum(valid ? id : null)
  useBreadcrumbNames({ title: album?.title })
  const title = album ? requestableAlbum(album) : undefined
  const request = useTitleRequest(title, undefined)
  const [picking, setPicking] = useState(false)
  const { hasPermission, hasAnyPermission } = useAuth()

  if (loading && !album) return <PageSkeleton />
  if (!album || !title) {
    return (
      <div className="space-y-4">
        <BackToMusic />
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>This album can’t be shown</AlertTitle>
          <AlertDescription>{valid && error ? (error as Error).message : 'There is no such album.'}</AlertDescription>
        </Alert>
      </div>
    )
  }

  const { limit } = request
  // Someone who may request for others can still pick a person with requests left.
  const noneLeft = limit?.left === 0 && !request.forOthers
  // Problems can be reported for what's on a media server.
  const onServer = album.availability.length > 0
  const showsIssues = onServer && hasAnyPermission('view_issues', 'report_issues')

  return (
    <div className="space-y-6">
      <BackToMusic />
      {/* An open window stays until it closes, even once its request makes the album look requested. */}
      {request.offered || picking ? <RequestDialog details={title} open={picking} onOpenChange={setPicking} /> : null}
      <div className="relative overflow-hidden rounded-xl border bg-surface">
        {album.cover_url ? <img src={album.cover_url} alt="" className="absolute inset-0 h-full w-full scale-110 object-cover opacity-40 blur-2xl" /> : null}
        <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
        <div className="relative flex min-h-72 flex-col items-center gap-6 p-6 sm:flex-row sm:items-end sm:p-8">
          <Poster url={album.cover_url} title={album.title} className="aspect-square w-48 shrink-0 shadow-lg sm:w-56" />
          <div className="min-w-0 flex-1 space-y-2 text-center sm:text-left">
            <div className="flex flex-wrap justify-center gap-2 sm:justify-start">
              <AlbumTypeBadge type={album.type} size="md" />
              {album.blocked ? <StatusPill status="blocked" label="Blocked" /> : null}
              {album.availability.length ? <StatusPill status="available" label="Available" /> : null}
              {album.request ? <StatusPill {...requestedStatus(album.request)} /> : null}
            </div>
            <h1 className="text-3xl font-bold wrap-break-word sm:text-4xl">
              {album.title}{album.year ? <span className="ml-2 text-2xl font-normal whitespace-nowrap text-muted-foreground">({album.year})</span> : null}
            </h1>
            <p className="text-lg wrap-break-word">{album.artist}</p>
            <p className="text-sm text-muted-foreground">{[describeTracks(album.tracks), album.genres.join(', ')].filter(Boolean).join(' · ')}</p>
            {limit ? <p className={noneLeft ? 'text-sm text-status-warning' : 'text-sm text-muted-foreground'}>{limit.text}</p> : null}
            {album.blocked ? <BlockedNote reason={album.blocked_reason} /> : null}
          </div>
          <div className="flex flex-wrap justify-center gap-2 sm:max-w-md sm:justify-end">
            <ManageTitleButtons title={title} showsIssues={showsIssues}>
              {request.offered ? (
                <Button onClick={() => setPicking(true)} disabled={noneLeft}>
                  <FontAwesomeIcon icon={faDownload} />{request.canRequest ? 'Request' : 'Request for someone'}
                </Button>
              ) : null}
              <FollowRequestButton title={title} allowed={request.allowed} />
              {onServer && hasPermission('report_issues') ? <ReportProblemButton title={title} /> : null}
              <BlockTitleButton title={title} />
            </ManageTitleButtons>
          </div>
        </div>
        <RequestTracker title={title} />
      </div>

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <div className="min-w-0 space-y-6">
          {showsIssues ? <TitleIssues title={title} /> : null}
          <Card className="gap-0 overflow-hidden pb-0">
            <CardHeader className="border-b"><CardTitle>Tracks</CardTitle></CardHeader>
            <CardContent className="p-0">
              {album.tracks.length ? <Tracks tracks={album.tracks} /> : <p className="p-6 text-sm text-muted-foreground">No tracks are listed for this album yet.</p>}
            </CardContent>
          </Card>
        </div>
        <Facts album={album} />
      </div>
      <AlbumArtists key={`artists-${album.id}`} albumId={album.id} />
      <MoreByArtist key={`more-${album.id}`} albumId={album.id} />
      <p className="border-t pt-4 text-xs text-muted-foreground">Album details come from ListenBrainz and MusicBrainz, covers from the Cover Art Archive and artist pictures from Fanart.tv.</p>
    </div>
  )
}

export default DiscoverAlbumPage
