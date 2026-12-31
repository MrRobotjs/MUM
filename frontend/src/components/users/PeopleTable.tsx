import { Fragment, useMemo, useState, type ReactNode } from 'react';
import type { RowSelectionState } from '@tanstack/react-table';
import { useNavigate } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faChevronDown, faChevronRight, faCircleInfo, faEllipsis, faPenToSquare, faUser } from '@fortawesome/free-solid-svg-icons';
import { createAppColumnHelper, useAppTable } from '../table/DataTable';
import { Pagination } from '../common/Pagination';
import { RoleBadge, ServiceBadge } from '../common/Badge';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../ui/dropdown-menu';
import { Skeleton } from '../ui/skeleton';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../ui/table';
import { PendingBadge } from './PendingBadge';
import { PersonServersPanel, ServerBadge, ServerStack } from './PersonServers';
import { ServerDataDialog } from './ServerDataDialog';
import { UserAvatar } from './UserAvatar';
import { useAuth } from '../../contexts/AuthContext';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { serviceLabel } from '../../hooks/useBadgeCatalog';
import { watchTimeText } from '../../lib/identityPlayTotals';
import { playName, signInWith, type PeopleColumn } from '../../lib/peopleColumns';
import type { PersonServer } from '../../lib/personServers';
import type { SelectionModifiers, UserRow } from '../../lib/userRow';
import { buildUserProfilePath } from '../../router/appLinks';
import { cn } from '@/lib/utils';

// The People table: one row per person, which opens to a line for each of
// their server accounts in the same columns. The page picks the columns; Roles
// and Added give way first where the table is narrow, then how they sign in.

type ColumnId = 'select' | 'person' | PeopleColumn | 'actions';
type ColumnDef = {
  id: ColumnId;
  header: ReactNode;
  className?: string;
  skeleton: ReactNode;
  cell: (person: UserRow) => ReactNode;
  /** The same column on a server account's line. */
  account?: (server: PersonServer) => ReactNode;
};

const columnHelper = createAppColumnHelper<UserRow>();
// Measured on the table itself, as the menu beside it opens and closes.
const wideOnly = 'hidden @min-[70rem]:table-cell';
const mediumOnly = 'hidden @min-[53rem]:table-cell';

const personName = (person: UserRow) => person.display_name || person.username || 'Unnamed person';

/** How many libraries an account has, in words. */
const libraryCount = (server: PersonServer) =>
  server.has_all_libraries ? 'All libraries' : server.libraries.length === 0 ? 'No libraries' : `${server.libraries.length} ${server.libraries.length === 1 ? 'library' : 'libraries'}`;

/** A value with a quieter line under it. */
const TwoLines = ({ main, under, title }: { main: ReactNode; under?: ReactNode; title?: string }) => (
  <div className="min-w-0">
    <div className="max-w-48 truncate" title={title ?? (typeof main === 'string' ? main : undefined)}>{main}</div>
    {under ? <div className="max-w-48 truncate text-xs text-muted-foreground" title={typeof under === 'string' ? under : undefined}>{under}</div> : null}
  </div>
);

type PeopleTableProps = {
  people: UserRow[];
  loading?: boolean;
  /** The columns shown between the person and the row's menu. */
  columns: readonly PeopleColumn[];
  currentPage?: number;
  totalPages?: number;
  onPageChange?: (page: number) => void;
  selectedUserIds?: Set<string>;
  onToggleSelection?: (userId: string, modifiers?: SelectionModifiers) => void;
  onToggleSelectAll?: () => void;
  selectAllState?: 'none' | 'some' | 'all';
  onEdit?: (userId: string) => void;
};

export const PeopleTable = ({ people, loading, columns, currentPage = 1, totalPages = 1, onPageChange, selectedUserIds = new Set(), onToggleSelection, onToggleSelectAll, selectAllState = 'none', onEdit }: PeopleTableProps) => {
  const { formatTimestamp, formatRelative } = useAccountDisplay();
  const navigate = useNavigate();
  const { isAdministrator } = useAuth();
  const [serverDataUuid, setServerDataUuid] = useState<string | null>(null);
  // People whose rows are open to one line per server, and whose servers panel is open.
  const [openPeople, setOpenPeople] = useState<Set<string>>(new Set());
  const [panelPerson, setPanelPerson] = useState<UserRow | null>(null);
  const togglePerson = (uuid: string) => setOpenPeople((current) => {
    const next = new Set(current);
    if (next.has(uuid)) next.delete(uuid); else next.add(uuid);
    return next;
  });
  const openProfile = (uuid: string) => navigate({ to: buildUserProfilePath({ uuid }), state: { userUuid: uuid } });

  const handleRowClick = (event: React.MouseEvent, person: UserRow) => {
    if (onToggleSelection) onToggleSelection(person.uuid, { shiftKey: event.shiftKey, ctrlKey: event.ctrlKey, metaKey: event.metaKey, source: 'row' });
    else void openProfile(person.uuid);
  };

  const day = (value?: string | null) => formatTimestamp(value, 'date', '—');
  const lastStreamed = (row: { last_streamed_at?: string | null; last_played?: { title: string; parent_title: string | null } | null }) => row.last_streamed_at
    ? <TwoLines main={formatRelative(row.last_streamed_at)} title={formatTimestamp(row.last_streamed_at)} under={row.last_played ? playName(row.last_played) : undefined} />
    : <span className="text-muted-foreground">Never</span>;

  const allColumns: ColumnDef[] = [
    { id: 'select', className: 'w-10', skeleton: <Skeleton className="h-4 w-4" />,
      header: <Checkbox
        checked={selectAllState === 'all' ? true : selectAllState === 'some' ? 'indeterminate' : false}
        onCheckedChange={onToggleSelectAll}
        aria-label={selectAllState === 'all' ? 'Deselect everyone' : 'Select everyone'}
      />,
      cell: (person) => <Checkbox
        checked={selectedUserIds.has(person.uuid)}
        aria-label={`Select ${personName(person)}`}
        onClick={(event) => {
          event.stopPropagation();
          onToggleSelection?.(person.uuid, { shiftKey: event.shiftKey, ctrlKey: event.ctrlKey, metaKey: event.metaKey, source: 'checkbox' });
        }}
      /> },
    { id: 'person', header: 'Person', skeleton: <div className="flex items-center gap-3"><Skeleton className="size-8 rounded-full" /><Skeleton className="h-4 w-32" /></div>,
      cell: (person) => {
        const open = openPeople.has(person.uuid), hasServers = (person.servers?.length ?? 0) > 0;
        return <div className="flex min-w-0 items-center gap-3">
          <Button type="button" variant="ghost" size="icon-sm" className={cn('shrink-0 text-muted-foreground', !hasServers && 'invisible')} aria-expanded={open}
            aria-label={`${open ? 'Hide' : 'Show'} ${personName(person)}'s servers`} onClick={(event) => { event.stopPropagation(); togglePerson(person.uuid); }}>
            <FontAwesomeIcon icon={open ? faChevronDown : faChevronRight} className="size-3" />
          </Button>
          <UserAvatar user={person} />
          <div className="min-w-0 max-w-28 @min-[34rem]:max-w-40 @min-[70rem]:max-w-56">
            <div className="flex items-center gap-2">
              <a href={buildUserProfilePath(person)} className="truncate font-medium text-foreground hover:underline" title={personName(person)} onClick={(event) => event.stopPropagation()}>{personName(person)}</a>
              <PendingBadge account={person} />
            </div>
            <div className="truncate text-xs text-muted-foreground">{person.external_email ?? person.email ?? 'No email'}</div>
          </div>
        </div>;
      },
      // Lined up with the person's picture, past the open/close button.
      account: (server) => <div className="flex min-w-0 items-center gap-3 pl-11">
        <UserAvatar user={{ avatar_url: server.avatar_url, display_name: server.username, user_type: 'service', service_type: server.service_type }} />
        <a href={buildUserProfilePath({ uuid: server.uuid })} className="max-w-45 truncate text-foreground hover:underline" title={server.username} onClick={(event) => event.stopPropagation()}>{server.username || 'Unnamed account'}</a>
        <PendingBadge account={server} />
      </div> },
    { id: 'servers', header: 'Servers', skeleton: <Skeleton className="h-8 w-28 rounded-full" />,
      cell: (person) => person.servers?.length
        ? <ServerStack servers={person.servers} label={`Show ${personName(person)}'s servers`} onOpen={() => setPanelPerson(person)} />
        : <span className="text-muted-foreground">None</span>,
      account: (server) => <div className="space-y-1">
        <ServerBadge server={server} label={server.server_nickname} />
        <div className="text-xs text-muted-foreground" title={server.libraries.join(', ')}>{libraryCount(server)}</div>
      </div> },
    { id: 'roles', header: 'Roles', className: wideOnly, skeleton: <Skeleton className="h-6 w-20" />,
      cell: (person) => person.roles.length
        ? <div className="flex max-w-56 flex-wrap gap-1">{person.roles.map((role) => <RoleBadge key={role.id} role={role} kind={role.administrator ? 'admin' : 'user'} />)}</div>
        : <span className="text-muted-foreground">None</span>,
      account: (server) => <div className="flex max-w-56 flex-wrap gap-1">{server.badges.map((badge) => <ServiceBadge key={badge.badge} badge={badge} />)}</div> },
    { id: 'signIn', header: 'MUM sign-in', className: mediumOnly, skeleton: <Skeleton className="h-4 w-24" />,
      cell: (person) => <TwoLines main={signInWith(person.user_type === 'service' ? undefined : person.username, (person.servers ?? []).map((server) => serviceLabel(server.service_type)))}
        under={person.mum_last_login_at ? <span title={formatTimestamp(person.mum_last_login_at)}>{formatRelative(person.mum_last_login_at)}</span> : 'Never signed in'} /> },
    { id: 'lastStreamed', header: 'Last streamed', skeleton: <Skeleton className="h-4 w-28" />, cell: lastStreamed, account: lastStreamed },
    { id: 'added', header: 'Added', className: `${wideOnly} whitespace-nowrap`, skeleton: <Skeleton className="h-4 w-20" />, cell: (person) => day(person.created_at), account: (server) => day(server.service_join_date) },
    { id: 'totalPlays', header: 'Total plays', className: 'whitespace-nowrap', skeleton: <Skeleton className="h-4 w-12" />, cell: (person) => person.plays?.toLocaleString() ?? '—' },
    { id: 'watchTime', header: 'Watch time', className: 'whitespace-nowrap', skeleton: <Skeleton className="h-4 w-16" />, cell: (person) => watchTimeText(person.watch_seconds) },
    { id: 'lastKnownIp', header: 'Last known IP', className: 'whitespace-nowrap', skeleton: <Skeleton className="h-4 w-24" />, cell: (person) => <span className="font-mono text-xs">{person.last_ip ?? '—'}</span> },
    { id: 'actions', header: null, className: 'w-10 text-right', skeleton: <Skeleton className="ml-auto h-8 w-8" />,
      cell: (person) => <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" variant="ghost" size="icon-sm" aria-label={`More for ${personName(person)}`} title="More" onClick={(event) => event.stopPropagation()}><FontAwesomeIcon icon={faEllipsis} /></Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" onClick={(event) => event.stopPropagation()}>
          <DropdownMenuItem onSelect={() => void openProfile(person.uuid)}><FontAwesomeIcon icon={faUser} />View profile</DropdownMenuItem>
          {onEdit && <DropdownMenuItem onSelect={() => onEdit(person.uuid)}><FontAwesomeIcon icon={faPenToSquare} />Edit</DropdownMenuItem>}
          {isAdministrator && <DropdownMenuItem onSelect={() => setServerDataUuid(person.uuid)}><FontAwesomeIcon icon={faCircleInfo} />Show Server Data</DropdownMenuItem>}
        </DropdownMenuContent>
      </DropdownMenu> },
  ];
  const shown = allColumns.filter((column) => column.id === 'person' || column.id === 'actions' || (column.id === 'select' ? Boolean(onToggleSelection) : columns.includes(column.id)));
  const rowSelection = useMemo<RowSelectionState>(() => Object.fromEntries([...selectedUserIds].map((id) => [id, true])), [selectedUserIds]);
  const table = useAppTable({
    columns: shown.map((column) => columnHelper.display({ id: column.id, header: () => column.header, cell: ({ row }) => column.cell(row.original), meta: { headClassName: column.className, cellClassName: column.className } })),
    data: people, getRowId: (person) => person.uuid, state: { rowSelection },
  });

  return (
    <div className="@container overflow-x-auto rounded-xl border shadow-sm">
      <Table className="bg-surface">
        <TableHeader>
          {table.getHeaderGroups().map((group) => <TableRow key={group.id}>
            {group.headers.map((header) => <TableHead key={header.id} className={header.column.columnDef.meta?.headClassName}><table.FlexRender header={header} /></TableHead>)}
          </TableRow>)}
        </TableHeader>
        <TableBody className="cursor-pointer">
          {loading ? Array.from({ length: 5 }).map((_, index) => <TableRow key={index}>
            {shown.map((column) => <TableCell key={column.id} className={column.className}>{column.skeleton}</TableCell>)}
          </TableRow>) : <>
            {table.getRowModel().rows.map((row) => <Fragment key={row.id}>
              <TableRow className={cn('group', row.getIsSelected() && 'bg-primary/10')} onClick={(event) => handleRowClick(event, row.original)}>
                {row.getVisibleCells().map((cell) => <TableCell key={cell.id} className={cell.column.columnDef.meta?.cellClassName}><table.FlexRender cell={cell} /></TableCell>)}
              </TableRow>
              {openPeople.has(row.original.uuid) && (row.original.servers ?? []).map((server) => (
                <TableRow key={server.uuid} className="cursor-default bg-muted/20 hover:bg-muted/30">
                  {shown.map((column) => <TableCell key={column.id} className={column.className}>{column.account?.(server)}</TableCell>)}
                </TableRow>
              ))}
            </Fragment>)}
            {people.length === 0 && <TableRow>
              <TableCell colSpan={shown.length} className="py-12 text-center text-sm text-muted-foreground">No people match the current filters.</TableCell>
            </TableRow>}
          </>}
        </TableBody>
      </Table>

      {onPageChange && totalPages > 1 && (
        <div className="border-t">
          <Pagination currentPage={currentPage} totalPages={totalPages} onPageChange={onPageChange} loading={loading} />
        </div>
      )}
      {panelPerson && (
        <PersonServersPanel person={panelPerson.uuid} name={personName(panelPerson)} servers={panelPerson.servers ?? []} open onOpenChange={(open) => { if (!open) setPanelPerson(null); }} />
      )}
      <ServerDataDialog open={Boolean(serverDataUuid)} onClose={() => setServerDataUuid(null)} userUuid={serverDataUuid} />
    </div>
  );
};

export default PeopleTable;
