import { joinTerms, type PlanPrice } from '../lib/plans';
import { ChoosePlan, InvitePayment, PayForPlan } from '../components/invites/InvitePlanSteps';
import { formatDisplayTimestamp } from '../lib/accountDisplay';
import { invitationServerLimits } from '../lib/invitationConstraints';
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactElement } from 'react';
import { useNavigate, useParams, useSearch } from '@tanstack/react-router';
import { cn } from '@/lib/utils';
import { buildDiscordAvatarUrl } from '@/lib/discord';

import { Button } from '../components/ui/button';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { Checkbox } from '../components/ui/checkbox';
import { Avatar, AvatarFallback, AvatarImage } from '../components/ui/avatar';
import { Collapsible, CollapsibleTrigger, CollapsibleContent } from '../components/ui/collapsible';
import { Skeleton } from '../components/ui/skeleton';
import { useAlerts } from '../contexts/AlertContext';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faArrowLeft,
  faArrowRight,
  faCalendar,
  faCheck,
  faCircleCheck,
  faCircleInfo,
  faCreditCard,
  faCircleXmark,
  faChevronDown,
  faDownload,
  faEnvelopeOpenText,
  faExternalLinkAlt,
  faFilm,
  faFolder,
  faHouseUser,
  faInfo,
  faKey,
  faLink,
  faRightToBracket,
  faRotateRight,
  faSave,
  faServer,
  faStar,
  faTriangleExclamation,
  faTv,
  faUser,
  faUserCheck,
  faUserClock,
  faUserPlus,
  faUsers,
} from '@fortawesome/free-solid-svg-icons';
import { faClock } from '@fortawesome/free-regular-svg-icons';
import { faDiscord } from '@fortawesome/free-brands-svg-icons';
import { Spinner } from '@/components/ui/spinner'
import { ServiceIcon } from '@/components/services/ServiceIcon'
import { serverColorStyle } from '@/lib/serverColor'

import { InvitationDraft, loadPublicInvitation, serviceSignInNotice, type RedemptionReceipt } from '../lib/invitationWizard';
import type { WizardStep, WizardServer, WizardState, CompletionResponse } from '../lib/invitationWizardTypes';
import {passwordLimitText} from '../lib/textLimits';

type AccountFormState = {
  username: string;
  email: string;
  password: string;
  confirm_password: string;
  use_same_username: boolean;
  use_same_email: boolean;
  use_same_password: boolean;
};

type ServerFormState = {
  username: string;
  email: string;
  password: string;
  password_confirm: string;
};

const defaultAccountFormState: AccountFormState = {
  username: '',
  email: '',
  password: '',
  confirm_password: '',
  use_same_username: true,
  use_same_email: true,
  use_same_password: true
};

const renderStepIcon = (step: WizardStep): ReactElement => {
  if (step.id === 'plex') {
    return <ServiceIcon serviceType="plex" className="h-3 w-3" />;
  }

  if (step.id.startsWith('server_access_')) {
    return <span style={serverColorStyle(step.server_type, step.server_color)}><ServiceIcon serviceType={step.server_type ?? ''} className="h-3 w-3" /></span>;
  }

  if (step.icon.includes('discord')) {
    return <FontAwesomeIcon icon={faDiscord} className="text-xs" />;
  }

  if (step.icon.includes('user-plus')) {
    return <FontAwesomeIcon icon={faUserPlus} className="text-xs" />;
  }

  if (step.icon.includes('right-to-bracket')) {
    return <FontAwesomeIcon icon={faRightToBracket} className="text-xs" />;
  }

  return <FontAwesomeIcon icon={faServer} className="text-xs" />;
};

const isServerAccessStepId = (stepId: string | null | undefined): boolean =>
  Boolean(stepId && (stepId === 'plex' || stepId.startsWith('server_access_')));

type ServerAccessDetailsProps = {
  server: WizardServer;
  invite: WizardState['invite'];
  grantLibraryIds: string[] | null;
};

const INVITE_LIBRARY_TOKEN_SEPARATOR = '::';

const isGrantLibrarySelectedForServer = (
  grantLibraryIds: string[] | null,
  serverId: number,
  libraryId: string
): boolean => {
  if (!grantLibraryIds || grantLibraryIds.length === 0) return false;

  const scopedToken = `${serverId}${INVITE_LIBRARY_TOKEN_SEPARATOR}${libraryId}`;
  return grantLibraryIds.includes(scopedToken);
};

const ServerAccessDetails = ({ server, invite, grantLibraryIds }: ServerAccessDetailsProps) => {
  const [isOpen, setIsOpen] = useState(false);

  // Get libraries that match grant_library_ids for this server
  const matchingLibraries = useMemo(() => {
    if (server.all_libraries) return null;
    if (!grantLibraryIds || grantLibraryIds.length === 0) return [];
    return server.libraries.filter((lib) =>
      isGrantLibrarySelectedForServer(grantLibraryIds, server.id, lib.id)
    );
  }, [server.id, server.libraries, server.all_libraries, grantLibraryIds]);

  const features = server.features ?? {
    allow_downloads: invite.allow_downloads,
    invite_to_plex_home: invite.invite_to_plex_home,
    allow_live_tv: invite.allow_live_tv,
    allow_4k_transcode: invite.allow_4k_transcode,
  };

  // Public expiry metadata uses this device's zone without reading private account settings.
  const formatExpiry = (expiresAt: string | null) => expiresAt ? formatDisplayTimestamp(expiresAt, { mode: 'device', time_format: '12', time_zone: null }) : 'Never';

  return (
    <Collapsible open={isOpen} onOpenChange={setIsOpen} className="mt-6">
      <div className="bg-muted/30 border border-border rounded-lg overflow-hidden">
        <CollapsibleTrigger className="flex items-center justify-between w-full p-4 cursor-pointer hover:bg-muted/50 transition-colors">
          <div className="flex items-center gap-3">
            <div className="w-6 h-6 rounded-full bg-blue-500/20 flex items-center justify-center shrink-0">
              <FontAwesomeIcon icon={faInfo} className="text-blue-500 text-xs" />
            </div>
            <span className="font-medium text-foreground">{server.name} Access Details</span>
          </div>
          <FontAwesomeIcon
            icon={faChevronDown}
            className={cn('text-muted-foreground transition-transform', isOpen && 'rotate-180')}
          />
        </CollapsibleTrigger>

        <CollapsibleContent>
          <div className="border-t border-border p-4 space-y-4">
            {/* Server Information */}
            <div className="bg-blue-500/10 border border-blue-500/20 rounded-lg p-4">
              <div className="flex items-start gap-3">
                <div className="w-6 h-6 rounded-full bg-blue-500/20 flex items-center justify-center shrink-0 mt-0.5">
                  <FontAwesomeIcon icon={faServer} className="text-blue-500 text-xs" />
                </div>
                <div>
                  <h4 className="font-medium text-blue-600 dark:text-blue-400 mb-2">Server Information</h4>
                  <div className="space-y-1 text-sm text-muted-foreground">
                    <div className="flex items-center gap-2">
                      <span className="font-medium">Name:</span>
                      <span>{server.name}</span>
                    </div>
                    <div className="flex items-center gap-2">
                      <span className="font-medium">Type:</span>
                      <span>{server.service_type}</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            {/* Library Access */}
            <div className="bg-primary/10 border border-primary/20 rounded-lg p-4">
              <div className="flex items-start gap-3">
                <div className="w-6 h-6 rounded-full bg-primary/20 flex items-center justify-center shrink-0 mt-0.5">
                  <FontAwesomeIcon icon={faFolder} className="text-primary text-xs" />
                </div>
                <div className="flex-1">
                  <h4 className="font-medium text-primary mb-2">Library Access</h4>
                  {matchingLibraries === null ? (
                    <p className="text-sm text-muted-foreground">
                      All available libraries on this server
                    </p>
                  ) : matchingLibraries.length > 0 ? (
                    <>
                      <p className="text-sm text-muted-foreground mb-2">
                        You will have access to <strong>{matchingLibraries.length}</strong> selected {matchingLibraries.length === 1 ? 'library' : 'libraries'}:
                      </p>
                      <div className="space-y-1">
                        {matchingLibraries.map(lib => (
                          <div key={lib.id} className="flex items-center gap-2 text-sm">
                            <div className="w-3 h-3 rounded-full bg-primary/20 flex items-center justify-center">
                              <FontAwesomeIcon icon={faCheck} className="text-primary text-xs" />
                            </div>
                            <span className="text-muted-foreground">{lib.name}</span>
                          </div>
                        ))}
                      </div>
                    </>
                  ) : (
                    <p className="text-sm text-muted-foreground">
                      Selected libraries (specific access will be configured)
                    </p>
                  )}
                </div>
              </div>
            </div>

            {/* Features & Permissions */}
            <div className="bg-green-500/10 border border-green-500/20 rounded-lg p-4">
              <div className="flex items-start gap-3">
                <div className="w-6 h-6 rounded-full bg-green-500/20 flex items-center justify-center shrink-0 mt-0.5">
                  <FontAwesomeIcon icon={faStar} className="text-green-500 text-xs" />
                </div>
                <div>
                  <h4 className="font-medium text-green-600 dark:text-green-400 mb-2">Features & Permissions</h4>
                  <div className="space-y-1 text-sm text-muted-foreground">
                    {server.service_type === 'PLEX' ? (
                      <>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faDownload} className="w-4 text-green-500" />
                          <span>Downloads/Sync: <strong>{features.allow_downloads ? 'Enabled' : 'Disabled'}</strong></span>
                        </div>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faHouseUser} className="w-4 text-green-500" />
                          <span>Plex Home Invite: <strong>{features.invite_to_plex_home ? 'Yes' : 'No'}</strong></span>
                        </div>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faTv} className="w-4 text-green-500" />
                          <span>Live TV Access: <strong>{features.allow_live_tv ? 'Enabled' : 'Disabled'}</strong></span>
                        </div>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faFilm} className="w-4 text-green-500" />
                          <span>4K Transcoding: <strong>{features.allow_4k_transcode ? 'Enabled' : 'Disabled'}</strong></span>
                        </div>
                      </>
                    ) : (server.service_type === 'JELLYFIN' || server.service_type === 'KAVITA' || server.service_type === 'AUDIOBOOKSHELF' || server.service_type === 'KOMGA' || server.service_type === 'ROMM') ? (
                      <>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faUser} className="w-4 text-green-500" />
                          <span>Account Type: <strong>New user account will be created</strong></span>
                        </div>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faKey} className="w-4 text-green-500" />
                          <span>Authentication: <strong>{server.service_type === 'ROMM' ? 'Username of English letters without capitals, numbers, underscores or hyphens; password of 12 to 72 English letters, numbers and standard symbols' : server.service_type === 'KAVITA' ? 'Username without @; password of 12 to 256 characters' : server.service_type === 'KOMGA' ? 'Email and password (12 to 72 characters)' : server.service_type === 'AUDIOBOOKSHELF' ? 'Username and password (12 to 72 characters)' : 'Username and password (required)'}</strong></span>
                        </div>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faDownload} className="w-4 text-green-500" />
                          <span>Downloads: <strong>{features.allow_downloads ? 'Enabled' : 'Disabled'}</strong></span>
                        </div>
                      </>
                    ) : server.service_type === 'EMBY' ? (
                      <>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faUser} className="w-4 text-green-500" />
                          <span>Account Type: <strong>New user account will be created</strong></span>
                        </div>
                        <div className="flex items-center gap-2">
                          <FontAwesomeIcon icon={faKey} className="w-4 text-green-500" />
                          <span>Authentication: <strong>Username and password</strong></span>
                        </div>
                      </>
                    ) : (
                      <div className="flex items-center gap-2">
                        <FontAwesomeIcon icon={faUser} className="w-4 text-green-500" />
                        <span>Account Type: <strong>New user account will be created</strong></span>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            </div>

            {/* Invite Information */}
            <div className="bg-purple-500/10 border border-purple-500/20 rounded-lg p-4">
              <div className="flex items-start gap-3">
                <div className="w-6 h-6 rounded-full bg-purple-500/20 flex items-center justify-center shrink-0 mt-0.5">
                  <FontAwesomeIcon icon={faCalendar} className="text-purple-500 text-xs" />
                </div>
                <div>
                  <h4 className="font-medium text-purple-600 dark:text-purple-400 mb-2">Invite Details</h4>
                  <div className="space-y-1 text-sm text-muted-foreground">
                    <div className="flex items-center gap-2">
                      <FontAwesomeIcon icon={faClock} className="w-4 text-muted-foreground" />
                      <span>Expires: <strong>{formatExpiry(invite.expires_at)}</strong></span>
                    </div>
                    <div className="flex items-center gap-2">
                      <FontAwesomeIcon icon={faUsers} className="w-4 text-muted-foreground" />
                      <span>Uses Left: <strong>{invite.max_uses !== null ? (invite.max_uses - invite.current_uses) : 'Unlimited'}</strong></span>
                    </div>
                    {invite.plan ? (
                      <div className="flex items-center gap-2">
                        <FontAwesomeIcon icon={faCreditCard} className="w-4 text-muted-foreground" />
                        <span>Plan: <strong>{invite.plan.values.name}, {joinTerms(invite.plan.values)}</strong></span>
                      </div>
                    ) : invite.membership_duration_days ? (
                      <div className="flex items-center gap-2">
                        <FontAwesomeIcon icon={faUserClock} className="w-4 text-muted-foreground" />
                        <span>Membership Duration: <strong>{invite.membership_duration_days} day{invite.membership_duration_days !== 1 ? 's' : ''} after acceptance</strong></span>
                      </div>
                    ) : (
                      <div className="flex items-center gap-2">
                        <FontAwesomeIcon icon={faUserCheck} className="w-4 text-muted-foreground" />
                        <span>Membership: <strong>Permanent</strong></span>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            </div>

            {/* Info Footer */}
            <div className="bg-muted/50 border border-border/50 rounded-lg p-3">
              <div className="flex items-start gap-2">
                <FontAwesomeIcon icon={faCircleInfo} className="text-muted-foreground text-xs mt-0.5" />
                <p className="text-xs text-muted-foreground">
                  This information shows what access you'll receive after completing the setup.
                </p>
              </div>
            </div>
          </div>
        </CollapsibleContent>
      </div>
    </Collapsible>
  );
};

// Why an invited server isn't taking new members, in the invitee's words.
const closedServerReason = (server: { reason?: string | null }) =>
  server.reason === 'full' ? 'Too many members, so it isn’t taking new ones'
    : server.reason === 'home_full' ? 'Plex Home is full, so it isn’t taking new members' : 'Unavailable right now';

export const InviteWizardPage = () => {
  // TanStack Router requires an options object; passing the route ID ensures the hook has context.
  const { token = '' } = useParams({ from: '/invite/$token' as const });
  const { success, error: showError } = useAlerts();

  const draft = useRef<InvitationDraft | null>(null);
  const loadRevision = useRef(0);
  const [state, setState] = useState<WizardState | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [accountForm, setAccountForm] = useState<AccountFormState>(defaultAccountFormState);
  const [accountErrors, setAccountErrors] = useState<Record<string, string[]>>({});
  const [serverForms, setServerForms] = useState<Record<number, ServerFormState>>({});
  const [savingAccount, setSavingAccount] = useState(false);
  const [savingServerId, setSavingServerId] = useState<number | null>(null);
  const [startingPlex, setStartingPlex] = useState(false);
  const plexAttempt = useRef(0);
  const [startingDiscord, setStartingDiscord] = useState(false);
  const [completing, setCompleting] = useState(false);
  const [pickingPlan, setPickingPlan] = useState(false);
  // Stripe sends them back here after paying.
  const returned = (useSearch({ strict: false }) as { payment?: string }).payment === 'done';
  const navigate = useNavigate();
  const [completion, setCompletion] = useState<CompletionResponse['data'] | null>(null);
  const [selectedStepId, setSelectedStepId] = useState<string | null>(null);
  const discordAvatarUrl = state?.discord.user
    ? buildDiscordAvatarUrl({
        userId: state.discord.user.id,
        avatarHash: state.discord.user.avatar,
      })
    : null;
  const disabledServers = state?.disabled_servers ?? [];
  const isPaused = Boolean(state?.invite?.is_paused);
  const hasDisabledServers = disabledServers.length > 0;

  const loadState = useCallback(async () => {
    const revision = ++loadRevision.current;
    draft.current = null;
    setCompletion(null);
    if (!token) return;
    setLoading(true);
    setError(null);
    try {
      const next = await loadPublicInvitation(token);
      if (revision !== loadRevision.current) return;
      draft.current = next;
      setState(next.view());
    } catch (err) {
      if (revision !== loadRevision.current) return;
      setError((err as Error).message || 'Failed to load invite');
      setState(null);
    } finally {
      if (revision === loadRevision.current) setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    void loadState();
    return () => { ++loadRevision.current; draft.current = null; };
  }, [loadState]);

  useEffect(() => {
    if (!state) return;
    const current = draft.current;
    const visible = () => {
      if (document.visibilityState === 'visible' && draft.current === current) current?.recordView();
    };
    visible();
    document.addEventListener('visibilitychange', visible);
    return () => document.removeEventListener('visibilitychange', visible);
  }, [state]);

  useEffect(() => {
    if (!state) return;
    const nextAccount: AccountFormState = {
      username: state.account.data?.username ?? '',
      email: state.account.data?.email ?? '',
      password: '',
      confirm_password: '',
      use_same_username: state.account.preferences.use_same_username,
      use_same_email: state.account.preferences.use_same_email,
      use_same_password: state.account.preferences.use_same_password
    };
    setAccountForm(nextAccount);

    const nextServerForms: Record<number, ServerFormState> = {};
    state.servers.forEach(server => {
      nextServerForms[server.id] = draft.current?.formFor(server.id) ?? {
        username: '', email: '', password: '', password_confirm: ''
      };
    });
    setServerForms(nextServerForms);
  }, [state]);

  const handleAccountSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!draft.current) return;
    if (accountForm.password !== accountForm.confirm_password) {
      setAccountErrors({ confirm_password: ['Passwords do not match'] });
      return;
    }
    setSavingAccount(true);
    setAccountErrors({});
    try {
      draft.current.saveAccount(accountForm);
      setState(draft.current.view());
      success('Details saved in this tab. Accounts are created when you finish.');
    } catch (err) {
      showError('Failed to save account: ' + (err as Error).message);
    } finally {
      setSavingAccount(false);
    }
  };

  // Plex sign-in opens in a separate window (typed details stay in this tab) and
  // is checked every 2 seconds until the invitee approves it in Plex.
  const handleStartPlex = async () => {
    if (!draft.current || startingPlex) return;
    if (state?.invite.is_paused) {
      showError('This invite is temporarily unavailable because all servers are disabled.');
      return;
    }
    const attempt = ++plexAttempt.current;
    // Opened during the click so the browser does not block it.
    const popup = window.open('', 'mum-plex-sign-in', 'width=600,height=750');
    setStartingPlex(true);
    try {
      const url = await draft.current.startPlex();
      if (popup && !popup.closed) {
        popup.opener = null;
        popup.location.href = url;
      } else {
        window.open(url, '_blank', 'noopener');
      }
      const deadline = Date.now() + 15 * 60 * 1000;
      while (Date.now() < deadline && attempt === plexAttempt.current && draft.current) {
        await new Promise((resolve) => setTimeout(resolve, 2000));
        if (attempt !== plexAttempt.current || !draft.current) return;
        let status: 'pending' | 'confirmed';
        try {
          status = await draft.current.pollPlex();
        } catch (err) {
          // Polling too fast is answered with 429; wait and check again.
          if ((err as { status?: number }).status === 429) continue;
          throw err;
        }
        setState(draft.current.view());
        if (status === 'confirmed') {
          if (popup && !popup.closed) popup.close();
          success('Plex account connected');
          return;
        }
        if (popup && popup.closed) {
          showError('Plex sign-in was closed before it finished. Try again.');
          return;
        }
      }
    } catch (err) {
      if (popup && !popup.closed) popup.close();
      showError('Plex login failed: ' + (err as Error).message);
    } finally {
      if (attempt === plexAttempt.current) setStartingPlex(false);
    }
  };
  useEffect(() => () => { ++plexAttempt.current; }, []);
  const handleResolvePlex = async (_action: 'link_existing' | 'use_different') => showError('Plex invitation authentication is not available yet.');
  // The browser leaves for Discord and returns to this page; nothing typed is lost because this step comes first.
  const handleStartDiscord = async () => {
    if (!draft.current || startingDiscord) return;
    setStartingDiscord(true);
    try { window.location.assign(await draft.current.startDiscord()); }
    catch (err) { showError((err as Error).message || 'Discord sign-in could not start'); setStartingDiscord(false); }
  };

  const updateServerForm = (serverId: number, field: keyof ServerFormState, value: string) => {
    setServerForms((prev) => ({
      ...prev,
      [serverId]: {
        ...prev[serverId],
        [field]: value
      }
    }));
  };

  const handleSaveServer = async (serverId: number) => {
    const form = serverForms[serverId];
    if (!draft.current || !form) return;
    setSavingServerId(serverId);
    try {
      draft.current.saveServer(serverId, form);
      setState(draft.current.view());
      success('Server details saved in this tab.');
    } catch (err) {
      showError('Failed to save server: ' + (err as Error).message);
    } finally {
      setSavingServerId(null);
    }
  };

  const handleAgreeToSkip = () => {
    const current = draft.current;
    if (!current) return;
    try {
      current.agreeToSkip();
      setState(current.view());
    } catch (err) {
      showError((err as Error).message);
    }
  };

  // Which plan they join decides the servers and the steps after it; null goes back to picking one.
  const handlePickPlan = async (id: number | null) => {
    const current = draft.current;
    if (!current || pickingPlan) return;
    if (id !== null && id === state?.invite.plan?.id) { setSelectedStepId(null); return; }
    setPickingPlan(true);
    try {
      await current.pickPlan(id);
      setSelectedStepId(null);
      if (draft.current === current) setState(current.view());
    } catch (err) {
      showError((err as Error).message);
    } finally {
      setPickingPlan(false);
    }
  };

  const startOver = () => {
    void navigate({ to: '/invite/$token', params: { token }, search: {}, replace: true });
    void loadState();
  };

  const finish = (current: InvitationDraft, receipt: RedemptionReceipt) => {
    if (receipt.status === 'failed') throw new Error(`Provisioning requires administrator review. Reference: ${receipt.id}. Completed upstream accounts may already have access.`);
    if (receipt.status === 'cancelled') throw new Error(`This provisioning job was cancelled by an administrator. Reference: ${receipt.id}. Contact the administrator before starting again.`);
    if (receipt.status !== 'completed') throw new Error(`Provisioning is in progress. Check again using this tab. Reference: ${receipt.id}.`);
    const finalState = current.view();
    setState(finalState);
    setCompletion({ username: finalState.account.data?.username ?? '', servers: finalState.servers, state: finalState });
    draft.current = null;
    setAccountForm(defaultAccountFormState);
    setServerForms({});
  };

  // every: how often they pay, for a plan that is paid for before anything is set up.
  const handleComplete = async (every?: PlanPrice['every']) => {
    const current = draft.current;
    if (!current) return;
    const revision = loadRevision.current;
    let leaving = false;
    setCompleting(true);
    try {
      const receipt = await current.redeem(every);
      if (revision !== loadRevision.current) return;
      if (receipt.status === 'awaiting_payment') {
        const page = await current.openPayment();
        leaving = true;
        window.location.assign(page);
        return;
      }
      finish(current, receipt);
    } catch (err) {
      if (revision !== loadRevision.current) return;
      if ((err as { code?: string }).code === 'SERVERS_CHANGED') {
        // A server filled up or went down since the invitee chose; nothing was
        // reserved. Show the current list and ask again.
        try {
          await current.refreshServers();
          if (revision === loadRevision.current) setState(current.view());
          showError('Which servers on this invite are taking new members has changed. Review them above, then continue.');
        } catch (refreshErr) {
          showError((refreshErr as Error).message);
        }
        return;
      }
      if ((err as { code?: string }).code === 'PLAN_FULL' && (state?.plans.length ?? 0) > 1) await handlePickPlan(null);
      // Their place is kept once the sign-up was sent, so the page follows that.
      if (current.paying) setState(current.view());
      showError('Invite not ready: ' + (err as Error).message);
    } finally {
      if (revision === loadRevision.current && !leaving) setCompleting(false);
    }
  };

  // The browser's Back button at Stripe can bring this page back as it was left.
  useEffect(() => {
    const shown = (event: PageTransitionEvent) => {
      if (!event.persisted || !draft.current?.paying) return;
      setCompleting(false);
      setState(draft.current.view());
    };
    window.addEventListener('pageshow', shown);
    return () => window.removeEventListener('pageshow', shown);
  }, []);

  const activeStepId = useMemo(() => {
    if (!state?.steps?.length) return null;

    // The plan comes first: it decides the servers.
    if (state.plans.length > 1 && !state.invite.plan) return 'plan';

    // Discord sign-in leaves the page, and typed credentials are kept only in
    // memory, so a required Discord step comes before account details.
    const discordStepVisible = state.discord.oauth_enabled && !state.discord.authenticated;
    if (discordStepVisible) return 'discord';

    const accountStepVisible = state.account.allowed && !state.account.completed;
    if (accountStepVisible) return 'user_account';

    const plexStepVisible = state.plex.has_plex_servers
      && !state.plex.authenticated
      && (state.discord.authenticated || !state.discord.oauth_enabled)
      && (!state.account.allowed || state.account.completed);
    if (plexStepVisible) return 'plex';

    if (state.next_step_id) return state.next_step_id;

    const firstIncomplete = state.steps.find((step) => !step.completed);
    return firstIncomplete?.id ?? null;
  }, [state]);

  const currentStepId = selectedStepId ?? activeStepId;

  const activeServerId = useMemo(() => {
    if (!currentStepId?.startsWith('server_access_')) return null;
    const idPart = currentStepId.replace('server_access_', '');
    const parsedId = Number.parseInt(idPart, 10);
    return Number.isNaN(parsedId) ? null : parsedId;
  }, [currentStepId]);

  const accountStep = useMemo(
    () => state?.steps.find((step) => step.id === 'user_account') ?? null,
    [state]
  );
  const discordStep = useMemo(
    () => state?.steps.find((step) => step.id === 'discord') ?? null,
    [state]
  );
  const serverAccessSteps = useMemo(
    () =>
      state?.steps.filter(
        (step) => step.id === 'plex' || step.id.startsWith('server_access_')
      ) ?? [],
    [state]
  );
  const plexServer = useMemo(
    () => state?.servers.find((server) => server.service_type === 'PLEX') ?? null,
    [state]
  );
  const plexServerName = plexServer?.name ?? 'Plex';
  const serverAccessCompletedCount = useMemo(
    () => serverAccessSteps.filter((step) => step.completed).length,
    [serverAccessSteps]
  );
  const serverAccessTargetStepId = useMemo(() => {
    if (isServerAccessStepId(currentStepId)) return currentStepId;
    if (isServerAccessStepId(activeStepId)) return activeStepId;
    return serverAccessSteps.find((step) => step.completed)?.id ?? null;
  }, [currentStepId, activeStepId, serverAccessSteps]);
  const groupedProgressSteps = useMemo(() => {
    const steps: Array<{
      id: string;
      name: string;
      required: boolean;
      completed: boolean;
      isActive: boolean;
      canSelect: boolean;
      targetStepId: string | null;
      meta?: string;
      icon: ReactElement;
    }> = [];

    const planSteps = (id: 'plan' | 'pay') => state?.steps.filter((step) => step.id === id).map((step) => ({
      id: step.id, name: step.name, required: step.required, completed: step.completed, isActive: currentStepId === step.id,
      canSelect: step.completed || step.id === activeStepId, targetStepId: step.id, icon: <FontAwesomeIcon icon={faCreditCard} className="text-xs" />,
    })) ?? [];
    steps.push(...planSteps('plan'));

    if (accountStep) {
      steps.push({
        id: 'user_account',
        name: accountStep.name,
        required: accountStep.required,
        completed: accountStep.completed,
        isActive: currentStepId === accountStep.id,
        canSelect: accountStep.completed || accountStep.id === activeStepId,
        targetStepId: accountStep.id,
        icon: <FontAwesomeIcon icon={faUserPlus} className="text-xs" />,
      });
    }

    if (discordStep) {
      steps.push({
        id: 'discord',
        name: 'Discord',
        required: discordStep.required,
        completed: discordStep.completed,
        isActive: currentStepId === discordStep.id,
        canSelect: discordStep.completed || discordStep.id === activeStepId,
        targetStepId: discordStep.id,
        icon: <FontAwesomeIcon icon={faDiscord} className="text-xs" />,
      });
    }

    if (serverAccessSteps.length > 0) {
      steps.push({
        id: 'server_access',
        name: `Server Access (${serverAccessCompletedCount}/${serverAccessSteps.length})`,
        required: serverAccessSteps.some((step) => step.required),
        completed: serverAccessSteps.every((step) => step.completed),
        isActive: isServerAccessStepId(currentStepId),
        canSelect: Boolean(serverAccessTargetStepId),
        targetStepId: serverAccessTargetStepId,
        icon: <FontAwesomeIcon icon={faServer} className="text-xs" />,
      });
    }

    steps.push(...planSteps('pay'));
    return steps;
  }, [
    state,
    accountStep,
    discordStep,
    currentStepId,
    activeStepId,
    serverAccessSteps,
    serverAccessTargetStepId,
    serverAccessCompletedCount,
  ]);

  const navigableStepIds = useMemo(() => {
    if (!state?.steps) return [];
    return state.steps
      .filter((step) => step.completed || step.id === activeStepId)
      .map((step) => step.id);
  }, [state, activeStepId]);

  const navigableIndex = useMemo(() => {
    if (!currentStepId) return -1;
    return navigableStepIds.indexOf(currentStepId);
  }, [currentStepId, navigableStepIds]);

  const previousStepId = navigableIndex > 0 ? navigableStepIds[navigableIndex - 1] : null;
  const nextStepId = navigableIndex >= 0 && navigableIndex < navigableStepIds.length - 1
    ? navigableStepIds[navigableIndex + 1]
    : null;

  const selectStep = useCallback((stepId: string | null) => {
    if (!stepId) return;
    if (stepId === activeStepId) {
      setSelectedStepId(null);
      return;
    }
    setSelectedStepId(stepId);
  }, [activeStepId]);

  useEffect(() => {
    if (!selectedStepId || !state?.steps) return;
    const selectedStep = state.steps.find((step) => step.id === selectedStepId);
    if (!selectedStep?.completed) {
      setSelectedStepId(null);
    }
  }, [selectedStepId, state]);

  const completedCount = useMemo(() => {
    if (!state?.steps) return 0;
    return state.steps.filter((step) => step.completed).length;
  }, [state]);

  const allStepsComplete = useMemo(() => {
    if (!state?.steps) return false;
    return state.steps.every((step) => step.completed || !step.required);
  }, [state]);

  if (loading) {
    return (
      <div className="min-h-screen bg-background flex items-center justify-center p-4">
        <div className="w-full max-w-4xl">
          <div className="bg-surface border rounded-xl shadow-lg overflow-hidden">
            <div className="bg-linear-to-r from-primary/10 to-secondary/10 p-6 text-center border-b border">
              <div className="flex flex-col items-center gap-3">
                <Skeleton className="h-16 w-16 rounded-full" />
                <Skeleton className="h-6 w-48" />
                <Skeleton className="h-4 w-64" />
              </div>
            </div>

            <div className="p-6 sm:p-8 space-y-8">
              <div className="space-y-3">
                <div className="flex items-center justify-between">
                  <Skeleton className="h-4 w-32" />
                  <Skeleton className="h-4 w-28" />
                </div>
                <div className="flex items-center gap-2">
                  {Array.from({ length: 4 }).map((_, idx) => (
                    <div key={idx} className="flex items-center flex-1">
                      <div className="flex items-center gap-2 p-3 rounded-lg border bg-muted/50 flex-1">
                        <Skeleton className="w-6 h-6 rounded-full" />
                        <div className="flex-1 space-y-2">
                          <Skeleton className="h-3 w-24" />
                          <Skeleton className="h-2 w-16" />
                        </div>
                      </div>
                      {idx < 3 ? <div className="w-3 h-0.5 mx-1 bg-muted" /> : null}
                    </div>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <Skeleton className="h-36 w-full rounded-lg" />
                <Skeleton className="h-36 w-full rounded-lg" />
                <Skeleton className="h-16 w-full rounded-lg" />
                <Skeleton className="h-16 w-full rounded-lg" />
              </div>

              <div className="space-y-3">
                <Skeleton className="h-12 w-full rounded-lg" />
                <Skeleton className="h-12 w-full rounded-lg" />
              </div>
            </div>
          </div>
        </div>
      </div>
    );
  }

  if (error || !state) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background px-4">
        <div className="bg-surface border border-destructive/30 rounded-xl shadow-lg overflow-hidden max-w-md w-full">
          <div className="bg-red-50 dark:bg-red-400/10 border-b border-red-200 dark:border-red-500/20 p-6 text-center">
            <div className="w-16 h-16 rounded-full bg-red-100/20 flex items-center justify-center mx-auto mb-4">
              <FontAwesomeIcon icon={faCircleXmark} className="text-red-600 dark:text-red-400 text-2xl" />
            </div>
            <h1 className="text-2xl font-bold text-red-600 dark:text-red-400 mb-2">Invite Problem</h1>
            <p className="text-muted-foreground text-sm">There was an issue with your invite</p>
          </div>
          <div className="p-6 text-center">
            <p className="text-foreground mb-6">{error ?? 'Unable to load this invite link.'}</p>
            <Button onClick={() => loadState()} variant="outline">
              <FontAwesomeIcon icon={faRotateRight} className="mr-2" />
              Try Again
            </Button>
          </div>
        </div>
      </div>
    );
  }

  if (completion) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background p-4">
        <div className="w-full max-w-2xl">
          <div className="bg-linear-to-br from-success/10 to-primary/10 border border-green-200 dark:border-green-500/20 rounded-xl p-8 shadow-lg">
            <div className="text-center mb-8">
              <div className="w-20 h-20 rounded-full bg-green-100/20 flex items-center justify-center mx-auto mb-6">
              <FontAwesomeIcon icon={faCircleCheck} className="text-green-600 dark:text-green-400 text-3xl" />
              </div>
              <h2 className="text-3xl font-bold text-green-600 dark:text-green-400 mb-3">{completion.username ? `Welcome, ${completion.username}!` : 'Setup complete!'}</h2>
              <p className="text-muted-foreground text-lg">Your invitation has been completed successfully</p>
              {completion.state.invite.plan ? <p className="text-muted-foreground mt-2">You’re on the {completion.state.invite.plan.values.name} plan.</p> : null}
              {completion.state.meta.service_sign_in && serviceSignInNotice(completion.servers.filter(server => ['PLEX', 'JELLYFIN', 'EMBY', 'AUDIOBOOKSHELF', 'KAVITA', 'KOMGA', 'ROMM', 'TOFA'].includes(server.service_type))) ? (
                <p className="text-muted-foreground mt-2">{serviceSignInNotice(completion.servers.filter(server => ['PLEX', 'JELLYFIN', 'EMBY', 'AUDIOBOOKSHELF', 'KAVITA', 'KOMGA', 'ROMM', 'TOFA'].includes(server.service_type)))}</p>
              ) : (
                <p className="text-muted-foreground mt-2">Your media access is separate from signing in to MUM. Contact your administrator if you need access to MUM.</p>
              )}
            </div>

            {state.plex.authenticated || state.discord.authenticated ? (
              <div className="space-y-3 mb-8">
                {state.plex.authenticated && state.plex.user && (
                  <div className="bg-[#e5a00d]/10 border border-[#e5a00d]/20 rounded-lg p-4">
                    <div className="flex items-start gap-3">
                      <div className="w-6 h-6 rounded-full bg-[#e5a00d]/20 flex items-center justify-center shrink-0 mt-0.5">
                        <FontAwesomeIcon icon={faRightToBracket} className="text-[#e5a00d] text-xs" />
                      </div>
                      <div>
                        <h4 className="font-medium text-[#e5a00d] mb-1">Plex Account Connected</h4>
                        <p className="text-sm text-foreground/80">
                          Authenticated as <strong>{state.plex.user.username}</strong>
                        </p>
                      </div>
                    </div>
                  </div>
                )}
                {state.discord.authenticated && state.discord.user && (
                  <div className="bg-[#5865F2]/10 border border-[#5865F2]/20 rounded-lg p-4">
                    <div className="flex items-start gap-3">
                      <Avatar className="size-6 mt-0.5">
                        {discordAvatarUrl ? (
                          <AvatarImage
                            src={discordAvatarUrl}
                            alt={`${state.discord.user.username ?? 'Discord'} avatar`}
                          />
                        ) : (
                          <AvatarFallback className="bg-[#5865F2]/20">
                            <FontAwesomeIcon icon={faDiscord} className="text-[#5865F2] text-xs" />
                          </AvatarFallback>
                        )}
                      </Avatar>
                      <div>
                        <h4 className="font-medium text-[#5865F2] mb-1">Discord Account Connected</h4>
                        <p className="text-sm text-foreground/80">
                          Linked as <strong>{state.discord.user.username}</strong>
                        </p>
                      </div>
                    </div>
                  </div>
                )}
              </div>
            ) : null}

            <div className="bg-muted/50 border rounded-lg p-6 mb-8">
              <div className="flex items-center justify-center gap-3 mb-4">
                <div className="w-8 h-8 rounded-full bg-green-100/20 flex items-center justify-center">
                  <FontAwesomeIcon icon={faServer} className="text-green-600 dark:text-green-400 text-sm" />
                </div>
                <h3 className="font-medium text-foreground text-lg">Media Server Access</h3>
              </div>
              <div className="space-y-2">
                {completion.servers.map((server) => (
                  <div key={server.name} className="flex items-center justify-between gap-2 text-sm bg-surface rounded-lg p-3">
                    <div className="flex items-center gap-2">
                      <div className="w-4 h-4 rounded-full bg-green-100/20 flex items-center justify-center">
                        <FontAwesomeIcon icon={faCheck} className="text-green-600 dark:text-green-400 text-xs" />
                      </div>
                      <span className="font-medium">{server.name}</span>
                      <span className="text-xs text-muted-foreground">({server.service_type})</span>
                    </div>
                    {server.access_url && (
                      <Button asChild variant="ghost" size="sm">
                        <a href={server.access_url} target="_blank" rel="noreferrer" className="gap-1">
                          Open
                          <FontAwesomeIcon icon={faExternalLinkAlt} className="text-xs" />
                        </a>
                      </Button>
                    )}
                  </div>
                ))}
              </div>
            </div>

            <div className="text-center text-sm text-muted-foreground">
              <p>You can now access all the servers listed above with your credentials</p>
            </div>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-background flex items-center justify-center p-4">
      <div className="w-full max-w-4xl">
        <div className="bg-surface border rounded-xl shadow-lg overflow-hidden">
          {/* Header */}
          <div className="bg-linear-to-r from-primary/10 to-secondary/10 p-6 text-center border-b border">
            <div className="w-16 h-16 rounded-full bg-primary/20 flex items-center justify-center mx-auto mb-4">
              <FontAwesomeIcon icon={faEnvelopeOpenText} className="text-primary text-2xl" />
            </div>
            <h1 className="text-2xl font-bold text-foreground mb-2">You're Invited!</h1>
            <p className="text-muted-foreground text-sm">
              Join <strong className="text-primary">{state.meta.server_label}</strong> and start streaming
            </p>
          </div>

          {/* Content */}
          <div className="p-6 sm:p-8">
            {draft.current?.paying && state.invite.plan ? (
              <InvitePayment draft={draft.current} plan={state.invite.plan} returned={returned} onStartOver={startOver}
                onCompleted={(receipt) => { if (draft.current) finish(draft.current, receipt); }} />
            ) : draft.current?.recovering ? (
              <div className="space-y-4 text-center">
                <h2 className="text-xl font-semibold">Check your invitation</h2>
                <p className="text-muted-foreground">This browser has a saved invitation attempt. Check its result without submitting it again. If the attempt cannot be found, contact your administrator.</p>
                <Button onClick={() => void handleComplete()} disabled={completing}>{completing ? 'Checking...' : 'Check result'}</Button>
              </div>
            ) : isPaused ? (
              <div className="space-y-4">
                <div className="rounded-xl border border-amber-300/60 bg-amber-100/70 dark:bg-amber-500/10 p-6 text-center">
                  <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-amber-200/50 dark:bg-amber-500/10">
                    <FontAwesomeIcon icon={faTriangleExclamation} className="text-amber-600 text-xl" />
                  </div>
                  <h2 className="text-xl font-semibold text-amber-700 mb-2">Invite Temporarily Unavailable</h2>
                  <p className="text-sm text-foreground/80">
                    No server on this invite is taking new members right now. Check again later, or ask the person
                    who invited you.
                  </p>
                  <Button onClick={() => loadState()} variant="outline" className="mt-4">
                    <FontAwesomeIcon icon={faRotateRight} className="mr-2" />
                    Refresh Status
                  </Button>
                  {state.plans.length > 1 ? <Button onClick={() => void handlePickPlan(null)} disabled={pickingPlan} className="mt-4 ml-2">Choose another plan</Button> : null}
                </div>

                {hasDisabledServers ? (
                  <div className="rounded-xl border p-4">
                    <h3 className="font-semibold text-sm text-muted-foreground uppercase tracking-wide mb-3">
                      Servers
                    </h3>
                    <div className="space-y-2">
                      {disabledServers.map((server) => (
                        <div key={server.id} className="flex items-center justify-between rounded-lg border bg-muted/40 px-3 py-2 text-sm">
                          <div>
                            <div className="font-medium">{server.name}</div>
                            <div className="text-xs text-muted-foreground uppercase">{server.service_type}</div>
                          </div>
                          <span className="text-xs text-amber-600">
                            {closedServerReason(server)}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                ) : null}
              </div>
            ) : (
              <>
                {hasDisabledServers ? (
                  <div className="mb-6 rounded-xl border border-amber-300/60 bg-amber-100/70 dark:bg-amber-500/10 p-4">
                    <div className="flex items-start gap-3">
                      <div className="mt-0.5 flex h-8 w-8 items-center justify-center rounded-full bg-amber-200/50 dark:bg-amber-500/10">
                        <FontAwesomeIcon icon={faTriangleExclamation} className="text-amber-600 text-sm" />
                      </div>
                      <div className="flex-1">
                        <h3 className="text-sm font-semibold text-amber-700">
                          {disabledServers.length === 1 ? 'A server on this invite isn’t taking new members' : 'Some servers on this invite aren’t taking new members'}
                        </h3>
                        <p className="text-xs text-foreground/70 mb-3">
                          {state.meta.skip_agreed
                            ? 'You’re continuing without these servers.'
                            : `You can continue with the other ${state.servers.length === 1 ? 'server' : 'servers'} on this invite, without the ${disabledServers.length === 1 ? 'one' : 'ones'} below.`}
                        </p>
                        <div className="space-y-1">
                          {disabledServers.map((server) => (
                            <div key={server.id} className="flex items-center justify-between text-xs text-muted-foreground">
                              <span>{server.name} ({server.service_type})</span>
                              <span className="text-amber-600">
                                {closedServerReason(server)}
                              </span>
                            </div>
                          ))}
                        </div>
                        {state.meta.needs_skip_choice && (
                          <Button onClick={handleAgreeToSkip} className="mt-4">
                            Continue with the other {state.servers.length === 1 ? 'server' : 'servers'}
                            <FontAwesomeIcon icon={faArrowRight} className="ml-2" />
                          </Button>
                        )}
                        {state.meta.needs_skip_choice && state.plans.length > 1 ? <Button variant="outline" onClick={() => void handlePickPlan(null)} disabled={pickingPlan} className="mt-4 ml-2">Choose another plan</Button> : null}
                      </div>
                    </div>
                  </div>
                ) : null}

                {state.meta.needs_skip_choice ? null : (<>
                {state.invite.plan && currentStepId !== 'plan' && currentStepId !== 'pay' ? (
                  <div className="mb-6 flex items-center gap-3 rounded-xl border bg-muted/40 p-4">
                    <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary/20"><FontAwesomeIcon icon={faCreditCard} className="size-4 text-primary" /></span>
                    <div className="min-w-0">
                      <p className="font-medium wrap-break-word">You’re joining the {state.invite.plan.values.name} plan</p>
                      <p className="text-sm text-muted-foreground">{joinTerms(state.invite.plan.values)}{state.invite.plan.pay_first ? '. You pay at the end, before your access is set up.' : ''}</p>
                    </div>
                  </div>
                ) : null}
                {/* Progress Steps */}
                {state.steps.length > 0 && (
                  <div className="mb-8">
                  <div className="flex items-center justify-between mb-4">
                    <h2 className="font-medium text-foreground">Setup Progress</h2>
                    <span className="text-sm text-muted-foreground">
                      {completedCount} of {state.steps.length} completed
                    </span>
                  </div>
                  <div className="flex flex-col gap-3">
                    <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                    {groupedProgressSteps.map((step, index) => {
                      return (
                        <div key={step.id} className="flex items-center w-full sm:flex-1">
                          <button
                            type="button"
                            onClick={() => {
                              if (step.canSelect && step.targetStepId) {
                                selectStep(step.targetStepId);
                              }
                            }}
                          disabled={!step.canSelect}
                          className={cn(
                            'flex items-center gap-2 p-3 rounded-lg transition-colors flex-1',
                            'disabled:cursor-not-allowed disabled:opacity-60',
                            step.completed
                              ? 'bg-primary/10 border border-primary/20'
                              : step.isActive
                              ? 'bg-amber-50 dark:bg-amber-400/10 border border-amber-200 dark:border-amber-500/20'
                              : 'bg-muted/50 border'
                          )}
                        >
                          <div
                            className={cn(
                              'w-6 h-6 rounded-full flex items-center justify-center shrink-0',
                              step.completed
                                ? 'bg-primary text-primary-content'
                                : step.isActive
                                ? 'bg-amber-100 text-amber-600 dark:text-amber-400-content'
                                : 'bg-muted text-muted-foreground'
                            )}
                          >
                            {step.completed ? (
                              <FontAwesomeIcon icon={faCheck} className="text-xs" />
                            ) : (
                              step.icon
                            )}
                          </div>
                            <div className="flex-1 min-w-0">
                              <div className="flex items-center gap-2 min-w-0">
                                <span
                                  className={cn(
                                    'text-xs font-medium truncate',
                                    step.completed
                                      ? 'text-primary'
                                      : step.isActive
                                      ? 'text-amber-600 dark:text-amber-400'
                                      : 'text-muted-foreground'
                                  )}
                                >
                                  {step.name}
                                </span>
                                {!step.required && (
                                  <span className="inline-flex items-center rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
                                    Optional
                                  </span>
                                )}
                              </div>
                              {step.meta ? (
                                <p className="text-[10px] text-muted-foreground mt-0.5">{step.meta}</p>
                              ) : null}
                            </div>
                        </button>
                        {index < groupedProgressSteps.length - 1 && (
                          <div
                            className={cn(
                              'hidden sm:block w-3 h-0.5 mx-1',
                              step.completed ? 'bg-primary' : 'bg-muted'
                            )}
                          />
                        )}
                      </div>
                    );
                  })}
                    </div>
                    {serverAccessSteps.length > 0 ? (
                      <div className="rounded-lg border bg-muted/30 p-3">
                        <div className="flex items-center justify-between gap-2 mb-2">
                          <span className="text-xs font-medium text-muted-foreground uppercase tracking-wide">
                            Server Access Steps
                          </span>
                          <span className="text-xs text-muted-foreground">
                            {serverAccessCompletedCount}/{serverAccessSteps.length} completed
                          </span>
                        </div>
                        <div className="max-h-48 overflow-y-auto pr-1">
                          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                            {serverAccessSteps.map((step) => {
                              const canSelectStep = step.completed || step.id === activeStepId;
                              const isActiveServerStep = step.id === currentStepId;
                              return (
                                <button
                                  key={step.id}
                                  type="button"
                                  onClick={() => {
                                    if (canSelectStep) selectStep(step.id);
                                  }}
                                  disabled={!canSelectStep}
                                  className={cn(
                                    'flex items-center justify-between rounded-md border px-3 py-2 text-left transition-colors',
                                    'disabled:cursor-not-allowed disabled:opacity-60',
                                    step.completed
                                      ? 'bg-primary/10 border-primary/20'
                                      : isActiveServerStep
                                      ? 'bg-amber-50 dark:bg-amber-400/10 border-amber-200 dark:border-amber-500/20'
                                      : 'bg-background/60 border-border'
                                  )}
                                >
                                  <div className="flex items-center gap-2 min-w-0">
                                    <div
                                      className={cn(
                                        'w-5 h-5 rounded-full flex items-center justify-center shrink-0',
                                        step.completed
                                          ? 'bg-primary text-primary-content'
                                          : isActiveServerStep
                                          ? 'bg-amber-100 text-amber-600 dark:text-amber-400-content'
                                          : 'bg-muted text-muted-foreground'
                                      )}
                                    >
                                      {step.completed ? (
                                        <FontAwesomeIcon icon={faCheck} className="text-[10px]" />
                                      ) : (
                                        renderStepIcon(step)
                                      )}
                                    </div>
                                    <span className="text-xs font-medium truncate">
                                      {step.server_name ?? step.name}
                                    </span>
                                  </div>
                                  <span
                                    className={cn(
                                      'text-[10px] font-medium ml-2 shrink-0',
                                      step.completed
                                        ? 'text-primary'
                                        : isActiveServerStep
                                        ? 'text-amber-600 dark:text-amber-400'
                                        : 'text-muted-foreground'
                                    )}
                                  >
                                    {step.completed ? 'Done' : isActiveServerStep ? 'Current' : 'Pending'}
                                  </span>
                                </button>
                              );
                            })}
                          </div>
                        </div>
                      </div>
                    ) : null}
                </div>
              </div>
            )}

            {/* Step Content */}
            <div className="step-content space-y-6">
              {currentStepId === 'plan' ? <ChoosePlan plans={state.plans} picked={state.invite.plan?.id ?? null} busy={pickingPlan} onPick={(id) => void handlePickPlan(id)} /> : null}
              {currentStepId === 'pay' && state.invite.plan ? <PayForPlan plan={state.invite.plan} busy={completing} onPay={(every) => void handleComplete(every)} /> : null}

              {/* User Account Step */}
              {state.account.allowed && currentStepId === 'user_account' && (
                <div className="bg-muted/50 border rounded-lg p-6">
                  <div className="flex items-center gap-3 mb-6">
                    <div className="w-10 h-10 rounded-full bg-primary/20 flex items-center justify-center shrink-0">
                      <FontAwesomeIcon icon={faUserPlus} className="text-primary text-lg" />
                    </div>
                    <div>
                      <h2 className="text-xl font-semibold text-foreground mb-1">{accountStep?.name}</h2>
                      <p className="text-sm text-muted-foreground">
                        {state.servers.some(server => server.service_type !== 'PLEX' && server.service_type !== 'TOFA') ? 'Choose credentials for your media server accounts. These are not a MUM password.' : 'Enter the email address where Tofa should send its invitation.'}
                      </p>
                    </div>
                  </div>

                  <form onSubmit={handleAccountSubmit} className="space-y-4">
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                      {state.servers.some(server => server.service_type !== 'PLEX' && server.service_type !== 'TOFA') && <div className="space-y-2">
                        <Label htmlFor="username">Username</Label>
                        <Input
                          id="username"
                          value={accountForm.username}
                          onChange={(e) => setAccountForm((prev) => ({ ...prev, username: e.target.value }))}
                          required
                          className={accountErrors.username ? 'border-red-500' : ''}
                        />
                        {accountErrors.username && (
                          <p className="text-xs text-red-600 dark:text-red-400">{accountErrors.username.join(', ')}</p>
                        )}
                      </div>}

                      <div className="space-y-2">
                        <Label htmlFor="email">Email</Label>
                        <Input
                          id="email"
                          type="email"
                          value={accountForm.email}
                          onChange={(e) => setAccountForm((prev) => ({ ...prev, email: e.target.value }))}
                          required={state.servers.some(server => server.service_type === 'TOFA')}
                          className={accountErrors.email ? 'border-red-500' : ''}
                        />
                        {accountErrors.email && (
                          <p className="text-xs text-red-600 dark:text-red-400">{accountErrors.email.join(', ')}</p>
                        )}
                      </div>

                      {state.servers.some(server => server.service_type !== 'PLEX' && server.service_type !== 'TOFA') && <>
                      <div className="space-y-2">
                        <Label htmlFor="password">Password</Label>
                        <Input
                          id="password"
                          type="password"
                          value={accountForm.password}
                          onChange={(e) => setAccountForm((prev) => ({ ...prev, password: e.target.value }))}
                          required
                          className={accountErrors.password ? 'border-red-500' : ''}
                        />
                        {accountErrors.password && (
                          <p className="text-xs text-red-600 dark:text-red-400">{accountErrors.password.join(', ')}</p>
                        )}
                      </div>

                      <div className="space-y-2">
                        <Label htmlFor="confirm_password">Confirm Password</Label>
                        <Input
                          id="confirm_password"
                          type="password"
                          value={accountForm.confirm_password}
                          onChange={(e) => setAccountForm((prev) => ({ ...prev, confirm_password: e.target.value }))}
                          required
                          className={accountErrors.confirm_password ? 'border-red-500' : ''}
                        />
                        {accountErrors.confirm_password && (
                          <p className="text-xs text-red-600 dark:text-red-400">{accountErrors.confirm_password.join(', ')}</p>
                        )}
                      </div>
                      </>}
                    </div>

                    {/* Shared credentials only apply to servers where an account is created
                        for the invitee; Plex access comes from their own Plex sign-in. */}
                    {state.servers.some((server) => server.service_type !== 'PLEX' && server.service_type !== 'TOFA') && (
                    <div className="bg-blue-50 dark:bg-blue-400/10 border border-blue-200 dark:border-blue-500/20 rounded-lg p-4 mt-6">
                      <div className="flex items-start gap-3 mb-4">
                        <div className="w-6 h-6 rounded-full bg-blue-100/20 flex items-center justify-center shrink-0 mt-0.5">
                          <FontAwesomeIcon icon={faLink} className="text-blue-600 dark:text-blue-400 text-xs" />
                        </div>
                        <div>
                          <h4 className="font-medium text-blue-600 dark:text-blue-400 mb-1">Cross-Server Convenience</h4>
                          <p className="text-sm text-foreground/80">
                            Use the same credentials across all media servers for easier access
                          </p>
                        </div>
                      </div>

                      <div className="space-y-3">
                        <label className="flex items-center gap-3 cursor-pointer">
                          <Checkbox
                            checked={accountForm.use_same_username}
                            onCheckedChange={(checked) =>
                              setAccountForm((prev) => ({ ...prev, use_same_username: checked === true }))
                            }
                          />
                          <div>
                            <span className="text-sm font-medium">Use same username across servers</span>
                            <p className="text-xs text-muted-foreground">
                              This username will be used for all media servers (if available)
                            </p>
                          </div>
                        </label>

                        <label className="flex items-center gap-3 cursor-pointer">
                          <Checkbox
                            checked={accountForm.use_same_email}
                            onCheckedChange={(checked) =>
                              setAccountForm((prev) => ({ ...prev, use_same_email: checked === true }))
                            }
                          />
                          <div>
                            <span className="text-sm font-medium">Use same email across servers</span>
                            <p className="text-xs text-muted-foreground">
                              This email will be used for applicable media servers
                            </p>
                          </div>
                        </label>

                        <label className="flex items-center gap-3 cursor-pointer">
                          <Checkbox
                            checked={accountForm.use_same_password}
                            onCheckedChange={(checked) =>
                              setAccountForm((prev) => ({ ...prev, use_same_password: checked === true }))
                            }
                          />
                          <div>
                            <span className="text-sm font-medium">Use same password across servers</span>
                            <p className="text-xs text-muted-foreground">
                              This password will be used for your media servers{state.servers.some(server => server.service_type === 'AUDIOBOOKSHELF' || server.service_type === 'KOMGA' || server.service_type === 'ROMM') ? '. Audiobookshelf and Komga need 12 to 72 characters (accented letters and emoji take up extra space); RomM needs 12 to 72 English letters, numbers and standard symbols. You can set a separate server password.' : state.servers.some(server => server.service_type === 'KAVITA') ? '. Kavita needs 12 to 256 characters (accented letters and emoji take up extra space); you can set a separate server password.' : ''}
                            </p>
                          </div>
                        </label>
                      </div>
                    </div>
                    )}

                    <div className="pt-4">
                      <Button type="submit" className="w-full h-12" disabled={savingAccount}>
                        {savingAccount ? (
                          <>
                            <Spinner className="mr-2 size-3" />
                            Saving...
                          </>
                        ) : (
                          <>
                            <FontAwesomeIcon icon={faSave} className="mr-2" />
                            Save Details & Continue
                          </>
                        )}
                      </Button>
                    </div>
                  </form>
                </div>
              )}

              {state.discord.authenticated && state.discord.user && (
                <div className="mb-8 rounded-lg border border-[#5865F2]/20 bg-[#5865F2]/10 p-4">
                  <div className="flex items-start gap-3">
                    <Avatar className="mt-0.5">
                      {discordAvatarUrl ? (
                        <AvatarImage
                          src={discordAvatarUrl}
                          alt={`${state.discord.user.username ?? 'Discord'} avatar`}
                        />
                      ) : (
                        <AvatarFallback className="bg-[#5865F2]/20">
                          <FontAwesomeIcon icon={faDiscord} className="text-[#5865F2] text-sm" />
                        </AvatarFallback>
                      )}
                    </Avatar>
                    <div>
                      <h3 className="font-medium text-[#5865F2] mb-1">Discord Account Linked</h3>
                      <p className="text-sm text-foreground/80">
                        Linked as <strong>{state.discord.user.username}</strong>
                      </p>
                      {state.discord.user.email && (
                        <p className="text-xs text-muted-foreground">Email: {state.discord.user.email}</p>
                      )}
                      {state.discord.user.id && (
                        <p className="text-xs text-muted-foreground">Discord ID: {state.discord.user.id}</p>
                      )}
                    </div>
                  </div>
                </div>
              )}

              {/* Discord Step */}
              {state.discord.oauth_enabled && currentStepId === 'discord' && !state.discord.authenticated && (
                <div className="bg-muted/50 border rounded-lg p-6">
                  <div className="flex items-center gap-3 mb-6">
                    <div className="w-10 h-10 rounded-full bg-[#5865F2]/20 flex items-center justify-center shrink-0">
                      <FontAwesomeIcon icon={faDiscord} className="text-[#5865F2] text-lg" />
                    </div>
                    <div>
                      <h2 className="text-xl font-semibold text-foreground mb-1">Discord Authentication</h2>
                      <div className='flex items-center gap-2 min-w-0'>
                        <p className="text-sm text-muted-foreground">
                          {state.discord.requires_auth ? 'Required to continue with your invite' : 'Connect your Discord account'}
                        </p>
                        {!state.discord.requires_auth && (
                          <span className="inline-flex items-center px-2 py-1 rounded-full text-xs bg-muted/50 text-muted-foreground mt-1">
                            Optional
                          </span>
                        )}
                      </div>
                    </div>
                  </div>

                  {state.discord.guild_error && (
                    <div className="bg-destructive/10 border border-destructive/20 rounded-lg p-4 mb-6">
                      <div className="flex items-start gap-3">
                        <div className="w-6 h-6 rounded-full bg-destructive/20 flex items-center justify-center shrink-0 mt-0.5">
                          <FontAwesomeIcon icon={faTriangleExclamation} className="text-destructive text-xs" />
                        </div>
                        <div>
                          <h4 className="font-medium text-destructive mb-1">Discord Server Membership Required</h4>
                          <p className="text-sm text-foreground/80">{state.discord.guild_error}</p>
                        </div>
                      </div>
                    </div>
                  )}

                  {state.discord.requires_guild && (
                    <div className="bg-[#5865F2]/10 border border-[#5865F2]/20 rounded-lg p-4 mb-6">
                      <div className="flex items-start gap-3">
                        <div className="w-6 h-6 rounded-full bg-[#5865F2]/20 flex items-center justify-center shrink-0 mt-0.5">
                          <FontAwesomeIcon icon={faInfo} className="text-[#5865F2] text-xs" />
                        </div>
                        <div>
                          <h4 className="font-medium text-[#5865F2] mb-1">Discord Server Required</h4>
                          <p className="text-sm text-foreground/80 mb-3">
                            You must be a member of our Discord server to accept this invite.
                          </p>
                          {state.discord.invite_url && (
                            <Button
                              asChild
                              size="sm"
                              className="bg-[#5865F2] text-white hover:bg-[#4752C4]"
                            >
                              <a href={state.discord.invite_url} target="_blank" rel="noopener noreferrer" className="gap-2">
                                <FontAwesomeIcon icon={faDiscord} />
                                Join Discord Server First
                                <FontAwesomeIcon icon={faExternalLinkAlt} className="text-xs" />
                              </a>
                            </Button>
                          )}
                        </div>
                      </div>
                    </div>
                  )}

          <Button
            onClick={handleStartDiscord}
            disabled={startingDiscord}
            className="w-full h-12 bg-[#5865F2] hover:bg-[#4752C4] text-white"
          >
            {startingDiscord ? (
              <>
                <Spinner className="mr-2 size-3" />
                Preparing...
              </>
                    ) : (
                      <>
                        <FontAwesomeIcon icon={faDiscord} className="mr-2" />
                        Continue with Discord
                      </>
                    )}
                  </Button>
                </div>
              )}

              {/* Plex Step */}
              {state.plex.has_plex_servers && currentStepId === 'plex' && (
                <div className="bg-muted/50 border rounded-lg p-6">
                  {state.plex.authenticated ? (
                    <div className="flex items-center gap-3 mb-6">
                      <div className="w-10 h-10 rounded-full bg-[#e5a00d]/20 flex items-center justify-center shrink-0">
                        <svg className="w-5 h-5 text-[#e5a00d]" viewBox="0 0 192 192" xmlns="http://www.w3.org/2000/svg" fill="currentColor">
                          <path d="M22 25.5h48L116 94l-46 68.5H22L68.5 94Zm109.8 56L108 46l14-20.5h48zm-.3 23.5c10.979 17.625 25.52 38.875 38.5 49.5-11.149 13.635-34.323 32.278-62.5-14z" />
                        </svg>
                      </div>
                      <div>
                        <h2 className="text-xl font-semibold text-foreground mb-1">{plexServerName} Connected</h2>
                        <p className="text-sm text-muted-foreground">
                          {state.plex.user?.username ? (
                            <>
                              Authenticated as <strong>{state.plex.user.username}</strong>
                            </>
                          ) : (
                            'Your Plex account is linked.'
                          )}
                        </p>
                      </div>
                    </div>
                  ) : (
                    <>
                      <div className="flex items-center gap-3 mb-6">
                        <div className="w-10 h-10 rounded-full bg-[#e5a00d]/20 flex items-center justify-center shrink-0">
                          <svg className="w-5 h-5 text-[#e5a00d]" viewBox="0 0 192 192" xmlns="http://www.w3.org/2000/svg" fill="currentColor">
                            <path d="M22 25.5h48L116 94l-46 68.5H22L68.5 94Zm109.8 56L108 46l14-20.5h48zm-.3 23.5c10.979 17.625 25.52 38.875 38.5 49.5-11.149 13.635-34.323 32.278-62.5-14z" />
                          </svg>
                        </div>
                        <div>
                          <h2 className="text-xl font-semibold text-foreground mb-1">{plexServerName} Authentication</h2>
                          <p className="text-sm text-muted-foreground">
                            Sign in with {plexServerName} to get access to shared libraries
                          </p>
                        </div>
                      </div>

                      {state.plex.conflict && (
                        <div className="bg-amber-50 dark:bg-amber-400/10 border border-amber-200 dark:border-amber-500/20 rounded-lg p-4 mb-6">
                          {state.plex.conflict.type === 'can_link' ? (
                            <div className="space-y-3">
                              <div className="flex items-start gap-3">
                                <FontAwesomeIcon icon={faTriangleExclamation} className="text-amber-600 dark:text-amber-400 mt-0.5" />
                                <div>
                                  <p className="text-sm">
                                    We found an existing local account for <strong>{state.plex.conflict.plex_username}</strong>.
                                    You can link it or use a different Plex account.
                                  </p>
                                </div>
                              </div>
                              <div className="flex gap-2">
                                <Button
                                  variant="default"
                                  size="sm"
                                  onClick={() => handleResolvePlex('link_existing')}
                                >
                                  Link Existing
                                </Button>
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  onClick={() => handleResolvePlex('use_different')}
                                >
                                  Use Different Account
                                </Button>
                              </div>
                            </div>
                          ) : (
                            <p className="text-sm">
                              {state.plex.conflict.message ?? 'Plex account conflict detected. Please try a different account.'}
                            </p>
                          )}
                        </div>
                      )}

                      <Button
                        onClick={handleStartPlex}
                        disabled={startingPlex}
                        className="w-full h-12 bg-[#e5a00d] hover:bg-[#cc8f0a] text-white"
                      >
                        {startingPlex ? (
                          <>
                            <Spinner className="mr-2 size-3" />
                            Preparing...
                          </>
                        ) : (
                          <>
                            <svg className="w-4 h-4 mr-2" viewBox="0 0 192 192" xmlns="http://www.w3.org/2000/svg" fill="currentColor">
                              <path d="M22 25.5h48L116 94l-46 68.5H22L68.5 94Zm109.8 56L108 46l14-20.5h48zm-.3 23.5c10.979 17.625 25.52 38.875 38.5 49.5-11.149 13.635-34.323 32.278-62.5-14z" />
                            </svg>
                            Continue with {plexServerName}
                          </>
                        )}
                      </Button>
                      <p className="mt-2 text-center text-xs text-muted-foreground">
                        Once your invite is complete, the {plexServerName} invitation is accepted for you automatically.
                      </p>
                    </>
                  )}

                  {/* Plex Server Access Details */}
                  {plexServer ? (
                    <ServerAccessDetails
                      server={plexServer}
                      invite={state.invite}
                      grantLibraryIds={state.invite.grant_library_ids}
                    />
                  ) : null}
                </div>
              )}

              {/* Tofa: it emails its own invitation to the account's email, where
                  the invitee signs in to Tofa or creates a Tofa account. */}
              {(() => {
                const tofa = state.servers.find((s) => s.id === activeServerId && s.service_type === 'TOFA');
                if (!tofa) return null;
                const email = state.account.data?.email;
                return (
                  <div key={tofa.id} className="bg-muted/50 border rounded-lg p-6">
                    <div className="flex items-center gap-3 mb-4">
                      <div className="w-10 h-10 rounded-full bg-primary/20 flex items-center justify-center shrink-0">
                        <ServiceIcon serviceType="tofa" className="h-5 w-5" />
                      </div>
                      <div>
                        <h2 className="text-xl font-semibold text-foreground mb-1">{tofa.name}</h2>
                        <p className="text-sm text-muted-foreground">Tofa sends its own invitation by email.</p>
                      </div>
                    </div>
                    <p className="text-sm text-muted-foreground mb-4">
                      When you finish, {tofa.name}&apos;s invitation goes to {email ? <strong className="text-foreground">{email}</strong> : 'the email in your account'}. Open it to sign in to Tofa, or create a Tofa account, and accept.
                    </p>
                    <Button variant="outline" size="sm" onClick={() => selectStep('user_account')}>
                      <FontAwesomeIcon icon={faUserPlus} />
                      Change email
                    </Button>
                  </div>
                );
              })()}

              {/* Server Credentials */}
              {(() => {
                // Find the selected server credentials step (not Plex, which signs
                // in with Plex, or Tofa, which invites by email)
                const activeServer = state.servers.find(
                  (s) => s.id === activeServerId && s.service_type !== 'PLEX' && s.service_type !== 'TOFA'
                );
                const usesEmailIdentity = activeServer?.service_type === 'KOMGA';

                if (!activeServer) return null;
                const limits = invitationServerLimits(activeServer.service_type);

                return (
                <div key={activeServer.id} className="bg-muted/50 border rounded-lg p-6">
                  <div className="flex items-center gap-3 mb-6">
                    <div className="w-10 h-10 rounded-full bg-primary/20 flex items-center justify-center shrink-0">
                      <FontAwesomeIcon icon={faServer} className="text-primary text-lg" />
                    </div>
                    <div>
                      <h2 className="text-xl font-semibold text-foreground mb-1">
                        {activeServer.name}
                      </h2>
                      <p className="text-sm text-muted-foreground">
                        Setting up access to {activeServer.name || activeServer.service_type}{limits.asciiOnly ? '. Use a username of 3 to 255 English letters without capitals, numbers, underscores or hyphens and a password of 12 to 72 English letters, numbers, spaces and standard symbols (no accents or emoji).' : limits.usernameWithoutAt ? '. Username-only account; your local email is not sent to Kavita.' : ''}
                      </p>
                    </div>
                  </div>

                  {activeServer.username_conflict && (
                    <div className="bg-amber-50 dark:bg-amber-400/10 border border-amber-200 dark:border-amber-500/20 rounded-lg p-3 mb-4">
                      <div className="flex items-start gap-2">
                        <FontAwesomeIcon icon={faTriangleExclamation} className="text-amber-600 dark:text-amber-400 text-sm mt-0.5" />
                        <div className="text-sm">
                          <p className="font-medium text-amber-600 dark:text-amber-400 mb-1">
                            {usesEmailIdentity ? 'Email Not Available' : 'Username Not Available'}
                          </p>
                          <p className="text-foreground/80">
                            {usesEmailIdentity
                              ? `The email is already taken on ${activeServer.name}. Please choose a different email.`
                              : `The username is already taken on ${activeServer.name}. Please choose a different username.`}
                          </p>
                        </div>
                      </div>
                    </div>
                  )}

                  <div className="space-y-4">
                    <div className="space-y-2">
                      <Label htmlFor={`server-${activeServer.id}-${usesEmailIdentity ? 'identity-email' : 'username'}`}>
                        {usesEmailIdentity ? 'Email' : limits.usernameWithoutAt ? 'Username (without @)' : 'Username'}
                      </Label>
                      <Input
                        id={`server-${activeServer.id}-${usesEmailIdentity ? 'identity-email' : 'username'}`}
                        type={usesEmailIdentity ? 'email' : 'text'}
                        value={usesEmailIdentity ? (serverForms[activeServer.id]?.email ?? '') : (serverForms[activeServer.id]?.username ?? '')}
                        onChange={(e) => updateServerForm(activeServer.id, usesEmailIdentity ? 'email' : 'username', e.target.value)}
                        required
                      />
                    </div>

                    <div className="space-y-2">
                      <Label htmlFor={`server-${activeServer.id}-password`}>Password ({passwordLimitText(limits.passwordMaxBytes)})</Label>
                      <Input
                        id={`server-${activeServer.id}-password`}
                        type="password"
                        value={serverForms[activeServer.id]?.password ?? ''}
                        onChange={(e) => updateServerForm(activeServer.id, 'password', e.target.value)}
                        required
                      />
                    </div>

                    <div className="space-y-2">
                      <Label htmlFor={`server-${activeServer.id}-password-confirm`}>Confirm Password</Label>
                      <Input
                        id={`server-${activeServer.id}-password-confirm`}
                        type="password"
                        value={serverForms[activeServer.id]?.password_confirm ?? ''}
                        onChange={(e) => updateServerForm(activeServer.id, 'password_confirm', e.target.value)}
                        required
                      />
                    </div>

                    <Button
                      onClick={() => handleSaveServer(activeServer.id)}
                      disabled={savingServerId === activeServer.id}
                      className="w-full h-12"
                    >
                      {savingServerId === activeServer.id ? (
                        <>
                          <Spinner className="mr-2 size-3" />
                          Saving...
                        </>
                      ) : (
                        <>
                          <FontAwesomeIcon icon={faUserPlus} className="mr-2" />
                          {activeServer.completed ? 'Update Account Details' : `Create Account on ${activeServer.name}`}
                        </>
                      )}
                    </Button>
                  </div>

                  {/* Server Access Details */}
                  <ServerAccessDetails
                    server={activeServer}
                    invite={state.invite}
                    grantLibraryIds={state.invite.grant_library_ids}
                  />
                </div>
                );
              })()}

              {state.steps.length > 0 && (
                <div className="flex items-center justify-between gap-3 pt-2">
                  {previousStepId ? (
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => selectStep(previousStepId)}
                    >
                      <FontAwesomeIcon icon={faArrowLeft} className="mr-2" />
                      Previous
                    </Button>
                  ) : (
                    <span />
                  )}
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => selectStep(nextStepId)}
                    disabled={!nextStepId}
                  >
                    Next
                    <FontAwesomeIcon icon={faArrowRight} className="ml-2" />
                  </Button>
                </div>
              )}

              {/* Complete Button */}
              {allStepsComplete && (
                <div className="bg-linear-to-br from-success/10 to-primary/10 border border-green-200 dark:border-green-500/20 rounded-lg p-8">
                  <div className="text-center mb-8">
                    <div className="w-20 h-20 rounded-full bg-green-100/20 flex items-center justify-center mx-auto mb-6">
                      <FontAwesomeIcon icon={faCircleCheck} className="text-green-600 dark:text-green-400 text-3xl" />
                    </div>
                    <h2 className="text-2xl font-bold text-green-600 dark:text-green-400 mb-3">Ready to Complete Setup!</h2>
                    <p className="text-muted-foreground text-lg">
                      All steps completed - ready to create your accounts and grant access
                    </p>
                  </div>

                  <Button
                    onClick={() => void handleComplete()}
                    disabled={completing}
                    className="w-full h-14 text-lg"
                  >
                    {completing ? (
                      <>
                        <Spinner className="mr-2 size-4" />
                        Finalizing...
                      </>
                    ) : (
                      <>
                        <FontAwesomeIcon icon={faCheck} className="mr-2" />
                        Create All Accounts & Complete Setup
                      </>
                    )}
                  </Button>
                  <p className="text-xs text-muted-foreground text-center mt-4">
                    This will set up your media server access and a MUM profile without a password.
                  </p>
                </div>
              )}
            </div>
                </>)}
          </>
        )}
          </div>
        </div>
      </div>
    </div>
  );
};

export default InviteWizardPage;
