import { Link } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { useProfileSettingsForm } from '../../hooks/useProfile'
import type { ProfileSection, ProfileVisibility } from '../../lib/profiles'
import { appPaths } from '../../router/appLinks'
import { SwitchRow } from '../common/SwitchRow'
import { UnsavedChangesBar } from '../common/UnsavedChangesBar'
import { ServiceIcon } from '../services/ServiceIcon'
import { SettingHeader, SettingNotice } from '../users/AccountSettings'
import { ProfileNameField } from './ProfileFields'

const FORM = 'profile-privacy-form'

const SECTIONS: { id: ProfileSection; label: string; hint: string }[] = [
  { id: 'watching_now', label: 'Watching now', hint: 'What you’re playing, while you’re playing it.' },
  { id: 'recently_watched', label: 'Recently watched', hint: 'Your last titles, by day. Never the exact time.' },
  { id: 'most_watched', label: 'Most watched this year', hint: 'The titles you played most.' },
  { id: 'requests', label: 'Requests', hint: 'What you asked for and how it’s going.' },
  { id: 'joined', label: 'When you joined', hint: 'The month and year.' },
]

/** Who can see your profile, what is on it, and which libraries stay off it. */
export const ProfilePrivacy = () => {
  const { saved, value, saving, save, error, dirty, change, reset, retry } = useProfileSettingsForm()
  if (!saved || !value) return error ? <SettingNotice notice={{ text: error.message, error: true }} onRetry={retry} /> : <div className="space-y-6" aria-label="Loading privacy settings"><Skeleton className="h-24 w-full" /><Skeleton className="h-48 w-full" /></div>
  const everyone = value.visible_to === 'everyone'
  return (
    <form id={FORM} className="space-y-6" onSubmit={(event) => void save(event)}>
      <div className="account-settings-panels">
        <Card>
          <SettingHeader title="Who can see your profile" action={<Button type="button" size="sm" variant="outline" asChild><Link to={appPaths.ownProfile}>View Profile</Link></Button>} info={<>
            <p>“Everyone here” means people who are signed in to MUM. Your profile is never public on the internet.</p>
            <p>Your sign-in name, email address, servers and devices are never on it.</p>
            <p>Administrators can always see your plays and requests in the admin pages. These settings don’t change that.</p>
          </>} />
          <CardContent>
            <div className="space-y-5">
              <div className="space-y-2">
                <Select value={value.visible_to} disabled={saving} onValueChange={(visible_to) => change({ visible_to: visible_to as ProfileVisibility })}>
                  <SelectTrigger className="w-full max-w-sm" aria-label="Who can see your profile"><SelectValue /></SelectTrigger>
                  <SelectContent><SelectItem value="me">Only you</SelectItem><SelectItem value="everyone">Everyone here</SelectItem></SelectContent>
                </Select>
                <p className="text-sm text-muted-foreground">{everyone ? 'People signed in to MUM can open your profile.' : 'Nobody else can open it. Administrators still see your plays and requests in the admin pages.'}</p>
              </div>
              {everyone && !saved.name ? <ProfileNameField value={value.name} required disabled={saving} onChange={(name) => change({ name })} /> : null}
            </div>
          </CardContent>
        </Card>
        <Card>
          <SettingHeader title="What’s on it" summary={everyone ? undefined : 'Takes effect once others can see your profile'} />
          <CardContent>
            <div className="max-w-xl space-y-5">
              {SECTIONS.map(({ id, label, hint }) => (
                <SwitchRow key={id} id={`profile-${id}`} label={label} hint={hint} checked={value.sections[id]} disabled={saving} onChange={(on) => change({ sections: { ...value.sections, [id]: on } })} />
              ))}
            </div>
          </CardContent>
        </Card>
        {value.libraries.length ? (
          <Card>
            <SettingHeader title="Private libraries" summary="Titles from ticked libraries stay off your profile" info={<>
              <p>What you play from a library ticked here never appears on your profile for other people, whatever is switched on above.</p>
              <p>On a server where you ticked a library, titles whose library MUM doesn’t know stay off your profile too.</p>
              <p>Titles you request are not part of a library. Turn Requests off to keep those to yourself.</p>
            </>} />
            <CardContent>
              <ul className="grid max-w-2xl gap-3 sm:grid-cols-2">
                {value.libraries.map((library) => (
                  <li key={library.id}>
                    <Label htmlFor={`private-library-${library.id}`} className="flex cursor-pointer items-center gap-3 rounded-lg border p-3">
                      <Checkbox id={`private-library-${library.id}`} checked={library.private} disabled={saving}
                        onCheckedChange={(on) => change({ libraries: value.libraries.map((l) => (l.id === library.id ? { ...l, private: on === true } : l)) })} />
                      <span className="min-w-0">
                        <span className="block truncate font-medium">{library.name}</span>
                        <span className="flex items-center gap-1.5 text-xs font-normal text-muted-foreground"><ServiceIcon serviceType={library.service_type} className="size-3 text-xs" /><span className="truncate">{library.server_name}</span></span>
                      </span>
                    </Label>
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
        ) : null}
      </div>
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={reset} formId={FORM} />
    </form>
  )
}
