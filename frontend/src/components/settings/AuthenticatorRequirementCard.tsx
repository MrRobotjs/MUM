import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faShieldHalved } from '@fortawesome/free-solid-svg-icons';
import { Link } from '@tanstack/react-router';
import type { AuthenticatorRequirement, SignInSettings } from '../../lib/serviceSignIn';
import { useAuth } from '../../contexts/AuthContext';
import { Alert, AlertDescription } from '../ui/alert';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../ui/card';
import { Label } from '../ui/label';
import { RadioGroup, RadioGroupItem } from '../ui/radio-group';
import type { SignInSettingsForm } from './SignInSettingsCard';

const choices: { value: AuthenticatorRequirement; label: string; description: string }[] = [
  { value: 'nobody', label: 'Nobody', description: 'Everyone can still turn it on for themselves.' },
  { value: 'administrators', label: 'Administrators', description: 'The owner and everyone with the Administrator permission.' },
  { value: 'admin_roles', label: 'Anyone with an admin role', description: 'Also people who only manage requests, users or other parts of MUM.' },
  { value: 'everyone', label: 'Everyone', description: 'Every account, including people who only use a media server login.' },
];

/** How many people a choice asks to set one up, or null for Nobody. */
export function missingText(choice: AuthenticatorRequirement, missing: SignInSettings['authenticatorsMissing']): string | null {
  if (choice === 'nobody') return null;
  const count = missing[choice];
  if (count === 0) return 'Everyone this applies to has set one up.';
  const who = choice === 'administrators' ? (count === 1 ? 'administrator' : 'administrators') : count === 1 ? 'person' : 'people';
  return `${count} ${who} ${count === 1 ? 'hasn’t' : 'haven’t'} set one up yet. They’re asked to at their next sign-in, and can’t manage anything until then.`;
}

export const AuthenticatorRequirementFields = ({ value, saved, disabled, isOwner, onChange }: { value: AuthenticatorRequirement; saved: SignInSettings; disabled: boolean; isOwner: boolean; onChange: (value: AuthenticatorRequirement) => void }) => {
  const text = missingText(value, saved.authenticatorsMissing);
  return (
    <div className="space-y-4">
      {!isOwner ? <p className="text-xs text-status-warning">Only the owner can change this.</p> : !saved.ownAuthenticator && (
        <Alert>
          <AlertDescription>
            <p>To choose anyone here, <Link to="/account" search={{ tab: 'credentials' }} className="font-medium text-primary underline-offset-4 hover:underline">set up your own authenticator app</Link> first.</p>
          </AlertDescription>
        </Alert>
      )}
      <RadioGroup aria-label="Who has to use an authenticator app" value={value} disabled={disabled || !isOwner} onValueChange={(next) => onChange(next as AuthenticatorRequirement)}>
        {choices.map((choice) => {
          const id = `authenticator_${choice.value}`;
          return (
            <div key={choice.value} className="flex items-start gap-3">
              <RadioGroupItem id={id} value={choice.value} aria-describedby={`${id}_about`} className="mt-0.5" disabled={disabled || !isOwner || (!saved.ownAuthenticator && choice.value !== 'nobody' && choice.value !== saved.authenticatorRequiredFor)} />
              <div className="space-y-1">
                <Label htmlFor={id} className="cursor-pointer">{choice.label}</Label>
                <p id={`${id}_about`} className="text-xs text-muted-foreground">{choice.description}</p>
              </div>
            </div>
          );
        })}
      </RadioGroup>
      {text && <Alert variant={saved.authenticatorsMissing[value as Exclude<AuthenticatorRequirement, 'nobody'>] ? 'warning' : 'default'}><AlertDescription>{text}</AlertDescription></Alert>}
    </div>
  );
};

/** Who has to use an authenticator app. Part of the sign-in settings, saved by the page's save bar. */
export const AuthenticatorRequirementCard = ({ form, disabled }: { form: SignInSettingsForm; disabled: boolean }) => {
  const { isOwner } = useAuth();
  const { saved, value, setValue } = form;
  // While loading, or when that failed, the Sign-in card above says so.
  if (!saved) return null;
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faShieldHalved} className="size-5 text-primary" />
          </div>
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Authenticator app</CardTitle>
            <CardDescription>Who has to use one</CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent>
        <AuthenticatorRequirementFields value={value.authenticatorFor} saved={saved} disabled={disabled} isOwner={isOwner} onChange={(authenticatorFor) => setValue({ ...value, authenticatorFor })} />
      </CardContent>
    </Card>
  );
};
