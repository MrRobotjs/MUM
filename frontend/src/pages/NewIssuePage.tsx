import { useState } from 'react'
import { useNavigate, useRouter, useSearch } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowLeft, faXmark } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../contexts/AlertContext'
import { useDiscoverFeature } from '../hooks/useDiscoverFeature'
import { useDiscoverDetails, useDiscoverSearch } from '../hooks/useDiscover'
import { useIssueServers, useRefreshIssues } from '../hooks/useIssues'
import { searchText, type DiscoverDetails } from '../lib/discover'
import {
  ISSUE_KINDS, ISSUE_MESSAGE_MAX, ISSUE_SUBJECT_MAX, ISSUE_VISIBILITY, issueInputProblem, issueKinds, reportIssue,
  type IssueInput, type IssueKind, type IssueVisibility,
} from '../lib/issues'
import { DiscoverSearchField } from '../components/discover/DiscoverSearch'
import { SwitchRow } from '../components/discover/KeepSearchingDialog'
import { SimilarIssues } from '../components/issues/SimilarIssues'
import { CardActions } from '../components/common/CardActions'
import { PageHeader } from '../components/common/PageHeader'
import { Poster } from '../components/library/LibraryOverview'
import { appLinks } from '../router/appLinks'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'

type TitleRef = { media_type: 'movie' | 'tv'; tmdb_id: number; tvdb_id?: number }

const WHOLE = 'whole'
const NONE = 'none'

/** Finds a movie or show on a media server to attach to the issue. */
const TitlePicker = ({ onPick }: { onPick: (title: TitleRef) => void }) => {
  const [input, setInput] = useState('')
  const [query, setQuery] = useState<string | null>(null)
  const { search, error, loading } = useDiscoverSearch(query, 1)
  return (
    <div className="space-y-3">
      <DiscoverSearchField value={input} onChange={setInput} onSubmit={() => setQuery(searchText(input))} />
      {error ? <p className="text-sm text-destructive">{(error as Error).message}</p> : null}
      {loading ? <Skeleton className="h-16 w-full rounded-lg" /> : null}
      {query && search ? (
        search.results.length === 0 ? <p className="text-sm text-muted-foreground">Nothing found.</p> : (
          <ul className="max-h-80 space-y-1 overflow-y-auto rounded-lg border p-1">
            {search.results.map((t) => {
              const onServer = t.availability.length > 0
              return (
                <li key={`${t.media_type}-${t.tmdb_id}`}>
                  <button type="button" disabled={!onServer} onClick={() => onPick({ media_type: t.media_type, tmdb_id: t.tmdb_id, ...(t.tvdb_id ? { tvdb_id: t.tvdb_id } : {}) })}
                    className="flex w-full items-center gap-3 rounded-md p-2 text-left hover:bg-muted/50 disabled:cursor-not-allowed disabled:opacity-50">
                    <Poster url={t.poster_url} title={t.title} className="aspect-2/3 w-8 shrink-0" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{t.title}{t.year ? ` (${t.year})` : ''}</span>
                      <span className="block text-xs text-muted-foreground">{t.media_type === 'movie' ? 'Movie' : 'Show'}{onServer ? '' : ' · Not on a media server'}</span>
                    </span>
                  </button>
                </li>
              )
            })}
          </ul>
        )
      ) : null}
    </div>
  )
}

/** The attached title, with season and episode pickers for a show. */
const ChosenTitle = ({ details, season, episode, onSeason, onEpisode, onRemove }: {
  details: DiscoverDetails; season: string; episode: string; onSeason: (v: string) => void; onEpisode: (v: string) => void; onRemove: () => void
}) => {
  const chosen = details.media_type === 'tv' ? details.seasons.find((s) => String(s.season_number) === season) : undefined
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3 rounded-lg border p-2">
        <Poster url={details.poster_url} title={details.title} className="aspect-2/3 w-10 shrink-0" />
        <span className="min-w-0 flex-1 truncate text-sm font-medium">{details.title}{details.year ? ` (${details.year})` : ''}</span>
        <Button type="button" variant="ghost" size="sm" onClick={onRemove} aria-label="Remove the title"><FontAwesomeIcon icon={faXmark} /></Button>
      </div>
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

/**
 * Reports an issue: a subject, what kind of problem, and optionally the movie
 * or show and the server it's about. Public issues can be read by anyone who
 * may view issues; account issues are always private. Opens the issue once
 * it's sent.
 */
export const NewIssuePage = () => {
  const search = useSearch({ strict: false }) as { media_type?: 'movie' | 'tv'; tmdb_id?: number; tvdb?: number }
  const fromTitle: TitleRef | null = search.media_type && search.tmdb_id ? { media_type: search.media_type, tmdb_id: search.tmdb_id, ...(search.tvdb ? { tvdb_id: search.tvdb } : {}) } : null
  const navigate = useNavigate()
  const router = useRouter()
  const { success, error: showError } = useAlerts()
  const refresh = useRefreshIssues()
  const { discover } = useDiscoverFeature()
  const { data: servers } = useIssueServers()
  const [title, setTitle] = useState<TitleRef | null>(fromTitle)
  const { details, error: titleError } = useDiscoverDetails(title)
  const [subject, setSubject] = useState('')
  const [kind, setKind] = useState<IssueKind | ''>('')
  const [season, setSeason] = useState(WHOLE)
  const [episode, setEpisode] = useState(WHOLE)
  const [server, setServer] = useState(NONE)
  const [message, setMessage] = useState('')
  const [visibility, setVisibility] = useState<IssueVisibility>('public')
  const [anonymous, setAnonymous] = useState(false)
  const [sending, setSending] = useState(false)

  const chosenSeason = details?.media_type === 'tv' ? details.seasons.find((s) => String(s.season_number) === season) : undefined
  const accountIssue = kind === 'account'
  const input: IssueInput = {
    subject, kind: kind as IssueKind, message, visibility: accountIssue ? 'private' : visibility, anonymous,
    ...(server !== NONE ? { server_id: Number(server) } : {}),
    ...(title ? { media_type: title.media_type, tmdb_id: title.tmdb_id, ...(title.tvdb_id ? { tvdb_id: title.tvdb_id } : {}) } : {}),
    ...(chosenSeason ? { season: chosenSeason.season_number } : {}),
    ...(chosenSeason && episode !== WHOLE ? { episode: Number(episode) } : {}),
  }
  const problem = kind === '' ? 'Choose what’s wrong.' : issueInputProblem(input)

  const changeTitle = (next: TitleRef | null) => {
    setTitle(next)
    setKind('')
    setSeason(WHOLE)
    setEpisode(WHOLE)
  }

  const submit = async () => {
    setSending(true)
    try {
      const issue = await reportIssue(input)
      success('Issue reported. An administrator will reply in its thread.')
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
      <PageHeader title="New issue" description="Tell administrators what’s wrong. You can follow it and reply in its thread." />
      <Card>
        <CardContent className="space-y-5">
          <div className="space-y-2">
            <Label htmlFor="issue-subject">Subject</Label>
            <Input id="issue-subject" value={subject} maxLength={ISSUE_SUBJECT_MAX} onChange={(e) => setSubject(e.target.value)} placeholder="For example: no sound on The Matrix" autoFocus />
          </div>

          {title || discover ? (
            <div className="space-y-2">
              <Label>Movie or show <span className="font-normal text-muted-foreground">(optional)</span></Label>
              {title ? (
                details ? <ChosenTitle details={details} season={season} episode={episode} onSeason={setSeason} onEpisode={setEpisode} onRemove={() => changeTitle(null)} />
                  : titleError ? <p className="text-sm text-destructive">{(titleError as Error).message}</p> : <Skeleton className="h-14 w-full rounded-lg" />
              ) : <TitlePicker onPick={changeTitle} />}
            </div>
          ) : null}

          <SimilarIssues subject={subject} title={title} />

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="issue-kind">What’s wrong</Label>
              <Select value={kind} onValueChange={(v) => setKind(v as IssueKind)}>
                <SelectTrigger id="issue-kind" className="w-full"><SelectValue placeholder="Choose…" /></SelectTrigger>
                <SelectContent>{issueKinds(title !== null).map((k) => <SelectItem key={k} value={k}>{ISSUE_KINDS[k]}</SelectItem>)}</SelectContent>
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
              {accountIssue ? 'Account and sign-in issues are always private: only you and administrators see them.'
                : visibility === 'public' ? 'Anyone who can view issues can read it. You, people who have this too and administrators can reply.' : 'Only you and administrators can see it.'}
            </p>
          </div>

          <SwitchRow id="issue-anonymous" label="Hide my name" hint="Other members see “Anonymous”. Administrators always see who reported it."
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
