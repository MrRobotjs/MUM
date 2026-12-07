import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { expandPersonSelection } from '../lib/personServers';
import { UsersTable, UserCardsGrid, PurgeUsersModal, PageHeader } from '../components';
import { UserDisplaySettingsModal } from '../components/users/UserDisplaySettingsModal';
import { EditUsersModal } from '../components/users/EditUsersModal';
import { AddUserDialog } from '../components/users/AddUserDialog';
import { EditOperationsClient, editOutcomeMessage, runEditOperation } from '../lib/editOperations';
import { useUsersPaginated } from '../hooks/useUsersPaginated';
import { useServerOptions } from '../hooks/useServerOptions';
import { serverColorStyle } from '../lib/serverColor';
import { useRoles } from '../hooks/useRoles';
import { useBadgeCatalog, serviceLabel } from '../hooks/useBadgeCatalog';
import { badgeFilterGroups, badgeFilterValue, parseBadgeFilter } from '../lib/serviceBadges';
import { useSyncStatus } from '../hooks/useSyncStatus';
import { useAuth } from '../contexts/AuthContext';
import { useAlerts } from '../contexts/AlertContext';
import type { UserColumns } from '../components/users/UsersTable';
import { Button } from '../components/ui/button';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { Badge } from '../components/ui/badge';
import { syncAllUsers, syncServerUsers, userSyncChanges, userSyncNotices } from '../lib/userSync';
import { cn } from '@/lib/utils';
import { useMediaQuery } from '../store/mediaQueryStore';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectLabel,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../components/ui/select';
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
  SheetClose,
} from '../components/ui/sheet';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuPortal,
  DropdownMenuSub,
  DropdownMenuSubTrigger,
  DropdownMenuSubContent,
} from '../components/ui/dropdown-menu';
import { Card, CardContent } from '../components/ui/card';
import { Progress } from '../components/ui/progress';
import { Separator } from '../components/ui/separator';
import { Spinner } from '@/components/ui/spinner'
import { ServiceIcon } from '@/components/services/ServiceIcon';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faCog,
  faList,
  faTableCellsLarge,
  faMagnifyingGlass,
  faFilter,
  faSort,
  faListOl,
  faServer,
  faUsers,
  faUserTag,
  faTags,
  faUserClock,
  faPenToSquare,
  faTrash,
  faSquare,
  faSquareCheck,
  faSquareMinus,
  faEllipsis,
  faUserPlus,
  faRotate,
} from '@fortawesome/free-solid-svg-icons';
import type { SelectionModifiers } from '../components/users/UsersTable';

export const UsersListPage = () => {
  const getPreferredView = () => {
    if (typeof window === 'undefined') {
      return 'cards' as const;
    }
    try {
      const savedSettings = localStorage.getItem('userDisplaySettings');
      if (savedSettings) {
        const parsed = JSON.parse(savedSettings) as { preferred_view?: 'cards' | 'table' };
        if (parsed?.preferred_view === 'table') {
          return 'table' as const;
        }
      }
    } catch (err) {
      console.error('Failed to load preferred user view:', err);
    }
    return 'cards' as const;
  };

  const [preferredView, setPreferredView] = useState<'table' | 'cards'>(getPreferredView);
  const [view, setView] = useState<'table' | 'cards'>(preferredView);
  const [showPurgeModal, setShowPurgeModal] = useState(false);
  const [showDisplaySettingsModal, setShowDisplaySettingsModal] = useState(false);
  const [showAddUser, setShowAddUser] = useState(false);
  const [showEditModal, setShowEditModal] = useState(false);
  const [singleEditUserId, setSingleEditUserId] = useState<string | null>(null);
  const [showFilterDrawer, setShowFilterDrawer] = useState(false);
  const desktop = useMediaQuery('(min-width: 1024px)');
  const [syncingServerId, setSyncingServerId] = useState<number | null>(null);
  const [selectionAnchorUserId, setSelectionAnchorUserId] = useState<string | null>(null);
  const { syncStatus } = useSyncStatus();
  const { hasPermission } = useAuth();
  const { success, error } = useAlerts();

  // Selection state
  const [selectedUserIds, setSelectedUserIds] = useState<Set<string>>(new Set());
  const editUserIds = useMemo(() => singleEditUserId ? new Set([singleEditUserId]) : selectedUserIds, [singleEditUserId, selectedUserIds]);
  const [page, setPage] = useState(1);
  // The search box lives in the URL (?search=), so a refresh keeps it. Typing
  // replaces the history entry rather than adding one per keystroke.
  const navigate = useNavigate();
  const urlParams = useSearch({ from: '/admin/users' });
  const urlSearch = urlParams.search ?? '';
  const [search, setSearch] = useState(urlSearch);
  const wrote = useRef({ value: urlSearch, pending: false });
  useEffect(() => {
    if (search === wrote.current.value) return;
    wrote.current = { value: search, pending: true };
    navigate({ to: '/admin/users', search: (prev) => ({ ...prev, search: search || undefined }), replace: true });
  }, [search, navigate]);
  useEffect(() => {
    // The URL catching up to what was typed is not a change; anything else
    // (the Users link, a pasted address) replaces the box once writes settle.
    if (urlSearch === wrote.current.value) { wrote.current.pending = false; return; }
    if (wrote.current.pending) return;
    wrote.current.value = urlSearch;
    setSearch(urlSearch);
  }, [urlSearch]);
  const [userType, setUserType] = useState('all');
  const [role, setRole] = useState('');
  // The Badges page links here with a badge and server picked; they set the
  // filters once and leave the address, as filters are not kept in it.
  const [badge, setBadge] = useState(() => (urlParams.badge && parseBadgeFilter(urlParams.badge) ? urlParams.badge : ''));
  const [serverId, setServerId] = useState(() => (urlParams.server && /^[1-9][0-9]*$/.test(urlParams.server) ? urlParams.server : 'all'));
  useEffect(() => {
    if (urlParams.badge !== undefined || urlParams.server !== undefined) {
      navigate({ to: '/admin/users', search: (prev) => ({ ...prev, badge: undefined, server: undefined }), replace: true });
    }
  }, [urlParams.badge, urlParams.server, navigate]);
  const [filterType, setFilterType] = useState('none');
  const [sort, setSort] = useState('username_asc');
  const [pageSize, setPageSize] = useState(50);

  useEffect(() => {
    if (showDisplaySettingsModal) return;
    setPreferredView(getPreferredView());
  }, [showDisplaySettingsModal]);

  const filters = useMemo(
    () => ({
      page,
      search,
      userType: userType === 'all' ? undefined : userType,
      role: role || undefined,
      badge: badge || undefined,
      serverId,
      filterType: filterType === 'none' ? undefined : filterType,
      sort,
      pageSize,
      people: true
    }),
    [page, search, userType, role, badge, serverId, filterType, sort, pageSize]
  );

  const { users, loading, error: fetchError, pagination, mutate } = useUsersPaginated(filters);
  // Bulk edits act on each account a ticked person stands for: their MUM account and every server account.
  const editSelection = useMemo(() => expandPersonSelection(users, editUserIds), [users, editUserIds]);
  const { servers } = useServerOptions();
  const { roles } = useRoles();
  const { data: badgeCatalog } = useBadgeCatalog();
  const [columns, setColumns] = useState<UserColumns>({
    name: true,
    email: true,
    serviceJoinDate: true,
    lastKnownIp: true,
    totalPlays: true,
    totalDuration: true,
    type: true,
    roles: true,
    libraries: true,
    lastStreamed: true,
    mumAddedDate: true,
    lastPlayed: true,
    lastPlatform: true,
    lastPlayer: true,
    servers: true,
    lastLogin: true,
    actions: true
  });

  const toggleColumn = (key: keyof UserColumns) => {
    setColumns((prev) => ({ ...prev, [key]: !prev[key] }));
  };

  useEffect(() => {
    setPage(1);
    setSelectedUserIds(new Set());
    setSelectionAnchorUserId(null);
  }, [search, userType, role, badge, serverId, filterType, sort]);

  // Selection handlers
  const toggleUserSelection = (userId: string, modifiers?: SelectionModifiers) => {
    const isShift = Boolean(modifiers?.shiftKey);
    const isToggleModifier = Boolean(modifiers?.ctrlKey || modifiers?.metaKey);
    const source = modifiers?.source ?? 'row';

    setSelectedUserIds((prev) => {
      if (isShift && selectionAnchorUserId) {
        const anchorIndex = users.findIndex((u) => u.uuid === selectionAnchorUserId);
        const currentIndex = users.findIndex((u) => u.uuid === userId);

        if (anchorIndex >= 0 && currentIndex >= 0) {
          const [start, end] = anchorIndex < currentIndex
            ? [anchorIndex, currentIndex]
            : [currentIndex, anchorIndex];
          const rangeIds = users.slice(start, end + 1).map((u) => u.uuid);
          const next = new Set(prev);
          rangeIds.forEach((id) => next.add(id));
          return next;
        }
      }

      // Default behavior is additive toggle:
      // click adds to selection, clicking selected item removes it.
      // Ctrl/Cmd keeps the same toggle behavior for consistency.
      if (source === 'checkbox' || source === 'row' || source === 'card' || isToggleModifier) {
        const next = new Set(prev);
        if (next.has(userId)) {
          next.delete(userId);
        } else {
          next.add(userId);
        }
        return next;
      }

      return prev;
    });
    setSelectionAnchorUserId(userId);
  };

  const selectAllUsers = () => {
    const allUserIds = users.map((u) => u.uuid);
    setSelectedUserIds(new Set(allUserIds));
    setSelectionAnchorUserId(allUserIds.length > 0 ? allUserIds[allUserIds.length - 1] : null);
  };

  const deselectAllUsers = () => {
    setSelectedUserIds(new Set());
    setSelectionAnchorUserId(null);
  };

  const toggleSelectAll = () => {
    if (selectedUserIds.size === 0 || selectedUserIds.size < users.length) {
      selectAllUsers();
    } else {
      deselectAllUsers();
    }
  };

  const selectAllState: 'none' | 'some' | 'all' =
    selectedUserIds.size === 0
      ? 'none'
      : selectedUserIds.size === users.length
      ? 'all'
      : 'some';

  const handleSync = async () => {
    if (syncStatus.is_syncing || syncingServerId !== null) {
      return;
    }
    try {
      const { results, summary } = await syncAllUsers();
      for (const notice of userSyncNotices(results, summary)) {
        (notice.ok ? success : error)(notice.text);
      }
      // Refresh the user list
      mutate();
    } catch (err) {
      error(`Failed to sync users: ${err instanceof Error ? err.message : 'Unknown error'}`);
    }
  };

  const handleSyncSingleServer = async (targetServerId: number) => {
    if (syncStatus.is_syncing || syncingServerId !== null) {
      return;
    }

    const server = servers.find((item) => item.id === targetServerId);
    const serverLabel = server?.server_nickname || 'Server';
    setSyncingServerId(targetServerId);

    try {
      success(`Synced ${serverLabel}: ${userSyncChanges(await syncServerUsers(targetServerId))}`);
      mutate();
    } catch (err) {
      error(`Failed to sync ${serverLabel}: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      setSyncingServerId(null);
    }
  };

  const isAnySyncing = syncStatus.is_syncing || syncingServerId !== null;
  const hasMultipleEnabledServers = servers.length > 1;

  // As in Flask: confirm, delete, report. The server prepares and runs the
  // delete once and reports skipped users with a reason.
  const handleDeleteSelected = async () => {
    if (selectedUserIds.size === 0) return;
    const count = selectedUserIds.size;
    if (!confirm(`Are you sure you want to delete ${count} user(s)? This action cannot be undone.`)) {
      return;
    }
    try {
      const receipt = await runEditOperation(new EditOperationsClient(), Array.from(selectedUserIds), { action: 'delete_users' });
      const problem = editOutcomeMessage([receipt]);
      if (problem) {
        error(`Delete completed with issues: ${problem}`);
      } else {
        const deleted = receipt.summary.deleted;
        success(`Deleted ${deleted} user${deleted !== 1 ? 's' : ''}.`);
      }
      setSelectedUserIds(new Set());
    } catch (err) {
      error(`Failed to delete users: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      mutate();
    }
  };

  const headerActions = (
    <>
    {hasPermission('administrator') && (
      <Button size="sm" onClick={() => setShowAddUser(true)}>
        <FontAwesomeIcon icon={faUserPlus} />Add User
      </Button>
    )}
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="sm" type="button" title="More options">
          <FontAwesomeIcon icon={faEllipsis} className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuPortal>
        <DropdownMenuContent
          className="w-56 rounded-lg"
          align="end"
          side="bottom"
          sideOffset={8}
          collisionPadding={8}
        >
          <DropdownMenuItem onSelect={() => setShowDisplaySettingsModal(true)}>
            <FontAwesomeIcon icon={faCog} fixedWidth className="mr-2" />
            Display Settings
          </DropdownMenuItem>

          <DropdownMenuSeparator />
          <DropdownMenuLabel>Maintenance</DropdownMenuLabel>
          {hasPermission('administrator') && (
            hasMultipleEnabledServers ? (
              <DropdownMenuSub>
                <DropdownMenuSubTrigger disabled={isAnySyncing}>
                  <FontAwesomeIcon
                    icon={faRotate}
                    className={cn(
                      'mr-2 size-4',
                      isAnySyncing && 'animate-spin text-primary'
                    )}
                  />
                  {isAnySyncing ? 'Syncing...' : 'Sync Users'}
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent className="w-64">
                  <DropdownMenuItem
                    disabled={isAnySyncing}
                    onSelect={() => {
                      if (isAnySyncing) return;
                      handleSync();
                    }}
                    className="cursor-pointer"
                  >
                    <FontAwesomeIcon
                      icon={faRotate}
                      className={cn(
                        'mr-2 size-4',
                        syncStatus.is_syncing && 'animate-spin text-primary'
                      )}
                    />
                    Sync All Servers
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  {servers.map((server) => {
                    const isSyncingThisServer = syncingServerId === server.id;
                    return (
                      <DropdownMenuItem
                        key={server.id}
                        style={serverColorStyle(server.service_type, server.color)}
                        disabled={isAnySyncing}
                        onSelect={() => {
                          if (isAnySyncing) return;
                          handleSyncSingleServer(server.id);
                        }}
                        className="cursor-pointer"
                      >
                        <ServiceIcon
                          serviceType={server.service_type}
                          className={cn(
                            'mr-2 h-4 w-4',
                            isSyncingThisServer && 'animate-spin'
                          )}
                        />
                        {`Sync ${server.server_nickname}`}
                      </DropdownMenuItem>
                    );
                  })}
                </DropdownMenuSubContent>
              </DropdownMenuSub>
            ) : (
              <DropdownMenuItem
                disabled={isAnySyncing}
                onSelect={() => {
                  if (isAnySyncing) return;
                  handleSync();
                }}
                className="cursor-pointer"
              >
                <FontAwesomeIcon
                  icon={faRotate}
                  className={cn(
                    'mr-2 size-4',
                    isAnySyncing && 'animate-spin text-primary'
                  )}
                />
                {isAnySyncing ? 'Syncing...' : 'Sync All Users'}
              </DropdownMenuItem>
            )
          )}
          {hasPermission('administrator') && (
            <DropdownMenuItem
              onSelect={() => {
                setShowPurgeModal(true);
              }}
              className="cursor-pointer text-amber-600 dark:text-amber-400"
            >
              <FontAwesomeIcon icon={faUserClock} className="mr-2 text-amber-600 dark:text-amber-400" />
              Purge
            </DropdownMenuItem>
          )}

          <DropdownMenuSeparator />
          <DropdownMenuLabel>View Mode</DropdownMenuLabel>
          <DropdownMenuItem
            onSelect={() => setView('table')}
            className={cn('mb-0.5', view === 'table' && 'bg-accent text-accent-foreground')}
          >
            <FontAwesomeIcon icon={faList} fixedWidth className="mr-2" />
            <span className="flex-1">Table View</span>
            {preferredView === 'table' && (
              <Badge variant="secondary" className="text-xs bg-primary">Default</Badge>
            )}
          </DropdownMenuItem>
          <DropdownMenuItem
            onSelect={() => setView('cards')}
            className={view === 'cards' ? 'bg-accent text-accent-foreground' : ''}
          >
            <FontAwesomeIcon icon={faTableCellsLarge} fixedWidth className="mr-2" />
            <span className="flex-1">Card View</span>
            {preferredView === 'cards' && (
              <Badge variant="secondary" className="text-xs bg-primary">Default</Badge>
            )}
          </DropdownMenuItem>

          {view === 'table' && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuLabel>Table Columns</DropdownMenuLabel>
              {(
                [
                  { key: 'name', label: 'Name' },
                  { key: 'email', label: 'Email' },
                  { key: 'serviceJoinDate', label: 'Service Join Date' },
                  { key: 'lastKnownIp', label: 'Last Known IP' },
                  { key: 'totalPlays', label: 'Total Plays' },
                  { key: 'totalDuration', label: 'Total Duration' },
                  { key: 'type', label: 'Type' },
                  { key: 'roles', label: 'Roles' },
                  { key: 'libraries', label: 'Libraries' },
                  { key: 'lastStreamed', label: 'Last Streamed' },
                  { key: 'mumAddedDate', label: 'MUM Added Date' },
                  { key: 'lastPlayed', label: 'Last Played' },
                  { key: 'lastPlatform', label: 'Last Platform' },
                  { key: 'lastPlayer', label: 'Last Player' },
                  { key: 'servers', label: 'Servers' },
                  { key: 'lastLogin', label: 'Last login' },
                  { key: 'actions', label: 'Actions' }
                ] as Array<{ key: keyof UserColumns; label: string }>
              ).map(({ key, label }) => (
                <DropdownMenuCheckboxItem
                  key={key}
                  checked={columns[key]}
                  onCheckedChange={() => toggleColumn(key)}
                  onSelect={(e) => e.preventDefault()}
                >
                  {label}
                </DropdownMenuCheckboxItem>
              ))}
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenuPortal>
    </DropdownMenu>
    </>
  );

  // The sort and filter options, shown in the side panel on smaller screens
  // and in a card under the search bar on desktop.
  const optionFields = (triggerClass?: string) => ({
    sort: (
      <>
        <Label htmlFor="sort">
          <FontAwesomeIcon icon={faSort} className="mr-2" />
          Sort by
        </Label>
        <Select value={sort} onValueChange={setSort}>
          <SelectTrigger id="sort" className={triggerClass}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="username_asc">Username (A-Z)</SelectItem>
            <SelectItem value="username_desc">Username (Z-A)</SelectItem>
            <SelectItem value="created_desc">Date Added (Newest)</SelectItem>
            <SelectItem value="created_asc">Date Added (Oldest)</SelectItem>
            <SelectItem value="last_streamed_desc">Last Streamed (Recent)</SelectItem>
            <SelectItem value="last_streamed_asc">Last Streamed (Oldest)</SelectItem>
          </SelectContent>
        </Select>
      </>
    ),
    perPage: (
      <>
        <Label htmlFor="perPage">
          <FontAwesomeIcon icon={faListOl} className="mr-2" />
          Per Page
        </Label>
        <Select value={String(pageSize)} onValueChange={(val) => setPageSize(Number(val))}>
          <SelectTrigger id="perPage" className={triggerClass}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="10">10 users</SelectItem>
            <SelectItem value="20">20 users</SelectItem>
            <SelectItem value="50">50 users</SelectItem>
            <SelectItem value="100">100 users</SelectItem>
          </SelectContent>
        </Select>
      </>
    ),
    server: (
      <>
        <Label htmlFor="serverId">
          <FontAwesomeIcon icon={faServer} className="mr-2" />
          Server
        </Label>
        <Select value={serverId} onValueChange={setServerId}>
          <SelectTrigger id="serverId" className={triggerClass}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Servers</SelectItem>
            {servers.map((server) => (
              <SelectItem key={server.id} value={String(server.id)}>
                <span style={serverColorStyle(server.service_type, server.color)} className="inline-flex items-center gap-2">
                  <ServiceIcon serviceType={server.service_type} className="h-4 w-4 shrink-0" />
                  <span>{server.server_nickname}</span>
                </span>
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </>
    ),
    userType: (
      <>
        <Label htmlFor="userType">
          <FontAwesomeIcon icon={faUsers} className="mr-2" />
          User Type
        </Label>
        <Select value={userType} onValueChange={setUserType}>
          <SelectTrigger id="userType" className={triggerClass}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Users</SelectItem>
            <SelectItem value="owner">Owner</SelectItem>
            <SelectItem value="local">MUM accounts</SelectItem>
            <SelectItem value="service">Server accounts not linked</SelectItem>
          </SelectContent>
        </Select>
      </>
    ),
    filterType: (
      <>
        <Label htmlFor="filterType">
          <FontAwesomeIcon icon={faFilter} className="mr-2" />
          Filter by
        </Label>
        <Select value={filterType} onValueChange={setFilterType}>
          <SelectTrigger id="filterType" className={triggerClass}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="none">All Users</SelectItem>
            <SelectItem value="has_discord">Discord Linked</SelectItem>
            <SelectItem value="no_discord">No Discord Linked</SelectItem>
          </SelectContent>
        </Select>
      </>
    ),
    role: (
      <>
        <Label htmlFor="role">
          <FontAwesomeIcon icon={faUserTag} className="mr-2" />
          Filter by Role
        </Label>
        <Select value={role || 'all'} onValueChange={(val) => setRole(val === 'all' ? '' : val)}>
          <SelectTrigger id="role" className={triggerClass}>
            <SelectValue placeholder="All roles" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Roles</SelectItem>
            {roles.map((r) => (
              <SelectItem key={r.id} value={r.id}>
                {r.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </>
    ),
    badge: (
      <>
        <Label htmlFor="badge">
          <FontAwesomeIcon icon={faTags} className="mr-2" />
          Filter by Badge
        </Label>
        <Select value={badge || 'all'} onValueChange={(val) => setBadge(val === 'all' ? '' : val)}>
          <SelectTrigger id="badge" className={triggerClass}>
            <SelectValue placeholder="All badges" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Badges</SelectItem>
            {badgeFilterGroups(badgeCatalog).map((service) => (
              <SelectGroup key={service.serviceType}>
                <SelectLabel>{serviceLabel(service.serviceType)}</SelectLabel>
                {service.badges.map((b) => (
                  <SelectItem key={badgeFilterValue(service.serviceType, b.badge)} value={badgeFilterValue(service.serviceType, b.badge)}>
                    {b.name}
                  </SelectItem>
                ))}
              </SelectGroup>
            ))}
          </SelectContent>
        </Select>
      </>
    )
  });

  const clearOptions = () => {
    setSearch('');
    setUserType('all');
    setRole('');
    setBadge('');
    setServerId('all');
    setFilterType('none');
    setSort('username_asc');
    setPageSize(50);
  };
  const optionsChanged = userType !== 'all' || role !== '' || badge !== '' || serverId !== 'all' || filterType !== 'none' || sort !== 'username_asc' || pageSize !== 50;

  const panelFields = optionFields();
  const cardFields = optionFields('w-full');

  return (
    <div className="space-y-6">
      <PageHeader
        title={`Managed Users (${pagination?.total_items || 0})`}
        description="View and manage all users across your media services"
        actions={headerActions}
      />

      {/* Sync Progress Bar */}
      {syncStatus.is_syncing && (
        <Card className="border-primary/50 bg-primary/5">
          <CardContent>
            <div className="space-y-2">
              <div className="flex items-center justify-between text-sm">
                <div className="flex items-center gap-2">
                  <Spinner className="h-4 w-4 text-primary" />
                  <span className="font-medium">
                    {syncStatus.progress.current_server_name
                      ? `Syncing ${syncStatus.progress.current_server_name}...`
                      : 'Syncing users from all servers...'}
                  </span>
                </div>
                <span className="text-xs text-muted-foreground">
                  {syncStatus.progress.current_server} / {syncStatus.progress.total_servers} servers
                </span>
              </div>
              <Progress
                value={syncStatus.progress.total_servers > 0
                  ? (syncStatus.progress.current_server / syncStatus.progress.total_servers) * 100
                  : 0
                }
                className="h-2"
              />
              <div className="flex items-center justify-between">
                <p className="text-xs text-muted-foreground">
                  {syncStatus.started_by_username && `Started by ${syncStatus.started_by_username}`}
                </p>
                <p className="text-xs text-muted-foreground">
                  This may take a few moments...
                </p>
              </div>
            </div>
          </CardContent>
        </Card>
      )}

      {/* Search Bar */}
      <Card className="mb-6">
        <CardContent className="flex gap-2">
          <Input
            type="text"
            placeholder="Search by name, email or notes..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                mutate();
              }
            }}
            className="flex-1"
          />
          <Button onClick={() => mutate()}>
            <FontAwesomeIcon icon={faMagnifyingGlass} />
          </Button>
          {!desktop && <Sheet open={showFilterDrawer} onOpenChange={setShowFilterDrawer}>
            <SheetTrigger asChild>
              <Button variant="secondary">
                <FontAwesomeIcon icon={faFilter} className="mr-0 sm:mr-2" />
                <span className="hidden sm:inline">Sort & Filter</span>
              </Button>
            </SheetTrigger>
            <SheetContent className="w-[92vw] sm:max-w-md p-6">
              <SheetHeader>
                <SheetTitle>
                  <FontAwesomeIcon icon={faFilter} className="mr-2" />
                  Sort & Filter Options
                </SheetTitle>
                <SheetDescription>
                  Configure filters and sorting options for the user list
                </SheetDescription>
              </SheetHeader>

              <div className="space-y-5 overflow-y-auto pr-1">
                {/* Basic */}
                <h4 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Basic</h4>
                <Separator className="my-2" />
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{panelFields.sort}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{panelFields.perPage}</div>

                {/* Filter */}
                <h4 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Filter</h4>
                <Separator className="my-2" />
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{panelFields.server}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{panelFields.userType}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{panelFields.filterType}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{panelFields.role}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{panelFields.badge}</div>

                {/* Action Buttons */}
                <div className="flex gap-2 pt-4">
                  <Button
                    variant="ghost"
                    className="flex-1"
                    onClick={clearOptions}
                  >
                    Clear All
                  </Button>
                  <SheetClose asChild>
                    <Button className="flex-1" onClick={() => mutate()}>
                      Apply Filters
                    </Button>
                  </SheetClose>
                </div>
              </div>
            </SheetContent>
          </Sheet>}
        </CardContent>
      </Card>

      {/* Sort & Filter: desktop */}
      {desktop && (
        <Card className="bg-muted/30">
          <CardContent className="space-y-4">
            <div className="grid grid-cols-3 gap-4 xl:grid-cols-6">
              <div className="space-y-2">{cardFields.sort}</div>
              <div className="space-y-2">{cardFields.perPage}</div>
              <div className="space-y-2">{cardFields.server}</div>
              <div className="space-y-2">{cardFields.userType}</div>
              <div className="space-y-2">{cardFields.filterType}</div>
              <div className="space-y-2">{cardFields.role}</div>
              <div className="space-y-2">{cardFields.badge}</div>
            </div>
            {optionsChanged && (
              <div className="flex justify-end">
                <Button variant="ghost" size="sm" onClick={clearOptions}>Clear All</Button>
              </div>
            )}
          </CardContent>
        </Card>
      )}

      {/* Edit bar - Shows below search, not fixed at bottom */}
      {selectedUserIds.size > 0 && (
        <Card className="mb-4 sticky top-0 z-1">
          <CardContent className="flex items-center gap-2">
            <Button variant="default" onClick={() => { setSingleEditUserId(null); setShowEditModal(true); }}>
              <FontAwesomeIcon icon={faPenToSquare} className="mr-0 sm:mr-2" />
              <span className="hidden sm:inline">Edit ({selectedUserIds.size} selected)</span>
              <span className="inline sm:hidden">({selectedUserIds.size})</span>
            </Button>
            <Button variant="destructive" onClick={() => {
              handleDeleteSelected();
            }}>
              <FontAwesomeIcon icon={faTrash} className="mr-0 sm:mr-2" />
              <span className="hidden sm:inline">Delete Selected</span>
            </Button>
            <Button variant="secondary" onClick={toggleSelectAll}>
              <FontAwesomeIcon
                icon={
                  selectAllState === 'none'
                    ? faSquare
                    : selectAllState === 'all'
                    ? faSquareCheck
                    : faSquareMinus
                }
                className="mr-0 sm:mr-2"
              />
              <span className="hidden sm:inline">
                {selectAllState === 'all' ? 'Deselect All' : 'Select All'}
              </span>
            </Button>
            <p className="text-xs text-muted-foreground">
              Prepare and review effects before applying changes.
            </p>
          </CardContent>
        </Card>
      )}

      {/* Users Display */}
      {fetchError ? (
        <div className="rounded border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
          Failed to load users: {(fetchError as Error).message}
        </div>
      ) : view === 'table' ? (
        <UsersTable
          users={users}
          loading={loading}
          columns={columns}
          currentPage={pagination?.page || 1}
          totalPages={pagination?.total_pages || 1}
          onPageChange={setPage}
          selectedUserIds={selectedUserIds}
          onToggleSelection={toggleUserSelection}
          onToggleSelectAll={toggleSelectAll}
          selectAllState={selectAllState}
        />
      ) : (
        <UserCardsGrid
          users={users}
          loading={loading}
          selectedUserIds={selectedUserIds}
          onToggleSelection={toggleUserSelection}
          onEdit={(userId) => { setSingleEditUserId(userId); setShowEditModal(true); }}
          currentPage={pagination?.page || 1}
          totalPages={pagination?.total_pages || 1}
          onPageChange={setPage}
          onLibraryChanged={() => {
            mutate();
          }}
        />
      )}

      {showPurgeModal && (
        <PurgeUsersModal
          onClose={() => setShowPurgeModal(false)}
          onPurgeComplete={() => {
            mutate();
          }}
        />
      )}

      <AddUserDialog open={showAddUser} onOpenChange={setShowAddUser} onAdded={() => mutate()} />

      <UserDisplaySettingsModal
        isOpen={showDisplaySettingsModal}
        onClose={() => setShowDisplaySettingsModal(false)}
      />

      <EditUsersModal
        isOpen={showEditModal}
        onClose={() => { setShowEditModal(false); setSingleEditUserId(null); }}
        selectedUserIds={editSelection.ids}
        userNames={editSelection.names}
        onComplete={() => {
          mutate();
        }}
      />
    </div>
  );
};

export default UsersListPage;
