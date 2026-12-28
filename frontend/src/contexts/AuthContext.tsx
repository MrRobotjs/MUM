import { createContext, useContext, ReactNode, useEffect, useRef } from 'react';
import { useSession } from '../hooks/useSession';
import { prefetchMediaServices } from '../cache/mediaServicesCache';

export type Permission = string;

export type User = {
  id: number;
  uuid: string;
  username: string;
  display_name?: string | null;
  email?: string | null;
  user_type: string;
  is_active: boolean;
  created_at: string;
  has_admin_access?: boolean;
  /** Holds an administrator role that starts working once they set a MUM password. */
  admin_access_waiting?: boolean;
  /** Has to use an authenticator app and has none: what they may manage waits until it is set up. */
  admin_access_paused?: boolean;
};

export type SessionData = {
  user: User;
  permissions: Permission[];
  setup_complete: boolean;
  feature_flags?: Record<string, boolean>;
  app_name?: string;
  app_version?: string;
};

export type AuthContextValue = {
  session: SessionData | null;
  user: User | null;
  permissions: Permission[];
  loading: boolean;
  error: Error | undefined;
  isAuthenticated: boolean;
  hasPermission: (permission: Permission) => boolean;
  hasAnyPermission: (...permissions: Permission[]) => boolean;
  hasAllPermissions: (...permissions: Permission[]) => boolean;
  isOwner: boolean;
  isAdministrator: boolean;
  hasAdminAccess: boolean;
  refresh: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

export const AuthProvider = ({ children }: { children: ReactNode }) => {
  const { session, loading, error, refresh } = useSession();

  const user = session?.user ?? null;
  const permissions = session?.permissions ?? [];
  const isAuthenticated = !!user;
  const isOwner = user?.user_type === 'owner';

  // Check if user has administrator access (owner or user with admin roles)
  const hasAdminAccess = user?.has_admin_access ?? false;
  // The server sends every permission the account holds now, with what
  // Administrator and other permissions include already added.
  const isAdministrator = permissions.includes('administrator');
  const seesMediaServers = permissions.includes('view_media_servers');
  const prefetchedForUserRef = useRef<number | null>(null);

  useEffect(() => {
    if (loading) {
      return;
    }

    // Others would only get 403s from /api/providers.
    if (!isAuthenticated || !user || !seesMediaServers) {
      prefetchedForUserRef.current = null;
      return;
    }

    if (prefetchedForUserRef.current === user.id) {
      return;
    }

    prefetchedForUserRef.current = user.id;
    void prefetchMediaServices();
  }, [loading, isAuthenticated, user, seesMediaServers]);

  const hasPermission = (permission: Permission): boolean => permissions.includes(permission);
  const hasAnyPermission = (...requiredPermissions: Permission[]): boolean => requiredPermissions.some(hasPermission);
  const hasAllPermissions = (...requiredPermissions: Permission[]): boolean => requiredPermissions.every(hasPermission);

  const value: AuthContextValue = {
    session,
    user,
    permissions,
    loading,
    error,
    isAuthenticated,
    hasPermission,
    hasAnyPermission,
    hasAllPermissions,
    isOwner,
    isAdministrator,
    hasAdminAccess,
    refresh: async () => {
      await refresh();
    },
  };

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
};

export const useAuth = (): AuthContextValue => {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return context;
};
