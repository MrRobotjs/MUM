import { useState } from 'react'
import { PageHeader } from '../components'
import { useAlerts } from '../contexts'
import { SignInSettingsCard, useSignInSettingsForm } from '../components/settings/SignInSettingsCard'
import { AuthenticatorRequirementCard } from '../components/settings/AuthenticatorRequirementCard'
import { ProfilesSettingCard, useProfilesSettingForm } from '../components/settings/ProfilesSettingCard'
import { SessionSettingsCard, useSessionSettingsForm } from '../components/settings/SessionSettingsCard'
import { useAuth } from '../contexts/AuthContext'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar'

// Settings that apply to every user: how users and administrators sign in to
// MUM, who has to use an authenticator app, how long they stay signed in, and whether people have profiles. Each
// card shows for whoever can change it. The page is one form, saved from the
// save bar.
const AdminSettingsUserGeneralPage = () => {
  const { refresh, hasPermission } = useAuth()
  const canSignIn = hasPermission('sign_in_settings'), canSessions = hasPermission('system_settings'), canProfiles = hasPermission('general_settings')
  const signIn = useSignInSettingsForm(canSignIn)
  const sessions = useSessionSettingsForm(canSessions)
  const profiles = useProfilesSettingForm(canProfiles)
  const changed = signIn.changed || sessions.changed || profiles.changed
  const { success, error: showError } = useAlerts()
  const [saving, setSaving] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!changed) return
    if (sessions.changed && sessions.problem) {
      // The card says what is wrong; bring it into view.
      document.getElementById('session_idle_days')?.focus()
      return
    }
    setSaving(true)
    try {
      if (signIn.changed) await signIn.save()
      if (profiles.changed) {
        await profiles.save()
        // The menus show profiles only while they are on.
        await refresh()
      }
      // Last: shorter sessions can sign this device out too.
      if (sessions.changed) await sessions.save()
      success('Settings saved')
    } catch (err) {
      showError(`Couldn’t save the settings: ${(err as Error).message}`)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Users General Settings"
        description="Configure general user management settings and preferences"
      />
      <form id="user-general-settings-form" onSubmit={handleSubmit} className="space-y-6">
        {canSignIn && <SignInSettingsCard form={signIn} disabled={saving} />}
        {canSignIn && <AuthenticatorRequirementCard form={signIn} disabled={saving} />}
        {canSessions && <SessionSettingsCard form={sessions} disabled={saving} />}
        {canProfiles && <ProfilesSettingCard form={profiles} disabled={saving} />}
        <UnsavedChangesBar dirty={changed} saving={saving} onReset={() => { signIn.reset(); sessions.reset(); profiles.reset() }} formId="user-general-settings-form" />
      </form>
    </div>
  )
}

export default AdminSettingsUserGeneralPage
