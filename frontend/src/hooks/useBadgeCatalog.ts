import useSWR from 'swr';
import { useAuth } from '../contexts/AuthContext';
import { readBadgeCatalog } from '../lib/serviceBadges';
import { SERVICE_TYPES } from '../config/serviceTypes';

/** The SWR key every screen shares for the badge catalogue. */
export const BADGE_CATALOG_KEY = 'badges:catalog';

/** Badge looks for every service that has a server. */
export function useBadgeCatalog() {
  const { isAdministrator } = useAuth();
  return useSWR(isAdministrator ? BADGE_CATALOG_KEY : null, readBadgeCatalog);
}

/** A service's name as the app shows it. */
export const serviceLabel = (serviceType: string) => SERVICE_TYPES.find((type) => type.value === serviceType)?.label ?? serviceType;
