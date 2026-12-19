import { historyServiceName } from '../../lib/playHistory';
import { displayExpirationInfo } from '../../lib/accountDisplay';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';

import { useState, useEffect, useRef } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { buildUserProfilePath } from '../../router/appLinks';
import type { UserRow, SelectionModifiers } from './UsersTable';
import { Checkbox } from '../ui/checkbox';
import { Button } from '../ui/button';
import { Card, CardContent, CardFooter } from '../ui/card';
import { UserDebugModal } from './UserDebugModal';
import { cn } from '@/lib/utils';
import { Badge, RoleBadge, ServiceBadge } from '../common/Badge';
import { getServicePalette } from '@/config/mediaServiceMetadata';
import { useServers } from '@/hooks/useServers';
import { serverColorStyle } from '@/lib/serverColor';
import { ServiceIcon } from '@/components/services/ServiceIcon';
import { UserAvatar } from './UserAvatar';
import { PersonLibraries, PersonServersPanel, ServerStack } from './PersonServers';
import { personSummary } from '@/lib/personServers';
import { accessStateLabel, accessStateTitle } from '../../lib/accessState';
import { requestJson } from '@/util/apiClient';
import { EditOperationsClient, editOutcomeMessage, libraryIdsWithout, runEditOperation } from '@/lib/editOperations';
import { useAlerts } from '@/contexts/AlertContext';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import {
  faBook,
  faCalendar,
  faCircleInfo,
  faClock,
  faBan,
  faUserClock,
  faCrown,
  faEnvelope,
  faFolder,
  faLayerGroup,
  faLink,
  faMusic,
  faPause,
  faPenToSquare,
  faPlay,
  faRightToBracket,
  faServer,
  faShieldHalved,
  faTags,
  faSignal,
  faXmark,
  faSpinner,
  faStickyNote,
  faUser
} from '@fortawesome/free-solid-svg-icons';

export type UserNowPlaying = {
  state: string;
  mediaTitle: string;
  // The series of an episode or the album of a track.
  subtitle?: string | null;
  serviceType?: string | null;
  serverName?: string | null;
  sessionCount?: number;
  // Percent played, when the server reports both position and length.
  progress?: number | null;
};

interface UserCardProps {
  user: UserRow;
  isSelected?: boolean;
  onToggleSelection?: (userId: string, modifiers?: SelectionModifiers) => void;
  nowPlaying?: UserNowPlaying | null;
  onLibraryChanged?: () => void;
  onEdit?: (userId: string) => void;
  onOpenProfile?: () => void;
  /** Show when the person last signed in to MUM; a server's Users page leaves it out. */
  showMumSignIn?: boolean;
}

interface UserDisplaySettings {
  show_user_notes: boolean;
  show_email_section: boolean;
  show_added_section: boolean;
  show_streamed_section: boolean;
  show_libraries_section: boolean;
  show_roles_section: boolean;
  preferred_view: 'cards' | 'table';
  auto_sync_users: boolean;
}


export const UserCard = ({ user, isSelected = false, onToggleSelection, nowPlaying, onLibraryChanged, onEdit, onOpenProfile, showMumSignIn = true }: UserCardProps) => {
  const { formatTimestamp, current: displaySettings } = useAccountDisplay();
  const navigate = useNavigate();
  const { success, error } = useAlerts();
  const isService = user.user_type.toLowerCase() === 'service';
  // A MUM account carries its server accounts (people view). With one, the
  // card looks like that server's card; with several it lists them.
  const personServers = !isService ? user.servers ?? [] : [];
  const singleServer = personServers.length === 1 ? personServers[0] : null;
  const severalServers = personServers.length > 1;
  const summary = personSummary(personServers);
  const [serversOpen, setServersOpen] = useState(false);
  const serviceType = (user.service_type || singleServer?.service_type)?.toLowerCase();
  const palette = getServicePalette(serviceType);
  const { servers } = useServers();
  const server = servers.find(item => item.id === (user.server_id ?? singleServer?.server_id));
  const colorStyle = serverColorStyle(serviceType, server?.color);

  const [showAllLibraries, setShowAllLibraries] = useState(false);
  const maxVisibleLibraries = 6;
  const [hoveredLibraryKey, setHoveredLibraryKey] = useState<string | null>(null);
  const [removingLibraryKeys, setRemovingLibraryKeys] = useState<Set<string>>(new Set());
  const [displayLibraries, setDisplayLibraries] = useState<string[]>(user.libraries ?? []);
  const [displayHasAllLibraries, setDisplayHasAllLibraries] = useState(Boolean(user.has_all_libraries));

  // Debug modal state
  const [debugModalOpen, setDebugModalOpen] = useState(false);

  // Load display settings from localStorage
  const [settings, setSettings] = useState<UserDisplaySettings>({
    show_user_notes: false,
    show_email_section: true,
    show_added_section: true,
    show_streamed_section: true,
    show_libraries_section: true,
    show_roles_section: true,
    preferred_view: 'cards',
    auto_sync_users: false
  });

  useEffect(() => {
    try {
      const savedSettings = localStorage.getItem('userDisplaySettings');
      if (savedSettings) {
        setSettings(JSON.parse(savedSettings));
      }
    } catch (err) {
      console.error('Failed to load user display settings:', err);
    }
  }, []);

  useEffect(() => {
    setDisplayLibraries(user.libraries ?? []);
    setDisplayHasAllLibraries(Boolean(user.has_all_libraries));
    setRemovingLibraryKeys(new Set());
    setHoveredLibraryKey(null);
  }, [user.uuid, user.libraries, user.has_all_libraries]);

  const handleCardClick = (e: React.MouseEvent) => {
    // Don't navigate if clicking checkbox or buttons
    const target = e.target as HTMLElement;
    if (target.closest('input, button, a')) {
      return;
    }
    // Toggle selection on card click if selection is enabled
    if (onToggleSelection) {
      onToggleSelection(user.uuid, {
        shiftKey: e.shiftKey,
        ctrlKey: e.ctrlKey,
        metaKey: e.metaKey,
        source: 'card',
      });
    } else {
      if (onOpenProfile) onOpenProfile();
      else navigate({ to: buildUserProfilePath(user), state: { userUuid: user.uuid } });
    }
  };

  // Removing a library goes through the same prepared Edit operation as the
  // Users page Edit dialog (prepare, run once, read the result).
  const editClient = useRef(new EditOperationsClient());
  const handleRemoveLibrary = async (libraryName: string, libraryKey: string, event: React.MouseEvent) => {
    event.stopPropagation();
    if (!isService) return;
    if (removingLibraryKeys.has(libraryKey)) return;

    setRemovingLibraryKeys((prev) => {
      const next = new Set(prev);
      next.add(libraryKey);
      return next;
    });

    try {
      type UserDetailResponse = {
        data: {
          user_type?: string | null;
          server_id?: number | null;
          has_all_libraries?: boolean | null;
          allowed_library_ids?: string[] | null;
        };
      };
      type LibrariesResponse = { data: Array<{ name: string; external_id?: string | null }> };

      const detail = (await requestJson<UserDetailResponse>(`/api/users/${user.uuid}`))?.data;
      if (!detail || String(detail.user_type ?? '').toLowerCase() !== 'service') {
        throw new Error('Only service users support library removal.');
      }
      if (!detail.server_id) {
        throw new Error('No server is associated with this service user.');
      }
      const serverLibraries = (await requestJson<LibrariesResponse>(`/api/libraries?server_id=${detail.server_id}`))?.data ?? [];
      const nextAllowedIds = libraryIdsWithout(
        serverLibraries,
        { all: Boolean(detail.has_all_libraries), ids: detail.allowed_library_ids ?? [] },
        libraryName
      );

      const receipt = await runEditOperation(editClient.current, [user.uuid], {
        action: 'update_libraries',
        has_all_libraries: false,
        library_ids: nextAllowedIds,
      });
      const problem = editOutcomeMessage([receipt]);
      if (problem) {
        error(`Library not removed: ${problem}`);
      } else {
        const kept = new Set(nextAllowedIds);
        const nextLibraries = serverLibraries
          .filter((library) => kept.has(String(library.external_id ?? '').trim()))
          .map((library) => library.name);
        setDisplayLibraries(Array.from(new Set(nextLibraries)).sort((a, b) => a.localeCompare(b)));
        setDisplayHasAllLibraries(false);
        success(`Removed "${libraryName}" from ${user.display_name || user.username || 'user'}.`);
      }
      onLibraryChanged?.();
    } catch (err) {
      error(`Failed to remove library: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      setRemovingLibraryKeys((prev) => {
        const next = new Set(prev);
        next.delete(libraryKey);
        return next;
      });
    }
  };

  const renderRemovableLibraryBadge = (library: string, libraryKey: string) => {
    const isHovered = hoveredLibraryKey === libraryKey;
    const isRemoving = removingLibraryKeys.has(libraryKey);
    return (
      <span
        key={libraryKey}
        className="inline-flex"
        onClick={(event) => event.stopPropagation()}
        onMouseEnter={() => setHoveredLibraryKey(libraryKey)}
        onMouseLeave={() => setHoveredLibraryKey((prev) => (prev === libraryKey ? null : prev))}
        title={isRemoving ? `Removing ${library}...` : `Remove ${library}`}
      >
        <Badge
          color={palette.avatar}
          hover={false}
          icon={
          <button
            type="button"
            className={cn(
              'inline-flex h-full items-center justify-center rounded-sm transition-colors',
              isRemoving
                ? 'cursor-wait opacity-80'
                : isHovered
                  ? 'cursor-pointer hover:bg-black/10 dark:hover:bg-white/10'
                  : 'cursor-default'
            )}
            onClick={(event) => {
              if (!isHovered && !isRemoving) {
                event.stopPropagation();
                return;
              }
              handleRemoveLibrary(library, libraryKey, event);
            }}
            disabled={isRemoving || !isHovered}
            aria-label={isRemoving ? `Removing ${library}` : `Remove ${library}`}
            title={isRemoving ? `Removing ${library}...` : `Remove ${library}`}
          >
            <FontAwesomeIcon icon={isRemoving ? faSpinner : isHovered ? faXmark : faFolder} spin={isRemoving} />
          </button>
          }
        >
          {library}
        </Badge>
      </span>
    );
  };

  const cardGradient = () => {
    if (!isService && !singleServer) {
      return 'bg-linear-to-br from-surface to-primary/20';
    }
    switch (serviceType) {
      case 'plex':
        return 'bg-linear-to-br from-surface to-plex/20';
      case 'jellyfin':
        return 'bg-linear-to-br from-surface to-jellyfin/20';
      case 'emby':
        return 'bg-linear-to-br from-surface to-emby/20';
      case 'kavita':
        return 'bg-linear-to-br from-surface to-kavita/20';
      case 'audiobookshelf':
        return 'bg-linear-to-br from-surface to-audiobookshelf/20';
      case 'komga':
        return 'bg-linear-to-br from-surface to-komga/20';
      case 'romm':
        return 'bg-linear-to-br from-surface to-romm/20';
      case 'tofa':
        return 'bg-linear-to-br from-surface to-tofa/20';
      default:
        return 'bg-surface';
    }
  };

  // Helper to determine icon and color based on playback state
  const getPlaybackInfo = (state?: string) => {
    const s = state?.toLowerCase() || '';
    if (s === 'playing') return { icon: faPlay, color: 'text-green-500', bg: 'bg-green-500/10', border: 'border-green-500/20', animate: true };
    if (s === 'listening' || s === 'active') return { icon: faMusic, color: 'text-green-500', bg: 'bg-green-500/10', border: 'border-green-500/20', animate: true };
    if (s === 'paused') return { icon: faPause, color: 'text-amber-500', bg: 'bg-amber-500/10', border: 'border-amber-500/20', animate: false };
    if (s === 'buffering') return { icon: faSpinner, color: 'text-blue-500', bg: 'bg-blue-500/10', border: 'border-blue-500/20', animate: true, spin: true };
    return { icon: faSignal, color: 'text-muted-foreground', bg: 'bg-secondary/50', border: 'border-border/50', animate: false };
  };

  const playbackInfo = nowPlaying ? getPlaybackInfo(nowPlaying.state) : null;
  // A server account shows the owner's other server accounts, and the owner
  // itself when it has its own card (a MUM username).
  const linkedAccounts = isService ? user.linked_accounts ?? [] : [];
  const linkedOwner = isService && user.linked_local_user?.username ? user.linked_local_user : null;
  const showLinkedSection = !isService || Boolean(linkedOwner) || linkedAccounts.length > 0;
  // A person's own expiry, else the soonest of their servers', naming it.
  const expiresAt = user.access_expires_at ?? summary.soonestExpiry?.at ?? null;
  const expiresServer = !user.access_expires_at && severalServers ? summary.soonestExpiry?.server : undefined;
  const expirationInfo = displayExpirationInfo(expiresAt, new Date().toISOString(), displaySettings?.display);
  const joinedAt = personServers.length > 0 ? summary.earliestJoin : user.service_join_date;
  // Which of several servers they were last seen on.
  const seenServer = severalServers && user.last_streamed_at
    ? [...personServers].filter((item) => item.last_streamed_at).sort((a, b) => Date.parse(b.last_streamed_at!) - Date.parse(a.last_streamed_at!))[0]?.server_nickname
    : undefined;
  const displayName = user.display_name || user.username || 'Unnamed User';
  const moreServers = personServers.length >= 20 ? Math.max(0, user.linked_service_count - personServers.length) : 0;

  return (<>
    <Card
      className={cn(
        'shadow-lg hover:shadow-xl transition-all p-0 duration-200 ease-in-out relative group cursor-pointer flex flex-col gap-0',
        cardGradient(),
        isSelected && 'ring-2 ring-primary ring-offset-2 ring-offset-background'
      )}
      onClick={handleCardClick}
      style={
        isSelected
          ? { ...colorStyle,
            backgroundColor: `${palette.avatar}20`,
            outlineColor: palette.avatar
          }
          : colorStyle
      }
    >
      {/* Selection Checkbox */}
      {onToggleSelection && (
        <div
          className={cn(
            'absolute top-2 right-2 z-10 transition-opacity duration-200',
            isSelected ? 'opacity-100' : 'opacity-0 group-hover:opacity-100'
          )}
          onClick={(e) => e.stopPropagation()}
        >
          <Checkbox
            checked={isSelected}
            onClick={(e) => {
              e.stopPropagation();
              onToggleSelection(user.uuid, {
                shiftKey: e.shiftKey,
                ctrlKey: e.ctrlKey,
                metaKey: e.metaKey,
                source: 'checkbox',
              });
            }}
            title="Select user"
          />
        </div>
      )}
      <CardContent className="p-4 flex flex-col flex-1 gap-4">
        {/* Redesigned Header */}
        <div className="flex flex-row items-center gap-4">
          <UserAvatar user={user} size="md" showLoadingSkeleton />

          <div className="flex-1 min-w-0 flex flex-col justify-center">
            <h2 className="text-lg font-bold leading-tight truncate tracking-tight mb-1" title={user.display_name || user.username}>
              {user.display_name || user.username || 'Unnamed User'}
            </h2>

            <div className="flex flex-wrap items-center gap-2">
              {isService ? (<>
                <Badge color={palette.avatar} icon={<ServiceIcon serviceType={serviceType} />} maxLabelWidth="120px" hover={false}>
                  {user.server_nickname || 'Service Account'}
                </Badge>
                {user.mum_last_login_at && (
                  <Badge color="bg-primary" icon={faUser} hover={false} title="This person has signed in to MUM">{user.linked_local_user?.username || user.linked_local_user?.display_name || 'MUM account'}</Badge>
                )}
                {user.access_state && (
                  <Badge color="bg-amber-600" icon={faBan} hover={false} title={accessStateTitle[user.access_state]}>{accessStateLabel[user.access_state]}</Badge>
                )}
              </>) : user.user_type.toLowerCase() === 'owner' ? (
                <Badge color="bg-amber-500" icon={faCrown} hover={false}>Owner</Badge>
              ) : (
                <>
                  {singleServer && (
                    <Badge color={palette.avatar} icon={<ServiceIcon serviceType={serviceType} />} maxLabelWidth="120px" hover={false}>{singleServer.server_nickname}</Badge>
                  )}
                  <Badge color="bg-primary" icon={faUser} hover={false}>MUM account</Badge>
                  {user.no_server_access && (
                    <Badge color="bg-amber-600" icon={faUserClock} hover={false} title="Removed from every server they were on">No server access</Badge>
                  )}
                </>
              )}
            </div>
          </div>
        </div>

        {/* User Details */}
        <div className="flex flex-col gap-1.5 text-xs">

          <div className="flex flex-col gap-1.5">
            {settings.show_email_section && (
              <div className="flex items-center gap-1.5 overflow-hidden" title={user.external_email ?? 'No email'}>
                <FontAwesomeIcon icon={faEnvelope} className="h-3 w-3 shrink-0 text-blue-400" />
                <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">Email:</span>
                <span className="truncate">{user.external_email ?? 'No email'}</span>
              </div>
            )}
            {settings.show_added_section && (
              <div className="flex items-center gap-1.5 overflow-hidden" title={`Added: ${user.created_at ? formatTimestamp(user.created_at) : 'Unknown'}`}>
                <FontAwesomeIcon icon={faCalendar} className="h-3 w-3 shrink-0 text-blue-400" />
                <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">Added:</span>
                <span className="truncate">{user.created_at ? formatTimestamp(user.created_at, 'date') : '—'}</span>
              </div>
            )}
            {expirationInfo && (
              <div
                className="flex items-center gap-1.5 overflow-hidden"
                title={`Access Expires: ${expiresAt ? formatTimestamp(expiresAt) : 'Unknown'}${expiresServer ? ` (${expiresServer})` : ''}`}
              >
                <FontAwesomeIcon
                  icon={faCalendar}
                  className={cn(
                    'h-3 w-3 shrink-0',
                    expirationInfo.isExpired ? 'text-destructive' : 'text-amber-500'
                  )}
                />
                <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">Expires:</span>
                <span
                  className={cn(
                    'truncate',
                    expirationInfo.isExpired ? 'text-destructive' : undefined
                  )}
                >
                  {expirationInfo.formattedDate} ({expirationInfo.relativeLabel}){expiresServer ? ` · ${expiresServer}` : ''}
                </span>
              </div>
            )}
            {joinedAt && (
              <div className="flex items-center gap-1.5 overflow-hidden" title={`Service Join: ${formatTimestamp(joinedAt)}`}>
                <FontAwesomeIcon icon={faServer} className="h-3 w-3 shrink-0 text-blue-400" />
                <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">Joined:</span>
                <span className="truncate">{formatTimestamp(joinedAt, 'date')}</span>
              </div>
            )}
            {showMumSignIn && user.mum_last_login_at && (
              <div className="flex items-center gap-1.5 overflow-hidden" title={`Last Sign-in: ${formatTimestamp(user.mum_last_login_at)}`}>
                <FontAwesomeIcon icon={faRightToBracket} className="h-3 w-3 shrink-0 text-blue-400" />
                <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">Signed in:</span>
                <span className="truncate">{formatTimestamp(user.mum_last_login_at, 'date')}</span>
              </div>
            )}
            {settings.show_streamed_section && (
              <div className="flex items-center gap-1.5 overflow-hidden" title={`Last Streamed: ${user.last_streamed_at ? formatTimestamp(user.last_streamed_at) : 'Never'}${user.last_streamed_source && user.last_streamed_source !== 'mum' ? ` (${historyServiceName[user.last_streamed_source]} history)` : ''}`}>
                <FontAwesomeIcon icon={faClock} className={cn("h-3 w-3 shrink-0", user.last_streamed_at && "text-green-500")} />
                <span className="text-[10px] font-semibold uppercase tracking-wider shrink-0">Seen:</span>
                <span className="truncate">{user.last_streamed_at ? formatTimestamp(user.last_streamed_at, 'date') : 'Never'}{seenServer ? ` · ${seenServer}` : ''}</span>
              </div>
            )}
          </div>
        </div>

        {/* Notes Section - Redesigned */}
        {settings.show_user_notes && user.notes && (
          <div className="relative rounded-md bg-yellow-500/5 border border-yellow-500/10 p-2">
            <div className="flex items-start gap-2">
              <FontAwesomeIcon icon={faStickyNote} className="h-3 w-3 text-yellow-500 shrink-0" />
              <p className="text-[10px] text-muted-foreground leading-tight line-clamp-3">{user.notes}</p>
            </div>
          </div>
        )}

        {/* Linked Accounts - Redesigned */}
        {showLinkedSection ? (
          <div className="space-y-1">
            {severalServers && (
              <div>
                <div className="text-[10px] uppercase tracking-wider font-semibold mb-2 flex items-center gap-1.5">
                  <FontAwesomeIcon icon={faServer} className="h-3 w-3 text-blue-400" />
                  Servers <span className="text-muted-foreground/60 font-normal">({personServers.length + moreServers})</span>
                </div>
                <ServerStack servers={personServers} more={moreServers} label={`Show ${displayName}'s ${personServers.length + moreServers} servers`} onOpen={() => setServersOpen(true)} />
              </div>
            )}

            {!isService && personServers.length === 0 && (
              <div className="flex items-center justify-between rounded-md bg-secondary/30 px-2 py-1.5 border border-border/40">
                <span className="text-[10px] font-medium text-muted-foreground flex items-center gap-1.5">
                  <FontAwesomeIcon icon={faLink} className="h-3 w-3" />
                  Servers
                </span>
                <span className={cn(
                  "text-[10px] font-semibold px-1.5 py-0.5 rounded-sm",
                  user.linked_service_count > 0 ? "bg-primary/10 text-primary" : "bg-muted text-muted-foreground"
                )}>
                  {user.linked_service_count}
                </span>
              </div>
            )}

            {linkedOwner && (
              <div className="flex items-center gap-2 rounded-md bg-primary/5 px-2 py-1.5 border border-primary/10">
                <FontAwesomeIcon icon={faLink} className="h-3 w-3 text-primary shrink-0" />
                <div className="flex flex-col min-w-0">
                  <span className="text-[10px] font-medium leading-none text-muted-foreground mb-0.5">Linked to</span>
                  <span className="text-xs font-semibold leading-none truncate text-primary" title={linkedOwner.display_name || linkedOwner.username || undefined}>
                    {linkedOwner.display_name || linkedOwner.username}
                  </span>
                </div>
              </div>
            )}

            {linkedAccounts.length > 0 && (
              <div className="flex flex-wrap items-center gap-1.5">
                {linkedAccounts.map((account) => (
                  <span key={account.uuid} style={serverColorStyle(account.service_type, servers.find(item => item.service_type === account.service_type && item.server_nickname === account.server_nickname)?.color)}><Badge
                    color={getServicePalette(account.service_type).avatar}
                    icon={<ServiceIcon serviceType={account.service_type} />}
                    maxLabelWidth="120px"
                    hover={false}
                    title={`Also ${account.username || 'linked'} on ${account.server_nickname}`}
                  >
                    {account.username || account.server_nickname}
                  </Badge></span>
                ))}
              </div>
            )}
          </div>
        ) : null}

        {/* Now Playing Section Redesign */}
        {settings.show_streamed_section && nowPlaying && playbackInfo ? (
          <div className={cn(
            "relative overflow-hidden rounded-md border p-2.5",
            playbackInfo.bg,
            playbackInfo.border
          )}>
            <div className="flex items-start gap-3">
              <div className={cn(
                "relative flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-background/50 shadow-sm",
                playbackInfo.color
              )} title={typeof nowPlaying.progress === 'number' ? `${Math.round(nowPlaying.progress)}% played` : undefined}>
                {/* Progress ring: the played share drawn clockwise from the top, in the state's colour. */}
                {typeof nowPlaying.progress === 'number' && (
                  <svg viewBox="0 0 36 36" className="absolute inset-0 h-full w-full" aria-hidden="true">
                    <circle cx="18" cy="18" r="16.5" fill="none" stroke="currentColor" strokeWidth="3" opacity={0.2} />
                    <circle cx="18" cy="18" r="16.5" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" pathLength={100}
                      strokeDasharray={`${Math.min(Math.max(nowPlaying.progress, 0), 100)} 100`} transform="rotate(-90 18 18)" />
                  </svg>
                )}
                <FontAwesomeIcon icon={playbackInfo.icon as IconDefinition} spin={Boolean(playbackInfo.spin)} className="h-4 w-4" />
              </div>

              <div className="flex-1 min-w-0 flex flex-col justify-center">
                <div className="flex items-center gap-2">
                  <span className="text-sm font-semibold leading-none truncate w-full" title={nowPlaying.mediaTitle}>
                    {nowPlaying.mediaTitle || 'Unknown Title'}
                  </span>
                </div>
                {/* The episode's series or the track's album. */}
                {nowPlaying.subtitle && (
                  <span className="mt-1 text-xs text-muted-foreground truncate" title={nowPlaying.subtitle}>
                    {nowPlaying.subtitle}
                  </span>
                )}
                <div className="flex items-center gap-1.5 mt-1">
                  <span className={cn(
                    "text-[10px] font-bold uppercase tracking-wider",
                    playbackInfo.color
                  )}>
                    {nowPlaying.state}
                  </span>
                  {nowPlaying.serverName && (
                    <>
                      <span className="text-[10px] text-muted-foreground/60">•</span>
                      <span className="text-[10px] text-muted-foreground font-medium truncate max-w-20" title={nowPlaying.serverName}>
                        {nowPlaying.serverName}
                      </span>
                    </>
                  )}
                </div>
              </div>

              {nowPlaying.sessionCount && nowPlaying.sessionCount > 1 && (
                <div className="flex shrink-0 items-center justify-center h-5 px-1.5 rounded-full bg-background/50 border border-border/50 shadow-sm">
                  <span className="text-[10px] font-medium text-muted-foreground">
                    +{nowPlaying.sessionCount - 1}
                  </span>
                </div>
              )}
            </div>
          </div>
        ) : null}

        {isService && settings.show_libraries_section && (
          <div>
            <div className="text-[10px] uppercase tracking-wider font-semibold mb-2 flex items-center gap-1.5">
              <FontAwesomeIcon icon={faBook} className="h-3 w-3 text-blue-400" />
              Libraries <span className="text-muted-foreground/60 font-normal">({!user.library_policy_known ? 'Unknown' : displayHasAllLibraries ? 'All' : displayLibraries.length})</span>
            </div>

            {!user.library_policy_known ? <span className="text-[10px] text-muted-foreground italic pl-1">Library access unavailable</span> : displayHasAllLibraries ? (
              <>
                <div className="flex flex-wrap items-center gap-2">
                  <Badge color={palette.avatar} icon={faLayerGroup} hover={false}>All Libraries</Badge>
                  {displayLibraries.length > 0 && (
                    <Button
                      variant="ghost"
                      size="sm"
                      className="h-auto p-0"
                      onClick={(event) => {
                        event.stopPropagation();
                        setShowAllLibraries((prev) => !prev);
                      }}
                    >
                      <Badge color={palette.avatar} hover={false}>
                        {showAllLibraries ? '-' : '+'}{displayLibraries.length}
                      </Badge>
                    </Button>
                  )}
                </div>
                {showAllLibraries && displayLibraries.length > 0 && (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {displayLibraries.map((library, index) =>
                      renderRemovableLibraryBadge(library, `all-${index}-${library}`)
                    )}
                  </div>
                )}
              </>
            ) : displayLibraries.length > 0 ? (
              <div className="flex flex-wrap items-center gap-1.5">
                {(showAllLibraries || displayLibraries.length <= maxVisibleLibraries
                  ? displayLibraries
                  : displayLibraries.slice(0, maxVisibleLibraries)
                ).map((library, index) =>
                  renderRemovableLibraryBadge(library, `partial-${index}-${library}`)
                )}
                {displayLibraries.length > maxVisibleLibraries && (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-auto p-0"
                    onClick={(event) => {
                      event.stopPropagation();
                      setShowAllLibraries((prev) => !prev);
                    }}
                  >
                    <Badge color={palette.avatar} hover={false}>
                      {showAllLibraries ? '-' : '+'}{displayLibraries.length - maxVisibleLibraries}
                    </Badge>
                  </Button>
                )}
              </div>
            ) : (
              <span className="text-[10px] text-muted-foreground italic pl-1">
                No libraries shared
              </span>
            )}
          </div>
        )}

        {!isService && personServers.length > 0 && settings.show_libraries_section && (
          <div>
            <div className="text-[10px] uppercase tracking-wider font-semibold mb-2 flex items-center gap-1.5">
              <FontAwesomeIcon icon={faBook} className="h-3 w-3 text-blue-400" />
              Libraries <span className="text-muted-foreground/60 font-normal">({singleServer?.has_all_libraries ? 'All' : summary.libraryCount})</span>
            </div>
            <PersonLibraries servers={personServers} />
          </div>
        )}

        {settings.show_roles_section && user.roles.length > 0 && (
          <div>
            <div className="text-[10px] uppercase tracking-wider font-semibold mb-2 flex items-center gap-1.5">
              <FontAwesomeIcon icon={faShieldHalved} className="h-3 w-3 text-blue-400" />
              Roles
            </div>
            <div className="flex flex-wrap gap-1.5">
              {user.roles.map((role) => (
                <RoleBadge key={role.id} role={role} kind={role.administrator ? 'admin' : 'user'} />
              ))}
            </div>
          </div>
        )}

        {settings.show_roles_section && (user.badges ?? []).length > 0 && (
          <div>
            <div className="text-[10px] uppercase tracking-wider font-semibold mb-2 flex items-center gap-1.5">
              <FontAwesomeIcon icon={faTags} className="h-3 w-3 text-muted-foreground" />
              Badges
            </div>
            <div className="flex flex-wrap gap-1.5">
              {(user.badges ?? []).map((badge) => (
                <ServiceBadge key={`${badge.server_nickname}-${badge.badge}`} badge={badge} />
              ))}
            </div>
          </div>
        )}


      </CardContent>
      <CardFooter className="mt-auto justify-end border-t border-border/90 px-4 py-3 pt-3!">
        <Button
          variant="ghost"
          size="sm"
          onClick={(e) => {
            e.stopPropagation();
            setDebugModalOpen(true);
          }}
          title="Show Raw User Data"
        >
          <FontAwesomeIcon icon={faCircleInfo} className="h-4 w-4" />
        </Button>
        {(isService || personServers.length > 0) && onEdit && (
          <Button variant="ghost" size="sm" title="Edit User" aria-label="Edit User" onClick={(e) => {
            e.stopPropagation();
            onEdit(user.uuid);
          }}>
            <FontAwesomeIcon icon={faPenToSquare} className="h-4 w-4" />
          </Button>
        )}
        <Button
          variant="ghost"
          size="sm"
          onClick={(e) => {
            e.stopPropagation();
            if (onOpenProfile) onOpenProfile();
            else navigate({ to: buildUserProfilePath(user), state: { userUuid: user.uuid } });
          }}
          title="View User Profile"
        >
          <FontAwesomeIcon icon={faUser} className="h-4 w-4" />
        </Button>
      </CardFooter>

      <UserDebugModal
        open={debugModalOpen}
        onClose={() => setDebugModalOpen(false)}
        userUuid={user.uuid}
      />
    </Card>
    {/* Outside the card, so clicks in the panel never select or open it. */}
    {personServers.length > 0 && (
      <PersonServersPanel person={user.uuid} name={displayName} servers={personServers} open={serversOpen} onOpenChange={setServersOpen} onChanged={onLibraryChanged} />
    )}
  </>);
};
