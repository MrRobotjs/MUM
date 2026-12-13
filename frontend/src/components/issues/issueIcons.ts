import { faCircleDot, faCircleHalfStroke, faCircleNotch } from '@fortawesome/free-solid-svg-icons'
import { faCircleCheck, faCircleXmark } from '@fortawesome/free-regular-svg-icons'
import type { IssueProgress } from '../../lib/issues'

export const ISSUE_PROGRESS_ICONS = {
  backlog: faCircleDot,
  todo: faCircleNotch,
  in_progress: faCircleHalfStroke,
  in_review: faCircleCheck,
} satisfies Record<IssueProgress, typeof faCircleCheck>

export const ISSUE_CLOSE_ICONS = { fixed: faCircleCheck, not_planned: faCircleXmark, duplicate: faCircleXmark }
