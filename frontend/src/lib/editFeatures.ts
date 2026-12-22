import type {EditIntent} from './editOperations';
import type {ReviewedEdit} from './reviewedEdits';
import {transcodePolicyServiceTypes} from './invitations';

// The Edit Users Features tab: Downloads, Live TV, Plex Home and 4K
// transcoding, one card per server. Each card shows only the settings that
// server can change, and a switch is sent only when it was changed.
export type FeatureKey = 'allow_downloads' | 'allow_live_tv' | 'plex_home' | 'allow_4k_transcode';
export const featureKeys: readonly FeatureKey[] = ['allow_downloads', 'allow_live_tv', 'plex_home', 'allow_4k_transcode'];
// What a server's selected accounts have now: one value, different values
// ('mixed'), or a value the server did not report for some of them.
export type FeatureCurrent = boolean | 'mixed' | 'unknown';
export type FeatureAccount = {uuid: string; name: string; avatarUrl: string | null; serverId: number; serverName: string; serviceType: string; values: Record<FeatureKey, boolean | null>};
export type FeatureServer = {serverId: number; serverName: string; serviceType: string; accounts: FeatureAccount[]; settings: FeatureKey[]; current: Record<FeatureKey, FeatureCurrent>};
// The switches changed on each server, by server ID.
export type FeatureChoices = Record<number, Partial<Record<FeatureKey, boolean>>>;

const capability: Record<Exclude<FeatureKey, 'allow_4k_transcode'>, string> = {
  allow_downloads: 'users.downloads.update', allow_live_tv: 'users.live_tv.update', plex_home: 'users.plex_home.update',
};

const flag = (value: unknown) => typeof value === 'boolean' ? value : null;

/** A selected account's details as the Features tab uses them; null for MUM accounts. */
export function readFeatureAccount(detail: unknown): FeatureAccount | null {
  const d = detail as Record<string, unknown> | null;
  if (!d || d.user_type !== 'service' || typeof d.uuid !== 'string' || typeof d.server_id !== 'number') return null;
  const name = [d.display_name, d.username, d.external_username].find(v => typeof v === 'string' && v) as string | undefined;
  return {
    uuid: d.uuid, name: name ?? d.uuid, avatarUrl: typeof d.avatar_url === 'string' && d.avatar_url ? d.avatar_url : null, serverId: d.server_id, serverName: typeof d.server_nickname === 'string' && d.server_nickname ? d.server_nickname : `Server ${d.server_id}`,
    serviceType: typeof d.service_type === 'string' ? d.service_type.toLowerCase() : '',
    values: {allow_downloads: flag(d.allow_downloads), allow_live_tv: flag(d.allow_live_tv), plex_home: flag(d.plex_home), allow_4k_transcode: flag(d.allow_4k_transcode)},
  };
}

function settingsFor(serviceType: string, capabilities: Readonly<Record<string, readonly string[]>>): FeatureKey[] {
  const held = capabilities[serviceType] ?? [];
  return featureKeys.filter(key => key === 'allow_4k_transcode' ? transcodePolicyServiceTypes.includes(serviceType) : held.includes(capability[key]));
}

function currentOf(accounts: FeatureAccount[], key: FeatureKey): FeatureCurrent {
  const values = accounts.map(account => account.values[key]);
  if (values.some(value => value === null)) return 'unknown';
  return values.every(value => value === values[0]) ? values[0]! : 'mixed';
}

/** One card per server with at least one setting, by server name. */
export function featureServers(accounts: (FeatureAccount | null)[], capabilities: Readonly<Record<string, readonly string[]>>): FeatureServer[] {
  const byServer = new Map<number, FeatureAccount[]>();
  for (const account of accounts) if (account) byServer.set(account.serverId, [...(byServer.get(account.serverId) ?? []), account]);
  const servers: FeatureServer[] = [];
  for (const [serverId, group] of byServer) {
    const settings = settingsFor(group[0].serviceType, capabilities);
    if (!settings.length) continue;
    const current = Object.fromEntries(featureKeys.map(key => [key, currentOf(group, key)])) as Record<FeatureKey, FeatureCurrent>;
    servers.push({serverId, serverName: group[0].serverName, serviceType: group[0].serviceType, accounts: group, settings, current});
  }
  return servers.sort((a, b) => a.serverName.localeCompare(b.serverName));
}

/** Sets one switch; setting it back to every account's current value, or to undefined, leaves it alone. */
export function chooseFeature(choices: FeatureChoices, server: FeatureServer, key: FeatureKey, value: boolean | undefined): FeatureChoices {
  const next = {...(choices[server.serverId] ?? {})};
  if (value === undefined || value === server.current[key]) delete next[key];
  else next[key] = value;
  const result = {...choices};
  if (Object.keys(next).length) result[server.serverId] = next;
  else delete result[server.serverId];
  return result;
}

export const featureChanged = (choices: FeatureChoices, server: FeatureServer) => Object.keys(choices[server.serverId] ?? {}).length > 0;

/** The reviewed edits for the changed switches: per server, Downloads and Live TV together, then 4K transcoding, then Plex Home. */
export function featureRequests(servers: FeatureServer[], choices: FeatureChoices): ReviewedEdit[] {
  const requests: ReviewedEdit[] = [];
  for (const server of servers) {
    const chosen = choices[server.serverId];
    if (!chosen) continue;
    const ids = server.accounts.map(account => account.uuid);
    const on = {id: server.serverId, name: server.serverName, serviceType: server.serviceType};
    if (chosen.allow_downloads !== undefined || chosen.allow_live_tv !== undefined) {
      const intent: EditIntent = {action: 'update_features'};
      if (chosen.allow_downloads !== undefined) intent.allow_downloads = chosen.allow_downloads;
      if (chosen.allow_live_tv !== undefined) intent.allow_live_tv = chosen.allow_live_tv;
      requests.push({label: `Features · ${server.serverName}`, ids, intent, server: on, changes: featureChanges(server, intent)});
    }
    if (chosen.allow_4k_transcode !== undefined) {
      const intent: EditIntent = {action: 'set_4k_transcode', allow_4k_transcode: chosen.allow_4k_transcode};
      requests.push({label: `4K transcoding · ${server.serverName}`, ids, intent, server: on, changes: featureChanges(server, intent)});
    }
    if (chosen.plex_home !== undefined) {
      const intent: EditIntent = {action: 'set_plex_home', plex_home: chosen.plex_home};
      requests.push({label: `Plex Home · ${server.serverName}`, ids, intent, server: on, changes: featureChanges(server, intent)});
    }
  }
  return requests;
}

/** What a reviewed Features edit does, in a sentence or two; null for other edits. */
export function describeFeatureIntent(intent: EditIntent): string | null {
  switch (intent.action) {
    case 'update_features': {
      const parts: string[] = [];
      if (intent.allow_downloads !== undefined) parts.push(intent.allow_downloads ? 'Allow downloads.' : 'Block downloads.');
      if (intent.allow_live_tv !== undefined) parts.push(intent.allow_live_tv ? 'Turn Live TV on.' : 'Turn Live TV off.');
      return parts.join(' ');
    }
    case 'set_plex_home': return intent.plex_home
      ? 'Send a Plex Home invitation. They join once they accept it on plex.tv.'
      : 'Take them out of Plex Home. Their Home profile and PIN go; they stay a friend with the same libraries.';
    case 'set_4k_transcode': return `${intent.allow_4k_transcode ? 'Allow' : 'Block'} 4K transcoding.`;
    default: return null;
  }
}

export const featureLabels: Record<FeatureKey, string> = {allow_downloads: 'Downloads', allow_live_tv: 'Live TV', plex_home: 'Plex Home', allow_4k_transcode: '4K transcoding'};

const shown = (value: FeatureCurrent) => value === 'mixed' ? 'Mixed' : value === 'unknown' ? 'Unknown' : value ? 'On' : 'Off';

/** Each switch a reviewed Features edit changes on a server, from its current value to the new one. */
export function featureChanges(server: FeatureServer, intent: EditIntent): {label: string; from: string; to: string}[] {
  return featureKeys.flatMap(key => {
    const value = intent[key];
    return typeof value === 'boolean' ? [{label: featureLabels[key], from: shown(server.current[key]), to: value ? 'On' : 'Off'}] : [];
  });
}
