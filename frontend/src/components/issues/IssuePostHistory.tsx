import { useRef, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faChevronDown, faClockRotateLeft } from '@fortawesome/free-solid-svg-icons'
import { useIssuePostEdits, useIssuePostRevision } from '../../hooks/useIssues'
import { IssueHistoryEntry } from './IssueHistoryEntry'
import { issueRevisionDiff } from './issueRevisionDiff'
import { IssueTimestamp } from './IssueTimestamp'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

type RevisionEntry = { revision: number; name: string; timestamp: string; avatar?: string }
type IssuePostHistoryProps = { issue: number; post: number; revision: number; author: string; authorAvatar?: string; createdAt: string; lastEditor: string }

export function IssuePostHistory(props: IssuePostHistoryProps) {
  const trigger = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const [selected, setSelected] = useState<RevisionEntry | null>(null)
  const original = { revision: 1, name: props.author, timestamp: props.createdAt, avatar: props.authorAvatar }
  return (
    <>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button ref={trigger} type="button" variant="ghost" size="sm" className="h-7 max-w-56 gap-1.5 px-2 text-muted-foreground" title={`Last edited by ${props.lastEditor}`}>
            <span className="truncate">Last edited by {props.lastEditor}</span>
            <FontAwesomeIcon icon={faChevronDown} className="size-3! shrink-0" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" aria-label="Edit history" className="max-w-[calc(100vw-2rem)] space-y-2"
          onCloseAutoFocus={event => { if (selected) event.preventDefault() }}>
          <IssuePostHistoryEntries {...props} original={original} onSelect={entry => { setOpen(false); setSelected(entry) }} />
        </PopoverContent>
      </Popover>
      <ResponsiveDialog size="md" open={selected !== null} onOpenChange={value => { if (!value) setSelected(null) }}
        icon={faClockRotateLeft}
        title={selected?.revision === 1 ? 'Original message' : 'Viewing edit'}
        description="Message revision and author details"
        hideDescription
        bodyClassName="space-y-4"
        onCloseAutoFocus={event => { event.preventDefault(); trigger.current?.focus() }}>
          {selected ? <>
            <div className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-surface-raised px-4 py-3 text-sm">
              <span className="font-semibold wrap-anywhere">{selected.name}</span>
              <span className="text-muted-foreground">{selected.revision === 1 ? 'created' : 'edited'} <IssueTimestamp value={selected.timestamp} /></span>
              {selected.revision === props.revision ? <Badge variant="outline">Most recent</Badge> : null}
            </div>
            <RevisionText issue={props.issue} post={props.post} revision={selected.revision} />
          </> : null}
      </ResponsiveDialog>
    </>
  )
}

function IssuePostHistoryEntries({ issue, post, revision, original, onSelect }: IssuePostHistoryProps & { original: RevisionEntry; onSelect: (entry: RevisionEntry) => void }) {
  const { edits, error, isValidating, hasMore, loadMore } = useIssuePostEdits(issue, post, revision)
  return (
    <>
      <h3 className="text-sm font-semibold">Edit history</h3>
      {error ? <p role="alert" className="text-sm text-muted-foreground">Couldn’t load edit history.</p> : null}
      {!error && !edits.length && isValidating ? <p role="status" className="text-sm text-muted-foreground">Loading edits…</p> : null}
      {edits.length ? <ul className="max-h-60 space-y-2 overflow-y-auto">
        {edits.map(edit => <li key={edit.revision}>
          <RevisionButton entry={{ revision: edit.revision, name: edit.editor ?? 'Someone', timestamp: edit.edited_at }} onSelect={onSelect} />
        </li>)}
      </ul> : null}
      {hasMore && !error ? <Button type="button" variant="outline" size="sm" disabled={isValidating} onClick={() => void loadMore()}>Load older edits</Button> : null}
      <RevisionButton entry={original} onSelect={onSelect} />
    </>
  )
}

function RevisionButton({ entry, onSelect }: { entry: RevisionEntry; onSelect: (entry: RevisionEntry) => void }) {
  return <IssueHistoryEntry name={entry.name} avatar={entry.avatar} timestamp={entry.timestamp} created={entry.revision === 1} onSelect={() => onSelect(entry)} />
}

function RevisionText({ issue, post, revision }: { issue: number; post: number; revision: number }) {
  const { data, error } = useIssuePostRevision(issue, post, revision)
  if (error) return <p role="alert" className="text-sm text-destructive">Couldn’t load this message version.</p>
  if (!data) return <p role="status" className="text-sm text-muted-foreground">Loading message…</p>
  if (data.body === null) return <p className="text-sm text-muted-foreground">The text for this version wasn’t saved.</p>
  const diff = data.previous_body === null ? null : issueRevisionDiff(data.previous_body, data.body)
  return <div className="space-y-3 text-sm">
    {revision > 1 && diff === null ? <p className="text-muted-foreground">The previous version wasn’t saved.</p> : null}
    <p className="border-l-2 border-border pl-3 wrap-anywhere whitespace-pre-wrap">
      {diff ? diff.map((part, index) => part.kind === 'added'
        ? <ins key={index} className="bg-status-success/20 underline decoration-status-success">{part.text}</ins>
        : part.kind === 'removed'
          ? <del key={index} className="bg-destructive/15 line-through decoration-destructive">{part.text}</del>
          : <span key={index}>{part.text}</span>) : data.body}
    </p>
  </div>
}
