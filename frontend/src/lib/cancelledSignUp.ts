import type { PlexJobStep, PlexReviewJob } from './plexJobReview';
import type { ProvisioningReviewJob, ProvisioningReviewStep } from './provisioningReview';

export type SignUpJob = ProvisioningReviewJob | PlexReviewJob;
export type SignUpServer = { id: number; name: string; service_type: string };

function serverResult(step: ProvisioningReviewStep | PlexJobStep) {
  if ('stage' in step) {
    if (step.stage === 'pending' && step.resume_state === 'pending' &&
        !step.manual_resolution_required && ['pending', 'not_started'].includes(step.cleanup_state)) return 'Not sent';
    if (step.cleanup_state === 'disabled') return 'Disabled when checked';
    if (step.cleanup_state === 'absent') return 'Absent when checked';
    if (step.cleanup_state === 'manual') return 'Reviewed by an admin';
  } else if (step.plex && !step.plex.operation_in_progress && !step.plex.reconciliation_required) {
    if (step.plex.state === 'prepared') return 'Not sent';
    if (step.plex.state === 'cancelled') return 'Share removed';
  }
  return 'Check access';
}

export function cancelledSignUp(job: SignUpJob, servers: SignUpServer[], username?: string | null) {
  if (job.status !== 'cancelled' || job.reservation_held || job.review_in_progress) return null;
  const results = job.steps.map(step => {
    const server = servers.find(s => s.id === step.server_id);
    return {
      id: step.server_id, name: server?.name || `Server #${step.server_id}`,
      plex: server?.service_type === 'plex' || ('plex' in step && Boolean(step.plex)),
      account: 'remote_username' in step ? step.remote_username : undefined,
      result: serverResult(step),
    };
  });
  const stoppedEarly = results.every(s => s.result === 'Not sent') &&
    (!('plex_progress' in job) || (!job.plex_progress.operation_in_progress && !job.plex_progress.requires_review));
  const account = (results.length === 1 && results[0].account) || username || null;
  return { results, stoppedEarly, account };
}
