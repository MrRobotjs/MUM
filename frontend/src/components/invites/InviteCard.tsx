import { useAccountDisplay } from '../../hooks/useAccountDisplay';
import { type ReactNode, useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import {
  faArrowUpRightFromSquare,
  faCalendarPlus,
  faCircleDot,
  faClock,
  faCreditCard,
  faFolder,
  faInfinity,
  faLink,
  faPenToSquare,
  faQuestion,
  faServer,
  faUsers,
  faChartLine
} from '@fortawesome/free-solid-svg-icons';
import { faDiscord } from '@fortawesome/free-brands-svg-icons';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import type { InviteRow, InviteServerFeature } from './InvitesTable';
import { serverIsFullForInvite } from '../../lib/memberCapacity';
import { useSubscriptionsFeature } from '@/hooks/usePlans';
import { serverColorStyle } from '@/lib/serverColor';
import { ServerStack } from '@/components/users/PersonServers';
import { DetailRow } from '@/components/common/DetailRow';

/** An invite shows each server's box up to this many servers; more fold into a stack. */
const BUNCH_AFTER = 2;

type FeatureKey = 'allow_downloads' | 'invite_to_plex_home' | 'allow_live_tv' | 'allow_4k_transcode';

export type FeatureMeta = {
  key: FeatureKey;
  label: string;
  icon: IconDefinition;
  className: string;
  onlyServices?: string[];
  hideIfUniformTrue?: boolean;
};

type InviteCardProps = {
  invite: InviteRow;
  selected: boolean;
  /** Each of these is left out for people who can't do it. */
  onToggleSelect?: (inviteId: number) => void;
  onEdit?: (invite: InviteRow) => void;
  onCopyLink?: (invite: InviteRow) => void;
  onOpen?: (invite: InviteRow) => void;
  onViewDetail: (invite: InviteRow) => void;
  featureMeta: FeatureMeta[];
  getServiceBadgeClass: (serviceType: string) => string;
  getServiceIcon: (serviceType: string, className?: string) => ReactNode;
};

const inviteIsExpired = (invite: InviteRow) =>
  invite.is_expired ?? (invite.expires_at ? new Date(invite.expires_at).getTime() < Date.now() : false);

const getInviteStatusMeta = (invite: InviteRow) => {
  const isExpired = inviteIsExpired(invite);
  const uses = invite.uses_count ?? invite.current_uses ?? 0;
  const maxUses = invite.max_uses ?? null;
  const isMaxed =
    invite.has_reached_max_uses ?? (typeof maxUses === 'number' && maxUses > 0 ? uses >= maxUses : false);
  const isPaused = invite.is_paused ?? false;

  if (invite.is_archived) {
    return { label: 'Archived', className: 'bg-muted text-muted-foreground border-border' };
  }
  if (isExpired) {
    return { label: 'Expired', className: 'bg-destructive/10 text-destructive border-destructive/20' };
  }
  if (isMaxed) {
    return { label: 'Maxed', className: 'bg-amber-500/10 text-amber-600 border-amber-500/20' };
  }
  if (invite.is_active === false) {
    return { label: 'Inactive', className: 'bg-muted text-muted-foreground border-border' };
  }
  if (isPaused) {
    return { label: 'Paused', className: 'bg-slate-500/10 text-slate-600 border-slate-500/20' };
  }
  if (invite.servers?.some(serverIsFullForInvite)) {
    return { label: 'Server full', className: 'bg-amber-500/10 text-amber-600 border-amber-500/20' };
  }
  return { label: 'Active', className: 'bg-green-500/10 text-green-600 border-green-500/20' };
};

const resolveServerFeatures = (invite: InviteRow): InviteServerFeature[] => {
  const fromApi = invite.server_features ?? [];
  const map = new Map<number, typeof fromApi[number]>();
  fromApi.forEach((sf) => map.set(sf.server_id, sf));

  return (invite.servers ?? []).map((server) => {
    const existing = map.get(server.id);
    return {
      server_id: server.id,
      allow_downloads: existing?.allow_downloads ?? invite.allow_downloads ?? false,
      invite_to_plex_home: existing?.invite_to_plex_home ?? invite.invite_to_plex_home ?? false,
      allow_live_tv: existing?.allow_live_tv ?? invite.allow_live_tv ?? false,
      allow_4k_transcode: existing?.allow_4k_transcode ?? invite.allow_4k_transcode ?? true,
      server_nickname: existing?.server_nickname ?? server.server_nickname ?? server.name ?? null,
      service_type: existing?.service_type ?? server.service_type,
      is_override: existing?.is_override ?? false
    };
  });
};

export const InviteCard = ({
  invite,
  selected,
  onToggleSelect,
  onEdit,
  onViewDetail,
  onCopyLink, onOpen,
  featureMeta,
  getServiceBadgeClass,
  getServiceIcon
}: InviteCardProps) => {
  const { formatTimestamp } = useAccountDisplay();
  const subscriptions = useSubscriptionsFeature();
  const plans = invite.plans?.map((plan) => plan.name).join(', ');
  const perServerFeatures = resolveServerFeatures(invite);
  const hasMembershipDuration = Boolean(invite.membership_duration_days);
  const statusMeta = getInviteStatusMeta(invite);
  const expired = inviteIsExpired(invite);
  const uses = invite.uses_count ?? invite.current_uses ?? 0;
  const maxed = typeof invite.max_uses === 'number' && invite.max_uses > 0 && uses >= invite.max_uses;
  const usesLabel = `${uses} / ${invite.max_uses ?? '\u221e'}`;
  const [showAll, setShowAll] = useState(false);
  const sortedServers = (invite.servers ?? [])
    .slice()
    .sort((a, b) => (a.server_nickname || a.name || '').localeCompare(b.server_nickname || b.name || ''));
  // Past BUNCH_AFTER servers the boxes fold into the stack the user cards use.
  const bunched = sortedServers.length > BUNCH_AFTER;
  const stackServers = sortedServers.map((server) => ({
    uuid: String(server.id),
    server_id: server.id,
    server_nickname: server.server_nickname || server.name || 'Unnamed server',
    service_type: server.service_type
  }));
  const unavailableServers = sortedServers.filter((server) => server.effective_active === false).length;
  const serverBoxes = sortedServers.map((server) => {
    const libs = (invite.libraries ?? []).filter(lib => lib.server_id === server.id);

    const serverFeatures = perServerFeatures.find((sf) => sf.server_id === server.id);

    const featureBadges = featureMeta
      .filter((meta) => {
        if (meta.onlyServices?.length && !meta.onlyServices.includes((server.service_type || '').toLowerCase())) {
          return false;
        }
        return Boolean(serverFeatures?.[meta.key]);
      })
      .map((meta) => (
        <span
          key={`${server.id}-${meta.key}`}
          className={`inline-flex items-center gap-1 rounded-full border px-2 py-1 text-[11px] font-semibold ${meta.className}`}
        >
          <FontAwesomeIcon icon={meta.icon} className="h-3 w-3" />
          {meta.label}
        </span>
      ));

    const serverUnavailable = server.effective_active === false;
    const serverIsActive = server.is_active !== false;
    const serviceEnabled = server.service_enabled !== false;
    const overlayLabel = !serverIsActive
      ? 'Server Disabled'
      : !serviceEnabled
        ? 'Service Disabled'
        : null;
    const showOverlay = serverUnavailable && overlayLabel;

    return (
      <div
        key={server.id}
        style={serverColorStyle(server.service_type, server.color)}
        className={`relative rounded-lg border border-border/60 bg-muted/40 px-3 py-2 space-y-2 ${serverUnavailable ? 'opacity-70' : ''}`}
      >
        {showOverlay ? (
          <div className="absolute inset-0 z-10 flex items-center justify-center rounded-lg bg-slate-900/70 text-xs font-semibold uppercase tracking-wide text-white mb-0">
            {overlayLabel}
          </div>
        ) : null}
        <div className="flex items-center gap-2 pb-1 border-b border-border/40">
          {getServiceIcon(server.service_type, 'w-4 h-4')}
          <span className="text-sm font-semibold text-foreground">
            {server.server_nickname || server.name || 'Unnamed server'}
          </span>
          {serverUnavailable && !showOverlay ? (
            <span className="text-[10px] uppercase tracking-wider font-medium text-amber-600">
              Unavailable
            </span>
          ) : null}
        </div>
        <div className="flex flex-wrap gap-2">
          {invite.grants_all_libraries ? (
            <span className="inline-flex items-center gap-1 rounded-full border px-2 py-1 text-[11px] font-semibold bg-green-500/10 text-green-500 border-green-500/20">
              <FontAwesomeIcon icon={faInfinity} className="h-3 w-3" />
              All Libraries
            </span>
          ) : libs.length ? (
            libs.map((library) => (
              <span
                key={`${server.id}-${library.id}-${library.name}`}
                className={`inline-flex items-center gap-1 rounded-full border px-2 py-1 text-[11px] font-semibold ${getServiceBadgeClass(library.service_type)}`}
                title={`${library.name} (${library.server_name})`}
              >
                <FontAwesomeIcon icon={faFolder} className="h-3 w-3" />
                {library.name}
              </span>
            ))
          ) : (
            <span className="inline-flex items-center gap-1 rounded-full border px-2 py-1 text-[11px] font-semibold bg-muted text-muted-foreground border-border">
              <FontAwesomeIcon icon={faQuestion} className="h-3 w-3" />
              No Libraries
            </span>
          )}
          {featureBadges}
        </div>
      </div>
    );
  });

  return (
    <Card
      className={`relative gap-2 py-3 overflow-hidden border transition-all duration-200 ease-in-out group ${onToggleSelect ? 'cursor-pointer' : ''} ${
        selected ? 'ring-2 ring-primary shadow-xl -translate-y-0.5' : 'hover:shadow-lg'
      }`}
      onClick={() => onToggleSelect?.(invite.id)}
    >

      {/* Selection Checkbox */}
      {onToggleSelect ? <div className={`absolute top-2 right-2 z-10 transition-opacity duration-200 ${selected ? 'opacity-100' : 'opacity-0 group-hover:opacity-100'}`}>
        <Checkbox
          checked={selected}
          onCheckedChange={() => onToggleSelect(invite.id)}
          onClick={(e) => e.stopPropagation()}
        />
      </div> : null}

      <CardHeader className="relative z-10 gap-0">
        <div className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-2 flex-wrap">
            {onCopyLink ? <button
              className="font-semibold text-primary text-left hover:underline underline-offset-4 p-0"
              title="Click to copy invite link"
              onClick={(e) => {
                e.stopPropagation();
                onCopyLink(invite);
              }}
            >
              {invite.custom_path || invite.token}
            </button> : <span className="font-semibold">{invite.custom_path || invite.token}</span>}
            {onOpen ? <a
              href="#"
              target="_blank"
              rel="noopener noreferrer"
              className="text-muted-foreground hover:text-foreground p-0"
              title="Open link in new tab"
              onClick={(e) => { e.preventDefault(); e.stopPropagation(); onOpen(invite); }}
            >
              <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="h-2 w-2" />
            </a> : null}
          </div>
          <span
            className={`inline-flex items-center gap-1 rounded-full border px-2 py-1 text-xs font-medium ${statusMeta.className}`}
          >
            <FontAwesomeIcon icon={faCircleDot} className="h-2 w-2" />
            {statusMeta.label}
          </span>
        </div>
      </CardHeader>

      <CardContent className="relative z-10 flex h-full flex-col space-y-4">
        {/* Dates + Usage */}
        <div className="flex flex-col gap-1.5 text-xs">
          <DetailRow icon={faCalendarPlus} iconClassName="text-blue-400" label="Created:" title={`Created: ${invite.created_at ? formatTimestamp(invite.created_at) : 'Unknown'}`}>
            {invite.created_at ? formatTimestamp(invite.created_at, 'date') : '—'}
          </DetailRow>
          <DetailRow
            icon={faClock}
            iconClassName={expired ? 'text-destructive' : invite.expires_at ? 'text-amber-500' : 'text-blue-400'}
            label="Expiration:"
            title={`Expiration: ${invite.expires_at ? formatTimestamp(invite.expires_at) : 'Never'}`}
            valueClassName={expired ? 'text-destructive' : undefined}
          >
            {invite.expires_at ? formatTimestamp(invite.expires_at, 'date') : 'Never'}
          </DetailRow>
          <DetailRow icon={faUsers} iconClassName={maxed ? 'text-amber-500' : 'text-blue-400'} label="Uses:" title={`Uses: ${usesLabel}`}>
            {usesLabel}
          </DetailRow>
          {plans ? <DetailRow icon={faCreditCard} iconClassName="text-blue-400" label={invite.plans?.length === 1 ? 'Plan:' : 'Plans:'} title={`People can join: ${plans}`}>{plans}</DetailRow>
            : subscriptions ? <DetailRow icon={faCreditCard} iconClassName={invite.show_subscriptions ? 'text-blue-400' : 'text-muted-foreground'} label="Subscriptions:" title={invite.show_subscriptions ? 'People who join see the plans and their prices' : 'People who join see no plans or prices'}>{invite.show_subscriptions ? 'Shown' : 'Hidden'}</DetailRow> : null}
        </div>

        {/* Content: Servers, Libraries, Features */}
        <div className="space-y-3 text-sm flex-1">
          {/* Server Details grouped by server */}
          <div className="space-y-2">
            <div className="flex items-center gap-2 text-xs font-semibold text-muted-foreground uppercase tracking-wide">
              <FontAwesomeIcon icon={faServer} className="h-3 w-3" /> Server Access
            </div>
            <div className="space-y-2">
              {sortedServers.length === 0 ? (
                <span className="text-xs text-muted-foreground">No servers</span>
              ) : bunched ? (
                <>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <ServerStack
                      servers={stackServers}
                      label={`${showAll ? 'Hide' : 'Show'} the ${sortedServers.length} servers`}
                      expanded={showAll}
                      onOpen={() => setShowAll((value) => !value)}
                    />
                    {unavailableServers > 0 ? <span className="text-xs text-amber-600">{unavailableServers} unavailable</span> : null}
                  </div>
                  {showAll && serverBoxes}
                </>
              ) : (
                serverBoxes
              )}
            </div>
          </div>

          {/* Membership Duration */}
          {hasMembershipDuration && (
            <div className="flex flex-wrap gap-2">
              <span className="inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs font-semibold bg-orange-500/10 text-orange-500 border-orange-500/20">
                <FontAwesomeIcon icon={faClock} className="h-3 w-3" />
                {invite.membership_duration_days} days
              </span>
            </div>
          )}

          {/* Discord Requirements */}
          {(invite.require_discord_auth || invite.require_discord_guild_membership) && (
            <div className="space-y-1">
              <div className="flex items-center gap-2 text-xs font-semibold text-muted-foreground uppercase tracking-wide">
                <FontAwesomeIcon icon={faDiscord} className="h-3 w-3" /> Discord
              </div>
              <div className="flex flex-wrap gap-2">
                {invite.require_discord_auth && (
                  <span className="inline-flex items-center gap-1 text-[11px] rounded-full border px-2 py-1 text-xs font-semibold bg-[#5865F2]/10 text-[#5865F2] border-[#5865F2]/20">
                    <FontAwesomeIcon icon={faLink} className="h-3 w-3" />
                    Auth Required
                  </span>
                )}
                {invite.require_discord_guild_membership && (
                  <span className="inline-flex items-center gap-1 text-[11px] rounded-full border px-2 py-1 text-xs font-semibold bg-[#5865F2]/10 text-[#5865F2] border-[#5865F2]/20">
                    <FontAwesomeIcon icon={faUsers} className="h-3 w-3" />
                    Guild Required
                  </span>
                )}
              </div>
            </div>
          )}
        </div>

        {/* Actions Footer */}
        <div className="flex justify-end gap-2 pt-3 border-t" onClick={(e) => e.stopPropagation()}>
          <Button
            variant="ghost"
            size="sm"
            title="View usage" aria-label="View usage"
            onClick={(e) => {
              e.stopPropagation();
              onViewDetail(invite);
            }}
          >
            <FontAwesomeIcon icon={faChartLine} className="h-4 w-4" />
          </Button>
          {onEdit ? <Button
            variant="ghost"
            size="sm"
            title={invite.is_archived ? 'Archived invites cannot be edited' : 'Edit Invite'}
            disabled={invite.is_archived}
            onClick={(e) => {
              e.stopPropagation();
              onEdit(invite);
            }}
          >
            <FontAwesomeIcon icon={faPenToSquare} className="h-4 w-4" />
          </Button> : null}
        </div>
      </CardContent>
    </Card>
  );
};

export default InviteCard;
