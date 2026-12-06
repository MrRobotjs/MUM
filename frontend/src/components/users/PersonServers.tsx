import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faFolder, faLayerGroup } from '@fortawesome/free-solid-svg-icons';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Button } from '../ui/button';
import { Badge, ServiceBadge, badgeTintClasses, badgeTintVariables } from '../common/Badge';
import { ServiceIcon } from '@/components/services/ServiceIcon';
import { getServicePalette } from '@/config/mediaServiceMetadata';
import { useServers } from '@/hooks/useServers';
import { useAccountDisplay } from '@/hooks/useAccountDisplay';
import { serverColorStyle } from '@/lib/serverColor';
import { buildUserProfilePath } from '../../router/appLinks';
import { cn } from '@/lib/utils';
import type { PersonServer } from '@/lib/personServers';
import { useUsersPaginated } from '@/hooks/useUsersPaginated';
import { useIsMobile } from '@/hooks/use-mobile';
import { UserCard } from './UserCard';
import { UserCardSkeleton } from './UserCardsGrid';

// A person's server accounts as their card, table row and phone panel show
// them. Clicks stay inside: a card or row behind them never opens or selects.
const stop = (event: React.SyntheticEvent) => event.stopPropagation();

type ColoredServer = { service_type: string; server_id?: number | null };

/** The colour a server is shown in: its own colour, else its service's. */
const useServerColor = () => {
  const { servers } = useServers();
  return (server: ColoredServer) => serverColorStyle(server.service_type, servers.find((item) => item.id === server.server_id)?.color);
};

/** A server shown as a badge in its colour, with its service's icon. */
export const ServerBadge = ({ server, label }: { server: ColoredServer; label: string }) => {
  const colorFor = useServerColor();
  return (
    <span style={colorFor(server)} className="inline-flex">
      <Badge color={getServicePalette(server.service_type).avatar} icon={<ServiceIcon serviceType={server.service_type} />} maxLabelWidth="120px" hover={false}>
        {label}
      </Badge>
    </span>
  );
};

/**
 * A server as a switch: tinted like its badges while on, greyed and struck
 * through while off. Used to pick which servers a change reaches.
 */
export const ServerChip = ({ server, label, count, on, onToggle }: { server: ColoredServer; label: string; count: number; on: boolean; onToggle: () => void }) => {
  const colorFor = useServerColor();
  return (
    <span style={colorFor(server)} className="inline-flex">
      <button
        type="button"
        aria-pressed={on}
        onClick={onToggle}
        style={on ? { ...badgeTintVariables(getServicePalette(server.service_type).avatar), backgroundColor: 'var(--badge-bg)', borderColor: 'var(--badge-border)', color: 'var(--badge-text)' } : undefined}
        className={cn('inline-flex min-h-11 items-center gap-2 rounded-full border px-4 text-sm font-semibold transition-colors', badgeTintClasses, !on && 'border-border text-muted-foreground line-through')}
      >
        <ServiceIcon serviceType={server.service_type} className="size-3.5" />
        <span>{label}</span>
        <span className="font-medium opacity-75">· {count}</span>
      </button>
    </span>
  );
};

/** One server account's details: their name there, dates and badges. */
export const PersonServerDetails = ({ server }: { server: PersonServer }) => {
  const { formatTimestamp } = useAccountDisplay();
  const navigate = useNavigate();
  const row = (label: string, value: string) => (
    <div className="flex items-center gap-1.5 text-xs">
      <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">{label}:</span>
      <span className="truncate">{value}</span>
    </div>
  );
  return (
    <div className="flex flex-col gap-2" onClick={stop}>
      <div className="flex items-center gap-2 text-sm font-semibold">
        <ServerBadge server={server} label={server.server_nickname} />
      </div>
      {row('Username', server.username || '—')}
      {row('Joined', server.service_join_date ? formatTimestamp(server.service_join_date, 'date') : '—')}
      {row('Seen', server.last_streamed_at ? formatTimestamp(server.last_streamed_at, 'date') : 'Never')}
      {server.access_expires_at && row('Expires', formatTimestamp(server.access_expires_at, 'date'))}
      {server.badges.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {server.badges.map((badge) => <ServiceBadge key={badge.badge} badge={badge} />)}
        </div>
      )}
      <Button variant="link" size="sm" className="h-auto justify-start p-0" onClick={() => navigate({ to: buildUserProfilePath({ uuid: server.uuid }) })}>
        Open server account
      </Button>
    </div>
  );
};

/** One chip per server; each opens that server's details. */
export const PersonServerChips = ({ servers, more = 0 }: { servers: readonly PersonServer[]; more?: number }) => (
  <div className="flex flex-wrap items-center gap-1.5">
    {servers.map((server) => (
      <Popover key={server.uuid}>
        <PopoverTrigger asChild>
          <button type="button" className="inline-flex rounded-md" onClick={stop} title={`${server.username || 'Account'} on ${server.server_nickname}`}>
            <ServerBadge server={server} label={server.server_nickname} />
          </button>
        </PopoverTrigger>
        <PopoverContent align="start" className="w-64 p-3" onClick={stop}>
          <PersonServerDetails server={server} />
        </PopoverContent>
      </Popover>
    ))}
    {more > 0 && <Badge color="bg-muted" hover={false}>+{more} more</Badge>}
  </div>
);

/** Overlapping service circles, for narrow places; opens the servers panel. */
export const ServerStack = ({ servers, label, onOpen }: { servers: readonly PersonServer[]; label: string; onOpen: () => void }) => {
  const colorFor = useServerColor();
  const shown = servers.slice(0, 4);
  return (
    <button
      type="button"
      onClick={(event) => { stop(event); onOpen(); }}
      aria-label={label}
      className="inline-flex min-h-11 items-center gap-2 rounded-full border border-border bg-muted/40 py-1 pr-3 pl-1 text-xs font-semibold"
    >
      <span className="flex">
        {shown.map((server, index) => (
          // Tinted like a badge; the surface behind keeps overlapping circles
          // apart, since the dark-theme tint lets what is under it show.
          <span key={server.uuid} style={colorFor(server)} className={cn('flex size-7 rounded-full border-2 border-surface bg-surface', index > 0 && '-ml-2')}>
            <span
              style={{ ...badgeTintVariables(getServicePalette(server.service_type).avatar), backgroundColor: 'var(--badge-bg)', borderColor: 'var(--badge-border)', color: 'var(--badge-text)' }}
              className={cn('flex size-full items-center justify-center rounded-full border text-[11px]', badgeTintClasses)}
            >
              {/* Sized here: some service icons (Plex) carry their own large size. */}
              <ServiceIcon serviceType={server.service_type} className="size-3" />
            </span>
          </span>
        ))}
        {servers.length > shown.length && (
          <span className="-ml-2 flex size-7 items-center justify-center rounded-full border-2 border-surface bg-muted text-[10px]">+{servers.length - shown.length}</span>
        )}
      </span>
      {servers.length === 1 ? servers[0].server_nickname : `${servers.length} servers`}
    </button>
  );
};

/** One server's libraries, in that server's colour: badges folded after a
 * few, or All Libraries that opens to their names. Cards and the table use it. */
export const ServerLibraries = ({ server, max }: { server: ColoredServer & { libraries: readonly string[]; has_all_libraries: boolean }; max: number }) => {
  const colorFor = useServerColor();
  return <div className="contents" style={colorFor(server)}><ServerLibraryBadges server={server} max={max} /></div>;
};

const ServerLibraryBadges = ({ server, max }: { server: ColoredServer & { libraries: readonly string[]; has_all_libraries: boolean }; max: number }) => {
  const [open, setOpen] = useState(false);
  const color = getServicePalette(server.service_type).avatar;
  // Always inside a wrapping row, so a lone badge keeps its own width in the
  // grid. All libraries opens to their names, as a server account's card does.
  if (server.has_all_libraries) return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <Badge color={color} icon={faLayerGroup} hover={false}>All Libraries</Badge>
        {server.libraries.length > 0 && (
          <button type="button" className="inline-flex" aria-expanded={open} onClick={(event) => { stop(event); setOpen((value) => !value); }}>
            <Badge color={color} hover={false}>{open ? '-' : '+'}{server.libraries.length}</Badge>
          </button>
        )}
      </div>
      {open && (
        <div className="flex flex-wrap items-center gap-1.5">
          {server.libraries.map((library) => <Badge key={library} color={color} icon={<FontAwesomeIcon icon={faFolder} />} hover={false}>{library}</Badge>)}
        </div>
      )}
    </div>
  );
  if (server.libraries.length === 0) return <span className="text-[10px] text-muted-foreground italic">No libraries shared</span>;
  const shown = open ? server.libraries : server.libraries.slice(0, max);
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {shown.map((library) => <Badge key={library} color={color} icon={<FontAwesomeIcon icon={faFolder} />} hover={false}>{library}</Badge>)}
      {server.libraries.length > max && (
        <button type="button" className="inline-flex" onClick={(event) => { stop(event); setOpen((value) => !value); }}>
          <Badge color={color} hover={false}>{open ? '-' : '+'}{server.libraries.length - max}</Badge>
        </button>
      )}
    </div>
  );
};

/** Libraries grouped by server, one line each; a single server needs no label. */
export const PersonLibraries = ({ servers }: { servers: readonly PersonServer[] }) => {
  const colorFor = useServerColor();
  if (servers.length === 1) return <span style={colorFor(servers[0])}><ServerLibraries server={servers[0]} max={6} /></span>;
  return (
    <div className="grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-2.5 gap-y-1.5">
      {servers.map((server) => (
        <div key={server.uuid} className="contents" style={colorFor(server)}>
          <span className="flex max-w-28 items-center gap-1.5 truncate pt-0.5 text-[11px] font-semibold" title={server.server_nickname}>
            <span className={cn('size-2 shrink-0 rounded-full', getServicePalette(server.service_type).avatar)} />
            <span className="truncate">{server.server_nickname}</span>
          </span>
          <ServerLibraries server={server} max={3} />
        </div>
      ))}
    </div>
  );
};

/**
 * A person's server accounts as full user cards, loaded when the panel opens,
 * in the order their own card lists them.
 */
const PersonServerCards = ({ person, servers, onChanged }: { person: string; servers: readonly PersonServer[]; onChanged?: () => void }) => {
  const { users, loading, error, mutate } = useUsersPaginated({ linkedTo: person, pageSize: 50 });
  if (loading) return <>{servers.map((server) => <UserCardSkeleton key={server.uuid} />)}</>;
  if (error) return <p className="text-sm text-destructive">Could not load these server accounts. Close and open the panel to try again.</p>;
  const order = new Map(servers.map((server, index) => [server.uuid, index]));
  const cards = [...users].sort((a, b) => (order.get(a.uuid) ?? Infinity) - (order.get(b.uuid) ?? Infinity));
  return <>{cards.map((user) => <UserCard key={user.uuid} user={user} onLibraryChanged={() => { void mutate(); onChanged?.(); }} />)}</>;
};

/** Every server account a person owns, opened from the stack or the table. */
export const PersonServersPanel = ({ person, name, servers, open, onOpenChange, onChanged }: { person: string; name: string; servers: readonly PersonServer[]; open: boolean; onOpenChange: (open: boolean) => void; onChanged?: () => void }) => {
  const navigate = useNavigate();
  // The phone sheet has no side padding of its own.
  const isMobile = useIsMobile();
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      sheetSide="bottom"
      headerClassName={isMobile ? 'px-4 pt-4' : undefined}
      bodyClassName={isMobile ? 'px-4 pb-1' : undefined}
      title={`${name}'s servers`}
      description={`${servers.length} server account${servers.length === 1 ? '' : 's'} linked to this MUM account`}
      footer={<Button variant="outline" onClick={() => navigate({ to: buildUserProfilePath({ uuid: person }) })}>Open {name}'s page</Button>}
    >
      <div className="flex flex-col gap-4" onClick={stop}>
        <PersonServerCards person={person} servers={servers} onChanged={onChanged} />
      </div>
    </ResponsiveDialog>
  );
};
