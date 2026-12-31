import { useState, type FormEvent, type ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faArrowRight, faCheck, faCircleCheck, faExternalLinkAlt, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons';
import { faDiscord } from '@fortawesome/free-brands-svg-icons';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { cn } from '@/lib/utils';
import { ServiceIcon } from '../services/ServiceIcon';
import { accessName, afterDiscord, inviteNotice, serviceName } from '../../lib/inviteSteps';
import type { WizardState } from '../../lib/invitationWizardTypes';

const DISCORD_BUTTON = 'w-full h-12 bg-[#5865F2] text-white hover:bg-[#4752C4]';
const PLEX_BUTTON = 'w-full h-auto min-h-12 whitespace-normal bg-[#e5a00d] text-black hover:bg-[#cc8f0a]';

/** Says that they aren't done, and what is left. */
export function AccessNotice({ state }: { state: WizardState }) {
  const { title, text } = inviteNotice(state);
  return (
    <Alert variant="warning" role="status" className="mb-6">
      <FontAwesomeIcon icon={faTriangleExclamation} />
      <AlertTitle className="line-clamp-none text-base font-semibold">{title}</AlertTitle>
      <AlertDescription>{text}</AlertDescription>
    </Alert>
  );
}

export type InviteStep = {
  id: string;
  name: string;
  /** Where it stands, in words. */
  status: string;
  completed: boolean;
  /** The step on the page, which can be one they went back to. */
  isActive: boolean;
  /** The step to do now. */
  isNext: boolean;
  onSelect?: () => void;
  icon: ReactNode;
};

/** The steps of the invite. Those that are done can be opened again. */
export function InviteStepList({ steps }: { steps: InviteStep[] }) {
  return (
    <ol aria-label="Steps" className={cn('mb-6 grid gap-2 sm:gap-3', steps.length > 1 && 'sm:grid-cols-2', steps.length % 3 === 0 && 'md:grid-cols-3', steps.length === 4 && 'md:grid-cols-4')}>
      {steps.map((step) => {
        const now = step.isNext && !step.completed;
        return (
          <li key={step.id} className="flex min-w-0">
            <button type="button" onClick={step.onSelect} disabled={!step.onSelect} aria-current={step.isActive ? 'step' : undefined}
              className={cn('flex min-w-0 flex-1 items-center gap-3 rounded-lg border px-3.5 py-3 text-left transition-colors',
                step.completed ? 'border-primary/30 bg-primary/10' : now ? 'border-amber-300/60 bg-amber-50 dark:border-amber-500/40 dark:bg-amber-400/10' : 'bg-muted/50',
                step.isActive && step.completed && 'ring-2 ring-primary/40')}>
              <span aria-hidden className={cn('flex size-7 shrink-0 items-center justify-center rounded-full',
                step.completed ? 'bg-primary text-primary-foreground' : now ? 'bg-amber-100 text-amber-700 dark:bg-amber-500/20 dark:text-amber-400' : 'bg-muted text-muted-foreground')}>
                {step.completed ? <FontAwesomeIcon icon={faCheck} className="text-xs" /> : step.icon}
              </span>
              <span className="min-w-0">
                <span className="block text-sm font-semibold wrap-anywhere">{step.name}</span>
                <span className={cn('block text-xs', step.completed ? 'text-primary dark:text-blue-400' : now ? 'text-amber-700 dark:text-amber-400' : 'text-muted-foreground')}>
                  {step.status}
                </span>
              </span>
            </button>
          </li>
        );
      })}
    </ol>
  );
}

/** One step, with what it is and why. */
export function InviteStepCard({ icon, tone, title, text, children }: { icon: ReactNode; tone: string; title: string; text: ReactNode; children: ReactNode }) {
  return (
    <section className="rounded-lg border bg-muted/50 p-4 sm:p-6">
      <div className="mb-5 flex items-center gap-3">
        <span aria-hidden className={cn('flex size-11 shrink-0 items-center justify-center rounded-full text-lg', tone)}>{icon}</span>
        <div className="min-w-0">
          <h2 className="text-xl font-semibold wrap-anywhere">{title}</h2>
          <p className="text-sm text-muted-foreground">{text}</p>
        </div>
      </div>
      {children}
    </section>
  );
}

const Problem = ({ children }: { children: ReactNode }) => (
  <Alert variant="destructive" className="mb-5"><FontAwesomeIcon icon={faTriangleExclamation} /><AlertDescription>{children}</AlertDescription></Alert>
);

const HowItGoes = ({ items }: { items: string[] }) => (
  <ol className="mb-5 list-decimal space-y-2 pl-5 text-sm marker:font-semibold marker:text-muted-foreground">
    {items.map((item) => <li key={item} className="pl-1">{item}</li>)}
  </ol>
);

/** While the other window is open: what to do there, and a way to open it again. */
const Waiting = ({ service, onAgain }: { service: string; onAgain: () => void }) => (
  <div className="mt-3 text-center text-sm text-muted-foreground" role="status">
    Finish in the {service} window. It closes by itself.{' '}
    <button type="button" onClick={onAgain} className="cursor-pointer font-medium text-primary hover:underline dark:text-blue-400">Open it again</button>
  </div>
);

const ConnectDiscordButton = ({ waiting, children, onConnect }: { waiting: boolean; children: ReactNode; onConnect: () => void }) => (
  <>
    <Button type="button" onClick={onConnect} disabled={waiting} className={DISCORD_BUTTON}>
      {waiting ? <Spinner className="size-4" /> : <FontAwesomeIcon icon={faDiscord} />}
      {waiting ? 'Waiting for Discord…' : children}
    </Button>
    {waiting ? <Waiting service="Discord" onAgain={onConnect} /> : null}
  </>
);

const Part = ({ number, on, title, text, children }: { number: number; on: boolean; title: string; text: ReactNode; children?: ReactNode }) => (
  <li className="flex gap-3.5">
    <span aria-hidden className={cn('flex size-8 shrink-0 items-center justify-center rounded-full text-sm font-bold', on ? 'bg-[#5865F2] text-white' : 'bg-muted text-muted-foreground')}>{number}</span>
    <div className="min-w-0 flex-1">
      <h3 className={cn('font-semibold', !on && 'text-muted-foreground')}>{title}</h3>
      <p className="text-sm text-muted-foreground">{text}</p>
      {children ? <div className="mt-3">{children}</div> : null}
    </div>
  </li>
);

const LinkButton = ({ onClick, children }: { onClick: () => void; children: ReactNode }) => (
  <button type="button" onClick={onClick} className="cursor-pointer font-medium text-primary hover:underline dark:text-blue-400">{children}</button>
);

type ConnectDiscordProps = {
  state: WizardState;
  waiting: boolean;
  /** They opened the invite link to the Discord server. */
  joined: boolean;
  onJoined: (joined: boolean) => void;
  onConnect: () => void;
};

/** Connecting Discord: one button, or joining the Discord server by hand first. */
export function ConnectDiscord({ state, waiting, joined, onJoined, onConnect }: ConnectDiscordProps) {
  const { requires_guild: needsServer, adds_members: added, invite_url: link, guild_error: problem } = state.discord;
  const next = afterDiscord(state);
  const icon = <FontAwesomeIcon icon={faDiscord} />, tone = 'bg-[#5865F2] text-white';
  const shown = problem && !waiting ? <Problem>{problem}</Problem> : null;

  if (needsServer && !added && link) {
    return (
      <InviteStepCard icon={icon} tone={tone} title={joined ? 'Joined the Discord server?' : 'Connect Discord'}
        text={joined ? 'You’re not done yet. MUM still has to check that you’re a member.' : 'This invite needs you to be in our Discord server.'}>
        {shown}
        <ol className="space-y-6">
          {joined ? (
            <Part number={1} on={false} title="Join the Discord server" text={<>Didn’t work? <LinkButton onClick={() => { onJoined(false); }}>Go back to joining</LinkButton></>} />
          ) : (
            <Part number={1} on title="Join the Discord server" text="Discord opens in a new tab. Keep this page open and come back to it after joining.">
              <Button asChild className={DISCORD_BUTTON}>
                <a href={link} target="_blank" rel="noopener noreferrer" onClick={() => onJoined(true)}><FontAwesomeIcon icon={faDiscord} />Join the Discord server<FontAwesomeIcon icon={faExternalLinkAlt} className="text-xs" /></a>
              </Button>
            </Part>
          )}
          {joined ? (
            <Part number={2} on title="Confirm it’s you" text="Sign in with the same Discord account you joined with.">
              <ConnectDiscordButton waiting={waiting} onConnect={onConnect}>I’ve joined, continue</ConnectDiscordButton>
            </Part>
          ) : (
            <Part number={2} on={false} title="Come back here and continue" text={<>The next button appears after you press Join. Already a member? <LinkButton onClick={() => onJoined(true)}>Skip to this step</LinkButton></>} />
          )}
        </ol>
      </InviteStepCard>
    );
  }

  const steps = ['You sign in with Discord and approve.', ...(needsServer && added ? ['You’re added to our Discord server for you.'] : []), `You come straight back here to ${next}.`];
  return (
    <InviteStepCard icon={icon} tone={tone} title="Connect Discord"
      text={!needsServer ? 'This invite asks for your Discord account.' : added ? 'Joining the Discord server is part of this invite.' : 'You need to be in our Discord server already. Ask the person who invited you if you’re not.'}>
      {shown}
      <HowItGoes items={steps} />
      <ConnectDiscordButton waiting={waiting} onConnect={onConnect}>Continue with Discord</ConnectDiscordButton>
    </InviteStepCard>
  );
}

/** Connecting Plex. finishes: it is the last step, so their access is set up right after it. */
export function ConnectPlex({ state, waiting, busy, finishes, onConnect, children }: { state: WizardState; waiting: boolean; busy: boolean; finishes: boolean; onConnect: () => void; children?: ReactNode }) {
  const connected = state.plex.authenticated;
  return (
    <InviteStepCard icon={<ServiceIcon serviceType="plex" className="size-5" />} tone="bg-[#e5a00d]/20" title={connected ? 'Plex is connected' : 'Connect Plex'}
      text={connected ? <>Signed in as <strong className="wrap-anywhere">{state.plex.user?.username}</strong>.</> : finishes ? 'This is the step that gives you access.' : 'Your libraries are shared with this Plex account.'}>
      {connected ? null : (
        <ul className="mb-5 list-disc space-y-2 pl-5 text-sm marker:text-muted-foreground">
          <li className="pl-1">Sign in with the Plex account you watch with.</li>
          <li className="pl-1">No Plex account? You can make a free one in the same window.</li>
        </ul>
      )}
      {children}
      <Button type="button" variant={connected ? 'outline' : 'default'} onClick={onConnect} disabled={waiting || busy} className={connected ? 'mt-2 w-full' : PLEX_BUTTON}>
        {waiting ? <Spinner className="size-4" /> : <ServiceIcon serviceType="plex" className={cn('size-4', !connected && 'text-black')} />}
        {waiting ? 'Waiting for Plex…' : connected ? 'Use a different Plex account' : finishes ? 'Connect Plex and get access' : 'Connect Plex'}
      </Button>
      {waiting ? <Waiting service="Plex" onAgain={onConnect} /> : null}
    </InviteStepCard>
  );
}

/** Tofa sends its own invitation by email: where should it go? */
export function TofaEmail({ email, onSave, children }: { email: string; onSave: (email: string) => void; children?: ReactNode }) {
  const [value, setValue] = useState(email);
  const [problem, setProblem] = useState<string | null>(null);
  const save = (event: FormEvent) => {
    event.preventDefault();
    try {
      onSave(value);
      setProblem(null);
    } catch (err) {
      setProblem((err as Error).message);
    }
  };
  return (
    <InviteStepCard icon={<ServiceIcon serviceType="tofa" className="size-5" />} tone="bg-primary/20" title="Where should Tofa send your invitation?"
      text="Tofa emails you its own invitation after you finish here. Open it to sign in or make a Tofa account.">
      {children}
      <form onSubmit={save} className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="tofa-email">Email</Label>
          <Input id="tofa-email" type="email" autoComplete="email" required value={value} onChange={(event) => setValue(event.target.value)}
            aria-invalid={problem ? true : undefined} aria-describedby={problem ? 'tofa-email-problem' : undefined} />
          {problem ? <p id="tofa-email-problem" role="alert" className="text-sm text-destructive">{problem}</p> : null}
        </div>
        <Button type="submit" className="h-12 w-full">{email ? 'Save email' : 'Continue'}</Button>
      </form>
    </InviteStepCard>
  );
}

/** Everything is filled in: one press sets up the access. */
export function GetAccess({ state, busy, problem, onFinish, onOtherPlex }: { state: WizardState; busy: boolean; problem: string | null; onFinish: () => void; onOtherPlex?: () => void }) {
  const tofa = state.servers.some((server) => server.service_type === 'TOFA');
  return (
    <InviteStepCard icon={<FontAwesomeIcon icon={problem && !busy ? faTriangleExclamation : faCircleCheck} />} tone={problem && !busy ? 'bg-amber-500/15 text-amber-700 dark:text-amber-400' : 'bg-primary/20 text-primary'} title={busy ? 'Setting up your access' : problem ? 'Your access isn’t ready yet' : tofa ? 'Ready to finish' : 'Every step is done'}
      text={busy ? 'This takes a few seconds. Keep this page open.' : problem ? 'Something went wrong while setting it up.' : tofa ? <>Press the button to set up your access. Tofa then emails its invitation to <strong className="wrap-anywhere">{state.tofa_email}</strong>.</> : 'Press the button to set up your access.'}>
      {problem ? <Problem>{problem}</Problem> : null}
      <Button type="button" onClick={onFinish} disabled={busy} className="h-auto min-h-12 w-full text-base whitespace-normal">
        {busy ? <Spinner className="size-4" /> : null}
        {busy ? 'Setting up your access…' : problem ? 'Try again' : `Get access to ${accessName(state.servers) ?? 'the servers'}`}
        {busy || problem ? null : <FontAwesomeIcon icon={faArrowRight} />}
      </Button>
      {problem && !busy && onOtherPlex && state.plex.authenticated ? <Button type="button" variant="outline" onClick={onOtherPlex} className="mt-3 w-full"><ServiceIcon serviceType="plex" className="size-4" />Use a different Plex account</Button> : null}
    </InviteStepCard>
  );
}

const openAddress = (server: { service_type: string; access_url?: string | null }) =>
  server.access_url || (server.service_type === 'PLEX' ? 'https://app.plex.tv' : null);

/** The invite is used: what they have now, and where to go. */
export function InviteDone({ servers, state, signIn }: { servers: WizardState['servers']; state: WizardState; signIn: string }) {
  const [only] = servers;
  const tofa = servers.filter((server) => server.service_type === 'TOFA');
  const single = servers.length === 1;
  const address = single ? openAddress(only) : null;
  const plan = state.invite.plan?.values.name;
  return (
    <div className="space-y-6">
      <div className="flex flex-col items-center gap-3 text-center">
        <span aria-hidden className="flex size-20 items-center justify-center rounded-full bg-green-500/15 text-4xl text-green-600 dark:text-green-400"><FontAwesomeIcon icon={faCircleCheck} /></span>
        <h1 className="text-3xl font-bold text-green-600 dark:text-green-400">{tofa.length ? 'Almost there' : 'You’re all set'}</h1>
        <p className="text-lg wrap-anywhere">
          {tofa.length === servers.length ? null : <>You now have access to {accessName(servers.filter((server) => server.service_type !== 'TOFA'))}{plan ? <> on the {plan} plan</> : null}. </>}
          {tofa.length ? <>Open the email from Tofa and accept its invitation{tofa.length === servers.length ? <> to get access to {accessName(tofa)}</> : null}.</> : 'There’s nothing left to do.'}
        </p>
      </div>
      {single ? null : (
        <ul className="space-y-2">
          {servers.map((server) => {
            const link = openAddress(server);
            return (
              <li key={server.id} className="flex items-center justify-between gap-3 rounded-lg border bg-surface p-3">
                <span className="flex min-w-0 items-center gap-3"><ServiceIcon serviceType={server.service_type.toLowerCase()} className="size-5 shrink-0" /><span className="min-w-0 font-medium wrap-anywhere">{server.name}</span></span>
                {link ? <Button asChild variant="outline" size="sm"><a href={link} target="_blank" rel="noreferrer">Open<FontAwesomeIcon icon={faExternalLinkAlt} className="text-xs" /></a></Button> : null}
              </li>
            );
          })}
        </ul>
      )}
      {address || state.discord.requires_guild ? (
        <div className="flex flex-col gap-3 sm:flex-row">
          {address ? <Button asChild className={cn('sm:flex-1', only.service_type === 'PLEX' ? PLEX_BUTTON : 'h-12')}><a href={address} target="_blank" rel="noreferrer"><ServiceIcon serviceType={only.service_type.toLowerCase()} className={cn('size-4', only.service_type === 'PLEX' ? 'text-black' : 'text-current')} />Open {serviceName(only.service_type)}</a></Button> : null}
          {state.discord.requires_guild ? <Button asChild variant="outline" className="h-12 sm:flex-1"><a href="https://discord.com/app" target="_blank" rel="noreferrer"><FontAwesomeIcon icon={faDiscord} />Open Discord</a></Button> : null}
        </div>
      ) : null}
      {signIn ? <p className="text-center text-sm text-muted-foreground">{signIn}</p> : null}
    </div>
  );
}
