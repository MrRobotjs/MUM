import { useState, useEffect, useMemo, useRef, useSyncExternalStore } from 'react';
import { Button } from '../ui/button';
import { Label } from '../ui/label';
import { Input } from '../ui/input';
import { Checkbox } from '../ui/checkbox';
import { Alert, AlertDescription, AlertTitle } from '../ui/alert';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../ui/select';
import { Calendar } from '../ui/calendar';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import { type Library } from '../../hooks/useLibraries';
import { useProviderFeatures } from '../../hooks/useProviderFeatures';
import { useServerOptions } from '../../hooks/useServerOptions';
import { requestJson } from '../../util/apiClient';
import { EditOperationsClient, editLibraryExternalIds, readEditExpiry, editExpiryNote, type EditExpiryOverview, type EditIntent, type EditReceipt } from '../../lib/editOperations';
import { savedEditIds, saveEditIds, readEditReceipts, canFinishEditReview } from '../../lib/editOperations';
import { runReviewedEdits, type ReviewedEdit, type ReviewedEditResult } from '../../lib/reviewedEdits';
import { useAlerts } from '../../contexts/AlertContext';
import { useAuth } from '../../contexts/AuthContext';
import { getAuthSnapshot, subscribeToAuthStore } from '../../store/authStore';
import { useMediaQuery } from '../../store/mediaQueryStore';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { UserAvatar } from './UserAvatar';
import { ServerBadge, ServerChip } from './PersonServers';
import { Badge } from '../common/Badge';
import { cn } from '@/lib/utils';
import { ServiceIcon } from '../services/ServiceIcon';
import { serverColorStyle } from '@/lib/serverColor';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { useUnsavedWarning } from '@/hooks/useUnsavedWarning';
import { ChangedMark } from '@/components/common/ChangedMark';
import { Spinner } from '@/components/ui/spinner'
import {
  faBan,
  faCalendar,
  faCalendarPlus,
  faCheck,
  faChevronRight,
  faCircleInfo,
  faFilm,
  faFolder,
  faInfinity,
  faLink,
  faListCheck,
  faRotateLeft,
  faShieldHalved,
  faTrash,
  faTriangleExclamation,
  faUnlock,
  faUser,
  faUsersGear,
} from '@fortawesome/free-solid-svg-icons';
import { InfoButton } from '../common/InfoButton';
interface EditUsersModalProps {
  isOpen: boolean;
  onClose: () => void;
  selectedUserIds: Set<string>;
  onComplete?: () => void;
  initialAction?: string;
  userNames?: Readonly<Record<string, string>>;
}

/** A selected account as Server access and Review show it. */
type AccessAccount = {
  uuid: string;
  name: string;
  mum: boolean;
  serverId: number | null;
  serverName: string;
  serviceType: string;
  avatarUrl: string | null;
  /** The MUM account a server account belongs to. */
  owner: string | null;
};

type AccessDetail = {
  uuid?: string;
  user_type?: string;
  display_name?: string | null;
  username?: string | null;
  server_id?: number | null;
  server_nickname?: string | null;
  service_type?: string | null;
  avatar_url?: string | null;
  linked_local_user?: { display_name?: string | null; username?: string | null } | null;
};

/** "A", "A and B", "A, B and C". */
const listNames = (names: readonly string[]) => names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
const plural = (count: number, word: string) => `${count} ${word}${count === 1 ? '' : 's'}`;

interface LibraryChecks {
  [libraryId: string]: boolean;
}

interface LocalLinkUserOption {
  uuid: string;
  displayName: string;
  username?: string | null;
  email?: string | null;
  avatarUrl?: string | null;
  userType: 'local' | 'owner';
}

interface ServiceLinkOption {
  uuid: string;
  displayName: string;
  serviceType?: string | null;
  serverName?: string | null;
  email?: string | null;
  avatarUrl?: string | null;
  linkedLocalName?: string | null;
  selectable: boolean;
  fromSelection: boolean;
}

interface SelectedServiceLibraryUser {
  uuid: string;
  displayName: string;
  serverId: number;
  serverNickname: string;
  serviceType: string;
  supportsLibraryScopedGrants: boolean;
  allowedLibraryIds: string[];
  hasAllLibraries: boolean;
}

interface LibraryServerSelection {
  serverId: number;
  serverNickname: string;
  serviceType: string;
  users: SelectedServiceLibraryUser[];
  libraries: Library[];
  libraryChecks: LibraryChecks;
  grantAllLibraries: boolean;
  error?: string | null;
}

export const EditUsersModal = ({ isOpen, onClose, selectedUserIds, onComplete, initialAction = '', userNames = {} }: EditUsersModalProps) => {
  const [action, setAction] = useState<string>(initialAction);
  const desktop = useMediaQuery('(min-width: 1024px)');
  const { user } = useAuth();
  const actor = user?.uuid ?? '';
  const auth = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot);
  const { error } = useAlerts();
  const client = useRef(new EditOperationsClient());
  const busy = useRef(false);
  const selectionKey = [...selectedUserIds].sort().join(',');
  const [submitting, setSubmitting] = useState(false);
  const [dirty, setDirty] = useState<string[]>([]);
  const dirtyRef = useRef<string[]>([]);
  const [review, setReview] = useState<ReviewedEdit[] | null>(null);
  const [results, setResults] = useState<ReviewedEditResult[] | null>(null);
  const [draftEpoch, setDraftEpoch] = useState(0);
  const selectionAtOpen = useRef(selectionKey);
  const authAtOpen = useRef(auth.generation);
  const [selectionChanged, setSelectionChanged] = useState(false);
  const [recovery, setRecovery] = useState<{ receipts: EditReceipt[]; missing: string[]; errors: string[] } | null>(null);
  const [recovering, setRecovering] = useState(false);
  const recoverySequence = useRef(0);
  const libraryBaseline = useRef<Record<string, LibraryServerSelection>>({});
  const linkBaseline = useRef({mode: 'link', target: '', ids: [] as string[]});
  // Closing with unsaved changes is held: the footer turns red and the dialog
  // shakes until the changes are reviewed or reset.
  const anchor = useRef<HTMLDivElement>(null);
  const dialogTarget = useMemo(() => ({ get current() { return anchor.current?.closest<HTMLElement>('[role="dialog"]') ?? null; } }), []);
  const { warning: closeWarning, warn: warnClose } = useUnsavedWarning(dirty.length > 0, dialogTarget);
  const change = (name: string, enabled: boolean) => {
    dirtyRef.current = enabled ? [...new Set([...dirtyRef.current, name])] : dirtyRef.current.filter(item => item !== name);
    setDirty(dirtyRef.current);
  };
  const updateLinkDirty = (mode: string, target: string, ids: Set<string>) => {
    change('manage_local_link', JSON.stringify({mode, target, ids: [...ids].sort()}) !== JSON.stringify(linkBaseline.current));
  };
  const refreshRecovery = async () => {
    const sequence = ++recoverySequence.current;
    const generation = getAuthSnapshot().generation;
    const ids = savedEditIds(actor);
    if (!ids.length) { setRecovery(null); setRecovering(false); return; }
    setRecovering(true);
    try {
      const next = await readEditReceipts(client.current, ids);
      if (sequence === recoverySequence.current && generation === getAuthSnapshot().generation) setRecovery(next);
    } finally {
      if (sequence === recoverySequence.current) setRecovering(false);
    }
  };
  const checkProviderResult = async (receipt: EditReceipt) => {
    setRecovering(true);
    try {
      await client.current.reconcile(receipt);
      await refreshRecovery();
    } catch (err) {
      error(err instanceof Error ? err.message : 'Could not check the operation.');
      setRecovering(false);
    }
  };
  useEffect(() => {
    if (isOpen && actor) void refreshRecovery();
    return () => { recoverySequence.current++; };
  }, [isOpen, actor, auth.generation]);
  useEffect(() => {
    if (isOpen) setAction(initialAction);
  }, [isOpen, selectionKey, initialAction]);

  // Modify Libraries state
  const [librarySelectionsByServer, setLibrarySelectionsByServer] = useState<Record<string, LibraryServerSelection>>({});
  const [loadingLibrarySelections, setLoadingLibrarySelections] = useState(false);
  const [librarySelectionsError, setLibrarySelectionsError] = useState<string | null>(null);
  const [unsupportedLibraryServiceUsers, setUnsupportedLibraryServiceUsers] = useState<SelectedServiceLibraryUser[]>([]);

  // Extend Access state
  const [extendDays, setExtendDays] = useState<number>(30);

  // Set Expiration state
  const [expirationDate, setExpirationDate] = useState<Date | undefined>(undefined);
  const [expirationMode, setExpirationMode] = useState<'set' | 'extend' | 'clear'>('set');
  // Which selected users have an expiration date; null until read.
  const [expiryOverview, setExpiryOverview] = useState<EditExpiryOverview | null>(null);
  const [expiryOverviewFailed, setExpiryOverviewFailed] = useState(false);
  const noneDated = expiryOverview !== null && expiryOverview.dated === 0;
  const expiryNote = editExpiryNote(expiryOverview);
  const expirationChanged = (date: Date | undefined) => Boolean(date) && (!expiryOverview?.dates || expiryOverview.dates.some(value => !value || new Date(value).getTime() !== date!.getTime()));

  // 4K transcoding state
  const [allow4kTranscode, setAllow4kTranscode] = useState<'unchanged' | 'allow' | 'block'>('unchanged');

  // Purge protection state
  const [purgeProtection, setPurgeProtection] = useState<'unchanged' | 'protect' | 'unprotect'>('unchanged');
  const [serverAccess, setServerAccess] = useState<'unchanged' | 'disable' | 'enable' | 'delete'>('unchanged');
  // Server access reaches the servers left on, and Delete what the scope names;
  // each account is read from MUM, so accounts on other pages count too.
  const [accessAccounts, setAccessAccounts] = useState<AccessAccount[] | null>(null);
  const [accessError, setAccessError] = useState<string | null>(null);
  const [leftOutServers, setLeftOutServers] = useState<Set<number>>(new Set());
  const [deleteScope, setDeleteScope] = useState<'everything' | 'servers' | 'mum'>('everything');
  const [reviewSearch, setReviewSearch] = useState('');
  const [openReviewGroups, setOpenReviewGroups] = useState<Set<string>>(new Set());
  // Delete runs on its own, so it waits until other changes are applied or reset.
  const otherChanges = dirty.some(item => item !== 'manage_server_access');

  // Local link state
  const [targetLocalUserUuid, setTargetLocalUserUuid] = useState<string>('');
  const [localLinkMode, setLocalLinkMode] = useState<'link' | 'unlink'>('link');
  const [localUsers, setLocalUsers] = useState<LocalLinkUserOption[]>([]);
  const [serviceLinkOptions, setServiceLinkOptions] = useState<ServiceLinkOption[]>([]);
  const [selectedServiceUserUuids, setSelectedServiceUserUuids] = useState<Set<string>>(new Set());
  const [selectionLocalUsers, setSelectionLocalUsers] = useState<LocalLinkUserOption[]>([]);
  const [selectionServiceUsers, setSelectionServiceUsers] = useState<ServiceLinkOption[]>([]);
  const [loadingLinkContext, setLoadingLinkContext] = useState(false);
  const [loadingLocalUsers, setLoadingLocalUsers] = useState(false);
  const [loadingServiceOptions, setLoadingServiceOptions] = useState(false);
  const [linkContextError, setLinkContextError] = useState<string | null>(null);
  const [localUsersError, setLocalUsersError] = useState<string | null>(null);
  const [serviceOptionsError, setServiceOptionsError] = useState<string | null>(null);
  const [multipleLocalUsersSelected, setMultipleLocalUsersSelected] = useState(false);
  const [localUserSearch, setLocalUserSearch] = useState('');
  const [serviceUserSearch, setServiceUserSearch] = useState('');

  useEffect(() => {
    if (!isOpen || action !== 'manage_expiration' || selectedUserIds.size === 0) return;
    let current = true;
    setExpiryOverview(null);
    setExpiryOverviewFailed(false);
    readEditExpiry([...selectedUserIds]).then(
      (overview) => { if (current) setExpiryOverview(overview); },
      () => { if (current) setExpiryOverviewFailed(true); },
    );
    return () => { current = false; };
    // selectionKey stands for selectedUserIds.
  }, [isOpen, action, selectionKey]);

  // Extending or clearing does nothing when no selected user has a date.
  useEffect(() => {
    if (noneDated && expirationMode !== 'set') setExpirationMode('set');
  }, [noneDated, expirationMode]);

  const { servers } = useServerOptions();
  const { data: providerFeatures } = useProviderFeatures();

  useEffect(() => {
    if (isOpen) {
      if ((selectionAtOpen.current !== selectionKey || authAtOpen.current !== auth.generation) && dirtyRef.current.length) {
        setSelectionChanged(true);
        return;
      }
      selectionAtOpen.current = selectionKey;
      authAtOpen.current = auth.generation;
      setSelectionChanged(false);
      dirtyRef.current = [];
      setDirty([]);
      setReview(null);
      setResults(null);
      libraryBaseline.current = {};
      linkBaseline.current = {mode: 'link', target: '', ids: []};
      setLibrarySelectionsByServer({});
      setLibrarySelectionsError(null);
      setUnsupportedLibraryServiceUsers([]);
      setExpirationMode('set');
      setExpirationDate(undefined);
      setExtendDays(30);
      setAllow4kTranscode('unchanged');
      setPurgeProtection('unchanged');
      setServerAccess('unchanged');
      setLeftOutServers(new Set());
      setDeleteScope('everything');
      setReviewSearch('');
      setOpenReviewGroups(new Set());
      setTargetLocalUserUuid('');
      setLocalLinkMode('link');
      setSelectedServiceUserUuids(new Set());
      setSelectionLocalUsers([]);
      setSelectionServiceUsers([]);
      setServiceLinkOptions([]);
      setMultipleLocalUsersSelected(false);
      setLocalUserSearch('');
      setServiceUserSearch('');
      setLinkContextError(null);
      setServiceOptionsError(null);
    }
  }, [isOpen, selectionKey, draftEpoch, auth.generation]);

  const libraryScopedSupportByService = useMemo(() => {
    const metadata = providerFeatures ?? {};
    return Object.entries(metadata).reduce<Record<string, boolean>>((acc, [serviceType, value]) => {
      acc[String(serviceType).toLowerCase()] = value.supports_library_scoped_grants === true;
      return acc;
    }, {});
  }, [providerFeatures]);

  const getDisplayName = (data: {
    display_name?: string | null;
    username?: string | null;
    local_username?: string | null;
    external_username?: string | null;
    external_email?: string | null;
    email?: string | null;
  }) => {
    return (
      data.display_name ||
      data.username ||
      data.local_username ||
      data.external_username ||
      data.external_email ||
      data.email ||
      'Unknown User'
    );
  };

  useEffect(() => {
    if (!isOpen || action !== 'modify_libraries' || dirtyRef.current.includes('modify_libraries')) return;
    if (!Object.values(libraryScopedSupportByService).some(Boolean)) {
      setLibrarySelectionsError('Library access editing is unavailable in the current runtime.');
      setLoadingLibrarySelections(false);
      return;
    }

    let cancelled = false;

    const loadLibrarySelections = async () => {
      setLoadingLibrarySelections(true);
      setLibrarySelectionsError(null);
      try {
        type UserDetailResponse = {
          data: {
            uuid: string;
            user_type?: string | null;
            server_id?: number | null;
            server_nickname?: string | null;
            service_type?: string | null;
            allowed_library_ids?: string[] | null;
            has_all_libraries?: boolean | null;
            display_name?: string | null;
            username?: string | null;
            local_username?: string | null;
            external_username?: string | null;
            external_email?: string | null;
            email?: string | null;
          };
        };
        type LibrariesResponse = { data: Library[] };

        const selectedUuids = Array.from(selectedUserIds);
        if (selectedUuids.length === 0) {
          setLibrarySelectionsByServer({});
          setUnsupportedLibraryServiceUsers([]);
          return;
        }

        const serverMap = new Map(
          servers.map((server) => [String(server.id), server])
        );

        const selectedDetails = await Promise.all(
          selectedUuids.map(async (uuid) => {
            try {
              const response = await requestJson<UserDetailResponse>(`/api/users/${uuid}`);
              return response?.data ?? null;
            } catch {
              throw Error(`Could not load selected account ${uuid}. No reduced selection will be submitted.`);
            }
          })
        );

        if (cancelled) return;

        const selectedServiceUsers: SelectedServiceLibraryUser[] = selectedDetails
          .filter((detail): detail is NonNullable<typeof detail> => Boolean(detail))
          .filter((detail) => String(detail.user_type ?? '').toLowerCase() === 'service' && Boolean(detail.server_id))
          .map((detail) => {
            const serverId = Number(detail.server_id);
            const fallbackServer = serverMap.get(String(serverId));
            const resolvedServiceType =
              detail.service_type ??
              fallbackServer?.service_type ??
              'service';
            const metadataCapability = libraryScopedSupportByService[String(resolvedServiceType).toLowerCase()];
            const supportsLibraryScopedGrants = metadataCapability === true;
            return {
              uuid: detail.uuid,
              displayName: getDisplayName(detail),
              serverId,
              serverNickname:
                detail.server_nickname ??
                fallbackServer?.server_nickname ??
                `Server ${serverId}`,
              serviceType: resolvedServiceType,
              supportsLibraryScopedGrants,
              allowedLibraryIds: (detail.allowed_library_ids ?? []).map((id) => String(id)),
              hasAllLibraries: Boolean(detail.has_all_libraries),
            };
          });

        const unsupportedUsers = selectedServiceUsers.filter(
          (serviceUser) => !serviceUser.supportsLibraryScopedGrants
        );
        setUnsupportedLibraryServiceUsers(unsupportedUsers);

        const manageableServiceUsers = selectedServiceUsers.filter(
          (serviceUser) => serviceUser.supportsLibraryScopedGrants
        );

        if (manageableServiceUsers.length === 0) {
          setLibrarySelectionsByServer({});
          return;
        }

        const usersByServer = new Map<string, SelectedServiceLibraryUser[]>();
        manageableServiceUsers.forEach((serviceUser) => {
          const key = String(serviceUser.serverId);
          const existing = usersByServer.get(key);
          if (existing) {
            existing.push(serviceUser);
          } else {
            usersByServer.set(key, [serviceUser]);
          }
        });

        const entries = await Promise.all(
          Array.from(usersByServer.entries()).map(async ([serverId, usersForServer]) => {
            const firstUser = usersForServer[0];
            let librariesForServer: Library[] = [];
            let serverError: string | null = null;

            try {
              const response = await requestJson<LibrariesResponse>(
                `/api/libraries?server_id=${serverId}&include_server=true`
              );
              librariesForServer = response?.data ?? [];
            } catch (err) {
              serverError =
                err instanceof Error ? err.message : 'Failed to load libraries for this server.';
            }

            const allLibraryIds = librariesForServer.map((library) =>
              getLibraryIdentifier(library, firstUser.serviceType)
            );

            const normalizedAllowedSets = usersForServer.map((serviceUser) =>
              serviceUser.hasAllLibraries
                ? new Set(allLibraryIds)
                : new Set(librariesForServer.filter(library => serviceUser.allowedLibraryIds.some(id => id === String(library.external_id))).map(library => String(library.id)))
            );

            let intersection = new Set<string>();
            if (normalizedAllowedSets.length > 0) {
              intersection = new Set(normalizedAllowedSets[0]);
              normalizedAllowedSets.slice(1).forEach((set) => {
                intersection = new Set(Array.from(intersection).filter((id) => set.has(id)));
              });
            }

            const allUsersHaveAllLibraries =
              usersForServer.length > 0 &&
              usersForServer.every((serviceUser) => serviceUser.hasAllLibraries);

            const nextChecks: LibraryChecks = {};
            allLibraryIds.forEach((libraryId) => {
              nextChecks[libraryId] =
                allUsersHaveAllLibraries || intersection.has(libraryId);
            });

            const selection: LibraryServerSelection = {
              serverId: Number(serverId),
              serverNickname: firstUser.serverNickname,
              serviceType: firstUser.serviceType,
              users: usersForServer,
              libraries: librariesForServer,
              libraryChecks: nextChecks,
              grantAllLibraries: allUsersHaveAllLibraries,
              error: serverError,
            };

            return [serverId, selection] as const;
          })
        );

        if (cancelled || dirtyRef.current.includes('modify_libraries')) return;

        libraryBaseline.current = Object.fromEntries(entries);
        setLibrarySelectionsByServer(libraryBaseline.current);
      } catch (err) {
        if (!cancelled) {
          setLibrarySelectionsByServer({});
          setUnsupportedLibraryServiceUsers([]);
          setLibrarySelectionsError(
            err instanceof Error ? err.message : 'Failed to load selected users for library editing.'
          );
        }
      } finally {
        if (!cancelled) {
          setLoadingLibrarySelections(false);
        }
      }
    };

    loadLibrarySelections();

    return () => {
      cancelled = true;
    };
  }, [action, isOpen, selectedUserIds, servers, libraryScopedSupportByService, auth.accessToken, draftEpoch]);

  useEffect(() => {
    if (!isOpen || action !== 'manage_local_link' || localLinkMode !== 'link') return;

    let cancelled = false;

    const loadLocalUsers = async () => {
      setLoadingLocalUsers(true);
      setLocalUsersError(null);
      try {
        type UserListResponse = {
          meta: { pagination: { total_pages: number } };
          data: Array<{
            uuid: string;
            display_name?: string | null;
            username?: string | null;
            email?: string | null;
            external_email?: string | null;
            avatar_url?: string | null;
            user_type: string;
          }>;
        };

        const readAll = async (kind: 'local' | 'owner') => {
          const data: UserListResponse['data'] = [];
          for (let page = 1; ; page++) {
            const response = await requestJson<UserListResponse>(`/api/users?user_type=${kind}&page=${page}&page_size=100&sort=username_asc`, {retryAuthentication:false});
            if (cancelled) return {data: []};
            if (!Array.isArray(response.data) || !Number.isSafeInteger(response.meta?.pagination?.total_pages) || response.meta.pagination.total_pages < 0) throw Error('Invalid local account catalogue. Refresh.');
            data.push(...response.data);
            if (page >= response.meta.pagination.total_pages) return {data};
          }
        };
        const [localsResponse, ownersResponse] = await Promise.all([readAll('local'), readAll('owner')]);
        if (cancelled) return;

        const deduped = new Map<string, LocalLinkUserOption>();
        [...(localsResponse.data ?? []), ...(ownersResponse.data ?? [])].forEach((user) => {
          deduped.set(user.uuid, {
            uuid: user.uuid,
            displayName: getDisplayName(user),
            username: user.username ?? null,
            email: user.email ?? user.external_email ?? null,
            avatarUrl: user.avatar_url ?? null,
            userType: user.user_type?.toLowerCase() === 'owner' ? 'owner' : 'local',
          });
        });

        const sorted = Array.from(deduped.values()).sort((a, b) => a.displayName.localeCompare(b.displayName));
        setLocalUsers(sorted);
      } catch (err) {
        if (cancelled) return;
        setLocalUsersError(err instanceof Error ? err.message : 'Failed to load local users.');
      } finally {
        if (!cancelled) {
          setLoadingLocalUsers(false);
        }
      }
    };

    loadLocalUsers();

    return () => {
      cancelled = true;
    };
  }, [isOpen, action, localLinkMode, auth.accessToken]);

  useEffect(() => {
    if (!isOpen || action !== 'manage_local_link' || localLinkMode !== 'link' || dirtyRef.current.includes('manage_local_link')) return;

    let cancelled = false;

    const loadSelectionContext = async () => {
      if (selectedUserIds.size === 0) {
        setSelectionLocalUsers([]);
        setSelectionServiceUsers([]);
        setSelectedServiceUserUuids(new Set());
        setMultipleLocalUsersSelected(false);
        return;
      }

      setLoadingLinkContext(true);
      setLinkContextError(null);
      try {
        const selectedUuids = Array.from(selectedUserIds);
        const selectedDetails = await Promise.all(
          selectedUuids.map(async (uuid) => {
            try {
              const response = await requestJson<{ data: any }>(`/api/users/${uuid}`);
              return response?.data ?? null;
            } catch {
              throw Error(`Could not load selected account ${uuid}. No reduced selection will be submitted.`);
            }
          })
        );

        if (cancelled) return;

        const locals: LocalLinkUserOption[] = [];
        const services: ServiceLinkOption[] = [];

        selectedDetails.forEach((detail) => {
          if (!detail) return;
          const userType = String(detail.user_type ?? '').toLowerCase();
          if (userType === 'local' || userType === 'owner') {
            locals.push({
              uuid: detail.uuid,
              displayName: getDisplayName(detail),
              username: detail.username ?? detail.local_username ?? null,
              email: detail.email ?? detail.external_email ?? null,
              avatarUrl: detail.avatar_url ?? detail.discord_avatar_url ?? null,
              userType: userType === 'owner' ? 'owner' : 'local',
            });
            return;
          }
          if (userType === 'service') {
            services.push({
              uuid: detail.uuid,
              displayName: getDisplayName(detail),
              serviceType: detail.service_type ?? null,
              serverName: detail.server_nickname ?? null,
              email: detail.external_email ?? detail.email ?? null,
              avatarUrl: detail.avatar_url ?? null,
              linkedLocalName: detail.linked_local_user?.display_name ?? detail.linked_local_user?.username ?? null,
              selectable: !detail.linked_local_user,
              fromSelection: true,
            });
          }
        });

        if (cancelled || dirtyRef.current.includes('manage_local_link')) return;
        setSelectionLocalUsers(locals);
        setSelectionServiceUsers(services);
        const initialIds = services.filter((service) => service.selectable).map((service) => service.uuid);
        linkBaseline.current = {mode: 'link', target: locals.length === 1 ? locals[0].uuid : '', ids: [...initialIds].sort()};
        setSelectedServiceUserUuids(new Set(initialIds));
        setMultipleLocalUsersSelected(locals.length > 1);

        if (locals.length === 1) {
          setTargetLocalUserUuid(locals[0].uuid);
        } else if (locals.length === 0) {
          setTargetLocalUserUuid('');
        } else {
          setTargetLocalUserUuid('');
        }
      } catch (err) {
        if (cancelled) return;
        setLinkContextError(err instanceof Error ? err.message : 'Failed to evaluate current selection.');
      } finally {
        if (!cancelled) {
          setLoadingLinkContext(false);
        }
      }
    };

    loadSelectionContext();

    return () => {
      cancelled = true;
    };
  }, [isOpen, action, localLinkMode, selectedUserIds, auth.accessToken, draftEpoch]);

  useEffect(() => {
    if (!isOpen || action !== 'manage_local_link' || localLinkMode !== 'link') return;

    let cancelled = false;

    const loadServiceOptions = async () => {
      setServiceOptionsError(null);
      setLoadingServiceOptions(true);

      try {
        type AvailableServiceResponse = {
          data: Array<{
            uuid: string;
            service_type?: string | null;
            server_name?: string | null;
            external_username?: string | null;
            external_email?: string | null;
            avatar_url?: string | null;
          }>;
        };

        // Current Go users list: service accounts without a primary owner.
        const response: AvailableServiceResponse = { data: [] };
        if (cancelled) return;

        const merged = new Map<string, ServiceLinkOption>();
        (response.data ?? []).forEach((service) => {
          merged.set(service.uuid, {
            uuid: service.uuid,
            displayName: service.external_username || service.external_email || 'Service User',
            serviceType: service.service_type ?? null,
            serverName: service.server_name ?? null,
            email: service.external_email ?? null,
            avatarUrl: service.avatar_url ?? null,
            linkedLocalName: null,
            selectable: true,
            fromSelection: false,
          });
        });

        selectionServiceUsers.forEach((service) => {
          const existing = merged.get(service.uuid);
          if (existing) {
            merged.set(service.uuid, { ...existing, fromSelection: true });
            return;
          }

          merged.set(service.uuid, {
            ...service,
            selectable: !service.linkedLocalName,
            fromSelection: true,
          });
        });

        setServiceLinkOptions(Array.from(merged.values()));
      } catch (err) {
        setServiceOptionsError(err instanceof Error ? err.message : 'Failed to load unlinked service users.');
        setServiceLinkOptions(selectionServiceUsers);
      } finally {
        if (!cancelled) {
          setLoadingServiceOptions(false);
        }
      }
    };

    loadServiceOptions();

    return () => {
      cancelled = true;
    };
  }, [isOpen, action, localLinkMode, selectionServiceUsers]);

  useEffect(() => {
    if (action !== 'manage_local_link' || localLinkMode !== 'link') return;
    const selectableIds = new Set(
      serviceLinkOptions.filter((service) => service.selectable).map((service) => service.uuid)
    );
    setSelectedServiceUserUuids((prev) => {
      const next = new Set<string>();
      prev.forEach((uuid) => {
        if (selectableIds.has(uuid)) next.add(uuid);
      });
      return next;
    });
  }, [action, localLinkMode, serviceLinkOptions]);

  const filteredLocalUsers = useMemo(() => {
    const query = localUserSearch.trim().toLowerCase();
    const base = !query
      ? localUsers
      : localUsers.filter((localUser) =>
          [localUser.displayName, localUser.username ?? '', localUser.email ?? '']
            .join(' ')
            .toLowerCase()
            .includes(query)
        );

    if (!targetLocalUserUuid) {
      return base;
    }

    return [...base].sort((a, b) => {
      if (a.uuid === targetLocalUserUuid) return -1;
      if (b.uuid === targetLocalUserUuid) return 1;
      return a.displayName.localeCompare(b.displayName);
    });
  }, [localUsers, localUserSearch, targetLocalUserUuid]);

  const filteredServiceOptions = useMemo(() => {
    const query = serviceUserSearch.trim().toLowerCase();
    const base = !query
      ? serviceLinkOptions
      : serviceLinkOptions.filter((service) =>
          [service.displayName, service.serviceType ?? '', service.serverName ?? '', service.email ?? '']
            .join(' ')
            .toLowerCase()
            .includes(query)
        );

    return [...base].sort((a, b) => {
      if (a.fromSelection !== b.fromSelection) {
        return a.fromSelection ? -1 : 1;
      }
      return a.displayName.localeCompare(b.displayName);
    });
  }, [serviceLinkOptions, serviceUserSearch]);

  const unsupportedLibraryServiceSummary = useMemo(() => {
    if (unsupportedLibraryServiceUsers.length === 0) return '';

    const counts = unsupportedLibraryServiceUsers.reduce<Record<string, number>>((acc, serviceUser) => {
      const rawService = String(serviceUser.serviceType || 'Unknown').trim();
      const normalized = rawService.toLowerCase();
      const label =
        normalized === 'romm'
          ? 'RomM'
          : rawService
            ? rawService.charAt(0).toUpperCase() + rawService.slice(1)
            : 'Unknown';
      acc[label] = (acc[label] ?? 0) + 1;
      return acc;
    }, {});

    return Object.entries(counts)
      .sort((a, b) => a[0].localeCompare(b[0]))
      .map(([service, count]) => `${service} (${count})`)
      .join(', ');
  }, [unsupportedLibraryServiceUsers]);

  const getLibraryIdentifier = (library: Library, _serviceTypeHint?: string): string => {
    return String(library.id);
  };

  const libraryServerSelections = useMemo(
    () =>
      Object.entries(librarySelectionsByServer)
        .map(([serverId, selection]) => ({
          serverId,
          selection,
        }))
        .sort((a, b) =>
          `${a.selection.serverNickname}`.localeCompare(
            `${b.selection.serverNickname}`
          )
        ),
    [librarySelectionsByServer]
  );

  const handleToggleServerLibrary = (serverId: string, libraryId: string) => {
      const selection = librarySelectionsByServer[serverId];
      if (!selection) return;
      const next = {
        ...librarySelectionsByServer,
        [serverId]: {
          ...selection,
          libraryChecks: {
            ...selection.libraryChecks,
            [libraryId]: !selection.libraryChecks[libraryId],
          },
        },
      };
      change('modify_libraries', JSON.stringify(next) !== JSON.stringify(libraryBaseline.current));
      setLibrarySelectionsByServer(next);
  };

  const handleToggleServerGrantAll = (serverId: string, enabled: boolean) => {
      const selection = librarySelectionsByServer[serverId];
      if (!selection) return;
      const next = {
        ...librarySelectionsByServer,
        [serverId]: {
          ...selection,
          grantAllLibraries: enabled,
        },
      };
      change('modify_libraries', JSON.stringify(next) !== JSON.stringify(libraryBaseline.current));
      setLibrarySelectionsByServer(next);
  };

  // Server access needs each account's kind and server; a few reads at a time.
  useEffect(() => {
    if (!isOpen || action !== 'manage_server_access' || selectedUserIds.size === 0) return;
    let cancelled = false;
    setAccessAccounts(null);
    setAccessError(null);
    const ids = [...selectedUserIds];
    const found: AccessAccount[] = [];
    let next = 0;
    const worker = async () => {
      while (next < ids.length) {
        const index = next++;
        const uuid = ids[index];
        let detail: AccessDetail | undefined;
        try { detail = (await requestJson<{ data?: AccessDetail }>(`/api/users/${uuid}`))?.data; } catch { detail = undefined; }
        if (!detail || detail.uuid !== uuid || !detail.user_type) throw Error(`Could not load selected account ${uuid}. Nothing will be changed.`);
        const mum = detail.user_type !== 'service';
        found[index] = {
          uuid, mum, name: detail.display_name || detail.username || uuid,
          serverId: mum ? null : detail.server_id ?? null, serverName: mum ? '' : detail.server_nickname || 'Unknown server', serviceType: mum ? '' : detail.service_type || '',
          avatarUrl: detail.avatar_url ?? null, owner: detail.linked_local_user ? detail.linked_local_user.display_name || detail.linked_local_user.username || null : null,
        };
      }
    };
    Promise.all(Array.from({ length: Math.min(6, ids.length) }, worker)).then(
      () => { if (!cancelled) setAccessAccounts(found); },
      err => { if (!cancelled) setAccessError(err instanceof Error ? err.message : 'Could not load the selected accounts.'); },
    );
    return () => { cancelled = true; };
    // selectionKey stands for selectedUserIds.
  }, [isOpen, action, selectionKey, auth.accessToken, draftEpoch]);

  // What Server access reaches with the current choices.
  const accessServers: { id: number; name: string; serviceType: string; count: number }[] = [];
  for (const account of accessAccounts ?? []) {
    if (account.mum || account.serverId === null) continue;
    const known = accessServers.find(server => server.id === account.serverId);
    if (known) known.count++;
    else accessServers.push({ id: account.serverId, name: account.serverName, serviceType: account.serviceType, count: 1 });
  }
  const accessMum = (accessAccounts ?? []).filter(account => account.mum);
  const accessService = (accessAccounts ?? []).filter(account => !account.mum && (account.serverId === null || !leftOutServers.has(account.serverId)));
  const reachedServers = accessServers.filter(server => !leftOutServers.has(server.id));
  const keptServers = accessServers.filter(server => leftOutServers.has(server.id));
  const deleteTargets = deleteScope === 'servers' ? accessService : deleteScope === 'mum' ? accessMum : [...accessMum, ...accessService];
  const accessIds = serverAccess === 'delete' ? deleteTargets.map(account => account.uuid) : accessService.map(account => account.uuid);
  const toggleServer = (id: number) => setLeftOutServers(prev => { const next = new Set(prev); if (next.has(id)) next.delete(id); else next.add(id); return next; });

  const renderActionContent = () => {
    switch (action) {
      case 'modify_libraries':
        return (
          <div className="space-y-4">
            {librarySelectionsError && (
              <Alert variant="warning">
                <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
                <AlertTitle>Failed to Load Library Context</AlertTitle>
                <AlertDescription>{librarySelectionsError}</AlertDescription>
              </Alert>
            )}

            {unsupportedLibraryServiceUsers.length > 0 && (
              <Alert variant="warning">
                <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
                <AlertTitle>Some Services Do Not Support Library Management</AlertTitle>
                <AlertDescription>
                  {unsupportedLibraryServiceUsers.length} selected service user{unsupportedLibraryServiceUsers.length !== 1 ? 's' : ''} {unsupportedLibraryServiceUsers.length === 1 ? 'belongs' : 'belong'} to services without per-user library controls and will be skipped.
                  {' '}Unsupported services: {unsupportedLibraryServiceSummary}.
                </AlertDescription>
              </Alert>
            )}

            {loadingLibrarySelections ? (
              <div className="flex items-center justify-center py-6">
                <Spinner className="size-4" />
              </div>
            ) : libraryServerSelections.length === 0 ? (
              <div className="rounded-lg border border-border bg-muted/30 p-4 text-sm text-muted-foreground">
                {unsupportedLibraryServiceUsers.length > 0
                  ? 'None of the selected service users are on services that support library management.'
                  : 'Select at least one service user to modify library access.'}
              </div>
            ) : (
              <div className="space-y-4">
                {libraryServerSelections.map(({ serverId, selection }) => {
                  const base = libraryBaseline.current[serverId];
                  const grantChanged = Boolean(base) && base.grantAllLibraries !== selection.grantAllLibraries;
                  const libraryChanged = (id: string) => Boolean(base) && Boolean(base.libraryChecks[id]) !== Boolean(selection.libraryChecks[id]);
                  const serverChanged = grantChanged || (!selection.grantAllLibraries && selection.libraries.some(library => libraryChanged(getLibraryIdentifier(library, selection.serviceType))));
                  return (
                  <div key={serverId} style={serverColorStyle(selection.serviceType, servers.find(server => String(server.id) === serverId)?.color)} className="space-y-3 rounded-lg border border-border p-4">
                    <div className="flex items-start justify-between gap-3">
                      <div>
                        <p className="flex items-center gap-2 text-sm font-semibold">
                          <ServiceIcon serviceType={selection.serviceType} className="h-4 w-4 shrink-0" />
                          {selection.serverNickname}
                          <span className="ml-1 text-xs font-normal text-muted-foreground">
                            ({selection.serviceType})
                          </span>
                          {serverChanged && <ChangedMark />}
                        </p>
                        <p className="text-xs text-muted-foreground">
                          Applies to {selection.users.length} selected service user{selection.users.length !== 1 ? 's' : ''}.
                        </p>
                        <p className="text-xs text-muted-foreground truncate">
                          {selection.users
                            .slice(0, 4)
                            .map((serviceUser) => serviceUser.displayName)
                            .join(', ')}
                          {selection.users.length > 4 ? ` +${selection.users.length - 4} more` : ''}
                        </p>
                      </div>
                    </div>

                    {selection.users.length > 1 && (
                      <p className="text-xs text-muted-foreground">
                        Preselected libraries are the shared intersection across selected users on this server.
                      </p>
                    )}

                    <div className="flex items-center gap-2">
                      <Checkbox
                        id={`grant-all-${serverId}`}
                        checked={selection.grantAllLibraries}
                        onCheckedChange={(checked) =>
                          handleToggleServerGrantAll(serverId, checked === true)
                        }
                      />
                      <Label htmlFor={`grant-all-${serverId}`} className="cursor-pointer">
                        <FontAwesomeIcon icon={faUnlock} className="mr-2" />
                        Grant access to all libraries on this server
                      </Label>
                      {grantChanged && <ChangedMark />}
                    </div>

                    {selection.error ? (
                      <p className="text-sm text-destructive">{selection.error}</p>
                    ) : !selection.grantAllLibraries ? (
                      <div className="max-h-56 space-y-2 overflow-y-auto rounded-lg border p-3">
                        {selection.libraries.length === 0 ? (
                          <p className="py-3 text-center text-sm text-muted-foreground">
                            No libraries found for this server.
                          </p>
                        ) : (
                          selection.libraries.map((library) => {
                            const libraryId = getLibraryIdentifier(
                              library,
                              selection.serviceType
                            );
                            return (
                              <label
                                key={`${serverId}-${libraryId}`}
                                className="flex cursor-pointer items-center gap-3 rounded p-2 hover:bg-muted"
                              >
                                <Checkbox
                                  checked={Boolean(selection.libraryChecks[libraryId])}
                                  onCheckedChange={() =>
                                    handleToggleServerLibrary(serverId, libraryId)
                                  }
                                />
                                <div className="min-w-0 flex-1">
                                  <div className="truncate text-sm font-medium">
                                    {library.name}
                                  </div>
                                  {library.library_type && (
                                    <div className="text-xs text-muted-foreground">
                                      {library.library_type}
                                    </div>
                                  )}
                                </div>
                                {libraryChanged(libraryId) && <ChangedMark />}
                              </label>
                            );
                          })
                        )}
                      </div>
                    ) : null}
                  </div>
                  );
                })}
              </div>
            )}
          </div>
        );

      case 'manage_expiration':
        return (
          <div className="space-y-4">
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Label htmlFor="expiration-mode">Expiration Action</Label>
                {expirationMode !== 'set' && <ChangedMark />}
              </div>
              <Select
                value={expirationMode}
                onValueChange={(value: 'set' | 'extend' | 'clear') => { setExpirationMode(value); change('manage_expiration', value !== 'set' || expirationChanged(expirationDate)); }}
              >
                <SelectTrigger id="expiration-mode" className="h-11">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="set">
                    <FontAwesomeIcon icon={faCalendar} className="mr-2" />
                    Set expiration date
                  </SelectItem>
                  <SelectItem value="extend" disabled={noneDated}>
                    <FontAwesomeIcon icon={faCalendarPlus} className="mr-2" />
                    Extend access duration
                  </SelectItem>
                  <SelectItem value="clear" disabled={noneDated}>
                    <FontAwesomeIcon icon={faInfinity} className="mr-2" />
                    Clear expiration date
                  </SelectItem>
                </SelectContent>
              </Select>
              <p className="text-sm text-muted-foreground">
                {expirationMode === 'set'
                  ? 'Replaces any existing expiration date of the selected users.'
                  : expirationMode === 'extend'
                    ? 'Adds days to each expiration date; a date that has already passed is extended from today. Users without an expiration date keep unlimited access.'
                    : 'Removes expiration dates, so access is unlimited until a new date is set.'}
                {expirationMode !== 'set' && expiryNote ? ` ${expiryNote}` : ''}
              </p>
              {noneDated && (
                <p className="text-sm text-muted-foreground">
                  {expiryOverview?.total === 1 ? 'The selected user has' : 'None of the selected users have'} an expiration date, so one can only be set.
                </p>
              )}
              {expiryOverviewFailed && (
                <p className="text-sm text-muted-foreground">
                  Expiration dates could not be read. Apply still checks each user.
                </p>
              )}
            </div>

            {expirationMode === 'set' ? (
              <div className="space-y-2">
                <div className="flex items-center gap-2">
                  <Label>
                    <FontAwesomeIcon icon={faCalendar} className="mr-2" />
                    Expiration Date
                  </Label>
                  {expirationChanged(expirationDate) && <ChangedMark />}
                </div>
                <Popover>
                  <PopoverTrigger asChild>
                    <Button variant="outline" className="h-11 w-full justify-start text-left font-normal">
                      <FontAwesomeIcon icon={faCalendar} className="mr-2" />
                      {expirationDate ? expirationDate.toLocaleDateString() : 'Select date...'}
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent className="w-auto p-0" align="start">
                    <Calendar
                      mode="single"
                      selected={expirationDate}
                      onSelect={(date) => { setExpirationDate(date); change('manage_expiration', expirationChanged(date)); }}
                      disabled={(date) => date < new Date()}
                      autoFocus
                    />
                  </PopoverContent>
                </Popover>
                {expirationDate && (
                  <p className="text-sm text-muted-foreground">
                    Users will lose access on {expirationDate.toLocaleDateString()}
                  </p>
                )}
              </div>
            ) : expirationMode === 'extend' ? (
              <div className="space-y-2">
                <Label htmlFor="extend-days">
                  <FontAwesomeIcon icon={faCalendarPlus} className="mr-2" />
                  Number of Days to Add
                </Label>
                <Input
                  id="extend-days"
                  type="number"
                  min="1"
                  max="3650"
                  value={extendDays}
                  onChange={(e) => setExtendDays(Math.max(1, parseInt(e.target.value) || 0))}
                  className="h-11"
                />
                <p className="text-sm text-muted-foreground">
                  Expiration dates will be extended by {extendDays} day{extendDays !== 1 ? 's' : ''}
                </p>
              </div>
            ) : (
              <div className="bg-muted/50 rounded-lg p-4">
                <div className="flex items-center gap-3">
                  <FontAwesomeIcon icon={faInfinity} className="text-primary text-2xl" />
                  <div>
                    <p className="font-medium">Indefinite Access</p>
                    <p className="text-sm text-muted-foreground">
                      {selectedUserIds.size} user{selectedUserIds.size !== 1 ? 's' : ''} will have no expiration date
                    </p>
                  </div>
                </div>
              </div>
            )}
          </div>
        );

      case 'manage_4k_transcode':
        return (
          <div className="space-y-4">
            <div className="space-y-2">
              <div className="flex items-center gap-1">
                <Label htmlFor="transcode-4k-mode">4K Transcoding</Label>
                {allow4kTranscode !== 'unchanged' && <ChangedMark />}
                <InfoButton title="4K transcoding">
                  <p>When 4K transcoding is blocked, MUM stops a stream once if the server transcodes a 4K video for that user, and shows them a message. Direct play of 4K is never stopped.</p>
                  <p>Applies to Plex, Jellyfin and Emby server accounts; other selected users are skipped.</p>
                </InfoButton>
              </div>
              <Select
                value={allow4kTranscode}
                onValueChange={(value: 'unchanged' | 'allow' | 'block') => { setAllow4kTranscode(value); change('manage_4k_transcode', value !== 'unchanged'); }}
              >
                <SelectTrigger id="transcode-4k-mode" className="h-11">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="unchanged">No change</SelectItem>
                  <SelectItem value="block">
                    <FontAwesomeIcon icon={faBan} className="mr-2" />
                    Block 4K transcoding
                  </SelectItem>
                  <SelectItem value="allow">
                    <FontAwesomeIcon icon={faCheck} className="mr-2" />
                    Allow 4K transcoding
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
        );

      case 'manage_purge_protection':
        return (
          <div className="space-y-4">
            <div className="space-y-2">
              <div className="flex items-center gap-1">
                <Label htmlFor="purge-protection-mode">Purge Protection</Label>
                {purgeProtection !== 'unchanged' && <ChangedMark />}
                <InfoButton title="Purge protection">
                  <p>Protected users are left out of inactivity purges. Nothing changes on the media server.</p>
                  <p>Applies to server accounts; MUM accounts are skipped.</p>
                </InfoButton>
              </div>
              <Select
                value={purgeProtection}
                onValueChange={(value: 'unchanged' | 'protect' | 'unprotect') => { setPurgeProtection(value); change('manage_purge_protection', value !== 'unchanged'); }}
              >
                <SelectTrigger id="purge-protection-mode" className="h-11">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="unchanged">No change</SelectItem>
                  <SelectItem value="protect">
                    <FontAwesomeIcon icon={faShieldHalved} className="mr-2" />
                    Protect from purges
                  </SelectItem>
                  <SelectItem value="unprotect">
                    <FontAwesomeIcon icon={faBan} className="mr-2" />
                    Remove protection
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
        );

      case 'manage_server_access':
        return (
          <div className="space-y-4">
            <div className="space-y-2">
              <div className="flex items-center gap-1">
                <Label htmlFor="server-access-mode">Server Access</Label>
                {(serverAccess === 'disable' || serverAccess === 'enable') && <ChangedMark />}
                <InfoButton title="Server access">
                  <p>Disable takes their access to that server away. Their MUM account, links and watch history stay, and Re-enable gives the same access back.</p>
                  <p>Plex removes this server's share only, never the friendship. Re-enabling a friend shares it again at once; anyone else gets a new invitation and stays disabled until they accept it.</p>
                  <p>Jellyfin and Emby take away every library, Live TV and channels; Kavita, Audiobookshelf and Komga every library; RomM hides every platform. The login keeps working.</p>
                  <p>Tofa revokes their access to this server; Re-enable sends a new invitation and they stay disabled until they accept it. Tofa emails an address at most once a day, so an invitation can take up to a day to arrive.</p>
                  <p>MUM accounts are skipped.</p>
                  <p>Delete removes them for good: server accounts are removed from their server with their MUM history, and MUM accounts are deleted. It runs on its own, so finish or reset other changes first.</p>
                </InfoButton>
              </div>
              <Select
                value={serverAccess}
                onValueChange={(value: 'unchanged' | 'disable' | 'enable' | 'delete') => { setServerAccess(value); change('manage_server_access', value !== 'unchanged'); }}
              >
                <SelectTrigger id="server-access-mode" className="h-11">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="unchanged">No change</SelectItem>
                  <SelectItem value="disable">
                    <FontAwesomeIcon icon={faBan} className="mr-2" />
                    Disable access
                  </SelectItem>
                  <SelectItem value="enable">
                    <FontAwesomeIcon icon={faRotateLeft} className="mr-2" />
                    Re-enable access
                  </SelectItem>
                  <SelectItem value="delete" disabled={otherChanges} className="text-destructive">
                    <FontAwesomeIcon icon={faTrash} className="mr-2" />
                    Delete users
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            {serverAccess !== 'unchanged' && accessError && <p role="alert" className="text-sm text-destructive">{accessError}</p>}
            {serverAccess !== 'unchanged' && !accessError && !accessAccounts && <p className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading the selected accounts…</p>}
            {serverAccess === 'delete' && accessAccounts && (
              <fieldset className="space-y-2">
                <legend className="mb-2 text-sm font-medium">What to delete</legend>
                {([
                  ['everything', 'MUM accounts and their server accounts', 'The person is gone: they can no longer sign in, and their accounts are removed from their servers.'],
                  ['servers', 'Server accounts only', 'Removes them from their servers. Their MUM accounts stay and can still sign in.'],
                  ['mum', 'MUM accounts only', 'They can no longer sign in. Their server accounts stay on their servers, no longer linked.'],
                ] as const).map(([value, title, text]) => (
                  <label key={value} className={cn('flex cursor-pointer items-start gap-3 rounded-lg border p-3', deleteScope === value ? 'border-destructive bg-destructive/10' : 'border-border bg-surface')}>
                    <input type="radio" name="delete-scope" value={value} checked={deleteScope === value} onChange={() => setDeleteScope(value)} className="mt-0.5 size-4 shrink-0 accent-destructive" />
                    <span className="space-y-0.5">
                      <span className="block text-sm font-semibold">{title}</span>
                      <span className="block text-sm text-muted-foreground">{text}</span>
                    </span>
                  </label>
                ))}
              </fieldset>
            )}
            {serverAccess !== 'unchanged' && accessAccounts && accessServers.length > 0 && !(serverAccess === 'delete' && deleteScope === 'mum') && (
              <div className="space-y-2">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <span className="text-sm font-medium">On these servers</span>
                  <span className="text-xs text-muted-foreground">Tap a server to leave it out</span>
                </div>
                <div className="flex flex-wrap gap-2">
                  {accessServers.map(server => (
                    <ServerChip key={server.id} server={{ service_type: server.serviceType, server_id: server.id }} label={server.name} count={server.count} on={!leftOutServers.has(server.id)} onToggle={() => toggleServer(server.id)} />
                  ))}
                </div>
              </div>
            )}
            {(serverAccess === 'disable' || serverAccess === 'enable') && accessAccounts && (
              <div className="space-y-1 rounded-lg border border-border bg-surface p-4 text-sm">
                <p className="font-semibold">
                  {accessService.length === 0
                    ? 'No server accounts to change. Turn a server back on, or choose other users.'
                    : `${serverAccess === 'disable' ? 'Disables' : 'Re-enables'} ${plural(accessService.length, 'server account')} on ${listNames(reachedServers.map(server => server.name))}.`}
                </p>
                {(accessMum.length > 0 || keptServers.length > 0) && (
                  <p className="text-muted-foreground">
                    {accessMum.length > 0 && 'MUM accounts are never disabled. '}
                    {keptServers.length > 0 && `The ${listNames(keptServers.map(server => `${server.count} ${server.name}`))} account${keptServers.reduce((sum, server) => sum + server.count, 0) === 1 ? ' is left as it is' : 's are left as they are'}.`}
                  </p>
                )}
              </div>
            )}
            {serverAccess === 'delete' && accessAccounts && (
              <Alert variant="destructive">
                <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
                <AlertTitle>
                  {deleteTargets.length === 0
                    ? 'Nothing to delete with these choices.'
                    : deleteScope === 'servers'
                      ? `Removes ${plural(accessService.length, 'server account')} from ${plural(reachedServers.length, 'server')}.`
                      : deleteScope === 'mum'
                        ? `Deletes ${plural(accessMum.length, 'MUM account')}.`
                        : `Deletes ${plural(accessMum.length, 'MUM account')} and removes ${plural(accessService.length, 'server account')} from ${plural(reachedServers.length, 'server')}.`}
                </AlertTitle>
                <AlertDescription>
                  {deleteScope !== 'mum' && keptServers.length > 0 && `Accounts on ${listNames(keptServers.map(server => server.name))} stay on their servers. `}
                  This can't be undone. You'll see every account in Review before anything is deleted.
                </AlertDescription>
              </Alert>
            )}
          </div>
        );

      case 'manage_local_link':
        return (
          <div className="space-y-4">
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Label htmlFor="local-link-mode">Link Action</Label>
                {localLinkMode !== linkBaseline.current.mode && <ChangedMark />}
              </div>
              <Select
                value={localLinkMode}
                onValueChange={(value: 'link' | 'unlink') => { setLocalLinkMode(value); updateLinkDirty(value, targetLocalUserUuid, selectedServiceUserUuids); }}
              >
                <SelectTrigger id="local-link-mode" className="h-11">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="link">
                    <FontAwesomeIcon icon={faLink} className="mr-2" />
                    Link to local account
                  </SelectItem>
                  <SelectItem value="unlink">
                    <FontAwesomeIcon icon={faLink} className="mr-2" />
                    Unlink from local account
                  </SelectItem>
                </SelectContent>
              </Select>
              <p className="text-sm text-muted-foreground">
                {localLinkMode === 'link'
                  ? 'Links every selected service user to one local account.'
                  : 'Removes the selected service users’ local-account links. No users are deleted.'}
              </p>
              <label className="flex items-center gap-2 text-sm">
                <Checkbox checked={dirty.includes('manage_local_link')} onCheckedChange={checked => change('manage_local_link', checked === true)} />
                Include this account link change
              </label>
            </div>

            {localLinkMode === 'link' ? (
              <div className="space-y-4">
                {multipleLocalUsersSelected && (
                  <Alert variant="warning">
                    <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
                    <AlertTitle>Multiple Local Users Selected</AlertTitle>
                    <AlertDescription>
                      Select exactly one local user in the main list before linking service users.
                    </AlertDescription>
                  </Alert>
                )}

                {linkContextError && (
                  <Alert variant="warning">
                    <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
                    <AlertTitle>Selection Context Unavailable</AlertTitle>
                    <AlertDescription>{linkContextError}</AlertDescription>
                  </Alert>
                )}

                <div className="space-y-2">
                  <div className="flex items-center gap-2">
                    <Label>Local User</Label>
                    {targetLocalUserUuid !== linkBaseline.current.target && <ChangedMark />}
                  </div>
                  <Input
                    placeholder="Search local users..."
                    value={localUserSearch}
                    onChange={(event) => setLocalUserSearch(event.target.value)}
                    className="h-11"
                  />
                  <div className="max-h-56 overflow-y-auto rounded-lg border p-2 space-y-1">
                    {loadingLocalUsers || loadingLinkContext ? (
                      <div className="flex items-center justify-center py-4">
                        <Spinner className="size-4" />
                      </div>
                    ) : localUsersError ? (
                      <p className="px-2 py-3 text-sm text-destructive">{localUsersError}</p>
                    ) : filteredLocalUsers.length === 0 ? (
                      <p className="px-2 py-3 text-sm text-muted-foreground">No local users found.</p>
                    ) : (
                      filteredLocalUsers.map((localUser) => {
                        const selected = localUser.uuid === targetLocalUserUuid;
                        const otherLocalDisabled = Boolean(targetLocalUserUuid) && !selected;
                        return (
                          <label
                            key={localUser.uuid}
                            className={`flex items-start gap-3 rounded-md border px-3 py-2 ${
                              selected
                                ? 'cursor-pointer border-primary bg-primary/10'
                                : otherLocalDisabled
                                  ? 'cursor-not-allowed border-border/50 bg-muted/30'
                                  : 'cursor-pointer border-border bg-surface hover:border-border/70'
                            }`}
                          >
                            <Checkbox
                              checked={selected}
                              disabled={otherLocalDisabled}
                              onCheckedChange={(isChecked) => {
                                updateLinkDirty(localLinkMode, isChecked === true ? localUser.uuid : selected ? '' : targetLocalUserUuid, selectedServiceUserUuids);
                                if (isChecked === true) {
                                  setTargetLocalUserUuid(localUser.uuid);
                                } else if (selected) {
                                  setTargetLocalUserUuid('');
                                }
                              }}
                            />
                            <UserAvatar
                              user={{
                                avatar_url: localUser.avatarUrl,
                                display_name: localUser.displayName,
                                username: localUser.username ?? localUser.email ?? undefined,
                                user_type: localUser.userType,
                              }}
                            />
                            <div className="min-w-0 flex-1">
                              <div className="text-sm font-medium truncate">{localUser.displayName}</div>
                              <div className="text-xs text-muted-foreground">
                                {localUser.userType === 'owner' ? 'Owner' : 'Local'} · {localUser.username || localUser.email || localUser.uuid}
                              </div>
                            </div>
                            {selected !== (localUser.uuid === linkBaseline.current.target) && <span className="self-center"><ChangedMark /></span>}
                          </label>
                        );
                      })
                    )}
                  </div>
                  {selectionLocalUsers.length === 1 && targetLocalUserUuid === selectionLocalUsers[0].uuid && (
                    <p className="text-xs text-muted-foreground">
                      Preselected from current selection: {selectionLocalUsers[0].displayName}
                    </p>
                  )}
                </div>

                <div className="space-y-2">
                  <div className="flex items-center gap-2">
                    <Label>Service Users</Label>
                    {JSON.stringify([...selectedServiceUserUuids].sort()) !== JSON.stringify(linkBaseline.current.ids) && <ChangedMark />}
                  </div>
                  <Input
                    placeholder="Search service users..."
                    value={serviceUserSearch}
                    onChange={(event) => setServiceUserSearch(event.target.value)}
                    className="h-11"
                  />
                  <div className="max-h-64 overflow-y-auto rounded-lg border p-2 space-y-1">
                    {loadingServiceOptions ? (
                      <div className="flex items-center justify-center py-4">
                        <Spinner className="size-4" />
                      </div>
                    ) : serviceOptionsError ? (
                      <p className="px-2 py-3 text-sm text-destructive">{serviceOptionsError}</p>
                    ) : filteredServiceOptions.length === 0 ? (
                      <p className="px-2 py-3 text-sm text-muted-foreground">
                        No eligible service users available.
                      </p>
                    ) : (
                      filteredServiceOptions.map((serviceUser) => {
                        const checked = selectedServiceUserUuids.has(serviceUser.uuid);
                        return (
                          <label
                            key={serviceUser.uuid}
                            className={`flex items-start gap-3 rounded-md border px-3 py-2 ${
                              serviceUser.selectable
                                ? 'cursor-pointer border-border bg-surface hover:border-border/70'
                                : 'cursor-not-allowed border-border/50 bg-muted/30'
                            }`}
                          >
                            <Checkbox
                              checked={checked}
                              disabled={!serviceUser.selectable}
                              onCheckedChange={(isChecked) => {
                                const next = new Set(selectedServiceUserUuids);
                                  if (isChecked === true) {
                                    next.add(serviceUser.uuid);
                                  } else {
                                    next.delete(serviceUser.uuid);
                                  }
                                updateLinkDirty(localLinkMode, targetLocalUserUuid, next);
                                setSelectedServiceUserUuids(next);
                              }}
                            />
                            <UserAvatar
                              user={{
                                avatar_url: serviceUser.avatarUrl,
                                display_name: serviceUser.displayName,
                                username: serviceUser.email ?? serviceUser.uuid,
                                user_type: 'service',
                                service_type: serviceUser.serviceType,
                              }}
                            />
                            <div className="min-w-0 flex-1">
                              <div className="text-sm font-medium truncate">{serviceUser.displayName}</div>
                              <div className="text-xs text-muted-foreground">
                                {(serviceUser.serviceType || 'Service').toUpperCase()}
                                {serviceUser.serverName ? ` · ${serviceUser.serverName}` : ''}
                              </div>
                              {!serviceUser.selectable && serviceUser.linkedLocalName && (
                                <div className="text-[11px] text-amber-600 dark:text-amber-400">
                                  Already linked to {serviceUser.linkedLocalName}
                                </div>
                              )}
                              {serviceUser.fromSelection && (
                                <div className="text-[11px] text-muted-foreground">From current selection</div>
                              )}
                            </div>
                            {checked !== linkBaseline.current.ids.includes(serviceUser.uuid) && <span className="self-center"><ChangedMark /></span>}
                          </label>
                        );
                      })
                    )}
                  </div>
                  <p className="text-xs text-muted-foreground">
                    Selected: {selectedServiceUserUuids.size} service user{selectedServiceUserUuids.size !== 1 ? 's' : ''}
                  </p>
                </div>
              </div>
            ) : (
              <div className="bg-muted/50 rounded-lg p-4">
                <div className="flex items-center gap-3">
                  <FontAwesomeIcon icon={faLink} className="text-primary text-lg" />
                  <div>
                    <p className="font-medium">Unlink Selected Users</p>
                    <p className="text-sm text-muted-foreground">
                      {selectedUserIds.size} selected user{selectedUserIds.size !== 1 ? 's' : ''} will be unlinked from their local account
                    </p>
                  </div>
                </div>
              </div>
            )}
          </div>
        );

      default:
        return null;
    }
  };

  const handleOpenChange = (open: boolean) => {
    if (open || submitting) return;
    if (dirty.length && !results) { warnClose(); return; }
    dirtyRef.current = [];
    setDirty([]);
    onClose();
  };

  const prepareReview = () => {
    if (recovering || recovery) { error('Review previous operation results before starting another change.'); return; }
    if (selectionChanged) { error('The selection or session changed. Reset the drafts and review the selected users again.'); return; }
    const ids = [...selectedUserIds];
    const requests: ReviewedEdit[] = [];
    try {
      if (dirty.includes('modify_libraries')) {
        if (loadingLibrarySelections || librarySelectionsError) throw Error('Library details are not ready.');
        for (const group of Object.values(librarySelectionsByServer)) {
          if (group.error) throw Error(group.error);
          if (group.users.length) requests.push({label: `Library access · ${group.serverNickname}`, ids: group.users.map(user => user.uuid), intent: {action: 'update_libraries', has_all_libraries: group.grantAllLibraries, library_ids: group.grantAllLibraries ? [] : editLibraryExternalIds(group.libraries, group.libraryChecks)}});
        }
        if (!requests.length) throw Error('No service users are available for library changes.');
      }
      if (dirty.includes('manage_expiration')) {
        if (expirationMode === 'set' && !expirationDate) throw Error('Select an expiration date.');
        if (expirationMode === 'extend' && (!Number.isInteger(extendDays) || extendDays < 1 || extendDays > 36500)) throw Error('Enter 1 to 36500 days.');
        const intent: EditIntent = expirationMode === 'set' ? {action: 'set_expiration', expires_at: expirationDate!.toISOString().replace(/\.\d{3}Z$/, 'Z')} : expirationMode === 'extend' ? {action: 'extend_access', days: extendDays} : {action: 'clear_expiration'};
        requests.push({label: 'Expiration', ids, intent});
      }
      if (dirty.includes('manage_4k_transcode')) requests.push({label: '4K transcoding', ids, intent: {action: 'set_4k_transcode', allow_4k_transcode: allow4kTranscode === 'allow'}});
      if (dirty.includes('manage_purge_protection')) requests.push({label: 'Purge protection', ids, intent: {action: 'set_purge_protection', purge_protected: purgeProtection === 'protect'}});
      if (dirty.includes('manage_server_access')) {
        if (!accessAccounts) throw Error(accessError ?? 'Account details are not ready.');
        if (serverAccess === 'delete' && dirty.length > 1) throw Error('Delete runs on its own. Reset the other changes first.');
        if (!accessIds.length) throw Error(serverAccess === 'delete' ? 'Nothing to delete with these choices.' : 'No server accounts to change.');
        const label = serverAccess === 'delete' ? 'Delete users' : serverAccess === 'disable' ? 'Disable access' : 'Re-enable access';
        requests.push({label, ids: accessIds, intent: {action: serverAccess === 'delete' ? 'delete_users' : serverAccess === 'disable' ? 'disable_access' : 'enable_access'}});
      }
      if (dirty.includes('manage_local_link')) {
        if (localLinkMode === 'unlink') requests.push({label: 'Unlink accounts', ids, intent: {action: 'unlink_local'}});
        else {
          if (linkContextError || localUsersError || serviceOptionsError || loadingLinkContext || loadingLocalUsers || loadingServiceOptions) throw Error('Account details are not ready.');
          if (multipleLocalUsersSelected || !targetLocalUserUuid || !selectedServiceUserUuids.size) throw Error('Select one local account and at least one service user.');
          requests.push({label: 'Link accounts', ids: [...selectedServiceUserUuids], intent: {action: 'link_local', target_local_user_uuid: targetLocalUserUuid}});
        }
      }
      if (!requests.length) throw Error('Choose at least one change.');
      if (requests.length > 32) throw Error('Review up to 32 operations at a time.');
      setReview(requests);
    } catch (err) { error(err instanceof Error ? err.message : 'Could not review changes.'); }
  };

  const applyReviewed = async () => {
    if (!review || busy.current || results) return;
    busy.current = true;
    setSubmitting(true);
    try {
      const next = await runReviewedEdits(client.current, review, receipt => {
        saveEditIds(actor, [...new Set([...savedEditIds(actor), receipt.id])]);
        if (!savedEditIds(actor).includes(receipt.id)) throw Error('Operation status cannot be saved. No change was sent.');
      }, undefined, receipt => confirm(`${receipt.warnings.join('\n\n')}\n\nContinue?`));
      setResults(next);
      const completed = new Set(next.filter(item => item.status === 'completed').map(item => item.receipt?.id));
      saveEditIds(actor, savedEditIds(actor).filter(id => !completed.has(id)));
      onComplete?.();
    } finally { busy.current = false; setSubmitting(false); }
  };

  const describeIntent = (request: ReviewedEdit) => {
    const intent = request.intent;
    switch (intent.action) {
      case 'update_libraries': {
        if (intent.has_all_libraries) return 'Grant access to all libraries.';
        const names = Object.values(librarySelectionsByServer).filter(group => group.users.some(user => request.ids.includes(user.uuid))).flatMap(group => group.libraries)
          .filter(library => (intent.library_ids ?? []).includes(String(library.external_id ?? ''))).map(library => library.name);
        return names.length ? `Grant access to: ${names.join(', ')}.` : 'Remove access to all libraries.';
      }
      case 'set_expiration': return `Set expiration to ${expirationDate?.toLocaleDateString() ?? intent.expires_at}.`;
      case 'extend_access': return `Extend expiration by ${intent.days} days for users with an expiration.`;
      case 'clear_expiration': return 'Clear existing expiration dates.';
      case 'set_4k_transcode': return `${intent.allow_4k_transcode ? 'Allow' : 'Block'} 4K transcoding.`;
      case 'set_purge_protection': return intent.purge_protected ? 'Protect from inactivity purges.' : 'Remove purge protection.';
      case 'link_local': return `Link to ${localUsers.find(user => user.uuid === intent.target_local_user_uuid)?.displayName || 'the selected local account'}.`;
      case 'unlink_local': return 'Unlink selected service accounts.';
      case 'disable_access': return 'Take away their access to the server. Their MUM account, links and history stay.';
      case 'enable_access': return 'Give back the access they had when they were disabled.';
      case 'delete_users': return deleteScope === 'servers' ? 'Removed from their servers. Their MUM accounts stay.' : deleteScope === 'mum' ? 'MUM accounts are deleted and can no longer sign in. Their server accounts stay, no longer linked.' : 'MUM accounts are deleted and server accounts are removed from their servers.';
      default: return request.label;
    }
  };
  const accountLabel = (uuid: string) => {
    const service = Object.values(librarySelectionsByServer).flatMap(group => group.users).find(user => user.uuid === uuid)
      ?? selectionServiceUsers.find(user => user.uuid === uuid)
      ?? selectionLocalUsers.find(user => user.uuid === uuid);
    return accessAccounts?.find(account => account.uuid === uuid)?.name || service?.displayName || userNames[uuid] || uuid;
  };

  // Review lists a change's accounts folded by MUM accounts and by server.
  const reviewGroups = (ids: readonly string[]) => {
    const groups: { key: string; label: string; serverId: number | null; serviceType: string; accounts: AccessAccount[] }[] = [];
    for (const uuid of ids) {
      const account = accessAccounts?.find(item => item.uuid === uuid)
        ?? { uuid, name: accountLabel(uuid), mum: false, serverId: null, serverName: '', serviceType: '', avatarUrl: null, owner: null };
      const key = account.mum ? 'mum' : account.serverId !== null ? `server-${account.serverId}` : 'accounts';
      let group = groups.find(item => item.key === key);
      if (!group) {
        group = { key, label: account.mum ? 'MUM accounts' : account.serverId !== null ? account.serverName : 'Accounts', serverId: account.serverId, serviceType: account.serviceType, accounts: [] };
        groups.push(group);
      }
      group.accounts.push(account);
    }
    return groups;
  };
  const reviewQuery = reviewSearch.trim().toLowerCase();
  const reviewRowLimit = 20;

  // The dropdown and the desktop sidebar list the same actions; Server access,
  // which also deletes users, is kept apart at the end.
  const actions = [
    { value: 'modify_libraries', label: 'Library access', icon: faFolder, hint: 'Choose which libraries they can see' },
    { value: 'manage_expiration', label: 'Expiration', icon: faCalendar, hint: 'Set, extend or clear access dates' },
    { value: 'manage_4k_transcode', label: '4K transcoding', icon: faFilm, hint: 'Allow or block 4K transcodes' },
    { value: 'manage_purge_protection', label: 'Purge protection', icon: faShieldHalved, hint: 'Keep them out of inactivity purges' },
    { value: 'manage_local_link', label: 'Local account link', icon: faLink, hint: 'Link or unlink a MUM account' },
    { value: 'manage_server_access', label: 'Server access', icon: faBan, hint: 'Disable, re-enable or delete users' },
  ];
  const selectedAction = actions.find(item => item.value === action);
  const deleting = action === 'manage_server_access' && serverAccess === 'delete';

  const actionPanel = selectedAction ? (
    <div className="space-y-4">
      <div>
        <h4 className={`flex items-center gap-2 text-lg font-medium ${deleting ? 'text-destructive' : ''}`}>
          <FontAwesomeIcon icon={deleting ? faTrash : selectedAction.icon} className={`text-sm ${deleting ? '' : 'text-primary'}`} />
          {selectedAction.label}
        </h4>
        <p className="text-sm text-muted-foreground">{selectedAction.hint}</p>
      </div>
      <div className="rounded-lg border border-border bg-surface p-4">
        {renderActionContent()}
      </div>
    </div>
  ) : null;

  // Desktop: the actions are a sidebar beside the chosen action's settings.
  // Only the settings column scrolls, so the sidebar never moves.
  const sidebarBody = (
    <div className="flex h-full min-h-0 gap-6">
      <nav aria-label="Edit actions" className="w-56 shrink-0 space-y-1 overflow-y-auto rounded-lg bg-muted/20 p-3">
        {actions.map(item => {
          const selected = item.value === action;
          const separated = item.value === 'manage_server_access';
          return (
            <div key={item.value}>
              {separated && <div className="my-2 border-t border-border" />}
              <button
                type="button"
                disabled={submitting || Boolean(results)}
                aria-current={selected ? 'true' : undefined}
                onClick={() => setAction(item.value)}
                className={`flex w-full items-start gap-3 rounded-md px-3 py-2 text-left text-sm transition-colors disabled:pointer-events-none disabled:opacity-50 ${
                  selected ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
                }`}
              >
                <FontAwesomeIcon icon={item.icon} className={`mt-0.5 w-4 shrink-0 ${selected ? 'text-primary' : ''}`} />
                <span className="min-w-0">
                  <span className="block">{item.label}</span>
                </span>
                {dirty.includes(item.value) && <span className="ml-auto mt-1 size-2 shrink-0 rounded-full bg-primary" aria-label={`${item.label} has unsaved changes`} />}
              </button>
            </div>
          );
        })}
      </nav>
      <div className="min-h-0 min-w-0 flex-1 overflow-y-auto pr-2">
        {actionPanel ?? (
          <div className="flex h-full min-h-55 flex-col items-center justify-center gap-3 p-6 text-center text-sm text-muted-foreground">
            <div className="flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary"><FontAwesomeIcon icon={faUsersGear} className="size-5" /></div>
            <p>Choose an action on the left to change the {selectedUserIds.size} selected user{selectedUserIds.size !== 1 ? 's' : ''}.</p>
          </div>
        )}
      </div>
    </div>
  );

  // Tablets and phones keep the dropdown above the action's settings.
  const dropdownBody = (
    <div className="space-y-6 py-4">
      <div className="space-y-2">
        <Label htmlFor="action">
          <FontAwesomeIcon icon={faListCheck} className="text-primary text-sm mr-2" />
          Action to Perform
        </Label>
        <Select value={action} disabled={submitting} onValueChange={setAction}>
          <SelectTrigger id="action" className="h-11">
            <SelectValue placeholder="Choose an action..." />
          </SelectTrigger>
          <SelectContent>
            {actions.map(item => (
              <SelectItem key={item.value} value={item.value}>
                <FontAwesomeIcon icon={item.icon} className="mr-2" />
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {actionPanel}
    </div>
  );

  const footer = recovery ? [
    <Button key="refresh" variant="outline" disabled={recovering} onClick={() => void refreshRecovery()}>Refresh status</Button>,
    <Button key="acknowledge" disabled={!canFinishEditReview(recovery.receipts, recovery.missing, recovering)} onClick={() => { saveEditIds(actor, []); setRecovery(null); }}>Acknowledge results</Button>,
  ] : results ? [
    savedEditIds(actor).length > 0 && <Button key="refresh" variant="outline" onClick={() => void refreshRecovery()}>Refresh status</Button>,
    <Button key="close" onClick={() => { dirtyRef.current = []; setDirty([]); onClose(); }}>Close</Button>,
  ] : review ? [
    closeWarning && <span key="message" role="status" className="mr-auto self-center text-sm font-medium text-destructive">Apply or go back and reset your changes before closing.</span>,
    <Button key="back" variant="outline" disabled={submitting} onClick={() => setReview(null)}>Back</Button>,
    review.some(request => request.intent.action === 'delete_users')
      ? <Button key="apply" variant="destructive" disabled={submitting || selectionChanged} onClick={() => void applyReviewed()}>{submitting ? 'Deleting…' : `Delete ${plural(review.reduce((sum, request) => sum + request.ids.length, 0), 'account')}`}</Button>
      : <Button key="apply" disabled={submitting || selectionChanged} onClick={() => void applyReviewed()}>{submitting ? 'Applying…' : 'Apply changes'}</Button>,
  ] : [
    dirty.length > 0 && <span key="message" role="status" className={`mr-auto self-center text-sm font-medium ${closeWarning ? 'text-destructive' : ''}`}>{closeWarning ? 'Review or reset your changes before closing.' : 'Careful — you have unsaved changes!'}</span>,
    dirty.length > 0 && <Button key="reset" variant="ghost" disabled={submitting} onClick={() => { dirtyRef.current = []; setDirty([]); setDraftEpoch(value => value + 1); }}>Reset all</Button>,
    <Button key="review" disabled={dirty.length === 0 || submitting || selectionChanged || recovering} onClick={prepareReview}>Review changes</Button>,
  ];

  const reviewBody = review && <div className="space-y-4 overflow-y-auto">
    <h3 className="text-lg font-semibold">{results ? 'Results' : 'Review changes'}</h3>
    {dirty.includes('modify_libraries') && unsupportedLibraryServiceUsers.length > 0 && <p className="text-sm text-muted-foreground">Library access is unavailable for {unsupportedLibraryServiceUsers.map(user => user.displayName).join(', ')}; those accounts will be skipped for this action.</p>}
    {review.some(request => request.ids.length > 5) && (
      <div className="flex items-center gap-3">
        <Input type="search" aria-label="Find an account" placeholder="Find an account…" value={reviewSearch} onChange={event => setReviewSearch(event.target.value)} className="h-11 flex-1" />
      </div>
    )}
    {review.map((request, index) => {
      const result = results?.[index];
      return <div key={index} className="space-y-3 rounded-lg border bg-surface p-4 text-sm">
        <div className="font-semibold">{request.label} · {plural(request.ids.length, 'account')}</div>
        <div className="text-muted-foreground">{describeIntent(request)}</div>
        <div className="space-y-2">
          {reviewGroups(request.ids).map(group => {
            const shown = reviewQuery ? group.accounts.filter(account => `${account.name} ${account.owner ?? ''}`.toLowerCase().includes(reviewQuery)) : group.accounts;
            if (reviewQuery && shown.length === 0) return null;
            const groupKey = `${index}-${group.key}`;
            const open = Boolean(reviewQuery) || openReviewGroups.has(groupKey);
            const all = openReviewGroups.has(`${groupKey}-all`);
            return <div key={group.key} className="overflow-hidden rounded-lg border border-border bg-background/40">
              <button type="button" aria-expanded={open} onClick={() => setOpenReviewGroups(prev => { const next = new Set(prev); if (next.has(groupKey)) next.delete(groupKey); else next.add(groupKey); return next; })} className="flex min-h-12 w-full items-center gap-3 px-3 text-left">
                <FontAwesomeIcon icon={faChevronRight} className={cn('size-3 text-muted-foreground transition-transform', open && 'rotate-90')} />
                {group.serverId !== null
                  ? <ServerBadge server={{ service_type: group.serviceType, server_id: group.serverId }} label={group.label} />
                  : <Badge color="bg-primary" icon={faUser} hover={false}>{group.label}</Badge>}
                <span className="ml-auto font-semibold">{shown.length}</span>
              </button>
              {open && <div className="border-t border-border px-3 pb-2 pl-9">
                {(all || reviewQuery ? shown : shown.slice(0, reviewRowLimit)).map(account => (
                  <div key={account.uuid} className="flex min-h-11 items-center gap-3 border-b border-border/60 last:border-b-0">
                    <UserAvatar user={{ avatar_url: account.avatarUrl, display_name: account.name, user_type: account.mum ? 'local' : 'service', service_type: account.serviceType }} />
                    <span className="min-w-0 truncate font-medium">{account.name}</span>
                    {account.owner && <span className="truncate text-muted-foreground">MUM account: {account.owner}</span>}
                  </div>
                ))}
                {!all && !reviewQuery && shown.length > reviewRowLimit && (
                  <Button type="button" variant="link" size="sm" className="h-11 px-0" onClick={() => setOpenReviewGroups(prev => new Set(prev).add(`${groupKey}-all`))}>Show {shown.length - reviewRowLimit} more</Button>
                )}
              </div>}
            </div>;
          })}
        </div>
        {result && <div role="status"><div>{result.status.replace('_', ' ')}{result.receipt ? ` · Reference ${result.receipt.id}` : ''}</div>
          {result.message && <div>{result.message}</div>}
          {result.receipt?.results.map(row => <div key={row.uuid} className="break-all text-xs">{accountLabel(row.uuid)}: {row.outcome}{row.reason ? ` (${row.reason.replace(/_/g, ' ')})` : ''}</div>)}
        </div>}
      </div>;
    })}
  </div>;
  const recoveryBody = recovery && <div className="space-y-4 overflow-y-auto">
    <h3 className="text-lg font-semibold">Previous operation results</h3>
    <p className="text-sm text-muted-foreground">Review these results before starting another change. Refresh status for operations still running or awaiting review.</p>
    {recovery.errors.map(message => <p key={message} role="alert" className="break-all text-sm text-destructive">{message}</p>)}
    {recovery.receipts.map(receipt => <div key={receipt.id} className="space-y-1 rounded-lg border bg-surface p-4 text-sm">
      <div className="font-semibold">{receipt.action.replace(/_/g, ' ')} · {receipt.state.replace(/_/g, ' ')}</div>
      <div className="break-all text-xs text-muted-foreground">Reference {receipt.id}</div>
      {receipt.results.map(row => <div key={row.uuid} className="break-all text-xs">{accountLabel(row.uuid)}: {row.outcome}{row.reason ? ` (${row.reason.replace(/_/g, ' ')})` : ''}</div>)}
      {receipt.state === 'needs_review' && receipt.summary.unknown > 0 && <Button variant="outline" size="sm" disabled={recovering} onClick={() => void checkProviderResult(receipt)}>Check provider result</Button>}
    </div>)}
  </div>;

  return (
    <ResponsiveDialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      title={
        <div className="flex items-center gap-3">
          <div className="flex size-9 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faUsersGear} className="text-primary" />
          </div>
          <span>Edit Users</span>
        </div>
      }
      description={`Edit ${selectedUserIds.size} selected user${selectedUserIds.size !== 1 ? 's' : ''}.`}
      footer={footer}
      size="lg"
      contentClassName="flex h-[85vh] max-h-[85vh] flex-col"
      headerClassName="-mx-6 -mt-6 rounded-t-lg border-b border-border bg-surface-raised px-6 py-3 [&>p]:sr-only"
      footerClassName={`-mx-6 -mb-6 rounded-b-lg border-t px-6 py-3 transition-colors ${closeWarning ? 'border-destructive bg-destructive/10' : 'border-border bg-surface-raised'}`}
      bodyClassName={desktop ? 'min-h-0 max-h-none flex-1 overflow-hidden' : 'min-h-0 max-h-none flex-1 overflow-y-auto pt-2'}
    >
      <div ref={anchor} className="contents">
        {selectionChanged && <p role="alert" className="text-sm text-destructive">The selection changed or the session changed. Reset drafts before applying changes.</p>}
        {recoveryBody ?? reviewBody ?? (desktop ? sidebarBody : dropdownBody)}
      </div>
    </ResponsiveDialog>
  );
};
