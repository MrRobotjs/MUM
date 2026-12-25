/** A request's status as the server keeps it. */
export type RequestStatus = 'pending' | 'approved' | 'declined' | 'processing' | 'failed' | 'completed'

const DOWNLOAD_STAGES = ['downloading', 'downloaded'] as const
/** How far the Arr app is with an approved request. */
export type DownloadStage = typeof DOWNLOAD_STAGES[number]

export function parseDownloadStage(value: unknown): DownloadStage | null {
  if (value === null || value === undefined) return null
  const stage = DOWNLOAD_STAGES.find((s) => s === value)
  if (!stage) throw Error('Invalid download stage')
  return stage
}

/** Where a request stands, as every page shows it. */
export type RequestStage = OpenStage | 'available' | 'declined' | 'failed'
/** The stages of a request nobody has turned down and that isn't available yet, in order. */
export type OpenStage = 'pending' | 'approved' | 'searching' | 'downloading' | 'almost_ready'

export const REQUEST_STAGE_LABELS: Record<RequestStage, string> = {
  pending: 'Pending', approved: 'Approved', searching: 'Searching', downloading: 'Downloading', almost_ready: 'Almost ready', available: 'Available', declined: 'Declined', failed: 'Failed',
}

/** What each stage means, for someone waiting for the title. */
export const REQUEST_STAGE_ABOUT: Record<OpenStage, string> = {
  pending: 'Waiting for approval.',
  approved: 'Approved. It will be sent for download shortly.',
  searching: 'Approved. Looking for a download; nothing found yet.',
  downloading: 'Found and downloading now.',
  almost_ready: 'Downloaded. Waiting for it to show up on the media server.',
}

/** The stage to show for a request. The server's processing means the Arr app has it. */
export function requestStage(request: { status: 'pending' | 'approved' | 'processing'; download_stage: DownloadStage | null }): OpenStage
export function requestStage(request: { status: RequestStatus; download_stage: DownloadStage | null }): RequestStage
export function requestStage({ status, download_stage }: { status: RequestStatus; download_stage: DownloadStage | null }): RequestStage {
  switch (status) {
    case 'processing': return download_stage === 'downloaded' ? 'almost_ready' : download_stage ?? 'searching'
    case 'completed': return 'available'
    default: return status
  }
}
