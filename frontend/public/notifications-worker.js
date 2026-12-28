// Shows the notifications MUM sends to this phone or computer and opens their
// page. It keeps nothing and handles no other requests.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));

self.addEventListener('push', event => {
  let message = {};
  try { message = event.data?.json() ?? {}; } catch { /* Shown without its text. */ }
  // Browsers want something shown for every message.
  event.waitUntil(self.registration.showNotification(message.title || 'MUM', {
    body: message.body || 'New notification in MUM',
    tag: message.tag,
    icon: '/icons/mum-192.png',
    data: { url: message.url },
  }));
});

self.addEventListener('notificationclick', event => {
  event.notification.close();
  let url = new URL('/', self.location.origin);
  try {
    const wanted = new URL(event.notification.data?.url ?? '/', self.location.origin);
    if (wanted.origin === url.origin) url = wanted;
  } catch { /* Opens MUM itself. */ }
  event.waitUntil(self.clients.matchAll({ type: 'window' }).then(windows => {
    const open = windows.find(client => client.url === url.href);
    return open ? open.focus() : self.clients.openWindow(url.href);
  }));
});
