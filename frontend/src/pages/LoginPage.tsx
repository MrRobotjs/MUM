import { getAuthSnapshot, type AuthSnapshot } from '../store/authStore';
import { readFreshSession, useSession } from '../hooks/useSession';
import { postLoginPath, safeNextPath, LOGIN_PATH } from '../router/routePaths';
import { FormEvent, useState, useEffect, useRef } from 'react';
import { useLocation, useNavigate, useSearch } from '@tanstack/react-router';
import { requestJson, ApiError } from '../util/apiClient';
import { setAccessToken } from '../util/tokenStore';
import { cancelTofaSignIn, checkTofaSignIn, startTofaSignIn } from '../lib/tofaSignIn';
import { checkPlexSignIn, startPlexSignIn } from '../lib/plexSignIn';
import { checkQuickConnect, serviceSignIn, startQuickConnect } from '../lib/serviceSignIn';
import { discordOutcome, startDiscordSignIn } from '../lib/discordSignIn';
import { faDiscord } from '@fortawesome/free-brands-svg-icons';
import { parseSignIn, type SignInResult } from '../lib/authenticator';
import { SetUpAtSignIn } from '../components/SetUpAtSignIn';
import { SignInCode } from '../components/SignInCode';
import { ApprovalNumber, SignInWithPhone } from '../components/SignInWithPhone';
import { useSignInApproval } from '../hooks/useSignInApproval';
import { useMediaQuery } from '../store/mediaQueryStore';
import { useSignInMethods } from '../hooks/useSignInMethods';
import { getServiceIcon, getServiceMeta } from '../config/mediaServiceMetadata';
import { serverColorStyle } from '../lib/serverColor';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../components/ui/select';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '../components/ui/card';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { Button } from '../components/ui/button';
import { Checkbox } from '../components/ui/checkbox';
import { Alert, AlertDescription } from '../components/ui/alert';
import { ResponsiveDialog } from '../components/ui/responsive-dialog';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { Spinner } from '@/components/ui/spinner'
import {
  faCircleInfo,
  faCrown,
  faLock,
  faServer,
  faUserShield,
  faCircleQuestion
} from '@fortawesome/free-solid-svg-icons';

type LocationState = {
  from?: string;
};

const LoginPage = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [rememberMe, setRememberMe] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [plexLoading, setPlexLoading] = useState(false);
  const loginAttempt = useRef(0);
  const currentAttempt = (attempt: number, auth: AuthSnapshot) => {
    const current = getAuthSnapshot();
    return attempt === loginAttempt.current && current.generation === auth.generation && current.credentialRevision === auth.credentialRevision;
  };
  const [logoutNotice, setLogoutNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  // The sign-in was accepted and waits for a code: from the app, or a recovery code.
  const [codeStep, setCodeStep] = useState<'app' | 'recovery' | 'set_up' | 'set_up_done' | null>(null);
  const [showInactivityInfo, setShowInactivityInfo] = useState(false);
  // 'mum' signs in with a MUM password, 'plex' through Plex's own sign-in
  // page, and a server ID with that server's login.
  const [target, setTarget] = useState('mum');
  const methods = useSignInMethods();
  const targetServer = methods.servers.find((server) => String(server.id) === target);
  const [tofa, setTofa] = useState<{ code: string; verificationUrl: string } | null>(null);
  const [tofaLoading, setTofaLoading] = useState(false);
  const tofaStarting = useRef<ReturnType<typeof startTofaSignIn> | null>(null);
  const tofaAttempt = useRef<string | null>(null);
  const tofaPoll = useRef<ReturnType<typeof checkTofaSignIn> | null>(null);
  const tofaChosen = Boolean(methods.tofa) && target === 'tofa';
  const plexChosen = methods.plex && target === 'plex';
  // Sign in with Discord: the account must have linked that Discord account.
  const discordChosen = Boolean(methods.discord) && target === 'discord';
  const [discordLoading, setDiscordLoading] = useState(false);
  // A Quick Connect code waiting for approval in a Jellyfin app.
  const [quickConnect, setQuickConnect] = useState<{ code: string } | null>(null);
  const quickConnectOffered = targetServer?.type === 'jellyfin';
  const showPicker = methods.plex || methods.tofa || Boolean(methods.discord) || (methods.serviceSignIn && methods.servers.length > 0);

  // Prefer ?next= query, then location.state.from, else dashboard
  const search = useSearch({ strict: false }) as { next?: string; error?: string; discord?: string };
  const nextParam = search.next;
  const errorParam = search.error;
  const discordParam = search.discord;
  const locationStateFrom = (location.state as LocationState | undefined)?.from;
  // Ignore location.state.from if it's the login page itself (avoid redirect loop)
  const validLocationFrom = locationStateFrom && safeNextPath(locationStateFrom) !== null && locationStateFrom !== LOGIN_PATH ? locationStateFrom : null;
  const fromPath = nextParam ?? validLocationFrom;

  // An account that is already signed in is sent on, as after signing in. Not
  // while a sign-in here is pending: that attempt navigates once validated.
  const { session } = useSession();
  const signedInPath = session?.user ? postLoginPath(fromPath, session.permissions ?? []) : null;
  useEffect(() => {
    if (signedInPath === null || submitting || plexLoading || quickConnect || tofaLoading || codeStep) return;
    navigate({ href: signedInPath, replace: true });
  }, [signedInPath, submitting, plexLoading, quickConnect, tofaLoading, codeStep, navigate]);

  // Check for error query parameter (e.g., from Plex SSO callback)
  useEffect(() => {
    if (errorParam) {
      setError(errorParam);
      // Clear the error from URL to prevent it from showing again on refresh
      navigate({ from: LOGIN_PATH, search: (prev) => ({ ...prev, error: undefined }), replace: true });
    }
  }, [errorParam, navigate]);

  // Discord returns here with an outcome; a successful sign-in is completed by
  // the refresh cookie it set, so only failures need a message.
  useEffect(() => {
    if (!discordParam) return;
    const outcome = discordOutcome('login', discordParam);
    if (outcome) setError(outcome.message);
    if (discordParam === 'code_required') setCodeStep('app');
    if (discordParam === 'set_up_required') setCodeStep('set_up');
    navigate({ from: LOGIN_PATH, search: (prev) => ({ ...prev, discord: undefined }), replace: true });
  }, [discordParam, navigate]);

  // finishSignIn asks for the code when the account has an authenticator app,
  // for setting one up when it needs one, and otherwise signs in and moves on.
  const finishSignIn = async (result: SignInResult, attempt: number) => {
    if (result.status === 'code_required') { setPassword(''); setCodeStep('app'); return; }
    if (result.status === 'set_up_required') { setPassword(''); setCodeStep('set_up'); return; }
    setAccessToken(result.accessToken);
    let validated: AuthSnapshot | undefined;
    const session = await readFreshSession((checkpoint) => { validated = checkpoint; });
    if (!validated || !currentAttempt(attempt, validated)) throw new Error('Authentication session changed during sign-in');
    navigate({ href: postLoginPath(fromPath, session.permissions ?? []), replace: true });
  };

  // On a computer the sign-in can also be approved on a phone.
  const onComputer = useMediaQuery('(min-width: 768px) and (pointer: fine)');
  const [typingCode, setTypingCode] = useState(false);
  const [codeInstead, setCodeInstead] = useState(false);
  const { approval, askAgain } = useSignInApproval((codeStep === 'app' || codeStep === 'recovery') && onComputer, (accessToken) => {
    finishSignIn({ status: 'signed_in', accessToken }, ++loginAttempt.current).catch((err) => {
      setCodeStep(null);
      setError(err instanceof Error && err.message ? err.message : 'Sign-in failed. Try again.');
    });
  });
  const showNumber = codeStep === 'app' && approval.phase === 'opened' && !typingCode && !codeInstead;
  const phoneOffered = codeStep === 'app' && ['waiting', 'opened', 'expired'].includes(approval.phase) && !showNumber;
  const expired = phoneOffered && approval.phase === 'expired';
  const opening = codeStep !== null && approval.phase === 'signed_in';
  const stopped = codeStep !== null && approval.phase === 'stopped';
  const backToSignIn = () => { setCodeStep(null); setCodeInstead(false); setTypingCode(false); setError(null); };
  const settingUp = codeStep === 'set_up' || codeStep === 'set_up_done';
  const cardTitle = codeStep === 'set_up' ? 'Set up an authenticator app' : codeStep === 'set_up_done' ? 'Save your recovery codes' : opening ? 'Signed in' : stopped ? 'This sign-in was stopped' : showNumber ? 'Pick this number on your phone' : expired ? 'This took too long' : phoneOffered ? 'One more step' : codeStep === 'app' ? 'Enter your code' : codeStep ? 'Use a recovery code' : 'Sign In';
  const cardText = codeStep === 'set_up' ? 'This MUM asks for a code when you sign in. It takes about a minute, and signs out your other devices.' : codeStep === 'set_up_done' ? null : opening ? 'Opening MUM…' : stopped ? 'It was turned down on the phone.' : showNumber ? null : expired ? 'Show a new QR code, or enter the code from your authenticator app.' : phoneOffered ? 'Enter the code from your authenticator app, or approve with your phone.' : codeStep === 'app' ? 'Open your authenticator app and enter the 6-digit code for MUM.' : codeStep ? 'Enter one of the codes you saved when you set this up. Each works once.' : methods.serviceSignIn ? 'Use your MUM account or a media server login' : methods.plex ? 'Use your MUM account or Plex' : 'Use your MUM account';

  // Sign in with Discord: the browser goes to Discord and comes back here.
  const handleDiscord = async () => {
    if (discordLoading) return;
    ++loginAttempt.current;
    setError(null);
    setDiscordLoading(true);
    try {
      window.location.assign(await startDiscordSignIn(rememberMe));
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Discord sign-in failed. Try again.');
      setDiscordLoading(false);
    }
  };

  useEffect(() => {
    try {
      const reason = window.sessionStorage.getItem('auth_logout_reason');
      if (reason === 'inactivity') {
        setLogoutNotice('You were logged out due to inactivity. Please sign in again.');
      }
      if (reason) {
        window.sessionStorage.removeItem('auth_logout_reason');
      }
    } catch {
      // Ignore storage errors
    }
  }, []);

  // Auto-focus first input on desktop
  useEffect(() => {
    if (window.innerWidth > 768) {
      const firstInput = document.getElementById('username');
      if (firstInput) {
        setTimeout(() => firstInput.focus(), 300);
      }
    }
  }, []);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const attempt = ++loginAttempt.current;
    const auth = getAuthSnapshot();
    setSubmitting(true);
    setPlexLoading(false);
    setError(null);

    try {
      let result: SignInResult;
      if (targetServer) {
        result = await serviceSignIn(targetServer.id, username, password, rememberMe);
      } else {
        const response = await requestJson<{ data?: unknown }>(
          '/api/auth/login',
          {
            method: 'POST',
            body: JSON.stringify({
              username,
              password,
              remember: rememberMe
            })
          }
        );

        result = parseSignIn(response?.data);
      }
      if (!currentAttempt(attempt, auth)) return;
      await finishSignIn(result, attempt);
    } catch (err) {
      const apiError = err as ApiError;
      if (attempt === loginAttempt.current) setError(apiError.message || 'Login failed');
    } finally {
      if (attempt === loginAttempt.current) setSubmitting(false);
    }
  };

  // Sign in with Plex: Plex opens in a separate window and this page checks
  // every 2 seconds until Plex approves. The Plex account must already be
  // linked to a MUM account (Account → Credentials).
  const handlePlexSSO = async () => {
    if (plexLoading) return;
    const attempt = ++loginAttempt.current;
    const auth = getAuthSnapshot();
    setSubmitting(false);
    // Opened during the click so the browser does not block it.
    const popup = window.open('', 'mum-plex-sign-in', 'width=600,height=750');
    setPlexLoading(true);
    setError(null);
    try {
      const started = await startPlexSignIn(rememberMe);
      if (!currentAttempt(attempt, auth)) { if (popup && !popup.closed) popup.close(); return; }
      if (popup && !popup.closed) {
        popup.opener = null;
        popup.location.href = started.authorizationUrl;
      } else {
        window.open(started.authorizationUrl, '_blank', 'noopener');
      }
      const deadline = Math.min(Date.parse(started.expiresAt), Date.now() + 15 * 60 * 1000);
      while (Date.now() < deadline && currentAttempt(attempt, auth)) {
        await new Promise((resolve) => setTimeout(resolve, 2000));
        if (!currentAttempt(attempt, auth)) return;
        let result;
        try {
          result = await checkPlexSignIn(started.id);
        } catch (err) {
          // Checking too soon is answered with 429; wait and check again.
          if (err instanceof ApiError && err.status === 429) continue;
          throw err;
        }
        if (!currentAttempt(attempt, auth)) return;
        if (result.status !== 'pending') {
          if (popup && !popup.closed) popup.close();
          await finishSignIn(result, attempt);
          return;
        }
        if (popup && popup.closed) {
          setError('Plex sign-in was closed before it finished. Try again.');
          return;
        }
      }
      if (currentAttempt(attempt, auth)) setError('Plex sign-in expired. Try again.');
    } catch (err) {
      if (popup && !popup.closed) popup.close();
      if (attempt === loginAttempt.current) setError(err instanceof Error && err.message ? err.message : 'Plex sign-in failed. Try again.');
    } finally {
      if (attempt === loginAttempt.current) setPlexLoading(false);
    }
  };

  const handleTofa = async () => {
    if (tofaLoading) return;
    const attempt = ++loginAttempt.current;
    const auth = getAuthSnapshot();
    setError(null);
    setTofaLoading(true);
    try {
      const start = startTofaSignIn(rememberMe);
      tofaStarting.current = start;
      const started = await start;
      tofaAttempt.current = started.id;
      tofaStarting.current = null;
      if (!currentAttempt(attempt, auth)) { void cancelTofaSignIn(started.id).catch(() => undefined); return; }
      setTofa({ code: started.code, verificationUrl: started.verificationUrl });
      const deadline = Math.min(Date.parse(started.expiresAt), Date.now() + 15 * 60 * 1000);
      let interval = started.interval * 1000;
      while (Date.now() < deadline && currentAttempt(attempt, auth)) {
        await new Promise((resolve) => setTimeout(resolve, Math.min(interval, Math.max(0, deadline - Date.now()))));
        if (!currentAttempt(attempt, auth) || Date.now() >= deadline) break;
        let result;
        try {
          const poll = checkTofaSignIn(started.id);
          tofaPoll.current = poll;
          try { result = await poll; } finally { if (tofaPoll.current === poll) tofaPoll.current = null; }
        }
        catch (err) {
          if (err instanceof ApiError && err.status === 429) { interval = Math.min(interval + 5000, 300000); continue; }
          throw err;
        }
        if (!currentAttempt(attempt, auth)) return;
        if (result.status !== 'pending') {
          tofaAttempt.current = null;
          await finishSignIn(result, attempt);
          return;
        }
      }
      if (currentAttempt(attempt, auth)) setError('Tofa sign-in expired. Try again.');
    } catch (err) {
      if (attempt === loginAttempt.current) setError(err instanceof Error && err.message ? err.message : 'Tofa sign-in failed. Try again.');
    } finally {
      if (attempt === loginAttempt.current) { setTofaLoading(false); setTofa(null); }
    }
  };

  const cancelTofa = async () => {
    ++loginAttempt.current;
    try {
      if (tofaStarting.current) { try { const started = await tofaStarting.current; tofaAttempt.current = started.id; } catch { /* No attempt was created. */ } }
      const pending = tofaPoll.current;
      if (tofaAttempt.current) { try { await cancelTofaSignIn(tofaAttempt.current); } catch { /* It may already have completed. */ } }
      if (pending) { try { await pending; } catch { /* Cancellation or sign-in failed. */ } }
    } finally { tofaAttempt.current = null; tofaStarting.current = null; setTofa(null); setTofaLoading(false); }
  };

  // Jellyfin Quick Connect: show the server's code, then check every 3
  // seconds until the user approves it in a Jellyfin app.
  const handleQuickConnect = async () => {
    if (!targetServer || quickConnect) return;
    const server = targetServer;
    const attempt = ++loginAttempt.current;
    const auth = getAuthSnapshot();
    setSubmitting(false);
    setPlexLoading(false);
    setError(null);
    try {
      const started = await startQuickConnect(server.id, rememberMe);
      if (!currentAttempt(attempt, auth)) return;
      setQuickConnect({ code: started.code });
      const deadline = Math.min(Date.parse(started.expiresAt), Date.now() + 10 * 60 * 1000);
      while (Date.now() < deadline && currentAttempt(attempt, auth)) {
        await new Promise((resolve) => setTimeout(resolve, 3000));
        if (!currentAttempt(attempt, auth)) return;
        let result;
        try {
          result = await checkQuickConnect(started.id);
        } catch (err) {
          // Checking too soon is answered with 429; wait and check again.
          if (err instanceof ApiError && err.status === 429) continue;
          throw err;
        }
        if (!currentAttempt(attempt, auth)) return;
        if (result.status !== 'pending') {
          await finishSignIn(result, attempt);
          return;
        }
      }
      if (currentAttempt(attempt, auth)) setError('The Quick Connect code expired. Try again.');
    } catch (err) {
      if (attempt === loginAttempt.current) setError(err instanceof Error && err.message ? err.message : 'Quick Connect failed. Try again.');
    } finally {
      if (attempt === loginAttempt.current) setQuickConnect(null);
    }
  };

  // Stops waiting for a Quick Connect approval; the code expires on its own.
  const cancelQuickConnect = () => {
    ++loginAttempt.current;
    setQuickConnect(null);
  };

  const chooseTarget = async (value: string) => {
    if (quickConnect) cancelQuickConnect();
    if (tofaLoading) await cancelTofa();
    setTarget(value);
  };
  useEffect(() => () => {
    ++loginAttempt.current;
    if (tofaAttempt.current) void cancelTofaSignIn(tofaAttempt.current).catch(() => undefined);
  }, []);

  return (
    <div className="min-h-screen flex items-center justify-center p-4 bg-muted/30">
      <div className={phoneOffered ? 'w-full max-w-2xl' : settingUp ? 'w-full max-w-xl' : 'w-full max-w-md'}>
        <Card className="rounded-2xl shadow-2xl p-8 mx-auto">
          <CardHeader className="text-center">
            <p className="text-sm font-medium text-primary mb-2">Multimedia User Manager</p>
            <CardTitle className="text-2xl mb-2">{cardTitle}</CardTitle>
            {cardText && <CardDescription>{cardText}</CardDescription>}
          </CardHeader>

          <CardContent className="space-y-6">
            {logoutNotice && (
              <Alert variant="warning">
                <AlertDescription>
                  <div className="flex items-start justify-between gap-3">
                    <span>{logoutNotice}</span>
                    <button
                      type="button"
                      className="inline-flex h-6 w-6 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground"
                      aria-label="Why did this happen?"
                      title="Why did this happen?"
                      onClick={() => setShowInactivityInfo(true)}
                    >
                      <FontAwesomeIcon icon={faCircleInfo} className="text-sm" />
                    </button>
                  </div>
                </AlertDescription>
              </Alert>
            )}
            {error && (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}

            {settingUp ? (
              <SetUpAtSignIn
                onTurnedOn={() => setCodeStep('set_up_done')}
                onSignedIn={(accessToken) => finishSignIn({ status: 'signed_in', accessToken }, ++loginAttempt.current)}
                onEnded={(message) => { backToSignIn(); setError(message); }}
                onBack={backToSignIn}
              />
            ) : opening ? (
              <div className="grid place-items-center py-6"><Spinner className="size-6" /></div>
            ) : stopped ? (
              <Button type="button" className="h-12 w-full text-lg" onClick={backToSignIn}>Back to sign in</Button>
            ) : showNumber && approval.phase === 'opened' ? (
              <div className="space-y-6 text-center">
                <ApprovalNumber number={approval.number} endsAt={approval.endsAt} />
                <Button type="button" variant="link" className="h-auto p-0" onClick={() => setCodeInstead(true)}>Enter the code instead</Button>
              </div>
            ) : codeStep ? (
              <div className={phoneOffered ? 'grid gap-6 md:grid-cols-[minmax(0,1fr)_1px_minmax(0,1fr)]' : undefined}>
              <SignInCode
                recovery={codeStep === 'recovery'}
                onRecovery={(recovery) => setCodeStep(recovery ? 'recovery' : 'app')}
                onSignedIn={(accessToken) => finishSignIn({ status: 'signed_in', accessToken }, ++loginAttempt.current)}
                onEnded={(message) => { backToSignIn(); setError(message); }}
                onBack={backToSignIn}
                onTyping={setTypingCode}
              />
              {phoneOffered && <><div aria-hidden="true" className="bg-border" /><SignInWithPhone approval={approval} onAskAgain={() => { setCodeInstead(false); askAgain(); }} /></>}
              </div>
            ) : (
            <form onSubmit={handleSubmit} className="space-y-6">
              {/* Account Choice: a MUM account or a media server login */}
              {showPicker && (
                <div className="space-y-2">
                  <Label htmlFor="sign-in-target" className="flex items-center gap-2">
                    <FontAwesomeIcon icon={faServer} className="text-muted-foreground text-sm" />
                    <span>Sign in using</span>
                  </Label>
                  <Select value={plexChosen ? 'plex' : tofaChosen ? 'tofa' : discordChosen ? 'discord' : targetServer ? target : 'mum'} onValueChange={chooseTarget}>
                    <SelectTrigger id="sign-in-target" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="mum">
                        <FontAwesomeIcon icon={faCrown} className="text-primary" />
                        <span>MUM account</span>
                      </SelectItem>
                      {methods.plex && (
                        <SelectItem value="plex">
                          {getServiceIcon('plex')}
                          <span>Plex</span>
                        </SelectItem>
                      )}
                      {methods.tofa && (<SelectItem value="tofa">{getServiceIcon('tofa')}<span>Tofa</span></SelectItem>)}
                      {methods.discord && (
                        <SelectItem value="discord">
                          <FontAwesomeIcon icon={faDiscord} className="text-indigo-500" />
                          <span>Discord <span className="text-muted-foreground">(linked Discord account)</span></span>
                        </SelectItem>
                      )}
                      {methods.servers.map((server) => (
                        <SelectItem key={server.id} value={String(server.id)}>
                          <span style={serverColorStyle(server.type, server.color)}>{getServiceIcon(server.type)}</span>
                          <span>{server.name} <span className="text-muted-foreground">({getServiceMeta(server.type).label})</span></span>
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              )}

              {tofa ? (
                <div className="space-y-3 rounded-md border p-4 text-center">
                  <p className="text-sm text-muted-foreground">Enter this code on the Tofa approval page:</p>
                  <p className="text-xs text-muted-foreground">Only approve a sign-in you started here.</p>
                  <p id="tofa-code" className="font-mono text-3xl font-semibold tracking-widest text-foreground">{tofa.code}</p>
                  <a href={tofa.verificationUrl} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" className="font-medium text-primary hover:underline">Open Tofa approval page</a>
                  <p className="flex items-center justify-center gap-2 text-xs text-muted-foreground"><Spinner className="h-4 w-4" />Waiting for approval...</p>
                </div>
              ) : quickConnect ? (
                <div className="space-y-3 rounded-md border p-4 text-center">
                  <p className="text-sm text-muted-foreground">In a Jellyfin app where you are signed in, open Quick Connect and enter this code:</p>
                  <p id="quick-connect-code" className="font-mono text-3xl font-semibold tracking-widest text-foreground">{quickConnect.code}</p>
                  <p className="flex items-center justify-center gap-2 text-xs text-muted-foreground"><Spinner className="h-4 w-4" />Waiting for approval...</p>
                </div>
              ) : !plexChosen && !discordChosen && !tofaChosen && (<>
              {/* Username Field */}
              <div className="space-y-2">
                <Label htmlFor="username" className="flex items-center gap-2">
                  <FontAwesomeIcon icon={faUserShield} className="text-muted-foreground text-sm" />
                  <span>{targetServer ? `${targetServer.name} ${targetServer.type === 'komga' ? 'email' : 'username'}` : 'Username'}</span>
                </Label>
                <Input
                  id="username"
                  type="text"
                  placeholder={targetServer?.type === 'komga' ? 'Email' : 'Username'}
                  value={username}
                  autoComplete="username"
                  onChange={(event) => setUsername(event.target.value)}
                  required
                  className="transition-all duration-200 ease-in-out focus:-translate-y-0.5"
                />
              </div>

              {/* Password Field */}
              <div className="space-y-2">
                <Label htmlFor="password" className="flex items-center gap-2">
                  <FontAwesomeIcon icon={faLock} className="text-muted-foreground text-sm" />
                  <span>Password</span>
                </Label>
                <Input
                  id="password"
                  type="password"
                  placeholder="Enter your password"
                  value={password}
                  autoComplete="current-password"
                  onChange={(event) => setPassword(event.target.value)}
                  required
                  className="transition-all duration-200 ease-in-out focus:-translate-y-0.5"
                />
              </div>
              </>)}

              {/* Remember Me Checkbox */}
              <div className="flex items-center space-x-2">
                <Checkbox
                  id="remember"
                  checked={rememberMe}
                  onCheckedChange={(checked) => setRememberMe(checked === true)}
                />
                <Label htmlFor="remember" className="text-sm font-normal cursor-pointer">
                  Remember this device
                </Label>
              </div>

              {tofaLoading ? (
              <Button type="button" variant="ghost" className="w-full" onClick={cancelTofa}>Cancel</Button>
              ) : tofaChosen ? (
              <Button type="button" variant="outline" className="w-full" onClick={handleTofa}>Sign in with Tofa</Button>
              ) : quickConnect ? (
              <Button type="button" variant="ghost" className="w-full" onClick={cancelQuickConnect}>Cancel</Button>
              ) : discordChosen ? (<>
              <Button
                type="button"
                variant="outline"
                onClick={handleDiscord}
                title="Sign in with your linked Discord account"
                className="w-full text-lg h-12 hover:-translate-y-0.5 hover:shadow-lg transition-all duration-200 ease-in-out"
                disabled={discordLoading || submitting}
              >
                {discordLoading ? (
                  <>
                    <Spinner className="h-4 w-4 mr-2" />
                    Connecting...
                  </>
                ) : (
                  <>
                    <FontAwesomeIcon icon={faDiscord} className="mr-2 text-indigo-500" />
                    Sign in with Discord
                  </>
                )}
              </Button>
              <p className="text-xs text-muted-foreground text-center">Link your Discord account first under Account → Credentials.</p>
              </>) : plexChosen ? (<>
              {/* Plex SSO Button */}
              <Button
                type="button"
                variant="outline"
                onClick={handlePlexSSO}
                title="Sign in with your Plex account"
                className="w-full text-lg h-12 hover:-translate-y-0.5 hover:shadow-lg transition-all duration-200 ease-in-out border-orange-600 text-orange-700 dark:text-orange-400 hover:bg-orange-50 dark:hover:bg-orange-950 hover:border-orange-600"
                disabled={plexLoading || submitting}
              >
                {plexLoading ? (
                  <>
                    <Spinner className="h-4 w-4 mr-2" />
                    Connecting...
                  </>
                ) : (
                  <>
                    <svg className="w-5 h-5 mr-3" viewBox="0 0 192 192" xmlns="http://www.w3.org/2000/svg" fill="currentColor" stroke="transparent" strokeLinejoin="round" strokeWidth="12">
                      <path d="M22 25.5h48L116 94l-46 68.5H22L68.5 94Zm109.8 56L108 46l14-20.5h48zm-.3 23.5c10.979 17.625 25.52 38.875 38.5 49.5-11.149 13.635-34.323 32.278-62.5-14z"/>
                    </svg>
                    Sign in with Plex
                  </>
                )}
              </Button>
              <p className="text-xs text-muted-foreground text-center">{methods.serviceSignIn ? 'Use the Plex account you were invited with or linked under Account → Credentials.' : 'Link your Plex account first under Account → Credentials.'}</p>
              </>) : (
              /* Sign In Button */
              <Button
                type="submit"
                className="w-full text-lg h-12 hover:-translate-y-0.5 hover:shadow-lg transition-all duration-200 ease-in-out"
                disabled={submitting}
              >
                {submitting ? (
                  <>
                    <Spinner className="h-4 w-4 mr-2" />
                    Signing in...
                  </>
                ) : (
                  'Sign in'
                )}
              </Button>
              )}
              {quickConnectOffered && !quickConnect && (
                <Button type="button" variant="outline" className="w-full" onClick={handleQuickConnect} disabled={submitting}>
                  Use Quick Connect instead
                </Button>
              )}
            </form>
            )}

            <ResponsiveDialog icon={faCircleQuestion}
              open={showInactivityInfo}
              onOpenChange={setShowInactivityInfo}
              title="Why did this happen?"
              description="Your session has ended for security."
            >
              <div className="space-y-3 text-sm text-muted-foreground">
                <p>
                  For security, sessions end after the inactivity period or the maximum sign-in length set by your administrator.
                </p>
                <p>
                  Selecting "Remember this device" keeps your sign-in after the browser closes, subject to the inactivity and maximum session limits.
                </p>
              </div>
            </ResponsiveDialog>

          </CardContent>
        </Card>

      </div>
    </div>
  );
};

export default LoginPage;
