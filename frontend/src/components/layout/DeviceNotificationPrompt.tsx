import { useEffect, useState } from 'react'
import { useLocation } from '@tanstack/react-router'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faArrowUpFromBracket, faBell, faDisplay, faMobileScreen, faSquarePlus } from '@fortawesome/free-solid-svg-icons'
import { Button } from '../ui/button'
import { ResponsiveDialog } from '../ui/responsive-dialog'
import { useAlerts } from '../../contexts/AlertContext'
import { useAuth } from '../../contexts/AuthContext'
import { useNotificationSettings } from '../../hooks/useNotificationSettings'
import { deviceSupport, keepDeviceNotifications, setAsked, turnOnDeviceNotifications, wasAsked } from '../../lib/deviceNotifications'
import { useMediaQuery } from '../../store/mediaQueryStore'

const INSTALL_STEPS = [
  { icon: faArrowUpFromBracket, text: <>Tap <b>Share</b> in the browser</> },
  { icon: faSquarePlus, text: <>Choose <b>Add to Home Screen</b></> },
  { icon: faDisplay, text: <>Open <b>MUM</b> from the Home Screen and sign in. It then asks about notifications.</> },
]

/**
 * Asks once on a phone or tablet, after signing in, whether to turn on
 * notifications. Turn on opens the phone's own popup, which only shows after a
 * tap. On an iPhone outside the Home Screen it says how to add MUM there.
 */
export function DeviceNotificationPrompt() {
  const { user } = useAuth()
  const { pathname } = useLocation()
  const { success, error: showError } = useAlerts()
  const touch = useMediaQuery('(pointer: coarse)')
  const uuid = user?.uuid
  const [closed, setClosed] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    // A device that can't be renewed now is renewed the next time MUM opens.
    if (uuid) keepDeviceNotifications(uuid).catch(() => undefined)
  }, [uuid])

  const support = deviceSupport()
  const ask = touch && uuid !== undefined && closed !== uuid && pathname !== '/account' && !wasAsked(uuid) && (support === 'install' || support === 'ready')
  const { settings } = useNotificationSettings(ask)
  if (!ask || !settings?.topics.length || settings.devices.some(d => d.thisDevice)) return null

  const close = () => { setAsked(uuid); setClosed(uuid) }
  const turnOn = async () => {
    setBusy(true)
    try {
      const result = await turnOnDeviceNotifications(uuid, settings.deviceKey)
      if (result === 'on') success('Notifications are on for this device.')
    } catch (e) {
      showError((e as Error).message)
    } finally {
      setBusy(false)
      close()
    }
  }
  const later = <Button key="later" type="button" variant="outline" disabled={busy} onClick={close}>Not now</Button>
  const footer = 'flex-row *:flex-1'

  if (support === 'install') return (
    <ResponsiveDialog open onOpenChange={close} icon={faMobileScreen} title="Add MUM to your Home Screen" description="On an iPhone or iPad, only apps on the Home Screen can send notifications."
      footer={later} footerClassName={footer}>
      <ol className="divide-y">
        {INSTALL_STEPS.map(({ icon, text }, i) => (
          <li key={i} className="flex items-center gap-3 py-3 text-sm">
            <span aria-hidden className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted"><FontAwesomeIcon icon={icon} /></span>
            <span>{text}</span>
          </li>
        ))}
      </ol>
    </ResponsiveDialog>
  )
  const requests = settings.topics.some(t => t.id === 'request_available')
  return (
    <ResponsiveDialog open onOpenChange={close} icon={faBell} title={requests ? 'Know when it’s ready to watch' : 'Get notifications on this device'}
      footer={[later, <Button key="on" type="button" disabled={busy} onClick={() => void turnOn()}>{busy ? 'Turning on…' : 'Turn on'}</Button>]} footerClassName={footer}>
      <p className="text-sm text-muted-foreground">
        {requests ? 'MUM can tell you on this device when your request is available, or someone answers your issue.' : 'MUM can tell you on this device when something needs you.'} You choose what in Account Settings.
      </p>
    </ResponsiveDialog>
  )
}
