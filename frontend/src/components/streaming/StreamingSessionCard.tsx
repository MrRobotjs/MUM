import { useState, type MouseEvent } from 'react';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { StreamingSourceInfoDialog } from './StreamingSourceInfoDialog';
import { MediaDetailsDialog } from './MediaDetailsDialog';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import { requestJson } from '@/util/apiClient';
import { useAlerts } from '@/contexts/AlertContext';
import { getServiceMeta } from '@/config/mediaServiceMetadata';
import { serverColorStyle } from '@/lib/serverColor';
import { Badge } from '@/components/ui/badge';
import { Link, useNavigate } from '@tanstack/react-router';
import { appLinks, buildUserProfilePath } from '@/router/appLinks';
import { useAuth } from '../../contexts/AuthContext';
import { useServerRoutes } from '@/lib/serverRoutes';
import type { ActiveSession, MediaServiceFeaturesResponse, StreamCardStyle } from '@/types/streaming';
import { ServiceIcon } from '@/components/services/ServiceIcon';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faArrowRight,
  faArrowTurnUp,
  faBan,
  faCircleInfo,
  faCircleNotch,
  faCirclePlay,
  faCode,
  faCopy,
  faEllipsisVertical,
  faFileExport,
  faGears,
  faImage,
  faMessage,
  faPaperPlane,
  faPause,
  faPlay,
  faGaugeHigh
} from '@fortawesome/free-solid-svg-icons';

const StreamInfoDialog = ({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) => {
  return (
    <ResponsiveDialog icon={faCircleInfo} size="md"
      open={open}
      onOpenChange={onOpenChange}
      title="Stream Details"
      description="Understanding playback methods and server status"
    >
      <div className="space-y-4 text-sm">
        <div className="space-y-3">
          <div className="rounded-lg border p-3 border-green-500/20 bg-green-500/5">
            <div className="font-semibold text-green-500 mb-1 flex items-center gap-2">
              <FontAwesomeIcon icon={faCirclePlay} /> Direct Play
            </div>
            <p className="text-muted-foreground">
              The player handles the file natively. Best quality, near-zero server CPU usage.
            </p>
          </div>

          <div className="rounded-lg border p-3 border-green-500/20 bg-green-500/5">
            <div className="font-semibold text-green-400 mb-1 flex items-center gap-2">
              <FontAwesomeIcon icon={faFileExport} /> Direct Stream
            </div>
            <p className="text-muted-foreground">
              The video/audio streams are compatible, but the container (file format) is not.
              The server repackages it on-the-fly. Very low CPU usage.
            </p>
          </div>

          <div className="rounded-lg border p-3 border-amber-500/20 bg-amber-500/5">
            <div className="font-semibold text-amber-500 mb-1 flex items-center gap-2">
              <FontAwesomeIcon icon={faGears} /> Transcode
            </div>
            <p className="text-muted-foreground mb-2">
              The server is converting video or audio on-the-fly. High CPU/GPU usage.
            </p>
            <div className="grid grid-cols-1 gap-2 text-xs">
              <div className="flex items-center gap-2">
                <span className="font-medium text-amber-400">Active:</span>
                <span className="opacity-80">Server is currently processing segments.</span>
              </div>
              <div className="flex items-center gap-2">
                <span className="font-medium text-green-500">Throttled:</span>
                <span className="opacity-80">Buffer is full, server is resting (Good).</span>
              </div>
              <div className="flex items-center gap-2">
                <span className="font-medium text-blue-500">Speed:</span>
                <span className="opacity-80">Conversion speed vs playback (1.0 = Realtime).</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </ResponsiveDialog>
  );
};

const BandwidthInfoDialog = ({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) => {
  return (
    <ResponsiveDialog icon={faGaugeHigh}
      open={open}
      onOpenChange={onOpenChange}
      title="Bandwidth and Measured"
      description="Why this stream shows two rates"
    >
      <div className="space-y-4 text-sm">
        <div className="space-y-3">
          <div className="rounded-lg border p-3 border-green-500/20 bg-green-500/5">
            <div className="font-semibold text-green-500 mb-1">Bandwidth</div>
            <p className="text-muted-foreground">
              The rate this stream is expected to use: the file&apos;s bitrate, or the player&apos;s limit when that is lower.
              This is the figure added up in the Activity totals, so streams from every media service compare like for like.
            </p>
          </div>
          <div className="rounded-lg border p-3 border-amber-500/20 bg-amber-500/5">
            <div className="font-semibold text-amber-500 mb-1">Measured</div>
            <p className="text-muted-foreground mb-2">
              The rate the media server actually sent over the last moments, as it reports it. It is often lower than Bandwidth:
            </p>
            <ul className="list-disc space-y-1 pl-5 text-muted-foreground">
              <li>The server sends video in bursts and the average includes the pauses between them.</li>
              <li>Once the player&apos;s buffer is full, the server waits before sending more.</li>
              <li>A transcode can come out smaller than its target for calm scenes.</li>
            </ul>
            <p className="text-muted-foreground mt-2">It is not the viewer&apos;s connection speed.</p>
          </div>
        </div>
      </div>
    </ResponsiveDialog>
  );
};

const formatRawPayload = (payload?: string) => {
  if (!payload) return '';
  try {
    const parsed = JSON.parse(payload);
    return JSON.stringify(parsed, null, 2);
  } catch {
    return payload;
  }
};

const PayloadDialog = ({
  open,
  onOpenChange,
  payload,
  onCopy,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  payload?: string;
  onCopy: () => void;
}) => {
  const formattedPayload = formatRawPayload(payload);
  return (
    <ResponsiveDialog icon={faCode} size="lg"
      open={open}
      onOpenChange={onOpenChange}
      title="Raw Stream Payload"
      description="Provider diagnostics captured for this session; sensitive and unsupported fields are omitted"
    >
      {formattedPayload ? (
        <div className="space-y-3">
          <div className="flex items-center justify-end">
            <Button variant="outline" size="sm" onClick={onCopy}>
              <FontAwesomeIcon icon={faCopy} className="mr-2" />
              Copy to Clipboard
            </Button>
          </div>
          <div className="rounded-lg border border-border/60 bg-muted/40 p-3">
            <pre className="max-h-[60vh] overflow-auto whitespace-pre-wrap wrap-break-word text-xs text-foreground">
              {formattedPayload}
            </pre>
          </div>
        </div>
      ) : (
        <div className="rounded-lg border border-border/60 bg-muted/40 p-3 text-sm text-muted-foreground">
          No raw payload available for this session.
        </div>
      )}
    </ResponsiveDialog>
  );
};

interface StreamingSessionCardProps {
  session: ActiveSession;
  cardStyle?: StreamCardStyle;
  /** Stops the stream; without it the card offers no Terminate Stream. */
  onTerminate?: (session: ActiveSession) => void;
  serviceFeatures?: MediaServiceFeaturesResponse['data'] | null;
}

const getStateColor = (state?: string) => {
  const normalized = state?.toLowerCase();
  if (normalized === 'playing' || normalized === 'listening' || normalized === 'active') return 'text-green-500 bg-green-500';
  if (normalized === 'paused') return 'text-amber-500 bg-amber-500';
  if (normalized === 'buffering') return 'text-blue-500 bg-blue-500';
  return 'text-gray-500 bg-gray-500';
};

type JellyfinRawSession = {
  UserId?: string;
  PlayState?: { AudioStreamIndex?: number };
  NowPlayingItem?: {
    MediaStreams?: Array<{
      Type?: string;
      Index?: number;
      Codec?: string;
      Channels?: number;
      ChannelLayout?: string;
    }>;
  };
  TranscodingInfo?: {
    AudioCodec?: string;
    AudioChannels?: number;
    IsAudioDirect?: boolean;
  };
};

const normalizeChannels = (channelLayout?: string, channels?: number) => {
  if (channelLayout && channelLayout.trim()) return channelLayout.trim();
  if (!channels || !Number.isFinite(channels)) return undefined;
  if (channels === 6) return '5.1';
  if (channels === 8) return '7.1';
  if (channels === 2) return '2.0';
  if (channels === 1) return '1.0';
  return `${channels}ch`;
};

const formatCodecAndChannels = (codec?: string, channelLayout?: string, channels?: number) => {
  const normalizedCodec = codec?.trim();
  if (!normalizedCodec) return undefined;
  const codecLabel = normalizedCodec.toUpperCase();
  const channelsLabel = normalizeChannels(channelLayout, channels);
  return channelsLabel ? `${codecLabel} ${channelsLabel}` : codecLabel;
};

const tryBuildJellyfinAudioTranscodeLabel = (rawDataJson?: string) => {
  if (!rawDataJson) return undefined;
  try {
    const parsed = JSON.parse(rawDataJson) as unknown;
    const sessionObject: JellyfinRawSession | undefined =
      typeof parsed === 'object' && parsed !== null && 'Data' in (parsed as Record<string, unknown>)
        ? (((parsed as { Data?: unknown[] }).Data?.[0] as JellyfinRawSession | undefined) ?? undefined)
        : (parsed as JellyfinRawSession);

    if (!sessionObject) return undefined;

    const audioStreamIndex = sessionObject.PlayState?.AudioStreamIndex;
    const mediaStreams = sessionObject.NowPlayingItem?.MediaStreams ?? [];
    const audioStreams = mediaStreams.filter((s) => (s.Type ?? '').toLowerCase() === 'audio');
    const sourceStream =
      (audioStreamIndex !== undefined ? audioStreams.find((s) => s.Index === audioStreamIndex) : undefined) ??
      audioStreams[0];

    const source = formatCodecAndChannels(sourceStream?.Codec, sourceStream?.ChannelLayout, sourceStream?.Channels);
    const target = formatCodecAndChannels(
      sessionObject.TranscodingInfo?.AudioCodec,
      undefined,
      sessionObject.TranscodingInfo?.AudioChannels
    );

    if (source && target) return `${source} -> ${target}`;
    return source ?? target;
  } catch {
    return undefined;
  }
};

const tryExtractJellyfinUserId = (rawDataJson?: string) => {
  if (!rawDataJson) return undefined;
  try {
    const parsed = JSON.parse(rawDataJson) as unknown;
    const sessionObject: JellyfinRawSession | undefined =
      typeof parsed === 'object' && parsed !== null && 'Data' in (parsed as Record<string, unknown>)
        ? (((parsed as { Data?: unknown[] }).Data?.[0] as JellyfinRawSession | undefined) ?? undefined)
        : (parsed as JellyfinRawSession);
    const userId = sessionObject?.UserId;
    return typeof userId === 'string' && userId.trim() ? userId.trim() : undefined;
  } catch {
    return undefined;
  }
};

const tryExtractAudiobookshelfAuthor = (rawDataJson?: string) => {
  if (!rawDataJson) return undefined;
  try {
    const parsed = JSON.parse(rawDataJson) as {
      displayAuthor?: string | null;
      mediaMetadata?: {
        authors?: Array<{ name?: string | null } | string> | null;
      } | null;
    };
    if (parsed.displayAuthor && parsed.displayAuthor.trim()) {
      return parsed.displayAuthor.trim();
    }
    const authors = parsed.mediaMetadata?.authors ?? [];
    if (Array.isArray(authors) && authors.length > 0) {
      const firstAuthor = authors[0];
      if (typeof firstAuthor === 'string' && firstAuthor.trim()) {
        return firstAuthor.trim();
      }
      if (typeof firstAuthor === 'object' && firstAuthor?.name) {
        return String(firstAuthor.name).trim();
      }
    }
    return undefined;
  } catch {
    return undefined;
  }
};

const parseTimestampToSeconds = (value?: string) => {
  if (!value) return 0;
  const parts = value
    .split(':')
    .map((part) => Number(part.trim()))
    .filter((part) => !Number.isNaN(part));
  if (parts.length === 3) {
    const [hours, minutes, seconds] = parts;
    return hours * 3600 + minutes * 60 + seconds;
  }
  if (parts.length === 2) {
    const [minutes, seconds] = parts;
    return minutes * 60 + seconds;
  }
  if (parts.length === 1) {
    return parts[0];
  }
  return 0;
};

const formatRemainingTime = (seconds: number) => {
  if (!Number.isFinite(seconds) || seconds <= 0) return '';
  const totalMinutes = Math.ceil(seconds / 60);
  if (totalMinutes >= 60) {
    const hours = Math.floor(totalMinutes / 60);
    const minutes = totalMinutes % 60;
    return minutes > 0 ? `${hours}h ${minutes}m left` : `${hours}h left`;
  }
  return `${totalMinutes}m left`;
};

export const StreamingSessionCard = ({
  session,
  cardStyle = 'detailed',
  onTerminate,
  serviceFeatures
}: StreamingSessionCardProps) => {
  const routes = useServerRoutes();
  const { hasPermission } = useAuth();
  const seesPlaces = hasPermission('see_ip_addresses');
  const [showStreamInfo, setShowStreamInfo] = useState(false);
  const [showBandwidthInfo, setShowBandwidthInfo] = useState(false);
  const [showSendMessage, setShowSendMessage] = useState(false);
  const [showSourceInfo, setShowSourceInfo] = useState(false);
  const [showPayload, setShowPayload] = useState(false);
  const [showMediaDetails, setShowMediaDetails] = useState(false);
  const [sendMessageText, setSendMessageText] = useState('');
  const [sendMessageHeader, setSendMessageHeader] = useState('MUM');
  const [sendMessageTimeoutSeconds, setSendMessageTimeoutSeconds] = useState<string>('');
  const [sendingMessage, setSendingMessage] = useState(false);
  const [failedAvatar,setFailedAvatar]=useState<string|null>(null);
  const navigate = useNavigate();
  const normalizedState = session.state?.toLowerCase();
  const stateColor = getStateColor(session.state);
  const streamDetailLower = (session.stream_detail ?? '').toLowerCase();
  const isTranscoding = streamDetailLower.includes('transcode') || session.is_transcode_calc;
  const directMethodLabel = streamDetailLower.includes('direct play')
    ? 'Direct Play'
    : streamDetailLower.includes('direct stream')
      ? 'Direct Stream'
      : 'Unknown';
  const isAudioOnlyVideo = (session.video_detail ?? '').toLowerCase() === 'audio only';
  const hideVideoStreamStatus =
    isAudioOnlyVideo || (session.media_type ?? '').toLowerCase() === 'track';
  const normalizedServiceType = (session.service_type ?? '').toLowerCase();
  const serviceMeta = getServiceMeta(session.service_type);
  const isAudiobookshelf = normalizedServiceType === 'audiobookshelf';
  const supportsSessionMessage = Boolean(
    normalizedServiceType &&
    serviceFeatures?.[normalizedServiceType]?.features?.includes('session_message')
  );

  const jellyfinAudioTranscodeLabel =
    normalizedServiceType === 'jellyfin' ? tryBuildJellyfinAudioTranscodeLabel(session.raw_data_json) : undefined;
  const resolvedAudioDetail =
    session.audio_detail && !session.audio_detail.toLowerCase().includes('unknown audio')
      ? session.audio_detail
      : jellyfinAudioTranscodeLabel ?? session.audio_detail;
  const { success, error: showError } = useAlerts();
  const canNavigateToUserProfile = hasPermission('view_users') && Boolean(session.service_user_uuid?.trim() || session.mum_user_uuid?.trim());
  const avatarBgClass = serviceMeta.palette?.avatar ?? 'bg-muted-foreground/20';
  const avatarTextClass = serviceMeta.palette?.avatar ? 'text-white' : 'text-muted-foreground';
  const sessionSource = session.source === 'ws' ? 'ws' : 'http';
  const sourceBadgeClass =
    sessionSource === 'ws'
      ? 'border-emerald-500/40 text-emerald-600'
      : 'border-sky-500/40 text-sky-600';
  const sourceBadgeHoverClass =
    sessionSource === 'ws' ? 'hover:bg-emerald-500/10' : 'hover:bg-sky-500/10';
  const audiobookshelfAuthor = isAudiobookshelf
    ? session.parent_title ?? tryExtractAudiobookshelfAuthor(session.raw_data_json)
    : undefined;
  const plexEdition = normalizedServiceType === 'plex' ? session.edition : undefined;
  const playerPlatformLabel =
    normalizedServiceType === 'plex'
      ? (session.product || session.player_platform)
      : session.player_platform;
  const isEpisode = (session.media_type ?? '').toLowerCase() === 'episode';
  const mediaTypeLabel =
    session.media_type?.toLowerCase() === 'musicvideo' ? 'Music Video' : session.media_type;
  const compactPrimaryTitle = session.media_title || 'Unknown Title';
  // The title opens MUM's page for the item when the server matched one.
  const mediaLink = session.media_link;
  const mediaSlug = mediaLink ? routes.slugFor(mediaLink.server_id) : undefined;
  const mediaDestination = mediaLink && mediaSlug && hasPermission('view_libraries')
    ? (mediaLink.episode_id === null
      ? appLinks.media(mediaSlug, mediaLink.library_id, mediaLink.media_id)
      : appLinks.episode(mediaSlug, mediaLink.library_id, mediaLink.media_id, mediaLink.episode_id))
    : undefined;
  const linkedTitle = (text: string) => mediaDestination
    ? <Link {...mediaDestination} className="underline-offset-4 hover:underline" onClick={(e) => e.stopPropagation()}>{text}</Link>
    : text;
  const compactSecondaryTitle = isEpisode
    ? [session.grandparent_title, session.parent_title].filter(Boolean).join(' - ')
    : [session.grandparent_title, session.parent_title, session.year, mediaTypeLabel]
      .filter(Boolean)
      .join(' • ');
  const compactCurrentSeconds = parseTimestampToSeconds(session.current_time);
  const compactDurationSeconds = parseTimestampToSeconds(session.duration);
  const compactRemainingTime = formatRemainingTime(
    Math.max(0, compactDurationSeconds - compactCurrentSeconds)
  );
  const progressPercent = Number.isFinite(session.progress) ? Math.max(0, Math.min(100, session.progress)) : 0;

  const handleUserProfileClick = async (e: MouseEvent<HTMLAnchorElement>) => {
    e.preventDefault();
    e.stopPropagation();

    const uuid = session.service_user_uuid?.trim() || session.mum_user_uuid?.trim();
    if (!uuid) {
      showError('User profile not available for this session.');
      return;
    }

    const expectedExternalId =
      normalizedServiceType === 'jellyfin' ? tryExtractJellyfinUserId(session.raw_data_json) : undefined;

    if (expectedExternalId) {
      try {
        const response = await requestJson<{ data?: { external_user_id?: string | null; external_user_alt_id?: string | null } }>(
          `/api/users/${uuid}`
        );
        const externalUserId = response?.data?.external_user_id ? String(response.data.external_user_id) : null;
        const externalUserAltId = response?.data?.external_user_alt_id ? String(response.data.external_user_alt_id) : null;
        const matches = expectedExternalId === externalUserId || expectedExternalId === externalUserAltId;
        if (!matches) {
          showError('Session user ID did not match the linked service user for this profile.');
          return;
        }
      } catch (error) {
        showError('Failed to verify user profile: ' + String(error));
        return;
      }
    }

    navigate({ to: buildUserProfilePath({ uuid, username: session.user, server_nickname: session.server_name }) });
  };

  const handleCopyRawPayload = async () => {
    const formattedPayload = formatRawPayload(session.raw_data_json);
    if (!formattedPayload) {
      showError('No raw payload available for this session.');
      return;
    }

    try {
      await navigator.clipboard.writeText(formattedPayload);
      success('Raw payload copied to clipboard.');
    } catch (error) {
      showError('Failed to copy raw payload: ' + String(error));
    }
  };

  const handleSendMessage = async () => {
    const text = sendMessageText.trim();
    if (!text) {
      showError('Message cannot be empty');
      return;
    }

    const header = sendMessageHeader.trim();
    const timeoutParsed = sendMessageTimeoutSeconds.trim()
      ? Number(sendMessageTimeoutSeconds.trim())
      : null;
    const timeoutSeconds =
      timeoutParsed && Number.isFinite(timeoutParsed) && timeoutParsed > 0
        ? timeoutParsed
        : null;

    try {
      setSendingMessage(true);
      await requestJson('/api/streaming/message', {
        method: 'POST',
        body: JSON.stringify({
          session_key: session.session_key,
          service_type: session.service_type,
          server_name: session.server_name,
          text,
          header: header || undefined,
          timeout_seconds: timeoutSeconds ?? undefined,
        }),
      });
      success(`Message sent to ${session.user}`);
      setShowSendMessage(false);
      setSendMessageText('');
      setSendMessageHeader('MUM');
      setSendMessageTimeoutSeconds('');
    } catch (error) {
      showError('Failed to send message: ' + String(error));
    } finally {
      setSendingMessage(false);
    }
  };

  if (cardStyle === 'compact') {
    return (
      <div className="group relative overflow-hidden rounded-xl border border-border/50 bg-surface shadow-md transition-all duration-300 hover:shadow-lg">
        <StreamingSourceInfoDialog open={showSourceInfo} onOpenChange={setShowSourceInfo} />
        <div className={`absolute inset-0 ${serviceMeta.streamingGradient ?? 'bg-linear-to-r from-muted/40 via-surface to-surface'} opacity-35 pointer-events-none`} />

        <div className="relative z-10 flex min-h-27 items-center gap-3 p-2.5">
          <div className="relative h-23 w-15.5 shrink-0 overflow-hidden rounded-md bg-muted ring-1 ring-border/60 shadow-sm">
            {session.thumb_url ? (
              <img
                key={session.thumb_url}
                src={session.thumb_url}
                alt={session.media_title}
                className="h-full w-full object-cover"
                onError={(e) => { e.currentTarget.style.display = 'none'; }}
              />
            ) : (
              <div className="flex h-full w-full items-center justify-center text-muted-foreground">
                <FontAwesomeIcon icon={faImage} />
              </div>
            )}
            {normalizedState === 'paused' && (
              <div className="absolute inset-0 flex items-center justify-center bg-black/40">
                <FontAwesomeIcon icon={faPause} className="text-sm text-white/90" />
              </div>
            )}
          </div>

          <div className="min-w-0 flex-1">
            {/* Only the top rows sit beside the badge and menu in the corner. */}
            <div className="pr-16">
              <h3 className="truncate text-sm font-semibold leading-tight text-surface-foreground" title={compactPrimaryTitle}>
                {linkedTitle(compactPrimaryTitle)}
              </h3>
              <div className="truncate text-[11px] text-muted-foreground" title={compactSecondaryTitle || undefined}>
                {compactSecondaryTitle || [session.year, mediaTypeLabel].filter(Boolean).join(' • ') || '\u00A0'}
              </div>

              <div className="mt-0.5 flex items-center gap-1 truncate text-[10px] text-muted-foreground/80">
                <ServiceIcon serviceType={session.service_type} className="h-3 w-3 shrink-0" />
                <span className="truncate font-medium">{session.server_name || serviceMeta.label}</span>
                <span className="text-muted-foreground/50">•</span>
                {canNavigateToUserProfile ? (
                  <a
                    href={buildUserProfilePath({
                      uuid: session.service_user_uuid ?? session.mum_user_uuid ?? '',
                      username: session.user,
                      server_nickname: session.server_name,
                    })}
                    onClick={(e) => void handleUserProfileClick(e)}
                    className="truncate text-primary hover:underline"
                    title="Open user profile"
                  >
                    {session.user}
                  </a>
                ) : (
                  <span className="truncate">{session.user}</span>
                )}
                {session.profile_name && session.profile_name !== session.user ? <span className="truncate" title="Tofa profile">· {session.profile_name}</span> : null}
              </div>
            </div>

            <div className="mt-1 flex items-center gap-2 text-[10px]">
              <span className={`${stateColor.split(' ')[0]} font-semibold uppercase tracking-wide`}>
                {normalizedState === 'playing' || normalizedState === 'active' ? <FontAwesomeIcon icon={faPlay} className="mr-1 text-[9px]" /> : null}
                {normalizedState === 'paused' ? <FontAwesomeIcon icon={faPause} className="mr-1 text-[9px]" /> : null}
                {normalizedState === 'buffering' ? <FontAwesomeIcon icon={faCircleNotch} spin className="mr-1 text-[9px]" /> : null}
                {session.state || 'Unknown'}
              </span>
              <span className="truncate text-muted-foreground">
                {isTranscoding ? (
                  <button
                    type="button"
                    onClick={() => setShowStreamInfo(true)}
                    className="cursor-pointer text-amber-500 hover:text-amber-400"
                    title="View stream details"
                  >
                    Transcode
                  </button>
                ) : (
                  <span className="text-emerald-600">{directMethodLabel}</span>
                )}
              </span>
            </div>

            <div className="mt-1 flex items-center justify-between gap-2 text-[10px] text-muted-foreground">
              <span className="truncate">
                {session.player_title || 'Unknown Player'}
                {playerPlatformLabel ? ` • ${playerPlatformLabel}` : ''}
              </span>
              <span className="shrink-0 font-mono">{session.current_time} / {session.duration}</span>
            </div>

            <div className="mt-0.5 flex items-center justify-between gap-2 text-[10px]">
              <span className="truncate text-muted-foreground">{session.bandwidth_detail || session.quality_detail || 'Unknown quality'}</span>
              <span className="shrink-0 font-semibold text-foreground/90">{compactRemainingTime || `${progressPercent.toFixed(0)}%`}</span>
            </div>
          </div>

          <div className="absolute right-2 top-2 z-10 flex items-center gap-1">
            <Badge
              asChild
              variant="outline"
              className={`h-6 cursor-pointer px-1.5 text-[10px] ${sourceBadgeClass} ${sourceBadgeHoverClass}`}
            >
              <button
                type="button"
                onClick={() => setShowSourceInfo(true)}
                aria-label="Explain WS and HTTP stream badges"
              >
                {sessionSource === 'ws' ? 'WS' : 'HTTP'}
              </button>
            </Badge>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-7 w-7 rounded-full text-muted-foreground hover:bg-muted hover:text-foreground"
                >
                  <FontAwesomeIcon icon={faEllipsisVertical} />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>Session Controls</DropdownMenuLabel>
                <DropdownMenuSeparator />
                {supportsSessionMessage && (
                  <DropdownMenuItem
                    onClick={() => {
                      setSendMessageText('');
                      setSendMessageHeader('MUM');
                      setSendMessageTimeoutSeconds('');
                      setShowSendMessage(true);
                    }}
                  >
                    <FontAwesomeIcon icon={faMessage} className="mr-2" />
                    Send Message
                  </DropdownMenuItem>
                )}
                <DropdownMenuItem onClick={() => setShowMediaDetails(true)}>
                  <FontAwesomeIcon icon={faCircleInfo} className="mr-2" />
                  Details
                </DropdownMenuItem>
                {seesPlaces && <DropdownMenuItem onClick={() => setShowPayload(true)}>
                  <FontAwesomeIcon icon={faCode} className="mr-2" />
                  Payload
                </DropdownMenuItem>}
                {onTerminate && (
                  <DropdownMenuItem
                    onClick={() => onTerminate(session)}
                    className="text-red-600 focus:text-red-600 focus:bg-red-100 dark:focus:bg-red-900/20"
                  >
                    <FontAwesomeIcon icon={faBan} className="mr-2" />
                    Terminate Stream
                  </DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>

        <div className="h-1 w-full bg-muted/70">
          <div
            className={`h-full transition-all duration-500 ease-out ${stateColor.split(' ')[1]}`}
            style={{ width: `${progressPercent}%` }}
          />
        </div>

        <ResponsiveDialog icon={faMessage}
          open={showSendMessage}
          onOpenChange={(value) => {
            if (!value) setShowSendMessage(false);
          }}
          title="Send Message"
          description={`Send a message to ${session.user}'s player.`}
          footer={[
            <Button
              key="cancel"
              variant="outline"
              onClick={() => setShowSendMessage(false)}
              disabled={sendingMessage}
            >
              Cancel
            </Button>,
            <Button
              key="send"
              onClick={handleSendMessage}
              disabled={sendingMessage || !sendMessageText.trim()}
              className="gap-2"
            >
              <FontAwesomeIcon icon={faPaperPlane} />
              Send
            </Button>,
          ]}
        >
          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <label className="text-sm font-medium text-foreground">Header</label>
                <Input
                  value={sendMessageHeader}
                  onChange={(e) => setSendMessageHeader(e.target.value)}
                  placeholder="MUM"
                  disabled={sendingMessage}
                />
              </div>
              <div className="space-y-1">
                <label className="text-sm font-medium text-foreground">Timeout (seconds)</label>
                <Input
                  type="number"
                  min={1}
                  step={0.1}
                  value={sendMessageTimeoutSeconds}
                  onChange={(e) => setSendMessageTimeoutSeconds(e.target.value)}
                  placeholder="e.g. 5"
                  disabled={sendingMessage}
                />
              </div>
            </div>

            <div className="space-y-1">
              <label className="text-sm font-medium text-foreground">
                Message <span className="text-destructive">*</span>
              </label>
              <Textarea
                rows={4}
                placeholder="Type your message…"
                value={sendMessageText}
                onChange={(e) => setSendMessageText(e.target.value)}
                className="resize-none"
                required
              />
            </div>
            <p className="text-sm text-muted-foreground">
              Supported for Jellyfin/Emby sessions.
            </p>
          </div>
        </ResponsiveDialog>

        <StreamInfoDialog open={showStreamInfo} onOpenChange={setShowStreamInfo} />
        <PayloadDialog
          open={showPayload}
          onOpenChange={setShowPayload}
          payload={session.raw_data_json}
          onCopy={handleCopyRawPayload}
        />
        <MediaDetailsDialog
          open={showMediaDetails}
          onOpenChange={setShowMediaDetails}
          session={session}
        />
      </div>
    );
  }

  return (
    <div
      style={serverColorStyle(session.service_type, routes.servers.find(server => session.media_link ? String(server.id) === String(session.media_link.server_id) : server.service_type === session.service_type && server.server_nickname === session.server_name)?.color)}
      className={`group relative flex h-full flex-col overflow-hidden rounded-xl bg-surface shadow-lg transition-all duration-300 hover:shadow-xl sm:rounded-2xl border border-border/50`}
    >
      <StreamingSourceInfoDialog open={showSourceInfo} onOpenChange={setShowSourceInfo} />
      {/* Background Gradient & Border Helper */}
      <div className={`absolute inset-0 ${serviceMeta.streamingGradient ?? 'bg-linear-to-br via-surface to-surface from-muted/50'} pointer-events-none`} />

      {/* Main Content Container */}
      <div className="relative z-10 flex h-full flex-col text-surface-foreground">

        {/* --- Header Section: Poster + Title --- */}
        <div className="flex gap-4 p-4 pb-3">
          {/* Poster */}
          <div className="relative h-24 w-16 shrink-0 overflow-hidden rounded-md bg-muted shadow-md sm:h-32 sm:w-24">
            {session.thumb_url ? (
              <img
                key={session.thumb_url}
                src={session.thumb_url}
                alt={session.media_title}
                className="h-full w-full object-cover opacity-90 transition-opacity hover:opacity-100"
                onError={(e) => { e.currentTarget.style.display = 'none'; }}
              />
            ) : (
              <div className="flex h-full w-full items-center justify-center text-muted-foreground">
                <FontAwesomeIcon icon={faImage} size="lg" />
              </div>
            )}

            {/* Play/Pause Overlay Icon on Poster */}
            <div className="absolute inset-0" />
          </div>

          {/* Title Info */}
          <div className="flex min-w-0 flex-1 flex-col justify-center gap-0.5">
            <h3 className="line-clamp-2 text-lg font-bold leading-tight text-surface-foreground sm:text-xl" title={session.media_title || ''}>
              {linkedTitle(session.media_title)}
            </h3>

            <div className="flex flex-col text-sm text-muted-foreground sm:text-base">
              {session.grandparent_title && (
                <span className="truncate opacity-90" title={`${session.grandparent_title}${session.parent_title ? ` - ${session.parent_title}` : ''}`}>{session.grandparent_title} {session.parent_title ? `- ${session.parent_title}` : ''}</span>
              )}
              {plexEdition && (
                <span className="truncate opacity-90 text-xs sm:text-sm" title={plexEdition}>{plexEdition}</span>
              )}
              <div className="flex items-center gap-2 text-xs text-muted-foreground/80 sm:text-sm">
                {session.year && <span>{session.year}</span>}
                {session.media_type && (
                  <>
                    {session.year ? <span className="text-muted-foreground/60">•</span> : null}
                    <span className="capitalize">
                      {session.media_type.toLowerCase() === 'musicvideo' ? 'Music Video' : session.media_type}
                    </span>
                  </>
                )}
              </div>
              {audiobookshelfAuthor && (
                <div className="text-xs text-muted-foreground/80 sm:text-sm">
                  by <span className="text-foreground/90">{audiobookshelfAuthor}</span>
                </div>
              )}
                <div className="flex items-center gap-2 text-[10px] text-muted-foreground/70 sm:text-xs mt-1">
                  <span className="inline-flex items-center gap-1 text-[10px] uppercase tracking-widest text-muted-foreground/70">
                    <ServiceIcon
                      serviceType={session.service_type}
                      className="w-3 h-3 text-[10px]"
                    />
                    {session.server_name || serviceMeta.label}
                  </span>
                  <Badge
                  asChild
                  variant="outline"
                  className={`text-[10px] px-1.5 py-0 cursor-pointer ${sourceBadgeClass} ${sourceBadgeHoverClass}`}
                >
                  <button
                    type="button"
                    onClick={() => setShowSourceInfo(true)}
                    aria-label="Explain WS and HTTP stream badges"
                  >
                    {sessionSource === 'ws' ? 'WS' : 'HTTP'}
                  </button>
                </Badge>
              </div>
            </div>
          </div>

          {/* Terminate Action (Dropdown) */}
          <div className="absolute top-3 right-3 text-white">
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-8 w-8 rounded-full text-muted-foreground hover:bg-muted hover:text-foreground"
                >
                  <FontAwesomeIcon icon={faEllipsisVertical} />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>Session Controls</DropdownMenuLabel>
                <DropdownMenuSeparator />
                {supportsSessionMessage && (
                  <DropdownMenuItem
                    onClick={() => {
                      setSendMessageText('');
                      setSendMessageHeader('MUM');
                      setSendMessageTimeoutSeconds('');
                      setShowSendMessage(true);
                    }}
                  >
                    <FontAwesomeIcon icon={faMessage} className="mr-2" />
                    Send Message
                  </DropdownMenuItem>
                )}
                <DropdownMenuItem
                  onClick={() => setShowMediaDetails(true)}
                >
                  <FontAwesomeIcon icon={faCircleInfo} className="mr-2" />
                  Details
                </DropdownMenuItem>
                {seesPlaces && <DropdownMenuItem
                  onClick={() => setShowPayload(true)}
                >
                  <FontAwesomeIcon icon={faCode} className="mr-2" />
                  Payload
                </DropdownMenuItem>}
                {onTerminate && (
                  <DropdownMenuItem
                    onClick={() => onTerminate(session)}
                    className="text-red-600 focus:text-red-600 focus:bg-red-100 dark:focus:bg-red-900/20"
                  >
                    <FontAwesomeIcon icon={faBan} className="mr-2" />
                    Terminate Stream
                  </DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>

        <ResponsiveDialog icon={faMessage}
          open={showSendMessage}
          onOpenChange={(value) => {
            if (!value) setShowSendMessage(false);
          }}
          title="Send Message"
          description={`Send a message to ${session.user}'s player.`}
          footer={[
            <Button
              key="cancel"
              variant="outline"
              onClick={() => setShowSendMessage(false)}
              disabled={sendingMessage}
            >
              Cancel
            </Button>,
            <Button
              key="send"
              onClick={handleSendMessage}
              disabled={sendingMessage || !sendMessageText.trim()}
              className="gap-2"
            >
              <FontAwesomeIcon icon={faPaperPlane} />
              Send
            </Button>,
          ]}
        >
          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <label className="text-sm font-medium text-foreground">Header</label>
                <Input
                  value={sendMessageHeader}
                  onChange={(e) => setSendMessageHeader(e.target.value)}
                  placeholder="MUM"
                  disabled={sendingMessage}
                />
              </div>
              <div className="space-y-1">
                <label className="text-sm font-medium text-foreground">Timeout (seconds)</label>
                <Input
                  type="number"
                  min={1}
                  step={0.1}
                  value={sendMessageTimeoutSeconds}
                  onChange={(e) => setSendMessageTimeoutSeconds(e.target.value)}
                  placeholder="e.g. 5"
                  disabled={sendingMessage}
                />
              </div>
            </div>

            <div className="space-y-1">
              <label className="text-sm font-medium text-foreground">
                Message <span className="text-destructive">*</span>
              </label>
              <Textarea
                rows={4}
                placeholder="Type your message…"
                value={sendMessageText}
                onChange={(e) => setSendMessageText(e.target.value)}
                className="resize-none"
                required
              />
            </div>
            <p className="text-sm text-muted-foreground">
              Supported for Jellyfin/Emby sessions.
            </p>
          </div>
        </ResponsiveDialog>

        {/* --- Progress Bar --- */}
        {/* Progress Header with State, Time, and Percentage */}
        <div className="flex items-center justify-between bg-transparent px-4 py-1.5 backdrop-blur-sm text-[10px] uppercase font-bold tracking-wider text-muted-foreground">
          <div className="flex items-center gap-2">
            <span className={`${stateColor.split(' ')[0]}`}>
              {normalizedState === 'playing' || normalizedState === 'active' ? <FontAwesomeIcon icon={faPlay} className="mr-1" /> : null}
              {normalizedState === 'paused' ? <FontAwesomeIcon icon={faPause} className="mr-1" /> : null}
              {normalizedState === 'buffering' ? <FontAwesomeIcon icon={faCircleNotch} spin className="mr-1" /> : null}
              {session.state}
            </span>
            <span className="text-muted-foreground/50">|</span>
            <span>{session.current_time} / {session.duration}</span>
          </div>
          <span>{session.progress?.toFixed(0)}%</span>
        </div>

        <div className="relative h-1 w-full bg-muted">
          <div
            className={`absolute left-0 top-0 h-full transition-all duration-500 ease-out ${stateColor.split(' ')[1]}`}
            style={{ width: `${session.progress || 0}%` }}
          />
        </div>

        {/* --- Technical Details Section --- */}
        <div className="flex flex-1 flex-col gap-2 p-4 backdrop-blur-sm">
          {/* Quality Line */}
          <div className="flex items-start gap-3 text-xs sm:text-sm">
            <span className="min-w-10 font-medium text-muted-foreground">Quality</span>
            <span className="text-foreground/90 font-medium">
              {session.quality_detail || 'Unknown'}
            </span>
          </div>

          {/* Bandwidth Line */}
          <div className="flex items-start gap-3 text-xs sm:text-sm">
            <span className="min-w-10 font-medium text-muted-foreground">Bandwidth</span>
            <span className="text-foreground/90 font-medium">
              {session.bandwidth_detail || 'Unknown'}
              {session.measured_bandwidth_detail ? (
                <span className="text-muted-foreground font-normal">
                  {' · Measured '}{session.measured_bandwidth_detail}{' '}
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      setShowBandwidthInfo(true);
                    }}
                    className="hover:text-foreground transition-colors focus:outline-none"
                    title="What does this mean?"
                    aria-label="What do Bandwidth and Measured mean?"
                  >
                    <FontAwesomeIcon icon={faCircleInfo} className="text-[10px]" />
                  </button>
                </span>
              ) : null}
            </span>
          </div>

          {/* Container Line */}
          <div className="flex items-start gap-3 text-xs sm:text-sm">
            <span className="min-w-10 font-medium text-muted-foreground">Container</span>
            <span className="text-foreground/90 font-medium">
              {session.container_detail || 'Unknown'}
            </span>
          </div>

          {/* Video Line */}
          <div className="flex items-start gap-3 text-xs sm:text-sm">
            <span className="min-w-10 font-medium text-muted-foreground">Video</span>
            <div className="flex flex-col">
              <span className="text-foreground/90 font-medium">
                {session.video_detail || 'Unknown Video'}
              </span>
              {!hideVideoStreamStatus ? (
                <span className="flex items-center gap-1 text-[11px] sm:text-xs text-muted-foreground">
                  <FontAwesomeIcon icon={faArrowTurnUp} className="text-[10px] transform rotate-90" />
                  {isTranscoding ? (
                    <span className="text-amber-400 flex items-center gap-1">
                      <span className="flex items-center gap-1">
                        Transcode {session.transcode_reason ? `(${session.transcode_reason})` : ''}
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            setShowStreamInfo(true);
                          }}
                          className="hover:text-amber-300 transition-colors focus:outline-none"
                          title="What does this mean?"
                        >
                          <FontAwesomeIcon icon={faCircleInfo} className="text-[10px]" />
                        </button>
                      </span>
                      {session.transcode_throttled !== undefined || session.transcode_speed !== undefined ? (
                        <span className="text-gray-500 flex items-center gap-1 ml-1">
                          ({session.transcode_throttled ? 'Throttled' : 'Active'}
                          {session.transcode_speed !== undefined && session.transcode_speed > 0 ? `, Speed: ${session.transcode_speed.toFixed(1)}` : ''})
                        </span>
                      ) : null}
                    </span>
                  ) : (
                    <span className="text-green-400 flex items-center gap-1">
                      {directMethodLabel}
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          setShowStreamInfo(true);
                        }}
                        className="hover:text-green-300 transition-colors focus:outline-none"
                        title="What does this mean?"
                      >
                        <FontAwesomeIcon icon={faCircleInfo} className="text-[10px]" />
                      </button>
                    </span>
                  )}
                </span>
              ) : null}
            </div>
          </div>
          <StreamInfoDialog open={showStreamInfo} onOpenChange={setShowStreamInfo} />
          <BandwidthInfoDialog open={showBandwidthInfo} onOpenChange={setShowBandwidthInfo} />
          <PayloadDialog
            open={showPayload}
            onOpenChange={setShowPayload}
            payload={session.raw_data_json}
            onCopy={handleCopyRawPayload}
          />
          <MediaDetailsDialog
            open={showMediaDetails}
            onOpenChange={setShowMediaDetails}
            session={session}
          />



          {/* Audio Line */}
          <div className="flex items-start gap-3 text-xs sm:text-sm">
            <span className="min-w-10 font-medium text-muted-foreground">Audio</span>
            <div className="flex flex-col">
              <span className="text-foreground/90 font-medium">{resolvedAudioDetail || 'Unknown Audio'}</span>
              {isTranscoding && session.stream_detail?.toLowerCase().includes('audio') && (
                <span className="flex items-center gap-1 text-[11px] sm:text-xs text-gray-400">
                  <FontAwesomeIcon icon={faArrowTurnUp} className="text-[10px] transform rotate-90" />
                  <span className="text-amber-400 flex items-center gap-1">
                    <span className="flex items-center gap-1">
                      Transcode
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          setShowStreamInfo(true);
                        }}
                        className="hover:text-amber-300 transition-colors focus:outline-none"
                        title="What does this mean?"
                      >
                        <FontAwesomeIcon icon={faCircleInfo} className="text-[10px]" />
                      </button>
                    </span>
                    {session.transcode_throttled !== undefined || session.transcode_speed !== undefined ? (
                      <span className="text-gray-500 flex items-center gap-1 ml-1">
                        ({session.transcode_throttled ? 'Throttled' : 'Active'}
                        {session.transcode_speed !== undefined && session.transcode_speed > 0 ? `, Speed: ${session.transcode_speed.toFixed(1)}` : ''})
                      </span>
                    ) : null}
                  </span>
                </span>
              )}        </div>
          </div>

          {/* Subtitle Line */}
          {session.subtitle_detail && (
            <div className="flex items-start gap-3 text-xs sm:text-sm">
              <span className="min-w-10 font-medium text-muted-foreground">Sub</span>
              <span className="text-foreground/90 font-medium">{session.subtitle_detail}</span>
            </div>
          )}
        </div>

        {/* --- Footer (User & Player) --- */}
        <div className="flex items-center justify-between p-3 sm:p-4 border-t-[1.5px] border-muted">
          <div className="flex items-center gap-3 overflow-hidden">
            {/* Avatar */}
            <div className="relative h-10 w-10 shrink-0 overflow-hidden rounded-full sm:h-12 sm:w-12">
              {session.user_avatar_url && failedAvatar!==session.user_avatar_url ? (
                <img onError={()=>setFailedAvatar(session.user_avatar_url??null)} src={session.user_avatar_url} alt={session.user} className="h-full w-full object-cover" />
              ) : (
                <div className={`flex h-full w-full items-center justify-center ${avatarBgClass} font-bold ${avatarTextClass}`}>
                  {session.user?.[0]?.toUpperCase()}
                </div>
              )}
            </div>

            <div className="flex flex-col min-w-0">
              {canNavigateToUserProfile ? (
                <a
                  href={buildUserProfilePath({
                    uuid: session.service_user_uuid ?? session.mum_user_uuid ?? '',
                    username: session.user,
                    server_nickname: session.server_name,
                  })}
                  onClick={(e) => void handleUserProfileClick(e)}
                  className="truncate text-left text-sm font-bold text-primary hover:underline sm:text-base"
                  title="Open user profile"
                >
                  {session.user}
                </a>
              ) : (
                <span className="truncate text-left text-sm font-bold text-foreground sm:text-base">
                  {session.user}
                </span>
              )}
              {session.profile_name && session.profile_name !== session.user ? <span className="truncate text-xs text-muted-foreground">Profile: {session.profile_name}</span> : null}
              <div className="flex flex-col text-xs text-muted-foreground sm:text-sm">
                <div className="flex items-center gap-1 truncate">
                  <span className="text-muted-foreground/80" title="Player">{session.player_title}</span>
                  <FontAwesomeIcon icon={faArrowRight} className="text-[10px] opacity-50" />
                  <span className="text-muted-foreground/80" title="Product">{playerPlatformLabel}</span>
                </div>
                {seesPlaces && <div className="truncate text-[11px] opacity-70">
                  {session.location_detail}
                </div>}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
