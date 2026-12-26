import { formatCalendarDate } from '../../util/calendarDates';
import { invitationPayload, liveTVServiceTypes, transcodePolicyServiceTypes } from '../../lib/invitations';
import { useEffect, useMemo, useRef, useState } from 'react';
import { requestJson } from '../../util/apiClient';
import { Input } from '../ui/input';
import { Switch } from '../ui/switch';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '../ui/collapsible';
import { Button } from '@/components/ui/button';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { ServiceIcon } from '@/components';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faCalendar,
  faCalendarDays,
  faCheck,
  faChevronDown,
  faClock,
  faCog,
  faCreditCard,
  faDownload,
  faFilm,
  faHashtag,
  faHome,
  faLink,
  faPhotoFilm,
  faPlus,
  faRobot,
  faRotate,
  faServer,
  faShieldHalved,
  faTicketSimple,
  faTv,
  faUsers
} from '@fortawesome/free-solid-svg-icons';
import { faDiscord } from '@fortawesome/free-brands-svg-icons';
import { Spinner } from '@/components/ui/spinner'
import { useMediaQuery } from '../../store/mediaQueryStore';
import { capacityTone, homeCapacityLabel, memberCapacityLabel, readMemberCapacity, type MemberCapacity } from '../../lib/memberCapacity';
import { serverColorStyle } from '@/lib/serverColor';
import { shake, useUnsavedWarning } from '@/hooks/useUnsavedWarning';
import { ChangedMark } from '@/components/common/ChangedMark';
import { LibraryAccessPicker } from '@/components/common/LibraryAccessPicker';
import { Choice } from '../subscriptions/Choice';
import { joinTerms, type Plan } from '../../lib/plans';

export type InviteFormValues = {
  /** The plans people pick from, instead of servers of its own. */
  plan_ids?: number[] | null;
  /** Whether people who join with it see subscriptions. */
  show_subscriptions?: boolean;
	all_library_server_ids?: number[];
  custom_path?: string;
  expires_at?: string | null;
  original_expires_at?: string | null;
  max_uses?: number | null;
  membership_expires_at?: string | null;
	membership_duration_days?: number | null;
  allow_downloads?: boolean;
  is_active?: boolean;
  server_ids?: number[];
  grant_library_ids?: string[];
  invite_to_plex_home?: boolean;
  allow_live_tv?: boolean;
  allow_4k_transcode?: boolean;
  require_discord_auth?: boolean;
  require_discord_guild_membership?: boolean;
  grant_purge_whitelist?: boolean;
  grant_bot_whitelist?: boolean;
   server_features?: {
    server_id: number;
    allow_downloads?: boolean | null;
    invite_to_plex_home?: boolean | null;
    allow_live_tv?: boolean | null;
    allow_4k_transcode?: boolean | null;
  }[];
};

type Library = {
  id: string;
  name: string;
  external_id?: string;
};

type Server = {
  id: number;
  server_nickname: string;
  service_type: string;
  color?: string;
  is_active: boolean;
  service_enabled?: boolean;
  effective_active?: boolean;
  invite_capabilities?: {
    supports_library_scoped_grants?: boolean;
  };
  libraries?: Library[];
  loadingLibraries?: boolean;
  librariesUnavailable?: boolean;
  member_capacity?: MemberCapacity | null;
};

type ServerFeatureState = {
  allow_downloads?: boolean;
  invite_to_plex_home?: boolean;
  allow_live_tv?: boolean;
  allow_4k_transcode?: boolean;
};

type InviteModalProps = {
  open: boolean;
  onClose: () => void;
  onSubmit: (values: InviteFormValues) => Promise<void> | void;
  initialValues?: InviteFormValues;
  isEditing?: boolean;
  loading?: boolean;
  // Whether Discord is set up enough to require sign-in or server membership.
  discord?: { ready: boolean; membership: boolean };
  // The plans an invite can offer, while Subscriptions is on.
  plans?: Plan[];
  // People can pay for them through Stripe.
  payFirst?: readonly number[];
};

const defaultValues: InviteFormValues = {
  custom_path: '',
  expires_at: null,
  max_uses: null,
  membership_expires_at: null,
  allow_downloads: false,
  is_active: true,
  server_ids: [],
  grant_library_ids: [],
  invite_to_plex_home: false,
  allow_live_tv: false,
  allow_4k_transcode: true,
  require_discord_auth: false,
  require_discord_guild_membership: false,
  grant_purge_whitelist: false,
  grant_bot_whitelist: false,
  server_features: []
};

const LIBRARY_TOKEN_SEPARATOR = '::';

const supportsPerLibraryAccess = (server?: Server | null): boolean =>
  server?.invite_capabilities?.supports_library_scoped_grants !== false;

const getLibraryId = (library: Library): string | null => {
  const id = library.id;
  return id ? String(id) : null;
};

const getScopedLibraryToken = (serverId: number, libraryId: string): string =>
  `${serverId}${LIBRARY_TOKEN_SEPARATOR}${libraryId}`;

const parseScopedLibraryToken = (token: string): { serverId: number; libraryId: string } | null => {
  const separatorIndex = token.indexOf(LIBRARY_TOKEN_SEPARATOR);
  if (separatorIndex <= 0) return null;

  const serverPart = token.slice(0, separatorIndex);
  const libraryPart = token.slice(separatorIndex + LIBRARY_TOKEN_SEPARATOR.length);
  if (!serverPart || !libraryPart || !/^\d+$/.test(serverPart)) return null;

  return { serverId: Number(serverPart), libraryId: libraryPart };
};

// What the dialog opened with, to tell which options changed and to reset.
type InviteDraft = {
  form: InviteFormValues;
  serverIds: number[];
  libraries: string[];
  features: Record<number, ServerFeatureState>;
};

const featureFor = (form: InviteFormValues, features: Record<number, ServerFeatureState>, serverId: number): ServerFeatureState => ({
  allow_downloads: form.allow_downloads ?? false,
  invite_to_plex_home: form.invite_to_plex_home ?? false,
  allow_live_tv: form.allow_live_tv ?? false,
  allow_4k_transcode: form.allow_4k_transcode ?? true,
  ...(features[serverId] || {}),
});

// Form fields compared as entered: an empty field and a missing one match.
const draftField = (value: unknown): string => (value === null || value === undefined || value === false ? '' : Array.isArray(value) ? JSON.stringify(value) : String(value));
const comparedFields = ['plan_ids', 'show_subscriptions', 'custom_path', 'expires_at', 'max_uses', 'membership_expires_at', 'require_discord_auth', 'require_discord_guild_membership', 'grant_purge_whitelist'] as const;

const draftKey = (draft: InviteDraft): string => {
  const serverIds = [...draft.serverIds].sort((a, b) => a - b);
  return JSON.stringify({
    fields: comparedFields.map(field => draftField(draft.form[field])),
    allLibraries: serverIds.filter(id => draft.form.all_library_server_ids?.includes(id)),
    serverIds,
    libraries: [...draft.libraries].sort(),
    features: serverIds.map(id => featureFor(draft.form, draft.features, id)),
  });
};

const listNames = (names: string[]) => names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;

export const InviteModal = ({ open, onClose, onSubmit, initialValues, isEditing, loading, discord, plans, payFirst }: InviteModalProps) => {
  const [form, setForm] = useState<InviteFormValues>(defaultValues);
  const [servers, setServers] = useState<Server[]>([]);
  const [selectedServerIds, setSelectedServerIds] = useState<Set<number>>(new Set());
  const [selectedLibraries, setSelectedLibraries] = useState<Set<string>>(new Set());
  const [serverFeatures, setServerFeatures] = useState<Record<number, ServerFeatureState>>({});
  const [loadingServers, setLoadingServers] = useState(true);
  const [serverError, setServerError] = useState<string | null>(null);
  // Set when a save is tried with no server; the footer explains until one is picked.
  const [missingServer, setMissingServer] = useState(false);
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [section, setSection] = useState('servers');
  const desktop = useMediaQuery('(min-width: 1024px)');
  const editingMode = isEditing ?? Boolean(initialValues);
  const baseline = useRef<InviteDraft | null>(null);
  const current: InviteDraft = { form, serverIds: [...selectedServerIds], libraries: [...selectedLibraries], features: serverFeatures };
  const base = baseline.current;
  const dirty = base !== null && draftKey(current) !== draftKey(base);
  const fieldChanged = (field: typeof comparedFields[number]) => base !== null && draftField(form[field]) !== draftField(base.form[field]);
  const wasSelected = (serverId: number) => base !== null && base.serverIds.includes(serverId);
  const libraryChanged = (serverId: number, libraryId: string) => {
    const token = getScopedLibraryToken(serverId, libraryId);
    return wasSelected(serverId) && selectedLibraries.has(token) !== base!.libraries.includes(token);
  };
  const featureChanged = (serverId: number, feature: keyof ServerFeatureState) =>
    wasSelected(serverId) && selectedServerIds.has(serverId) && featureFor(base!.form, base!.features, serverId)[feature] !== featureFor(form, serverFeatures, serverId)[feature];
  const allPlatformsChanged = (serverId: number) =>
    wasSelected(serverId) && Boolean(form.all_library_server_ids?.includes(serverId)) !== Boolean(base!.form.all_library_server_ids?.includes(serverId));
  const serverChanged = (serverId: number) => {
    if (base === null) return false;
    if (selectedServerIds.has(serverId) !== wasSelected(serverId)) return true;
    if (!selectedServerIds.has(serverId)) return false;
    const tokens = (list: Iterable<string>) => [...list].filter(token => parseScopedLibraryToken(token)?.serverId === serverId).sort().join(',');
    return tokens(selectedLibraries) !== tokens(base.libraries) || allPlatformsChanged(serverId)
      || (['allow_downloads', 'invite_to_plex_home', 'allow_live_tv', 'allow_4k_transcode'] as const).some(feature => featureChanged(serverId, feature));
  };
  // Closing with unsaved changes is held: the footer turns red and the dialog
  // shakes until the changes are saved or reset. Saving with no server does the same.
  const anchor = useRef<HTMLDivElement>(null);
  const dialogTarget = useMemo(() => ({ get current() { return anchor.current?.closest<HTMLElement>('[role="dialog"]') ?? null; } }), []);
  const { warning: closeWarning, warn: warnClose } = useUnsavedWarning(dirty, dialogTarget);

  const isServerEffectivelyActive = (server?: Server | null) => server?.effective_active !== false;

  const visibleServers = useMemo(
    () => servers.filter((server) => isServerEffectivelyActive(server)),
    [servers]
  );
  const displayServers = useMemo(() => {
    if (!editingMode) return visibleServers;
    return servers.filter(
      (server) => isServerEffectivelyActive(server) || selectedServerIds.has(server.id)
    );
  }, [editingMode, servers, selectedServerIds, visibleServers]);
  const serverById = useMemo(() => {
    const byId = new Map<number, Server>();
    servers.forEach((server) => byId.set(server.id, server));
    return byId;
  }, [servers]);
  const selectedServerCount = selectedServerIds.size;
  const selectedLibraryCount = useMemo(
    () =>
      Array.from(selectedLibraries).filter((token) => {
        const parsed = parseScopedLibraryToken(token);
        if (!parsed) return false;
        const server = serverById.get(parsed.serverId);
        return !server || supportsPerLibraryAccess(server);
      }).length,
    [selectedLibraries, serverById]
  );
  const givesPlans = Array.isArray(form.plan_ids);
  const offeredPlans = (plans ?? []).filter(item => !item.archived_at || form.plan_ids?.includes(item.id));
  const chosenPlans = offeredPlans.filter(item => form.plan_ids?.includes(item.id));
  const togglePlan = (id: number) => {
    setServerError(null);
    // They are shown in the order of the plans page.
    setForm(prev => ({ ...prev, plan_ids: offeredPlans.map(item => item.id).filter(item => (item === id) !== Boolean(prev.plan_ids?.includes(item))) }));
  };
  const expiresLabel = form.expires_at ? formatCalendarDate(form.expires_at) : 'Never';
  const maxUsesLabel = form.max_uses || form.max_uses === 0 ? form.max_uses : 'Unlimited';

  const isLibrarySelectedForServer = (serverId: number, libraryId: string): boolean => {
    const scopedToken = getScopedLibraryToken(serverId, libraryId);
    return selectedLibraries.has(scopedToken);
  };

  useEffect(() => {
    if (open) {
      loadServers();
    }
  }, [open]);

  useEffect(() => {
    if (open) {
      const nextForm = { ...defaultValues, ...initialValues };
      if (nextForm.require_discord_guild_membership) {
        nextForm.require_discord_auth = true;
      }
      setForm(nextForm);
      setSelectedServerIds(new Set(initialValues?.server_ids || []));
      const initialLibraryTokens = (initialValues?.grant_library_ids || []).filter((token) =>
        Boolean(parseScopedLibraryToken(token))
      );
      setSelectedLibraries(new Set(initialLibraryTokens));
      const featureMap: Record<number, ServerFeatureState> = {};
      (initialValues?.server_features || []).forEach((sf) => {
        featureMap[sf.server_id] = {
          allow_downloads: sf.allow_downloads ?? initialValues?.allow_downloads ?? false,
          invite_to_plex_home: sf.invite_to_plex_home ?? initialValues?.invite_to_plex_home ?? false,
          allow_live_tv: sf.allow_live_tv ?? initialValues?.allow_live_tv ?? false,
          allow_4k_transcode: sf.allow_4k_transcode ?? initialValues?.allow_4k_transcode ?? true,
        };
      });
      setServerFeatures(featureMap);
      baseline.current = { form: nextForm, serverIds: initialValues?.server_ids || [], libraries: initialLibraryTokens, features: featureMap };
    } else {
      baseline.current = null;
      setForm(defaultValues);
      setSelectedServerIds(new Set());
      setSelectedLibraries(new Set());
      setAdvancedOpen(false);
      setServerFeatures({});
    }
  }, [initialValues, open]);

  useEffect(() => {
    if (!open || loadingServers || selectedServerIds.size === 0) return;
    selectedServerIds.forEach((serverId) => {
      const server = servers.find((s) => s.id === serverId);
      if (server && supportsPerLibraryAccess(server) && !server.libraries && !server.loadingLibraries) {
        if (!isServerEffectivelyActive(server)) {
          setServers((prev) =>
            prev.map((s) =>
              s.id === serverId
                ? { ...s, libraries: [], librariesUnavailable: true, loadingLibraries: false }
                : s
            )
          );
          return;
        }
        void loadLibrariesForServer(serverId, false, false);
      }
    });
  }, [open, loadingServers, selectedServerIds, servers]);

  const clearSelectedLibrariesForServer = (serverId: number) => {
    setSelectedLibraries((prev) => {
      let changed = false;
      const next = new Set<string>();
      prev.forEach((token) => {
        const parsed = parseScopedLibraryToken(token);
        if (parsed?.serverId === serverId) {
          changed = true;
          return;
        }
        next.add(token);
      });
      return changed ? next : prev;
    });
  };

  const loadServers = async () => {
    setLoadingServers(true);
    try {
      const [response, providers] = await Promise.all([
        requestJson<{ data: Server[] }>('/api/servers'),
        requestJson<{ data: { id: string; capabilities: string[] }[] }>('/api/providers'),
      ]);
      const supported = new Set(providers.data.filter(p => p.capabilities.includes('invitations.redeem')).map(p => p.id));
      setServers(response.data.filter(s => supported.has(s.service_type.toLowerCase())).map(s => ({ ...s, member_capacity: readMemberCapacity(s.member_capacity) })));
    } catch (error) {
      console.error('Failed to load servers:', error);
    } finally {
      setLoadingServers(false);
    }
  };

  const loadLibrariesForServer = async (
    serverId: number,
    forceRefresh = false,
    autoSelectLibraries = true
  ) => {
    const targetServer = servers.find((s) => s.id === serverId);
    if (targetServer && !supportsPerLibraryAccess(targetServer)) {
      clearSelectedLibrariesForServer(serverId);
      return;
    }
    if (!isServerEffectivelyActive(targetServer)) {
      setServers((prev) =>
        prev.map((s) =>
          s.id === serverId
            ? { ...s, libraries: [], librariesUnavailable: true, loadingLibraries: false }
            : s
        )
      );
      setServerError('Libraries are unavailable because this server or its media service is disabled.');
      return;
    }
    setServers((prev) =>
      prev.map((s) => (s.id === serverId ? { ...s, loadingLibraries: true } : s))
    );

    try {
      if (forceRefresh) await requestJson(`/api/servers/${serverId}/sync-libraries`, { method: 'POST' });
      const response = await requestJson<{ data: { external_id: string; name: string }[] }>(`/api/libraries?server_id=${serverId}`);
      const libraries: Library[] = response.data.map(l => ({ id: l.external_id, external_id: l.external_id, name: l.name }));
      if (Array.isArray(libraries)) {
        setServers(prev => prev.map(s => s.id === serverId ? { ...s, libraries, loadingLibraries: false } : s));
        if (autoSelectLibraries) {
          const libraryIds = libraries.map(
            (lib: Library) => getLibraryId(lib)
          );
          setSelectedLibraries((prev) => {
            const next = new Set(prev);
            libraryIds.forEach((id: string | null) => {
              if (id) next.add(getScopedLibraryToken(serverId, id));
            });
            return next;
          });
        }
      }
    } catch (error) {
      console.error('Failed to load libraries:', error);
      setServers((prev) =>
        prev.map((s) =>
          s.id === serverId
            ? { ...s, loadingLibraries: false, librariesUnavailable: true, libraries: s.libraries ?? [] }
            : s
        )
      );
    }
  };

  const toggleServer = (serverId: number) => {
    setServerError(null);
    const next = new Set(selectedServerIds);

    if (next.has(serverId)) {
      next.delete(serverId);
      clearSelectedLibrariesForServer(serverId);
      setServerFeatures((prev) => {
        const updated = { ...prev };
        delete updated[serverId];
        return updated;
      });
    } else {
      next.add(serverId);
      const server = servers.find((s) => s.id === serverId);
      if (server && !supportsPerLibraryAccess(server)) {
        clearSelectedLibrariesForServer(serverId);
      } else if (server && !server.libraries) {
        if (!isServerEffectivelyActive(server)) {
          setServerError('Libraries are unavailable because this server or its media service is disabled.');
          setServers((prev) =>
            prev.map((s) =>
              s.id === serverId
                ? { ...s, libraries: [], librariesUnavailable: true, loadingLibraries: false }
                : s
            )
          );
        } else {
        void loadLibrariesForServer(serverId);
        }
      } else if (server?.libraries) {
        const libIds = server.libraries.map((lib) => getLibraryId(lib));
        setSelectedLibraries((prev) => {
          const updated = new Set(prev);
          libIds.forEach((id) => {
            if (id) updated.add(getScopedLibraryToken(serverId, id));
          });
          return updated;
        });
      }
      setServerFeatures((prev) => {
        if (prev[serverId]) return prev;
        return {
          ...prev,
          [serverId]: {
            allow_downloads: form.allow_downloads ?? false,
            invite_to_plex_home: form.invite_to_plex_home ?? false,
            allow_live_tv: form.allow_live_tv ?? false,
            allow_4k_transcode: form.allow_4k_transcode ?? true
          }
        };
      });
    }

    setSelectedServerIds(next);
  };

  const toggleLibrary = (serverId: number, libraryId: string) => {
    const server = servers.find((s) => s.id === serverId);
    if (server && !supportsPerLibraryAccess(server)) {
      return;
    }
    const scopedToken = getScopedLibraryToken(serverId, libraryId);
    setSelectedLibraries((prev) => {
      const next = new Set(prev);
      if (next.has(scopedToken)) {
        next.delete(scopedToken);
      } else {
        next.add(scopedToken);
      }
      return next;
    });
  };

  const selectAllLibraries = (serverId: number) => {
    const server = servers.find((s) => s.id === serverId);
    if (server && !supportsPerLibraryAccess(server)) {
      return;
    }
    if (server?.libraries) {
      const libIds = server.libraries.map((lib) => getLibraryId(lib));
      setSelectedLibraries((prev) => {
        const next = new Set(prev);
        libIds.forEach((id) => {
          if (id) next.add(getScopedLibraryToken(serverId, id));
        });
        return next;
      });
    }
  };

  const deselectAllLibraries = (serverId: number) => {
    const server = servers.find((s) => s.id === serverId);
    if (server && !supportsPerLibraryAccess(server)) {
      clearSelectedLibrariesForServer(serverId);
      return;
    }
    if (server?.libraries) {
      const libIds = server.libraries.map((lib) => getLibraryId(lib));
      setSelectedLibraries((prev) => {
        const next = new Set(prev);
        libIds.forEach((id) => {
          if (!id) return;
          next.delete(getScopedLibraryToken(serverId, id));
        });
        return next;
      });
    }
  };

  const handleChange = (field: keyof InviteFormValues) => (event: React.ChangeEvent<HTMLInputElement>) => {
    const value = event.target.type === 'checkbox' ? event.target.checked : event.target.value;
    setForm((prev) => ({ ...prev, [field]: value }));
  };

  const handleDiscordRequirementToggle = (
    field: 'require_discord_auth' | 'require_discord_guild_membership',
    value: boolean
  ) => {
    setForm((prev) => {
      const next = { ...prev, [field]: value };
      if (field === 'require_discord_guild_membership' && value) {
        next.require_discord_auth = true;
      }
      if (field === 'require_discord_auth' && !value) {
        next.require_discord_guild_membership = false;
      }
      return next;
    });
  };

  const getServerFeature = (serverId: number): ServerFeatureState => ({
    allow_downloads: form.allow_downloads ?? false,
    invite_to_plex_home: form.invite_to_plex_home ?? false,
    allow_live_tv: form.allow_live_tv ?? false,
    allow_4k_transcode: form.allow_4k_transcode ?? true,
    ...(serverFeatures[serverId] || {})
  });

  const updateServerFeature = (serverId: number, next: Partial<ServerFeatureState>) => {
    setServerFeatures((prev) => ({
      ...prev,
      [serverId]: { ...getServerFeature(serverId), ...next }
    }));
  };

  const handleSubmit = async () => {
    if (givesPlans) {
      const planValues = { ...form, custom_path: form.custom_path?.trim() || undefined, server_ids: [], membership_expires_at: null };
      try { invitationPayload(planValues); } catch (error) { setServerError((error as Error).message); return; }
      await onSubmit(planValues);
      return;
    }
    if (selectedServerIds.size === 0) {
      setMissingServer(true);
      setSection('servers');
      shake(dialogTarget.current);
      return;
    }

    const expires_at = form.expires_at && form.expires_at.trim() !== '' ? form.expires_at : null;

    const serverFeaturePayload = Array.from(selectedServerIds).map((serverId) => {
      const features = getServerFeature(serverId);
      const isTofa = serverById.get(serverId)?.service_type.toLowerCase() === 'tofa';
      return {
        server_id: serverId,
        allow_downloads: isTofa ? false : (features.allow_downloads ?? false),
        invite_to_plex_home: features.invite_to_plex_home ?? false,
        allow_live_tv: features.allow_live_tv ?? false,
        allow_4k_transcode: features.allow_4k_transcode ?? true
      };
    });

    const allowDownloadsAny = serverFeaturePayload.some((f) => f.allow_downloads);
    const invitePlexAny = serverFeaturePayload.some((f) => f.invite_to_plex_home);
    const allowLiveTvAny = serverFeaturePayload.some((f) => f.allow_live_tv);
    const allow4kAny = serverFeaturePayload.some((f) => f.allow_4k_transcode ?? true);
    const requireDiscordGuild = form.require_discord_guild_membership ?? false;
    const requireDiscordAuth = (form.require_discord_auth ?? false) || requireDiscordGuild;
    const normalizedLibraryTokens = Array.from(selectedLibraries).filter((token) => {
      const parsed = parseScopedLibraryToken(token);
      if (!parsed) return false;
      const tokenServer = serverById.get(parsed.serverId);
      return !tokenServer || supportsPerLibraryAccess(tokenServer);
    });

    const submitData = {
      custom_path: form.custom_path?.trim() || undefined,
      expires_at,
      original_expires_at: form.original_expires_at,
      max_uses: form.max_uses ?? null,
      allow_downloads: allowDownloadsAny,
      is_active: form.is_active ?? true,
      invite_to_plex_home: invitePlexAny,
      allow_live_tv: allowLiveTvAny,
      allow_4k_transcode: allow4kAny,
      require_discord_auth: requireDiscordAuth,
      require_discord_guild_membership: requireDiscordGuild,
      membership_duration_days:
        form.membership_expires_at && form.membership_expires_at.trim() !== ''
          ? Math.max(
              1,
              Math.ceil(
                (new Date(form.membership_expires_at).getTime() - Date.now()) /
                  (1000 * 60 * 60 * 24)
              )
            )
          : null,
      grant_purge_whitelist: form.grant_purge_whitelist ?? false,
      grant_bot_whitelist: false, // WIP / disabled
      server_ids: Array.from(selectedServerIds),
      all_library_server_ids: Array.from(selectedServerIds).filter(id => serverById.get(id)?.service_type.toLowerCase() === 'romm'
        ? Boolean(form.all_library_server_ids?.includes(id) && getServerFeature(id).allow_downloads)
        : Boolean(initialValues?.all_library_server_ids?.includes(id) && serverById.get(id)?.service_type.toLowerCase() !== 'kavita' && (serverById.get(id)?.libraries ?? []).every(l => selectedLibraries.has(getScopedLibraryToken(id, String(l.id)))))),
      grant_library_ids: normalizedLibraryTokens,
      server_features: serverFeaturePayload
    };

    try { invitationPayload(submitData, servers); } catch (error) { setServerError((error as Error).message); return; }
    await onSubmit(submitData);
  };

  const groupedServers = displayServers.reduce((acc, server) => {
    const type = server.service_type || 'Unknown';
    if (!acc[type]) acc[type] = [];
    acc[type].push(server);
    return acc;
  }, {} as Record<string, Server[]>);

  const handleOpenChange = (value: boolean) => {
    if (value || loading) return;
    if (dirty) { warnClose(); return; }
    onClose();
  };

  const resetChanges = () => {
    if (!base) return;
    setForm(base.form);
    setSelectedServerIds(new Set(base.serverIds));
    setSelectedLibraries(new Set(base.libraries));
    setServerFeatures(base.features);
    setServerError(null);
    setMissingServer(false);
  };

  const noServerChosen = missingServer && !givesPlans && selectedServerIds.size === 0;
  const footerAlert = closeWarning || noServerChosen;
  const footerButtons = [
    noServerChosen
      ? <span key="message" role="alert" className="mr-auto self-center text-sm font-medium text-destructive">Select at least one server to create this invite.</span>
      : dirty && <span key="message" role="status" className={`mr-auto self-center text-sm font-medium ${closeWarning ? 'text-destructive' : ''}`}>{closeWarning ? 'Save or reset your changes before closing.' : 'Careful — you have unsaved changes!'}</span>,
    dirty && <Button key="reset" variant="ghost" onClick={resetChanges} disabled={loading}>Reset</Button>,
    <Button key="submit" onClick={handleSubmit} disabled={loading || (editingMode && !dirty)}>
      {loading ? (
        <>
          <Spinner className="mr-2 size-3" />
          Saving...
        </>
      ) : (
        <>
          <FontAwesomeIcon icon={faTicketSimple} className="mr-2" />
          {editingMode ? 'Update Invite' : 'Create Invite'}
        </>
      )}
    </Button>,
  ];

  const summary = [
    { label: 'Servers', value: givesPlans ? new Set(chosenPlans.flatMap(plan => plan.servers.map(server => server.server_id))).size : selectedServerCount, icon: faServer, color: 'text-primary' },
    givesPlans
      ? { label: 'Plans', value: chosenPlans.length, icon: faCreditCard, color: 'text-blue-400' }
      : { label: 'Libraries', value: selectedLibraryCount, icon: faPhotoFilm, color: 'text-blue-400' },
    { label: 'Expires', value: expiresLabel, icon: faCalendarDays, color: 'text-yellow-400' },
    { label: 'Max Uses', value: maxUsesLabel, icon: faHashtag, color: 'text-emerald-500' },
  ];

  const linkFields = (
    <label className="space-y-1 block">
      <div className="flex items-center gap-2 text-sm font-medium">
        <FontAwesomeIcon icon={faLink} className="text-primary" />
        Custom Path
        {fieldChanged('custom_path') && <ChangedMark />}
        <span className="ml-2 rounded border border-yellow-500/30 bg-yellow-500/10 px-2 py-0.5 text-[11px] font-semibold uppercase tracking-wide text-yellow-400">
          Optional
        </span>
      </div>
      <Input
        type="text"
        disabled={editingMode}
        title={editingMode ? 'The custom path cannot be changed after the invite is created' : undefined}
        value={form.custom_path ?? ''}
        onChange={handleChange('custom_path')}
        placeholder="e.g., besties or vip_access"
      />
      <span className="text-xs text-muted-foreground">
        Leave blank to auto-generate a secure tokenized link.
      </span>
    </label>
  );

  const paidPlans = chosenPlans.filter(plan => plan.price && !plan.trial_days);
  const paidFirst = paidPlans.filter(plan => payFirst?.includes(plan.id)).map(plan => plan.name);
  const paidLater = paidPlans.filter(plan => !payFirst?.includes(plan.id)).map(plan => plan.name);
  const planFields = plans && (offeredPlans.length > 0 || givesPlans) ? (
    <div className="mb-4 space-y-3">
      <div className="flex items-start gap-2">
        <Choice<'servers' | 'plans'> label="What it gives" value={givesPlans ? 'plans' : 'servers'} options={[['servers', 'Servers you choose'], ['plans', 'Plans']]}
          onChange={(value) => { setServerError(null); setForm(prev => ({ ...prev, plan_ids: value === 'plans' ? prev.plan_ids ?? base?.form.plan_ids ?? [] : null })); }} />
        {fieldChanged('plan_ids') && <ChangedMark />}
      </div>
      {givesPlans ? (
        <>
          <ul className="divide-y overflow-hidden rounded-md border bg-background/60" aria-label="Plans">
            {offeredPlans.map(item => {
              const chosen = Boolean(form.plan_ids?.includes(item.id));
              return (
                <li key={item.id}>
                  <button type="button" aria-pressed={chosen} onClick={() => togglePlan(item.id)} className={`flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition-colors hover:bg-accent/40 ${chosen ? 'bg-primary/5' : ''}`}>
                    <span className="flex min-w-0 items-center gap-3">
                      <span className={`inline-flex size-8 shrink-0 items-center justify-center rounded-full border ${chosen ? 'border-primary text-primary' : 'border-border text-muted-foreground'}`}><FontAwesomeIcon icon={faCreditCard} className="text-sm" /></span>
                      <span className="min-w-0">
                        <span className="block font-semibold leading-tight wrap-break-word">{item.name}</span>
                        <span className="block text-xs text-muted-foreground">{joinTerms(item)}{item.archived_at ? ' · Archived' : ''}</span>
                      </span>
                    </span>
                    <FontAwesomeIcon icon={chosen ? faCheck : faPlus} className={`text-xs ${chosen ? 'text-primary' : 'text-muted-foreground'}`} />
                  </button>
                </li>
              );
            })}
          </ul>
          <p className="text-xs text-muted-foreground">
            {chosenPlans.length > 1 ? 'Whoever accepts picks one of these plans.' : 'Whoever accepts joins this plan. Choose more to let them pick.'}
            {paidFirst.length ? ` ${listNames(paidFirst)} ${paidFirst.length === 1 ? 'is' : 'are'} paid for with Stripe before their access is set up.` : ''}
            {paidLater.length ? ` MUM doesn’t collect the payment for ${listNames(paidLater)}: they join first and pay you.` : ''} The invite follows the plans when you change them.
          </p>
        </>
      ) : null}
    </div>
  ) : null;

  const subscriptionsField = plans ? (
    <div className="mb-4 rounded-lg border bg-background p-4">
      <div className="flex items-center justify-between gap-3">
        <div>
          <p id="invite-subscriptions" className="flex items-center gap-2 text-sm font-medium">Show them subscriptions{fieldChanged('show_subscriptions') && <ChangedMark />}</p>
          <p className="text-xs text-muted-foreground">{givesPlans ? 'Always on for an invite to a plan.' : form.show_subscriptions ? 'They see the plans you offer and can start one.' : 'They see no plans or prices and are never asked to pay. You manage their access yourself.'}</p>
        </div>
        <Switch aria-labelledby="invite-subscriptions" disabled={givesPlans} checked={givesPlans || form.show_subscriptions === true} onCheckedChange={(checked) => setForm(prev => ({ ...prev, show_subscriptions: checked }))} />
      </div>
    </div>
  ) : null;

  const serverFields = (
    <>
      {planFields}
      {subscriptionsField}
      {givesPlans ? null : loadingServers ? (
        <div className="text-center py-8">
          <Spinner className="h-8 w-8 text-primary mx-auto mb-2" />
          <p className="text-sm text-muted-foreground mt-2">Loading servers...</p>
        </div>
      ) : Object.keys(groupedServers).length === 0 ? (
        <div className="text-center py-8 rounded-lg border bg-muted/30">
          <FontAwesomeIcon icon={faServer} className="text-muted-foreground text-3xl mb-2" />
          <p className="text-sm text-muted-foreground">No servers available</p>
        </div>
      ) : (
        <div className="space-y-3">
          {Object.entries(groupedServers).map(([serviceType, serviceServers]) => (
            <div key={serviceType} className="overflow-hidden rounded-md border bg-background/60">
              <div className="flex items-center justify-between px-4 py-3">
                <div className="flex items-center gap-2">
                  <ServiceIcon
                    serviceType={serviceType}
                    className={serviceType.toLowerCase() === 'plex' ? 'w-5 h-5' : 'w-4 h-4'}
                  />
                  <span className="text-sm font-semibold uppercase tracking-wide">{serviceType}</span>
                </div>
                <span className="text-xs text-muted-foreground">
                  {serviceServers.filter((s) => selectedServerIds.has(s.id)).length} selected
                </span>
              </div>
              <div className="divide-y">
                {serviceServers.map((server) => {
                  const isSelected = selectedServerIds.has(server.id);
                  const isAvailable = isServerEffectivelyActive(server);
                  const supportsLibraryAccess = supportsPerLibraryAccess(server);
                  const librariesUnavailable = server.librariesUnavailable || !isAvailable;
                  const allLibraries = server.libraries || [];
                  const selectedCountForServer = supportsLibraryAccess
                    ? allLibraries.reduce((acc, lib) => {
                        const id = getLibraryId(lib);
                        return id && isLibrarySelectedForServer(server.id, id) ? acc + 1 : acc;
                      }, 0)
                    : 0;
                  const featureState = getServerFeature(server.id);

                  return (
                    <div key={server.id} style={serverColorStyle(server.service_type, server.color)} className={isSelected ? 'bg-primary/5' : ''}>
                      <button
                        type="button"
                        className="flex w-full items-center justify-between px-4 py-3 text-left hover:bg-accent/40 transition-colors"
                        onClick={() => toggleServer(server.id)}
                      >
                        <div className="flex items-center gap-3">
                          <span className={`inline-flex h-8 w-8 items-center justify-center rounded-full border ${isSelected ? 'border-primary text-primary' : 'border-border text-muted-foreground'}`}>
                            <ServiceIcon
                              serviceType={server.service_type}
                              className={server.service_type.toLowerCase() === 'plex' ? 'text-sm w-4 h-4' : 'text-sm'}
                            />
                          </span>
                          <div>
                            <p className="font-semibold leading-tight">{server.server_nickname}</p>
                            <p className="text-xs text-muted-foreground capitalize">{server.service_type}</p>
                          </div>
                        </div>
                        <div className="flex items-center gap-2 text-xs text-muted-foreground">
                          {serverChanged(server.id) && <ChangedMark />}
                          {server.member_capacity && (
                            <span className={capacityTone(server.member_capacity.state)} title={`${homeCapacityLabel(server.member_capacity)} in Plex Home`}>
                              {memberCapacityLabel(server.member_capacity)}
                            </span>
                          )}
                          <span>{supportsLibraryAccess ? `${selectedCountForServer} libraries` : 'No library controls'}</span>
                          {isSelected ? (
                            <FontAwesomeIcon icon={faCheck} className="text-primary" />
                          ) : (
                            <FontAwesomeIcon icon={faPlus} />
                          )}
                        </div>
                      </button>

                      {isSelected ? (
                        <div className="space-y-3 border-t px-4 py-3 bg-background/80">
                          {server.service_type.toLowerCase() === 'romm' ? (
                            <div className="rounded-md border bg-background px-3 py-2">
                              <div className="flex items-center justify-between">
                                <span className="flex items-center gap-2 text-sm font-medium">Grant all current and future platforms, including downloads{(allPlatformsChanged(server.id) || featureChanged(server.id, 'allow_downloads')) && <ChangedMark />}</span>
                                <Switch checked={Boolean(form.all_library_server_ids?.includes(server.id) && featureState.allow_downloads)} onCheckedChange={checked => {
                                  setForm(prev => ({ ...prev, all_library_server_ids: checked ? [...(prev.all_library_server_ids ?? []).filter(id => id !== server.id), server.id] : (prev.all_library_server_ids ?? []).filter(id => id !== server.id) }));
                                  updateServerFeature(server.id, { allow_downloads: checked });
                                }} />
                              </div>
                              <p className="text-[11px] text-muted-foreground mt-1">RomM couples reading with downloads. New accounts start enabled in the default group before restriction; existing sessions may remain after disable.</p>
                            </div>
                          ) : supportsLibraryAccess ? (
                            <>
                              <LibraryAccessPicker
                                label={server.service_type.toLowerCase() === 'kavita' ? 'Selected libraries only; future libraries are not included' : 'Library Access'}
                                libraries={allLibraries.flatMap(library => { const id = getLibraryId(library); return id ? [{ id, name: library.name || id }] : []; })}
                                isSelected={id => isLibrarySelectedForServer(server.id, id)}
                                onToggle={id => toggleLibrary(server.id, id)}
                                onAll={() => selectAllLibraries(server.id)}
                                onNone={() => deselectAllLibraries(server.id)}
                                changed={id => libraryChanged(server.id, id)}
                                fill={desktop}
                                actions={
                                  <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    onClick={() => loadLibrariesForServer(server.id, true, initialValues?.all_library_server_ids?.includes(server.id) ?? false)}
                                    disabled={!isAvailable}
                                    title={
                                      isAvailable
                                        ? 'Refresh libraries from server'
                                        : 'Libraries are unavailable while this server or its media service is disabled'
                                    }
                                  >
                                    <FontAwesomeIcon icon={faRotate} />
                                  </Button>
                                }
                                status={server.loadingLibraries ? (
                                  <div className="col-span-2 flex items-center justify-center gap-2 text-sm text-muted-foreground">
                                    <Spinner className="h-4 w-4 text-primary" />
                                    Loading libraries...
                                  </div>
                                ) : librariesUnavailable ? (
                                  <div className="col-span-2 text-center text-xs text-muted-foreground">
                                    Libraries are unavailable while this server or its media service is disabled.
                                  </div>
                                ) : undefined}
                              />
                            </>
                          ) : (
                            <div className="rounded-md border border-dashed bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
                              This service does not support per-user library access management. This invite grants server access only.
                            </div>
                          )}

                          <div className="space-y-3">
                              {server.service_type?.toLowerCase() === 'tofa' ? (
                                <div className="rounded-md border border-dashed bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
                                  Tofa onboarding invites send by email and configure library access only.
                                </div>
                              ) : (
                              <div className="rounded-md border bg-background px-3 py-2">
                                <div className="flex items-center justify-between">
                                  <div className="flex items-center gap-2 text-sm font-medium">
                                    <FontAwesomeIcon icon={faDownload} className="text-blue-400" />
                                    Allow Downloads
                                    {featureChanged(server.id, 'allow_downloads') && <ChangedMark />}
                                  </div>
                                  <Switch
                                    disabled={server.service_type.toLowerCase() === 'romm'}
                                    checked={featureState.allow_downloads ?? false}
                                    onCheckedChange={(checked) => {
                                      updateServerFeature(server.id, { allow_downloads: checked });
                                      setForm((prev) => ({ ...prev, allow_downloads: checked }));
                                    }}
                                  />
                                </div>
                                <p className="text-[11px] text-muted-foreground mt-1">Users can download media.</p>
                              </div>
                              )}

                              {server.service_type?.toLowerCase() === 'plex' ? (
                                <>
                                  <div className="rounded-md border bg-background px-3 py-2">
                                  <div className="flex items-center justify-between">
                                    <div className="flex items-center gap-2 text-sm font-medium">
                                      <FontAwesomeIcon icon={faHome} className="text-primary" />
                                      Plex Home
                                      {featureChanged(server.id, 'invite_to_plex_home') && <ChangedMark />}
                                    </div>
                                    <Switch
                                        checked={featureState.invite_to_plex_home ?? false}
                                        onCheckedChange={(checked) => {
                                          updateServerFeature(server.id, { invite_to_plex_home: checked });
                                          setForm((prev) => ({ ...prev, invite_to_plex_home: checked }));
                                        }}
                                      />
                                    </div>
                                    {server.member_capacity && <p className="text-[11px] text-muted-foreground mt-1">Also invites them into your Plex Home ({homeCapacityLabel(server.member_capacity)}).</p>}
                                    {featureState.invite_to_plex_home && server.member_capacity?.home_state === 'full' && <p className="text-[11px] text-destructive mt-1">Plex Home is full, so invitees can’t join this server while this is on.</p>}
                                  </div>
                                </>
                              ) : null}

                              {liveTVServiceTypes.includes(server.service_type?.toLowerCase() ?? '') ? (
                                <>
                                  <div className="rounded-md border bg-background px-3 py-2">
                                  <div className="flex items-center justify-between">
                                    <div className="flex items-center gap-2 text-sm font-medium">
                                      <FontAwesomeIcon icon={faTv} className="text-purple-400" />
                                      Live TV
                                      {featureChanged(server.id, 'allow_live_tv') && <ChangedMark />}
                                    </div>
                                    <Switch
                                        checked={featureState.allow_live_tv ?? false}
                                        onCheckedChange={(checked) => {
                                          updateServerFeature(server.id, { allow_live_tv: checked });
                                          setForm((prev) => ({ ...prev, allow_live_tv: checked }));
                                        }}
                                      />
                                    </div>
                                  </div>
                                </>
                              ) : null}

                              {transcodePolicyServiceTypes.includes(server.service_type?.toLowerCase() ?? '') ? (
                                  <div className="rounded-md border bg-background px-3 py-2">
                                  <div className="flex items-center justify-between">
                                    <div className="flex items-center gap-2 text-sm font-medium">
                                      <FontAwesomeIcon icon={faFilm} className="text-primary" />
                                      Allow 4K Transcode
                                      {featureChanged(server.id, 'allow_4k_transcode') && <ChangedMark />}
                                    </div>
                                    <Switch
                                        checked={featureState.allow_4k_transcode ?? true}
                                        onCheckedChange={(checked) => {
                                          updateServerFeature(server.id, { allow_4k_transcode: checked });
                                          setForm((prev) => ({ ...prev, allow_4k_transcode: checked }));
                                        }}
                                      />
                                    </div>
                                  </div>
                              ) : null}
                          </div>
                        </div>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            </div>
          ))}
        </div>
      )}
    </>
  );

  const limitFields = (
    <div className="space-y-3">
      <label className="space-y-1 block">
        <div className="flex items-center gap-2 text-sm font-medium">
          <FontAwesomeIcon icon={faCalendar} className="text-yellow-400" />
          Invite Expiration
          {fieldChanged('expires_at') && <ChangedMark />}
        </div>
        <Input
          type="date"
          value={form.expires_at ?? ''}
          onChange={handleChange('expires_at')}
        />
        <span className="text-xs text-muted-foreground">Empty = never expires.</span>
      </label>
      <label className="space-y-1 block">
        <div className="flex items-center gap-2 text-sm font-medium">
          <FontAwesomeIcon icon={faHashtag} className="text-primary" />
          Maximum Uses
          {fieldChanged('max_uses') && <ChangedMark />}
        </div>
        <Input
          type="number"
          value={form.max_uses ?? ''}
          onChange={handleChange('max_uses')}
          min="0"
          placeholder="Blank = unlimited"
        />
        <span className="text-xs text-muted-foreground">0 or blank means unlimited uses.</span>
      </label>
      {givesPlans ? <p className="text-xs text-muted-foreground">How long they have access comes from the plan.</p> : <label className="space-y-1 block">
        <div className="flex items-center gap-2 text-sm font-medium">
          <FontAwesomeIcon icon={faClock} className="text-yellow-400" />
          Membership Expiration
          {fieldChanged('membership_expires_at') && <ChangedMark />}
        </div>
        <Input
          type="date"
          value={form.membership_expires_at ?? ''}
          onChange={handleChange('membership_expires_at')}
        />
        <span className="text-xs text-muted-foreground">
          When access to granted libraries should end.
        </span>
      </label>}
    </div>
  );

  const discordFields = (
    <div className="space-y-3">
      {!discord?.ready && <p className="text-xs text-muted-foreground">Set up Discord under Settings → Integrations to use these.</p>}
      {discord?.ready && !discord.membership && <p className="text-xs text-muted-foreground">To require server membership, add your Discord server's invite link under Settings → Integrations → Discord.</p>}
              <div className="space-y-3">
                <div className="rounded-lg p-4 border bg-background">
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2">
                      <FontAwesomeIcon icon={faDiscord} className="text-blue-400 text-sm" />
                      <div>
                        <p className="flex items-center gap-2 font-medium text-sm">Require Discord Authentication{fieldChanged('require_discord_auth') && <ChangedMark />}</p>
                        <p className="text-xs text-muted-foreground">Invitees must link a Discord account.</p>
                      </div>
                    </div>
                    <Switch
                      disabled={!discord?.ready && !form.require_discord_auth}
                      title={discord?.ready ? undefined : 'Set up Discord under Settings → Integrations first'}
                      checked={form.require_discord_auth ?? false}
                      onCheckedChange={(checked) => handleDiscordRequirementToggle('require_discord_auth', checked)}
                    />
                  </div>
                </div>

                <div className="rounded-lg p-4 border bg-background">
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2">
                      <FontAwesomeIcon icon={faUsers} className="text-yellow-400 text-sm" />
                      <div>
                        <p className="flex items-center gap-2 font-medium text-sm">Require Discord Server Membership{fieldChanged('require_discord_guild_membership') && <ChangedMark />}</p>
                        <p className="text-xs text-muted-foreground">Invitees must be in your Discord server.</p>
                      </div>
                    </div>
                    <Switch
                      disabled={!discord?.membership && !form.require_discord_guild_membership}
                      title={discord?.membership ? undefined : "Add your Discord server's invite link under Settings → Integrations → Discord first"}
                      checked={form.require_discord_guild_membership ?? false}
                      onCheckedChange={(checked) => handleDiscordRequirementToggle('require_discord_guild_membership', checked)}
                    />
                  </div>
                </div>
              </div>
    </div>
  );

  const protectionFields = (
    <div className="space-y-3">
      <div className="rounded-lg p-4 border bg-background">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <FontAwesomeIcon icon={faShieldHalved} className="text-blue-400 text-sm" />
            <div>
              <p className="flex items-center gap-2 font-medium text-sm">Grant Purge Whitelist{fieldChanged('grant_purge_whitelist') && <ChangedMark />}</p>
              <p className="text-xs text-muted-foreground">{givesPlans ? 'Not for invites to a plan, so its access can end.' : 'Protect from inactivity purges.'}</p>
            </div>
          </div>
          <Switch
            disabled={givesPlans}
            checked={!givesPlans && (form.grant_purge_whitelist ?? false)}
            onCheckedChange={(checked) => setForm((prev) => ({ ...prev, grant_purge_whitelist: checked }))}
          />
        </div>
      </div>

      <div className="rounded-lg p-4 border bg-background opacity-60">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <FontAwesomeIcon icon={faRobot} className="text-blue-400 text-sm" />
            <div>
              <p className="font-medium text-sm">Grant Bot Whitelist (WIP)</p>
              <p className="text-xs text-muted-foreground">Coming soon. Not yet applied.</p>
            </div>
          </div>
          <Switch checked={false} disabled />
        </div>
      </div>
    </div>
  );

  const serversHint = givesPlans ? 'Choose the plans they can join' : 'Select servers, then fine-tune libraries';

  // The desktop sidebar's sections. They are parts of one form: switching
  // keeps what was entered, and Create or Update saves every section.
  const sections = [
    { id: 'link', label: 'Link', hint: 'Custom invite path', icon: faLink, content: linkFields, changed: fieldChanged('custom_path') },
    { id: 'servers', label: 'Servers & libraries', hint: serversHint, icon: faServer, content: serverFields,
      changed: fieldChanged('plan_ids') || fieldChanged('show_subscriptions') || !givesPlans && servers.some(server => serverChanged(server.id)) },
    { id: 'limits', label: 'Limits', hint: 'Expiry, uses and membership length', icon: faHashtag, content: limitFields,
      changed: fieldChanged('expires_at') || fieldChanged('max_uses') || fieldChanged('membership_expires_at') },
    { id: 'discord', label: 'Discord', hint: 'Identity and server membership', icon: faDiscord, content: discordFields,
      changed: fieldChanged('require_discord_auth') || fieldChanged('require_discord_guild_membership') },
    { id: 'protection', label: 'Protection', hint: 'Safety defaults for new members', icon: faShieldHalved, content: protectionFields, changed: fieldChanged('grant_purge_whitelist') },
  ];
  const activeSection = sections.find(item => item.id === section) ?? sections[1];

  const errorNotice = serverError ? (
    <div role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive">{serverError}</div>
  ) : null;

  const sidebarBody = (
    <div className="flex h-full min-h-0 gap-6">
      <div className="w-56 shrink-0 space-y-4 overflow-y-auto rounded-lg bg-muted/20 p-3">
        <nav aria-label="Invite sections" className="space-y-1">
          {sections.map(item => {
            const selected = item.id === activeSection.id;
            return (
              <button
                key={item.id}
                type="button"
                aria-current={selected ? 'true' : undefined}
                onClick={() => setSection(item.id)}
                className={`flex w-full items-start gap-3 rounded-md px-3 py-2 text-left text-sm transition-colors ${
                  selected ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
                }`}
              >
                <FontAwesomeIcon icon={item.icon} className={`mt-0.5 w-4 shrink-0 ${selected ? 'text-primary' : ''}`} />
                <span className="min-w-0 flex-1">
                  <span className="block">{item.label}</span>
                </span>
                {item.changed && <span className="ml-auto mt-1 size-2 shrink-0 rounded-full bg-primary" aria-label={`${item.label} has unsaved changes`} />}
              </button>
            );
          })}
        </nav>
        <dl className="space-y-2 border-t border-border pt-4 text-sm">
          {summary.map(item => (
            <div key={item.label} className="flex items-center gap-2">
              <FontAwesomeIcon icon={item.icon} className={`w-4 shrink-0 ${item.color}`} />
              <dt className="text-muted-foreground">{item.label}</dt>
              <dd className="ml-auto font-semibold">{item.value}</dd>
            </div>
          ))}
        </dl>
      </div>
      <div className="min-h-0 min-w-0 flex-1 space-y-4 overflow-y-auto pr-2">
        {errorNotice}
        <div>
          <h4 className="flex items-center gap-2 text-lg font-medium">
            <FontAwesomeIcon icon={activeSection.icon} className="text-sm text-primary" />
            {activeSection.label}
          </h4>
          <p className="text-sm text-muted-foreground">{activeSection.hint}</p>
        </div>
        <div>{activeSection.content}</div>
      </div>
    </div>
  );

  // Tablets and phones: one scrolling form, with Discord and Protection
  // under Advanced Options.
  const stackedBody = (
    <div className="space-y-6">
      <div className="rounded-lg border bg-muted/40 p-4 grid grid-cols-2 md:grid-cols-4 gap-3 text-sm">
        {summary.map(item => (
          <div key={item.label} className="flex items-center gap-2">
            <FontAwesomeIcon icon={item.icon} className={item.color} />
            <div>
              <p className="text-xs text-muted-foreground">{item.label}</p>
              <p className="font-semibold">{item.value}</p>
            </div>
          </div>
        ))}
      </div>
      {errorNotice}
      <div className="rounded-lg border bg-muted/30 p-4 space-y-4">
        <h4 className="font-medium text-lg">Link</h4>
        {linkFields}
      </div>
      <div className="space-y-3 rounded-lg border bg-muted/30 p-4">
        <div className="flex items-center justify-between">
          <h4 className="font-medium text-lg">Servers & libraries</h4>
          <span className="text-xs text-muted-foreground">{serversHint}</span>
        </div>
        {serverFields}
      </div>
      <div className="rounded-lg border bg-muted/30 p-4 space-y-4">
        <h4 className="font-medium text-lg">Limits</h4>
        {limitFields}
      </div>
      <Collapsible
        open={advancedOpen}
        onOpenChange={setAdvancedOpen}
        className="rounded-lg border hover:border-primary/50 transition-colors bg-muted/30"
      >
        <CollapsibleTrigger className="flex w-full items-center justify-between p-4 hover:bg-accent/50 transition-colors">
          <div className="flex items-center gap-2">
            <FontAwesomeIcon icon={faCog} className="text-blue-400 text-sm" />
            <span className="text-lg font-medium">Advanced Options</span>
          </div>
          <FontAwesomeIcon icon={faChevronDown} className="text-muted-foreground" />
        </CollapsibleTrigger>
        <CollapsibleContent className="space-y-4 p-4 pt-2">
          <h5 className="font-medium text-base">Discord Requirements</h5>
          {discordFields}
          <h5 className="font-medium text-base">Protection Grants</h5>
          {protectionFields}
        </CollapsibleContent>
      </Collapsible>
    </div>
  );

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={handleOpenChange}
      title={<div className="flex items-center gap-3"><div className="flex size-9 items-center justify-center rounded-full bg-primary/20"><FontAwesomeIcon icon={faTicketSimple} className="text-primary" /></div><span>{editingMode ? 'Edit Invite' : 'Create Invite'}</span></div>}
      description="Configure invite settings, select servers, and set permissions."
      footer={footerButtons}
      size="lg"
      contentClassName="flex h-[85vh] max-h-[85vh] flex-col"
      headerClassName="-mx-6 -mt-6 rounded-t-lg border-b border-border bg-surface-raised px-6 py-3 [&>p]:sr-only"
      footerClassName={`-mx-6 -mb-6 rounded-b-lg border-t px-6 py-3 transition-colors ${footerAlert ? 'border-destructive bg-destructive/10' : 'border-border bg-surface-raised'}`}
      bodyClassName={desktop ? 'min-h-0 max-h-none flex-1 overflow-hidden' : 'min-h-0 max-h-none flex-1 overflow-y-auto pt-2'}
    >
      <div ref={anchor} className="contents">
        {desktop ? sidebarBody : stackedBody}
      </div>
    </ResponsiveDialog>
  );
};

export default InviteModal;
