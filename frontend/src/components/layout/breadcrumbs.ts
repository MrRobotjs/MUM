import { canOpenPage, isAdminRoute } from '@/router/routePaths';
import { discoverListTitle } from '@/lib/discover';
import type { BreadcrumbNames } from '@/hooks/useBreadcrumbNames';

const decoded = (segment: string) => {
  try { return decodeURIComponent(segment); } catch { return segment; }
};

export const generateBreadcrumbs = (pathname: string, names: BreadcrumbNames = {}) => {
  // Remove /admin prefix and split by /
  const admin = isAdminRoute(pathname);
  const paths = (admin ? pathname.replace(/^\/admin\/?/, '') : pathname).split('/').filter(Boolean);

  const breadcrumbs: { label: string; href: string; search?: { tab: 'episodes' } }[] = [];
  let currentPath = admin ? '/admin' : '';

  paths.forEach((segment, index) => {
    const parentPath = currentPath;
    currentPath += `/${segment}`;
    // Capitalize and format the segment
    // The admin servers page is the sidebar's "Media Servers" page.
    const label = segment === 'servers' && index === 0 && admin ? 'Media Servers' : segment === 'account' && index === 0 && !admin ? 'Account Settings' : segment
      .split(/[-_]/)
      .map(word => word === 'api' ? 'API' : word.charAt(0).toUpperCase() + word.slice(1))
      .join(' ');

    // A Discover title's address has no page at ".../discover/movie"; the
    // open page gives the title's name, and until it has loaded the crumb says
    // what it is. Its full cast or crew page follows it.
    // Discover's own pages: TV Shows, and each row's full list.
    if (paths[0] === 'discover' && paths.length === 2 && segment === 'tv') {
      breadcrumbs.push({ label: 'TV Shows', href: currentPath });
      return;
    }
    if (paths[0] === 'discover' && paths[1] === 'list' && paths.length === 3 && index >= 1) {
      if (index === 2) breadcrumbs.push({ label: discoverListTitle(segment) ?? label, href: currentPath });
      return;
    }
    // A genre's page follows the list it is a part of.
    if (paths[0] === 'discover' && paths[2] === 'genre' && paths.length === 4 && index >= 1) {
      if (index === 1) breadcrumbs.push({ label: segment === 'tv' ? 'TV Shows' : label, href: currentPath });
      if (index === 3) breadcrumbs.push({ label: names.title ?? 'Genre', href: currentPath });
      return;
    }
    if (paths[0] === 'discover' && (paths.length === 3 || paths.length === 4) && index >= 1) {
      if (index === 2) breadcrumbs.push({ label: names.title ?? ({ tv: 'Show', collection: 'Collection', keyword: 'Tag', person: 'Person', music: 'Album' } as Record<string, string>)[paths[1]] ?? 'Movie', href: currentPath });
      if (index === 3) breadcrumbs.push({ label: segment === 'cast' ? 'Full Cast' : 'Full Crew', href: currentPath });
      return;
    }

    // Arr Apps opens its overview; an app's page is named by the app, with
    // its own pages after it.
    if (paths[0] === 'arr-apps') {
      const page = ({ 'keep-searching': 'Keep searching', 'stuck-downloads': 'Stuck downloads' } as Record<string, string>)[segment];
      if (index <= 1) breadcrumbs.push({ label, href: currentPath });
      else if (index === 2 && page) breadcrumbs.push({ label: page, href: currentPath });
      return;
    }

    // A profile is named on its own page.
    if (paths[0] === 'profile' && !admin && index === 1) return;

    // An issue is named by its number; the form is New issue.
    if (paths[0] === 'issues' && index === 1) {
      breadcrumbs.push({ label: segment === 'new' ? 'New issue' : `Issue #${segment}`, href: currentPath });
      return;
    }

    // People, libraries and their titles are addressed by ID: the open page
    // gives the name, and until it has loaded the crumb says what it is.
    if (paths[0] === 'users' && index === 0) {
      breadcrumbs.push({ label: 'People', href: '/admin/settings/people' });
      return;
    }
    if (paths[0] === 'users' && index === 1) {
      breadcrumbs.push({ label: names.user ?? 'User', href: currentPath });
      return;
    }
    if (paths[0] === 'servers' && paths[3] === 'users' && index === 4) {
      breadcrumbs.push({ label: names.user ?? decoded(segment), href: currentPath });
      return;
    }
    if (paths[0] === 'servers' && paths[3] === 'libraries' && (index === 4 || index === 5 || index === 7)) {
      const name = index === 4 ? names.library ?? 'Library' : index === 5 ? names.media ?? 'Title' : names.episode ?? 'Episode';
      breadcrumbs.push({ label: name, href: currentPath });
      return;
    }

    // A role or server being edited is one crumb, its name: there is no page
    // at the address without ".../edit", nor at ".../plex/servers".
    if (paths[0] === 'settings' && paths[1] === 'roles' && paths[3] === 'edit' && index >= 2) {
      if (index === 3) breadcrumbs.push({ label: names.role ?? 'Role', href: currentPath });
      return;
    }
    if (paths[0] === 'settings' && paths[1] === 'media-servers' && paths[3] === 'servers' && index >= 3) {
      if (index === paths.length - 1) breadcrumbs.push({ label: segment === 'add' ? 'Add Server' : names.server ?? 'Server', href: currentPath });
      return;
    }

    // Users & Access is a part of the Settings menu, without a page of its own.
    if (paths[0] === 'settings' && paths[1] === 'users' && index === 1) {
      breadcrumbs.push({ label: 'Users & Access', href: '/admin/settings/users/general' });
      return;
    }

    // A plan is one crumb after Subscriptions: there is no page at ".../plans".
    if (paths[0] === 'subscriptions' && index >= 1) {
      if (index === 2) breadcrumbs.push({ label: segment === 'new' ? 'New plan' : names.plan ?? 'Plan', href: currentPath });
      return;
    }

    // An episode's address has no page at ".../<show>/episodes"; that crumb
    // opens the show's Episodes tab instead.
    if (segment === 'episodes' && paths[0] === 'servers' && paths[3] === 'libraries' && index === 6) {
      breadcrumbs.push({ label, href: parentPath, search: { tab: 'episodes' } });
      return;
    }
    breadcrumbs.push({
      label,
      href: paths[0] === 'servers' && index === 1 ? '/admin/servers' : currentPath,
    });
  });

  return breadcrumbs;
};

/** The breadcrumbs without the Admin pages above this one that the account can't open. */
export const openBreadcrumbs = <T extends { href: string }>(crumbs: readonly T[], hasPermission: (permission: string) => boolean): T[] =>
  crumbs.filter((crumb, index) => index === crumbs.length - 1 || canOpenPage(crumb.href, hasPermission));
