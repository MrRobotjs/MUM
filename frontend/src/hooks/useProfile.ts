import { useState, useSyncExternalStore } from 'react'
import useSWR from 'swr'
import { useAlerts } from '../contexts/AlertContext'
import { useAuth } from '../contexts/AuthContext'
import { fetchProfile, fetchProfileSettings, profilePath, PROFILE_SETTINGS_PATH, saveProfileSettings, type ProfileSettings } from '../lib/profiles'
import { getAuthSnapshot, subscribeToAuthStore } from '../store/authStore'

/** Whether this MUM has profiles. */
export const useProfilesFeature = () => useAuth().session?.feature_flags?.profiles === true

/** The signed-in account and its sign-in, so nothing is ever shown to anyone else. */
function useActor() {
  const { user } = useAuth()
  const { accessToken } = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot, getAuthSnapshot)
  return accessToken && user ? [user.uuid, accessToken] as const : null
}

/** Someone's profile, as the signed-in person may see it. */
export function useProfile(userUuid: string, asOthers: boolean) {
  const actor = useActor()
  return useSWR(actor ? [profilePath(userUuid, asOthers), ...actor] as const : null, ([path]) => fetchProfile(path), { refreshInterval: 30000, shouldRetryOnError: false })
}

/**
 * The signed-in person's profile settings as a form: what is saved, what they
 * changed since, and saving or resetting it.
 */
export function useProfileSettingsForm() {
  const actor = useActor()
  const { success, error: showError } = useAlerts()
  const { data: saved, error, mutate } = useSWR(actor ? [PROFILE_SETTINGS_PATH, ...actor] as const : null, () => fetchProfileSettings())
  // The changes keep the settings they were made to, so a save can tell when those are old.
  const [draft, setDraft] = useState<ProfileSettings | null>(null)
  const [saving, setSaving] = useState(false)
  const value = draft ?? saved
  const save = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!draft || saving) return
    setSaving(true)
    try {
      await mutate(await saveProfileSettings(draft), { revalidate: false })
      setDraft(null)
      success('Profile saved')
    } catch (err) {
      showError((err as Error).message)
      void mutate()
    } finally {
      setSaving(false)
    }
  }
  return {
    saved, value, saving, save,
    error: error as Error | undefined,
    dirty: draft !== null && JSON.stringify(draft) !== JSON.stringify(saved),
    change: (changes: Partial<ProfileSettings>) => { if (value) setDraft({ ...value, ...changes }) },
    reset: () => setDraft(null),
    retry: () => void mutate(),
  }
}
