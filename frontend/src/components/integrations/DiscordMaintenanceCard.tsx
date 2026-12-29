import { faScrewdriverWrench } from '@fortawesome/free-solid-svg-icons'
import { MAINTENANCE_REASON_LIMIT, maintenanceUnseen, serversInDiscord, withChoice, type DiscordBotForm, type DiscordBotServer } from '../../lib/discordBot'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { IconCircle } from '@/components/ui/icon-circle'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { ServiceSettingIcon } from '@/components/users/AccountSettings'

type DiscordMaintenanceCardProps = { servers: DiscordBotServer[]; form: DiscordBotForm; onChange: (change: Partial<DiscordBotForm>) => void }

/** Telling Discord that servers are away on purpose: which ones, why and until when. */
export const DiscordMaintenanceCard = ({ servers, form, onChange }: DiscordMaintenanceCardProps) => {
  const { on, servers: chosen, reason, endsAt } = form.maintenance
  const change = (next: Partial<DiscordBotForm['maintenance']>) => onChange({ maintenance: { ...form.maintenance, ...next } })
  const shown = serversInDiscord(form)
  const listed = servers.filter((server) => shown.includes(server.id))
  // With one server there is nothing to choose.
  const turn = (next: boolean) => change({ on: next, servers: next && listed.length === 1 ? [listed[0].id] : chosen })
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <IconCircle icon={faScrewdriverWrench} className="size-10" />
            <div>
              <CardTitle className="mb-1"><Label htmlFor="discord-maintenance" className="text-xl font-semibold">Maintenance</Label></CardTitle>
              <CardDescription>Shows servers as under maintenance instead of offline.</CardDescription>
            </div>
          </div>
          <Switch id="discord-maintenance" checked={on} onCheckedChange={turn} disabled={listed.length === 0 && !on} />
        </div>
      </CardHeader>
      <CardContent className="space-y-5">
        {listed.length === 0 ? (
          <p className="text-sm text-muted-foreground">Choose media servers under What Discord Shows first.</p>
        ) : !on ? (
          <p className="text-sm text-muted-foreground">Turn this on before you restart or update a media server. It changes nothing on the server itself.</p>
        ) : <>
          {maintenanceUnseen(form) && <p role="status" className="text-sm text-status-warning">Discord doesn’t show this yet. Turn on Live Message, or choose Online or offline for Statistics Channels.</p>}
          <fieldset>
            <legend className="mb-2 text-sm font-medium">Media servers</legend>
            {listed.map((server) => (
              <Label key={server.id} className="flex min-h-11 items-center gap-3 border-b py-2 font-normal last:border-b-0">
                <Checkbox checked={chosen.includes(server.id)} onCheckedChange={(next) => change({ servers: withChoice(chosen, server.id, next === true) })} />
                <ServiceSettingIcon serviceType={server.service_type} />
                <span className="min-w-0 wrap-anywhere">{server.server_nickname}</span>
              </Label>
            ))}
          </fieldset>
          <div className="grid gap-5 md:grid-cols-2">
            <div className="min-w-0 space-y-2">
              <Label htmlFor="discord-maintenance-reason">Reason (optional)</Label>
              <Input id="discord-maintenance-reason" value={reason} maxLength={MAINTENANCE_REASON_LIMIT} placeholder="Moving to a bigger disk." onChange={(event) => change({ reason: event.target.value })} />
              <p className="text-xs text-muted-foreground">Everyone who can read the live message sees it.</p>
            </div>
            <div className="min-w-0 space-y-2">
              <Label htmlFor="discord-maintenance-end">Expected end (optional)</Label>
              <Input id="discord-maintenance-end" type="datetime-local" value={endsAt} onChange={(event) => change({ endsAt: event.target.value })} />
              <p className="text-xs text-muted-foreground">Maintenance turns itself off then. Leave it empty to turn it off yourself.</p>
            </div>
          </div>
        </>}
      </CardContent>
    </Card>
  )
}
