import { useState } from 'react'
import { PageHeader } from '../components'
import { useAlerts } from '../contexts'
import { SignInSettingsCard, useSignInSettingsForm } from '../components/settings/SignInSettingsCard'
import { ProfilesSettingCard, useProfilesSettingForm } from '../components/settings/ProfilesSettingCard'
import { SessionSettingsCard, useSessionSettingsForm } from '../components/settings/SessionSettingsCard'
import { useAuth } from '../contexts/AuthContext'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar'

// Settings that apply to every user: how users and administrators sign in to
// MUM, how long they stay signed in, and whether people have profiles. The
// page is one form, saved from the save bar.
const AdminSettingsUserGeneralPage = () => {
  const signIn = useSignInSettingsForm()
  const sessions = useSessionSettingsForm()
  const profiles = useProfilesSettingForm()
  const { refresh } = useAuth()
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
        <SignInSettingsCard form={signIn} disabled={saving} />
        <SessionSettingsCard form={sessions} disabled={saving} />
        <ProfilesSettingCard form={profiles} disabled={saving} />
        <UnsavedChangesBar dirty={changed} saving={saving} onReset={() => { signIn.reset(); sessions.reset(); profiles.reset() }} formId="user-general-settings-form" />
      </form>
    </div>
  )
}

export default AdminSettingsUserGeneralPage
