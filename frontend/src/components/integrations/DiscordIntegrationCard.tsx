import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import { faCircleCheck, faCircleMinus, faGear, faRightToBracket, faEnvelopeOpenText, faRobot } from '@fortawesome/free-solid-svg-icons'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { useNavigate } from '@tanstack/react-router'
import { type DiscordSettings } from '../../hooks/useSettings'
import { type DiscordBot } from '../../lib/discordBot'
import { appPaths } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { SettingIcon } from '../users/AccountSettings'
import { cn } from '@/lib/utils'

type Feature = readonly [label: string, on: boolean]

// One area of Discord (Sign-in, Invitations, Bot) and what is working there,
// drawn like a media service's features.
const FeatureGroup = ({ icon, title, features }: { icon: IconDefinition; title: string; features: readonly Feature[] }) => (
  <div className="space-y-2">
    <p className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
      <FontAwesomeIcon icon={icon} className="h-3 w-3" />
      {title}
    </p>
    <ul className="flex flex-wrap gap-x-3 gap-y-1 text-sm">
      {features.map(([label, on]) => (
        <li key={label} className={cn('flex items-center gap-2', !on && 'text-muted-foreground')}>
          <FontAwesomeIcon icon={on ? faCircleCheck : faCircleMinus} className={on ? 'h-3 w-3 text-primary' : 'h-3 w-3 opacity-50'} />
          <span className={on ? undefined : 'opacity-70'}>{label}</span>
          <span className="sr-only">{on ? '(on)' : '(off)'}</span>
        </li>
      ))}
    </ul>
  </div>
)

/**
 * Discord on the Integrations page: whether it is set up, what is working
 * (sign-in, invitation requirements, the bot) and the way into its settings.
 * It holds only the parts the person can set up.
 */
export const DiscordIntegrationCard = ({ settings, bot }: { settings: DiscordSettings | null; bot: DiscordBot | null }) => {
  const navigate = useNavigate()
  const connected = Boolean(settings?.enable_oauth && settings.verified_at)
  const on = connected || Boolean(bot?.enabled)
  const summary = connected ? settings?.guild_name ? `Connected · ${settings.guild_name}` : 'Connected' : bot?.enabled ? 'Bot is on' : 'Not set up'
  return (
    <Card className="h-full">
      <CardHeader>
        <div className="flex items-start justify-between gap-4">
          <div className="flex min-w-0 items-center gap-3">
            <SettingIcon className="bg-indigo-500/10 text-indigo-500"><FontAwesomeIcon icon={faDiscord} /></SettingIcon>
            <div className="min-w-0">
              <h2 className="text-lg font-semibold">Discord</h2>
              <p className="truncate text-sm text-muted-foreground" title={summary}>{summary}</p>
            </div>
          </div>
          <span className={cn('shrink-0 text-sm', on ? 'text-foreground' : 'text-muted-foreground')}>{on ? 'On' : 'Off'}</span>
        </div>
      </CardHeader>
      <CardContent className="flex flex-1 flex-col gap-4">
        <p className="text-sm text-muted-foreground">{settings ? 'Let people sign in with Discord, require Discord on invitations and check membership of your Discord server.' : 'Show in your Discord server what your media servers are doing.'}</p>
        <div className="space-y-3 rounded-lg border border-border/70 bg-muted/40 p-4">
          {settings && <>
          <FeatureGroup icon={faRightToBracket} title="Sign-in" features={[['Sign in with Discord', connected && Boolean(settings.sign_in_enabled)], ['Admins can sign in', connected && Boolean(settings.sign_in_admins)]]} />
          <FeatureGroup icon={faEnvelopeOpenText} title="Invitations" features={[['Require Discord', Boolean(settings.invite_ready)], ['Require server membership', Boolean(settings.membership_ready)]]} />
          </>}
          {bot && <FeatureGroup icon={faRobot} title="Bot" features={[['Online in Discord', bot.state === 'connected'], ['Live message', bot.enabled && bot.live_message.enabled]]} />}
        </div>
        <div className="mt-auto flex flex-wrap gap-2">
          {settings && <Button size="sm" onClick={() => navigate({ to: appPaths.discordSettings })}>
            <FontAwesomeIcon icon={faGear} />{connected ? 'Manage Discord' : 'Set up Discord'}
          </Button>}
          {bot && <Button size="sm" variant={settings ? 'outline' : 'default'} onClick={() => navigate({ to: appPaths.discordBot })}>
            <FontAwesomeIcon icon={faRobot} />{bot.token_set ? 'Manage bot' : 'Set up the bot'}
          </Button>}
        </div>
      </CardContent>
    </Card>
  )
}

export default DiscordIntegrationCard
