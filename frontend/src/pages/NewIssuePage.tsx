import { useState } from 'react'
import { useNavigate, useRouter, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../contexts/AlertContext'
import { useDiscoverFeature } from '../hooks/useDiscoverFeature'
import { useDiscoverAlbum, useDiscoverDetails } from '../hooks/useDiscover'
import { useIssueServers, useRefreshIssues } from '../hooks/useIssues'
import type { DiscoverDetails } from '../lib/discover'
import {
  ISSUE_KINDS, ISSUE_MESSAGE_MAX, ISSUE_SUBJECT_MAX, ISSUE_VISIBILITY, issueInputProblem, issueKinds, reportIssue,
  type IssueInput, type IssueKind, type IssueVisibility,
} from '../lib/issues'
import { albumDiscs, trackLength, type AlbumTrack, type DiscoverAlbumDetails } from '../lib/music'
import { titleName, titleRef, type DescribedTitleRef } from '../lib/requests'
import { IssueTitlePicker } from '../components/issues/IssueTitlePicker'
import { SwitchRow } from '../components/common/SwitchRow'
import { SimilarIssues } from '../components/issues/SimilarIssues'
import { CardActions } from '../components/common/CardActions'
import { PageHeader } from '../components/common/PageHeader'
import { Poster } from '../components/library/LibraryOverview'
import { appLinks } from '../router/appLinks'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'

const WHOLE = 'whole'
const NONE = 'none'

/** The attached title's picture and name. */
const ChosenPicture = ({ title, artist, year, url, square, onRemove }: { title: string; artist?: string; year: number | null; url: string | null; square?: boolean; onRemove: () => void }) => (
  <div className="flex items-center gap-3 rounded-lg border p-2">
    <Poster url={url} title={title} className={cn('w-10 shrink-0', square ? 'aspect-square' : 'aspect-2/3')} />
    <span className="min-w-0 flex-1 truncate text-sm font-medium">{titleName({ title, artist, year })}</span>
    <Button type="button" variant="ghost" size="sm" onClick={onRemove} aria-label="Remove the title"><FontAwesomeIcon icon={faXmark} /></Button>
  </div>
)

/** The attached movie or show, with season and episode pickers for a show. */
const ChosenTitle = ({ details, season, episode, onSeason, onEpisode, onRemove }: {
  details: DiscoverDetails; season: string; episode: string; onSeason: (v: string) => void; onEpisode: (v: string) => void; onRemove: () => void
}) => {
  const chosen = details.media_type === 'tv' ? details.seasons.find((s) => String(s.season_number) === season) : undefined
  return (
    <div className="space-y-4">
      <ChosenPicture title={details.title} year={details.year} url={details.poster_url} onRemove={onRemove} />
      {details.media_type === 'tv' ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="issue-season">Season</Label>
            <Select value={season} onValueChange={(v) => { onSeason(v); onEpisode(WHOLE) }}>
              <SelectTrigger id="issue-season" className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={WHOLE}>Whole show</SelectItem>
                {details.seasons.map((s) => <SelectItem key={s.season_number} value={String(s.season_number)}>{s.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-2">
            <Label htmlFor="issue-episode">Episode</Label>
            <Select value={episode} onValueChange={onEpisode} disabled={!chosen || chosen.episode_count === 0}>
              <SelectTrigger id="issue-episode" className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={WHOLE}>Whole season</SelectItem>
                {Array.from({ length: Math.min(chosen?.episode_count ?? 0, 500) }, (_, i) => <SelectItem key={i + 1} value={String(i + 1)}>Episode {i + 1}</SelectItem>)}
              </SelectContent>
            </Select>
          </div>
        </div>
      ) : null}
    </div>
  )
}

const trackKey = (track: AlbumTrack) => `${track.disc}-${track.position}`

const TrackOption = ({ track }: { track: AlbumTrack }) => (
  <SelectItem value={trackKey(track)} className="*:[span]:last:min-w-0 *:[span]:last:flex-1">
    <span className="w-6 shrink-0 text-right text-muted-foreground tabular-nums">{track.position}</span>
    <span className="min-w-0 flex-1 truncate">{track.title}</span>
    {track.duration_ms ? <span className="shrink-0 text-muted-foreground tabular-nums">{trackLength(track.duration_ms)}</span> : null}
  </SelectItem>
)

/** The attached album, with a track picker when its tracks are known. */
const ChosenAlbum = ({ album, track, onTrack, onRemove }: { album: DiscoverAlbumDetails; track: AlbumTrack | undefined; onTrack: (v: string) => void; onRemove: () => void }) => {
  const discs = albumDiscs(album.tracks)
  return (
    <div className="space-y-4">
      <ChosenPicture title={album.title} artist={album.artist} year={album.year} url={album.cover_url} square onRemove={onRemove} />
      {album.tracks.length ? (
        <div className="space-y-2">
          <Label htmlFor="issue-track">Track <span className="font-normal text-muted-foreground">(optional)</span></Label>
          <Select value={track ? trackKey(track) : WHOLE} onValueChange={onTrack}>
            <SelectTrigger id="issue-track" className="w-full">
              <SelectValue><span className="truncate">{track ? `${discs.length > 1 ? `Disc ${track.disc} · ` : ''}${track.position} · ${track.title}` : 'Whole album'}</span></SelectValue>
            </SelectTrigger>
            <SelectContent className="max-w-(--radix-select-trigger-width)">
              <SelectItem value={WHOLE}><span className="w-6 shrink-0" />Whole album</SelectItem>
              {discs.length > 1 ? discs.map(({ disc, tracks }) => (
                <SelectGroup key={disc}>
                  <SelectLabel>Disc {disc}</SelectLabel>
                  {tracks.map((t) => <TrackOption key={trackKey(t)} track={t} />)}
                </SelectGroup>
              )) : album.tracks.map((t) => <TrackOption key={trackKey(t)} track={t} />)}
            </SelectContent>
          </Select>
        </div>
      ) : null}
    </div>
  )
}

/**
 * Reports an issue: a subject, what kind of problem, and optionally the movie,
 * show or album and the server it's about. Public issues can be read by anyone who
 * may view issues; account issues are always private. Opens the issue once
 * it's sent.
 */
export const NewIssuePage = () => {
  const search = useSearch({ strict: false }) as { media_type?: 'movie' | 'tv' | 'album'; tmdb_id?: number; album_id?: string; tvdb?: number }
  const fromTitle: DescribedTitleRef | null = search.media_type === 'album' ? (search.album_id ? { media_type: 'album', album_id: search.album_id } : null) : search.media_type && search.tmdb_id ? { media_type: search.media_type, tmdb_id: search.tmdb_id, ...(search.tvdb ? { tvdb_id: search.tvdb } : {}) } : null
  const navigate = useNavigate()
  const router = useRouter()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const { discover } = useDiscoverFeature()
  const { data: servers } = useIssueServers()
  const [title, setTitle] = useState<DescribedTitleRef | null>(fromTitle)
  const { details, error: detailsError } = useDiscoverDetails(title && title.media_type !== 'album' ? title : null)
  const { album, error: albumError } = useDiscoverAlbum(title?.media_type === 'album' ? title.album_id : null)
  const titleError = detailsError ?? albumError
  const [subject, setSubject] = useState('')
  const [kind, setKind] = useState<IssueKind | ''>('')
  const [season, setSeason] = useState(WHOLE)
  const [episode, setEpisode] = useState(WHOLE)
  const [track, setTrack] = useState(WHOLE)
  const [server, setServer] = useState(NONE)
  const [message, setMessage] = useState('')
  const [visibility, setVisibility] = useState<IssueVisibility>('public')
  const [anonymous, setAnonymous] = useState(false)
  const [sending, setSending] = useState(false)

  const chosenSeason = details?.media_type === 'tv' ? details.seasons.find((s) => String(s.season_number) === season) : undefined
  const chosenTrack = album?.tracks.find((t) => trackKey(t) === track)
  const accountIssue = kind === 'account'
  const input: IssueInput = {
    subject, kind: kind as IssueKind, message, visibility: accountIssue ? 'private' : visibility, anonymous,
    ...(server !== NONE ? { server_id: Number(server) } : {}),
    ...(title ? { ...titleRef(title), ...(title.tvdb_id ? { tvdb_id: title.tvdb_id } : {}) } : {}),
    ...(chosenSeason ? { season: chosenSeason.season_number } : {}),
    ...(chosenSeason && episode !== WHOLE ? { episode: Number(episode) } : {}),
    ...(chosenTrack ? { disc: chosenTrack.disc, track: chosenTrack.position } : {}),
  }
  const problem = kind === '' ? 'Choose what’s wrong.' : issueInputProblem(input)

  const changeTitle = (next: DescribedTitleRef | null) => {
    setTitle(next)
    setKind('')
    setSeason(WHOLE)
    setEpisode(WHOLE)
    setTrack(WHOLE)
  }

  const submit = async () => {
    setSending(true)
    try {
      const issue = await reportIssue(input)
      success('Issue reported. You’ll get a reply in its thread.')
      await refresh()
      void navigate({ ...appLinks.issue(issue), replace: true })
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setSending(false)
    }
  }

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <Button variant="ghost" size="sm" onClick={() => router.history.back()}><FontAwesomeIcon icon={faArrowLeft} />Back</Button>
      <PageHeader title="New issue" description="Tell us what’s wrong. You can follow it and reply in its thread." />
      <Card>
        <CardContent className="space-y-5">
          <div className="space-y-2">
            <Label htmlFor="issue-subject">Subject</Label>
            <Input id="issue-subject" value={subject} maxLength={ISSUE_SUBJECT_MAX} onChange={(e) => setSubject(e.target.value)} placeholder="For example: no sound on The Matrix" autoFocus />
          </div>

          {title || discover ? (
            <div className="space-y-2">
              <Label>Movie, show or album <span className="font-normal text-muted-foreground">(optional)</span></Label>
              {title ? (
                details ? <ChosenTitle details={details} season={season} episode={episode} onSeason={setSeason} onEpisode={setEpisode} onRemove={() => changeTitle(null)} />
                  : album ? <ChosenAlbum album={album} track={chosenTrack} onTrack={setTrack} onRemove={() => changeTitle(null)} />
                  : titleError ? <p className="text-sm text-destructive">{(titleError as Error).message}</p> : <Skeleton className="h-14 w-full rounded-lg" />
              ) : <IssueTitlePicker onPick={changeTitle} />}
            </div>
          ) : null}

          <SimilarIssues subject={subject} title={title} />

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="issue-kind">What’s wrong</Label>
              <Select value={kind} onValueChange={(v) => setKind(v as IssueKind)}>
                <SelectTrigger id="issue-kind" className="w-full"><SelectValue placeholder="Choose…" /></SelectTrigger>
                <SelectContent>{issueKinds(title?.media_type ?? null).map((k) => <SelectItem key={k} value={k}>{ISSUE_KINDS[k]}</SelectItem>)}</SelectContent>
              </Select>
            </div>
            {servers && servers.length > 0 ? (
              <div className="space-y-2">
                <Label htmlFor="issue-server">Server <span className="font-normal text-muted-foreground">(optional)</span></Label>
                <Select value={server} onValueChange={setServer}>
                  <SelectTrigger id="issue-server" className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value={NONE}>No particular server</SelectItem>
                    {servers.map((s) => <SelectItem key={s.id} value={String(s.id)}>{s.name}</SelectItem>)}
                  </SelectContent>
                </Select>
              </div>
            ) : null}
          </div>

          <div className="space-y-2">
            <Label htmlFor="issue-message">Describe it</Label>
            <Textarea id="issue-message" rows={5} maxLength={ISSUE_MESSAGE_MAX} value={message} onChange={(e) => setMessage(e.target.value)}
              placeholder="What happens, and when? Which app or device are you using?" />
          </div>

          <div className="space-y-2">
            <Label htmlFor="issue-visibility">Who can see it</Label>
            <Select value={accountIssue ? 'private' : visibility} onValueChange={(v) => setVisibility(v as IssueVisibility)} disabled={accountIssue}>
              <SelectTrigger id="issue-visibility" className="w-full sm:w-64"><SelectValue /></SelectTrigger>
              <SelectContent>{(Object.keys(ISSUE_VISIBILITY) as IssueVisibility[]).map((v) => <SelectItem key={v} value={v}>{ISSUE_VISIBILITY[v]}</SelectItem>)}</SelectContent>
            </Select>
            <p className="text-xs text-muted-foreground">
              {accountIssue ? 'Account and sign-in issues are always private: only you and people who review issues see them.'
                : visibility === 'public' ? 'Anyone who can view issues can read it. You, people who have this too and people who review issues can reply.' : 'Only you and people who review issues can see it.'}
            </p>
          </div>

          <SwitchRow id="issue-anonymous" label="Hide my name" hint="Other members see “Anonymous”. People with Reveal Anonymous Reporters can see your name."
            checked={anonymous} onChange={setAnonymous} />

          <CardActions>
            <Button type="button" variant="outline" disabled={sending} onClick={() => router.history.back()}>Cancel</Button>
            <Button type="button" disabled={sending || problem !== null} title={problem ?? undefined} onClick={() => void submit()}>{sending ? <Spinner className="size-4" /> : null}Report issue</Button>
          </CardActions>
        </CardContent>
      </Card>
    </div>
  )
}

export default NewIssuePage
