import { invitationExpiryFields } from '../util/calendarDates';
import { inviteLinkWarning } from '../lib/publicAddress';
import { fullServersWarning } from '../lib/memberCapacity';
import { useState, useMemo, useEffect, useEffectEvent, type ReactElement } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { useAlerts } from '../contexts/AlertContext';
import { useAuth } from '../contexts/AuthContext';
import { appPaths } from '../router/appLinks';
import { useInvites } from '../hooks/useInvites';
import { useInvitationOptions } from '../hooks/useInvitationOptions';
import { InvitesTable, InviteRow, InviteModal, InviteFormValues, InviteDetailDialog, InviteCard, FeatureMeta } from '../components/invites';
import { InviteSelectionBar } from '../components/invites/InviteSelectionBar';
import { useListView, ViewSwitch } from '../components/common/ViewSwitch';
import { inviteActions, type InviteAction } from '../lib/inviteSelection';
import { saveInvitation, applyInvitationAction, invitationShareURL, openInvitation, membershipDateFromDays, type InviteFilter } from '../lib/invitations';
import { Input } from '../components/ui/input';
import { Card, CardContent } from '../components/ui/card';
import { Button } from '../components/ui/button';
import { ResponsiveDialog } from '../components/ui/responsive-dialog';
import { PageHeader } from '../components';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faBoxArchive,
  faDownload,
  faGaugeHigh,
  faHome,
  faMagnifyingGlass,
  faPlus,
  faServer,
  faTicket,
  faTrash,
  faTv,
} from '@fortawesome/free-solid-svg-icons';
import type { InviteLibrary, InviteServer } from '../components/invites/InvitesTable';
import { getServiceBadgeClass as getServiceBadgeMeta, getServiceIcon } from '../config/mediaServiceMetadata';
import { Spinner } from '@/components/ui/spinner'

// Helper function to get service-specific styling
const getServiceBadgeClass = (serviceType: string): string => {
  const fallback = 'bg-gray-500/10 text-gray-400 border-gray-500/20';
  if (!serviceType) return fallback;
  return getServiceBadgeMeta(serviceType) || fallback;
};

const renderServiceIcon = (serviceType: string, className?: string): ReactElement => {
  return getServiceIcon(serviceType, className);
};

type FeatureKey = 'allow_downloads' | 'invite_to_plex_home' | 'allow_live_tv' | 'allow_4k_transcode';

type FeatureMetaConfig = {
  key: FeatureKey;
  label: string;
  icon: IconDefinition;
  defaultClassName: string;
  tintServiceType?: string;
  hideIfUniformTrue?: boolean;
};

const FEATURE_META_CONFIG: FeatureMetaConfig[] = [
  {
    key: 'allow_downloads',
    label: 'Downloads',
    icon: faDownload,
    defaultClassName: 'bg-blue-500/10 text-blue-500 border-blue-500/20'
  },
  {
    key: 'invite_to_plex_home',
    label: 'Plex Home',
    icon: faHome,
    tintServiceType: 'plex',
    defaultClassName: 'bg-[#e5a00d]/10 text-[#e5a00d] border-[#e5a00d]/20'
  },
  {
    key: 'allow_live_tv',
    label: 'Live TV',
    icon: faTv,
    tintServiceType: 'plex',
    defaultClassName: 'bg-purple-500/10 text-purple-500 border-purple-500/20'
  },
  {
    key: 'allow_4k_transcode',
    label: '4K Transcode',
    icon: faGaugeHigh,
    defaultClassName: 'bg-sky-500/10 text-sky-600 border-sky-500/20'
  }
];

const buildFeatureMeta = (inviteFeatureSupport: Record<string, string[]>): FeatureMeta[] => {
  const servicesSupportingFeature = (key: FeatureKey) => {
    return Object.entries(inviteFeatureSupport)
      .filter(([, features]) => Array.isArray(features) && features.includes(key))
      .map(([serviceId]) => serviceId.toLowerCase());
  };

  const serviceTintClass = (serviceType?: string) => {
    if (!serviceType) return undefined;
    return `border ${getServiceBadgeClass(serviceType)}`;
  };

  const serviceIcon = (_serviceType?: string, fallbackIcon?: IconDefinition) => {
    return fallbackIcon || faServer;
  };

  return FEATURE_META_CONFIG.filter(cfg => servicesSupportingFeature(cfg.key).length > 0).map((cfg) => {
    const onlyServices = servicesSupportingFeature(cfg.key);
    return {
      key: cfg.key,
      label: cfg.label,
      icon: serviceIcon(cfg.tintServiceType, cfg.icon),
      className: serviceTintClass(cfg.tintServiceType) ?? cfg.defaultClassName,
      onlyServices,
      hideIfUniformTrue: cfg.hideIfUniformTrue
    };
  });
};

const mapInviteToForm = (invite: InviteRow): InviteFormValues => {
  const serverIds = (invite.servers ?? []).map((s: InviteServer) => s.id);
  const libraryIds =
    invite.grant_library_ids && invite.grant_library_ids.length > 0
      ? invite.grant_library_ids
      : (invite.libraries ?? []).map((l: InviteLibrary) => l.id);

  return {
    plan_ids: invite.plans?.length ? invite.plans.map((plan) => plan.id) : null,
    show_subscriptions: invite.show_subscriptions,
    all_library_server_ids: invite.plans?.length ? [] : invite.all_library_server_ids,
    custom_path: invite.custom_path ?? '',
    ...invitationExpiryFields(invite.expires_at),
    max_uses: invite.max_uses ?? null,
    allow_downloads: invite.allow_downloads ?? false,
    is_active: invite.is_active ?? true,
    // A plan's servers are its own, so choosing servers instead starts empty.
    server_ids: invite.plans?.length ? [] : serverIds,
    grant_library_ids: invite.plans?.length ? [] : libraryIds,
    invite_to_plex_home: invite.invite_to_plex_home ?? false,
    allow_live_tv: invite.allow_live_tv ?? false,
    allow_4k_transcode: invite.allow_4k_transcode ?? true,
    require_discord_auth: invite.require_discord_auth ?? false,
    require_discord_guild_membership: invite.require_discord_guild_membership ?? false,
    grant_purge_whitelist: invite.grant_purge_whitelist ?? false,
    grant_bot_whitelist: false,
    membership_expires_at: membershipDateFromDays(invite.membership_duration_days),
    server_features: invite.plans?.length ? [] : invite.server_features ?? []
  };
};

const filters: { id: InviteFilter; label: string }[] = [
  { id: 'working', label: 'Working' },
  { id: 'not_working', label: 'Not working' },
  { id: 'archived', label: 'Archived' },
];

const emptyText: Record<InviteFilter, string> = {
  working: 'No invites that people can join with.',
  not_working: 'Every invite works.',
  archived: 'No archived invites.',
};

export const InvitesPage = () => {
  const { success, warning, error: showError } = useAlerts();
  const [show, setShow] = useState<InviteFilter>('working');
  const [page, setPage] = useState(1);
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [editingInvite, setEditingInvite] = useState<InviteRow | null>(null);
  const [editingInitialValues, setEditingInitialValues] = useState<InviteFormValues | undefined>(undefined);
  const [modalOpen, setModalOpen] = useState(false);
  const [showSignUps, setShowSignUps] = useState(false);
  const [detailInviteId, setDetailInviteId] = useState<number | null>(null);
  const [search, setSearch] = useState('');
  const [saving, setSaving] = useState(false);
  const [view, setView] = useListView('mum.invites.view');
  const [archiveConfirmOpen, setArchiveConfirmOpen] = useState(false);
  const [purgeConfirmOpen, setPurgeConfirmOpen] = useState(false);
  const [acting, setActing] = useState(false);
  const { hasPermission } = useAuth();
  const canCreate = hasPermission('create_invites');
  const canEdit = hasPermission('edit_invites');
  const canRevoke = hasPermission('revoke_invites');
  const canSelect = canEdit || canRevoke;
  // Discord defaults pre-tick new invites; readiness decides which Discord
  // requirements the invite form offers.
  const { data: options } = useInvitationOptions(canCreate || canEdit);
  const discordSettings = options?.discord;
  const { invites, counts, servers, pagination, loading, error, refresh, findInvite } = useInvites({ show, page, search });

  useEffect(() => {
    setPage(1);
    setSelectedIds(new Set());
  }, [show, search]);

  const inviteFeatureSupport = useMemo(() => {
    return servers.reduce<Record<string, string[]>>((acc, server) => {
      const type = server.service_type.toLowerCase();
      acc[type] = server.takes_invites && type !== 'tofa' ? ['allow_downloads'] : [];
      return acc;
    }, {});
  }, [servers]);

  const featureMeta = useMemo(() => buildFeatureMeta(inviteFeatureSupport), [inviteFeatureSupport]);

  const toggleSelect = (inviteId: number) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(inviteId)) {
        next.delete(inviteId);
      } else {
        next.add(inviteId);
      }
      return next;
    });
  };

  const handleSelectAll = (select: boolean) => {
    setSelectedIds(select ? new Set(invites.map((invite) => invite.id)) : new Set());
  };

  const selected = invites.filter((invite) => selectedIds.has(invite.id));
  const actions = inviteActions(selected, { edit: canEdit, revoke: canRevoke });

  const runAction = async (action: InviteAction) => {
    const ids = actions[action];
    if (ids.length === 0) return;
    const invited = `${ids.length} ${ids.length === 1 ? 'invite' : 'invites'}`;
    setActing(true);
    try {
      await applyInvitationAction(ids, action === 'archive' ? 'delete' : action);
      success(action === 'purge' ? `Permanently deleted ${invited}` : action === 'archive' ? `Archived ${invited}. The history is kept.` : `${action === 'enable' ? 'Enabled' : 'Disabled'} ${invited}`);
      setSelectedIds(new Set());
      await refresh();
    } catch (err) {
      showError('Could not update the invites: ' + (err as Error).message);
    } finally {
      setActing(false);
      setArchiveConfirmOpen(false);
      setPurgeConfirmOpen(false);
    }
  };
  const handleAction = (action: InviteAction) => {
    if (action === 'archive') setArchiveConfirmOpen(true);
    else if (action === 'purge') setPurgeConfirmOpen(true);
    else void runAction(action);
  };

  const openCreateModal = (planIds?: number[]) => {
    const defaultRequireGuild = Boolean(discordSettings?.membership_ready) && (discordSettings?.default_require_discord_guild_membership ?? false);
    const defaultRequireAuth = Boolean(discordSettings?.invite_ready) && (discordSettings?.default_require_discord_auth ?? false);
    const requireAuth = defaultRequireAuth || defaultRequireGuild;
    setEditingInvite(null);
    setEditingInitialValues({
      require_discord_auth: requireAuth,
      require_discord_guild_membership: defaultRequireGuild,
      ...(planIds ? { plan_ids: planIds } : {}),
    });
    setModalOpen(true);
  };

  // Coming from a plan's Invite someone button opens a new invite with that plan chosen.
  const { plan: invitedPlan } = useSearch({ from: '/admin/invites' });
  const navigate = useNavigate();
  const inviteToPlan = useEffectEvent((id: number) => {
    void navigate({ to: appPaths.invites, search: {}, replace: true });
    if (canCreate && options?.plans?.some((plan) => plan.id === id && !plan.archived_at)) openCreateModal([id]);
    else showError('That plan isn’t offered any more.');
  });
  const readyToInvite = Boolean(options);
  useEffect(() => {
    if (invitedPlan && readyToInvite) inviteToPlan(invitedPlan);
  }, [invitedPlan, readyToInvite]);

  const openEditModal = (invite: InviteRow) => {
    setEditingInvite(invite);
    setEditingInitialValues(mapInviteToForm(invite));
    setModalOpen(true);
  };

  const openInviteDetails = (invite: InviteRow, signUps = false) => {
    setShowSignUps(signUps);
    setDetailInviteId(invite.id);
  };

  const handleSaveInvite = async (values: InviteFormValues) => {
    setSaving(true);
    try {
      await saveInvitation(values, editingInvite ? { id: editingInvite.id, revision: editingInvite.revision ?? 0 } : undefined);
      success(editingInvite ? 'Invite updated' : 'Invite created');
      setModalOpen(false);
      setEditingInvite(null);
      if (!editingInvite) { setShow('working'); setSearch(''); }
      await refresh();
    } catch (err) {
      showError('Failed to save invite: ' + String(err));
    } finally {
      setSaving(false);
    }
  };

  const totalPages = pagination?.total_pages ?? 1;
  const currentPage = pagination?.page ?? page;

  const goToPage = (nextPage: number) => {
    const clamped = Math.max(1, Math.min(nextPage, totalPages));
    setPage(clamped);
    setSelectedIds(new Set());
  };

  const handleCopyLink = async (invite: InviteRow) => {
    try {
      const link = await invitationShareURL(invite.id);
      await navigator.clipboard.writeText(link);
      // A link only reachable at home, or showing the server's IP, or for an
      // invite with a full server, is copied with a warning.
      const caution = [inviteLinkWarning(link), fullServersWarning(invite.servers ?? [])].filter(Boolean).join(' ');
      if (caution) warning(`Invite link copied. ${caution}`, 10000); else success('Invite link copied!');
    } catch (error) { showError('Unable to copy invite link: ' + String(error)); }
  };
  const handleOpenLink = async (invite: InviteRow) => {
    try { await openInvitation(invite.id); } catch (error) { showError('Unable to open invite: ' + String(error)); }
  };

  const headerActions = canCreate ? (
    <Button onClick={() => openCreateModal()}>
      <FontAwesomeIcon icon={faPlus} className="mr-2" /> Create Invite
    </Button>
  ) : undefined;
  // Where the search finds something when this filter has nothing.
  const elsewhere = counts && counts[show] === 0 ? filters.filter(({ id }) => counts[id] > 0) : [];
  const empty = (
    <div className="space-y-3">
      <p className="text-muted-foreground">{search.trim() ? `No invites here match “${search.trim()}”.` : emptyText[show]}</p>
      {elsewhere.length > 0 ? <div className="flex flex-wrap justify-center gap-2">
        {elsewhere.map(({ id, label }) => <Button key={id} type="button" variant="outline" size="sm" onClick={() => setShow(id)}>Show {counts?.[id]} {label.toLowerCase()}</Button>)}
      </div> : null}
    </div>
  );

  return (
    <div className="space-y-6">
      {/* Header */}
      <PageHeader
        title={canCreate || canSelect ? 'Manage Invites' : 'Invites'}
        description={canCreate || canSelect ? 'Create and manage shareable access to your media servers.' : 'What people get when they join your media servers with an invite.'}
        actions={headerActions}
      />

      <Card className="py-4">
        <CardContent className="flex flex-wrap items-center gap-2 px-4">
          <div className="relative min-w-0 flex-1 basis-40">
            <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input type="search" value={search} onChange={(event) => setSearch(event.target.value)} maxLength={200} className="pl-9"
              placeholder={canCreate ? 'Search by path, plan or server' : 'Search by plan or server'} aria-label="Search invites" />
          </div>
          {/* On phones and tablets the filters have a row of their own below the search. */}
          <div role="group" aria-label="Which invites" className="order-last flex w-full flex-wrap gap-2 lg:order-0 lg:w-auto">
            {filters.map(({ id, label }) => (
              <Button key={id} type="button" size="sm" variant={show === id ? 'default' : 'outline'} aria-pressed={show === id} className="max-md:flex-1 max-md:px-2" onClick={() => setShow(id)}>
                {label}{counts ? <span className="tabular-nums opacity-70">{counts[id]}</span> : null}
              </Button>
            ))}
          </div>
          <ViewSwitch view={view} onChange={setView} />
        </CardContent>
      </Card>

      {selected.length > 0 ? (
        <InviteSelectionBar count={selected.length} actions={actions} busy={acting} paged={totalPages > 1} onClear={() => handleSelectAll(false)} onAction={handleAction}
          onSelectAll={selected.length < invites.length ? () => handleSelectAll(true) : undefined} />
      ) : null}

      {error ? <div className="text-sm text-destructive">Failed to load invites: {(error as Error).message}</div> : null}

      {/* Render based on view mode */}
      {view === 'table' ? (
        <InvitesTable
          invites={invites}
          selectedIds={selectedIds}
          onToggleSelect={canSelect ? toggleSelect : undefined}
          onSelectAll={handleSelectAll}
          loading={loading}
          empty={empty}
          onEdit={canEdit ? openEditModal : undefined}
          onViewDetail={openInviteDetails}
          onOpen={canCreate ? handleOpenLink : undefined}
        />
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-6">
          {loading ? (
            <div className="col-span-full text-center p-8">
              <Spinner className="h-12 w-12 text-primary mx-auto mb-4" />
              <p>Loading invites...</p>
            </div>
          ) : invites.length === 0 ? (
            <div className="col-span-full text-center py-10 rounded-lg border shadow-sm">
              <FontAwesomeIcon icon={faTicket} size="3x" className="text-muted-foreground mb-4" />
              {empty}
            </div>
          ) : (
            invites.map((invite) => (
              <InviteCard
                key={invite.id}
                invite={invite}
                selected={selectedIds.has(invite.id)}
                onToggleSelect={canSelect ? toggleSelect : undefined}
                onEdit={canEdit ? openEditModal : undefined}
                onViewDetail={invite => openInviteDetails(invite, true)}
                onOpen={canCreate ? handleOpenLink : undefined}
                onCopyLink={canCreate ? handleCopyLink : undefined}
                featureMeta={featureMeta}
                getServiceBadgeClass={getServiceBadgeClass}
                getServiceIcon={renderServiceIcon}
              />
            ))
          )}
        </div>
      )}

      {pagination ? (
        <div className="flex items-center justify-between rounded-lg border px-4 py-3 text-sm">
          <div className="text-muted-foreground">
            Page {currentPage} of {totalPages} - {pagination.total_items} invite
            {pagination.total_items === 1 ? '' : 's'}
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => goToPage(currentPage - 1)}
              disabled={currentPage <= 1}
            >
              Previous
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => goToPage(currentPage + 1)}
              disabled={currentPage >= totalPages}
            >
              Next
            </Button>
          </div>
        </div>
      ) : null}

      <InviteModal
        open={modalOpen}
        onClose={() => {
          setModalOpen(false);
          setEditingInvite(null);
          setEditingInitialValues(undefined);
        }}
        initialValues={editingInitialValues}
        isEditing={Boolean(editingInvite)}
        plans={options?.plans ?? undefined}
        payFirst={options?.pay_first}
        discord={{ ready: Boolean(discordSettings?.invite_ready), membership: Boolean(discordSettings?.membership_ready) }}
        onSubmit={handleSaveInvite}
        loading={saving}
      />

      <InviteDetailDialog inviteId={detailInviteId} showSignUps={showSignUps} onClose={() => setDetailInviteId(null)} onEdit={id => {
        const invite = findInvite(id);
        if (!invite) return;
        setDetailInviteId(null);
        openEditModal(invite);
      }} />

      <ResponsiveDialog icon={faBoxArchive} open={archiveConfirmOpen} onOpenChange={(open) => { if (!acting) setArchiveConfirmOpen(open); }}
        title={actions.archive.length === 1 ? 'Archive this invite?' : `Archive ${actions.archive.length} invites?`} description={actions.archive.length === 1 ? 'The link stops working.' : 'Their links stop working.'}
        footer={<><Button variant="outline" onClick={() => setArchiveConfirmOpen(false)} disabled={acting}>Cancel</Button><Button variant="destructive" disabled={acting} onClick={() => void runAction('archive')}>Archive</Button></>}>
        <p className="text-sm">Archived invites keep their history and can be found under Archived.</p>
      </ResponsiveDialog>

      <ResponsiveDialog icon={faTrash} tone="destructive"
        open={purgeConfirmOpen}
        onOpenChange={(open) => { if (!acting) setPurgeConfirmOpen(open); }}
        title={selectedIds.size === 1 ? 'Permanently delete this invite?' : `Permanently delete ${selectedIds.size} invites?`}
        description="This cannot be undone."
        footer={[
          <Button key="cancel" variant="outline" onClick={() => setPurgeConfirmOpen(false)} disabled={acting}>
            Cancel
          </Button>,
          <Button key="purge" variant="destructive" onClick={() => void runAction('purge')} disabled={acting || selectedIds.size === 0}>
            {acting ? (
              <>
                <Spinner className="mr-2 size-3" />
                Deleting...
              </>
            ) : (
              <>
                <FontAwesomeIcon icon={faTrash} className="mr-2" />
                Delete Permanently
              </>
            )}
          </Button>,
        ]}
      >
        <div className="space-y-3 text-sm">
          <p>
            Are you sure you want to permanently delete {selectedIds.size === 1 ? 'this archived invite' : `these ${selectedIds.size} archived invites`}?
          </p>
          <p className="text-muted-foreground">
            The invite's history and data, including its traffic and sign-ups, will be deleted forever. Users who joined through it keep their accounts.
          </p>
        </div>
      </ResponsiveDialog>
    </div>
  );
};

export default InvitesPage;
