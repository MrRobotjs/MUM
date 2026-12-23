import { useState } from 'react'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faGaugeHigh } from '@fortawesome/free-solid-svg-icons'
import { useAlerts } from '../../contexts/AlertContext'
import { CardActions } from '../common/CardActions'
import { RequestLimitsFields } from './RequestLimitsFields'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Spinner } from '@/components/ui/spinner'
import { DEFAULT_LIMITS_PATH, fetchDefaultLimits, limitsProblem, sameLimits, saveDefaultLimits, type DefaultLimits, type RequestLimits } from '../../lib/requestLimits'

function LimitsForm({ saved, refresh }: { saved: DefaultLimits; refresh: () => Promise<unknown> }) {
  const { success, error } = useAlerts()
  const [values, setValues] = useState<RequestLimits>(saved)
  const [saving, setSaving] = useState(false)
  const changed = !sameLimits(values, saved)
  const problem = changed ? limitsProblem(values) : null

  const save = async () => {
    setSaving(true)
    try {
      await saveDefaultLimits(values, saved.revision)
      success('Request limits saved.')
    } catch (e) {
      error((e as Error).message)
    } finally {
      setSaving(false)
      await refresh()
    }
  }

  return (
    <CardContent className="space-y-4">
      <RequestLimitsFields id="request-limits" values={values} onChange={setValues} />
      {problem ? <p className="text-sm text-destructive">{problem}</p> : null}
      <p className="text-xs text-muted-foreground">Counts requests made in the last days given. Declined requests don’t count, and administrators have no limits. A person can have their own limits on their user page.</p>
      <CardActions>
        <Button type="button" variant="outline" disabled={!changed || saving} onClick={() => setValues(saved)}>Reset</Button>
        <Button type="button" disabled={!changed || saving || problem !== null} onClick={() => void save()}>{saving ? 'Saving…' : 'Save limits'}</Button>
      </CardActions>
    </CardContent>
  )
}

/** Settings → Discover: how many movies, seasons and albums each person may request. */
export function RequestLimitsCard() {
  const { data, error, mutate } = useSWR(DEFAULT_LIMITS_PATH, fetchDefaultLimits)
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faGaugeHigh} className="size-5 text-primary" />
          </div>
          <div>
            <CardTitle className="mb-1 text-xl font-semibold">Request limits</CardTitle>
            <CardDescription>How many movies, seasons and albums each person may request</CardDescription>
          </div>
        </div>
      </CardHeader>
      {error ? (
        <CardContent><p className="text-sm text-destructive">{(error as Error).message}</p></CardContent>
      ) : !data ? (
        <CardContent><div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading request limits...</div></CardContent>
      ) : (
        <LimitsForm key={data.revision} saved={data} refresh={() => mutate()} />
      )}
    </Card>
  )
}
