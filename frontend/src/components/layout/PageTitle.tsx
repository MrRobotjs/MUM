import { useEffect } from 'react';
import { useLocation } from '@tanstack/react-router';

import { useAuth } from '@/contexts/AuthContext';
import { useCurrentBreadcrumbNames } from '@/hooks/useBreadcrumbNames';
import { pageTitle } from '@/lib/pageTitle';

/** Names the browser tab after the open page. Someone who isn't signed in sees MUM, not the name it was given. */
export const PageTitle = () => {
  const title = pageTitle(useLocation().pathname, useCurrentBreadcrumbNames(), useAuth().session?.app_name || 'MUM');
  useEffect(() => { document.title = title; }, [title]);
  return null;
};
