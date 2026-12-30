import { useEffect, useRef, useState, type ReactNode } from 'react';
import { mutate as mutateSWR } from 'swr';
import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faArrowUpRightFromSquare, faBan, faBoxArchive, faCalendarDays, faCircleInfo, faCopy, faCreditCard, faHashtag, faPen, faPhotoFilm,
  faPlay, faServer, faTicketSimple, faTriangleExclamation, faUsers, type IconDefinition,
} from '@fortawesome/free-solid-svg-icons';
import { faDiscord } from '@fortawesome/free-brands-svg-icons';
import { InviteTraffic } from './InviteTraffic';
import { Button } from '../ui/button';
import { Badge } from '../ui/badge';
import { Spinner } from '../ui/spinner';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { ServiceIcon } from '../services/ServiceIcon';
import { useSubscriptionsFeature } from '@/hooks/usePlans';
import { serverColorStyle } from '@/lib/serverColor';
import { ProvisioningReviewDialog } from './ProvisioningReviewDialog';
import { useAlerts } from '../../contexts/AlertContext';
import { useAuth } from '../../contexts/AuthContext';
import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { useMediaQuery } from '../../store/mediaQueryStore';
import { appLinks } from '../../router/appLinks';
import { inviteLinkWarning } from '../../lib/publicAddress';
import { capacityTone, fullServersWarning, homeCapacityLabel, memberCapacityLabel, serverIsFullForInvite, type MemberCapacity } from '../../lib/memberCapacity';
import { INVITATIONS_CACHE_KEY, applyInvitationAction, invitationDetail, invitationShareURL, openInvitation } from '../../lib/invitations';

// An invite's details: what it grants, its link and who used it, with the
// actions for it. On a desktop the sections sit beside a sidebar; on a phone
// they stack in the bottom sheet.

type InviteUsage = {
  id: string; used_at: string | null; status?: string; accepted_invite: boolean; plex_review_available?: boolean;
  user_uuid?: string | null; username?: string | null; error_code?: string | null;
};
type InviteLibrary = { id: string; name: string; selected: boolean };
type InviteServer = {
  id: number; server_nickname?: string | null; name?: string | null; service_type: string; color?: string; is_active: boolean; service_enabled?: boolean;
  effective_active?: boolean; member_capacity?: MemberCapacity | null; invite_to_plex_home?: boolean; all_libraries?: boolean;
  allow_downloads?: boolean; allow_4k_transcode?: boolean; libraries: InviteLibrary[];
};
type InviteDetail = {
  id: number; token: string; custom_path?: string | null; share_url?: string | null; is_active: boolean; is_expired: boolean;
  has_reached_max_uses: boolean; is_usable: boolean; is_paused?: boolean; is_archived?: boolean; expires_at?: string | null;
  max_uses?: number | null; current_uses: number; remaining_uses?: number | null; require_discord_auth?: boolean;
  require_discord_guild_membership?: boolean; plans?: { id: number; name: string }[]; show_subscriptions?: boolean; membership_duration_days?: number | null; servers: InviteServer[]; usage: InviteUsage[];
};
type Section = 'overview' | 'servers' | 'usage';

const serverName = (s: InviteServer) => s.server_nickname || s.name || `Server #${s.id}`;

// One status for the invite, with what it means.
function inviteStatus(d: InviteDetail): { label: string; tone: string; note: string } {
  if (d.is_archived) return { label: 'Archived', tone: 'text-muted-foreground', note: 'Archived: kept for its history; the link no longer works.' };
  if (!d.is_active) return { label: 'Disabled', tone: 'text-muted-foreground', note: 'Disabled: the link doesn’t work until you enable it.' };
  if (d.is_expired) return { label: 'Expired', tone: 'text-destructive', note: 'Expired: the link no longer works.' };
  if (d.has_reached_max_uses) return { label: 'Maxed', tone: 'text-amber-500', note: 'Every use has been taken.' };
  if (d.is_paused) return { label: 'Paused', tone: 'text-amber-500', note: 'No server on this invite can take new members right now.' };
  if (d.servers.some(serverIsFullForInvite)) return { label: 'Server full', tone: 'text-amber-500', note: 'Some servers are full; new members can still join the others.' };
  return { label: 'Active', tone: 'text-emerald-600', note: 'Anyone with the link can join.' };
}

function usageStatus(u: InviteUsage): { label: string; tone: string; review: boolean } {
  if (u.accepted_invite) return { label: 'Completed', tone: 'text-emerald-600', review: Boolean(u.plex_review_available) };
  if (u.status === 'failed') return { label: 'Needs review', tone: 'text-destructive', review: true };
  if (u.status === 'cancelled') return { label: 'Cancelled', tone: 'text-muted-foreground', review: true };
  if (u.status === 'awaiting_payment') return { label: 'Waiting for payment', tone: 'text-amber-500', review: false };
  return { label: 'In progress', tone: 'text-amber-500', review: Boolean(u.plex_review_available) };
}

function SummaryTile({ icon, label, value, note }: { icon: IconDefinition; label: string; value: ReactNode; note?: ReactNode }) {
  return (
    <div className="rounded-lg border bg-surface p-3">
      <div className="flex items-center gap-2 text-xs text-muted-foreground"><FontAwesomeIcon icon={icon} className="w-4" />{label}</div>
      <div className="mt-1 font-semibold">{value}</div>
      {note && <div className="text-xs text-muted-foreground">{note}</div>}
    </div>
  );
}

export function InviteDetailDialog({ inviteId, showUsage, onClose, onEdit }: { inviteId: number | null; showUsage?: boolean; onClose: () => void; onEdit: (inviteId: number) => void }) {
  // The link is for people who may make invites; each action has its own permission.
  const { hasPermission } = useAuth();
  const canCreate = hasPermission('create_invites'), canEdit = hasPermission('edit_invites'), canRevoke = hasPermission('revoke_invites');
  const canSettle = hasPermission('settle_sign_ups'), canOpenUsers = hasPermission('view_users');
  const { formatTimestamp } = useAccountDisplay();
  const subscriptions = useSubscriptionsFeature();
  const { success, warning, error: showError } = useAlerts();
  const desktop = useMediaQuery('(min-width: 1024px)');
  const activeInvite = useRef(inviteId);
  activeInvite.current = inviteId;
  const [detail, setDetail] = useState<InviteDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [section, setSection] = useState<Section>('overview');
  const [busy, setBusy] = useState(false);
  const [confirmArchive, setConfirmArchive] = useState(false);
  const [reviewJobId, setReviewJobId] = useState<string | null>(null);

  // Reads the invite again, keeping the link already read when the share key is unavailable.
  const load = async (id: number, keep?: InviteDetail | null) => {
    const next = await invitationDetail(id) as InviteDetail;
    let shared = { ...next, share_url: keep?.share_url ?? null, token: keep?.token ?? next.token };
    if (canCreate) try {
      const share_url = await invitationShareURL(id);
      shared = { ...next, share_url, token: new URL(share_url).pathname.split('/').pop() ?? next.token };
    } catch { /* The details stay readable without the separate share key. */ }
    if (activeInvite.current === id) setDetail(shared);
  };

  useEffect(() => {
    setReviewJobId(null);
    setSection(showUsage ? 'usage' : 'overview');
    setDetail(null);
    setError(null);
    if (!inviteId) return;
    setLoading(true);
    load(inviteId).catch(err => {
      if (activeInvite.current !== inviteId) return;
      const message = (err as Error).message || 'Failed to load invite details';
      setError(message);
      showError('Invite details failed: ' + message);
    }).finally(() => { if (activeInvite.current === inviteId) setLoading(false); });
  }, [inviteId, showUsage]);

  const copyLink = async () => {
    if (!detail?.share_url) return;
    try {
      await navigator.clipboard.writeText(detail.share_url);
      const caution = [inviteLinkWarning(detail.share_url), fullServersWarning(detail.servers)].filter(Boolean).join(' ');
      if (caution) warning(`Link copied. ${caution}`, 10000); else success('Link copied');
    } catch (err) {
      showError('Copy failed: ' + String(err));
    }
  };
  const openWizard = async () => {
    if (!inviteId) return;
    try { await openInvitation(inviteId); } catch (err) { showError('Open failed: ' + String(err)); }
  };
  const act = async (action: 'enable' | 'disable' | 'delete') => {
    if (!detail) return;
    setBusy(true);
    try {
      await applyInvitationAction([detail.id], action);
      await mutateSWR(INVITATIONS_CACHE_KEY);
      success(action === 'delete' ? 'Invite archived; its history is kept' : action === 'enable' ? 'Invite enabled' : 'Invite disabled');
      if (action === 'delete') {
        setConfirmArchive(false);
        onClose();
      } else {
        await load(detail.id, detail);
      }
    } catch (err) {
      showError('Could not update the invite: ' + String(err));
    } finally {
      setBusy(false);
    }
  };

  const status = detail ? inviteStatus(detail) : null;
  const grantedLibraries = detail ? detail.servers.reduce((n, s) => n + s.libraries.filter(l => l.selected).length, 0) : 0;
  const linkWarnings = detail?.share_url ? [inviteLinkWarning(detail.share_url), fullServersWarning(detail.servers)].filter(Boolean) as string[] : [];
  const sections: { id: Section; label: string; hint: string; icon: IconDefinition }[] = [
    { id: 'overview', label: 'Overview', hint: canCreate ? 'Link, limits and requirements' : 'Limits and requirements', icon: faCircleInfo },
    { id: 'servers', label: 'Servers & access', hint: 'What each server grants', icon: faServer },
    { id: 'usage', label: `Usage${detail ? ` (${detail.usage.length})` : ''}`, hint: 'Visits and sign-ups', icon: faUsers },
  ];

  const overview = detail && status && (
    <div className="space-y-4">
      <p className={`text-sm ${status.tone}`}>{status.note}</p>
      <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
        <SummaryTile icon={faServer} label="Servers" value={detail.servers.length} />
        <SummaryTile icon={faPhotoFilm} label="Libraries" value={grantedLibraries} />
        <SummaryTile icon={faCalendarDays} label="Expires" value={detail.expires_at ? formatTimestamp(detail.expires_at, 'date') : 'Never'} />
        <SummaryTile icon={faHashtag} label="Uses" value={`${detail.current_uses} / ${detail.max_uses ?? '∞'}`}
          note={detail.remaining_uses !== null && detail.remaining_uses !== undefined ? `${detail.remaining_uses} left` : undefined} />
      </div>
      {canCreate && <div className="rounded-lg border bg-surface p-3 space-y-2">
        <div className="text-xs text-muted-foreground">Invite link</div>
        {detail.share_url
          ? <div className="flex flex-wrap items-center gap-2"><a href={detail.share_url} target="_blank" rel="noreferrer" className="min-w-0 flex-1 break-all text-sm text-primary hover:underline">{detail.share_url}</a>
            <Button variant="outline" size="sm" onClick={() => void copyLink()}><FontAwesomeIcon icon={faCopy} className="mr-1" />Copy</Button></div>
          : <p className="text-sm text-muted-foreground">The link can’t be shown: the invitation key is unavailable.</p>}
        {linkWarnings.map(text => <p key={text} className="flex items-start gap-2 text-xs text-amber-500"><FontAwesomeIcon icon={faTriangleExclamation} className="mt-0.5" />{text}</p>)}
      </div>}
      <div className="rounded-lg border bg-surface p-3 space-y-1 text-sm">
        <div className="text-xs text-muted-foreground">Requirements</div>
        <p className="flex items-center gap-2"><FontAwesomeIcon icon={faDiscord} className="w-4 text-muted-foreground" />
          {detail.require_discord_guild_membership ? 'Discord sign-in and membership of your Discord server' : detail.require_discord_auth ? 'Discord sign-in' : 'No Discord sign-in'}</p>
        <p className="flex items-center gap-2"><FontAwesomeIcon icon={faCalendarDays} className="w-4 text-muted-foreground" />
          {detail.plans?.length === 1 ? `Puts them on the ${detail.plans[0].name} plan` : detail.plans?.length ? `They pick a plan: ${detail.plans.map(plan => plan.name).join(', ')}` : detail.membership_duration_days ? `Access lasts ${detail.membership_duration_days} day${detail.membership_duration_days === 1 ? '' : 's'}` : 'Access doesn’t expire'}</p>
        {subscriptions && <p className="flex items-center gap-2"><FontAwesomeIcon icon={faCreditCard} className="w-4 text-muted-foreground" />
          {detail.show_subscriptions ? 'They see subscriptions' : 'Subscriptions are hidden from them'}</p>}
        {canCreate && <p className="flex items-center gap-2"><FontAwesomeIcon icon={faTicketSimple} className="w-4 text-muted-foreground" />
          {detail.custom_path ? `Custom path: ${detail.custom_path}` : `Code: ${detail.token}`}</p>}
      </div>
    </div>
  );

  const servers = detail && (
    <div className="space-y-3">
      {detail.servers.length === 0 && <p className="text-sm text-muted-foreground">No servers are linked to this invite.</p>}
      {detail.servers.map(server => {
        const granted = server.libraries.filter(l => l.selected);
        const c = server.member_capacity;
        const closed = server.effective_active === false ? (server.is_active === false ? 'Server disabled' : server.service_enabled === false ? 'Service disabled' : 'Unavailable')
          : c?.state === 'full' ? 'Full' : server.invite_to_plex_home && c?.home_state === 'full' ? 'Plex Home full' : null;
        const settings = [
          server.allow_downloads ? 'Downloads allowed' : 'No downloads',
          ...(server.allow_4k_transcode === false ? ['4K transcodes blocked'] : []),
          ...(server.invite_to_plex_home ? ['Joins Plex Home'] : []),
        ];
        return (
          <div key={server.id} style={serverColorStyle(server.service_type, server.color)} className="rounded-lg border bg-surface p-3 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <ServiceIcon serviceType={server.service_type} className="h-4 w-4 shrink-0" />
                <span className="font-semibold">{serverName(server)}</span>
                <span className="text-xs capitalize text-muted-foreground">{server.service_type}</span>
              </div>
              <div className="flex items-center gap-2 text-xs">
                {c && <span className={capacityTone(c.state)} title={`${homeCapacityLabel(c)} in Plex Home`}>{memberCapacityLabel(c)}</span>}
                <Badge variant="outline" className={closed ? 'text-amber-500' : 'text-emerald-600'}>{closed ?? 'Open'}</Badge>
              </div>
            </div>
            <div className="flex flex-wrap gap-2">{settings.map(text => <span key={text} className="inline-flex items-center gap-1 rounded-full bg-muted px-2 py-1 text-[11px]">{text}</span>)}</div>
            <div>
              <div className="mb-1 text-xs text-muted-foreground">
                {server.all_libraries ? 'Every library, including ones added later' : `${granted.length} ${granted.length === 1 ? 'library' : 'libraries'}`}
              </div>
              {granted.length > 0
                ? <div className="flex flex-wrap gap-2">{granted.map(l => <span key={l.id} className="inline-flex items-center gap-1 rounded-full bg-muted px-2 py-1 text-[11px]">{l.name}</span>)}</div>
                : <p className="text-xs text-muted-foreground">No libraries synced yet.</p>}
            </div>
          </div>
        );
      })}
    </div>
  );

  const usage = detail && (
    <div className="space-y-2">
      <InviteTraffic key={detail.id} inviteId={detail.id} />
      {detail.usage.length === 0 && <p className="text-sm text-muted-foreground">No sign-ups yet.</p>}
      {detail.usage.map(u => {
        const s = usageStatus(u);
        return (
          <div key={u.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-surface p-3">
            <div className="min-w-0">
              {u.user_uuid && canOpenUsers
                ? <Link {...appLinks.user(u.user_uuid)} className="font-medium hover:underline">{u.username || 'Unnamed account'}</Link>
                : <span className="font-medium">{u.username || (u.user_uuid ? 'Unnamed account' : 'No account yet')}</span>}
              <div className="text-xs text-muted-foreground">{u.used_at ? formatTimestamp(u.used_at) : 'Date not recorded'}{u.error_code ? ` · ${u.error_code}` : ''}</div>
            </div>
            {s.review && canSettle
              ? <Button variant="outline" size="sm" className={s.tone} onClick={() => setReviewJobId(u.id)}>{s.label}</Button>
              : <span className={`text-sm ${s.tone}`}>{s.label}</span>}
          </div>
        );
      })}
    </div>
  );

  const content: Record<Section, ReactNode> = { overview, servers, usage };
  // The footer holds the invite's actions; the main one, Edit, comes last. A
  // phone shows Edit across the top and the rest in pairs, Archive at the end.
  const actions = detail ? [
    canRevoke && !detail.is_archived && <Button key="archive" variant="outline" disabled={busy} className="mr-auto text-destructive max-md:order-last max-md:mr-0" onClick={() => setConfirmArchive(true)}><FontAwesomeIcon icon={faBoxArchive} className="mr-2" />Archive</Button>,
    detail.share_url && <Button key="copy" variant="outline" onClick={() => void copyLink()}><FontAwesomeIcon icon={faCopy} className="mr-2" />Copy link</Button>,
    canCreate && <Button key="open" variant="outline" onClick={() => void openWizard()}><FontAwesomeIcon icon={faArrowUpRightFromSquare} className="mr-2" />Open<span className="max-md:hidden"> invite</span> page</Button>,
    (detail.is_active ? canRevoke : canEdit) && !detail.is_archived && <Button key="toggle" variant="outline" disabled={busy} onClick={() => void act(detail.is_active ? 'disable' : 'enable')}>
      <FontAwesomeIcon icon={detail.is_active ? faBan : faPlay} className="mr-2" />{detail.is_active ? 'Disable' : 'Enable'}
    </Button>,
    canEdit && !detail.is_archived && <Button key="edit" disabled={busy} className="max-md:order-first max-md:col-span-2" onClick={() => onEdit(detail.id)}><FontAwesomeIcon icon={faPen} className="mr-2" />Edit</Button>,
  ] : [];
  const renderSection = (id: Section) => id === 'usage' ? usage : (
    <div className="rounded-lg border border-border bg-surface p-4">{content[id]}</div>
  );
  const activeSection = sections.find(item => item.id === section) ?? sections[0];

  // Desktop: the sections are a sidebar beside the chosen section. Only the
  // section column scrolls, so the sidebar never moves.
  const sidebarBody = (
    <div className="flex h-full min-h-0 gap-6">
      <nav aria-label="Invite sections" className="w-56 shrink-0 space-y-1 overflow-y-auto rounded-lg bg-muted/20 p-3">
        {sections.map(item => {
          const selected = item.id === activeSection.id;
          return (
            <button key={item.id} type="button" aria-current={selected ? 'true' : undefined} onClick={() => setSection(item.id)}
              className={`flex w-full items-start gap-3 rounded-md px-3 py-2 text-left text-sm transition-colors ${selected ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'}`}>
              <FontAwesomeIcon icon={item.icon} className={`mt-0.5 w-4 shrink-0 ${selected ? 'text-primary' : ''}`} />
              <span className="min-w-0"><span className="block">{item.label}</span></span>
            </button>
          );
        })}
      </nav>
      <div className="min-h-0 min-w-0 flex-1 space-y-4 overflow-y-auto pr-2">
        <div>
          <h4 className="flex items-center gap-2 text-lg font-medium">
            <FontAwesomeIcon icon={activeSection.icon} className="text-sm text-primary" />
            {activeSection.label}
          </h4>
          <p className="text-sm text-muted-foreground">{activeSection.hint}</p>
        </div>
        {renderSection(activeSection.id)}
      </div>
    </div>
  );

  // Tablets and phones: every section in one scrolling list.
  const stackedBody = (
    <div className="space-y-6">
      {(showUsage ? [...sections.filter(item => item.id === 'usage'), ...sections.filter(item => item.id !== 'usage')] : sections).map(item => (
        <section key={item.id} className="space-y-3">
          <h4 className="flex items-center gap-2 text-lg font-medium"><FontAwesomeIcon icon={item.icon} className="text-sm text-primary" />{item.label}</h4>
          {renderSection(item.id)}
        </section>
      ))}
    </div>
  );

  return (
    <>
      <ResponsiveDialog open={inviteId !== null} onOpenChange={open => { if (!open) onClose(); }} size="lg"
        title={<div className="flex flex-wrap items-center gap-3">
          <div className="flex size-9 items-center justify-center rounded-full bg-primary/20"><FontAwesomeIcon icon={faTicketSimple} className="text-primary" /></div>
          <span>Invite {detail ? <span className="font-mono">{canCreate ? detail.custom_path || detail.token : `#${detail.id}`}</span> : null}</span>
          {status && <Badge variant="outline" className={status.tone}>{status.label}</Badge>}
        </div>}
        description={detail ? `${detail.servers.length} ${detail.servers.length === 1 ? 'server' : 'servers'} · ${detail.current_uses} ${detail.current_uses === 1 ? 'use' : 'uses'}` : 'Invite details'}
        contentClassName="flex h-[85vh] max-h-[85vh] flex-col"
        hideDescription
        bodyClassName={desktop && detail ? 'min-h-0 max-h-none flex-1 overflow-hidden' : 'min-h-0 max-h-none flex-1 overflow-y-auto pt-2'}
        footerClassName="max-md:grid max-md:grid-cols-2"
        footer={actions.some(Boolean) ? actions : undefined}>
        {loading && !detail ? <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading invite…</div>
          : error ? <p className="text-sm text-destructive">{error}</p>
          : !detail ? null
          : desktop ? sidebarBody : stackedBody}
      </ResponsiveDialog>
      <ResponsiveDialog icon={faBoxArchive} open={confirmArchive} onOpenChange={setConfirmArchive} title="Archive this invite?" description="The link stops working."
        footer={<><Button variant="outline" onClick={() => setConfirmArchive(false)}>Cancel</Button><Button variant="destructive" disabled={busy} onClick={() => void act('delete')}>Archive</Button></>}>
        <p className="text-sm">Archived invites keep their history and can be found under the Archived filter.</p>
      </ResponsiveDialog>
      <ProvisioningReviewDialog jobId={reviewJobId} usage={detail?.usage.find(u => u.id === reviewJobId)}
        servers={detail?.servers.map(s => ({ id: s.id, name: serverName(s), service_type: s.service_type })) ?? []}
        onClose={() => setReviewJobId(null)} onChanged={async () => {
        const id = activeInvite.current;
        await mutateSWR(INVITATIONS_CACHE_KEY);
        if (id && detail) await load(id, detail);
      }} />
    </>
  );
}
