import { useId, useState } from 'react'
import { useDiscoverFeature } from '../../hooks/useDiscoverFeature'
import { editIssueDetails, ISSUE_KINDS, ISSUE_SUBJECT_MAX, issueKinds, type Issue, type IssueKind } from '../../lib/issues'
import { Poster } from '../library/LibraryOverview'
import { IssueTitlePicker, type IssueTitleSelection } from './IssueTitlePicker'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { faPenToSquare } from '@fortawesome/free-solid-svg-icons'

export const EditIssueDialog = ({ issue, onClose, onSaved }: { issue: Issue; onClose: () => void; onSaved: () => void }) => {
  const id = useId()
  const { discover } = useDiscoverFeature()
  const [original] = useState(issue)
  const [subject, setSubject] = useState(original.subject)
  const [kind, setKind] = useState<IssueKind | ''>(original.kind)
  const [attachment, setAttachment] = useState<IssueTitleSelection | null>(() =>
    original.media_type && original.tmdb_id ? {
      media_type: original.media_type,
      tmdb_id: original.tmdb_id,
      title: original.title ?? 'Movie or show',
      year: original.year,
      poster_url: original.poster_url,
    } : null)
  const [picking, setPicking] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const title = subject.trim()
  const attachmentChanged = (attachment?.media_type ?? null) !== original.media_type || (attachment?.tmdb_id ?? null) !== original.tmdb_id
  const changed = title !== original.subject || kind !== original.kind || attachmentChanged
  const categories = issueKinds(attachment !== null)
  const canSave = changed && title && kind && categories.includes(kind) && !saving && !picking

  const chooseAttachment = (next: IssueTitleSelection | null) => {
    setAttachment(next)
    setPicking(false)
    if (kind && !issueKinds(next !== null).includes(kind)) setKind('')
  }

  const save = async () => {
    if (!canSave || !kind) return
    setSaving(true)
    setError('')
    try {
      await editIssueDetails(original, {
        subject: title,
        kind,
        ...(attachmentChanged ? {
          attachment: attachment ? { media_type: attachment.media_type, tmdb_id: attachment.tmdb_id, tvdb_id: attachment.tvdb_id } : {},
        } : {}),
      })
    } catch (e) {
      setError((e as Error).message)
      setSaving(false)
      return
    }
    onSaved()
  }

  return (
    <ResponsiveDialog icon={faPenToSquare} open onOpenChange={open => { if (!open && !saving) onClose() }} title="Edit issue"
      bodyClassName="space-y-4" footer={
        <>
          <Button variant="outline" onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" form={id} disabled={!canSave}>{saving ? 'Saving…' : 'Save changes'}</Button>
        </>
      }>
      <form id={id} className="space-y-4" onSubmit={event => { event.preventDefault(); void save() }}>
        <div className="space-y-2">
          <Label htmlFor={`${id}-title`}>Title</Label>
          <Input id={`${id}-title`} value={subject} maxLength={ISSUE_SUBJECT_MAX} disabled={saving} onChange={event => setSubject(event.target.value)} />
        </div>
        <div className="space-y-2">
          <Label htmlFor={`${id}-category`}>Category</Label>
          <Select value={kind} onValueChange={value => setKind(value as IssueKind)} disabled={saving}>
            <SelectTrigger id={`${id}-category`} className="w-full"><SelectValue placeholder="Choose…" /></SelectTrigger>
            <SelectContent>{categories.map(category => <SelectItem key={category} value={category}>{ISSUE_KINDS[category]}</SelectItem>)}</SelectContent>
          </Select>
          {kind === 'account' ? <p className="text-sm text-muted-foreground">Account issues are private.</p> : null}
        </div>
      </form>
      <section aria-labelledby={`${id}-attachment`} className="space-y-2">
        <h3 id={`${id}-attachment`} className="text-sm font-medium">Attached content</h3>
        {attachment ? (
          <div className="flex flex-wrap items-center gap-3 rounded-lg border p-2">
            <Poster url={attachment.poster_url} title={attachment.title} className="aspect-2/3 w-8 shrink-0" />
            <span className="min-w-0 flex-1 text-sm font-medium">{attachment.title}{attachment.year ? ` (${attachment.year})` : ''}</span>
            <div className="flex gap-1">
              {discover && !picking ? <Button type="button" variant="ghost" size="sm" onClick={() => setPicking(true)} disabled={saving}>Change</Button> : null}
              <Button type="button" variant="ghost" size="sm" onClick={() => chooseAttachment(null)} disabled={saving}>Remove</Button>
            </div>
          </div>
        ) : <p className="text-sm text-muted-foreground">No movie or show attached.</p>}
        {discover && !attachment && !picking ? <Button type="button" variant="outline" size="sm" onClick={() => setPicking(true)} disabled={saving}>Add content</Button> : null}
        {picking ? (
          <>
            <IssueTitlePicker onPick={chooseAttachment} />
            <Button type="button" variant="ghost" size="sm" onClick={() => setPicking(false)}>Cancel search</Button>
          </>
        ) : null}
      </section>
      {error ? <p role="alert" className="text-sm text-destructive">{error}</p> : null}
    </ResponsiveDialog>
  )
}
