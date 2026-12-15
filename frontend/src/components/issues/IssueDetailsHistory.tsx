import { useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faClockRotateLeft } from '@fortawesome/free-solid-svg-icons'
import { useIssueDetailsEdits } from '../../hooks/useIssues'
import { ISSUE_KINDS, ISSUE_VISIBILITY, issueWhere, type Issue, type IssueDetailsEdit, type IssueDetailsSnapshot } from '../../lib/issues'
import { IssueTimestamp } from './IssueTimestamp'
import { IssueHistoryEntry } from './IssueHistoryEntry'
import { AccountAvatar } from '../users/AccountAvatar'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

export function IssueDetailsHistory({ issue, reporterAvatar }: { issue: Issue; reporterAvatar?: string }) {
  const trigger = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const [selected, setSelected] = useState<{ edit: IssueDetailsEdit; baseline: boolean } | null>(null)
  const { edits, error, isValidating, hasMore, loadMore } = useIssueDetailsEdits(issue.id, issue.revision, open)
  const first = edits.find(edit => edit.first)
  const select = (edit: IssueDetailsEdit, baseline = false) => {
    setSelected({ edit, baseline })
    setOpen(false)
  }
  const selectedName = selected?.baseline ? issue.reporter : selected?.edit.editor ?? 'Someone'
  const selectedAvatar = selected?.baseline ? reporterAvatar : selected?.edit.avatar_url
  return (
    <>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button ref={trigger} type="button" variant="ghost" size="icon" aria-label="View issue edit history" title="View issue edit history">
            <FontAwesomeIcon icon={faClockRotateLeft} />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" aria-label="Issue edit history" className="max-w-[calc(100vw-2rem)] space-y-2"
          onCloseAutoFocus={event => { if (selected) event.preventDefault() }}>
          <h2 className="text-sm font-semibold">Edit history</h2>
          {error ? <p role="alert" className="text-sm text-destructive">Couldn’t load edit history.</p> : null}
          {!error && !edits.length ? <p role="status" className="text-sm text-muted-foreground">{isValidating ? 'Loading edits…' : 'No edits to show.'}</p> : null}
          <ul className="max-h-60 space-y-2 overflow-y-auto">
            {edits.map(edit => (
              <li key={edit.revision}>
                <IssueHistoryEntry name={edit.editor ?? 'Someone'} avatar={edit.avatar_url} timestamp={edit.edited_at} onSelect={() => select(edit)} />
              </li>
            ))}
          </ul>
          {hasMore && !error ? <Button type="button" variant="outline" size="sm" disabled={isValidating} onClick={() => void loadMore()}>Load older edits</Button> : null}
          {first ? <IssueHistoryEntry name={issue.reporter} avatar={reporterAvatar} timestamp={issue.created_at} created onSelect={() => select(first, true)} /> : null}
        </PopoverContent>
      </Popover>
      <Dialog open={selected !== null} onOpenChange={value => { if (!value) setSelected(null) }}>
        <DialogContent className="gap-0 overflow-hidden p-0 sm:max-w-2xl"
          onCloseAutoFocus={event => { event.preventDefault(); trigger.current?.focus() }}>
          {selected ? <>
            <DialogHeader className="border-b px-5 py-4 pr-12">
              <DialogTitle>{selected.baseline ? 'Starting issue details' : 'Viewing issue edit'}</DialogTitle>
              <DialogDescription className="sr-only">Issue details at this revision</DialogDescription>
            </DialogHeader>
            <div className="flex flex-wrap items-center gap-2 border-b bg-surface-raised px-5 py-3 text-sm">
              <AccountAvatar key={selectedAvatar ?? selectedName} url={selectedAvatar ?? null} name={selectedName} />
              <span className="font-semibold wrap-anywhere">{selectedName}</span>
              <span className="text-muted-foreground">{selected.baseline ? 'created' : 'edited'} <IssueTimestamp value={selected.baseline ? issue.created_at : selected.edit.edited_at} /></span>
            </div>
            <IssueDetailsChanges edit={selected.edit} baseline={selected.baseline} />
          </> : null}
        </DialogContent>
      </Dialog>
    </>
  )
}

function attachedContent(details: IssueDetailsSnapshot): string {
  if (!details.title) return 'None'
  const year = details.year ? ` (${details.year})` : ''
  const location = issueWhere(details)
  return `${details.title}${year}${location ? ` · ${location}` : ''}`
}

function IssueDetailsChanges({ edit: { before, after }, baseline }: { edit: IssueDetailsEdit; baseline: boolean }) {
  const fields = [
    { label: 'Title', previous: before.subject, current: after.subject },
    { label: 'Category', previous: ISSUE_KINDS[before.kind], current: ISSUE_KINDS[after.kind] },
    { label: 'Attached content', previous: attachedContent(before), current: attachedContent(after) },
    { label: 'Visibility', previous: ISSUE_VISIBILITY[before.visibility], current: ISSUE_VISIBILITY[after.visibility] },
  ]
  const attachmentChanged = before.media_type !== after.media_type || before.tmdb_id !== after.tmdb_id
  return (
    <dl className="max-h-[55dvh] space-y-3 overflow-y-auto p-5 text-sm">
      {fields.filter(field => baseline || field.previous !== field.current || (field.label === 'Attached content' && attachmentChanged)).map(field => (
        <div key={field.label} className="space-y-1">
          <dt className="font-semibold">{field.label}</dt>
          {baseline ? <dd className="wrap-anywhere">{field.previous}</dd> : <dd className="space-y-1 wrap-anywhere">
            <div><span className="sr-only">Before </span><del className="rounded-sm bg-destructive/15 px-1">{field.previous}</del></div>
            <div><span className="sr-only">After </span><ins className="rounded-sm bg-status-success/20 px-1 no-underline">{field.current}</ins></div>
          </dd>}
        </div>
      ))}
    </dl>
  )
}
