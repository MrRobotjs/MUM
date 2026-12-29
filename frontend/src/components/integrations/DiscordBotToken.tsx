import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faFloppyDisk, faKey } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts'
import { saveDiscordBotToken, type DiscordBot } from '../../lib/discordBot'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Spinner } from '@/components/ui/spinner'

export const DEVELOPER_PORTAL = 'https://discord.com/developers/applications'

export const DeveloperPortalLink = () => (
  <a href={DEVELOPER_PORTAL} target="_blank" rel="noopener noreferrer" className="font-medium underline underline-offset-4">Discord Developer Portal</a>
)

/** Saves a pasted token; MUM checks it with Discord first. */
export const useDiscordBotToken = (bot: DiscordBot, onSaved: (next: DiscordBot) => void) => {
  const { success, error: showError } = useAlerts()
  const [token, setToken] = useState('')
  const [saving, setSaving] = useState(false)
  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (saving || token.trim() === '') return
    setSaving(true)
    try {
      const next = await saveDiscordBotToken(token, bot.revision)
      setToken('')
      success('Bot token saved.')
      onSaved(next)
    } catch (err) {
      showError(`Couldn’t save the bot token: ${(err as Error).message}`)
    } finally {
      setSaving(false)
    }
  }
  return { token, setToken, saving, submit }
}

export const DiscordBotTokenDialog = ({ bot, open, onOpenChange, onSaved }: { bot: DiscordBot; open: boolean; onOpenChange: (open: boolean) => void; onSaved: (next: DiscordBot) => void }) => {
  const { token, setToken, saving, submit } = useDiscordBotToken(bot, (next) => { onOpenChange(false); onSaved(next) })
  const close = (next: boolean) => {
    if (saving) return
    if (!next) setToken('')
    onOpenChange(next)
  }
  return (
    <ResponsiveDialog icon={faKey} open={open} onOpenChange={close} title="Change the bot token"
      description="Choosing Reset Token at Discord stops the old one, so paste the new one here."
      footer={[
        <Button key="cancel" type="button" variant="outline" onClick={() => close(false)} disabled={saving}>Cancel</Button>,
        <Button key="save" type="submit" form="discord-bot-token-form" disabled={saving || token.trim() === ''}>
          {saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFloppyDisk} />}Save
        </Button>,
      ]}
    >
      <form id="discord-bot-token-form" onSubmit={(event) => void submit(event)} className="space-y-2">
        <Label htmlFor="new-discord-bot-token">Bot token</Label>
        <Input id="new-discord-bot-token" type="password" autoComplete="off" maxLength={200} value={token} onChange={(e) => setToken(e.target.value)} />
        <p className="text-xs text-muted-foreground">You find it in the <DeveloperPortalLink />, on your application’s Bot page. MUM checks it with Discord and never shows it again.</p>
      </form>
    </ResponsiveDialog>
  )
}
