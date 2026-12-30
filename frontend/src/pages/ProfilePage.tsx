import { useState, type ReactNode } from 'react'
import { Link, Navigate, useParams } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleExclamation, faEarthAmericas, faEye, faLock, faPause, faPen, faPlay, faUserSlash } from '@fortawesome/free-solid-svg-icons'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'
import { HomeSection } from '../components/home/HomeSection'
import { PosterGrid, PrivateMark } from '../components/home/PosterGrid'
import { ProfileRequestRow, RowList } from '../components/discover/RequestRow'
import { Poster } from '../components/library/LibraryOverview'
import { UserAvatar } from '../components/users/UserAvatar'
import { useAuth } from '../contexts/AuthContext'
import { useBreadcrumbNames } from '../hooks/useBreadcrumbNames'
import { useProfile, useProfilesFeature } from '../hooks/useProfile'
import { daysAgoText, describeMostWatched, joinedText, profileUnavailable, type Profile, type ProfileSection, type ProfileStream } from '../lib/profiles'
import { ACCOUNT_PATH, appLinks, HOME_PATH } from '../router/appLinks'

/** Beside a part of your own profile: who sees it. */
const WhoSees = ({ everyone }: { everyone: boolean }) => (
  <Link to={ACCOUNT_PATH} search={{ tab: 'privacy' }} className="inline-flex shrink-0 items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground hover:underline">
    <FontAwesomeIcon icon={everyone ? faEarthAmericas : faLock} className="size-3.5" />{everyone ? 'Everyone here' : 'Only you'}
  </Link>
)

const StreamRow = ({ stream }: { stream: ProfileStream }) => (
  <li className="relative flex items-center gap-4 overflow-hidden rounded-xl border bg-surface p-4">
    <div className="relative shrink-0">
      <Poster key={stream.poster_url} url={stream.poster_url} title={stream.title} className="h-24 w-16 shadow-md" />
      {stream.private ? <PrivateMark /> : null}
    </div>
    <div className="min-w-0 flex-1">
      <p className="truncate text-lg font-semibold" title={stream.title}>{stream.title || 'Unknown Title'}</p>
      <p className="truncate text-sm text-muted-foreground">{[stream.grandparent_title, stream.parent_title].filter(Boolean).join(', ')}</p>
      <p className={cn('mt-2 text-sm', stream.paused ? 'text-amber-600 dark:text-amber-500' : 'text-green-600 dark:text-green-500')}><FontAwesomeIcon icon={stream.paused ? faPause : faPlay} className="mr-1.5 size-3" />{stream.paused ? 'Paused' : 'Playing'}</p>
    </div>
    {stream.percent === null ? null : (
      <div className="absolute inset-x-0 bottom-0 h-1 bg-muted" role="progressbar" aria-label={`${stream.title} progress`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={stream.percent}>
        <div className={cn('h-full', stream.paused ? 'bg-amber-500' : 'bg-green-500')} style={{ width: `${stream.percent}%` }} />
      </div>
    )}
  </li>
)

/** What a profile has on it. Its own person also sees who else sees each part. */
export const ProfileView = ({ profile, onSeeAsOthers }: { profile: Profile; onSeeAsOthers?: () => void }) => {
  const { sharing, watching_now: watching, recently_watched: recent, most_watched: most, requests } = profile
  const everyone = sharing?.visible_to === 'everyone'
  const who = (part: ProfileSection) => (sharing ? <WhoSees everyone={everyone && sharing.sections[part]} /> : undefined)
  const empty = !watching?.length && !recent?.length && !most?.length && !requests?.length
  return (
    <div className="space-y-8">
      <header className="flex flex-col gap-5 border-b pb-8 sm:flex-row sm:items-start sm:gap-6">
        <UserAvatar user={{ avatar_character: profile.avatar_character, avatar_color: profile.avatar_color, display_name: profile.name, user_type: 'local' }} className="size-24 text-5xl sm:size-28 sm:text-6xl" />
        <div className="min-w-0 flex-1 space-y-2">
          <h1 className="text-3xl font-semibold wrap-anywhere md:text-4xl">{profile.name}</h1>
          {profile.about ? <p className="max-w-2xl whitespace-pre-line text-base wrap-anywhere text-foreground/90">{profile.about}</p> : sharing ? <p className="text-muted-foreground">You haven’t written anything about yourself yet.</p> : null}
          {profile.joined ? <p className="flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">Here since {joinedText(profile.joined)}{who('joined')}</p> : null}
        </div>
        {onSeeAsOthers ? (
          <div className="flex shrink-0 flex-wrap gap-2">
            <Button variant="outline" onClick={onSeeAsOthers}><FontAwesomeIcon icon={faEye} />See as others</Button>
            <Button variant="outline" asChild><Link to={ACCOUNT_PATH} search={{ tab: 'overview' }}><FontAwesomeIcon icon={faPen} />Edit</Link></Button>
          </div>
        ) : null}
      </header>
      {sharing && !everyone ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-surface p-4">
          <div className="flex items-center gap-3">
            <FontAwesomeIcon icon={faLock} className="text-muted-foreground" />
            <div><p className="font-medium">Only you can see your profile</p><p className="text-sm text-muted-foreground">Turn it on in Privacy when you want others to see it.</p></div>
          </div>
          <Button asChild><Link to={ACCOUNT_PATH} search={{ tab: 'privacy' }}>Open Privacy</Link></Button>
        </div>
      ) : null}
      {watching?.length ? (
        <HomeSection title="Watching now" more={who('watching_now')}>
          <ul className={cn('grid gap-4', watching.length > 1 && 'lg:grid-cols-2')}>{watching.map((stream, i) => <StreamRow key={i} stream={stream} />)}</ul>
        </HomeSection>
      ) : null}
      <PosterGrid title="Recently watched" more={who('recently_watched')} items={(recent ?? []).map((play, id) => ({ ...play, id, when: daysAgoText(play.days_ago) }))} />
      <PosterGrid title="Most watched this year" more={who('most_watched')} items={(most ?? []).map((title, id) => ({ ...title, id, subtitle: null, when: describeMostWatched(title) }))} />
      {requests?.length ? (
        <HomeSection title="Requests" more={who('requests')}>
          <RowList>{requests.map((request, i) => <ProfileRequestRow key={i} request={request} ago={daysAgoText(request.days_ago)} />)}</RowList>
        </HomeSection>
      ) : null}
      {empty ? <p className="text-muted-foreground">{sharing ? 'What you watch and request will show here.' : `${profile.name} hasn’t shared anything else.`}</p> : null}
    </div>
  )
}

const Unavailable = () => (
  <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
    <div className="flex size-14 items-center justify-center rounded-full bg-muted text-muted-foreground"><FontAwesomeIcon icon={faUserSlash} className="size-6" /></div>
    <h1 className="text-xl font-semibold">This profile isn’t available</h1>
    <p className="max-w-md text-muted-foreground">It may be private, or it may not exist.</p>
    <Button variant="outline" asChild><Link to={HOME_PATH}>Back to Home</Link></Button>
  </div>
)

const Preview = ({ onBack, children }: { onBack: () => void; children: ReactNode }) => (
  <div className="space-y-8">
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-primary/40 bg-primary/10 px-4 py-3" role="status">
      <p className="text-sm font-medium"><FontAwesomeIcon icon={faEye} className="mr-2 text-primary" />This is what other people see.</p>
      <Button size="sm" variant="outline" onClick={onBack}>Back to your view</Button>
    </div>
    {children}
  </div>
)

const Loading = () => (
  <div className="space-y-8" aria-label="Loading profile">
    <div className="flex items-center gap-6 border-b pb-8"><Skeleton className="size-24 rounded-full sm:size-28" /><div className="space-y-3"><Skeleton className="h-9 w-48" /><Skeleton className="h-4 w-64" /></div></div>
    <Skeleton className="h-56 w-full" />
  </div>
)

const OneProfile = ({ userUuid }: { userUuid: string }) => {
  const [asOthers, setAsOthers] = useState(false)
  const { data: profile, error, mutate } = useProfile(userUuid, asOthers)
  useBreadcrumbNames({ user: profile?.name })
  // A profile that was closed since it was read isn't shown any longer.
  const content = profileUnavailable(error) ? <Unavailable />
    : profile ? <ProfileView profile={profile} onSeeAsOthers={profile.sharing ? () => setAsOthers(true) : undefined} />
      : error ? (
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} />
          <AlertTitle>Failed to load the profile</AlertTitle>
          <AlertDescription>{(error as Error).message}<Button variant="outline" size="sm" className="mt-2" onClick={() => void mutate()}>Retry</Button></AlertDescription>
        </Alert>
      ) : <Loading />
  return asOthers ? <Preview onBack={() => setAsOthers(false)}>{content}</Preview> : content
}

/** Your own profile, or somebody else's as far as they share it. Yours opens at its own address, so it can be sent to others. */
export const ProfilePage = () => {
  const { userUuid } = useParams({ strict: false }) as { userUuid?: string }
  const { user } = useAuth()
  if (!useProfilesFeature()) return <Unavailable />
  if (userUuid) return <OneProfile key={userUuid} userUuid={userUuid} />
  return user ? <Navigate {...appLinks.profile(user.uuid)} replace /> : <Loading />
}

export default ProfilePage
