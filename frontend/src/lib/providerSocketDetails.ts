import type {MonitorTask} from './activityMonitoring';

export function scheduledTaskState(state:string):'active'|'inactive'|'unavailable' {
  if (state === 'scheduled' || state === 'running') return 'active';
  if (state === 'disabled' || state === 'stopped' || state === 'paused') return 'inactive';
  return 'unavailable';
}

export type LiveConnection = {label:string;tone:'good'|'waiting'|'bad'|'off'};

/** How a server's live connection is doing right now. MUM keeps reconnecting by itself after a drop. */
export function liveConnection(task:Pick<MonitorTask,'state'|'socket_enabled'|'socket_state'>):LiveConnection {
  if (task.state === 'disabled') return {label:'Off',tone:'off'};
  if (task.state === 'paused') return {label:'Paused',tone:'off'};
  if (task.state === 'stopped') return {label:'Stopped',tone:'bad'};
  if (task.socket_state === 'connected') return {label:'Connected',tone:'good'};
  if (task.socket_enabled && ['waiting','connecting','backoff'].includes(task.socket_state)) return {label:'Reconnecting',tone:'waiting'};
  return {label:'Not connected',tone:'bad'};
}

/** When the server's last update arrived. A try that failed also has a finish time, which is not an update. */
export function lastUpdate(task:Pick<MonitorTask,'finished_at'|'last_code'>):{at:string}|{note:string} {
  if (!task.finished_at || task.last_code === 'NEVER_RUN') return {note:'None yet'};
  return task.last_code === 'SUCCEEDED' ? {at:task.finished_at} : {note:'Last try failed'};
}

/** What went wrong with a live connection, or null when nothing did. */
export function liveConnectionProblem(code:string):string|null {
  if (code === '') return null;
  if (code === 'INVALID_SOURCE') return "MUM can't open a live connection with this server's settings. Check its address and key.";
  if (code === 'TRANSPORT_FAILED') return "The server couldn't be reached or closed the connection.";
  return "MUM couldn't save what the server sent.";
}

export function providerSocketSubscriptions(task:MonitorTask):{subscription:string;events:string[]} {
  if (task.provider === 'plex') return {subscription:'Plex provides a notification stream; it does not use a separate channel subscription here.',events:['playing','timeline','activity','transcodeSession.start','transcodeSession.end']};
  if (task.provider === 'tofa') return {subscription:'Tofa sends playback events after MUM authenticates the connection.',events:['StreamStarted','StreamUpdated','StreamProgress','StreamStopped','EventsMissed']};
  return {subscription:'MUM requests session updates every 5 seconds with SessionsStart; it does not verify a subscription acknowledgement.',events:['Sessions','SessionStart','SessionEnded','PlaybackStart','PlaybackStopped','PlaybackProgress']};
}
