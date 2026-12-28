import { Link, type LinkComponent } from '@tanstack/react-router';
import { useAuth } from '../../contexts/AuthContext';
import { canOpenPage } from '../../router/routePaths';

/**
 * A link to a page for whoever may open it; for everyone else only what it
 * says. Takes the shared destinations (appLinks), like Link.
 */
export const PageLink = ((props: { to?: string; title?: string; children?: React.ReactNode }) => {
  const { hasPermission } = useAuth();
  if (typeof props.to === 'string' && !canOpenPage(props.to, hasPermission)) return <span>{props.children}</span>;
  return <Link {...props} />;
}) as LinkComponent<'a'>;
