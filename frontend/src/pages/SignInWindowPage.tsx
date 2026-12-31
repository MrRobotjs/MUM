import { useEffect, useState } from 'react';
import { faCircleCheck, faCircleXmark } from '@fortawesome/free-solid-svg-icons';
import { SignInOutcome } from '../components/SignInQuestion';
import { Button } from '../components/ui/button';
import { Card, CardContent } from '../components/ui/card';
import { announceSignIn } from '../lib/signInWindow';

/** Where a sign-in window ends. It closes by itself; the rest is for browsers that keep it open. */
export function SignInWindowPage() {
  const [search] = useState(() => new URLSearchParams(window.location.search));
  const service = search.get('service') === 'discord' ? 'discord' : 'plex';
  const invite = search.get('invite');
  const failed = search.get('result') === 'failed';
  const name = service === 'discord' ? 'Discord' : 'Plex';

  useEffect(() => {
    announceSignIn(service);
    window.close();
  }, [service]);

  const page = invite ? 'the invite' : 'the page you came from';
  return (
    <main className="flex min-h-dvh items-center justify-center bg-muted/30 p-4">
      <Card className="w-full max-w-md rounded-2xl shadow-2xl"><CardContent>
        <SignInOutcome icon={failed ? faCircleXmark : faCircleCheck} tone={failed ? 'destructive' : 'success'} title={failed ? `${name} isn’t connected yet` : `${name} is connected`}
          actions={invite
            ? <Button asChild className="h-11"><a href={`/invite/${encodeURIComponent(invite)}`}>Back to the invite</a></Button>
            : <Button type="button" className="h-11" onClick={() => window.close()}>Close this window</Button>}>
          This window closes by itself. {failed ? `Go back to ${page} to see why.` : `You’re not done yet: go back to ${page} for the next step.`}
        </SignInOutcome>
      </CardContent></Card>
    </main>
  );
}
