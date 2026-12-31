import { useState, useEffect, useMemo, useRef, useSyncExternalStore } from 'react';
import { Button } from '../ui/button';
import { Label } from '../ui/label';
import { Input } from '../ui/input';
import { Alert, AlertDescription, AlertTitle } from '../ui/alert';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../ui/select';
import { type Library } from '../../hooks/useLibraries';
import { useUserServers } from '../../hooks/useUserServers';
import { accountCapabilities, fetchUserServerLibraries } from '../../lib/userServers';
import { requestJson } from '../../util/apiClient';
import { localDayStart, tomorrow } from '../../util/calendarDates';
import { EditOperationsClient, readEditExpiry, editExpiryNote, type EditExpiryOverview, type EditIntent, type EditReceipt } from '../../lib/editOperations';
import { savedEditIds, saveEditIds, readEditReceipts, canFinishEditReview } from '../../lib/editOperations';
import { runReviewedEdits, type ReviewedEdit, type ReviewedEditResult } from '../../lib/reviewedEdits';
import { fetchMUMAccounts, type MUMAccountOption } from '../../lib/mumAccounts';
import { linkChanged, linkEditRequests, linkSummary, type LinkChoices, type LinkRow } from '../../lib/linkedAccounts';
import { useAlerts } from '../../contexts/AlertContext';
import { useAuth } from '../../contexts/AuthContext';
import { getAuthSnapshot, subscribeToAuthStore } from '../../store/authStore';
import { useMediaQuery } from '../../store/mediaQueryStore';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { UserAvatar } from './UserAvatar';
import { ServerBadge, ServerChip } from './PersonServers';
import { cn, listNames } from '@/lib/utils';
import { serverColorStyle } from '@/lib/serverColor';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { useUnsavedWarning } from '@/hooks/useUnsavedWarning';
import { ChangedMark } from '@/components/common/ChangedMark';
import { LibraryAccessPicker } from '@/components/common/LibraryAccessPicker';
import { Switch } from '../ui/switch';
import { Spinner } from '@/components/ui/spinner'
import {
  faArrowRight,
  faBan,
  faCalendar,
  faCalendarPlus,
  faFolder,
  faInfinity,
  faLink,
  faListCheck,
  faRotateLeft,
  faShieldHalved,
  faSliders,
  faTrash,
  faTriangleExclamation,
  faUnlock,
  faUsersGear,
} from '@fortawesome/free-solid-svg-icons';
import { InfoButton } from '../common/InfoButton';
import { peopleLosingLastServerAccount } from '../../lib/lastServerAccounts';
import { LastServerAccountChoice } from './LastServerAccountChoice';
import { ServerAccessCard } from './ServerAccessCard';
import { EditReviewCard, ResultBanner, type ReviewCardItem, type ReviewPerson } from './EditReviewCard';
import { editActionLabels, reviewCardGroups } from '../../lib/editReview';
import { libraryPlan } from '../../lib/libraryChanges';
import { EditFeaturesSection } from './EditFeaturesSection';
import { chooseFeature, describeFeatureIntent, featureRequests, featureServers, readFeatureAccount, type FeatureAccount, type FeatureChoices, type FeatureServer } from '../../lib/editFeatures';
import { SearchInput } from '@/components/common/SearchInput';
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
  ownerUuid: string | null;
  /** The owner's other server accounts still on their servers. */
  others: string[];
  othersComplete: boolean;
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
  linked_local_user?: { uuid?: string; display_name?: string | null; username?: string | null } | null;
  linked_accounts?: { uuid?: string }[] | null;
};

const plural = (count: number, word: string) => `${count} ${word}${count === 1 ? '' : 's'}`;

interface LibraryChecks {
  [libraryId: string]: boolean;
}

interface SelectedServiceLibraryUser {
  uuid: string;
  displayName: string;
  avatarUrl: string | null;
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
  /** Libraries only some of the accounts hold; left as they are unless changed. */
  mixedLibraries: LibraryChecks;
  grantAllLibraries: boolean;
  error?: string | null;
}

export const EditUsersModal = ({ isOpen, onClose, selectedUserIds, onComplete, initialAction = '', userNames = {} }: EditUsersModalProps) => {
  const [action, setAction] = useState<string>(initialAction);
  const desktop = useMediaQuery('(min-width: 1024px)');
  const { user, hasPermission } = useAuth();
  const canEdit = hasPermission('edit_users');
  const canLink = hasPermission('link_accounts');
  const canDelete = hasPermission('delete_users');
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
  const [confirmIgnore, setConfirmIgnore] = useState(false);
  const libraryBaseline = useRef<Record<string, LibraryServerSelection>>({});
  // Closing with unsaved changes is held: the footer turns red and the dialog
  // shakes until the changes are reviewed or reset.
  const anchor = useRef<HTMLDivElement>(null);
  const dialogTarget = useMemo(() => ({ get current() { return anchor.current?.closest<HTMLElement>('[role="dialog"]') ?? null; } }), []);
  const { warning: closeWarning, warn: warnClose } = useUnsavedWarning(dirty.length > 0, dialogTarget);
  const change = (name: string, enabled: boolean) => {
    dirtyRef.current = enabled ? [...new Set([...dirtyRef.current, name])] : dirtyRef.current.filter(item => item !== name);
    setDirty(dirtyRef.current);
  };
  const refreshRecovery = async () => {
    const sequence = ++recoverySequence.current;
    const generation = getAuthSnapshot().generation;
    const ids = savedEditIds(actor);
    setConfirmIgnore(false);
    setRecovering(true);
    try {
      try {
        const waiting = await client.current.reviewIds();
        ids.push(...waiting);
      } catch {
        if (sequence === recoverySequence.current && generation === getAuthSnapshot().generation) {
          error('Could not check for other unconfirmed changes. Reopen Edit Users to try again.');
        }
      }
      if (sequence !== recoverySequence.current || generation !== getAuthSnapshot().generation) return;
      if (!ids.length) { setRecovery(null); return; }
      const next = await readEditReceipts(client.current, ids);
      if (sequence === recoverySequence.current && generation === getAuthSnapshot().generation) setRecovery(next);
    } finally {
      if (sequence === recoverySequence.current) setRecovering(false);
    }
  };
  const unconfirmed = recovery?.receipts.filter(item => item.state === 'needs_review' && item.summary.unknown > 0) ?? [];
  const ignoreChanges = async () => {
    if (busy.current || recovering || !unconfirmed.length) return;
    const sequence = ++recoverySequence.current;
    const generation = getAuthSnapshot().generation;
    busy.current = true;
    setRecovering(true);
    setConfirmIgnore(false);
    try {
      for (const receipt of unconfirmed) {
        if (sequence !== recoverySequence.current || generation !== getAuthSnapshot().generation) return;
        const updated = await client.current.ignore(receipt);
        if (sequence !== recoverySequence.current || generation !== getAuthSnapshot().generation) return;
        setRecovery(previous => previous && ({
          ...previous, receipts: previous.receipts.map(item => item.id === updated.id ? updated : item),
        }));
      }
    } catch {
      if (sequence === recoverySequence.current) error('Could not confirm the result. Refresh status before trying again.');
    } finally {
      busy.current = false;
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
  // What the date field holds. A typed date can be before the first one allowed, so it counts only once it is valid.
  const [expirationDay, setExpirationDay] = useState('');
  const firstExpirationDay = tomorrow();
  const readExpirationDay = (day: string) => day >= firstExpirationDay ? localDayStart(day) ?? undefined : undefined;
  const expirationDate = readExpirationDay(expirationDay);
  const [expirationMode, setExpirationMode] = useState<'set' | 'extend' | 'clear'>('set');
  // Which selected users have an expiration date; null until read.
  const [expiryOverview, setExpiryOverview] = useState<EditExpiryOverview | null>(null);
  const [expiryOverviewFailed, setExpiryOverviewFailed] = useState(false);
  const noneDated = expiryOverview !== null && expiryOverview.dated === 0;
  const expiryNote = editExpiryNote(expiryOverview);
  const expirationChanged = (date: Date | undefined) => Boolean(date) && (!expiryOverview?.dates || expiryOverview.dates.some(value => !value || new Date(value).getTime() !== date!.getTime()));

  // Features state: each server's cards and the switches changed on them.
  const [featureAccounts, setFeatureAccounts] = useState<(FeatureAccount | null)[] | null>(null);
  const [featuresError, setFeaturesError] = useState<string | null>(null);
  const [featureChoices, setFeatureChoices] = useState<FeatureChoices>({});
  const chooseServerFeature = (server: FeatureServer, key: Parameters<typeof chooseFeature>[2], value: boolean | undefined) => {
    const next = chooseFeature(featureChoices, server, key, value);
    setFeatureChoices(next);
    change('manage_features', Object.keys(next).length > 0);
  };

  // Purge protection state
  const [purgeProtection, setPurgeProtection] = useState<'unchanged' | 'protect' | 'unprotect'>('unchanged');
  const [serverAccess, setServerAccess] = useState<'unchanged' | 'disable' | 'enable' | 'delete'>('unchanged');
  // Server access reaches the servers left on, and Delete what the scope names;
  // each account is read from MUM, so accounts on other pages count too.
  const [accessAccounts, setAccessAccounts] = useState<AccessAccount[] | null>(null);
  const [accessError, setAccessError] = useState<string | null>(null);
  const [leftOutServers, setLeftOutServers] = useState<Set<number>>(new Set());
  const [deleteScope, setDeleteScope] = useState<'everything' | 'servers'>('everything');
  // What happens to the MUM accounts of people a delete leaves without server accounts.
  const [lastAccountChoice, setLastAccountChoice] = useState<'keep' | 'delete' | null>(null);
  const [reviewSearch, setReviewSearch] = useState('');
  const [showDetails, setShowDetails] = useState(false);
  // Names, pictures and servers of the accounts the review and results list.
  const [reviewPeople, setReviewPeople] = useState<Record<string, ReviewPerson>>({});
  // Delete runs on its own, so it waits until other changes are applied or reset.
  const otherChanges = dirty.some(item => item !== 'manage_server_access');

  // Linked accounts state: each selected server account, who owns it now and
  // the MUM account chosen for it ('' is nobody).
  const [linkRows, setLinkRows] = useState<LinkRow[] | null>(null);
  const [linkChoices, setLinkChoices] = useState<LinkChoices>({});
  const [linkSkipped, setLinkSkipped] = useState(0);
  const [mumAccounts, setMumAccounts] = useState<MUMAccountOption[]>([]);
  const [linkError, setLinkError] = useState<string | null>(null);
  const mumName = (uuid: string) => mumAccounts.find(account => account.uuid === uuid)?.displayName ?? linkRows?.find(row => row.owner?.uuid === uuid)?.owner?.name ?? 'MUM account';
  const chooseOwner = (uuid: string, owner: string) => {
    const next = {...linkChoices, [uuid]: owner};
    setLinkChoices(next);
    change('manage_local_link', linkChanged(linkRows ?? [], next));
  };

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

  const { servers } = useUserServers();
  const reviewServerStyle = (server: { id: number; serviceType: string }) => serverColorStyle(server.serviceType, servers.find(item => item.id === server.id)?.color);
  const capabilities = useMemo(() => accountCapabilities(servers), [servers]);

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
      setLibrarySelectionsByServer({});
      setLibrarySelectionsError(null);
      setUnsupportedLibraryServiceUsers([]);
      setExpirationMode('set');
      setExpirationDay('');
      setExtendDays(30);
      setFeatureAccounts(null);
      setFeaturesError(null);
      setFeatureChoices({});
      setPurgeProtection('unchanged');
      setServerAccess('unchanged');
      setLeftOutServers(new Set());
      setDeleteScope('everything');
      setLastAccountChoice(null);
      setReviewSearch('');
      setShowDetails(false);
      setLinkRows(null);
      setLinkChoices({});
      setLinkError(null);
    }
  }, [isOpen, selectionKey, draftEpoch, auth.generation]);

  const libraryScopedSupportByService = useMemo<Record<string, boolean>>(() =>
    Object.fromEntries(Object.entries(capabilities).map(([serviceType, held]) => [serviceType, held.includes('users.libraries.update')])), [capabilities]);

  // The cards follow the accounts read for Features and what each media service can change.
  const featureCards = useMemo(() => {
    if (!featureAccounts) return null;
    return featureServers(featureAccounts, capabilities);
  }, [featureAccounts, capabilities]);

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
            avatar_url?: string | null;
            has_all_libraries?: boolean | null;
            display_name?: string | null;
            username?: string | null;
            local_username?: string | null;
            external_username?: string | null;
            external_email?: string | null;
            email?: string | null;
          };
        };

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
              avatarUrl: detail.avatar_url ?? null,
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
              librariesForServer = await fetchUserServerLibraries(serverId);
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
            const mixed: LibraryChecks = {};
            allLibraryIds.forEach((libraryId) => {
              nextChecks[libraryId] =
                allUsersHaveAllLibraries || intersection.has(libraryId);
              if (!nextChecks[libraryId] && normalizedAllowedSets.some(set => set.has(libraryId))) mixed[libraryId] = true;
            });

            const selection: LibraryServerSelection = {
              serverId: Number(serverId),
              serverNickname: firstUser.serverNickname,
              serviceType: firstUser.serviceType,
              users: usersForServer,
              libraries: librariesForServer,
              libraryChecks: nextChecks,
              mixedLibraries: mixed,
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

  // Features reads every selected account for its current settings.
  useEffect(() => {
    if (!isOpen || action !== 'manage_features' || dirtyRef.current.includes('manage_features')) return;
    let cancelled = false;
    setFeatureAccounts(null);
    setFeaturesError(null);
    Promise.all([...selectedUserIds].map(async (uuid) => {
      try {
        return (await requestJson<{ data: unknown }>(`/api/users/${uuid}`))?.data ?? null;
      } catch {
        throw Error(`Could not load selected account ${uuid}. Nothing will be changed.`);
      }
    })).then(
      details => {
        if (cancelled || dirtyRef.current.includes('manage_features')) return;
        setFeatureAccounts(details.map(readFeatureAccount));
      },
      err => { if (!cancelled) setFeaturesError(err instanceof Error ? err.message : 'Could not load the selected accounts.'); },
    );
    return () => { cancelled = true; };
    // selectionKey stands for selectedUserIds.
  }, [isOpen, action, selectionKey, auth.accessToken, draftEpoch]);

  useEffect(() => {
    if (!isOpen || action !== 'manage_local_link' || dirtyRef.current.includes('manage_local_link')) return;
    let cancelled = false;
    setLinkRows(null);
    setLinkError(null);
    (async () => {
      try {
        const [details, accounts] = await Promise.all([
          Promise.all([...selectedUserIds].map(async (uuid) => {
            try {
              const response = await requestJson<{ data: any }>(`/api/users/${uuid}`);
              return response?.data ?? null;
            } catch {
              throw Error(`Could not load selected account ${uuid}. No reduced selection will be submitted.`);
            }
          })),
          fetchMUMAccounts(),
        ]);
        if (cancelled || dirtyRef.current.includes('manage_local_link')) return;
        const services = details.filter(detail => String(detail?.user_type ?? '').toLowerCase() === 'service');
        const rows: LinkRow[] = services.map(detail => ({
          uuid: detail.uuid,
          displayName: getDisplayName(detail),
          serviceType: detail.service_type ?? null,
          serverName: detail.server_nickname ?? null,
          avatarUrl: detail.avatar_url ?? null,
          owner: detail.linked_local_user?.uuid ? {uuid: detail.linked_local_user.uuid, name: detail.linked_local_user.display_name || detail.linked_local_user.username || 'MUM account'} : null,
        }));
        setMumAccounts(accounts);
        setLinkRows(rows);
        setLinkSkipped(details.length - services.length);
        setLinkChoices(Object.fromEntries(rows.map(row => [row.uuid, row.owner?.uuid ?? ''])));
      } catch (err) {
        if (!cancelled) setLinkError(err instanceof Error ? err.message : 'Account details are unavailable.');
      }
    })();
    return () => { cancelled = true; };
  }, [isOpen, action, selectedUserIds, auth.accessToken, draftEpoch]);

  // Servers without per-user library controls, shown as badges; their
  // accounts are skipped by Library access.
  const unsupportedLibraryServers = useMemo(() => {
    const byServer = new Map<number, { serverId: number; name: string; serviceType: string; count: number }>();
    for (const serviceUser of unsupportedLibraryServiceUsers) {
      const entry = byServer.get(serviceUser.serverId) ?? { serverId: serviceUser.serverId, name: serviceUser.serverNickname, serviceType: serviceUser.serviceType, count: 0 };
      entry.count++;
      byServer.set(serviceUser.serverId, entry);
    }
    return [...byServer.values()].sort((a, b) => a.name.localeCompare(b.name));
  }, [unsupportedLibraryServiceUsers]);
  const unsupportedServersLine = unsupportedLibraryServers.length > 0 && (
    <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground" title="These servers have no per-user library controls, so their accounts are skipped.">
      <FontAwesomeIcon icon={faTriangleExclamation} className="size-3.5 text-status-warning" />
      <span>Unsupported servers:</span>
      {unsupportedLibraryServers.map(server => (
        <ServerBadge key={server.serverId} server={{ service_type: server.serviceType, server_id: server.serverId }} label={server.count > 1 ? `${server.name} · ${server.count}` : server.name} />
      ))}
    </div>
  );

  const getLibraryIdentifier = (library: Library, _serviceTypeHint?: string): string => {
    return String(library.id);
  };

  // Whether a server's library choices differ from what was loaded. Only
  // changed servers are sent: an untouched server with several accounts
  // shows just the libraries they share, and sending that would cut each
  // account down to it.
  const libraryServerChanged = (serverId: string, selection: LibraryServerSelection) => {
    const base = libraryBaseline.current[serverId];
    if (!base) return false;
    if (base.grantAllLibraries !== selection.grantAllLibraries) return true;
    return !selection.grantAllLibraries && selection.libraries.some(library => {
      const id = getLibraryIdentifier(library, selection.serviceType);
      return Boolean(base.libraryChecks[id]) !== Boolean(selection.libraryChecks[id]) || Boolean(base.mixedLibraries[id]) !== Boolean(selection.mixedLibraries[id]);
    });
  };

  // A server's libraries for the review: each one's state now and as loaded,
  // and the libraries each account holds.
  const libraryChangeInput = (serverId: string, selection: LibraryServerSelection) => {
    const base = libraryBaseline.current[serverId] ?? selection;
    const libraries = selection.libraries.map(library => {
      const external = String(library.external_id ?? '').trim();
      if (!external) throw Error('A library has no server ID. Sync the server and try again.');
      return { id: getLibraryIdentifier(library, selection.serviceType), externalId: external, name: library.name };
    });
    const state = (from: LibraryServerSelection) => Object.fromEntries(libraries.map(library => [library.id, from.mixedLibraries[library.id] ? 'mixed' : from.libraryChecks[library.id] ? 'on' : 'off'] as const));
    const held = selection.users.map(user => user.hasAllLibraries ? libraries.map(library => library.id) : libraries.filter(library => user.allowedLibraryIds.includes(library.externalId)).map(library => library.id));
    return { libraries, held, base: state(base), now: state(selection) };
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

  // Ticks (or unticks) libraries on one server.
  const setServerLibraries = (serverId: string, libraryIds: string[], checked: boolean) => {
      const selection = librarySelectionsByServer[serverId];
      if (!selection) return;
      const libraryChecks = { ...selection.libraryChecks };
      const mixedLibraries = { ...selection.mixedLibraries };
      for (const id of libraryIds) {
        libraryChecks[id] = checked;
        delete mixedLibraries[id];
      }
      const next = { ...librarySelectionsByServer, [serverId]: { ...selection, libraryChecks, mixedLibraries } };
      change('modify_libraries', JSON.stringify(next) !== JSON.stringify(libraryBaseline.current));
      setLibrarySelectionsByServer(next);
  };

  // A click ticks a library, then unticks it; one only some of the accounts
  // had goes back to that after unticking, so it can be left alone again.
  const toggleServerLibrary = (serverId: string, id: string) => {
    const selection = librarySelectionsByServer[serverId];
    if (!selection) return;
    if (selection.mixedLibraries[id] || !selection.libraryChecks[id] && !libraryBaseline.current[serverId]?.mixedLibraries[id]) {
      setServerLibraries(serverId, [id], true);
    } else if (selection.libraryChecks[id]) {
      setServerLibraries(serverId, [id], false);
    } else {
      const next = { ...librarySelectionsByServer, [serverId]: { ...selection, mixedLibraries: { ...selection.mixedLibraries, [id]: true } } };
      change('modify_libraries', JSON.stringify(next) !== JSON.stringify(libraryBaseline.current));
      setLibrarySelectionsByServer(next);
    }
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
          ownerUuid: mum ? null : detail.linked_local_user?.uuid ?? null,
          others: (detail.linked_accounts ?? []).flatMap(account => account.uuid ? [account.uuid] : []),
          // The server lists at most 20 others; with that many, more may exist.
          othersComplete: (detail.linked_accounts ?? []).length < 20,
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

  // The review and results read each listed account once for its name,
  // picture and server. An account that cannot be read keeps its name.
  const reviewIdsKey = [...new Set([...(review ?? []).flatMap(request => request.ids), ...(recovery?.receipts ?? []).flatMap(receipt => receipt.results.map(row => row.uuid))])].sort().join(',');
  useEffect(() => {
    if (!isOpen || !reviewIdsKey) return;
    const ids = reviewIdsKey.split(',').filter(uuid => !reviewPeople[uuid]);
    if (!ids.length) return;
    let cancelled = false;
    void Promise.all(ids.map(async (uuid): Promise<ReviewPerson | null> => {
      try {
        const detail = (await requestJson<{ data?: AccessDetail }>(`/api/users/${uuid}`))?.data;
        if (!detail || detail.uuid !== uuid || !detail.user_type) return null;
        const mum = detail.user_type !== 'service';
        return { uuid, mum, name: detail.display_name || detail.username || accountLabel(uuid), avatarUrl: mum ? null : detail.avatar_url ?? null, serviceType: mum ? '' : detail.service_type || '', serverId: mum ? null : detail.server_id ?? null, serverName: mum ? '' : detail.server_nickname || '' };
      } catch { return null; }
    })).then(found => {
      if (cancelled) return;
      setReviewPeople(prev => ({ ...prev, ...Object.fromEntries(found.flatMap(person => person ? [[person.uuid, person]] : [])) }));
    });
    return () => { cancelled = true; };
    // reviewIdsKey stands for the listed accounts.
  }, [isOpen, reviewIdsKey, auth.accessToken]);

  // What Server access reaches with the current choices.
  const accessServers: { id: number; name: string; serviceType: string; count: number }[] = [];
  for (const account of accessAccounts ?? []) {
    if (account.mum || account.serverId === null) continue;
    const known = accessServers.find(server => server.id === account.serverId);
    if (known) known.count++;
    else accessServers.push({ id: account.serverId, name: account.serverName, serviceType: account.serviceType, count: 1 });
  }
  const accessMum = (accessAccounts ?? []).filter(account => account.mum);
  // Deleting people deletes all of their server accounts: a MUM account is
  // never deleted while it keeps server accounts.
  const choosesServers = !(serverAccess === 'delete' && deleteScope === 'everything');
  const accessService = (accessAccounts ?? []).filter(account => !account.mum && (account.serverId === null || !choosesServers || !leftOutServers.has(account.serverId)));
  const reachedServers = accessServers.filter(server => !choosesServers || !leftOutServers.has(server.id));
  const keptServers = accessServers.filter(server => choosesServers && leftOutServers.has(server.id));
  const deleteTargets = deleteScope === 'servers' ? accessService : [...accessMum, ...accessService];
  const losingAccess = serverAccess === 'delete' ? peopleLosingLastServerAccount(
    accessService.map(account => ({ uuid: account.uuid, owner: account.ownerUuid, ownerName: account.owner ?? '', others: account.others, othersComplete: account.othersComplete })),
    new Set(accessService.map(account => account.uuid)), new Set(deleteScope === 'everything' ? accessMum.map(account => account.uuid) : [])) : [];
  const alsoDeleted = lastAccountChoice === 'delete' ? losingAccess.map(person => person.uuid) : [];
  const accessIds = serverAccess === 'delete' ? [...deleteTargets.map(account => account.uuid), ...alsoDeleted] : accessService.map(account => account.uuid);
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

            {unsupportedServersLine}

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
                  const libraryChanged = (id: string) => Boolean(base) && (Boolean(base.libraryChecks[id]) !== Boolean(selection.libraryChecks[id]) || Boolean(base.mixedLibraries[id]) !== Boolean(selection.mixedLibraries[id]));
                  const serverChanged = libraryServerChanged(serverId, selection);
                  const names = selection.users.map((serviceUser) => serviceUser.displayName);
                  const accounts = selection.users.map(serviceUser => ({ uuid: serviceUser.uuid, name: serviceUser.displayName, avatarUrl: serviceUser.avatarUrl, serviceType: serviceUser.serviceType }));
                  return (
                  <ServerAccessCard key={serverId} style={serverColorStyle(selection.serviceType, servers.find(server => String(server.id) === serverId)?.color)} serviceType={selection.serviceType} serverName={selection.serverNickname} accounts={accounts} changed={serverChanged}>
                      {names.length > 1 && (
                        <p className="text-xs text-muted-foreground">
                          A dash marks a library only some of them have; it stays as each has it unless you change it.
                        </p>
                      )}

                      <div className="rounded-md border bg-background px-3 py-2">
                        <div className="flex items-center justify-between gap-3">
                          <Label htmlFor={`grant-all-${serverId}`} className="flex cursor-pointer items-center gap-2 text-sm font-medium">
                            <FontAwesomeIcon icon={faUnlock} className="text-blue-400" />
                            All libraries on this server
                            {grantChanged && <ChangedMark />}
                          </Label>
                          <Switch
                            id={`grant-all-${serverId}`}
                            checked={selection.grantAllLibraries}
                            onCheckedChange={(checked) => handleToggleServerGrantAll(serverId, checked === true)}
                          />
                        </div>
                      </div>

                      {selection.error ? (
                        <p className="text-sm text-destructive">{selection.error}</p>
                      ) : !selection.grantAllLibraries ? (
                        <LibraryAccessPicker
                          compact
                          libraries={selection.libraries.map((library) => ({ id: getLibraryIdentifier(library, selection.serviceType), name: library.name }))}
                          isSelected={(id) => Boolean(selection.libraryChecks[id])}
                          isMixed={(id) => Boolean(selection.mixedLibraries[id])}
                          onToggle={(id) => toggleServerLibrary(serverId, id)}
                          onAll={() => setServerLibraries(serverId, selection.libraries.map((library) => getLibraryIdentifier(library, selection.serviceType)), true)}
                          onNone={() => setServerLibraries(serverId, selection.libraries.map((library) => getLibraryIdentifier(library, selection.serviceType)), false)}
                          changed={libraryChanged}
                          fill={desktop}
                        />
                      ) : null}
                  </ServerAccessCard>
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
                  <Label htmlFor="expiration-date">
                    <FontAwesomeIcon icon={faCalendar} className="mr-2" />
                    Expiration Date
                  </Label>
                  {expirationChanged(expirationDate) && <ChangedMark />}
                </div>
                <Input
                  id="expiration-date"
                  type="date"
                  min={firstExpirationDay}
                  max="9999-12-31"
                  value={expirationDay}
                  onChange={(e) => { setExpirationDay(e.target.value); change('manage_expiration', expirationChanged(readExpirationDay(e.target.value))); }}
                  className="h-11"
                />
                {expirationDate && (
                  <p className="text-sm text-muted-foreground">
                    Users will lose access on {expirationDate.toLocaleDateString()}
                  </p>
                )}
                {expirationDay && !expirationDate && (
                  <p className="text-sm text-destructive">Choose a date after today.</p>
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

      case 'manage_features':
        return (
          <EditFeaturesSection
            servers={featureCards}
            error={featuresError}
            choices={featureChoices}
            onChoose={chooseServerFeature}
            styleOf={(server) => serverColorStyle(server.serviceType, servers.find(item => item.id === server.serverId)?.color)}
          />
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
                  {canEdit && <SelectItem value="disable">
                    <FontAwesomeIcon icon={faBan} className="mr-2" />
                    Disable access
                  </SelectItem>}
                  {canEdit && <SelectItem value="enable">
                    <FontAwesomeIcon icon={faRotateLeft} className="mr-2" />
                    Re-enable access
                  </SelectItem>}
                  {canDelete && <SelectItem value="delete" disabled={otherChanges} className="text-destructive">
                    <FontAwesomeIcon icon={faTrash} className="mr-2" />
                    Delete users
                  </SelectItem>}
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
                  ['servers', 'Server accounts only', 'Removes them from the servers you choose. Their MUM accounts stay.'],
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
            {serverAccess !== 'unchanged' && accessAccounts && accessServers.length > 0 && choosesServers && (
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
            {serverAccess === 'delete' && accessAccounts && <LastServerAccountChoice people={losingAccess} value={lastAccountChoice} onChange={setLastAccountChoice} />}
            {serverAccess === 'delete' && accessAccounts && (
              <Alert variant="destructive">
                <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
                <AlertTitle>
                  {accessIds.length === 0
                    ? 'Nothing to delete with these choices.'
                    : accessMum.length * Number(deleteScope === 'everything') + alsoDeleted.length === 0
                      ? `Removes ${plural(accessService.length, 'server account')} from ${plural(reachedServers.length, 'server')}.`
                      : `Deletes ${plural(accessMum.length * Number(deleteScope === 'everything') + alsoDeleted.length, 'MUM account')} and removes ${plural(accessService.length, 'server account')} from ${plural(reachedServers.length, 'server')}.`}
                </AlertTitle>
                <AlertDescription>
                  {keptServers.length > 0 && `Accounts on ${listNames(keptServers.map(server => server.name))} stay on their servers. `}
                  This can't be undone. You'll see every account in Review before anything is deleted.
                </AlertDescription>
              </Alert>
            )}
          </div>
        );

      case 'manage_local_link':
        return (
          <div className="space-y-4">
            <p className="text-sm text-muted-foreground">Change a row to move that server account to another MUM account. The arrow shows where it goes. Nothing on the media server changes.</p>
            {linkError ? (
              <Alert variant="warning">
                <FontAwesomeIcon icon={faTriangleExclamation} className="h-4 w-4" />
                <AlertTitle>Account details unavailable</AlertTitle>
                <AlertDescription>{linkError}</AlertDescription>
              </Alert>
            ) : !linkRows ? (
              <div className="flex items-center justify-center py-4"><Spinner className="size-4" /></div>
            ) : linkRows.length === 0 ? (
              <p className="text-sm text-muted-foreground">Select server accounts in the list to change which MUM account they belong to.</p>
            ) : (
              <div className="space-y-2">
                {linkRows.map(row => {
                  const choice = linkChoices[row.uuid] ?? row.owner?.uuid ?? '';
                  const changed = choice !== (row.owner?.uuid ?? '');
                  return (
                    <div key={row.uuid} className={cn('grid items-center gap-3 rounded-md border p-3 sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]', changed && 'border-2 border-primary')}>
                      <div className="flex min-w-0 items-center gap-3">
                        <UserAvatar user={{ avatar_url: row.avatarUrl, display_name: row.displayName, username: row.displayName, user_type: 'service', service_type: row.serviceType }} />
                        <div className="min-w-0">
                          <div className="truncate text-sm font-medium">{row.displayName}</div>
                          <div className="truncate text-xs text-muted-foreground">{(row.serviceType || 'Service').toUpperCase()}{row.serverName ? ` · ${row.serverName}` : ''} · now: <span className="font-medium text-foreground">{row.owner?.name ?? 'nobody'}</span></div>
                        </div>
                      </div>
                      <FontAwesomeIcon icon={faArrowRight} aria-label="moves to" className={cn('justify-self-center rotate-90 sm:rotate-0', changed ? 'text-primary' : 'text-muted-foreground')} />
                      <div className="space-y-1">
                        <Label htmlFor={`belongs-to-${row.uuid}`} className="flex items-center gap-2 text-xs text-muted-foreground">Belongs to {changed && <ChangedMark />}</Label>
                        <Select value={choice || 'nobody'} onValueChange={(value: string) => chooseOwner(row.uuid, value === 'nobody' ? '' : value)}>
                          <SelectTrigger id={`belongs-to-${row.uuid}`} className="w-full"><SelectValue /></SelectTrigger>
                          <SelectContent>
                            <SelectItem value="nobody">Nobody</SelectItem>
                            {mumAccounts.map(account => <SelectItem key={account.uuid} value={account.uuid}>{account.displayName}</SelectItem>)}
                          </SelectContent>
                        </Select>
                      </div>
                      {changed && <p className="text-xs text-primary sm:col-span-3">{choice ? `Moves from ${row.owner?.name ?? 'nobody'} to ${mumName(choice)}.` : `Unlinks it from ${row.owner?.name}.`}</p>}
                    </div>
                  );
                })}
                <p className="rounded-md bg-muted p-3 text-sm">{linkSummary(linkRows, linkChoices, mumName)}</p>
              </div>
            )}
            {linkSkipped > 0 && <p className="text-xs text-muted-foreground">{plural(linkSkipped, 'selected MUM account')} {linkSkipped === 1 ? 'is' : 'are'} left out: only server accounts belong to a MUM account.</p>}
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
        for (const [serverId, group] of Object.entries(librarySelectionsByServer)) {
          if (group.error) throw Error(group.error);
          if (!group.users.length || !libraryServerChanged(serverId, group)) continue;
          const base = libraryBaseline.current[serverId];
          const server = {id: group.serverId, name: group.serverNickname, serviceType: group.serviceType};
          const ids = group.users.map(user => user.uuid);
          const label = `Library access · ${group.serverNickname}`;
          if (group.grantAllLibraries) {
            requests.push({label, ids, server, intent: {action: 'update_libraries', has_all_libraries: true},
              changes: [{label: 'Library access', to: 'All libraries, including ones added later'}]});
            continue;
          }
          const input = libraryChangeInput(serverId, group);
          const plan = libraryPlan(input.libraries, input.held, input.base, input.now);
          if (base?.grantAllLibraries) {
            // Everyone had every library: the chosen list replaces it, and
            // libraries added later are no longer given.
            requests.push({label, ids, server, intent: {action: 'update_libraries', library_ids: input.libraries.filter(library => input.now[library.id] === 'on').map(library => library.externalId)},
              changes: [{label: 'Library access', to: 'Only the chosen libraries', libraries: plan.chips, notShared: plan.notShared, note: 'Libraries added to the server later are no longer given.'}]});
            continue;
          }
          // Nothing to add or remove sends nothing: an empty list would mean no libraries.
          if (!plan.add.length && !plan.remove.length) continue;
          const counts = [plan.add.length && `${plan.add.length} added`, plan.remove.length && `${plan.remove.length} removed`].filter(Boolean).join(' · ');
          requests.push({label, ids, server, intent: {action: 'update_libraries', add_library_ids: plan.add, remove_library_ids: plan.remove},
            changes: [{label: 'Library access', to: counts, libraries: plan.chips, notShared: plan.notShared,
              note: plan.losesAll ? `${ids.length === 1 ? 'They lose' : 'They all lose'} access to every library on ${group.serverNickname}.` : undefined}]});
        }
        if (!requests.length) throw Error('No service users are available for library changes.');
      }
      if (dirty.includes('manage_expiration')) {
        if (expirationMode === 'set' && !expirationDate) throw Error('Select an expiration date.');
        if (expirationMode === 'extend' && (!Number.isInteger(extendDays) || extendDays < 1 || extendDays > 36500)) throw Error('Enter 1 to 36500 days.');
        const intent: EditIntent = expirationMode === 'set' ? {action: 'set_expiration', expires_at: expirationDate!.toISOString().replace(/\.\d{3}Z$/, 'Z')} : expirationMode === 'extend' ? {action: 'extend_access', days: extendDays} : {action: 'clear_expiration'};
        requests.push({label: 'Expiration', ids, intent});
      }
      if (dirty.includes('manage_features')) {
        if (!featureCards) throw Error(featuresError ?? 'Account details are not ready.');
        const featureEdits = featureRequests(featureCards, featureChoices);
        if (!featureEdits.length) throw Error('Change at least one switch.');
        requests.push(...featureEdits);
      }
      if (dirty.includes('manage_purge_protection')) requests.push({label: 'Purge protection', ids, intent: {action: 'set_purge_protection', purge_protected: purgeProtection === 'protect'}});
      if (dirty.includes('manage_server_access')) {
        if (!accessAccounts) throw Error(accessError ?? 'Account details are not ready.');
        if (serverAccess === 'delete' && dirty.length > 1) throw Error('Delete runs on its own. Reset the other changes first.');
        if (!accessIds.length) throw Error(serverAccess === 'delete' ? 'Nothing to delete with these choices.' : 'No server accounts to change.');
        if (serverAccess === 'delete' && losingAccess.length > 0 && lastAccountChoice === null) throw Error('Choose whether to keep the MUM accounts of people left without server accounts.');
        const label = serverAccess === 'delete' ? 'Delete users' : serverAccess === 'disable' ? 'Disable access' : 'Re-enable access';
        requests.push({label, ids: accessIds, intent: {action: serverAccess === 'delete' ? 'delete_users' : serverAccess === 'disable' ? 'disable_access' : 'enable_access'}});
      }
      if (dirty.includes('manage_local_link')) {
        if (!linkRows || linkError) throw Error('Account details are not ready.');
        const linkRequests = linkEditRequests(linkRows, linkChoices, mumName);
        if (!linkRequests.length) throw Error('Change at least one Belongs to.');
        requests.push(...linkRequests);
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

  // Check again reads an unconfirmed result from its server; nothing is sent.
  const checkResultAgain = async (index: number, receipt: EditReceipt) => {
    setRecovering(true);
    try {
      const next = await client.current.reconcile(receipt);
      const settled = next.state !== 'running' && next.summary.unknown === 0 && next.summary.pending === 0;
      setResults(prev => prev && prev.map((item, i) => i === index ? { ...item, receipt: next, status: settled ? 'completed' : 'uncertain' } : item));
      if (settled) saveEditIds(actor, savedEditIds(actor).filter(id => id !== next.id));
    } catch (err) {
      error(err instanceof Error ? err.message : 'Could not check the change.');
    } finally { setRecovering(false); }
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
      case 'set_4k_transcode':
      case 'update_features':
      case 'set_plex_home': return describeFeatureIntent(intent) ?? request.label;
      case 'set_purge_protection': return intent.purge_protected ? 'Protect from inactivity purges.' : 'Remove purge protection.';
      case 'link_local': return `Link to ${mumName(intent.target_local_user_uuid ?? '')}.`;
      case 'move_local': return `Move to ${mumName(intent.target_local_user_uuid ?? '')}. Their watch history moves with them; requests and issues stay with the old MUM account.`;
      case 'unlink_local': return 'Unlink selected service accounts.';
      case 'disable_access': return 'Take away their access to the server. Their MUM account, links and history stay.';
      case 'enable_access': return 'Give back the access they had when they were disabled.';
      case 'delete_users': return deleteScope === 'servers'
        ? alsoDeleted.length > 0 ? 'Removed from their servers. People left with no server accounts lose their MUM accounts too.' : 'Removed from their servers. Their MUM accounts stay.'
        : 'MUM accounts are deleted and server accounts are removed from their servers.';
      default: return request.label;
    }
  };
  const accountLabel = (uuid: string) => {
    const service = Object.values(librarySelectionsByServer).flatMap(group => group.users).find(user => user.uuid === uuid)
      ?? linkRows?.find(row => row.uuid === uuid);
    const featured = featureCards?.flatMap(server => server.accounts).find(account => account.uuid === uuid);
    return accessAccounts?.find(account => account.uuid === uuid)?.name || service?.displayName || featured?.name || userNames[uuid] || uuid;
  };

  // An account as the review and results show it: read for them, or from a
  // tab that already loaded it.
  const reviewPerson = (uuid: string): ReviewPerson => {
    const known = reviewPeople[uuid] ?? accessAccounts?.find(item => item.uuid === uuid);
    if (known) return { uuid, name: known.name, avatarUrl: known.mum ? null : known.avatarUrl, mum: known.mum, serviceType: known.serviceType, serverId: known.serverId, serverName: known.serverName };
    const losing = losingAccess.find(person => person.uuid === uuid);
    return { uuid, name: losing?.name || accountLabel(uuid), avatarUrl: null, mum: Boolean(losing), serviceType: '', serverId: null, serverName: '' };
  };
  const reviewQuery = reviewSearch.trim().toLowerCase();

  // The dropdown and the desktop sidebar list the same actions; Server access,
  // which also deletes users, is kept apart at the end.
  const actions = [
    ...(canEdit ? [
      { value: 'modify_libraries', label: 'Library access', icon: faFolder, hint: 'Choose which libraries they can see' },
      { value: 'manage_expiration', label: 'Expiration', icon: faCalendar, hint: 'Set, extend or clear access dates' },
      { value: 'manage_features', label: 'Features', icon: faSliders, hint: 'Downloads, Live TV, Plex Home and 4K transcoding' },
      { value: 'manage_purge_protection', label: 'Purge protection', icon: faShieldHalved, hint: 'Keep them out of inactivity purges' },
    ] : []),
    ...(canLink ? [{ value: 'manage_local_link', label: 'Linked accounts', icon: faLink, hint: 'Which MUM account each server account belongs to' }] : []),
    ...(canEdit || canDelete ? [{ value: 'manage_server_access', label: 'Server access', icon: faBan, hint: canEdit && canDelete ? 'Disable, re-enable or delete users' : canEdit ? 'Disable or re-enable users' : 'Delete users' }] : []),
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
      {/* Tabs made of server cards need no box of their own. */}
      <div className={action === 'modify_libraries' || action === 'manage_features' ? undefined : 'rounded-lg border border-border bg-surface p-4'}>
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
          <SelectTrigger id="action" className="h-11 w-full">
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

  const detailsButton = <Button key="details" variant="link" className="mr-auto h-11 px-0 text-muted-foreground" aria-expanded={showDetails} onClick={() => setShowDetails(value => !value)}>{showDetails ? 'Hide technical details' : 'Technical details'}</Button>;
  const canContinue = recovery ? canFinishEditReview(recovery.receipts, recovery.missing, recovering) : false;
  const footer = recovery && confirmIgnore ? [
    <Button key="cancel-ignore" variant="outline" onClick={() => setConfirmIgnore(false)}>Cancel</Button>,
    <Button key="confirm-ignore" disabled={recovering} onClick={() => void ignoreChanges()}>Confirm ignore</Button>,
  ] : recovery ? [
    detailsButton,
    <Button key="refresh" variant="outline" disabled={recovering} onClick={() => void refreshRecovery()}>Refresh status</Button>,
    unconfirmed.length > 0 && <Button key="ignore" variant="outline" disabled={recovering}
      onClick={() => setConfirmIgnore(true)}>Ignore</Button>,
    <Button key="acknowledge" disabled={!canContinue} onClick={() => { saveEditIds(actor, []); setRecovery(null); }}>Continue</Button>,
  ] : results ? [
    detailsButton,
    savedEditIds(actor).length > 0 && <Button key="refresh" variant="outline" onClick={() => void refreshRecovery()}>Refresh status</Button>,
    <Button key="close" onClick={() => { dirtyRef.current = []; setDirty([]); onClose(); }}>Close</Button>,
  ] : review ? [
    closeWarning && <span key="message" role="status" className="mr-auto self-center text-sm font-medium text-destructive">Apply or go back and reset your changes before closing.</span>,
    <Button key="back" variant="outline" disabled={submitting} onClick={() => setReview(null)}>Back</Button>,
    review.some(request => request.intent.action === 'delete_users')
      ? <Button key="apply" variant="destructive" disabled={submitting || selectionChanged} onClick={() => void applyReviewed()}>{submitting ? 'Deleting…' : `Delete ${plural(review.reduce((sum, request) => sum + request.ids.length, 0), 'account')}`}</Button>
      : <Button key="apply" disabled={submitting || selectionChanged} onClick={() => void applyReviewed()}>{submitting ? 'Applying…' : review.length === 1 ? 'Apply change' : `Apply ${review.length} changes`}</Button>,
  ] : [
    dirty.length > 0 && <span key="message" role="status" className={`mr-auto self-center text-sm font-medium ${closeWarning ? 'text-destructive' : ''}`}>{closeWarning ? 'Review or reset your changes before closing.' : 'Careful — you have unsaved changes!'}</span>,
    dirty.length > 0 && <Button key="reset" variant="ghost" disabled={submitting} onClick={() => { dirtyRef.current = []; setDirty([]); setDraftEpoch(value => value + 1); }}>Reset all</Button>,
    <Button key="review" disabled={dirty.length === 0 || submitting || selectionChanged || recovering} onClick={prepareReview}>Review changes</Button>,
  ];

  // Technical details: each operation's reference and raw results, for
  // troubleshooting.
  const technicalDetails = (receipts: EditReceipt[]) => showDetails && receipts.length > 0 && (
    <div className="space-y-2 rounded-md border bg-surface p-3 text-xs text-muted-foreground">
      {receipts.map(receipt => <div key={receipt.id} className="break-all">
        <div className="font-medium text-foreground">{receipt.action.replace(/_/g, ' ')} · {receipt.state.replace(/_/g, ' ')} · Reference {receipt.id}</div>
        {receipt.results.map(row => <div key={row.uuid}>{reviewPerson(row.uuid).name}: {row.outcome}{row.reason ? ` (${row.reason})` : ''}</div>)}
      </div>)}
    </div>
  );
  const reviewServers = new Set((review ?? []).map(request => request.server?.id ?? 'all')).size;
  const reviewBody = review && <div className="h-full min-h-0 space-y-4 overflow-y-auto pr-2">
    {results
      ? <><h3 className="sr-only">Results</h3><ResultBanner results={results} /></>
      : <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h3 className="text-lg font-semibold">Review changes</h3>
          <span className="text-sm text-muted-foreground">{plural(review.length, 'change')}{reviewServers > 1 ? ` on ${reviewServers} servers` : ''}. Nothing changes until you press Apply.</span>
        </div>}
    {dirty.includes('modify_libraries') && unsupportedServersLine}
    {review.some(request => request.ids.length > 5) && (
      <SearchInput aria-label="Find an account" placeholder="Find an account" value={reviewSearch} onChange={setReviewSearch} />
    )}
    {reviewCardGroups(review).map(group => {
      const items: ReviewCardItem[] = group.flatMap(index => {
        const request = review[index];
        const people = request.ids.map(reviewPerson).filter(person => !reviewQuery || person.name.toLowerCase().includes(reviewQuery));
        if (reviewQuery && people.length === 0) return [];
        return [{ key: String(index), request, people, result: results?.[index],
          description: request.changes?.length && request.intent.action !== 'set_plex_home' ? '' : describeIntent(request),
          onCheckAgain: (receipt: EditReceipt) => void checkResultAgain(index, receipt) }];
      });
      return items.length > 0 && <EditReviewCard key={group.join('-')} items={items} checking={recovering} styleOf={reviewServerStyle} />;
    })}
    {results && technicalDetails(results.flatMap(item => item.receipt ? [item.receipt] : []))}
  </div>;
  const recoveryBody = recovery && <div className="h-full min-h-0 space-y-4 overflow-y-auto pr-2">
    <div className="space-y-1">
      <h3 className="text-lg font-semibold">{recovery.receipts.some(receipt => receipt.summary.unknown > 0 || receipt.state === 'running') ? "A change from last time isn't confirmed" : 'Changes from last time'}</h3>
      <p className="text-sm text-muted-foreground">Check whether it went through before you make new changes, so the same account isn't changed twice.</p>
    </div>
    {confirmIgnore && <p role="alert" className="text-sm font-medium text-status-warning">
      Ignore {plural(unconfirmed.reduce((total, item) => total + item.summary.unknown, 0), 'unconfirmed result')}?
      {' '}This releases the affected servers for sync. MUM keeps the review history and won’t repeat or undo the changes.
      The next sync may update local accounts to match the server.
    </p>}
    {recovery.errors.map(message => <p key={message} role="alert" className="break-all text-sm text-destructive">{message}</p>)}
    {(() => {
      const items = recovery.receipts.map((receipt): ReviewCardItem => {
        const people = receipt.results.map(row => reviewPerson(row.uuid));
        const first = people[0];
        const oneServer = first && first.serverId !== null && people.every(person => person.serverId === first.serverId);
        const request: ReviewedEdit = { label: editActionLabels[receipt.action] ?? receipt.action.replace(/_/g, ' '), ids: receipt.results.map(row => row.uuid), intent: { action: receipt.action }, server: oneServer ? { id: first.serverId!, name: first.serverName, serviceType: first.serviceType } : undefined };
        const status = receipt.state === 'running' || receipt.summary.unknown > 0 || receipt.summary.pending > 0 ? 'uncertain' : 'completed';
        return { key: receipt.id, request, people, description: '', result: { request, status, receipt },
          onCheckAgain: receipt.state === 'needs_review' && receipt.summary.unknown > 0 ? item => void checkProviderResult(item) : undefined };
      });
      return reviewCardGroups(items.map(item => item.request)).map(group => <EditReviewCard key={group.join('-')} items={group.map(index => items[index])} checking={recovering || confirmIgnore} styleOf={reviewServerStyle} />);
    })()}
    {technicalDetails(recovery.receipts)}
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
