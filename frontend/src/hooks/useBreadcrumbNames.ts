import { useEffect, useSyncExternalStore } from 'react';

/** The names a page gives the path at the top, for addresses that only hold an ID. */
export type BreadcrumbNames = { user?: string; library?: string; media?: string; episode?: string; role?: string; server?: string; plan?: string; title?: string };

const none: BreadcrumbNames = {};
let current = none;
const listeners = new Set<() => void>();

const show = (names: BreadcrumbNames) => {
  current = names;
  for (const listener of listeners) listener();
};
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

/** The open page's names, for the layout. */
export const useCurrentBreadcrumbNames = () => useSyncExternalStore(subscribe, () => current, () => none);

/** Names the open page's crumbs. They are forgotten when the page closes. */
export const useBreadcrumbNames = ({ user, library, media, episode, role, server, plan, title }: BreadcrumbNames) => {
  useEffect(() => {
    const names = { user, library, media, episode, role, server, plan, title };
    show(names);
    return () => { if (current === names) show(none); };
  }, [user, library, media, episode, role, server, plan, title]);
};
