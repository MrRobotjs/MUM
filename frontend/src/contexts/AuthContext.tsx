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
  /** Administrators and Manage Requests holders (the server applies the MUM password rule). */
  canManageRequests: boolean;
  /** Request managers and View Requests holders: they see every request. */
  canViewRequests: boolean;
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
  const isAdministrator = isOwner || permissions.includes('administrator');
  const canManageRequests = isAdministrator || permissions.includes('manage_requests');
  const canViewRequests = canManageRequests || permissions.includes('view_requests');
  const prefetchedForUserRef = useRef<number | null>(null);

  useEffect(() => {
    if (loading) {
      return;
    }

    // /api/providers is administrator-only; ordinary sessions would only get 403s.
    if (!isAuthenticated || !user || !hasAdminAccess) {
      prefetchedForUserRef.current = null;
      return;
    }

    if (prefetchedForUserRef.current === user.id) {
      return;
    }

    prefetchedForUserRef.current = user.id;
    void prefetchMediaServices();
  }, [loading, isAuthenticated, user, hasAdminAccess]);

  const hasPermission = (permission: Permission): boolean => {
    // Owner and administrators have all permissions
    if (isAdministrator) return true;
    // The Go API returns effective permission keys.
    return permissions.includes(permission);
  };

  const hasAnyPermission = (...requiredPermissions: Permission[]): boolean => {
    if (isAdministrator) return true;
    return requiredPermissions.some((perm) => permissions.includes(perm));
  };

  const hasAllPermissions = (...requiredPermissions: Permission[]): boolean => {
    if (isAdministrator) return true;
    return requiredPermissions.every((perm) => permissions.includes(perm));
  };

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
    canManageRequests,
    canViewRequests,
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
