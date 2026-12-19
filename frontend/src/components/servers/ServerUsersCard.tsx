import { appPaths, appLinks } from '../../router/appLinks';
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import useSWR from 'swr';
import { Link, useNavigate } from '@tanstack/react-router';
import type { PaginationState, SortingState } from '@tanstack/react-table';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faUsers, faRotate, faFileImport, faMagnifyingGlass, faChevronLeft, faChevronRight, faTableCellsLarge, faTableList, faPenToSquare, faUserClock, faXmark } from '@fortawesome/free-solid-svg-icons';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/spinner';
import { Checkbox } from '@/components/ui/checkbox';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useAuth } from '../../contexts/AuthContext';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { getAuthSnapshot, subscribeToAuthStore } from '../../store/authStore';
import { fetchServerAccounts, serverAccountPageSizes, serverAccountSort, type ServerAccount, type ServerAccountColumn, type ServerAccountPageSize } from '../../lib/serverAccounts';
import { importsHistory, playHistorySummary, readPlayHistory, startPlayHistoryImport, type PlayHistoryStatus } from '../../lib/playHistory';
import { watchTime } from '../../lib/identityPlayTotals';
import type { TimelineRecords } from '../../lib/identityTimeline';
import { TabHeading } from '../users/AccountSettings';
import { AvatarName } from '../users/AccountAvatar';
import { UserCard } from '../users/UserCard';
import { EditUsersModal } from '../users/EditUsersModal';
import { PurgeUsersModal } from '../users/PurgeUsersModal';
import type { SelectionModifiers } from '../users/UsersTable';
import { nextUserSelection } from '../../lib/userSelection';
import { useActivityCurrent } from '../../hooks/useActivityHistory';
import { userNowPlaying } from '../../lib/userNowPlaying';
import { LastPlayed } from './LastPlayed';
import { applyUpdater, createAppColumnHelper, useAppTable, useRememberedColumns } from '../table/DataTable';

// A server's Users page: its accounts with their
// activity on this server only, for the chosen records, with search, sorting,
// paging, a column menu, user sync and history import. Users can be selected
// and edited together; the selection stays while paging and searching. Plex servers
// also have Purge, limited to this server. TanStack Table holds
// the sorting, paging and column state; the server searches, sorts and pages.

type Column = ServerAccountColumn;
const columnLabels: Record<Column, string> = { user: 'User', username: 'Username', email: 'Email', lastStreamed: 'Last Streamed', lastPlayed: 'Last Played',
  lastIp: 'Last Known IP', lastPlatform: 'Last Platform', lastPlayer: 'Last Player', plays: 'Plays', watch: 'Watch Time', libraries: 'Libraries', expires: 'Access Expires' };
const allColumns = Object.keys(columnLabels) as Column[];
// Columns only MUM's own recordings fill.
const mumOnly: readonly Column[] = ['lastIp', 'lastPlatform', 'lastPlayer', 'watch'];
// Each column's first click sorts the way people usually want it: names A–Z,
// times and counts newest or highest first, expiry soonest first.
const descFirst: readonly Column[] = ['lastStreamed', 'plays', 'watch', 'libraries'];
const pageSizeKey = 'mum.server-users.page-size';
const readPageSize = (): ServerAccountPageSize => {
  try {
    const value = Number(localStorage.getItem(pageSizeKey));
    return serverAccountPageSizes.find(size => size === value) ?? 25;
  } catch { return 25; }
};

const recordsLabels: Record<TimelineRecords, string> = { all: 'All plays', mum: 'Recorded by MUM', server: 'From server history' };

const columnHelper = createAppColumnHelper<ServerAccount>();
const noAccounts: ServerAccount[] = [];

export function ServerUsersCard({ serverId, serverSlug, serviceType, onSync, syncing, syncDisabled }: {
  serverId: number; serverSlug: string; serviceType: string; onSync: () => void; syncing: boolean; syncDisabled: boolean;
}) {
  const { user, isAdministrator } = useAuth();
  const navigate = useNavigate();
  const session = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot, getAuthSnapshot);
  const { formatTimestamp, formatRelative, current: display } = useAccountDisplay();
  const [records, setRecords] = useState<TimelineRecords>('all');
  const [typed, setTyped] = useState('');
  const [view, setView] = useState<'table' | 'cards'>(() => {
    try { return localStorage.getItem('mum.server-users.view') === 'table' ? 'table' : 'cards'; }
    catch { return 'cards'; }
  });
  const [editUser, setEditUser] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [purging, setPurging] = useState(false);
  // Selected users, kept across pages and searches, with the names they had
  // when selected so the edit dialog can name users from other pages.
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [anchor, setAnchor] = useState<string | null>(null);
  const [names, setNames] = useState<Record<string, string>>({});
  const editUserIds = useMemo(() => editUser ? new Set([editUser]) : selected, [editUser, selected]);
  const activity = useActivityCurrent('all', undefined, undefined, view === 'cards' && isAdministrator);
  const [search, setSearch] = useState('');
  const [sorting, setSorting] = useState<SortingState>([{ id: 'user', desc: false }]);
  const [pagination, setPagination] = useState<PaginationState>(() => ({ pageIndex: 0, pageSize: readPageSize() }));
  const [columnVisibility, onColumnVisibilityChange] = useRememberedColumns('mum.server-users.columns', undefined, ['user']);
  const [importStatus, setImportStatus] = useState<PlayHistoryStatus | null>(null);
  const [importError, setImportError] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);
  const firstPage = () => setPagination(current => current.pageIndex === 0 ? current : { ...current, pageIndex: 0 });

  // Search as you type, once typing pauses.
  useEffect(() => {
    const timer = window.setTimeout(() => { setSearch(typed); firstPage(); }, 300);
    return () => window.clearTimeout(timer);
  }, [typed]);

  const sort = serverAccountSort(sorting[0]);
  const pageSize = serverAccountPageSizes.find(size => size === pagination.pageSize) ?? 25;
  const key = isAdministrator && user?.uuid && session.accessToken ? ['server-accounts', user.uuid, session.accessToken, serverId, records, search, sort, pagination.pageIndex + 1, pageSize] as const : null;
  const { data, error, isLoading, mutate } = useSWR(key, ([, , , id, r, s, o, p, n]) => fetchServerAccounts(id, { records: r, search: s, sort: o, page: p, pageSize: n }), { keepPreviousData: true });

  // A finished user sync changes the list: read it again.
  const wasSyncing = useRef(syncing);
  useEffect(() => {
    if (wasSyncing.current && !syncing) void mutate();
    wasSyncing.current = syncing;
  }, [syncing, mutate]);

  // A running import is checked every 2 seconds until it ends.
  useEffect(() => {
    if (importStatus?.state !== 'running') return;
    const timer = window.setInterval(() => {
      readPlayHistory(serverId).then(status => {
        setImportStatus(status);
        if (status.state !== 'running') void mutate();
      }).catch(() => setImportError('Couldn’t read the import’s progress.'));
    }, 2000);
    return () => window.clearInterval(timer);
  }, [importStatus?.state, serverId, mutate]);

  const pageIds = useMemo(() => (data?.items ?? []).map(account => account.uuid), [data]);
  const remember = (ids: readonly string[]) => setNames(current => {
    const next = { ...current };
    for (const account of data?.items ?? []) if (ids.includes(account.uuid)) next[account.uuid] = account.username;
    return next;
  });
  const toggle = (id: string, modifiers?: SelectionModifiers) => {
    setSelected(current => nextUserSelection(current, id, pageIds, anchor, Boolean(modifiers?.shiftKey)));
    setAnchor(id);
    remember(pageIds);
  };
  const pageSelected = pageIds.filter(id => selected.has(id)).length;
  const pageState: boolean | 'indeterminate' = pageIds.length > 0 && pageSelected === pageIds.length ? true : pageSelected > 0 ? 'indeterminate' : false;
  const togglePage = () => {
    setSelected(current => {
      const next = new Set(current);
      if (pageState === true) for (const id of pageIds) next.delete(id);
      else for (const id of pageIds) next.add(id);
      return next;
    });
    remember(pageIds);
  };
  const clearSelection = () => { setSelected(new Set()); setAnchor(null); };

  const live = data?.live ?? ['plex', 'jellyfin', 'emby', 'tofa'].includes(serviceType);
  // Columns the chosen records can't fill are left out of the table.
  const mumColumns = live && records !== 'server';
  const startImport = async () => {
    setImporting(true);
    setImportError(null);
    try {
      await startPlayHistoryImport(serverId);
      setImportStatus(await readPlayHistory(serverId));
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'The import couldn’t start.');
    } finally {
      setImporting(false);
    }
  };

  const columns = useMemo(() => {
    const watch = (seconds: number | null) => seconds === null ? '—' : watchTime(String(seconds)).map(([value, unit]) => `${value} ${unit}`).join(' ');
    const cell = (column: Column, account: ServerAccount) => {
      switch (column) {
        case 'user': return <Link {...(account.username && account.username !== '.' && account.username !== '..' ? {...appLinks.serverUser(serverSlug, account.username), search: account.duplicate_username ? {id: account.uuid} : {}} : appLinks.user(account.uuid))} className="account-profile-link font-medium">
          <AvatarName key={account.uuid} url={account.avatar_url} name={account.username || 'Unnamed account'} />
          {account.duplicate_username && <span className="ml-2 text-xs text-muted-foreground">ID: {account.uuid}</span>}
        </Link>;
        case 'username': return account.username || '—';
        case 'email': return account.email ?? '—';
        case 'lastStreamed': return account.last_streamed_at ? <span title={formatTimestamp(account.last_streamed_at)}>{formatRelative(account.last_streamed_at)}</span> : '—';
        case 'lastPlayed': return account.last_played ? <LastPlayed serverId={serverId} play={account.last_played} /> : '—';
        case 'lastIp': return <span className="font-mono">{account.last_ip ?? '—'}</span>;
        case 'lastPlatform': return account.last_platform ?? '—';
        case 'lastPlayer': return account.last_player ?? '—';
        case 'plays': return account.plays.toLocaleString();
        case 'watch': return watch(account.watch_seconds);
        case 'libraries': return <span title={account.libraries.join(', ')}>{!account.library_policy_known ? 'Library access unavailable' : account.has_all_libraries ? 'All libraries' : `${account.libraries.length} selected`}</span>;
        case 'expires': return account.access_expires_at ? formatTimestamp(account.access_expires_at, 'date') : 'Never';
      }
    };
    // The accessor value is only sorting's bookkeeping: the server sorts.
    return allColumns.filter(id => mumColumns || !mumOnly.includes(id)).map(id => columnHelper.accessor(account => account.uuid, {
      id, header: columnLabels[id], cell: info => cell(id, info.row.original), sortDescFirst: descFirst.includes(id), enableHiding: id !== 'user',
      meta: { label: columnLabels[id], cellClassName: id === 'user' || id === 'lastPlayed' ? 'account-history-title' : 'whitespace-nowrap' },
    }));
  }, [serverId, serverSlug, formatTimestamp, formatRelative, mumColumns]);

  const table = useAppTable({
    columns, data: (data?.items as ServerAccount[] | undefined) ?? noAccounts, getRowId: account => account.uuid,
    manualSorting: true, manualPagination: true, enableMultiSort: false, enableSortingRemoval: false, rowCount: data?.total_items ?? 0,
    state: { sorting, pagination, columnVisibility },
    onSortingChange: updater => { setSorting(current => applyUpdater(updater, current)); firstPage(); },
    onPaginationChange: updater => setPagination(current => {
      const next = applyUpdater(updater, current);
      if (next.pageSize === current.pageSize) return next;
      try { localStorage.setItem(pageSizeKey, String(next.pageSize)); } catch { /* not remembered */ }
      return { pageIndex: 0, pageSize: next.pageSize };
    }),
    onColumnVisibilityChange,
  });
  const total = data?.total_items ?? 0;
  const nowPlaying = useMemo(() => userNowPlaying(activity.page, (data?.items ?? []).map(account => ({ uuid: account.uuid, server_id: serverId, server_nickname: data?.server_name }))), [activity.page, data, serverId]);

  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <TabHeading icon={faUsers} title="Users" description={data ? `${total.toLocaleString()} user${total === 1 ? '' : 's'} on ${data.server_name}` : 'Accounts on this server'} />
          <div className="flex flex-wrap items-center gap-2">
            {live && <Select value={records} onValueChange={(value: TimelineRecords) => { setRecords(value); firstPage(); }}>
              <SelectTrigger className="w-56" aria-label="Records"><SelectValue /></SelectTrigger>
              <SelectContent>{(Object.keys(recordsLabels) as TimelineRecords[]).map(r => <SelectItem key={r} value={r}>{recordsLabels[r]}</SelectItem>)}</SelectContent>
            </Select>}
            <Button variant="outline" size="sm" onClick={onSync} disabled={syncDisabled || syncing}>
              {syncing ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faRotate} />}{syncing ? 'Syncing…' : 'Sync users'}
            </Button>
            {importsHistory(serviceType) && <Button variant="outline" size="sm" onClick={() => void startImport()} disabled={importing || importStatus?.state === 'running'}>
              {importStatus?.state === 'running' ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faFileImport} />}Import history
            </Button>}
            {serviceType === 'plex' && <Button variant="outline" size="sm" className="text-amber-600 dark:text-amber-400" onClick={() => setPurging(true)} disabled={!data}>
              <FontAwesomeIcon icon={faUserClock} />Purge
            </Button>}
            {view === 'table' && <table.AppTable><table.ColumnsMenu /></table.AppTable>}
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex max-w-md items-center gap-2">
          <div className="relative min-w-0 flex-1">
          <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input value={typed} onChange={e => setTyped(e.target.value)} placeholder="Search username or email" className="pl-9" maxLength={200} aria-label="Search users" />
          </div>
          <Button variant="outline" size="icon" aria-label={view === 'table' ? 'Show cards' : 'Show table'} title={view === 'table' ? 'Show cards' : 'Show table'} onClick={() => setView(current => {
            const next = current === 'table' ? 'cards' : 'table';
            try { localStorage.setItem('mum.server-users.view', next); } catch { /* not remembered */ }
            return next;
          })}>
            <FontAwesomeIcon icon={view === 'table' ? faTableCellsLarge : faTableList} />
          </Button>
        </div>
        {view === 'cards' && <Select value={`${sorting[0]?.id ?? 'user'}:${sorting[0]?.desc ? 'desc' : 'asc'}`} onValueChange={value => {
          const [id, direction] = value.split(':');
          setSorting([{ id, desc: direction === 'desc' }]);
          firstPage();
        }}>
          <SelectTrigger className="w-56" aria-label="Sort users"><SelectValue /></SelectTrigger>
          <SelectContent>{allColumns.filter(id => mumColumns || !mumOnly.includes(id)).flatMap(id => [
            <SelectItem key={`${id}:asc`} value={`${id}:asc`}>{columnLabels[id]} ascending</SelectItem>,
            <SelectItem key={`${id}:desc`} value={`${id}:desc`}>{columnLabels[id]} descending</SelectItem>,
          ])}</SelectContent>
        </Select>}
        {importStatus && importsHistory(serviceType) && <p className="text-sm text-muted-foreground" role="status">{playHistorySummary(importStatus, serviceType, display?.display)}</p>}
        {importError && <p className="text-sm text-destructive" role="status">{importError}</p>}
        {selected.size > 0 && <div className="sticky top-0 z-1 flex flex-wrap items-center gap-2 rounded-lg border bg-surface-raised p-3">
          <Button onClick={() => { setEditUser(null); setEditing(true); }}>
            <FontAwesomeIcon icon={faPenToSquare} />Edit ({selected.size} selected)
          </Button>
          <Button variant="secondary" onClick={togglePage} disabled={pageIds.length === 0}>
            {pageState === true ? 'Deselect this page' : 'Select this page'}
          </Button>
          <Button variant="ghost" onClick={clearSelection}>
            <FontAwesomeIcon icon={faXmark} />Clear
          </Button>
        </div>}
        {error ? <div className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive">Failed to load users for this server.</div>
          : isLoading && !data ? <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading users...</div>
          : data && data.items.length > 0 ? <>
            {view === 'cards' ? <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
              {data.items.map(account => <UserCard key={account.uuid} user={{
                uuid: account.uuid, username: account.username, external_email: account.email ?? undefined,
                user_type: 'service', is_active: account.is_active, access_state: account.access_state, avatar_url: account.avatar_url,
                roles: [...account.roles], badges: [...account.badges], linked_service_count: 0,
                server_id: serverId, server_nickname: data.server_name, service_type: serviceType,
                libraries: [...account.libraries], has_all_libraries: account.has_all_libraries,
                library_policy_known: account.library_policy_known, access_expires_at: account.access_expires_at,
                last_streamed_at: account.last_streamed_at, created_at: account.created_at, service_join_date: account.service_join_date,
                mum_last_login_at: account.mum_last_login_at, notes: account.notes, linked_accounts: [...account.linked_accounts],
                linked_local_user: account.linked_profile ? { uuid: account.linked_profile.uuid, username: account.linked_profile.name, display_name: account.linked_profile.display_name } : null,
              }} isSelected={selected.has(account.uuid)} onToggleSelection={toggle} nowPlaying={nowPlaying.get(account.uuid) ?? null} onEdit={id => { setEditUser(id); setEditing(true); }} onLibraryChanged={() => void mutate()} onOpenProfile={() => {
                if (account.username && account.username !== '.' && account.username !== '..') {
                  void navigate({ ...appLinks.serverUser(serverSlug, account.username), search: account.duplicate_username ? { id: account.uuid } : {} });
                } else void navigate(appLinks.user(account.uuid));
              }} />)}
            </div> : <div className="overflow-x-auto rounded-xl border shadow-sm">
              <Table>
                <TableHeader>
                  {table.getHeaderGroups().map(group => <TableRow key={group.id}>
                    <TableHead className="w-12"><Checkbox checked={pageState} onCheckedChange={togglePage} aria-label={pageState === true ? 'Deselect this page' : 'Select this page'} /></TableHead>
                    {group.headers.map(h => <table.AppHeader key={h.id} header={h}>{header => {
                      const sorted = header.column.getIsSorted();
                      return <TableHead className="whitespace-nowrap" aria-sort={sorted === 'asc' ? 'ascending' : sorted === 'desc' ? 'descending' : undefined}><header.SortButton /></TableHead>;
                    }}</table.AppHeader>)}
                  </TableRow>)}
                </TableHeader>
                <TableBody>
                  {table.getRowModel().rows.map(row => <TableRow key={row.id} data-state={selected.has(row.id) ? 'selected' : undefined}>
                    <TableCell className="w-12"><Checkbox checked={selected.has(row.id)} aria-label={`Select ${row.original.username || 'this user'}`}
                      onClick={e => { e.preventDefault(); toggle(row.id, { shiftKey: e.shiftKey, source: 'checkbox' }); }} /></TableCell>
                    {row.getVisibleCells().map(cell => <TableCell key={cell.id} className={cell.column.columnDef.meta?.cellClassName}>
                      <table.FlexRender cell={cell} />
                    </TableCell>)}
                  </TableRow>)}
                </TableBody>
              </Table>
            </div>}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-2 text-sm text-muted-foreground">
                Show
                <Select value={String(pageSize)} onValueChange={value => table.setPageSize(serverAccountPageSizes.find(s => String(s) === value) ?? 25)}>
                  <SelectTrigger className="w-20" size="sm" aria-label="Users per page"><SelectValue /></SelectTrigger>
                  <SelectContent>{serverAccountPageSizes.map(size => <SelectItem key={size} value={String(size)}>{size}</SelectItem>)}</SelectContent>
                </Select>
                users per page
              </div>
              {table.getPageCount() > 1 && <div className="flex items-center gap-3">
                <Button variant="outline" size="sm" disabled={!table.getCanPreviousPage()} onClick={() => table.previousPage()}><FontAwesomeIcon icon={faChevronLeft} />Previous</Button>
                <span className="text-sm text-muted-foreground">Page {pagination.pageIndex + 1} of {table.getPageCount()}</span>
                <Button variant="outline" size="sm" disabled={!table.getCanNextPage()} onClick={() => table.nextPage()}>Next<FontAwesomeIcon icon={faChevronRight} /></Button>
              </div>}
            </div>
          </>
          : <div className="rounded-lg border bg-muted/20 p-6 text-center text-sm text-muted-foreground">{search ? 'No users match this search.' : 'No service users found for this server.'}</div>}
      </CardContent>
      {editing && <EditUsersModal isOpen onClose={() => { setEditing(false); setEditUser(null); }} selectedUserIds={editUserIds}
        userNames={{ ...names, ...Object.fromEntries((data?.items ?? []).map(account => [account.uuid, account.username])) }} onComplete={() => void mutate()} />}
      {purging && data && <PurgeUsersModal server={{ id: serverId, name: data.server_name }} onClose={() => setPurging(false)}
        onPurgeComplete={() => { clearSelection(); void mutate(); }} />}
    </Card>
  );
}
