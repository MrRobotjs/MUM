import { useState } from 'react'
import useSWR from 'swr'
import { useAlerts } from '../../contexts/AlertContext'
import { CardActions } from '../common/CardActions'
import { SwitchRow } from '../common/SwitchRow'
import { RequestLimitsFields } from '../discover/RequestLimitsFields'
import { SettingHeader, SettingNotice } from './AccountSettings'
import { Button } from '../ui/button'
import { Card, CardContent } from '../ui/card'
import { describeLimits, fetchUserLimits, inheritedLimits, limitsProblem, sameLimits, saveUserLimits, userLimitsPath, type RequestLimits, type UserLimits } from '../../lib/requestLimits'

const used = (u: UserLimits['used']) => `${u.movies} movie${u.movies === 1 ? '' : 's'}, ${u.seasons} season${u.seasons === 1 ? '' : 's'} and ${u.albums} album${u.albums === 1 ? '' : 's'}`

function LimitsEditor({ target, saved, done }: { target: string; saved: UserLimits; done: (changed: boolean) => Promise<unknown> }) {
  const { success, error } = useAlerts()
  const inherited = inheritedLimits(saved)
  const [custom, setCustom] = useState(saved.custom)
  const [values, setValues] = useState<RequestLimits>(saved.limits ?? inherited.limits)
  const [saving, setSaving] = useState(false)
  const changed = custom !== saved.custom || (custom && !sameLimits(values, saved.limits ?? inherited.limits))
  const problem = custom && changed ? limitsProblem(values) : null

  const save = async () => {
    setSaving(true)
    try {
      await saveUserLimits(target, saved.revision, custom, values)
      success(custom ? 'Their request limits were saved.' : saved.plan ? 'They use the limits of their plan again.' : 'They use the default request limits again.')
      await done(true)
    } catch (e) {
      error((e as Error).message)
      await done(false)
    } finally {
      setSaving(false)
    }
  }

  return (
    <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); if (changed && !problem && !saving) void save() }}>
      <SwitchRow id={`user-limits-${target}-custom`} label="Own limits" hint={custom ? `These replace the ${saved.plan ? 'limits of their plan' : 'default limits'} for this person.` : `Uses ${saved.plan ? `the limits of ${saved.plan.name}` : 'the default'}: ${describeLimits(inherited.limits)}.`}
        checked={custom} onChange={setCustom} />
      {custom ? <RequestLimitsFields id={`user-limits-${target}`} values={values} onChange={setValues} /> : null}
      {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
      <CardActions><Button type="submit" disabled={!changed || saving || problem !== null}>{saving ? 'Saving…' : 'Save limits'}</Button></CardActions>
    </form>
  )
}

/** A person's request limits on their user page: the default, their plan's or their own. */
export function UserRequestLimitsCard({ target, editable }: { target: string; editable: boolean }) {
  const { data, error, isLoading, mutate } = useSWR(userLimitsPath(target), () => fetchUserLimits(target))
  const [open, setOpen] = useState(false)
  const summary = data
    ? data.exempt ? 'No limits (administrator)' : data.limits ? describeLimits(data.limits) : `${inheritedLimits(data).from} · ${describeLimits(inheritedLimits(data).limits)}`
    : isLoading ? 'Loading…' : 'Unavailable'
  const done = async (changed: boolean) => {
    if (changed) setOpen(false)
    await mutate()
  }
  return (
    <Card>
      <SettingHeader title="Request limits" summary={summary}
        info={<><p>How many movies, seasons and albums this person may request. Declined requests don’t count, and administrators have no limits.</p>{data ? <p>Requested in the limit periods: {used(data.used)}.</p> : null}</>}
        action={data && !data.exempt && editable ? <Button type="button" variant="outline" size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Cancel' : 'Change'}</Button> : null} />
      {(open && data && !data.exempt) || error ? (
        <CardContent>
          {open && data && !data.exempt ? <LimitsEditor key={data.revision} target={target} saved={data} done={done} /> : null}
          <SettingNotice notice={error ? { text: (error as Error).message, error: true } : null} busy={isLoading} onRetry={() => void mutate()} />
        </CardContent>
      ) : null}
    </Card>
  )
}
