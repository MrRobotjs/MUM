import useSWR from 'swr';
import { useAuth } from '../contexts/AuthContext';
import { readBadgeCatalog } from '../lib/serviceBadges';
import { SERVICE_TYPES } from '../config/serviceTypes';

/** The SWR key every screen shares for the badge catalogue. */
export const BADGE_CATALOG_KEY = 'badges:catalog';

/** Every server with the badges it can report and how many accounts have each. */
export function useBadgeCatalog() {
  const { hasAnyPermission } = useAuth();
  return useSWR(hasAnyPermission('view_users', 'general_settings') ? BADGE_CATALOG_KEY : null, readBadgeCatalog);
}

/** A service's name as the app shows it. */
export const serviceLabel = (serviceType: string) => SERVICE_TYPES.find((type) => type.value === serviceType)?.label ?? serviceType;
