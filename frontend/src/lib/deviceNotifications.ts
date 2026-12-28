import { ApiError } from '../util/apiClient'
import { fetchNotificationSettings, saveNotificationDevice, type DeviceSubscription } from './notificationSettings'

// Turning notifications on for this phone or computer. The browser asks for
// permission only right after a tap, so MUM never asks by itself.

const WORKER = '/notifications-worker.js'
const SUBSCRIBE_LIMIT_MS = 30_000
// Who turned notifications on in this browser, and who was already asked.
const OWNER_KEY = 'mum:device-notifications'
const ASKED_KEY = 'mum:device-notifications-asked'

/**
 * Whether this browser can show notifications:
 * - insecure: MUM isn't open through https
 * - install: an iPhone or iPad needs MUM on the Home Screen first
 * - unsupported: the browser has no notifications
 * - blocked: they were refused; only the device's settings can undo that
 * - ready: they can be turned on, or are
 */
export type DeviceSupport = 'insecure' | 'install' | 'unsupported' | 'blocked' | 'ready'

export function isAppleMobile(nav: Pick<Navigator, 'userAgent' | 'maxTouchPoints'>): boolean {
  // An iPad says it is a Mac, but no Mac has a touch screen.
  return /iPhone|iPad|iPod/.test(nav.userAgent) || /Macintosh/.test(nav.userAgent) && nav.maxTouchPoints > 1
}

export function deviceSupport(win: Window & typeof globalThis = window): DeviceSupport {
  if (!win.isSecureContext) return 'insecure'
  if (isAppleMobile(win.navigator) && !win.matchMedia('(display-mode: standalone)').matches) return 'install'
  if (!('serviceWorker' in win.navigator) || !('PushManager' in win) || !('Notification' in win)) return 'unsupported'
  return win.Notification.permission === 'denied' ? 'blocked' : 'ready'
}

const remembered = (key: string): string | null => { try { return localStorage.getItem(key) } catch { return null } }
const remember = (key: string, value: string | null) => {
  try { if (value === null) localStorage.removeItem(key); else localStorage.setItem(key, value) } catch { /* Asked again next time. */ }
}

export const wasAsked = (user: string) => remembered(ASKED_KEY) === user
export const setAsked = (user: string) => remember(ASKED_KEY, user)

const base64url = (key: ArrayBuffer | null) => btoa(String.fromCharCode(...new Uint8Array(key ?? new ArrayBuffer(0)))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')

const describe = (subscription: PushSubscription): DeviceSubscription =>
  ({ endpoint: subscription.endpoint, p256dh: base64url(subscription.getKey('p256dh')), auth: base64url(subscription.getKey('auth')) })

/** This browser's subscription for this MUM, made anew when asked or when it belongs to another key. */
async function subscribe(deviceKey: string, anew: boolean): Promise<PushSubscription> {
  await navigator.serviceWorker.register(WORKER)
  const { pushManager } = await navigator.serviceWorker.ready
  const current = await pushManager.getSubscription()
  if (current) {
    const key = current.options.applicationServerKey
    if (!anew && key && base64url(key) === deviceKey) return current
    await current.unsubscribe()
  }
  // Browsers wait forever when their notification service can't be reached.
  let timer: ReturnType<typeof setTimeout> | undefined
  const tooLong = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(Error('Your browser couldn’t reach its notification service. Check the connection, then try again.')), SUBSCRIBE_LIMIT_MS)
  })
  try {
    return await Promise.race([pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: deviceKey }), tooLong])
  } finally {
    clearTimeout(timer)
  }
}

async function unsubscribe() {
  remember(OWNER_KEY, null)
  const registration = await navigator.serviceWorker.getRegistration()
  await (await registration?.pushManager.getSubscription())?.unsubscribe()
}

/**
 * Asks for permission and turns notifications on here. Call it straight from
 * a tap: the phone's own popup only opens then.
 */
export async function turnOnDeviceNotifications(user: string, deviceKey: string): Promise<'on' | 'blocked' | 'dismissed'> {
  const permission = await Notification.requestPermission()
  if (permission !== 'granted') return permission === 'denied' ? 'blocked' : 'dismissed'
  // A browser can hold on to a subscription that no longer works.
  await saveNotificationDevice(describe(await subscribe(deviceKey, true)), false)
  remember(OWNER_KEY, user)
  return 'on'
}

/** Ends this browser's subscription after MUM forgot the device. */
export const turnOffDeviceNotifications = unsubscribe

/**
 * Runs when MUM opens. Tells MUM this device is still used, so notifications
 * survive a new sign-in, and turns them off when someone else signed in here
 * or the device was removed from the list.
 */
export async function keepDeviceNotifications(user: string): Promise<void> {
  const owner = remembered(OWNER_KEY)
  if (!owner || deviceSupport() !== 'ready' || Notification.permission !== 'granted') return
  if (owner !== user) return unsubscribe()
  const { deviceKey } = await fetchNotificationSettings()
  try {
    await saveNotificationDevice(describe(await subscribe(deviceKey, false)), true)
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    if (error.status === 409) await unsubscribe()
    // The address stopped working, so the browser gets a new one.
    else if (error.status === 410) await saveNotificationDevice(describe(await subscribe(deviceKey, true)), false)
    else throw error
  }
}
