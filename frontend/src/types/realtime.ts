export type MessageType =
	| 'ActivityInvalidated'
	| 'HistoryInvalidated'
	| 'NotificationInvalidated'
	| 'SignInApprovalsChanged'
	| 'ScheduledTasksChanged'
	| 'ScheduledTaskProgress'
	| 'ServerHealth'
	| 'KeepSearching'
  | 'ChatMessage'
  | 'OperationalEvent'
  | 'SessionStart'
  | 'SessionUpdate'
  | 'SessionStop'
  | 'MediaAdded'
  | 'MediaUpdated'
  | 'MediaRemoved'
  | 'LibraryScanStarted'
  | 'LibraryScanCompleted'
  | 'TaskStarted'
  | 'TaskProgress'
  | 'TaskCompleted'
  | 'ServerStatus'
  | 'Error';

export interface UnifiedEvent<TPayload = any> {
  channel: string;
  type: MessageType;
  source?: string | null;
  server_id?: number | null;
  payload: TPayload;
  timestamp: string;
}

export interface UnifiedSession {
  session_id: string;
  user: {
    name: string;
    uuid?: string | null;
    avatar?: string | null;
  };
  client: {
    name?: string | null;
    platform?: string | null;
    product?: string | null;
  };
  item: {
    title: string;
    type: string;
    library?: string | null;
    year?: string | number | null;
    edition?: string | null;
    thumb?: string | null;
    grandparent_title?: string | null;
    parent_title?: string | null;
  };
  server: {
    id?: number | null;
    name?: string | null;
    service: string;
  };
  state: string;
  playback: {
    progress: number;
    position_seconds?: number | null;
    duration_seconds?: number | null;
    position_text?: string | null;
    duration_text?: string | null;
  };
  quality?: {
    detail?: string | null;
    stream?: string | null;
    container?: string | null;
    video?: string | null;
    audio?: string | null;
    subtitle?: string | null;
    transcode_reason?: string | null;
    bitrate?: number | null;
    is_transcode?: boolean | null;
  };
  network?: {
    location?: string | null;
    ip?: string | null;
    is_public_ip?: boolean | null;
    bandwidth?: string | null;
    latitude?: number | null;
    longitude?: number | null;
  };
  media?: {
    path?: string | null;
    duration_ms?: number | null;
    bitrate_kbps?: number | null;
    width?: number | null;
    height?: number | null;
    aspect_ratio?: string | null;
    audio_channels?: number | null;
    audio_codec?: string | null;
    video_codec?: string | null;
    video_resolution?: string | number | null;
    container?: string | null;
    video_frame_rate?: string | number | null;
    video_profile?: string | null;
    has_voice_activity?: boolean | number | string | null;
    author?: string | null;
    publisher?: string | null;
    isbn?: string | null;
    genres?: string | null;
    chapter_title?: string | null;
    chapter_index?: number | null;
    chapter_count?: number | null;
    player?: string | null;
    abridged?: boolean | null;
    explicit?: boolean | null;
    language?: string | null;
    series?: string | null;
  };
  raw?: string | null;
  original?: unknown;
}

export interface SessionUpdatePayload {
  active_count: number;
  sessions: UnifiedSession[];
  live_services?: string[];
  summary?: Record<string, unknown>;
}

export type SessionUpdateEvent = UnifiedEvent<SessionUpdatePayload>;
