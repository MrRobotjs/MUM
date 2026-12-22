/**
 * The address of a server's own web app, for Open server. The public address
 * comes first: MUM's own address may only work from where MUM runs. Plex
 * serves its web app under /web. Anything but an http(s) link gives null.
 */
export function serverWebAddress(serviceType: string, server: { url: string; public_url?: string | null }): string | null {
  const base = server.public_url?.trim() || server.url.trim();
  try {
    const parsed = new URL(base);
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null;
  } catch {
    return null;
  }
  return serviceType === 'plex' ? `${base.replace(/\/+$/, '')}/web` : base;
}
