import { useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useAlerts } from '../../contexts/AlertContext'
import { useRefreshIssues } from '../../hooks/useIssues'
import type { DiscoverDetails } from '../../lib/discover'
import { ISSUE_KINDS, ISSUE_MESSAGE_MAX, existingIssue, issueInputProblem, reportIssue, type IssueInput, type IssueKind } from '../../lib/issues'
import { appLinks } from '../../router/appLinks'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'

const WHOLE = 'whole'

/** Reports a problem with a title on a media server; opens the issue's thread once it's sent. */
export const ReportIssueDialog = ({ details, open, onOpenChange }: { details: DiscoverDetails; open: boolean; onOpenChange: (open: boolean) => void }) => {
  const { success, error: showError } = useAlerts()
  const navigate = useNavigate()
  const refresh = useRefreshIssues()
  const [kind, setKind] = useState<IssueKind>('video')
  const [season, setSeason] = useState(WHOLE)
  const [episode, setEpisode] = useState(WHOLE)
  const [message, setMessage] = useState('')
  const [sending, setSending] = useState(false)
  const show = details.media_type === 'tv'
  const chosenSeason = show ? details.seasons.find((s) => String(s.season_number) === season) : undefined

  const input: IssueInput = {
    media_type: details.media_type, tmdb_id: details.tmdb_id, kind, message,
    ...(details.media_type === 'tv' && details.tvdb_id ? { tvdb_id: details.tvdb_id } : {}),
    ...(chosenSeason ? { season: chosenSeason.season_number } : {}),
    ...(chosenSeason && episode !== WHOLE ? { episode: Number(episode) } : {}),
  }
  const problem = issueInputProblem(input)

  const close = () => {
    onOpenChange(false)
    setMessage('')
    setSeason(WHOLE)
    setEpisode(WHOLE)
  }

  const submit = async () => {
    setSending(true)
    try {
      const issue = await reportIssue(input)
      success('Problem reported. An administrator will reply here.')
      await refresh()
      close()
      void navigate(appLinks.issue(issue))
    } catch (e) {
      const mine = existingIssue(e)
      showError((e as Error).message)
      if (mine) {
        close()
        void navigate(appLinks.issue(mine))
      }
    } finally {
      setSending(false)
    }
  }

  return (
    <ResponsiveDialog open={open} onOpenChange={(next) => (next ? onOpenChange(true) : close())} size="md" title="Report a problem" description={details.title}
      footer={
        <>
          <Button variant="outline" onClick={close} disabled={sending}>Cancel</Button>
          <Button onClick={() => void submit()} disabled={sending || problem !== null}>{sending ? <Spinner className="size-4" /> : null}Report problem</Button>
        </>
      }>
      <div className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="issue-kind">What’s wrong</Label>
          <Select value={kind} onValueChange={(v) => setKind(v as IssueKind)}>
            <SelectTrigger id="issue-kind" className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>{(Object.keys(ISSUE_KINDS) as IssueKind[]).map((k) => <SelectItem key={k} value={k}>{ISSUE_KINDS[k]}</SelectItem>)}</SelectContent>
          </Select>
        </div>
        {show ? (
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="issue-season">Season</Label>
              <Select value={season} onValueChange={(v) => { setSeason(v); setEpisode(WHOLE) }}>
                <SelectTrigger id="issue-season" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value={WHOLE}>Whole show</SelectItem>
                  {details.seasons.map((s) => <SelectItem key={s.season_number} value={String(s.season_number)}>{s.name}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="issue-episode">Episode</Label>
              <Select value={episode} onValueChange={setEpisode} disabled={!chosenSeason || chosenSeason.episode_count === 0}>
                <SelectTrigger id="issue-episode" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value={WHOLE}>Whole season</SelectItem>
                  {Array.from({ length: Math.min(chosenSeason?.episode_count ?? 0, 500) }, (_, i) => <SelectItem key={i + 1} value={String(i + 1)}>Episode {i + 1}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
          </div>
        ) : null}
        <div className="space-y-2">
          <Label htmlFor="issue-message">Describe it</Label>
          <Textarea id="issue-message" rows={4} maxLength={ISSUE_MESSAGE_MAX} value={message} onChange={(e) => setMessage(e.target.value)}
            placeholder="For example: no sound after the first ten minutes" />
          <p className="text-xs text-muted-foreground">Only you and administrators see this report and its replies.</p>
        </div>
      </div>
    </ResponsiveDialog>
  )
}
