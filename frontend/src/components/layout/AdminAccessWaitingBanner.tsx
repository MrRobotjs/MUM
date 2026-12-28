import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faKey, faMobileScreen } from '@fortawesome/free-solid-svg-icons';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { useAuth } from '@/contexts/AuthContext';

// Shown to someone whose admin access waits for something they do themselves:
// setting up the authenticator app this MUM asks for, or a MUM password.
export const AdminAccessWaitingBanner = () => {
  const { user } = useAuth();
  if (!user?.admin_access_paused && !user?.admin_access_waiting) return null;
  const paused = user.admin_access_paused === true;
  return (
    <Alert variant="info" className="mb-6">
      <FontAwesomeIcon icon={paused ? faMobileScreen : faKey} />
      <AlertTitle>{paused ? 'Set up an authenticator app to manage MUM' : 'Admin access starts when you set a password'}</AlertTitle>
      <AlertDescription className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <span>{paused
          ? 'This MUM requires one for your account. Your admin permissions are paused until you set it up. It takes about a minute.'
          : "You've been given an administrator role. Add a MUM username and password to start using it."}</span>
        <Button asChild size="sm" className="shrink-0">
          <Link to="/account" search={{ tab: 'credentials' }}>{paused ? 'Set it up' : 'Set password'}</Link>
        </Button>
      </AlertDescription>
    </Alert>
  );
};
