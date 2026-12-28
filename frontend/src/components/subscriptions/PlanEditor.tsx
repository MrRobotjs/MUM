import { useState, type ReactNode } from 'react'
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCreditCard, faInbox, faServer } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { SwitchRow } from '../common/SwitchRow'
import { UnsavedChangesBar } from '../common/UnsavedChangesBar'
import { RequestLimitsFields } from '../discover/RequestLimitsFields'
import { useAlerts } from '../../contexts'
import { useAuth } from '../../contexts/AuthContext'
import type { usePlanServers } from '../../hooks/usePlans'
import {
  chargesForPlex, PLAN_DESCRIPTION_MAX, PLAN_NAME_MAX, PLAN_REQUEST_TYPES, planChanged, planForm, planProblem, planValues, savePlan, toggleRequestType,
  type Plan, type PlanForm, type PlanRequestType,
} from '../../lib/plans'
import { Choice } from './Choice'
import { PlanCard } from './PlanCard'
import { PlanServersFields, PlexTermsWarning } from './PlanServersFields'

const formId = 'plan-form'

const Section = ({ icon, title, description, children }: { icon: IconDefinition; title: string; description: string; children: ReactNode }) => (
  <Card>
    <CardHeader>
      <div className="flex items-center gap-3">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20"><FontAwesomeIcon icon={icon} className="size-5 text-primary" /></div>
        <div className="min-w-0">
          <CardTitle className="mb-1 text-xl font-semibold">{title}</CardTitle>
          <CardDescription>{description}</CardDescription>
        </div>
      </div>
    </CardHeader>
    <CardContent className="space-y-5">{children}</CardContent>
  </Card>
)

/** A switch that, when on, asks for a number. */
const OptionalNumber = ({ id, label, hint, unit, start, max, value, onChange }: { id: string; label: string; hint: string; unit: string; start: number; max: number; value: number | null; onChange: (value: number | null) => void }) => (
  <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
    <SwitchRow id={`${id}-on`} label={label} hint={hint} checked={value !== null} onChange={(on) => onChange(on ? start : null)} />
    {value !== null ? (
      <div className="space-y-2">
        <Label htmlFor={id}>{unit}</Label>
        <Input id={id} type="number" inputMode="numeric" min={1} max={max} step={1} className="sm:w-40" value={Number.isNaN(value) ? '' : value}
          onChange={(e) => onChange(e.target.value === '' ? Number.NaN : Number(e.target.value))} />
      </div>
    ) : null}
  </div>
)

/**
 * A plan's settings beside the card members will see, which follows every
 * change. Without a plan it makes a new one.
 */
export function PlanEditor({ plan, currencies, catalogue, onSaved }: { plan?: Plan; currencies: readonly string[]; catalogue: ReturnType<typeof usePlanServers>; onSaved: (plan: Plan) => Promise<void> }) {
  const { success, error: showError } = useAlerts()
  const [saved, setSaved] = useState<PlanForm>(() => planForm(plan))
  const [form, setForm] = useState(saved)
  const [saving, setSaving] = useState(false)
  const { servers, libraries } = catalogue
  const { hasPermission } = useAuth()
  // A plan gives and takes only what the person editing it may do themselves.
  const mayToggle = (type: PlanRequestType, what: 'request' | 'auto') => {
    const next = toggleRequestType(form.permissions, type, what, !form.permissions.includes(`${what === 'request' ? 'request' : 'auto_approve'}_${type}`))
    return [...next.filter((p) => !form.permissions.includes(p)), ...form.permissions.filter((p) => !next.includes(p))].every(hasPermission)
  }
  const accepted = Boolean(plan?.plex_terms_accepted_at)
  const dirty = planChanged(form, saved)
  const change = (values: Partial<PlanForm>) => setForm((prev) => ({ ...prev, ...values }))

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!dirty || saving) return
    const problem = planProblem(form, servers, accepted)
    if (problem) {
      showError(problem)
      return
    }
    setSaving(true)
    try {
      const result = await savePlan(form, plan)
      // Matches what is saved first, so opening the next page isn't held.
      setSaved(form)
      success(plan ? 'Plan saved.' : 'Plan created.')
      await onSaved(result)
    } catch (err) {
      showError((err as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <form id={formId} noValidate onSubmit={(e) => void submit(e)} className="space-y-6">
      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
        <div className="min-w-0 space-y-6">
          <Section icon={faCreditCard} title="Name and price" description="Plans with a price renew until they are cancelled">
            <div className="space-y-2">
              <Label htmlFor="plan-name">Name</Label>
              <Input id="plan-name" value={form.name} maxLength={PLAN_NAME_MAX} placeholder="VIP" onChange={(e) => change({ name: e.target.value })} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="plan-description">Description</Label>
              <Textarea id="plan-description" rows={2} value={form.description} maxLength={PLAN_DESCRIPTION_MAX} placeholder="Optional" onChange={(e) => change({ description: e.target.value })} />
            </div>
            <div className="flex flex-wrap gap-x-8 gap-y-5">
              <Choice label="Price" value={form.paid ? 'paid' : 'free'} options={[['free', 'Free'], ['paid', 'Paid']]} onChange={(v) => change({ paid: v === 'paid' })} />
              {form.paid ? <Choice label="Paid every" value={form.every} options={[['month', 'Month'], ['year', 'Year']]} onChange={(every) => change({ every })} /> : null}
            </div>
            {form.paid ? (
              <>
                <div className="grid grid-cols-[minmax(0,1fr)_7rem] gap-3 sm:max-w-sm">
                  <div className="space-y-2">
                    <Label htmlFor="plan-amount">Amount</Label>
                    <Input id="plan-amount" inputMode="decimal" autoComplete="off" value={form.price} placeholder="5" onChange={(e) => change({ price: e.target.value })} />
                  </div>
                  <div className="space-y-2">
                    <Label htmlFor="plan-currency">Currency</Label>
                    <Select value={form.currency} onValueChange={(currency) => change({ currency })}>
                      <SelectTrigger id="plan-currency" className="w-full"><SelectValue /></SelectTrigger>
                      <SelectContent>{currencies.map((c) => <SelectItem key={c} value={c}>{c}</SelectItem>)}</SelectContent>
                    </Select>
                  </div>
                  {form.every === 'month' ? (
                    <div className="space-y-2">
                      <Label htmlFor="plan-year-amount">Yearly amount</Label>
                      <Input id="plan-year-amount" inputMode="decimal" autoComplete="off" value={form.yearPrice} placeholder="None" aria-describedby="plan-year-hint" onChange={(e) => change({ yearPrice: e.target.value })} />
                      <p id="plan-year-hint" className="text-xs text-muted-foreground">People can choose to pay this once a year instead.</p>
                    </div>
                  ) : null}
                </div>
                <OptionalNumber id="plan-trial" label="Start with a free trial" hint="Once per person." unit="Days" start={7} max={90} value={form.trialDays} onChange={(trialDays) => change({ trialDays })} />
              </>
            ) : (
              <OptionalNumber id="plan-length" label="End after a number of days" hint="Off, the plan is for life." unit="Days" start={7} max={3650} value={form.lengthDays} onChange={(lengthDays) => change({ lengthDays })} />
            )}
            <OptionalNumber id="plan-places" label="Limit how many people can have it" hint="Off, there is no limit." unit="Places" start={20} max={100000} value={form.maxMembers} onChange={(maxMembers) => change({ maxMembers })} />
            <SwitchRow id="plan-shown" label="Show this plan" hint="Everyone signed in sees it on their Subscription page and can start it there if it’s free or has a free trial. Hidden plans are only given by you or an invite." checked={form.shown} onChange={(shown) => change({ shown })} />
          </Section>

          <Section icon={faServer} title="Servers" description="What the plan opens, and nothing else">
            <PlanServersFields servers={servers} libraries={libraries} given={form.servers} onChange={(given) => change({ servers: given })} />
            {chargesForPlex(form, servers) && !accepted ? <PlexTermsWarning checked={form.acceptPlexTerms} onChange={(acceptPlexTerms) => change({ acceptPlexTerms })} /> : null}
          </Section>

          <Section icon={faInbox} title="Requests" description="What people with the plan may ask for, on top of what their roles allow">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-xs text-muted-foreground">
                  <th scope="col" className="pb-2 text-left font-medium">Type</th>
                  <th scope="col" className="w-20 pb-2 font-medium sm:w-32">Can request</th>
                  <th scope="col" className="w-24 pb-2 font-medium sm:w-40">Approved automatically</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {PLAN_REQUEST_TYPES.map(({ type, label }) => (
                  <tr key={type}>
                    <th scope="row" className="py-3 text-left font-medium">{label}</th>
                    {(['request', 'auto'] as const).map((what) => (
                      <td key={what} className="py-3 text-center">
                        <Checkbox aria-label={`${label}: ${what === 'request' ? 'can request' : 'approved automatically'}`} checked={form.permissions.includes(`${what === 'request' ? 'request' : 'auto_approve'}_${type}`)} disabled={!mayToggle(type, what)}
                          onCheckedChange={(on) => change({ permissions: toggleRequestType(form.permissions, type, what, on === true) })} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            {PLAN_REQUEST_TYPES.some(({ type }) => !mayToggle(type, 'request') || !mayToggle(type, 'auto')) ? <p className="text-xs text-muted-foreground">You can only change what your own roles let you do.</p> : null}
            <SwitchRow id="plan-unlimited" label="Unlimited requests" hint="Off, the limits you set here apply." checked={form.unlimited} onChange={(unlimited) => change({ unlimited })} />
            {form.unlimited ? null : <RequestLimitsFields id="plan-limits" values={form.limits} onChange={(limits) => change({ limits })} />}
          </Section>
        </div>
        <aside aria-label="What members see" className="space-y-3 xl:sticky xl:top-20">
          <h2 className="text-sm font-semibold">What members see</h2>
          <PlanCard plan={planValues(form)} servers={servers} className="h-auto" />
        </aside>
      </div>
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => setForm(saved)} formId={formId} saveLabel={plan ? 'Save plan' : 'Create plan'} />
    </form>
  )
}
