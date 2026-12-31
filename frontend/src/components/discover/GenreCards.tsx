import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faXmark } from '@fortawesome/free-solid-svg-icons'
import { cycleGenre, type GenrePicks } from '../../lib/genrePicks'
import { cn } from '@/lib/utils'

// Each picture is tinted, so the cards read as one set whatever is on them.
const TINT_HUES = [45, 215, 10, 275, 75, 160, 310, 25]

/** Genres as picture cards: one click shows a genre, a second hides it and a third clears it. */
export const GenreCards = <ID extends number | string>({ genres, pictures, picks, max, onChange }: {
  genres: readonly { id: ID; name: string }[]
  /** Pictures by genre; a card without one is plain. */
  pictures?: ReadonlyMap<ID, string>
  picks: GenrePicks<ID>
  /** The most genres that can be shown, and hidden. */
  max: number
  onChange: (picks: GenrePicks<ID>) => void
}) => (
  <div className="space-y-3">
    <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
      {genres.map(({ id, name }, i) => {
        const shown = picks.shown.includes(id), hidden = picks.hidden.includes(id)
        const picture = pictures?.get(id)
        return (
          <button key={id} type="button" aria-label={shown ? `${name}, shown` : hidden ? `${name}, hidden` : name} onClick={() => onChange(cycleGenre(picks, id, max))}
            className={cn('group relative isolate aspect-video overflow-hidden rounded-lg bg-zinc-700 text-left ring-2 focus-visible:outline-none focus-visible:ring-ring', shown ? 'ring-primary' : 'ring-transparent', hidden && 'grayscale')}>
            {picture ? <img key={picture} src={picture} alt="" loading="lazy" onError={(e) => { e.currentTarget.hidden = true }} className="absolute inset-0 size-full object-cover transition-transform duration-300 group-hover:scale-105 motion-reduce:transition-none" /> : null}
            <span aria-hidden className="absolute inset-0 opacity-60 mix-blend-color" style={{ backgroundColor: `oklch(0.55 0.15 ${TINT_HUES[i % TINT_HUES.length]})` }} />
            <span aria-hidden className={cn('absolute inset-0 bg-linear-to-t from-black/80 to-black/10', hidden && 'bg-black/60')} />
            <span className={cn('absolute inset-x-2.5 bottom-2 text-sm leading-tight font-semibold text-white', hidden && 'text-white/70 line-through')}>{name}</span>
            {shown || hidden ? (
              <span aria-hidden className={cn('absolute top-1.5 right-1.5 flex size-6 items-center justify-center rounded-full text-xs', shown ? 'bg-primary text-primary-foreground' : 'bg-black/80 text-white')}>
                <FontAwesomeIcon icon={shown ? faCheck : faXmark} />
              </span>
            ) : null}
          </button>
        )
      })}
    </div>
    <p className="text-xs text-muted-foreground">Pick a genre once to show it, twice to hide it.</p>
  </div>
)
