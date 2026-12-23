import type { ReactNode } from 'react'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowDown, faBan, faCheck, faClock, faMinus } from '@fortawesome/free-solid-svg-icons'
import { MEDIA_TYPE_LABELS, type DiscoverMediaType } from '../../lib/discover'
import type { RequestStatus } from '../../lib/requests'
import { cn } from '@/lib/utils'

/**
 * The status badges on Discover and Requests: solid pills, the same shape as
 * the badges on library posters, so they read on a picture and on a panel.
 * Every state takes one of four status fills; the label says the state, so
 * only the poster circle, which has no room for a word, carries an icon.
 */
type Tone = 'success' | 'warning' | 'info' | 'danger'

// The fills stay the same in both themes; amber is light, so it takes dark text.
const TONE_FILLS: Record<Tone, string> = {
  success: 'bg-green-700 text-white',
  warning: 'bg-amber-400 text-amber-950',
  info: 'bg-blue-600 text-white',
  danger: 'bg-red-600 text-white',
}

const TITLE_STATUSES = {
  available: { tone: 'success', icon: faCheck },
  partial: { tone: 'success', icon: faMinus },
  pending: { tone: 'warning', icon: faClock },
  approved: { tone: 'info', icon: faArrowDown },
  blocked: { tone: 'danger', icon: faBan },
} as const satisfies Record<string, { tone: Tone; icon: IconDefinition }>

export type TitleStatus = keyof typeof TITLE_STATUSES

const REQUEST_STATUSES: Record<RequestStatus, { label: string; tone: Tone }> = {
  pending: { label: 'Pending', tone: 'warning' },
  approved: { label: 'Approved', tone: 'info' },
  processing: { label: 'Processing', tone: 'info' },
  completed: { label: 'Available', tone: 'success' },
  declined: { label: 'Declined', tone: 'danger' },
  failed: { label: 'Failed', tone: 'danger' },
}

const TYPE_FILLS: Record<DiscoverMediaType, string> = { movie: 'bg-primary text-primary-foreground', tv: 'bg-purple-600 text-white' }

type PillSize = 'sm' | 'md'

/**
 * A solid pill with a label. The label is trimmed to its capital letters, so
 * it sits in the optical middle instead of low, where the font's ascent puts it.
 */
const Pill = ({ fill, size = 'sm', className, children }: { fill: string; size?: PillSize; className?: string; children: ReactNode }) => (
  <span className={cn('inline-flex shrink-0 items-center rounded-full font-medium leading-none whitespace-nowrap', size === 'md' ? 'h-7 px-2.5 text-sm' : 'h-6 px-2 text-xs', fill, className)}>
    <span className="[text-box:trim-both_cap_alphabetic]">{children}</span>
  </span>
)

/** "Movie" or "Show". */
export const MediaTypeBadge = ({ kind, size, className }: { kind: DiscoverMediaType; size?: PillSize; className?: string }) => (
  <Pill fill={TYPE_FILLS[kind]} size={size} className={className}>{MEDIA_TYPE_LABELS[kind]}</Pill>
)

/** "Album", "EP" or "Single". */
export const AlbumTypeBadge = ({ type, size, className }: { type: string; size?: PillSize; className?: string }) => (
  <Pill fill="bg-teal-700 text-white" size={size} className={className}>{type || 'Album'}</Pill>
)

/** A title's status in a poster's corner: a small icon in a solid circle. */
export const StatusIcon = ({ status, label, className }: { status: TitleStatus; label: string; className?: string }) => {
  const { tone, icon } = TITLE_STATUSES[status]
  return (
    // Font Awesome sizes its icons to 1em through its own stylesheet, which
    // outranks size utilities, so the circle's font size sets the icon size.
    <span role="img" aria-label={label} title={label} className={cn('flex size-6 shrink-0 items-center justify-center rounded-full text-[10px] shadow-sm', TONE_FILLS[tone], className)}>
      <FontAwesomeIcon icon={icon} />
    </span>
  )
}

/** A title's status with its label, on the title page. */
export const StatusPill = ({ status, label, size = 'md' }: { status: TitleStatus; label: string; size?: PillSize }) => (
  <Pill fill={TONE_FILLS[TITLE_STATUSES[status].tone]} size={size}>{label}</Pill>
)

/** A request's status, on request cards and the manage panel. */
export const RequestStatusPill = ({ status }: { status: RequestStatus }) => {
  const { label, tone } = REQUEST_STATUSES[status]
  return <Pill fill={TONE_FILLS[tone]}>{label}</Pill>
}

/** A season or episode's state in the season list and the request table. */
export const SeasonStatusBadge = ({ state }: { state: 'open' | 'available' | 'requested' }) =>
  state === 'available'
    ? <Pill fill={TONE_FILLS.success}>Available</Pill>
    : state === 'requested'
      ? <Pill fill={TONE_FILLS.warning}>Requested</Pill>
      : <Pill fill="bg-muted text-muted-foreground">Not requested</Pill>

/** A status laid over a poster's corner. */
export const PosterStatusBadge = ({ tone, className, children }: { tone: 'warning' | 'danger' | 'info'; className?: string; children: ReactNode }) => (
  <Pill fill={TONE_FILLS[tone]} className={cn('shadow-sm', className)}>{children}</Pill>
)

/** Marks a 4K request. */
export const FourKBadge = () => <Pill fill="bg-primary text-primary-foreground">4K</Pill>
