import { generateBreadcrumbs } from '@/components/layout/breadcrumbs';
import type { BreadcrumbNames } from '@/hooks/useBreadcrumbNames';

// Pages without a path at the top, and pages whose name there only makes sense
// after the pages before it.
const TITLES: Record<string, string> = {
  '/login': 'Sign in',
  '/approve': 'Approve sign-in',
  '/reach': 'Phone test',
  '/sign-in-window': 'Signed in',
  '/admin/api-docs': 'API Docs',
  '/admin/settings/general': 'General settings',
  '/admin/settings/users/general': 'User settings',
  '/admin/settings/arr-apps': 'Arr Apps settings',
  '/admin/settings/discover': 'Discover settings',
  '/admin/settings/subscriptions': 'Subscription settings',
  '/admin/settings/integrations/discord/bot': 'Discord Bot',
  '/admin/settings/roles/new': 'New role',
  '/admin/settings/roles/everyone': '@everyone',
};

const pageName = (path: string, names: BreadcrumbNames) => {
  if (path in TITLES) return TITLES[path];
  const [first, second, , , fifth] = path.split('/').filter(Boolean);
  if (first === 'invite') return 'Invitation';
  if (first === 'setup') return 'Setup';
  if (first === 'profile') return names.user ?? 'Profile';
  const labels = generateBreadcrumbs(path, names).map((crumb) => crumb.label);
  const last = labels[labels.length - 1];
  // A page about a server, an Arr app or a title says which one it is about.
  const about = second === 'servers' && fifth && labels.length === 4 ? labels[2]
    : second === 'arr-apps' && labels.length === 3 ? labels[1]
    : first === 'discover' && /\/(cast|crew)$/.test(path) ? labels[1] : undefined;
  if (last && about) return `${last} - ${about}`;
  if (last && (path.startsWith('/admin/settings/arr-apps/') || /^\/admin\/settings\/media-servers\/.*\/edit$/.test(path))) return `${last} settings`;
  return last;
};

/** What the browser tab says: the page first, since a narrow tab cuts off the end, then this MUM's name. */
export const pageTitle = (pathname: string, names: BreadcrumbNames, appName: string) => {
  const name = pageName(pathname.replace(/\/+$/, ''), names);
  return name ? `${name} - ${appName}` : appName;
};
