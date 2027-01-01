import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faMagnifyingGlass } from '@fortawesome/free-solid-svg-icons'

/**
 * Searches to try, over the page below an empty search box. It takes the
 * width of the nearest positioned element around it.
 */
export const SearchExamples = ({ id, examples, onPick }: { id: string; examples: readonly string[]; onPick: (example: string) => void }) => (
  // A press must not take the focus from the box, or the examples would be gone before the click.
  <div onMouseDown={(event) => event.preventDefault()} className="absolute inset-x-0 top-full z-20 mt-2 rounded-md border bg-surface-raised p-1.5 text-surface-raised-foreground shadow-md">
    <p id={id} className="px-2.5 pt-1.5 pb-1 text-sm text-muted-foreground">Search for a title, or describe what you want:</p>
    {examples.map((example) => (
      <button type="button" key={example} onClick={() => onPick(example)} className="flex min-h-11 w-full items-center gap-3 rounded-sm px-2.5 text-left text-sm outline-none hover:bg-accent hover:text-accent-foreground focus-visible:bg-accent focus-visible:text-accent-foreground">
        <FontAwesomeIcon icon={faMagnifyingGlass} className="text-muted-foreground" />{example}
      </button>
    ))}
  </div>
)
