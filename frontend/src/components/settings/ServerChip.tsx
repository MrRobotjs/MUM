import { getServiceBadgeClass, getServiceIcon } from '../../config/mediaServiceMetadata';
import { useServers } from '../../hooks/useServers';
import { serverColorStyle } from '../../lib/serverColor';

/** A server's name in its own color, with its service's icon. */
export function ServerChip({ server }: { server: { provider: string; server_id: string | number; server_name: string } }) {
  const { servers } = useServers();
  return (
    <span style={serverColorStyle(server.provider, servers.find(({ id }) => String(id) === String(server.server_id))?.color)} className={`inline-flex items-center gap-1 rounded-full border px-2 py-1 text-xs font-semibold ${getServiceBadgeClass(server.provider)}`}>
      {getServiceIcon(server.provider, 'size-3')}<span className="sr-only">{server.provider}: </span>{server.server_name}
    </span>
  );
}
