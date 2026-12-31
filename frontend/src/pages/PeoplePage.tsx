import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { expandPersonSelection } from '../lib/personServers';
import { PeopleTable, UserCardsGrid, PageHeader } from '../components';
import { UserDisplaySettingsModal } from '../components/users/UserDisplaySettingsModal';
import { EditUsersModal } from '../components/users/EditUsersModal';
import { nextUserSelection } from '../lib/userSelection';
import { AddPersonDialog } from '../components/users/AddPersonDialog';
import { PeopleReviewButton, PeopleReviewDialog } from '../components/users/PeopleReview';
import { EditOperationsClient, editOutcomeMessage, runEditOperation } from '../lib/editOperations';
import { useUsersPaginated } from '../hooks/useUsersPaginated';
import { useUserServers } from '../hooks/useUserServers';
import { serverColorStyle } from '../lib/serverColor';
import { useRoles } from '../hooks/useRoles';
import { useBadgeCatalog, serviceLabel } from '../hooks/useBadgeCatalog';
import { badgeFilterGroups, badgeFilterValue, parseBadgeFilter } from '../lib/serviceBadges';
import { accountTypeChoices, countPeopleFilters, discordChoices, peopleFiltersLabel, signedInChoices } from '../lib/peopleFilters';
import { extraPeopleColumns, peopleColumns, type PeopleColumn } from '../lib/peopleColumns';
import { useListView } from '../components/common/ViewSwitch';
import { ViewButtons } from '../components/common/ViewButtons';
import { useRememberedColumns } from '../components/table/DataTable';
import { useAuth } from '../contexts/AuthContext';
import { useSubscriptionsFeature } from '../hooks/usePlans';
import { showSubscriptions, shownMessage } from '../lib/planMembers';
import { useAlerts } from '../contexts/AlertContext';
import { Button } from '../components/ui/button';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectLabel,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../components/ui/select';
import { FilterDrawer } from '../components/ui/side-drawer';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuItem,
  DropdownMenuLabel,
} from '../components/ui/dropdown-menu';
import { Card, CardContent } from '../components/ui/card';
import { ServiceIcon } from '@/components/services/ServiceIcon';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faCog,
  faTableList,
  faTableCellsLarge,
  faFilter,
  faSort,
  faListOl,
  faServer,
  faUserTag,
  faTags,
  faIdCard,
  faRightToBracket,
  faPenToSquare,
  faTrash,
  faSquare,
  faSquareCheck,
  faSquareMinus,
  faEllipsis,
  faUserPlus,
  faCreditCard,
  faEye,
  faEyeSlash,
} from '@fortawesome/free-solid-svg-icons';
import { faDiscord } from '@fortawesome/free-brands-svg-icons';
import type { SelectionModifiers } from '../lib/userRow';

export const PeoplePage = () => {
  const [view, setView] = useListView('mum.people.view');
  const [showReview, setShowReview] = useState(false);
  const [showDisplaySettingsModal, setShowDisplaySettingsModal] = useState(false);
  const [showAddUser, setShowAddUser] = useState(false);
  const [showEditModal, setShowEditModal] = useState(false);
  const [singleEditUserId, setSingleEditUserId] = useState<string | null>(null);
  const [showFilterDrawer, setShowFilterDrawer] = useState(false);
  const [selectionAnchorUserId, setSelectionAnchorUserId] = useState<string | null>(null);
  const { hasPermission } = useAuth();
  const canLink = hasPermission('link_accounts');
  const canDelete = hasPermission('delete_users');
  const canManageMembers = hasPermission('manage_members');
  const canChange = hasPermission('edit_users') || canLink || canDelete;
  const subscriptions = useSubscriptionsFeature();
  const canSelect = canChange || (subscriptions && canManageMembers);
  const { success, error } = useAlerts();

  // Selection state
  const [selectedUserIds, setSelectedUserIds] = useState<Set<string>>(new Set());
  const editUserIds = useMemo(() => singleEditUserId ? new Set([singleEditUserId]) : selectedUserIds, [singleEditUserId, selectedUserIds]);
  const [page, setPage] = useState(1);
  // The search box lives in the URL (?search=), so a refresh keeps it. Typing
  // replaces the history entry rather than adding one per keystroke.
  const navigate = useNavigate();
  const urlParams = useSearch({ from: '/admin/settings/people' });
  const urlSearch = urlParams.search ?? '';
  const [search, setSearch] = useState(urlSearch);
  const wrote = useRef({ value: urlSearch, pending: false });
  useEffect(() => {
    if (search === wrote.current.value) return;
    wrote.current = { value: search, pending: true };
    navigate({ to: '/admin/settings/people', search: (prev) => ({ ...prev, search: search || undefined }), replace: true });
  }, [search, navigate]);
  useEffect(() => {
    // The URL catching up to what was typed is not a change; anything else
    // (the People link, a pasted address) replaces the box once writes settle.
    if (urlSearch === wrote.current.value) { wrote.current.pending = false; return; }
    if (wrote.current.pending) return;
    wrote.current.value = urlSearch;
    setSearch(urlSearch);
  }, [urlSearch]);
  const [accountType, setAccountType] = useState('all');
  const [signedIn, setSignedIn] = useState('all');
  const [discord, setDiscord] = useState('all');
  const [role, setRole] = useState('');
  // The Badges page links here with a badge and server picked; they set the
  // filters once and leave the address, as filters are not kept in it.
  const [badge, setBadge] = useState(() => (urlParams.badge && parseBadgeFilter(urlParams.badge) ? urlParams.badge : ''));
  const [serverId, setServerId] = useState(() => (urlParams.server && /^[1-9][0-9]*$/.test(urlParams.server) ? urlParams.server : 'all'));
  useEffect(() => {
    if (urlParams.badge !== undefined || urlParams.server !== undefined) {
      navigate({ to: '/admin/settings/people', search: (prev) => ({ ...prev, badge: undefined, server: undefined }), replace: true });
    }
  }, [urlParams.badge, urlParams.server, navigate]);
  const [sort, setSort] = useState('username_asc');
  const [pageSize, setPageSize] = useState(50);

  const filters = useMemo(
    () => ({
      page,
      search,
      userType: 'mum',
      accountType: accountType === 'all' ? undefined : accountType,
      signedIn: signedIn === 'all' ? undefined : signedIn,
      discord: discord === 'all' ? undefined : discord,
      role: role || undefined,
      badge: badge || undefined,
      serverId,
      sort,
      pageSize,
      people: true
    }),
    [page, search, accountType, signedIn, discord, role, badge, serverId, sort, pageSize]
  );

  const { users, loading, error: fetchError, pagination, mutate } = useUsersPaginated(filters);
  // Bulk edits act on each account a ticked person stands for: their MUM account and every server account.
  const editSelection = useMemo(() => expandPersonSelection(users, editUserIds), [users, editUserIds]);
  const { servers: allServers } = useUserServers();
  const servers = useMemo(() => allServers.filter((server) => server.effective_active), [allServers]);
  const { roles } = useRoles();
  const { data: badgeCatalog } = useBadgeCatalog();
  const available = peopleColumns(hasPermission);
  const [columnVisibility, setColumnVisibility] = useRememberedColumns('mum.people.columns', undefined, [], extraPeopleColumns);
  const showsColumn = (id: PeopleColumn) => columnVisibility[id] !== false;

  useEffect(() => {
    setPage(1);
    setSelectedUserIds(new Set());
    setSelectionAnchorUserId(null);
  }, [search, accountType, signedIn, discord, role, badge, serverId, sort]);

  // Selection handlers
  const toggleUserSelection = (userId: string, modifiers?: SelectionModifiers) => {
    const order = users.map((u) => u.uuid);
    setSelectedUserIds((prev) => nextUserSelection(prev, userId, order, selectionAnchorUserId, Boolean(modifiers?.shiftKey)));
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

  // Confirm, delete, report. The server prepares and runs the
  // delete once and reports skipped users with a reason.
  const handleDeleteSelected = async () => {
    if (selectedUserIds.size === 0) return;
    const count = selectedUserIds.size;
    if (!confirm(`Are you sure you want to delete ${count} ${count === 1 ? 'person' : 'people'}? This action cannot be undone.`)) {
      return;
    }
    try {
      const receipt = await runEditOperation(new EditOperationsClient(), Array.from(selectedUserIds), { action: 'delete_users' });
      const problem = editOutcomeMessage([receipt]);
      if (problem) {
        error(`Delete completed with issues: ${problem}`);
      } else {
        const deleted = receipt.summary.deleted;
        success(`Deleted ${deleted} account${deleted !== 1 ? 's' : ''}.`);
      }
      setSelectedUserIds(new Set());
    } catch (err) {
      error(`Failed to delete people: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      mutate();
    }
  };

  const handleShowSubscriptions = async (shown: boolean) => {
    try {
      const change = await showSubscriptions(Array.from(selectedUserIds), shown);
      (change.kept.length && !change.changed.length ? error : success)(shownMessage(change, shown));
      setSelectedUserIds(new Set());
    } catch (err) {
      error(`Failed to ${shown ? 'show' : 'hide'} subscriptions: ${err instanceof Error ? err.message : 'Unknown error'}`);
    }
  };

  const headerActions = (
    <>
    {(canLink || canDelete) && <PeopleReviewButton onOpen={() => setShowReview(true)} />}
    {hasPermission('create_users') && (
      <Button size="sm" onClick={() => setShowAddUser(true)}>
        <FontAwesomeIcon icon={faUserPlus} />Add Person
      </Button>
    )}
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="sm" type="button" title="More options" aria-label="More options">
          <FontAwesomeIcon icon={faEllipsis} className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent className="w-56" align="end" collisionPadding={8}>
        {view === 'cards' ? (
          <DropdownMenuItem onSelect={() => setShowDisplaySettingsModal(true)}>
            <FontAwesomeIcon icon={faCog} fixedWidth />
            Display Settings
          </DropdownMenuItem>
        ) : (
          <>
            <DropdownMenuLabel>
              Table Columns
              <span className="block text-xs font-normal text-muted-foreground">Some hide when there is no room.</span>
            </DropdownMenuLabel>
            {available.map(({ id, label }) => (
              <DropdownMenuCheckboxItem
                key={id}
                checked={showsColumn(id)}
                onCheckedChange={(shown) => setColumnVisibility((current) => ({ ...current, [id]: shown === true }))}
                onSelect={(event) => event.preventDefault()}
              >
                {label}
              </DropdownMenuCheckboxItem>
            ))}
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
    </>
  );

  // The filters in the side panel; sort and page size sit next to the search box.
  const filterFields = {
    server: (
      <>
        <Label htmlFor="serverId">
          <FontAwesomeIcon icon={faServer} className="mr-2" />
          Server
        </Label>
        <Select value={serverId} onValueChange={setServerId}>
          <SelectTrigger id="serverId" className="w-full">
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
    accountType: (
      <>
        <Label htmlFor="accountType">
          <FontAwesomeIcon icon={faIdCard} className="mr-2" />
          Account type
        </Label>
        <Select value={accountType} onValueChange={setAccountType}>
          <SelectTrigger id="accountType" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {accountTypeChoices.map((choice) => <SelectItem key={choice.value} value={choice.value}>{choice.label}</SelectItem>)}
          </SelectContent>
        </Select>
        {accountTypeChoices.map((choice) => choice.value === accountType && choice.about ? <p key={choice.value} className="text-xs text-muted-foreground">{choice.about}</p> : null)}
      </>
    ),
    signedIn: (
      <>
        <Label htmlFor="signedIn">
          <FontAwesomeIcon icon={faRightToBracket} className="mr-2" />
          Signed in to MUM
        </Label>
        <Select value={signedIn} onValueChange={setSignedIn}>
          <SelectTrigger id="signedIn" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {signedInChoices.map((choice) => <SelectItem key={choice.value} value={choice.value}>{choice.label}</SelectItem>)}
          </SelectContent>
        </Select>
      </>
    ),
    discord: (
      <>
        <Label htmlFor="discord">
          <FontAwesomeIcon icon={faDiscord} className="mr-2" />
          Discord
        </Label>
        <Select value={discord} onValueChange={setDiscord}>
          <SelectTrigger id="discord" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {discordChoices.map((choice) => <SelectItem key={choice.value} value={choice.value}>{choice.label}</SelectItem>)}
          </SelectContent>
        </Select>
      </>
    ),
    role: (
      <>
        <Label htmlFor="role">
          <FontAwesomeIcon icon={faUserTag} className="mr-2" />
          Role
        </Label>
        <Select value={role || 'all'} onValueChange={(val) => setRole(val === 'all' ? '' : val)}>
          <SelectTrigger id="role" className="w-full">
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
          Badge
        </Label>
        <Select value={badge || 'all'} onValueChange={(val) => setBadge(val === 'all' ? '' : val)}>
          <SelectTrigger id="badge" className="w-full">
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
  };

  // Beside the search box on a phone, where the row of choices is full.
  const viewButtons = (className: string) => (
    <ViewButtons label="People view" className={className} view={view} onChange={(next) => setView(next === 'table' ? 'table' : 'cards')}
      views={[{ id: 'cards', label: 'Grid view', icon: faTableCellsLarge }, { id: 'table', label: 'Table view', icon: faTableList }]} />
  );

  const clearFilters = () => {
    setAccountType('all');
    setSignedIn('all');
    setDiscord('all');
    setRole('');
    setBadge('');
    setServerId('all');
  };
  const activeFilters = countPeopleFilters({ accountType, signedIn, role, badge, serverId, discord });
  const filtersLabel = peopleFiltersLabel(activeFilters);

  return (
    <div className="space-y-6">
      <PageHeader
        title={`People (${pagination?.total_items ?? 0})`}
        description="Everyone with a MUM account, and the servers they use"
        actions={headerActions}
      />

      {/* Search, sort, page size and the filter panel */}
      <Card className="mb-6">
        <CardContent className="flex flex-col gap-2 xl:flex-row">
          <div className="flex gap-2 xl:flex-1">
            <Input
              type="text"
              aria-label="Search people"
              placeholder="Search by name, email or notes..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="min-w-0 flex-1"
            />
            {viewButtons('sm:hidden')}
          </div>
          <div className="flex gap-2">
            <Select value={sort} onValueChange={setSort}>
              <SelectTrigger aria-label="Sort by" className="min-w-0 flex-1 justify-start sm:w-52 sm:flex-initial [&>svg:last-child]:ml-auto">
                <span className="hidden text-muted-foreground sm:inline-flex"><FontAwesomeIcon icon={faSort} /></span>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="username_asc">Name (A-Z)</SelectItem>
                <SelectItem value="username_desc">Name (Z-A)</SelectItem>
                <SelectItem value="created_desc">Date Added (Newest)</SelectItem>
                <SelectItem value="created_asc">Date Added (Oldest)</SelectItem>
                <SelectItem value="last_streamed_desc">Last Streamed (Recent)</SelectItem>
                <SelectItem value="last_streamed_asc">Last Streamed (Oldest)</SelectItem>
              </SelectContent>
            </Select>
            <Select value={String(pageSize)} onValueChange={(val) => setPageSize(Number(val))}>
              <SelectTrigger aria-label="People per page" className="shrink-0">
                <span className="hidden text-muted-foreground sm:inline-flex"><FontAwesomeIcon icon={faListOl} /></span>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="10">10 people</SelectItem>
                <SelectItem value="20">20 people</SelectItem>
                <SelectItem value="50">50 people</SelectItem>
                <SelectItem value="100">100 people</SelectItem>
              </SelectContent>
            </Select>
            <Button variant="secondary" aria-label={filtersLabel} aria-haspopup="dialog" className="shrink-0" onClick={() => setShowFilterDrawer(true)}>
              <FontAwesomeIcon icon={faFilter} />
              <span className="hidden sm:inline">{filtersLabel}</span>
            </Button>
            <FilterDrawer open={showFilterDrawer} onOpenChange={setShowFilterDrawer} active={activeFilters} onClear={clearFilters}>
              <div className="space-y-5">
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{filterFields.accountType}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{filterFields.signedIn}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{filterFields.server}</div>
                {hasPermission('view_roles') && <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{filterFields.role}</div>}
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{filterFields.badge}</div>
                <div className="space-y-2 rounded-lg border bg-muted/30 p-3">{filterFields.discord}</div>
              </div>
            </FilterDrawer>
            {viewButtons('ml-auto hidden sm:inline-flex')}
          </div>
        </CardContent>
      </Card>

      {/* Edit bar - Shows below search, not fixed at bottom */}
      {selectedUserIds.size > 0 && (
        <Card className="mb-4 sticky top-0 z-1">
          <CardContent className="flex items-center gap-2">
            {canChange && <Button variant="default" onClick={() => { setSingleEditUserId(null); setShowEditModal(true); }}>
              <FontAwesomeIcon icon={faPenToSquare} className="mr-0 sm:mr-2" />
              <span className="hidden sm:inline">Edit ({selectedUserIds.size} selected)</span>
              <span className="inline sm:hidden">({selectedUserIds.size})</span>
            </Button>}
            {canDelete && <Button variant="destructive" onClick={() => {
              handleDeleteSelected();
            }}>
              <FontAwesomeIcon icon={faTrash} className="mr-0 sm:mr-2" />
              <span className="hidden sm:inline">Delete Selected</span>
            </Button>}
            {subscriptions && canManageMembers && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="secondary" aria-label="Subscriptions for the selected people">
                    <FontAwesomeIcon icon={faCreditCard} className="mr-0 sm:mr-2" />
                    <span className="hidden sm:inline">Subscriptions</span>
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start">
                  <DropdownMenuItem onSelect={() => void handleShowSubscriptions(true)}><FontAwesomeIcon icon={faEye} />Show subscriptions</DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => void handleShowSubscriptions(false)}><FontAwesomeIcon icon={faEyeSlash} />Hide subscriptions</DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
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

      {/* The people */}
      {fetchError ? (
        <div className="rounded border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
          Failed to load people: {(fetchError as Error).message}
        </div>
      ) : view === 'table' ? (
        <PeopleTable
          people={users}
          loading={loading}
          columns={available.map(({ id }) => id).filter(showsColumn)}
          currentPage={pagination?.page || 1}
          totalPages={pagination?.total_pages || 1}
          onPageChange={setPage}
          selectedUserIds={selectedUserIds}
          onToggleSelection={canSelect ? toggleUserSelection : undefined}
          onToggleSelectAll={toggleSelectAll}
          selectAllState={selectAllState}
          onEdit={canChange ? (userId) => { setSingleEditUserId(userId); setShowEditModal(true); } : undefined}
        />
      ) : (
        <UserCardsGrid
          users={users}
          loading={loading}
          selectedUserIds={selectedUserIds}
          onToggleSelection={canSelect ? toggleUserSelection : undefined}
          onEdit={canChange ? (userId) => { setSingleEditUserId(userId); setShowEditModal(true); } : undefined}
          currentPage={pagination?.page || 1}
          totalPages={pagination?.total_pages || 1}
          onPageChange={setPage}
          onLibraryChanged={() => {
            mutate();
          }}
        />
      )}

      {showReview && <PeopleReviewDialog onOpenChange={setShowReview} onChanged={() => void mutate()} />}

      <AddPersonDialog open={showAddUser} onOpenChange={setShowAddUser} onAdded={() => mutate()} />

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

export default PeoplePage;
