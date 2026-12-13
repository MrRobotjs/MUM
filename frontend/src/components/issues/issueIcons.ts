import { faCircleDot, faCircleHalfStroke, faCircleNotch } from '@fortawesome/free-solid-svg-icons'
import { faCircle, faCircleCheck, faCircleXmark } from '@fortawesome/free-regular-svg-icons'
import type { IssueProgress } from '../../lib/issues'

export const ISSUE_PROGRESS_ICONS = {
  open: faCircle,
  backlog: faCircleDot,
  todo: faCircleNotch,
  in_progress: faCircleHalfStroke,
  in_review: faCircleCheck,
} satisfies Record<IssueProgress, typeof faCircle>

export const ISSUE_CLOSE_ICONS = { fixed: faCircleCheck, wont_fix: faCircleXmark, duplicate: faCircleXmark }
