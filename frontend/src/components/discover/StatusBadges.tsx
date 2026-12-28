import type { ReactNode } from 'react'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDown, faBan, faCheck, faClock, faHourglassHalf, faMagnifyingGlass, faMinus, faThumbsUp, faTriangleExclamation, faXmark } from '@fortawesome/free-solid-svg-icons'
import { arrKindFor } from '../../lib/arrApps'
import { MEDIA_TYPE_LABELS, type DiscoverMediaType, type TitleStatus } from '../../lib/discover'
import type { MemberStatus } from '../../lib/planMembers'
import type { RequestMediaType, SeasonChoice } from '../../lib/requests'
import { REQUEST_STAGE_ABOUT, REQUEST_STAGE_LABELS, requestStage, type DownloadStage, type RequestStatus, type RequestStep } from '../../lib/requestStage'
import { ARR_LOOK } from '../arrApps/ArrMark'
import { cn } from '@/lib/utils'

/**
 * The badges for titles and requests, used on Discover, Requests and Arr app
 * pages. This table is the only place a status gets its colour and icon, and
 * ARR_LOOK the only place an Arr app gets its colour: pages use the badges
 * below and never pick a colour themselves. The fills are the same in both
 * themes and dark enough for white text and icons.
 */
const STATUS_FILLS = {
  /** Someone has to decide. */
  amber: 'bg-amber-700 text-white',
  /** On its way; nothing to do. */
  blue: 'bg-blue-600 text-white',
  /** There now: a title that can be watched, heard or read, or a plan someone has for life. */
  green: 'bg-green-700 text-white',
  /** Not happening, or something went wrong. */
  red: 'bg-red-600 text-white',
}

const STATUS_LOOK: Record<TitleStatus, { fill: string; icon: IconDefinition }> = {
  pending: { fill: STATUS_FILLS.amber, icon: faClock },
  approved: { fill: STATUS_FILLS.blue, icon: faThumbsUp },
  searching: { fill: STATUS_FILLS.blue, icon: faMagnifyingGlass },
  downloading: { fill: STATUS_FILLS.blue, icon: faArrowDown },
  almost_ready: { fill: STATUS_FILLS.blue, icon: faHourglassHalf },
  available: { fill: STATUS_FILLS.green, icon: faCheck },
  partial: { fill: STATUS_FILLS.green, icon: faMinus },
  declined: { fill: STATUS_FILLS.red, icon: faXmark },
  failed: { fill: STATUS_FILLS.red, icon: faTriangleExclamation },
  blocked: { fill: STATUS_FILLS.red, icon: faBan },
}

/** A badge for a type of title takes the colour of the Arr app it goes to. */
const typeFill = (type: RequestMediaType) => ARR_LOOK[arrKindFor(type)].fill

/** The small round mark on a poster's corner that says what happened to the title. */
export const PosterMark = ({ tone, icon }: { tone: keyof typeof STATUS_FILLS; icon: IconDefinition }) => (
  <span aria-hidden className={cn('absolute -right-1.5 -bottom-1 flex size-5.5 items-center justify-center rounded-full border-2 border-surface text-[0.625rem]', STATUS_FILLS[tone])}>
    <FontAwesomeIcon icon={icon} />
  </span>
)

type PillSize = 'sm' | 'md'

/**
 * A solid pill with a label. The label is trimmed to its capital letters, so
 * it sits in the optical middle instead of low, where the font's ascent puts it.
 */
const Pill = ({ fill, size = 'sm', about, className, children }: { fill: string; size?: PillSize; about?: string; className?: string; children: ReactNode }) => (
  <span title={about} className={cn('inline-flex shrink-0 items-center rounded-full font-medium leading-none whitespace-nowrap', size === 'md' ? 'h-7 px-2.5 text-sm' : 'h-6 px-2 text-xs', fill, className)}>
    <span className="[text-box:trim-both_cap_alphabetic]">{children}</span>
  </span>
)

/** What a status means, for the ones that need explaining. */
export const statusAbout = (status: TitleStatus) => (REQUEST_STAGE_ABOUT as Partial<Record<TitleStatus, string>>)[status]

/** "Movie" or "Show". */
export const MediaTypeBadge = ({ kind, size, className }: { kind: DiscoverMediaType; size?: PillSize; className?: string }) => (
  <Pill fill={typeFill(kind)} size={size} className={className}>{MEDIA_TYPE_LABELS[kind]}</Pill>
)

/** "Album", "EP" or "Single". */
export const AlbumTypeBadge = ({ type, size, className }: { type: string; size?: PillSize; className?: string }) => (
  <Pill fill={typeFill('album')} size={size} className={className}>{type || 'Album'}</Pill>
)

/** A title's status in a poster's corner: a small icon in a solid circle. */
export const StatusIcon = ({ status, label, className }: { status: TitleStatus; label: string; className?: string }) => {
  const { fill, icon } = STATUS_LOOK[status]
  return (
    // Font Awesome sizes its icons to 1em through its own stylesheet, which
    // outranks size utilities, so the circle's font size sets the icon size.
    <span role="img" aria-label={label} title={label} className={cn('flex size-6 shrink-0 items-center justify-center rounded-full text-[10px] shadow-sm', fill, className)}>
      <FontAwesomeIcon icon={icon} />
    </span>
  )
}

/** A progress step's circle: a check once it's passed, the status with a soft ring while the request is there, empty before that. */
export const StepIcon = ({ step }: { step: RequestStep }) => {
  if (step.state === 'ahead') return <span className="block size-7 rounded-full border-2 border-foreground/20" />
  const { fill, icon } = step.state === 'current' ? STATUS_LOOK[step.stage] : { fill: STATUS_FILLS.blue, icon: faCheck }
  return (
    <span className={cn('relative flex size-7 items-center justify-center rounded-full text-xs', fill)}>
      {step.state === 'current' ? <span aria-hidden className={cn('absolute -inset-1 rounded-full opacity-30', fill)} /> : null}
      <FontAwesomeIcon icon={icon} className="relative" />
    </span>
  )
}

/** The line between two progress steps, filled once the request has got to the second. */
export const StepLine = ({ reached, className }: { reached: boolean; className?: string }) => (
  <span aria-hidden className={cn('h-0.5 rounded-full', reached ? STATUS_FILLS.blue : 'bg-foreground/20', className)} />
)

/** A title's status with its label; pointing at it says what it means. */
export const StatusPill = ({ status, label, size = 'md' }: { status: TitleStatus; label: string; size?: PillSize }) => (
  <Pill fill={STATUS_LOOK[status].fill} size={size} about={statusAbout(status)}>{label}</Pill>
)

/** Where a request stands, on Requests and the manage panel. */
export const RequestStatusPill = ({ request }: { request: { status: RequestStatus; download_stage: DownloadStage | null } }) => {
  const stage = requestStage(request)
  return <StatusPill status={stage} label={REQUEST_STAGE_LABELS[stage]} size="sm" />
}

/** A season or episode's state in the season list and the request table. */
export const SeasonStatusBadge = ({ state }: { state: SeasonChoice['state'] }) =>
  state === 'open'
    ? <Pill fill="bg-muted text-muted-foreground">Not requested</Pill>
    : <StatusPill status={state} label={REQUEST_STAGE_LABELS[state]} size="sm" />

/** A requested season's number, green once it's on a media server. */
export const SeasonChip = ({ season, available }: { season: number; available: boolean }) => (
  <Pill fill={available ? STATUS_FILLS.green : 'bg-muted text-foreground'} about={available ? 'Available' : 'Not available yet'} className="h-7 min-w-7 justify-center font-semibold tabular-nums">
    {season || 'Specials'}{available ? <span className="sr-only"> (available)</span> : null}
  </Pill>
)

const STUCK_FILLS = { warning: STATUS_FILLS.amber, danger: STATUS_FILLS.red, info: STATUS_FILLS.blue }

/** What happened to a stuck download. */
export const StuckBadge = ({ tone, children }: { tone: keyof typeof STUCK_FILLS; children: ReactNode }) => (
  <Pill fill={STUCK_FILLS[tone]} className="shadow-sm">{children}</Pill>
)

const MEMBER_LOOK: Record<MemberStatus, { fill: string; label: string }> = {
  trial: { fill: STATUS_FILLS.blue, label: 'Trial' },
  active: { fill: STATUS_FILLS.blue, label: 'Active' },
  lifetime: { fill: STATUS_FILLS.green, label: 'Lifetime' },
  payment_due: { fill: STATUS_FILLS.amber, label: 'Payment due' },
  ended: { fill: STATUS_FILLS.red, label: 'Ended' },
}

/** Where someone stands with their plan. */
export const MemberStatusBadge = ({ status }: { status: MemberStatus }) => <Pill fill={MEMBER_LOOK[status].fill}>{MEMBER_LOOK[status].label}</Pill>

/** Marks a 4K request. */
export const FourKBadge = () => <Pill fill="bg-primary text-primary-foreground">4K</Pill>
