import { Fragment, useId, useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faBell, faDisplay, faLock, faMobileScreen, faXmark } from '@fortawesome/free-solid-svg-icons'
import { Button } from '../ui/button'
import { Card, CardContent } from '../ui/card'
import { Checkbox } from '../ui/checkbox'
import { Label } from '../ui/label'
import { Skeleton } from '../ui/skeleton'
import { Switch } from '../ui/switch'
import { SettingHeader } from './AccountSettings'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { useNotificationSettings } from '../../hooks/useNotificationSettings'
import { describeDevice } from '../../lib/accountSessions'
import { deviceSupport, turnOffDeviceNotifications, turnOnDeviceNotifications, type DeviceSupport } from '../../lib/deviceNotifications'
import { TOPIC_GROUPS, TOPIC_TEXT, removeNotificationDevice, sendTestNotification, type NotificationDevice, type NotificationSettings as Settings, type NotificationTopic } from '../../lib/notificationSettings'

const isPhone = (userAgent: string | null) => /iPhone|iPad|Android/.test(userAgent ?? '')

/** What this device's line says while notifications can't be on. */
const DEVICE_TEXT: Record<Exclude<DeviceSupport, 'ready'>, { title: string; description: string }> = {
  insecure: { title: 'Needs an https address', description: 'Phones and browsers only allow notifications when MUM is opened through https.' },
  install: { title: 'Add MUM to your Home Screen first', description: 'On an iPhone or iPad, tap Share in the browser and choose Add to Home Screen. Then open MUM from there and come back here.' },
  unsupported: { title: 'Not available in this browser', description: 'This browser can’t show notifications.' },
  blocked: { title: 'Blocked on this device', description: 'Allow notifications for MUM in this device’s settings, then come back here. MUM can’t ask again by itself.' },
}

function DevicesCard({ settings, user, reload }: { settings: Settings; user: string; reload: () => Promise<unknown> }) {
  const { success, error: showError } = useAlerts()
  const { formatRelative } = useAccountDisplay()
  const [support, setSupport] = useState(() => deviceSupport())
  const [busy, setBusy] = useState<string | null>(null)
  const here = settings.devices.find(d => d.thisDevice)
  // Someone can take the permission back in the browser without MUM hearing of it.
  const on = support === 'ready' && here !== undefined && Notification.permission === 'granted'

  const run = async (name: string, action: () => Promise<string | null>) => {
    setBusy(name)
    try {
      const done = await action()
      if (done) success(done)
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setSupport(deviceSupport())
      await reload().catch(() => undefined)
      setBusy(null)
    }
  }
  const turnOn = () => run('on', async () =>
    await turnOnDeviceNotifications(user, settings.deviceKey) === 'on' ? 'Notifications are on for this device.' : null)
  const remove = (device: NotificationDevice) => run(`remove-${device.id}`, async () => {
    await removeNotificationDevice(device.id)
    if (device.thisDevice) await turnOffDeviceNotifications()
    return device.thisDevice ? 'Notifications are off for this device.' : `${describeDevice(device.userAgent)} no longer gets notifications.`
  })
  const test = () => run('test', async () => { await sendTestNotification(); return 'Test sent. It should arrive in a few seconds.' })

  const line = support !== 'ready' ? DEVICE_TEXT[support]
    : on ? { title: 'On for this device', description: 'Choose below what it tells you about.' }
      : { title: 'Off for this device', description: 'Your device asks for permission when you turn it on.' }
  return (
    <Card>
      <SettingHeader title="Phone and computer" info={<>
        <p>MUM can show notifications on this device, also when MUM is closed.</p>
        <p>They travel through the notification service of your browser’s maker, such as Apple or Google. MUM encrypts them, so only your device can read them.</p>
        <p>Signing a device out also turns its notifications off.</p>
      </>} />
      <CardContent className="space-y-4">
        <div className="flex flex-wrap items-center gap-3">
          <div className="min-w-0 flex-[1_1_14rem]">
            <p className="text-sm font-medium">{line.title}</p>
            <p className="text-sm text-muted-foreground">{line.description}</p>
          </div>
          {support === 'blocked' ? <Button type="button" variant="outline" className="max-md:w-full" onClick={() => setSupport(deviceSupport())}>Check again</Button> : null}
          {on ? <>
            <Button type="button" variant="outline" className="max-md:flex-1" disabled={busy !== null} onClick={() => void test()}>{busy === 'test' ? 'Sending…' : 'Send a test'}</Button>
            <Button type="button" variant="outline" className="max-md:flex-1" disabled={busy !== null} onClick={() => void remove(here)}>Turn off</Button>
          </> : support === 'ready' ? (
            <Button type="button" className="max-md:w-full" disabled={busy !== null} onClick={() => void turnOn()}>{busy === 'on' ? 'Turning on…' : 'Turn on'}</Button>
          ) : null}
        </div>
        {settings.devices.length ? (
          <ul aria-label="Your devices" className="divide-y border-t">
            {settings.devices.map(device => (
              <li key={device.id} className="flex min-h-14 items-center gap-3 py-2">
                <FontAwesomeIcon icon={isPhone(device.userAgent) ? faMobileScreen : faDisplay} className="w-5 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <p className="text-sm">{describeDevice(device.userAgent)}</p>
                  <p className="text-xs text-muted-foreground">{device.thisDevice ? 'This device' : `Last used ${formatRelative(device.lastUsedAt)}`}</p>
                </div>
                {device.thisDevice && on ? null : (
                  <Button type="button" variant="ghost" size="icon" className="text-muted-foreground" disabled={busy !== null} onClick={() => void remove(device)} aria-label={`Remove ${describeDevice(device.userAgent)}`}>
                    <FontAwesomeIcon icon={faXmark} />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        ) : null}
      </CardContent>
    </Card>
  )
}

function TopicBox({ label, checked, disabled, onChange }: { label: string; checked: boolean; disabled?: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="grid size-11 cursor-pointer place-items-center has-disabled:cursor-not-allowed">
      <Checkbox className="size-5" aria-label={label} checked={checked} disabled={disabled} onCheckedChange={value => onChange(value === true)} />
    </label>
  )
}

const columns = 'grid grid-cols-[minmax(0,1fr)_3.75rem_3.75rem] md:grid-cols-[minmax(0,1fr)_5.25rem_5.25rem]'

function TopicsCard({ settings, change }: { settings: Settings; change: (topic: NotificationTopic) => void }) {
  const noDevices = settings.devices.length === 0
  return (
    <Card>
      <SettingHeader title="What MUM tells you about" summary="Changes save right away" info={<>
        <p>In MUM is the list behind the bell. My devices are the phones and computers above that have notifications on.</p>
        <p>A topic with a lock always shows in MUM, because missing it could cost someone their access.</p>
      </>} />
      <CardContent>
        <div aria-hidden className={`${columns} justify-items-center pb-1 text-center text-xs text-muted-foreground`}>
          <span />
          <span className="flex flex-col items-center gap-1"><FontAwesomeIcon icon={faBell} />In MUM</span>
          <span className="flex flex-col items-center gap-1"><FontAwesomeIcon icon={faMobileScreen} />My devices</span>
        </div>
        {TOPIC_GROUPS.map(group => {
          const topics = settings.topics.filter(t => t.group === group.id)
          return topics.length ? (
            <section key={group.id} className="not-first-of-type:mt-6">
              <h3 className="text-sm font-semibold">{group.title}</h3>
              {group.description ? <p className="text-sm text-muted-foreground">{group.description}</p> : null}
              <ul className="mt-2 divide-y border-y">
                {topics.map(topic => {
                  const { title, description } = TOPIC_TEXT[topic.id] ?? { title: topic.id }
                  return (
                    <li key={topic.id} className={`${columns} min-h-14 items-center justify-items-center py-1`}>
                      <div className="w-full">
                        <p className="text-sm">{title}</p>
                        {description ? <p className="text-xs text-muted-foreground">{description}</p> : null}
                      </div>
                      {topic.alwaysInMum ? (
                        <span className="text-sm text-muted-foreground" title="Always on"><FontAwesomeIcon icon={faLock} /><span className="sr-only">{title}: always on in MUM</span></span>
                      ) : <TopicBox label={`${title}, in MUM`} checked={topic.inMum} onChange={inMum => change({ ...topic, inMum })} />}
                      <TopicBox label={`${title}, on my devices`} checked={topic.onDevices} disabled={noDevices} onChange={onDevices => change({ ...topic, onDevices })} />
                    </li>
                  )
                })}
              </ul>
            </section>
          ) : <Fragment key={group.id} />
        })}
      </CardContent>
    </Card>
  )
}

/** Account Settings → Notifications: this device, then each topic in MUM and on devices. */
export function NotificationSettings() {
  const { user } = useAuth()
  const { error: showError } = useAlerts()
  const { settings, error, change, reload } = useNotificationSettings()
  const hideId = useId()
  const save = (next: Parameters<typeof change>[0]) => { change(next).catch((e: Error) => showError(e.message)) }

  if (error && !settings) return (
    <div className="flex flex-wrap items-center gap-3">
      <p className="text-sm text-destructive">Couldn’t read your notification settings.</p>
      <Button type="button" variant="outline" size="sm" onClick={() => void reload()}>Try again</Button>
    </div>
  )
  if (!settings || !user) return <div className="space-y-3"><Skeleton className="h-20 w-full" /><Skeleton className="h-64 w-full" /></div>
  return (
    <div className="account-settings-panels">
      <DevicesCard settings={settings} user={user.uuid} reload={reload} />
      {settings.topics.length ? <TopicsCard settings={settings} change={topic => save({ topic })} /> : (
        <Card><CardContent><p className="text-sm text-muted-foreground">There is nothing to choose yet. Topics appear here when requests or subscriptions are used.</p></CardContent></Card>
      )}
      <Card>
        <CardContent>
          <div className="flex items-center justify-between gap-4">
            <div className="min-w-0 space-y-1">
              <Label htmlFor={hideId}>Hide details on my devices</Label>
              <p className="text-sm text-muted-foreground">Shows “New notification in MUM” instead of the title and names, for example on a lock screen.</p>
            </div>
            <Switch id={hideId} checked={settings.hideDetails} onCheckedChange={hideDetails => save({ hideDetails })} />
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
