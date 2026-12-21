import { useState } from 'react'
import { faClone } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { closeAsDuplicate, issueNumber, type Issue } from '../../lib/issues'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'

export const DuplicateDialog = ({ issue, open, onOpenChange, onDone }: { issue: Issue; open: boolean; onOpenChange: (open: boolean) => void; onDone: () => Promise<unknown> }) => {
  const { success, error: showError } = useAlerts()
  const [value, setValue] = useState('')
  const [busy, setBusy] = useState(false)
  const original = issueNumber(value)
  const problem = value.trim() === '' ? null : original === null ? 'Enter an issue number, like #12.' : original === issue.id ? 'Choose another issue.' : null
  const close = async () => {
    if (original === null || problem) return
    setBusy(true)
    try {
      await closeAsDuplicate(issue, original)
      success(`Closed as a duplicate of #${original}. Its reporter and followers now follow that issue.`)
      setValue('')
      onOpenChange(false)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      await onDone()
      setBusy(false)
    }
  }
  return (
    <ResponsiveDialog icon={faClone} open={open} onOpenChange={onOpenChange} title={`Close #${issue.id} as a duplicate`} bodyClassName="-m-1 p-1"
      description="The reporter and everyone who has this too will follow the other issue instead."
      footer={
        <>
          <Button variant="outline" disabled={busy} onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button disabled={busy || original === null || problem !== null} onClick={() => void close()}>{busy ? <Spinner className="size-4" /> : null}Close as duplicate</Button>
        </>
      }>
      <div className="space-y-2">
        <Label htmlFor="duplicate-of">Duplicate of issue</Label>
        <Input id="duplicate-of" value={value} disabled={busy} inputMode="numeric" placeholder="#12" onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') void close() }} />
        {problem ? <p className="text-xs text-destructive">{problem}</p> : null}
      </div>
    </ResponsiveDialog>
  )
}

/** One issue and its thread: replies from the reporter, followers and people who manage issues, and status changes. */
