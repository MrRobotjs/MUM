import { cn } from '@/lib/utils'

// Each picture is tinted, so the cards read as one set whatever is on them.
const TINT_HUES = [45, 215, 10, 275, 75, 160, 310, 25]

/** What every genre card is made of; the card itself is a `group` that is `relative isolate` and clips what is in it. */
export const GENRE_CARD = 'group relative isolate block aspect-video overflow-hidden rounded-lg bg-zinc-700 text-left ring-2 focus-visible:outline-none focus-visible:ring-ring'

/** A genre's tinted picture with its name over it; without a picture it is plain. */
export const GenrePicture = ({ name, place, picture, hidden }: { name: string; place: number; picture?: string; hidden?: boolean }) => (
  <>
    {picture ? <img key={picture} src={picture} alt="" loading="lazy" onError={(e) => { e.currentTarget.hidden = true }} className="absolute inset-0 size-full object-cover transition-transform duration-300 group-hover:scale-105 motion-reduce:transition-none" /> : null}
    <span aria-hidden className="absolute inset-0 opacity-60 mix-blend-color" style={{ backgroundColor: `oklch(0.55 0.15 ${TINT_HUES[place % TINT_HUES.length]})` }} />
    <span aria-hidden className={cn('absolute inset-0 bg-linear-to-t from-black/80 to-black/10', hidden && 'bg-black/60')} />
    <span className={cn('absolute inset-x-2.5 bottom-2 text-sm leading-tight font-semibold text-white', hidden && 'text-white/70 line-through')}>{name}</span>
  </>
)
