import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCheck, faChevronDown, faRotate } from '@fortawesome/free-solid-svg-icons'
import { ISSUE_PROGRESS, issueCloseLabel, type ThreadIssue, type IssueStatus, type IssueProgress, type IssueCloseReason } from '../../lib/issues'
import { ISSUE_CLOSE_ICONS, ISSUE_PROGRESS_ICONS } from './issueIcons'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'

type IssueStatusButtonsProps = {
  issue: ThreadIssue
  busy: boolean
  onChange: (status: Exclude<IssueStatus, 'duplicate'>, progress?: IssueProgress) => Promise<void>
  onProgress: (progress: IssueProgress) => Promise<void>
  onDuplicate: () => void
}

/**
 * The buttons that close or reopen the issue. The reporter gets one button; people
 * who manage issues pick a closure reason, a progress or a reopen progress from a menu.
 * Only statuses the server says the person may set are offered.
 */
export function IssueStatusButtons({ issue, busy, onChange, onProgress, onDuplicate }: IssueStatusButtonsProps) {
  const { can } = issue
  const [reopenProgress, setReopenProgress] = useState<IssueProgress>('backlog')
  const [closeReason, setCloseReason] = useState<IssueCloseReason | null>(null)
  const open = issue.status === 'open'
  const closes = open && can.statuses.includes('fixed')
  const reopens = !open && can.statuses.includes('open')
  return (
    <>
      {closes && !can.change_progress ? (
        <Button variant="outline" disabled={busy} onClick={() => void onChange('fixed')}>
          <FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.fixed} className="text-purple-500" />
          Close issue
        </Button>
      ) : reopens && !can.change_progress ? (
        <Button variant="outline" disabled={busy} onClick={() => void onChange('open')}>
          <FontAwesomeIcon icon={faRotate} className="text-status-success" />
          Reopen issue
        </Button>
      ) : closes ? <div className="flex">
        <Button variant="outline" className="rounded-r-none" disabled={busy} onClick={() => closeReason === 'duplicate' && can.close_as_duplicate ? onDuplicate() : void onChange(closeReason === 'not_planned' && can.statuses.includes('not_planned') ? 'not_planned' : 'fixed')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS[closeReason ?? 'fixed']} className={closeReason === null || closeReason === 'fixed' ? 'text-purple-500' : 'text-muted-foreground'} />{issueCloseLabel(closeReason)}</Button>
        {can.statuses.includes('not_planned') || can.close_as_duplicate ? <DropdownMenu>
          <DropdownMenuTrigger asChild><Button variant="outline" size="icon" className="rounded-l-none border-l-0" disabled={busy} aria-label="Choose closure reason"><FontAwesomeIcon icon={faChevronDown} /></Button></DropdownMenuTrigger>
          <DropdownMenuContent align="end" side="top">
            {can.change_progress ? <>{(Object.keys(ISSUE_PROGRESS) as IssueProgress[]).map(progress => <DropdownMenuItem key={progress} className={issue.progress === progress ? "data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" : undefined} disabled={busy || issue.progress === progress} onSelect={() => void onProgress(progress)}><FontAwesomeIcon icon={ISSUE_PROGRESS_ICONS[progress]} className="text-status-success" />{ISSUE_PROGRESS[progress]}</DropdownMenuItem>)}<DropdownMenuSeparator /></> : null}
            <DropdownMenuLabel>Close issue as</DropdownMenuLabel>
            <DropdownMenuItem onSelect={() => setCloseReason('fixed')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.fixed} className="text-purple-500" />Done{(closeReason === null || closeReason === 'fixed') ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem>
            {can.statuses.includes('not_planned') ? <DropdownMenuItem onSelect={() => setCloseReason('not_planned')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.not_planned} className="text-muted-foreground" />Not planned{closeReason === 'not_planned' ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem> : null}
            {can.close_as_duplicate ? <DropdownMenuItem onSelect={() => setCloseReason('duplicate')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.duplicate} className="text-muted-foreground" />Duplicate{closeReason === 'duplicate' ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem> : null}
          </DropdownMenuContent>
        </DropdownMenu> : null}
      </div> : reopens ? <div className="flex">
        <Button variant="outline" className="rounded-r-none" disabled={busy} onClick={() => void onChange('open', reopenProgress)}><FontAwesomeIcon icon={faRotate} className="text-status-success" />{reopenProgress === 'backlog' ? 'Reopen issue' : `Reopen as ${ISSUE_PROGRESS[reopenProgress]}`}</Button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild><Button variant="outline" size="icon" className="rounded-l-none border-l-0" disabled={busy} aria-label="Choose reopen status"><FontAwesomeIcon icon={faChevronDown} /></Button></DropdownMenuTrigger>
          <DropdownMenuContent align="end" side="top"><DropdownMenuLabel>Reopen issue as</DropdownMenuLabel>
            {(Object.keys(ISSUE_PROGRESS) as IssueProgress[]).map(progress => <DropdownMenuItem key={progress} onSelect={() => setReopenProgress(progress)}><FontAwesomeIcon icon={ISSUE_PROGRESS_ICONS[progress]} className="text-status-success" />{ISSUE_PROGRESS[progress]}{reopenProgress === progress ? <FontAwesomeIcon icon={faCheck} className="ml-auto" /> : null}</DropdownMenuItem>)}
            {can.statuses.some(status => status !== 'open') ? <><DropdownMenuSeparator />
              <DropdownMenuItem className="data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" disabled={busy || !can.statuses.includes('fixed')} onSelect={() => void onChange('fixed')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.fixed} className="text-purple-500" />Done</DropdownMenuItem>
              <DropdownMenuItem className="data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" disabled={busy || !can.statuses.includes('not_planned')} onSelect={() => void onChange('not_planned')}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.not_planned} className="text-muted-foreground" />Not planned</DropdownMenuItem>
              <DropdownMenuItem className="data-disabled:pointer-events-auto data-disabled:cursor-not-allowed" disabled={busy || !can.close_as_duplicate} onSelect={() => onDuplicate()}><FontAwesomeIcon icon={ISSUE_CLOSE_ICONS.duplicate} className="text-muted-foreground" />Duplicate</DropdownMenuItem>
            </> : null}
          </DropdownMenuContent>
        </DropdownMenu>
      </div> : null}
    </>
  )
}
