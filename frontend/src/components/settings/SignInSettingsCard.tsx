import { useCallback, useEffect, useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faRightToBracket, faUserLock } from '@fortawesome/free-solid-svg-icons';
import { Link } from '@tanstack/react-router';

import { getPasswordlessAccounts, getSignInSettings, saveSignInSettings, type AuthenticatorRequirement, type PasswordlessAccount, type SignInSettings } from '../../lib/serviceSignIn';
import { useAuth } from '../../contexts/AuthContext';
import { appLinks } from '../../router/appLinks';
import { Alert, AlertDescription } from '../ui/alert';
import { Button } from '../ui/button';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { UserAvatar } from '../users/UserAvatar';
import { Badge as ServerBadge } from '@/components/common/Badge';
import { getServiceIcon, getServicePalette } from '@/config/mediaServiceMetadata';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../ui/card';
import { Label } from '../ui/label';
import { Switch } from '../ui/switch';
import { Spinner } from '@/components/ui/spinner';

export type SignInChoice = { serviceSignIn: boolean; admins: boolean; authenticatorFor: AuthenticatorRequirement };

const choiceOf = (saved: SignInSettings): SignInChoice => ({ serviceSignIn: saved.serviceSignIn, admins: saved.serviceSignInAdmins, authenticatorFor: saved.authenticatorRequiredFor });

const plural = (count: number, one: string, many: string) => `${count} ${count === 1 ? one : many}`;

// PasswordlessAccountsDialog lists the accounts a warning counts, read when it
// opens: everyone without a MUM password, or only those with an admin role.
const PasswordlessAccountsDialog = ({ open, adminsOnly, onClose }: { open: boolean; adminsOnly: boolean; onClose: () => void }) => {
  const [accounts, setAccounts] = useState<PasswordlessAccount[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!open) return;
    let current = true;
    setAccounts(null);
    setError(null);
    getPasswordlessAccounts().then((list) => { if (current) setAccounts(list); }, (err) => { if (current) setError((err as Error).message); });
    return () => { current = false; };
  }, [open]);
  const shown = accounts?.filter((account) => !adminsOnly || account.isAdmin) ?? [];
  return (
    <ResponsiveDialog open={open} onOpenChange={(next) => { if (!next) onClose(); }} size="md"
      icon={faUserLock}
      title={adminsOnly ? 'People with admin roles and no MUM password' : 'Accounts without a MUM password'}
      description="They sign in only with their media server login. Set a MUM password on a user's page to keep them signing in."
      footer={<Button type="button" onClick={onClose}>Done</Button>}>
      {error ? <p className="text-sm text-destructive">Failed to load the accounts: {error}</p>
        : accounts === null ? <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4" />Loading accounts...</div>
        : shown.length === 0 ? <p className="text-sm text-muted-foreground">Every account has a MUM password now.</p>
        : <ul className="space-y-2">
          {shown.map((account) => (
            <li key={account.uuid} className="flex flex-wrap items-center gap-3 rounded-lg border border-border bg-surface p-3">
              <UserAvatar user={{ avatar_url: account.avatarUrl, username: account.username || account.email, user_type: 'local' }} />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <Link {...appLinks.user(account.uuid)} className="truncate font-medium hover:underline">{account.username || account.email || 'Unnamed account'}</Link>
                  {account.isAdmin && <span className="rounded-full bg-primary/15 px-2 py-0.5 text-[11px] text-primary">Admin role</span>}
                </div>
                {account.email && account.username && <p className="truncate text-xs text-muted-foreground">{account.email}</p>}
              </div>
              <div className="flex flex-wrap gap-1.5">
                {account.servers.length === 0
                  ? <span className="text-xs text-muted-foreground">No linked media server</span>
                  : account.servers.map((server) => (
                    <ServerBadge key={`${server.serviceType}-${server.name}`} color={getServicePalette(server.serviceType).avatar} icon={getServiceIcon(server.serviceType, 'size-3')} hover={false}>{server.name}</ServerBadge>
                  ))}
              </div>
            </li>
          ))}
        </ul>}
    </ResponsiveDialog>
  );
};

// A warning about accounts without a MUM password that a switch would affect,
// with a button that lists them.
const PasswordlessWarning = ({ count, one, many, effect, adminsOnly }: { count: number; one: string; many: string; effect: string; adminsOnly: boolean }) => {
  const [open, setOpen] = useState(false);
  return (
    <Alert variant="warning">
      <AlertDescription className="flex flex-wrap items-center justify-between gap-3">
        <span>{plural(count, one, many)} no MUM password and {effect} while this is off.</span>
        <Button type="button" variant="outline" size="sm" onClick={() => setOpen(true)}>View {count === 1 ? 'account' : 'accounts'}</Button>
      </AlertDescription>
      <PasswordlessAccountsDialog open={open} adminsOnly={adminsOnly} onClose={() => setOpen(false)} />
    </Alert>
  );
};

// SignInSettingsFields shows both switches with their explanations, and warns
// about accounts that would lose something. Each switch stands alone: people
// with admin roles can be allowed while users aren't, and the reverse. Only the
// owner and administrators change the one for admin roles.
export const SignInSettingsFields = ({ value, saved, disabled, isAdministrator, onChange }: { value: SignInChoice; saved: SignInSettings; disabled: boolean; isAdministrator: boolean; onChange: (next: SignInChoice) => void }) => (
  <div className="space-y-6">
    <div className="space-y-2">
      <div className="flex items-center gap-3">
        <Switch id="service_sign_in" checked={value.serviceSignIn} disabled={disabled} onCheckedChange={(checked) => onChange({ ...value, serviceSignIn: checked })} />
        <Label htmlFor="service_sign_in" className="font-normal cursor-pointer">Allow users to sign in with their media server login</Label>
      </div>
      <p className="text-xs text-muted-foreground">
        Users sign in with their Plex, Jellyfin, Emby, Audiobookshelf, Kavita, Komga, RomM or Tofa login. MUM checks it with that server and keeps neither the password nor the server&apos;s token. A synced user&apos;s first sign-in creates their MUM account.
      </p>
      {saved.serviceSignIn && !value.serviceSignIn && saved.passwordlessAccounts > 0 && (
        <PasswordlessWarning count={saved.passwordlessAccounts} one="account has" many="accounts have" effect="will not be able to sign in" adminsOnly={false} />
      )}
    </div>

    <div className="space-y-2">
      <div className="flex items-center gap-3">
        <Switch id="service_sign_in_admins" checked={value.admins} disabled={disabled || !isAdministrator} onCheckedChange={(checked) => onChange({ ...value, admins: checked })} />
        <Label htmlFor="service_sign_in_admins" className="font-normal cursor-pointer">Allow people with admin roles to sign in with their media server login</Label>
      </div>
      <p className="text-xs text-muted-foreground">
        They keep all their permissions, with or without a MUM password. While this is off, they need their MUM password, and someone without one signs in as a regular user. This includes the owner.
      </p>
      {!isAdministrator && <p className="text-xs text-status-warning">Only the owner and administrators can change this.</p>}
      {value.admins && value.authenticatorFor !== 'admin_roles' && value.authenticatorFor !== 'everyone' && (
        <Alert variant="warning">
          <AlertDescription>A stolen media server login is then enough to manage MUM. Require an authenticator app for anyone with an admin role below to prevent that.</AlertDescription>
        </Alert>
      )}
      {saved.serviceSignInAdmins && !value.admins && saved.passwordlessAdmins > 0 && (
        <PasswordlessWarning count={saved.passwordlessAdmins} one="person with an admin role has" many="people with admin roles have" effect="will have no admin access" adminsOnly />
      )}
    </div>
  </div>
);

export type SignInSettingsForm = ReturnType<typeof useSignInSettingsForm>;

/**
 * The sign-in settings as part of a page's form: what's saved, what's
 * chosen, whether they differ, and saving or resetting the choice. The page
 * that holds it saves it with the rest of its settings.
 */
export const useSignInSettingsForm = (enabled = true) => {
  const [saved, setSaved] = useState<SignInSettings | null>(null);
  const [value, setValue] = useState<SignInChoice>({ serviceSignIn: false, admins: false, authenticatorFor: 'nobody' });
  const [loadError, setLoadError] = useState<string | null>(null);

  useEffect(() => {
    if (!enabled) return;
    let current = true;
    getSignInSettings().then((settings) => {
      if (!current) return;
      setSaved(settings);
      setValue(choiceOf(settings));
    }, (err) => { if (current) setLoadError((err as Error).message); });
    return () => { current = false; };
  }, [enabled]);

  const changed = saved !== null && (value.serviceSignIn !== saved.serviceSignIn || value.admins !== saved.serviceSignInAdmins || value.authenticatorFor !== saved.authenticatorRequiredFor);

  // Saves the choice; a failure is thrown to the page, which reports it.
  const save = useCallback(async () => {
    const settings = await saveSignInSettings(value.serviceSignIn, value.admins, value.authenticatorFor);
    setSaved(settings);
    setValue(choiceOf(settings));
  }, [value]);
  const reset = useCallback(() => {
    if (saved) setValue(choiceOf(saved));
  }, [saved]);

  return { saved, value, setValue, loadError, changed, save, reset };
};

/** The Sign-in card; its changes are saved by the page's save bar. */
export const SignInSettingsCard = ({ form, disabled }: { form: SignInSettingsForm; disabled: boolean }) => {
  const { isAdministrator } = useAuth();
  const { saved, value, setValue, loadError } = form;
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faRightToBracket} className="size-5 text-primary" />
          </div>
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Sign-in</CardTitle>
            <CardDescription>How users and administrators sign in to MUM</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        {loadError ? (
          <p className="text-sm text-destructive">Failed to load sign-in settings: {loadError}</p>
        ) : saved === null ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading sign-in settings...</div>
        ) : (
          <SignInSettingsFields value={value} saved={saved} disabled={disabled} isAdministrator={isAdministrator} onChange={setValue} />
        )}
      </CardContent>
    </Card>
  );
};

export default SignInSettingsCard;
