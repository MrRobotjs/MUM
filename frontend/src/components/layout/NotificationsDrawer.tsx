import { useEffect, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faBoxArchive, faBell, faCheck, faCircleInfo, faClock, faComment, faCreditCard, faExclamation, faFilm, faMusic, faServer, faShieldHalved, faThumbsUp, faTriangleExclamation, faUserClock, faUserPlus, faUserShield, faXmark } from '@fortawesome/free-solid-svg-icons';
import { PosterMark } from '../discover/StatusBadges';
import { Poster } from '../library/LibraryOverview';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { useNotifications, type Notification } from '../../hooks/useNotifications';
import { displayCalendarDayDifference, formatRecentTimestamp } from '../../lib/accountDisplay';
import { OWN_CREDENTIALS_LINK, OWN_SUBSCRIPTION_LINK } from '../../lib/notifications';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { IconCircle } from '@/components/ui/icon-circle';
import { SideDrawer } from '@/components/ui/side-drawer';
import { cn } from '@/lib/utils';

type NoticeTone = 'blue' | 'amber' | 'red' | 'green';
const CIRCLE_TONES = { blue: 'default', amber: 'warning', red: 'destructive', green: 'success' } as const;

/** What a notice looks like: blue is news, amber needs attention, red went wrong, green is done. */
const noticeLook = ({ notification_type: type, media_type, issue_status }: Notification): { icon: IconDefinition; tone: NoticeTone } => {
  switch (type) {
    case 'REQUEST_PENDING': return { icon: media_type === 'album' ? faMusic : faFilm, tone: 'blue' };
    case 'REQUEST_APPROVED': return { icon: faThumbsUp, tone: 'blue' };
    case 'REQUEST_AVAILABLE': return { icon: faCheck, tone: 'green' };
    case 'REQUEST_DECLINED': return { icon: faXmark, tone: 'red' };
    case 'REQUEST_FAILED': return { icon: faExclamation, tone: 'red' };
    case 'ISSUE_OPENED': return { icon: faTriangleExclamation, tone: 'amber' };
    case 'ISSUE_REPLY': return { icon: faComment, tone: 'blue' };
    case 'ISSUE_UPDATED': return issue_status === 'fixed' ? { icon: faCheck, tone: 'green' } : { icon: faComment, tone: 'blue' };
    case 'SUBSCRIPTION_STARTED': return { icon: faCreditCard, tone: 'blue' };
    case 'SUBSCRIPTION_ENDING':
    case 'SUBSCRIPTION_DUE': return { icon: faCreditCard, tone: 'amber' };
    case 'SUBSCRIPTION_ENDED': return { icon: faCreditCard, tone: 'red' };
    case 'SUBSCRIPTION_ENDINGS_HELD':
    case 'SUBSCRIPTION_PAYMENT_PROBLEM': return { icon: faTriangleExclamation, tone: 'amber' };
    case 'ACCOUNT_EXPIRED': return { icon: faUserClock, tone: 'blue' };
    case 'SERVICE_EXPIRED': return { icon: faClock, tone: 'blue' };
    case 'ADMIN_ACCESS_STARTED': return { icon: faUserShield, tone: 'blue' };
    case 'SERVER_DOWN': return { icon: faServer, tone: 'red' };
    case 'SERVER_UP': return { icon: faServer, tone: 'green' };
    case 'INVITATION_USED': return { icon: faUserPlus, tone: 'blue' };
    case 'AUTHENTICATOR_ON': return { icon: faShieldHalved, tone: 'green' };
    case 'BACKUP_FAILED': return { icon: faBoxArchive, tone: 'red' };
    case 'WRONG_SIGN_IN_CODES': return { icon: faShieldHalved, tone: 'red' };
    case 'AUTHENTICATOR_OFF':
    case 'AUTHENTICATOR_REMOVED':
    case 'RECOVERY_CODE_USED': return { icon: faShieldHalved, tone: 'amber' };
    case 'RECOVERY_CODES_MADE': return { icon: faShieldHalved, tone: 'blue' };
    default: return { icon: faCircleInfo, tone: 'blue' };
  }
};

const NotificationRow = ({ notification, time, disabled, onOpen, onRemove }: {
  notification: Notification;
  time: string;
  disabled: boolean;
  onOpen: () => void;
  onRemove: () => void;
}) => {
  const { icon, tone } = noticeLook(notification);
  const unread = !notification.read;
  return (
    <li className="group/notice relative rounded-xl hover:bg-muted/50 focus-within:bg-muted/50">
      <button type="button" disabled={disabled} onClick={onOpen}
        className="grid w-full cursor-pointer grid-cols-[2.75rem_minmax(0,1fr)_auto] grid-rows-[auto_1fr] items-start gap-x-3 gap-y-0.5 rounded-xl p-2.5 text-left outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50">
        <span className="row-span-2 justify-self-center">
          {notification.poster_url ? (
            <span className="relative block">
              <Poster url={notification.poster_url} title="" className={cn('w-11', notification.media_type === 'album' ? 'aspect-square' : 'aspect-2/3')} />
              <PosterMark tone={tone} icon={icon} />
            </span>
          ) : <IconCircle icon={icon} tone={CIRCLE_TONES[tone]} />}
        </span>
        <span className={cn('text-[0.9375rem] leading-snug', unread ? 'font-semibold' : 'text-muted-foreground')}>
          {unread ? <span className="sr-only">Unread: </span> : null}{notification.title}
        </span>
        <span className="flex items-center gap-2 pt-0.5 text-xs whitespace-nowrap text-muted-foreground">
          {time}{unread ? <span aria-hidden className="size-2 rounded-full bg-primary" /> : null}
        </span>
        <span className="col-span-2 col-start-2 pr-7 text-sm leading-snug wrap-anywhere text-muted-foreground">{notification.message}</span>
      </button>
      <Button type="button" variant="ghost" size="icon" disabled={disabled} onClick={onRemove} aria-label={`Remove ${notification.title}`}
        className="absolute right-0.5 bottom-0.5 text-muted-foreground opacity-0 group-hover/notice:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100">
        <FontAwesomeIcon icon={faXmark} />
      </Button>
    </li>
  );
};

/** How many are drawn at first, and how many more each time. */
const PAGE = 50;

/** The bell in the header and the drawer it opens, with the notifications of the last 30 days. */
export const NotificationsDrawer = () => {
  const navigate = useNavigate();
  const { current } = useAccountDisplay();
  const { notifications, unreadCount, loading, pending, error, refresh, markAsRead, markAllAsRead, dismiss, dismissAll, restore } = useNotifications();
  const [open, setOpen] = useState(false);
  const [shown, setShown] = useState(PAGE);
  const [removed, setRemoved] = useState<{ ids: number[]; text: string } | null>(null);

  useEffect(() => {
    if (!removed) return;
    const timer = setTimeout(() => setRemoved(null), 8000);
    return () => clearTimeout(timer);
  }, [removed]);

  const change = (next: boolean) => {
    setOpen(next);
    if (next) setShown(PAGE);
    else setRemoved(null);
  };

  // Reading a notice marks it read; one with a link also opens its page.
  const openNotification = (notification: Notification) => {
    if (!notification.read) void markAsRead(notification.id);
    if (!notification.link) return;
    change(false);
    if (notification.link === OWN_SUBSCRIPTION_LINK) navigate({ to: '/account', search: { tab: 'subscription' } });
    else if (notification.link === OWN_CREDENTIALS_LINK) navigate({ to: '/account', search: { tab: 'credentials' } });
    else navigate({ to: notification.link });
  };

  const remove = async (removal: Promise<number[] | null>, text: string) => {
    const ids = await removal;
    if (ids?.length) setRemoved({ ids, text });
  };

  const undo = () => {
    if (!removed) return;
    void restore(removed.ids);
    setRemoved(null);
  };

  const now = new Date().toISOString();
  const isToday = (n: Notification) => (displayCalendarDayDifference(n.timestamp, now, current?.display) ?? -1) >= 0;
  const visible = notifications.slice(0, shown);
  const groups = [
    { name: 'Today', items: visible.filter(isToday) },
    { name: 'Earlier', items: visible.filter((n) => !isToday(n)) },
  ].filter((group) => group.items.length);
  const ready = !error && !loading;
  const unread = unreadCount === 1 ? '1 unread' : `${unreadCount} unread`;

  return (
    <>
      <Button type="button" variant="ghost" size="icon" className="relative" onClick={() => change(true)}
        aria-haspopup="dialog" aria-label={unreadCount ? `Notifications, ${unread}` : 'Notifications'}>
        <FontAwesomeIcon icon={faBell} className="h-5 w-5" />
        {unreadCount > 0 ? (
          <Badge variant="destructive" className="absolute -top-1 -right-1 flex h-5 min-w-5 items-center justify-center rounded-full px-1 text-xs">
            {unreadCount > 99 ? '99+' : unreadCount}
          </Badge>
        ) : null}
      </Button>
      <SideDrawer open={open} onOpenChange={change} icon={faBell} title="Notifications" count={unreadCount} countLabel={unread}
        headerAction={ready && notifications.length ? (
          <Button type="button" variant="link" className="px-1" disabled={pending} onClick={() => void remove(dismissAll(), 'Notifications cleared.')}>Clear all</Button>
        ) : null}
        footer={removed ? <>
          <span role="status">{removed.text}</span>
          <Button type="button" variant="link" className="px-0" disabled={pending} onClick={undo}>Undo</Button>
        </> : <>
          <span>Kept for 30 days</span>
          <Button type="button" variant="link" className="px-0" onClick={() => { change(false); navigate({ to: '/account', search: { tab: 'notifications' } }); }}>Notification settings</Button>
        </>}>
        {!ready ? (
          <div className="space-y-3 py-10 text-center text-sm text-muted-foreground">
            <p>{loading ? 'Loading notifications…' : 'Couldn’t load your notifications.'}</p>
            {loading ? null : <Button type="button" variant="outline" onClick={() => void refresh().catch(() => {})}>Refresh</Button>}
          </div>
        ) : !notifications.length ? (
          <Empty className="h-full">
            <EmptyHeader>
              <EmptyMedia variant="icon"><FontAwesomeIcon icon={faBell} /></EmptyMedia>
              <EmptyTitle>No notifications</EmptyTitle>
              <EmptyDescription>News about requests, issues and plans shows up here.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="-mx-2 -mt-2 space-y-2">
            {groups.map((group, index) => (
              <section key={group.name}>
                <div className="flex min-h-10 items-center justify-between px-2.5">
                  <h3 className="text-sm font-semibold text-muted-foreground">{group.name}</h3>
                  {index === 0 && unreadCount ? <Button type="button" variant="link" className="px-0" disabled={pending} onClick={() => void markAllAsRead()}>Mark all read</Button> : null}
                </div>
                <ul className="space-y-1">
                  {group.items.map((n) => (
                    <NotificationRow key={n.id} notification={n} time={formatRecentTimestamp(n.timestamp, now, current?.display)} disabled={pending}
                      onOpen={() => openNotification(n)} onRemove={() => void remove(dismiss(n.id), 'Notification removed.')} />
                  ))}
                </ul>
              </section>
            ))}
            {notifications.length > shown ? <div className="px-2.5 pt-2"><Button type="button" variant="outline" className="w-full" onClick={() => setShown(shown + PAGE)}>Show older</Button></div> : null}
          </div>
        )}
      </SideDrawer>
    </>
  );
};
