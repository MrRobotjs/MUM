import { useEffect, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDownload, faEye, faEyeSlash } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { useDiscoverDetails } from '../../hooks/useDiscover'
import { posterRequestable, type DiscoverTitle } from '../../lib/discover'
import { BlockTitleDialog, useUnblockTitle } from './BlockTitleDialog'
import { RequestDialog } from './RequestDialog'
import { RequestSeasonsDialog, useTitleRequest } from './TitleRequest'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/** A show's seasons are only known from its page details, so they load when
 * Request is pressed. People who may request for others get the request window. */
const ShowRequestDialog = ({ title, onClose }: { title: DiscoverTitle; onClose: () => void }) => {
  const { details, error } = useDiscoverDetails(title)
  const request = useTitleRequest(details, details)
  const { error: showError, info } = useAlerts()
  const nothingLeft = details !== undefined && !request.offered
  useEffect(() => {
    if (error) showError((error as Error).message)
    else if (nothingLeft) info(`Every season of ${title.title} is already requested or on a media server.`)
    else return
    onClose()
  }, [error, nothingLeft, title.title, showError, info, onClose])
  if (!details || !request.offered) return null
  if (request.forOthers) return <RequestDialog title={details} details={details} open onOpenChange={(open) => { if (!open) onClose() }} />
  return <RequestSeasonsDialog details={details} request={request} open onOpenChange={(open) => { if (!open) onClose() }} />
}

/**
 * The Request button on a hovered poster, for a title nobody has asked for
 * that no media server has. A movie is requested straight away; a show opens
 * the season picker the title page uses. People who may request for others
 * always get the request window, to pick who it's for.
 */
export const PosterRequestButton = ({ title }: { title: DiscoverTitle }) => {
  const request = useTitleRequest(title, undefined)
  const [picking, setPicking] = useState(false)
  if (!(request.allowed || request.forOthers) || !posterRequestable(title)) return null
  const isShow = title.media_type === 'tv'
  const noneLeft = request.limit?.left === 0 && !request.forOthers
  return (
    <>
      <Button size="sm" className="pointer-events-auto mt-2 w-full" disabled={request.sending || picking || noneLeft}
        title={noneLeft ? request.limit?.text : undefined} onClick={() => (isShow || request.forOthers ? setPicking(true) : void request.send())}>
        {request.sending || (picking && isShow) ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faDownload} />}Request
      </Button>
      {picking && isShow ? <ShowRequestDialog title={title} onClose={() => setPicking(false)} /> : null}
      {request.forOthers && !isShow ? <RequestDialog title={title} open={picking} onOpenChange={setPicking} /> : null}
    </>
  )
}

/** The administrator's corner button on a hovered poster: block the title from requests, or unblock it. */
export const PosterBlockButton = ({ title, className }: { title: DiscoverTitle; className?: string }) => {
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
