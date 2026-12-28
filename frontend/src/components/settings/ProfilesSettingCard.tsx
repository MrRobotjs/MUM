import { useState } from 'react'
import useSWR from 'swr'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faUserCircle } from '@fortawesome/free-solid-svg-icons'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Spinner } from '@/components/ui/spinner'
import { fetchProfilesSetting, PROFILES_SETTING_PATH, saveProfilesSetting } from '../../lib/profiles'
import { SwitchRow } from '../common/SwitchRow'

/** The profiles switch as part of a page's form, saved by the page. Off (enabled false) reads nothing. */
export function useProfilesSettingForm(enabled = true) {
  const { data: saved, error, mutate } = useSWR(enabled ? PROFILES_SETTING_PATH : null, fetchProfilesSetting)
  const [chosen, setChosen] = useState<boolean | null>(null)
  return {
    saved, value: chosen ?? saved, setValue: setChosen,
    loadError: error as Error | undefined,
    changed: saved !== undefined && chosen !== null && chosen !== saved,
    reset: () => setChosen(null),
    save: async () => {
      if (chosen === null) return
      await mutate(await saveProfilesSetting(chosen), { revalidate: false })
      setChosen(null)
    },
  }
}

export const ProfilesSettingCard = ({ form, disabled }: { form: ReturnType<typeof useProfilesSettingForm>; disabled: boolean }) => (
  <Card>
    <CardHeader>
      <div className="flex items-center gap-3">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20"><FontAwesomeIcon icon={faUserCircle} className="size-5 text-primary" /></div>
        <div>
          <CardTitle className="mb-1 text-xl font-semibold">Profiles</CardTitle>
          <CardDescription>A page about each person that they can let others see</CardDescription>
        </div>
      </div>
    </CardHeader>
    <CardContent>
      {form.value !== undefined ? (
        <SwitchRow id="profiles_enabled" label="Let people have a profile" hint="Everyone’s profile starts out visible only to themselves, and they choose what others see. Off, nobody can open a profile; what people chose is kept."
          checked={form.value} disabled={disabled} onChange={form.setValue} />
      ) : form.loadError ? <p className="text-sm text-destructive">Failed to load the profiles setting: {form.loadError.message}</p>
        : <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading the profiles setting...</div>}
    </CardContent>
  </Card>
)
