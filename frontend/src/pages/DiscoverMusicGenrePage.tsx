import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation } from '@fortawesome/free-solid-svg-icons'
import { PageHeader } from '../components/common/PageHeader'
import { AllAlbums, MusicNotice } from '../components/discover/AllAlbums'
import { AlbumCover, DISCOVER_ROW_ITEM } from '../components/discover/DiscoverPosters'
import { DiscoverRow, LoadingRow } from '../components/discover/DiscoverRow'
import { DiscoverSearchField } from '../components/discover/DiscoverSearch'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { useMusicGenreRows } from '../hooks/useDiscover'
import { useDiscoverSearchInput } from '../hooks/useDiscoverSearchInput'
import { genreName, musicGenreTitle, musicRowNote, musicSearch, readMusicGenre } from '../lib/music'
import { appLinks, appPaths } from '../router/appLinks'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

/** The genre's rows, filling in from the top while the charts are read. */
const GenreRows = ({ genre }: { genre: string }) => {
  const { rows, more, error, retry } = useMusicGenreRows(genre)
  return (
    <>
      {rows?.map((row) => (
        <DiscoverRow key={row.id} title={row.title} description={musicRowNote(row.id)} all={{ to: appPaths.discoverMusic, search: row.browse }}>
          {row.results.map((album) => <AlbumCover key={album.id} album={album} className={`${DISCOVER_ROW_ITEM} py-2`} />)}
        </DiscoverRow>
      ))}
      {more ? (
        <div className="space-y-4">
          <p role="status" className="text-sm text-muted-foreground">{rows?.length ? 'Loading more rows.' : 'Loading the rows.'} This can take a minute or two the first time.</p>
          <LoadingRow square />
        </div>
      ) : null}
      {error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>{rows?.length ? 'Some rows can’t be shown' : 'The rows can’t be shown'}</AlertTitle>
          <AlertDescription>
            {(error as Error).message}
            <Button variant="outline" size="sm" className="mt-2" onClick={retry}>Try again</Button>
          </AlertDescription>
        </Alert>
      ) : null}
    </>
  )
}

/** One genre's rows and albums, or what a search inside the genre finds. */
const GenreAlbums = ({ genre }: { genre: string }) => {
  const title = musicGenreTitle(genre)
  const all = { genres: [genre] }
  const { q } = musicSearch(useSearch({ strict: false }) as Record<string, unknown>)
  const navigate = useNavigate()
  const input = useDiscoverSearchInput(q, (next) => void navigate({ ...appLinks.discoverMusicGenre(genre), search: next ? { q: next } : {}, replace: true }), 600)
  useBreadcrumbNames({ title: genreName(genre) })

  return (
    <div className="space-y-6">
      {/* On a phone the results start at the top of the screen. */}
      <div className={q ? 'hidden md:block' : undefined}>
        <PageHeader title={title} description="Popular, new and all-time favourite albums to browse and request." />
      </div>
      <DiscoverSearchField {...input} label={`Search ${title}`} />
      {q ? (
        <AllAlbums query={{ q, ...all }} empty={
          <span className="flex flex-col items-start gap-3">
            Nothing found for “{q}” in {title}.
            <Button variant="outline" onClick={() => void navigate({ to: appPaths.discoverMusic, search: { q } })}>Search all music</Button>
          </span>
        } />
      ) : (
        <div className="space-y-8">
          <GenreRows genre={genre} />
          <section aria-labelledby="all-albums" className="space-y-4">
            <div className="flex items-center justify-between gap-3">
              <div className="min-w-0">
                <h2 id="all-albums" className="text-xl font-semibold">All {title}</h2>
                <p className="text-sm text-muted-foreground">Among the 1,000 most played releases of this week</p>
              </div>
              <Button variant="ghost" className="shrink-0" asChild><Link to={appPaths.discoverMusic} search={all} state={{ filtering: true }}>Sort and filter</Link></Button>
            </div>
            <AllAlbums query={all} empty={`No ${title} are among them right now.`} />
          </section>
        </div>
      )}
      <MusicNotice />
    </div>
  )
}

/** One music genre: what is played this week, what is new, the favourites of all time, the decades and then all of it. */
export const DiscoverMusicGenrePage = () => {
  const genre = readMusicGenre((useParams({ strict: false }) as { genre?: string }).genre)
  if (!genre) {
    return (
      <Alert variant="destructive">
        <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
        <AlertTitle>This genre can’t be shown</AlertTitle>
        <AlertDescription>
          There is no such genre.
          <Button variant="outline" size="sm" className="mt-2" asChild><Link to={appPaths.discoverMusic}>All music</Link></Button>
        </AlertDescription>
      </Alert>
    )
  }
  // Another genre starts with its own search and rows.
  return <GenreAlbums key={genre} genre={genre} />
}

export default DiscoverMusicGenrePage
