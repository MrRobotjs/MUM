import { useState } from 'react'
import { PageHeader } from '../components'
import { useAlerts } from '../contexts'
import { SignInSettingsCard, useSignInSettingsForm } from '../components/settings/SignInSettingsCard'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar'

// Settings that apply to every user: for now, how users and administrators
// sign in to MUM. The page is one form, saved from the save bar.
const AdminSettingsUserGeneralPage = () => {
  const signIn = useSignInSettingsForm()
  const { success, error: showError } = useAlerts()
  const [saving, setSaving] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!signIn.changed) return
    setSaving(true)
    try {
      await signIn.save()
      success('Settings saved')
    } catch (err) {
      showError(`Couldn’t save the sign-in settings: ${(err as Error).message}`)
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
        <UnsavedChangesBar dirty={signIn.changed} saving={saving} onReset={signIn.reset} formId="user-general-settings-form" />
      </form>
    </div>
  )
}

export default AdminSettingsUserGeneralPage
