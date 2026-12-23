import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDownload, faEye, faEyeSlash } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useDiscoverDetails } from '../../hooks/useDiscover'
import { posterRequestable, type DiscoverTitle } from '../../lib/discover'
import type { RequestableTitle } from '../../lib/requests'
import { BlockTitleDialog, useUnblockTitle } from './BlockTitleDialog'
import { RequestDialog } from './RequestDialog'
import { useTitleRequest } from './TitleRequest'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/** The window needs the title's page details (its backdrop and a show's
 * seasons), so they load when Request is pressed. */
const PosterRequestWindow = ({ title, onClose }: { title: DiscoverTitle; onClose: () => void }) => {
  const { details, error } = useDiscoverDetails(title)
  const request = useTitleRequest(details, details)
  const { error: showError, info } = useAlerts()
  // Once the window has opened it stays until it closes: a request it sends
  // makes the refreshed title look already requested.
  const [opened, setOpened] = useState(false)
  if (!opened && details && request.offered) setOpened(true)
  const nothingLeft = details !== undefined && !request.offered && !opened
  useEffect(() => {
    if (error) showError((error as Error).message)
    else if (nothingLeft) info(title.media_type === 'tv' ? `Every season of ${title.title} is already requested or on a media server.` : `${title.title} is already requested or on a media server.`)
    else return
    onClose()
  }, [error, nothingLeft, title.title, title.media_type, showError, info, onClose])
  if (!details || !(opened || request.offered)) return null
  return <RequestDialog details={details} open onOpenChange={(open) => { if (!open) onClose() }} />
}

/**
 * The Request button on a hovered poster or cover, for a title nobody has asked for
 * that no media server has. It opens the request window the title page uses.
 */
export const PosterRequestButton = ({ title }: { title: RequestableTitle }) => {
  const request = useTitleRequest(title, undefined)
  const [picking, setPicking] = useState(false)
  if (!(request.allowed || request.forOthers) || !posterRequestable(title)) return null
  const noneLeft = request.limit?.left === 0 && !request.forOthers
  return (
    <>
      <Button size="sm" className="pointer-events-auto mt-2 w-full" disabled={picking || noneLeft}
        title={noneLeft ? request.limit?.text : undefined} onClick={() => setPicking(true)}>
        {picking ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faDownload} />}Request
      </Button>
      {!picking ? null : title.media_type === 'album'
        ? <RequestDialog details={title} open onOpenChange={(open) => { if (!open) setPicking(false) }} />
        : <PosterRequestWindow title={title} onClose={() => setPicking(false)} />}
    </>
  )
}

/** The administrator's corner button on a hovered poster: block the title from requests, or unblock it. */
export const PosterBlockButton = ({ title, className }: { title: RequestableTitle; className?: string }) => {
  const { unblock, unblocking } = useUnblockTitle()
  const [blocking, setBlocking] = useState(false)
  const label = title.blocked ? `Unblock ${title.title}` : `Block ${title.title} from requests`
  return (
    <>
      <Button variant="outline" size="icon-sm" aria-label={label} title={label} disabled={unblocking}
        className={cn('pointer-events-auto border-white/40 bg-black/50 text-white backdrop-blur-sm hover:bg-black/70 hover:text-white dark:border-white/40 dark:bg-black/50 dark:hover:bg-black/70', className)}
        onClick={() => (title.blocked ? void unblock(title) : setBlocking(true))}>
        {unblocking ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={title.blocked ? faEye : faEyeSlash} />}
      </Button>
      {title.blocked ? null : <BlockTitleDialog title={title} open={blocking} onOpenChange={setBlocking} />}
    </>
  )
}
