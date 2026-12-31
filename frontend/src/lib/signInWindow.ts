export type SignInWindowService = 'plex' | 'discord';

/** The page a sign-in window ends on. It closes the window. */
export const SIGN_IN_WINDOW_PATH = '/sign-in-window';

const CHANNEL = 'mum-sign-in';
// A closed window may be one that just finished: its answer needs a moment. A
// page can also make its window look closed while it is still open.
const GRACE = 10_000;

export type SignInWindow = {
  /** The browser opened a window. */
  opened: boolean;
  go: (address: string) => void;
  close: () => void;
  /** It has been closed for so long that no answer is coming any more. */
  abandoned: () => boolean;
};

/** Opens a window for signing in elsewhere. Call it during the click, so the browser doesn't block it. */
export function openSignInWindow(service: SignInWindowService): SignInWindow {
  const popup = window.open('', `mum-${service}-sign-in`, 'width=600,height=750');
  let closedAt: number | null = null;
  const isOpen = () => popup !== null && !popup.closed;
  return {
    opened: popup !== null,
    go(address) {
      if (isOpen()) {
        popup!.opener = null;
        popup!.location.href = address;
      } else {
        window.open(address, '_blank', 'noopener');
      }
    },
    close() {
      if (isOpen()) popup!.close();
    },
    abandoned() {
      if (popup === null || isOpen()) { closedAt = null; return false; }
      closedAt ??= Date.now();
      return Date.now() - closedAt >= GRACE;
    },
  };
}

/** Plex's sign-in address, with the page that closes the window as where Plex sends people afterwards. */
export function plexWindowAddress(address: string): string {
  const url = new URL(address);
  const choices = new URLSearchParams(url.hash.replace(/^#\??/, ''));
  choices.set('forwardUrl', `${window.location.origin}${SIGN_IN_WINDOW_PATH}?service=plex`);
  url.hash = `?${choices.toString()}`;
  return url.href;
}

/** Tells the page that opened the window that it is done. */
export function announceSignIn(service: SignInWindowService) {
  if (typeof BroadcastChannel === 'undefined') return;
  const channel = new BroadcastChannel(CHANNEL);
  channel.postMessage(service);
  channel.close();
}

/** Calls back when a sign-in window of this service is done, or when they come back to this page. Returns how to stop. */
export function onSignInReturn(service: SignInWindowService, back: () => void): () => void {
  const visible = () => { if (document.visibilityState === 'visible') back(); };
  document.addEventListener('visibilitychange', visible);
  const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel(CHANNEL);
  if (channel) channel.onmessage = (event) => { if (event.data === service) back(); };
  return () => {
    document.removeEventListener('visibilitychange', visible);
    channel?.close();
  };
}
