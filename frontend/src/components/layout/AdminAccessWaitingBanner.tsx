import { Link } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faKey } from '@fortawesome/free-solid-svg-icons';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { useAuth } from '@/contexts/AuthContext';

// Shown to someone who holds an administrator role but has no MUM password
// yet: the role is theirs, and admin access starts once they set one.
export const AdminAccessWaitingBanner = () => {
  const { user } = useAuth();
  if (!user?.admin_access_waiting) return null;
  return (
    <Alert variant="info" className="mb-6">
      <FontAwesomeIcon icon={faKey} />
      <AlertTitle>Admin access starts when you set a password</AlertTitle>
      <AlertDescription className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <span>You've been given an administrator role. Add a MUM username and password to start using it.</span>
        <Button asChild size="sm" className="shrink-0">
          <Link to="/account">Set password</Link>
        </Button>
      </AlertDescription>
    </Alert>
  );
};
