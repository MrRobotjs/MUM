import type { DiscoverRequestState } from '../../lib/discover'
import { describeRequestedSeasons, type RequestableTitle } from '../../lib/requests'
import { requestSteps, type RequestStep } from '../../lib/requestStage'
import { cn } from '@/lib/utils'
import { StepIcon, StepLine, statusAbout } from './StatusBadges'

/** One step under its circle, joined to the step before; the first also says who asked and for which seasons. */
const Step = ({ step, first, notes }: { step: RequestStep; first: boolean; notes: string[] }) => (
  <li aria-current={step.state === 'current' ? 'step' : undefined} title={step.state === 'current' ? statusAbout(step.stage) : undefined}
    className="relative min-w-0 text-center text-xs leading-tight sm:text-sm sm:leading-tight">
    {first ? null : <StepLine reached={step.reached} className="absolute top-3.25 right-[calc(50%+1.25rem)] left-[calc(-50%+1.25rem)]" />}
    <span className="mb-1.5 flex justify-center"><StepIcon step={step} /></span>
    <span className={cn('block', step.state === 'current' ? 'font-bold' : step.state === 'done' ? 'font-medium' : 'text-muted-foreground')}>{step.label}</span>
    {step.state === 'done' ? <span className="sr-only">, done</span> : null}
    {notes.map((note) => <span key={note} className="mt-0.5 block text-xs text-muted-foreground">{note}</span>)}
  </li>
)

const Steps = ({ request, label, isShow }: { request: DiscoverRequestState; label?: string; isShow: boolean }) => {
  // Someone else's request doesn't say whose it is.
  const who = request.mine ? 'by you' : request.following ? 'you’re following' : null
  const seasons = isShow ? describeRequestedSeasons(request.seasons) : null
  const notes = [who, seasons].filter((note) => note !== null)
  return (
    <div className="flex flex-col gap-2.5 sm:flex-row sm:items-center sm:gap-4">
      {label ? <p className="shrink-0 text-center text-sm font-semibold sm:w-18 sm:text-left">{label}</p> : null}
      <ol aria-label={label ? `${label} request progress` : 'Request progress'} className="grid min-w-0 flex-1 grid-cols-4">
        {requestSteps(request).map((step, i) => <Step key={i} step={step} first={i === 0} notes={i === 0 ? notes : []} />)}
      </ol>
    </div>
  )
}

/** How far a title's open request is, along the bottom of its header card. A 4K request has its own row. */
export const RequestTracker = ({ title }: { title: RequestableTitle }) => {
  if (!title.request && !title.request_4k) return null
  const isShow = title.media_type === 'tv'
  return (
    <div className="relative space-y-4 border-t bg-surface px-2 py-4 sm:px-8">
      {title.request ? <Steps request={title.request} label={title.request_4k ? 'Standard' : undefined} isShow={isShow} /> : null}
      {title.request_4k ? <Steps request={title.request_4k} label="4K" isShow={isShow} /> : null}
    </div>
  )
}
