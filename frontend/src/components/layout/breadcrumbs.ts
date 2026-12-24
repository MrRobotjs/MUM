import { isAdminPath } from '@/router/routePaths';
import { discoverListTitle } from '@/lib/discover';

export const generateBreadcrumbs = (pathname: string) => {
  // Remove /admin prefix and split by /
  const paths = (isAdminPath(pathname) ? pathname.replace(/^\/admin\/?/, '') : pathname).split('/').filter(Boolean);

  const breadcrumbs: { label: string; href: string; search?: { tab: 'episodes' } }[] = [];
  let currentPath = isAdminPath(pathname) ? '/admin' : '';

  paths.forEach((segment, index) => {
    const parentPath = currentPath;
    currentPath += `/${segment}`;
    // Capitalize and format the segment
    // The admin servers page is the sidebar's "Media Servers" page.
    const label = segment === 'servers' && index === 0 && isAdminPath(pathname) ? 'Media Servers' : segment
      .split(/[-_]/)
      .map(word => word.charAt(0).toUpperCase() + word.slice(1))
      .join(' ');

    // A Discover title's address has no page at ".../discover/movie"; the
    // title itself is labelled by its type, a collection as Collection, and
    // its full cast or crew page follows it.
    // Discover's own pages: TV Shows, and each row's full list.
    if (paths[0] === 'discover' && paths.length === 2 && segment === 'tv') {
      breadcrumbs.push({ label: 'TV Shows', href: currentPath });
      return;
    }
    if (paths[0] === 'discover' && paths[1] === 'list' && paths.length === 3 && index >= 1) {
      if (index === 2) breadcrumbs.push({ label: discoverListTitle(segment) ?? label, href: currentPath });
      return;
    }
    if (paths[0] === 'discover' && (paths.length === 3 || paths.length === 4) && index >= 1) {
      if (index === 2) breadcrumbs.push({ label: ({ tv: 'Show', collection: 'Collection', keyword: 'Tag', person: 'Person', music: 'Album' } as Record<string, string>)[paths[1]] ?? 'Movie', href: currentPath });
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

    // An issue is named by its number; the form is New issue.
    if (paths[0] === 'issues' && index === 1) {
      breadcrumbs.push({ label: segment === 'new' ? 'New issue' : `Issue #${segment}`, href: currentPath });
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

