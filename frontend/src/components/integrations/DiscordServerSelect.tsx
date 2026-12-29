import type { DiscordServerChannels } from '../../lib/discordBot'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

type DiscordServerSelectProps = {
  id: string
  value: string
  /** The Discord servers the bot is in, or null while they aren't known. */
  servers: DiscordServerChannels[] | null
  /** The saved one stays in the list while Discord can't be asked, or when the bot left it. */
  saved: { id: string; name: string } | null
  on: boolean
  about?: string
  onChange: (id: string) => void
}

/** Which of the bot's Discord servers something happens in. */
export const DiscordServerSelect = ({ id, value, servers, saved, on, about, onChange }: DiscordServerSelectProps) => (
  <div className="space-y-2">
    <Label htmlFor={id}>Discord server</Label>
    <Select value={value} onValueChange={onChange} disabled={!on}>
      <SelectTrigger id={id} className="w-full"><SelectValue placeholder="Choose a Discord server" /></SelectTrigger>
      <SelectContent>
        {saved && !servers?.some((server) => server.id === saved.id) && <SelectItem value={saved.id}>{saved.name}</SelectItem>}
        {servers?.map((server) => <SelectItem key={server.id} value={server.id}>{server.name}</SelectItem>)}
      </SelectContent>
    </Select>
    {about && <p className="text-xs text-muted-foreground">{about}</p>}
    {on && value === '' && <p className="text-xs text-status-warning">Choose a Discord server before saving.</p>}
  </div>
)
