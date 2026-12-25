import type { ArrKind } from '../../lib/arrApps'
import { SettingIcon } from '../users/AccountSettings'
import { cn } from '@/lib/utils'

/**
 * Each app's icon and colour, used in Discover settings, the sidebar and its
 * page; text is its name in coloured text, and fill a solid badge in its colour,
 * dark enough for white text. disc: in the dark theme the icon's dark outline needs a grey disc
 * behind it to show; Sonarr's and Lidarr's icons have their own.
 */
export const ARR_LOOK: Record<ArrKind, { image: string; tint: string; text: string; fill: string; disc: boolean }> = {
  radarr: { image: '/images/arr/radarr.png', tint: 'bg-amber-500/10 text-amber-500', text: 'text-amber-700 dark:text-amber-400', fill: 'bg-amber-700 text-white', disc: true },
  sonarr: { image: '/images/arr/sonarr.png', tint: 'bg-sky-500/10 text-sky-500', text: 'text-sky-700 dark:text-sky-400', fill: 'bg-sky-700 text-white', disc: false },
  lidarr: { image: '/images/arr/lidarr.png', tint: 'bg-emerald-500/10 text-emerald-500', text: 'text-emerald-700 dark:text-emerald-400', fill: 'bg-emerald-700 text-white', disc: false },
}

/** An app's own icon at the size className gives. */
export const ArrMark = ({ kind, className }: { kind: ArrKind; className?: string }) =>
  ARR_LOOK[kind].disc ? (
    <span className={cn('inline-flex shrink-0 items-center justify-center rounded-full dark:bg-zinc-400', className)}>
      <img src={ARR_LOOK[kind].image} alt="" className="size-full object-contain dark:size-3/4" />
    </span>
  ) : (
    <img src={ARR_LOOK[kind].image} alt="" className={cn('shrink-0 object-contain', className)} />
  )

/** An app's icon in the round, tinted setting badge. */
export const ArrIcon = ({ kind }: { kind: ArrKind }) => (
  <SettingIcon className={ARR_LOOK[kind].tint}><ArrMark kind={kind} className="size-6" /></SettingIcon>
)
