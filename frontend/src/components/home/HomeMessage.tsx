import { useId, useState, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBullhorn, faPenToSquare } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { HOME_MESSAGE_TEXT_MAX, HOME_MESSAGE_TITLE_MAX, messageParts, saveHomeMessage, type HomeMessage } from '../../lib/home'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Textarea } from '@/components/ui/textarea'

/** What administrators tell everyone, at the top of the Home page. */
export const HomeMessageCard = ({ message, edit }: { message: HomeMessage; edit?: ReactNode }) => (
  <Alert>
    <FontAwesomeIcon icon={faBullhorn} />
    <AlertTitle className="line-clamp-none wrap-anywhere">{message.title || 'Message from your administrator'}</AlertTitle>
    <AlertDescription>
      <p className="whitespace-pre-line wrap-anywhere">
        {messageParts(message.text).map((part, i) => part.url ? <a key={i} href={part.url} target="_blank" rel="noopener noreferrer" className="text-primary underline underline-offset-4">{part.text}</a> : part.text)}
      </p>
      {edit}
    </AlertDescription>
  </Alert>
)

const MessageDialog = ({ message, onClose, onSaved }: { message: HomeMessage | null; onClose: () => void; onSaved: () => void }) => {
  const id = useId()
  const { success } = useAlerts()
  const [title, setTitle] = useState(message?.title ?? '')
  const [text, setText] = useState(message?.text ?? '')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const changed = title.trim() !== (message?.title ?? '') || text.trim() !== (message?.text ?? '')

  const save = async (next: HomeMessage) => {
    setSaving(true)
    setError('')
    try {
      await saveHomeMessage(next)
    } catch (e) {
      setError((e as Error).message)
      setSaving(false)
      return
    }
    success(next.text ? 'Message saved' : 'Message removed')
    onSaved()
    onClose()
  }

  return (
    <ResponsiveDialog icon={faBullhorn} open onOpenChange={(open) => { if (!open && !saving) onClose() }} title={message ? 'Edit message' : 'Add a message'}
      description="Everyone sees it at the top of their Home page." bodyClassName="space-y-4" footer={
        <>
          {message ? <Button type="button" variant="destructive" className="sm:mr-auto" onClick={() => void save({ title: '', text: '' })} disabled={saving}>Remove</Button> : null}
          <Button type="button" variant="outline" onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" form={id} disabled={saving || !changed || !text.trim()}>{saving ? 'Saving…' : 'Save'}</Button>
        </>
      }>
      <form id={id} className="space-y-4" onSubmit={(event) => { event.preventDefault(); void save({ title: title.trim(), text: text.trim() }) }}>
        <div className="space-y-2">
          <Label htmlFor={`${id}-title`}>Title (optional)</Label>
          <Input id={`${id}-title`} value={title} maxLength={HOME_MESSAGE_TITLE_MAX} disabled={saving} placeholder="Message from your administrator" onChange={(event) => setTitle(event.target.value)} />
        </div>
        <div className="space-y-2">
          <Label htmlFor={`${id}-text`}>Message</Label>
          <Textarea id={`${id}-text`} value={text} rows={5} maxLength={HOME_MESSAGE_TEXT_MAX} disabled={saving} onChange={(event) => setText(event.target.value)} />
          <p className="text-xs text-muted-foreground">Web addresses become links.</p>
        </div>
        {error ? <p role="alert" className="text-sm text-destructive">{error}</p> : null}
      </form>
    </ResponsiveDialog>
  )
}

/** The administrators' button to write, change or remove the message. */
export const EditMessage = ({ message, onSaved }: { message: HomeMessage | null; onSaved: () => void }) => {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button type="button" variant="outline" size="sm" className={message ? 'mt-2' : undefined} onClick={() => setOpen(true)}>
        <FontAwesomeIcon icon={message ? faPenToSquare : faBullhorn} />{message ? 'Edit message' : 'Add a message'}
      </Button>
      {open ? <MessageDialog message={message} onClose={() => setOpen(false)} onSaved={onSaved} /> : null}
    </>
  )
}
