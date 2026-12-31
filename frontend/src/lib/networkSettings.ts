import { fullAddress } from './publicAddress';

// The Network settings page. The address and port, trusted proxies and secure
// cookies are read when MUM starts, so a change to them waits for a restart.

export type RestartSetting = 'listen' | 'trusted_proxies' | 'secure_cookies';

export type NetworkSettings = {
  public_address: string;
  listen: string;
  /** The address MUM uses now; it differs from listen while a change waits for a restart. */
  running_listen: string;
  trusted_proxies: string[];
  secure_cookies: boolean;
  open_browser: boolean;
  frame_sites: string[];
  /** This visit reached MUM over https://, as MUM sees it. */
  https_detected: boolean;
  /** The address this visit came from: a reverse proxy's own when there is one. */
  connected_from: string;
  /** Whether MUM trusts that address as a proxy. */
  proxy_trust: 'yes' | 'after_restart' | 'no';
  /** MUM runs from its Docker image. */
  docker: boolean;
  /** What sets a value where MUM is started, such as MUM_LISTEN; null when it can be changed here. */
  fixed_by: Record<RestartSetting, string | null>;
  /** Changed settings MUM doesn't use until it restarts. */
  restart_needed: RestartSetting[];
};

/** Who can reach MUM: this computer, every device on its networks, or those that reach one address of it. */
export type Reach = 'computer' | 'network' | 'address';

export type NetworkForm = {
  publicAddress: string; reach: Reach; port: string; openBrowser: boolean;
  trustedProxies: string; secureCookies: boolean; allowFrames: boolean; frameSites: string;
};

export function splitListen(listen: string): { host: string; port: string } {
  const at = listen.lastIndexOf(':');
  return { host: listen.slice(0, at), port: listen.slice(at + 1) };
}

export function reachOf(listen: string): Reach {
  const { host } = splitListen(listen);
  if (['', '0.0.0.0', '[::]'].includes(host)) return 'network';
  return host === 'localhost' || host === '[::1]' || host.startsWith('127.') ? 'computer' : 'address';
}

/** The address to save. A choice that wasn't changed keeps the exact address it came from. */
export function listenFrom(form: NetworkForm, saved: string): string {
  const host = form.reach === reachOf(saved) ? splitListen(saved).host : form.reach === 'network' ? '0.0.0.0' : '127.0.0.1';
  return `${host}:${form.port.trim()}`;
}

const list = (text: string) => text.split(/[\s,]+/).filter(Boolean);

export const listsProxy = (proxies: string, address: string) => list(proxies).includes(address);
/** The trusted proxies with one more, unless it's already there. */
export const withProxy = (proxies: string, address: string) => [...list(proxies).filter(proxy => proxy !== address), address].join(', ');

export const networkForm = (saved: NetworkSettings): NetworkForm => ({
  publicAddress: saved.public_address, reach: reachOf(saved.listen), port: splitListen(saved.listen).port, openBrowser: saved.open_browser,
  trustedProxies: saved.trusted_proxies.join(', '), secureCookies: saved.secure_cookies, allowFrames: saved.frame_sites.length > 0, frameSites: saved.frame_sites.join(', '),
});

/** What is wrong with the form, by field. Empty when it can be saved. */
export function networkProblems(form: NetworkForm): Partial<Record<'port' | 'frameSites', string>> {
  const port = Number(form.port);
  return {
    ...(/^\d+$/.test(form.port.trim()) && port >= 1 && port <= 65535 ? {} : { port: 'Use a number from 1 to 65535.' }),
    ...(form.allowFrames && list(form.frameSites).length === 0 ? { frameSites: 'Add at least one website, or turn this off.' } : {}),
  };
}

export const networkPayload = (form: NetworkForm, saved: NetworkSettings) => ({
  public_address: form.publicAddress.trim(),
  listen: listenFrom(form, saved.listen),
  trusted_proxies: list(form.trustedProxies),
  secure_cookies: form.secureCookies,
  open_browser: form.openBrowser,
  frame_sites: form.allowFrames ? list(form.frameSites).map(fullAddress) : [],
});

/** Whether this visit and its sign-in cookies are secure, and what to do when they should be but aren't. `add` is the proxy to trust. */
export function cookieStatus(settings: NetworkSettings, pageHttps: boolean): { ok: boolean; text: string; add?: string } {
  const forced = settings.secure_cookies !== settings.restart_needed.includes('secure_cookies');
  if (settings.https_detected) return { ok: true, text: 'This visit is secure, and so are its sign-in cookies.' };
  if (forced) return { ok: true, text: 'Sign-in cookies are always marked secure.' };
  if (!pageHttps) return { ok: true, text: 'This visit uses plain http:// (fine on your own network), so sign-in cookies can’t be marked secure. Visits over https:// mark them secure automatically.' };
  const seen = 'You opened MUM with https://, but MUM sees this visit as plain http://, so sign-in cookies aren’t marked secure.';
  if (settings.proxy_trust === 'after_restart') return { ok: false, text: `${seen} Restart MUM to start trusting your reverse proxy.` };
  if (settings.proxy_trust === 'yes') return { ok: false, text: `${seen} MUM trusts your reverse proxy, but the proxy doesn’t say that the visit is secure. Set it to send the X-Forwarded-Proto header.` };
  return settings.connected_from
    ? { ok: false, text: `${seen} If you use a reverse proxy, add ${settings.connected_from} to Trusted Proxies.`, add: settings.connected_from }
    : { ok: false, text: `${seen} If you use a reverse proxy, add its address to Trusted Proxies.` };
}

/** The names, as on the page, of what waits for a restart. The address is two settings there. */
export function waitingForRestart(settings: NetworkSettings): string[] {
  const now = splitListen(settings.running_listen), next = splitListen(settings.listen);
  const names: Record<RestartSetting, string[]> = {
    listen: [...(now.host !== next.host ? ['Who can reach MUM'] : []), ...(now.port !== next.port ? ['Port'] : [])],
    trusted_proxies: ['Trusted Proxies'], secure_cookies: ['Secure Cookies'],
  };
  return settings.restart_needed.flatMap(setting => names[setting]);
}
