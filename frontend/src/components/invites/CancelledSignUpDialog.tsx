import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { faChevronRight, faCircleCheck, faCircleInfo, faEnvelope, faServer, faTicket, faTicketSimple, faUser } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import type { cancelledSignUp } from '../../lib/cancelledSignUp';
import { Button } from '../ui/button';
import { ResponsiveDialog } from '../ui/responsive-dialog';

function Detail({ icon, label, value }: { icon: IconDefinition; label: string; value: string }) {
  return <div className="flex items-center justify-between gap-3 py-3">
    <dt className="flex min-w-0 items-center gap-3 text-muted-foreground [overflow-wrap:anywhere]">
      <FontAwesomeIcon icon={icon} className="w-4 shrink-0" />{label}
    </dt>
    <dd className="max-w-[55%] text-right font-medium [overflow-wrap:anywhere]">{value}</dd>
  </div>;
}

type Props = { summary: ReturnType<typeof cancelledSignUp>; error: string | null; onClose: () => void };

export function CancelledSignUpDialog({ summary, error, onClose }: Props) {
  const single = summary?.results.length === 1 ? summary.results[0] : null;
  const description = !summary ? 'Sign-up details' : !summary.stoppedEarly
    ? 'This sign-up no longer counts toward the invite limit.'
    : single?.plex ? 'This sign-up ended before MUM sent a Plex invitation.'
    : 'This sign-up ended before MUM requested server access.';

  return <ResponsiveDialog open onOpenChange={open => { if (!open) onClose(); }} size="md" icon={faTicket}
    title="Sign-up cancelled" description={description} footer={<Button onClick={onClose}>Close</Button>}>
    {!summary ? <p role="status">{error || 'Loading sign-up details…'}</p> :
      <div className="space-y-4 text-sm">
        <dl className="divide-y rounded-lg border bg-surface px-4">
          <Detail icon={faUser} label="Account" value={summary.account || 'Not recorded'} />
          {single ? <>
            <Detail icon={faServer} label="Server" value={single.name} />
            <Detail icon={faEnvelope} label={summary.stoppedEarly ? (single.plex ? 'Plex invitation' : 'Access request') : 'Server access'} value={single.result} />
          </> : summary.results.map(server =>
            <Detail key={server.id} icon={faServer} label={server.name} value={server.result} />)}
          <Detail icon={faTicketSimple} label="Counts toward invite limit" value="No" />
        </dl>
        <div className="flex items-start gap-3 rounded-lg border border-primary/25 bg-primary/[6%] p-4">
          <FontAwesomeIcon icon={summary.stoppedEarly ? faCircleCheck : faCircleInfo} className="mt-1 text-primary" />
          {summary.stoppedEarly ? <div>
            <div className="font-semibold">No further action needed</div>
            <p className="mt-1 text-muted-foreground [overflow-wrap:anywhere]">If {summary.account || 'the person'} still wants access, they can try again with an active invite.</p>
          </div> : <div>
            <div className="font-semibold">Check access before trying again</div>
            <p className="mt-1 text-muted-foreground">A request may have reached the server. Check {single?.plex ? 'Manage Library Access in Plex' : 'the listed servers'} for existing access or pending invitations before sending another invite.</p>
          </div>}
        </div>
        <details className="group text-muted-foreground">
          <summary className="cursor-pointer list-none"><FontAwesomeIcon icon={faChevronRight} className="mr-2 w-3 group-open:rotate-90" />Technical details</summary>
          <p className="mt-2">{summary.stoppedEarly ? 'MUM stopped before requesting server access.' : 'These results reflect the last check. A delayed request can still change access.'} Cancelling the sign-up released the reserved spot and kept the sign-up history.</p>
        </details>
      </div>}
  </ResponsiveDialog>;
}
