import { IncludedLibraries } from '../components/invites/IncludedLibraries';
import { joinTerms, type PlanPrice } from '../lib/plans';
import { AccessNotice, ConnectDiscord, ConnectPlex, GetAccess, InviteDone, InviteStepList, TofaEmail, type InviteStep } from '../components/invites/InviteSteps';
import { finishesWithPlex, groupsServers, inviteTitle, isServerStep, stepName, stepStatus } from '../lib/inviteSteps';
import { onSignInReturn, openSignInWindow, plexWindowAddress } from '../lib/signInWindow';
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
import { Alert, AlertDescription, AlertTitle } from '../components/ui/alert';
import { Skeleton } from '../components/ui/skeleton';
import { useAlerts } from '../contexts/AlertContext';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faArrowLeft,
  faArrowRight,
  faCalendar,
  faCheck,
  faCircleInfo,
  faCreditCard,
  faCircleXmark,
  faChevronDown,
  faDownload,
  faFilm,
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

const joinedKey = (token: string) => `mum.invitation.discord-joined.${token}`;
const readJoined = (token: string) => {
  try { return window.sessionStorage.getItem(joinedKey(token)) === '1'; } catch { return false; }
};
const saveJoined = (token: string, joined: boolean) => {
  try { window.sessionStorage.setItem(joinedKey(token), joined ? '1' : ''); } catch { /* Storage is optional. */ }
};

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

  if (step.icon === 'credit-card') {
    return <FontAwesomeIcon icon={faCreditCard} className="text-xs" />;
  }

  if (step.icon.includes('user-plus')) {
    return <FontAwesomeIcon icon={faUserPlus} className="text-xs" />;
  }

  if (step.icon.includes('right-to-bracket')) {
    return <FontAwesomeIcon icon={faRightToBracket} className="text-xs" />;
  }

  return <FontAwesomeIcon icon={faServer} className="text-xs" />;
};

type ServerAccessDetailsProps = {
  server: WizardServer;
  invite: WizardState['invite'];
};

const ServerAccessDetails = ({ server, invite }: ServerAccessDetailsProps) => {
  const [isOpen, setIsOpen] = useState(false);

  const features = server.features ?? {
    allow_downloads: invite.allow_downloads,
    invite_to_plex_home: invite.invite_to_plex_home,
    allow_live_tv: invite.allow_live_tv,
    allow_4k_transcode: invite.allow_4k_transcode,
  };

  // Public expiry metadata uses this device's zone without reading private account settings.
  const formatExpiry = (expiresAt: string | null) => expiresAt ? formatDisplayTimestamp(expiresAt, { mode: 'device', time_format: '12', time_zone: null, country: null }) : 'Never';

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
  const [connectingPlex, setConnectingPlex] = useState(false);
  const plexAttempt = useRef(0);
  const [connectingDiscord, setConnectingDiscord] = useState(false);
  const discordAttempt = useRef(0);
  // They opened the link to the Discord server. A phone can reload this page
  // while they are away, so the tab remembers it.
  const [joinedDiscord, setJoinedDiscord] = useState(() => readJoined(token));
  const [finishProblem, setFinishProblem] = useState<string | null>(null);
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

  // Plex opens in a window of its own (typed details stay in this tab), and MUM
  // asks every 2 seconds whether it is approved. Starting again replaces it.
  const connectPlex = async () => {
    const current = draft.current;
    if (!current) return;
    const attempt = ++plexAttempt.current;
    const live = () => attempt === plexAttempt.current && draft.current === current;
    const popup = openSignInWindow('plex');
    setConnectingPlex(true);
    try {
      popup.go(plexWindowAddress(await current.startPlex()));
      if (!live()) return;
      setFinishProblem(null);
      setState(current.view());
      const deadline = Date.now() + 15 * 60 * 1000;
      while (Date.now() < deadline && live()) {
        await new Promise((resolve) => setTimeout(resolve, 2000));
        if (!live()) return;
        let status: 'pending' | 'confirmed';
        try {
          status = await current.pollPlex();
        } catch (err) {
          // Polling too fast is answered with 429; wait and check again.
          if ((err as { status?: number }).status === 429) continue;
          throw err;
        }
        if (!live()) return;
        if (status === 'confirmed') {
          popup.close();
          const next = current.view();
          setState(next);
          setConnectingPlex(false);
          setSelectedStepId(null);
          if (finishesWithPlex(next)) await handleComplete();
          else success('Plex is connected');
          return;
        }
        if (popup.abandoned()) {
          showError('The Plex window was closed before it finished. Try again.');
          return;
        }
      }
    } catch (err) {
      popup.close();
      if (live()) showError('Connecting Plex failed: ' + (err as Error).message);
    } finally {
      if (attempt === plexAttempt.current) setConnectingPlex(false);
    }
  };
  useEffect(() => () => { ++plexAttempt.current; ++discordAttempt.current; }, []);

  const rememberJoined = (joined: boolean) => {
    setJoinedDiscord(joined);
    saveJoined(token, joined);
  };

  // Discord opens in a window of its own too. Where the browser doesn't allow
  // one, this page goes there and comes back.
  const connectDiscord = async () => {
    const current = draft.current;
    if (!current) return;
    const attempt = ++discordAttempt.current;
    const live = () => attempt === discordAttempt.current && draft.current === current;
    const popup = openSignInWindow('discord');
    let checkNow: () => void = () => undefined;
    const stopListening = onSignInReturn('discord', () => checkNow());
    setConnectingDiscord(true);
    let leaving = false;
    try {
      const address = await current.startDiscord(popup.opened);
      if (!live()) { popup.close(); return; }
      if (!popup.opened) {
        leaving = true;
        window.location.assign(address);
        return;
      }
      popup.go(address);
      const deadline = Date.now() + 10 * 60 * 1000;
      while (Date.now() < deadline && live()) {
        await new Promise<void>((resolve) => { checkNow = resolve; setTimeout(resolve, 8000); });
        if (!live()) return;
        let status: 'pending' | 'verified' | 'failed';
        try {
          status = await current.checkDiscord();
        } catch (err) {
          if ((err as { status?: number }).status === 429) continue;
          throw err;
        }
        if (!live()) return;
        if (status !== 'pending') {
          popup.close();
          const next = current.view();
          setState(next);
          if (status === 'verified') setSelectedStepId(null);
          else if (next.discord.invite_url && next.discord.requires_guild) rememberJoined(false);
          return;
        }
        // Discord's own sign-in page makes its window look closed while it is
        // open, so the button comes back but MUM keeps looking.
        if (popup.abandoned()) setConnectingDiscord(false);
      }
    } catch (err) {
      popup.close();
      if (live()) showError((err as Error).message || 'Discord sign-in could not start');
    } finally {
      stopListening();
      if (attempt === discordAttempt.current && !leaving) setConnectingDiscord(false);
    }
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

  const saveTofaEmail = (email: string) => {
    const current = draft.current;
    if (!current) return;
    current.saveTofaEmail(email);
    setState(current.view());
    setSelectedStepId(null);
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
    if (receipt.status === 'failed') throw new Error(`Your access couldn’t be set up completely. Give the person who invited you this reference: ${receipt.id}. Parts of it may work already.`);
    if (receipt.status === 'cancelled') throw new Error(`This was cancelled by an administrator. Give the person who invited you this reference: ${receipt.id}.`);
    if (receipt.status !== 'completed') throw new Error(`Your access is still being set up. Keep this page open and try again in a moment. Reference: ${receipt.id}.`);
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
    setFinishProblem(null);
    try {
      let receipt = await current.redeem(every);
      for (let checks = 0; receipt.status === 'running' && !current.paying && checks < 20; checks++) {
        await new Promise((resolve) => setTimeout(resolve, 3000));
        if (revision !== loadRevision.current) return;
        receipt = await current.redeem();
      }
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
      setFinishProblem((err as Error).message);
      showError((err as Error).message);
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

    // Discord sign-in can leave the page, and typed credentials are kept only in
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

  const accountStep = state?.steps.find((step) => step.id === 'user_account') ?? null;
  const tofaServer = state?.servers.find((server) => server.id === activeServerId && server.service_type === 'TOFA') ?? null;
  const serverSteps = state?.steps.filter((step) => isServerStep(step.id)) ?? [];
  const plexServer = useMemo(
    () => state?.servers.find((server) => server.service_type === 'PLEX') ?? null,
    [state]
  );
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

  const isFormStep = currentStepId === 'user_account' || currentStepId?.startsWith('server_access_') === true;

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

  const allStepsComplete = useMemo(() => {
    if (!state?.steps) return false;
    return state.steps.every((step) => step.completed || !step.required);
  }, [state]);

  const select = (step: WizardStep) => (step.completed || step.id === activeStepId ? () => selectStep(step.id) : undefined);
  // In a long invite, several servers are one step here and listed below it.
  const grouped = state ? groupsServers(state.steps) : false;
  const steps: InviteStep[] = !state ? [] : state.steps.flatMap((step): InviteStep[] => {
    if (!grouped || !isServerStep(step.id)) {
      return [{ id: step.id, name: stepName(step), status: stepStatus(step, step.id === activeStepId), completed: step.completed, isActive: step.id === currentStepId, isNext: step.id === activeStepId, onSelect: select(step), icon: renderStepIcon(step) }];
    }
    if (step.id !== serverSteps[0].id) return [];
    const done = serverSteps.filter((one) => one.completed).length;
    const target = serverSteps.find((one) => one.id === activeStepId) ?? serverSteps.find((one) => one.completed);
    const ready = done === serverSteps.length;
    return [{ id: 'server_access', name: `Set up servers (${done}/${serverSteps.length})`, status: ready ? (serverSteps.some((one) => one.server_type === 'TOFA') ? 'Details added' : 'Done') : isServerStep(activeStepId) ? 'Do this now' : 'Not done yet', completed: ready, isActive: isServerStep(currentStepId), isNext: isServerStep(activeStepId),
      onSelect: target && select(target), icon: <FontAwesomeIcon icon={faServer} className="text-xs" /> }];
  });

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
    const servers = completion.state.servers;
    return (
      <div className="min-h-screen flex items-center justify-center bg-background p-4">
        <div className="w-full max-w-2xl bg-surface border rounded-xl p-5 sm:p-8 shadow-lg">
          <InviteDone servers={servers} state={completion.state} signIn={completion.state.meta.service_sign_in ? serviceSignInNotice(servers) : ''} />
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
            <h1 className="text-2xl font-bold text-foreground wrap-anywhere">{inviteTitle(state.servers)}</h1>
            <p className="mt-1 text-muted-foreground text-sm wrap-anywhere">
              {state.invite.plan
                ? <>Your invite, on the {state.invite.plan.values.name} plan. {joinTerms(state.invite.plan.values)}{state.invite.plan.pay_first ? '. You pay at the end, before your access is set up.' : ''}</>
                : 'Your invite'}
            </p>
          </div>

          {/* Content */}
          <div className="p-4 sm:p-8">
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
                {(completing || finishProblem) && allStepsComplete ? null : <AccessNotice state={state} />}
                <InviteStepList steps={steps} />
                {grouped ? (
                  <ul aria-label="Servers" className="mb-6 grid max-h-48 grid-cols-1 gap-2 overflow-y-auto rounded-lg border bg-muted/30 p-3 sm:grid-cols-2">
                    {serverSteps.map((step) => {
                      const onSelect = select(step), now = step.id === activeStepId && !step.completed;
                      return (
                        <li key={step.id} className="flex min-w-0">
                          <button type="button" onClick={onSelect} disabled={!onSelect} aria-current={step.id === currentStepId ? 'step' : undefined}
                            className={cn('flex min-w-0 flex-1 items-center gap-2 rounded-md border px-3 py-2 text-left text-xs transition-colors',
                              step.completed ? 'border-primary/20 bg-primary/10' : now ? 'border-amber-200 bg-amber-50 dark:border-amber-500/20 dark:bg-amber-400/10' : 'bg-background/60')}>
                            <span aria-hidden className="flex w-5 shrink-0 justify-center">{step.completed ? <FontAwesomeIcon icon={faCheck} className="text-primary" /> : renderStepIcon(step)}</span>
                            <span className="min-w-0 flex-1 font-medium wrap-anywhere">{stepName(step)}</span>
                            <span className={cn('shrink-0', step.completed ? 'text-primary dark:text-blue-400' : now ? 'text-amber-700 dark:text-amber-400' : 'text-muted-foreground')}>{stepStatus(step, now)}</span>
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                ) : null}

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
                      <h2 className="text-xl font-semibold text-foreground mb-1">{accountStep ? stepName(accountStep) : null}</h2>
                      <p className="text-sm text-muted-foreground">
                        Choose credentials for your media server accounts. These are not a MUM password.
                      </p>
                    </div>
                  </div>

                  <form onSubmit={handleAccountSubmit} className="space-y-4">
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                      <div className="space-y-2">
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
                      </div>

                      {state.account.asks_email ? <div className="space-y-2">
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
                      </div> : null}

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
                    </div>

                    {/* Shared credentials only apply to servers where an account is created
                        for the invitee; Plex access comes from their own Plex sign-in. */}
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

                        {state.account.asks_email ? <label className="flex items-center gap-3 cursor-pointer">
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
                        </label> : null}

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

              {currentStepId === 'discord' && state.discord.authenticated && state.discord.user && (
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
                      <h3 className="font-medium text-[#5865F2] mb-1">Discord is connected</h3>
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

              {state.discord.oauth_enabled && currentStepId === 'discord' && !state.discord.authenticated && (
                <ConnectDiscord state={state} waiting={connectingDiscord} joined={joinedDiscord} onJoined={rememberJoined} onConnect={() => void connectDiscord()} />
              )}

              {currentStepId === 'discord' && !state.discord.oauth_enabled ? (
                <Alert variant="warning"><FontAwesomeIcon icon={faTriangleExclamation} /><AlertTitle>Discord sign-in isn’t available right now</AlertTitle><AlertDescription>This invite needs it. Tell the person who invited you, or try again later.</AlertDescription></Alert>
              ) : null}

              {state.plex.has_plex_servers && currentStepId === 'plex' ? (
                <ConnectPlex state={state} waiting={connectingPlex} busy={completing} finishes={finishesWithPlex(state)} onConnect={() => void connectPlex()}>
                  {plexServer ? <>
                    <IncludedLibraries key={plexServer.id} libraries={plexServer.libraries} service={plexServer.service_type} />
                    <div className="mb-5"><ServerAccessDetails server={plexServer} invite={state.invite} /></div>
                  </> : null}
                </ConnectPlex>
              ) : null}

              {tofaServer ? (
                <TofaEmail key={tofaServer.id} email={state.tofa_email} onSave={saveTofaEmail}>
                  <IncludedLibraries libraries={tofaServer.libraries} service={tofaServer.service_type} />
                </TofaEmail>
              ) : null}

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

                  <IncludedLibraries key={activeServer.id} libraries={activeServer.libraries} service={activeServer.service_type} />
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
                  />
                </div>
                );
              })()}

              {previousStepId && (selectedStepId || isFormStep) || nextStepId ? (
                <div className="flex items-center justify-between gap-3 pt-2">
                  {previousStepId ? <Button type="button" variant="outline" onClick={() => selectStep(previousStepId)}><FontAwesomeIcon icon={faArrowLeft} />Previous</Button> : <span />}
                  {nextStepId ? <Button type="button" variant="outline" onClick={() => selectStep(nextStepId)}>Next<FontAwesomeIcon icon={faArrowRight} /></Button> : null}
                </div>
              ) : null}

              {allStepsComplete ? <GetAccess state={state} busy={completing} problem={finishProblem} onFinish={() => void handleComplete()} onOtherPlex={currentStepId === 'plex' ? undefined : () => void connectPlex()} /> : null}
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
