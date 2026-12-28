import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faChevronDown, faFolder, faLayerGroup, faServer } from '@fortawesome/free-solid-svg-icons';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { Button } from '../ui/button';
import { Badge, badgeTintClasses, badgeTintVariables } from '../common/Badge';
import { ServiceIcon } from '@/components/services/ServiceIcon';
import { getServicePalette } from '@/config/mediaServiceMetadata';
import { useUserServers } from '@/hooks/useUserServers';
import { serverColorStyle } from '@/lib/serverColor';
import { buildUserProfilePath } from '../../router/appLinks';
import { cn } from '@/lib/utils';
import type { PersonServer } from '@/lib/personServers';
import { useUsersPaginated } from '@/hooks/useUsersPaginated';
import { UserCard } from './UserCard';
import { UserCardSkeleton } from './UserCardsGrid';
import { ServerIcon } from './ServerIcon';

// A person's server accounts as their card, table row and phone panel show
// them. Clicks stay inside: a card or row behind them never opens or selects.
const stop = (event: React.SyntheticEvent) => event.stopPropagation();

type ColoredServer = { service_type: string; server_id?: number | null };

/** The colour a server is shown in: its own colour, else its service's. */
const useServerColor = () => {
  const { servers } = useUserServers();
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

/** What the stack needs of a server: a key, its id for the colour, a name and its service. */
type StackServer = Pick<PersonServer, 'uuid' | 'server_id' | 'server_nickname' | 'service_type'>;

/** Overlapping service circles that open the servers panel. more counts the
 * servers past those listed. expanded marks a stack that opens its servers in
 * place, which shows a chevron. */
export const ServerStack = ({ servers, more = 0, label, onOpen, expanded }: { servers: readonly StackServer[]; more?: number; label: string; onOpen: () => void; expanded?: boolean }) => {
  const colorFor = useServerColor();
  const shown = servers.slice(0, 4);
  const total = servers.length + more;
  return (
    <button
      type="button"
      onClick={(event) => { stop(event); onOpen(); }}
      aria-label={label}
      aria-expanded={expanded}
      className="inline-flex min-h-11 items-center gap-2 rounded-full border border-border bg-muted/40 py-1 pr-3 pl-1 text-xs font-semibold"
    >
      <span className="flex">
        {shown.map((server, index) => (
          // Tinted like a badge; the surface behind keeps overlapping circles
          // apart, since the dark-theme tint lets what is under it show.
          <span key={server.uuid} style={colorFor(server)} className={cn('flex size-7 rounded-full border-2 border-surface bg-surface', index > 0 && '-ml-2')}>
            <ServerIcon serviceType={server.service_type} className="size-full text-[11px]" iconClassName="size-3" />
          </span>
        ))}
        {total > shown.length && (
          <span className="-ml-2 flex size-7 items-center justify-center rounded-full border-2 border-surface bg-muted text-[10px]">+{total - shown.length}</span>
        )}
      </span>
      {total === 1 ? servers[0].server_nickname : `${total} servers`}
      {expanded !== undefined && <FontAwesomeIcon icon={faChevronDown} className={cn('size-3 transition-transform', expanded && 'rotate-180')} />}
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
  return (
    <ResponsiveDialog icon={faServer}
      open={open}
      onOpenChange={onOpenChange}
      sheetSide="bottom"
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
