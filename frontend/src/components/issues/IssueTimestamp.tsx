import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { issueDate } from '../../lib/issues'

export function IssueTimestamp({ value }: { value: string }) {
  const { timeZone } = useAccountDisplay()
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return '—'

  const title = timeZone ? new Intl.DateTimeFormat('en-US', {
    timeZone,
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
    hour12: true,
    timeZoneName: 'short',
  }).format(date) : undefined

  return <time dateTime={value} title={title}>{issueDate(value, timeZone)}</time>
}
