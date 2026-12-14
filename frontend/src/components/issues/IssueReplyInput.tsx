import { useId, useRef, useState, type KeyboardEvent } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { useIssueList } from '../../hooks/useIssues'
import { ISSUE_MESSAGE_MAX, issueStatusLabel, type Issue } from '../../lib/issues'
import { ISSUE_CLOSE_ICONS, ISSUE_PROGRESS_ICONS } from './issueIcons'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'

type MentionQuery = { start: number; end: number; term: string }

function mentionQuery(input: HTMLTextAreaElement): MentionQuery | null {
  const { selectionStart: cursor, selectionEnd, value } = input
  if (cursor !== selectionEnd) return null
  const match = /(?<![\p{L}\p{N}_#])#([\p{L}\p{N}_-]*)$/u.exec(value.slice(0, cursor))
  if (!match) return null
  const suffix = /^[\p{L}\p{N}_-]*/u.exec(value.slice(cursor))
  return { start: match.index, end: cursor + (suffix?.[0].length ?? 0), term: match[1] }
}

export function IssueReferenceIcon({ issue }: { issue: Pick<Issue, 'status' | 'progress'> }) {
  const { status, progress } = issue
  return <FontAwesomeIcon icon={status === 'open' ? ISSUE_PROGRESS_ICONS[progress] : ISSUE_CLOSE_ICONS[status]}
    className={status === 'open' ? 'text-status-success' : status === 'fixed' ? 'text-purple-500' : 'text-muted-foreground'}
    title={issueStatusLabel(status, progress, null)} />
}

export function IssueReplyInput({ issueID, value, onChange, disabled, placeholder, label = 'Reply', autoFocus }: {
  issueID: number
  value: string
  onChange: (value: string) => void
  disabled: boolean
  placeholder: string
  label?: string
  autoFocus?: boolean
}) {
  const input = useRef<HTMLTextAreaElement>(null)
  const listID = useId()
  const [query, setQuery] = useState<MentionQuery | null>(null)
  const [selected, setSelected] = useState(0)
  const { issues } = useIssueList(query && !disabled ? { q: query.term || undefined } : null)
  const suggestions = query && !disabled ? (issues ?? []).filter(issue => issue.id !== issueID).slice(0, 6) : []
  const index = Math.min(selected, suggestions.length - 1)

  const track = (element: HTMLTextAreaElement) => {
    const next = mentionQuery(element)
    if (next?.start !== query?.start || next?.term !== query?.term) setSelected(0)
    setQuery(next)
  }

  const insert = (issue: Issue) => {
    if (!query) return
    const reference = `#${issue.id} `
    const message = value.slice(0, query.start) + reference + value.slice(query.end).replace(/^ /, '')
    if (message.length > ISSUE_MESSAGE_MAX) return
    onChange(message)
    setQuery(null)
    requestAnimationFrame(() => {
      input.current?.focus()
      const cursor = query.start + reference.length
      input.current?.setSelectionRange(cursor, cursor)
    })
  }

  const navigate = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.nativeEvent.isComposing || !query) return
    if (event.key === 'Escape') {
      event.preventDefault()
      setQuery(null)
    } else if (suggestions.length && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
      event.preventDefault()
      setSelected((index + (event.key === 'ArrowDown' ? 1 : -1) + suggestions.length) % suggestions.length)
    } else if (suggestions.length && event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault()
      insert(suggestions[index])
    }
  }

  return (
    <div className="relative">
      <Textarea ref={input} aria-label={label} autoFocus={autoFocus} aria-autocomplete="list"
        aria-controls={suggestions.length ? listID : undefined}
        aria-activedescendant={index >= 0 ? `${listID}-${suggestions[index].id}` : undefined}
        rows={3} maxLength={ISSUE_MESSAGE_MAX} value={value} disabled={disabled} placeholder={placeholder}
        onChange={event => { onChange(event.target.value); track(event.target) }}
        onSelect={event => track(event.currentTarget)} onBlur={() => setQuery(null)} onKeyDown={navigate} />
      {suggestions.length ? (
        <ul id={listID} role="listbox" aria-label="Issues to reference" className="absolute top-full z-10 mt-1 max-h-52 w-full max-w-md overflow-y-auto rounded-lg border bg-surface-raised p-1 shadow-md">
          {suggestions.map((issue, position) => (
            <li key={issue.id} id={`${listID}-${issue.id}`} role="option" aria-selected={position === index}
              className={cn('flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent', position === index && 'bg-accent')}
              onMouseDown={event => event.preventDefault()} onClick={() => insert(issue)}>
              <IssueReferenceIcon issue={issue} />
              <span className="min-w-0 truncate">{issue.subject}</span>
              <span className="shrink-0 text-muted-foreground">#{issue.id}</span>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
