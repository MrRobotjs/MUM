import { useEffect, useState } from 'react';
import { getServiceLinks, type SignInServer } from '../../lib/serviceSignIn';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';

// Someone without a MUM password confirms it is them with the login of a
// media server account they linked.

export type ServerLogin = { server: string; username: string; password: string };
export const emptyServerLogin: ServerLogin = { server: '', username: '', password: '' };

/** The servers with a linked account that can confirm someone; null while loading. */
export function useLinkedSignInServers(needed = true): SignInServer[] | null {
  const [servers, setServers] = useState<SignInServer[] | null>(null);
  useEffect(() => {
    if (!needed) return;
    let current = true;
    getServiceLinks().then((value) => {
      if (!current) return;
      const linked = new Set(value.links.map((link) => link.serverId));
      setServers(value.servers.filter((server) => linked.has(server.id) && server.type !== 'plex' && server.type !== 'tofa'));
    }, () => { if (current) setServers([]); });
    return () => { current = false; };
  }, [needed]);
  return servers;
}

/** The answer's `verification` for a filled-in login, or null. */
export function serverVerification(servers: SignInServer[] | null, login: ServerLogin) {
  const server = servers?.find((s) => String(s.id) === login.server);
  return server && login.username && login.password ? { server_id: server.id, username: login.username, password: login.password } : null;
}

export function LinkedServerLogin({ id, servers, value, onChange }: { id: string; servers: SignInServer[]; value: ServerLogin; onChange: (value: ServerLogin) => void }) {
  return <>
    <div className="space-y-2">
      <Label htmlFor={`${id}-server`}>Server</Label>
      <Select value={value.server} onValueChange={(server) => onChange({ ...value, server })}>
        <SelectTrigger id={`${id}-server`} className="w-full"><SelectValue placeholder="Choose a server" /></SelectTrigger>
        <SelectContent>
          {servers.map((server) => <SelectItem key={server.id} value={String(server.id)}>{server.name}</SelectItem>)}
        </SelectContent>
      </Select>
    </div>
    <div className="space-y-2">
      <Label htmlFor={`${id}-username`}>Server username</Label>
      <Input id={`${id}-username`} autoComplete="off" value={value.username} required onChange={(event) => onChange({ ...value, username: event.target.value })} />
    </div>
    <div className="space-y-2">
      <Label htmlFor={`${id}-password`}>Server password</Label>
      <Input id={`${id}-password`} type="password" autoComplete="off" value={value.password} required onChange={(event) => onChange({ ...value, password: event.target.value })} />
    </div>
  </>;
}
