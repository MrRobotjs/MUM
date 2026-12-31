import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronLeft, faChevronRight } from '@fortawesome/free-solid-svg-icons'
import type { ScrollEdges } from '../../lib/scrollEdges'
import { Button } from '@/components/ui/button'

/** A sideways row's left and right buttons; each is disabled at its end of the row. */
export const ScrollButtons = ({ label, edges, scroll }: { label: string; edges: ScrollEdges; scroll: (direction: -1 | 1) => void }) => (
  <>
    <Button type="button" variant="ghost" size="icon" aria-label={`Scroll ${label} left`} disabled={edges === 'none' || edges === 'end'} onClick={() => scroll(-1)}><FontAwesomeIcon icon={faChevronLeft} /></Button>
    <Button type="button" variant="ghost" size="icon" aria-label={`Scroll ${label} right`} disabled={edges === 'none' || edges === 'start'} onClick={() => scroll(1)}><FontAwesomeIcon icon={faChevronRight} /></Button>
  </>
)
