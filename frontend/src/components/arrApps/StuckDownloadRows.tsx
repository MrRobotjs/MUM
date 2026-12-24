import { useState, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronRight } from '@fortawesome/free-solid-svg-icons'
import { ARR_APPS, type ArrApp } from '../../lib/arrApps'
import type { AttentionGroup } from '../../lib/arrAppHistory'
import { attentionReason, removalReason, stuckShownTitle, type StuckItem, type StuckRemoval, type StuckSettings } from '../../lib/stuckDownloads'
import { Poster } from '../library/LibraryOverview'
import { StrikePips, StuckDetails, type StuckDetailsSubject } from './StuckDetails'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

/** A small poster, the title and what happened, with a status at the end. */
const DownloadRow = ({ app, poster, name, detail, note, end, turned, onOpen, ...rest }: {
  app: ArrApp; poster: string | null; name: string; detail: string; note: string; end?: ReactNode; turned?: boolean; onOpen: () => void; 'aria-expanded'?: boolean
}) => (
  <button type="button" onClick={onOpen} {...rest} className="flex w-full items-center gap-3.5 rounded-md py-2.5 text-left text-sm outline-none hover:bg-muted/30 focus-visible:ring-2 focus-visible:ring-ring">
    <Poster url={poster} title={name} className={cn(ARR_APPS[app.kind].art, 'w-10 shrink-0')} />
    <span className="min-w-0 flex-1">
      <span className="line-clamp-4 font-medium wrap-anywhere">{name}{detail ? <span className="font-normal text-muted-foreground"> {detail}</span> : null}</span>
      <span className="line-clamp-2 text-muted-foreground wrap-anywhere">{note}</span>
    </span>
    {end}
    <FontAwesomeIcon icon={faChevronRight} className={cn('mr-1 text-xs text-muted-foreground transition-transform', turned && 'rotate-90')} />
  </button>
)

/** How close a download is to being removed, or that its import failed when the list doesn't say so. */
const ItemStatus = ({ item, settings, mixed }: { item: StuckItem; settings: StuckSettings; mixed: boolean }) => {
  if (!item.failed_import || settings.remove_failed_imports)
    return (
      <span className="w-18 shrink-0 space-y-1.5 text-right text-xs text-muted-foreground">
        <span className="block whitespace-nowrap">{item.strikes} of {settings.strikes} checks</span>
        <StrikePips strikes={item.strikes} of={settings.strikes} />
      </span>
    )
  return mixed ? <Badge variant="destructive" className="shrink-0">Import failed</Badge> : null
}

/**
 * The downloads of one title that need attention. One opens its details;
 * several open into a row each. mixed: the list holds stuck downloads and
 * failed imports together, so each row says which it is.
 */
export const AttentionRow = ({ app, group, settings, mixed = false }: { app: ArrApp; group: AttentionGroup; settings: StuckSettings; mixed?: boolean }) => {
  const [open, setOpen] = useState(false)
  const [first] = group.items
  const several = group.items.length > 1
  const row = (item: StuckItem, detail: string, onOpen: () => void) => ({
    app, poster: item.poster_url, name: group.name, detail, note: attentionReason(item, settings, ARR_APPS[app.kind].name), onOpen,
    end: <ItemStatus item={item} settings={settings} mixed={mixed} />,
  })
  if (!several) {
    return (
      <li>
        <DownloadRow {...row(first, stuckShownTitle(first).detail, () => setOpen(true))} />
        <StuckDetails app={app} subject={{ kind: 'item', item: first, settings }} open={open} onOpenChange={setOpen} />
      </li>
    )
  }
  const details = [...new Set(group.items.map((item) => stuckShownTitle(item).detail).filter(Boolean))].sort()
  return (
    <li>
      <DownloadRow {...row(first, details.length === group.items.length ? details.join(', ') : `${group.items.length} downloads`, () => setOpen(!open))} turned={open} aria-expanded={open} />
      {open ? <ul className="mb-2 ml-5 divide-y border-l pl-5">{group.items.map((item, n) => <SingleRow key={n} {...row(item, stuckShownTitle(item).detail, () => {})} subject={{ kind: 'item', item, settings }} />)}</ul> : null}
    </li>
  )
}

/** A row that opens its download's details. */
const SingleRow = ({ subject, ...row }: { subject: StuckDetailsSubject } & Parameters<typeof DownloadRow>[0]) => {
  const [open, setOpen] = useState(false)
  return (
    <li>
      <DownloadRow {...row} onOpen={() => setOpen(true)} />
      <StuckDetails app={row.app} subject={subject} open={open} onOpenChange={setOpen} />
    </li>
  )
}

/** A download that was removed, or would have been in a dry run. */
export const RemovalRow = ({ app, removal, time }: { app: ArrApp; removal: StuckRemoval; time: string }) => {
  const { name, detail } = stuckShownTitle(removal)
  return (
    <SingleRow app={app} subject={{ kind: 'removal', removal }} poster={removal.poster_url} name={name} detail={detail} note={removalReason(removal)} onOpen={() => {}}
      end={<span className="shrink-0 whitespace-nowrap text-muted-foreground tabular-nums">{time}</span>} />
  )
}
