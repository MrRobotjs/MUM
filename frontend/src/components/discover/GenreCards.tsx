import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faXmark } from '@fortawesome/free-solid-svg-icons'
import { GENRE_CARD, GenrePicture } from './GenrePicture'
import { cycleGenre, type GenrePicks } from '../../lib/genrePicks'
import { cn } from '@/lib/utils'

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
        return (
          <button key={id} type="button" aria-label={shown ? `${name}, shown` : hidden ? `${name}, hidden` : name} onClick={() => onChange(cycleGenre(picks, id, max))}
            className={cn(GENRE_CARD, shown ? 'ring-primary' : 'ring-transparent', hidden && 'grayscale')}>
            <GenrePicture name={name} place={i} picture={pictures?.get(id)} hidden={hidden} />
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
