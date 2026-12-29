import { useState, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowUpRightFromSquare, faCheck, faGlobe, faPlus, faPowerOff } from '@fortawesome/free-solid-svg-icons'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import { useAlerts } from '../../contexts'
import { discordBotForm, saveDiscordBot, type DiscordBot } from '../../lib/discordBot'
import { CardActions } from '../common/CardActions'
import { DEVELOPER_PORTAL, DiscordBotTokenDialog, useDiscordBotToken } from './DiscordBotToken'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { IconCircle } from '@/components/ui/icon-circle'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'

const Step = ({ number, children }: { number: number; children: ReactNode }) => (
  <li className="flex gap-3">
    <span aria-hidden="true" className="flex size-7 shrink-0 items-center justify-center rounded-full bg-muted text-sm font-medium">{number}</span>
    <div className="min-w-0 flex-1 space-y-2 pt-0.5">{children}</div>
  </li>
)

/** The Bot tab while the bot is off: the three steps, and turning it on. */
export const DiscordBotSetup = ({ bot, onChanged }: { bot: DiscordBot; onChanged: (next: DiscordBot) => void }) => {
  const { success, error: showError } = useAlerts()
  const { token, setToken, saving, submit } = useDiscordBotToken(bot, onChanged)
  const [changing, setChanging] = useState(false)
  const [turningOn, setTurningOn] = useState(false)

  const turnOn = async () => {
    setTurningOn(true)
    try {
      onChanged(await saveDiscordBot({ ...discordBotForm(bot), enabled: true }, bot.revision))
      success('The Discord bot is on.')
    } catch (err) {
      showError(`Couldn’t turn on the bot: ${(err as Error).message}`)
    } finally {
      setTurningOn(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <IconCircle icon={faDiscord} className="size-10" />
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Discord Bot</CardTitle>
            <CardDescription>Off. It runs inside MUM, with nothing else to install.</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-6">
        <ol className="space-y-6">
          <Step number={1}>
            <p className="text-sm font-medium">Create a bot at Discord</p>
            <p className="text-xs text-muted-foreground">Open the Discord Developer Portal, choose your application or make a new one, then Bot and Reset Token.</p>
            <Button asChild variant="outline" size="sm">
              <a href={DEVELOPER_PORTAL} target="_blank" rel="noopener noreferrer"><FontAwesomeIcon icon={faArrowUpRightFromSquare} />Open the Developer Portal</a>
            </Button>
          </Step>
          <Step number={2}>
            {bot.token_set ? <>
              <p className="text-sm font-medium">Paste the bot token</p>
              <div className="flex flex-wrap items-center gap-3">
                <p className="flex min-w-0 items-center gap-2 text-sm"><FontAwesomeIcon icon={faCheck} className="text-primary" /><span className="wrap-anywhere">{bot.bot_name ?? 'The bot'} is ready.</span></p>
                <Button type="button" variant="outline" size="sm" onClick={() => setChanging(true)}>Change token</Button>
              </div>
            </> : (
              <form onSubmit={(event) => void submit(event)} className="space-y-2">
                <Label htmlFor="discord-bot-token">Paste the bot token</Label>
                <div className="flex flex-col gap-2 sm:flex-row">
                  <Input id="discord-bot-token" type="password" autoComplete="off" maxLength={200} placeholder="Bot token" value={token} onChange={(e) => setToken(e.target.value)} />
                  <Button type="submit" disabled={saving || token.trim() === ''}>{saving ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faCheck} />}Check and save</Button>
                </div>
                <p className="text-xs text-muted-foreground">MUM checks it with Discord and never shows it again.</p>
              </form>
            )}
          </Step>
          <Step number={3}>
            <p className="text-sm font-medium">Add the bot to your Discord server</p>
            <p className="text-xs text-muted-foreground">MUM makes the link with only the access it needs: seeing channels and posting messages. Statistics channels need more, and MUM only asks for that once you turn them on.</p>
            {bot.invite_url ? (
              <Button asChild variant="outline" size="sm">
                <a href={bot.invite_url} target="_blank" rel="noopener noreferrer"><FontAwesomeIcon icon={faPlus} />Add to Discord</a>
              </Button>
            ) : <Button type="button" variant="outline" size="sm" disabled><FontAwesomeIcon icon={faPlus} />Add to Discord</Button>}
          </Step>
        </ol>
        <p className="flex items-start gap-2 text-xs text-muted-foreground">
          <FontAwesomeIcon icon={faGlobe} className="mt-0.5" />
          <span>MUM connects out to Discord, so this also works when MUM can’t be reached from the internet.</span>
        </p>
        <CardActions>
          <Button type="button" onClick={() => void turnOn()} disabled={!bot.token_set || turningOn}>
            {turningOn ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faPowerOff} />}Turn on the bot
          </Button>
        </CardActions>
      </CardContent>
      <DiscordBotTokenDialog bot={bot} open={changing} onOpenChange={setChanging} onSaved={onChanged} />
    </Card>
  )
}
