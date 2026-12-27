import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { useProfileSettingsForm } from '../../hooks/useProfile'
import { PROFILE_ABOUT_MAX } from '../../lib/profiles'
import { appPaths } from '../../router/appLinks'
import { UnsavedChangesBar } from '../common/UnsavedChangesBar'
import { SettingHeader, SettingNotice } from '../users/AccountSettings'
import { ProfileNameField } from './ProfileFields'

const FORM = 'your-profile-form'

/** The name and text on your profile, with the cards that come after it above the save bar. */
export const YourProfileCard = ({ children }: { children: ReactNode }) => {
  const { saved, value, saving, save, error, dirty, change, reset, retry } = useProfileSettingsForm()
  return (
    <>
      <Card>
        <SettingHeader title="Your profile" summary={!saved ? '' : saved.visible_to === 'everyone' ? 'Everyone here can see it' : 'Only you can see it'}
          action={<Button type="button" size="sm" variant="outline" asChild><Link to={appPaths.ownProfile}>View Profile</Link></Button>} />
        <CardContent>
          {value ? (
            <form id={FORM} className="contents" onSubmit={(event) => void save(event)}>
              <div className="space-y-5">
                <ProfileNameField value={value.name} required={value.visible_to === 'everyone'} disabled={saving} onChange={(name) => change({ name })} />
                <div className="max-w-xl space-y-2">
                  <Label htmlFor="profile-about">About you</Label>
                  <Textarea id="profile-about" rows={3} maxLength={PROFILE_ABOUT_MAX} disabled={saving} value={value.about} onChange={(event) => change({ about: event.target.value })} />
                  <p className="text-right text-xs text-muted-foreground tabular-nums">{value.about.length} / {PROFILE_ABOUT_MAX}</p>
                </div>
              </div>
            </form>
          ) : error ? <SettingNotice notice={{ text: error.message, error: true }} onRetry={retry} /> : null}
        </CardContent>
      </Card>
      {children}
      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={reset} formId={FORM} />
    </>
  )
}
