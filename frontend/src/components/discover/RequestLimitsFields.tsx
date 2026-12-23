import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { SwitchRow } from '../common/SwitchRow'
import type { RequestLimits } from '../../lib/requestLimits'

const START_LIMIT = 5

/**
 * The movie, season and album limits: a switch for each, and when it's on, how many
 * requests and over how many days.
 */
export function RequestLimitsFields({ id, values, onChange }: { id: string; values: RequestLimits; onChange: (values: RequestLimits) => void }) {
  const number = (key: keyof RequestLimits, label: string, min: number, max: number) => {
    const value = values[key]
    return (
      <div className="space-y-2">
        <Label htmlFor={`${id}-${key}`}>{label}</Label>
        <Input id={`${id}-${key}`} type="number" inputMode="numeric" min={min} max={max} step={1} value={value === null || Number.isNaN(value) ? '' : value}
          onChange={(e) => onChange({ ...values, [key]: e.target.value === '' ? Number.NaN : Number(e.target.value) })} />
      </div>
    )
  }
  const kind = (limit: 'movie_limit' | 'season_limit' | 'album_limit', days: 'movie_days' | 'season_days' | 'album_days', word: string, hint: string) => (
    <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
      <SwitchRow id={`${id}-${limit}-on`} label={`Limit ${word} requests`} hint={hint} checked={values[limit] !== null}
        onChange={(on) => onChange({ ...values, [limit]: on ? START_LIMIT : null })} />
      {values[limit] !== null ? (
        <div className="grid gap-4 sm:grid-cols-2">
          {number(limit, `${word.charAt(0).toUpperCase()}${word.slice(1)}s`, 1, 1000)}
          {number(days, 'Period (days)', 1, 365)}
        </div>
      ) : null}
    </div>
  )
  return (
    <div className="space-y-4">
      {kind('movie_limit', 'movie_days', 'movie', 'Each movie counts once.')}
      {kind('season_limit', 'season_days', 'season', 'Each season of a show counts once.')}
      {kind('album_limit', 'album_days', 'album', 'Each album counts once.')}
    </div>
  )
}
