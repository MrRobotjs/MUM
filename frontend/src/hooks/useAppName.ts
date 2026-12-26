import { useAuth } from '../contexts/AuthContext'

/** The name this MUM goes by, from Settings → General. */
export const useAppName = () => useAuth().session?.app_name || 'Multimedia User Manager'
