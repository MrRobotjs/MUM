import { useEffect, useState } from 'react'
import { faEye } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { SwitchRow } from '../common/SwitchRow'
import { DiscordPreview } from './DiscordPreview'
import { previewDestination, type DestinationDraft, type DiscordPreview as DiscordPreviewMessage, type NotificationTrigger } from '../../lib/destinations'

/** How one trigger's message looks on Discord, with sample details or the placeholders they fill. */
export function TextPreviewDialog({ draft, trigger, onClose }: { draft: DestinationDraft; trigger: NotificationTrigger; onClose: () => void }) {
  const [actual, setActual] = useState(true)
  const [preview, setPreview] = useState<DiscordPreviewMessage | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    previewDestination(draft, trigger, { placeholders: !actual, signal: controller.signal })
      .then((message) => { setPreview(message); setError('') })
      .catch((err) => { if (!controller.signal.aborted) setError((err as Error).message) })
    return () => controller.abort()
  }, [draft, trigger, actual])
  return (
    <ResponsiveDialog open onOpenChange={(open) => { if (!open) onClose() }} size="md" icon={faEye} title={`${trigger.label} preview`} description="How the message looks on Discord. Nothing is sent."
      footer={<Button type="button" variant="outline" onClick={onClose}>Close</Button>}>
      <div className="space-y-4">
        <SwitchRow id="preview-actual" label="Show actual text" hint={actual ? 'Sample details fill the placeholders. Turn off to see the placeholders.' : 'Showing the placeholders. Turn on to see what they become.'} checked={actual} onChange={setActual} />
        {error ? <p className="text-sm text-destructive">{error}</p>
          : preview ? <DiscordPreview preview={preview} />
            : <Skeleton className="h-32 w-full rounded-lg" />}
      </div>
    </ResponsiveDialog>
  )
}
