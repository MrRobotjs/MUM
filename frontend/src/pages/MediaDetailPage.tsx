import { useBreadcrumbNames } from '@/hooks/useBreadcrumbNames';
import { appPaths, appLinks } from '../router/appLinks';
import { useAccountDisplay } from '../hooks/useAccountDisplay';
import { serverNicknameSlug } from '../lib/serverNickname';
import { useState, useEffect, useSyncExternalStore } from 'react';
import { useParams, Link, useSearch, useNavigate } from '@tanstack/react-router';
import { useAuth } from '../contexts/AuthContext';
import { getAuthSnapshot, subscribeToAuthStore } from '../store/authStore';
import { useCatalogueView } from '../lib/catalogueView';
import { requestJson } from '../util/apiClient';
import { useAlerts } from '../contexts/AlertContext';
import { purgeChildCatalogue, syncChildCatalogue } from '../lib/libraryCatalogue';
// Catalogue posters use signed session-bound URLs.
import { Button } from '../components/ui/button';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import { Row, Tile } from '../components/library/LibraryOverview';
import { TabHeading } from '../components/users/AccountSettings';
import { getServiceMeta } from '@/config/mediaServiceMetadata';
import { useServers } from '@/hooks/useServers';
import { serverColorStyle } from '@/lib/serverColor';
import { readItemPlays } from '../lib/libraryOverview';
import { watchTime } from '../lib/identityPlayTotals';
import { trackLength } from '../lib/music';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../components/ui/tabs';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../components/ui/select';
import { Skeleton } from '../components/ui/skeleton';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../components/ui/dropdown-menu';
import { ActivityTable } from '../components/library/ActivityTable';
import { ExpandableText } from '../components/common/ExpandableText';
import { audioChannelsLabel, mediaBitrateLabel, mediaSizeLabel, readMediaInfo } from '../lib/mediaInfo';
import type { MediaInfo } from '../lib/mediaInfo';
import { Pagination } from '../components/common/Pagination';
import { HISTORY_SERVICES } from '../components/layout/NavServers';
import { serverLayout } from '../lib/serverLibraryLayout';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
  faCube,
  faCirclePlay,
  faBook,
  faHeadphones,
  faBookOpen,
  faGamepad,
  faTriangleExclamation,
  faFileLines,
  faChevronLeft,
  faChevronRight,
  faArrowLeft,
  faRotate,
  faMagnifyingGlass,
  faCircleInfo,
  faStar,
  faFilm,
  faList,
  faChartLine,
  faServer,
  faTag,
  faFolder,
  faCalendar,
  faClock,
  faPlus,
  faEye,
  faTv,
  faMusic,
  faVideo,
  faXmark,
  faTrash,
  faPlay,
  faUsers,
  faClockRotateLeft,
  faEllipsis,
} from '@fortawesome/free-solid-svg-icons';

type ServiceType = 'plex' | 'jellyfin' | 'emby' | 'kavita' | 'audiobookshelf' | 'komga' | 'romm';

interface MediaItem {
  id: number;
  external_id: string;
  title: string;
  sort_title?: string;
  item_type?: string;
  year?: number;
  rating?: number;
  duration?: number;
  summary?: string;
  thumb?: string;
  added_at?: string;
  last_synced?: string;
  stream_count?: number;
  episode_count?: number | null;
  /** The file's technical details from the last library sync. */
  media_info?: MediaInfo | null;
  // Every play on the server (readItemPlays checks it).
  plays?: unknown;
  catalogue_supported?: boolean;
  episode_catalogue_supported?: boolean;
  track_catalogue_supported?: boolean;
  book_catalogue_supported?: boolean;
  episode_revision?: number;
  // Episodes only: their numbers and their show.
  season_number?: number | null;
  episode_number?: number | null;
  show?: { id: number; title: string };
  library?: {
    id: number;
    name: string;
    library_type: string;
    server_id: number;
    server?: {
      id: number;
      server_nickname: string;
      server_name: string;
      service_type: ServiceType;
    };
  };
}

type TabType = 'overview' | 'episodes' | 'tracks' | 'books' | 'activity';

// An episode, or an album's track or music video.
interface Episode {
  id: number;
  title: string;
  item_type?: string;
  duration?: number | null;
  season_number?: number;
  episode_number?: number;
  year?: number;
  rating?: number;
  thumb?: string;
  stream_count?: number;
}

const MEDIA_ROUTE = appPaths.media;
const EPISODE_ROUTE = appPaths.episode;

function MediaPoster({ src, alt, className, loading, fallback }: {
  src?: string; alt: string; className?: string; loading?: 'lazy' | 'eager'; fallback: React.ReactNode;
}) {
  const [failed, setFailed] = useState(false);
  if (!src || failed) return <>{fallback}</>;
  return <img src={src} alt={alt} className={className} loading={loading} onError={() => setFailed(true)} />;
}

export const MediaDetailPage = () => {
  const { libraryId, mediaId } = useParams({ from: MEDIA_ROUTE });
  const { user, hasPermission } = useAuth();
  const auth = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot, getAuthSnapshot);
  if (!user || !hasPermission('view_libraries') || !auth.accessToken) return null;
  return <MediaDetailPageView key={JSON.stringify([user.uuid, auth.accessToken, libraryId, mediaId])} />;
};

/** An episode's page: the same layout as its show's, with Overview and Activity. */
export const EpisodeDetailPage = () => {
  const { libraryId, mediaId, episodeId } = useParams({ from: EPISODE_ROUTE });
  const { user, hasPermission } = useAuth();
  const auth = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot, getAuthSnapshot);
  if (!user || !hasPermission('view_libraries') || !auth.accessToken) return null;
  return <MediaDetailPageView key={JSON.stringify([user.uuid, auth.accessToken, libraryId, mediaId, episodeId])} />;
};

const MediaDetailPageView = () => {
  const { hasPermission } = useAuth();
  const canSync = hasPermission('sync_libraries');
  const canViewPlays = hasPermission('view_history');
  const { formatTimestamp, formatRelative } = useAccountDisplay();
  const { success, error: showError, info } = useAlerts();
  // On an episode's page mediaId is its show and episodeId the episode.
  const { serverType: routeServerType, serverId: routeServerId, libraryId, mediaId, episodeId } = useParams({ strict: false }) as {
    serverType: string
    serverId: string
    libraryId: string
    mediaId: string
    episodeId?: string
  };
  const serverId = `${routeServerType}/${routeServerId}`;
  const { servers: colorServers } = useServers();
  const isEpisode = episodeId !== undefined;
  const search = useSearch({ strict: false }) as { tab?: TabType };
  const navigate = useNavigate();

  const [mediaItem, setMediaItem] = useState<MediaItem | null>(null);
  useBreadcrumbNames({
    library: mediaItem?.library?.name,
    media: isEpisode ? mediaItem?.show?.title : mediaItem?.title,
    episode: isEpisode ? mediaItem?.title : undefined,
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Episodes state
  const [episodes, setEpisodes] = useState<Episode[]>([]);
  const [episodesLoading, setEpisodesLoading] = useState(false);
  const [episodesPage, setEpisodesPage] = useState(1);
  const [episodesTotalPages, setEpisodesTotalPages] = useState(1);
  const [episodesTotalItems, setEpisodesTotalItems] = useState(0);
  const [episodesSearch, setEpisodesSearch] = useState('');
  const [episodesSortBy, setEpisodesSortBy] = useState('season_episode_asc');
  const [episodesPerPage, setEpisodesPerPage] = useState('24');
  const [syncing, setSyncing] = useState(false);
  const [purgingEpisodes, setPurgingEpisodes] = useState(false);

  // Activity state: this item's recent plays (a show's include its episodes).
  const [activityData, setActivityData] = useState<any[]>([]);
  const [activityLoading, setActivityLoading] = useState(false);
  const [activityDays, setActivityDays] = useState(30);
  const [activityPage, setActivityPage] = useState(1);
  const [activityTotalPages, setActivityTotalPages] = useState(1);

  const activeTab: TabType = search.tab ?? 'overview';
  const [needsInspection, setNeedsInspection] = useState(false);
  const queries = {
    item: JSON.stringify([libraryId, mediaId, episodeId]),
    episodes: JSON.stringify([libraryId, mediaId, activeTab, episodesPage, episodesSearch, episodesSortBy, episodesPerPage]),
    activity: JSON.stringify([libraryId, mediaId, episodeId, activeTab, activityDays, activityPage]),
  };
  const view = useCatalogueView(queries);

  // Check if this is a TV show library (show, tv, series, tvshows)
  const libraryType = mediaItem?.library?.library_type?.toLowerCase() || '';
  // A podcast lists its episodes the way a TV show does.
  const isTVShow = (['show', 'tv', 'series', 'tvshows'].includes(libraryType) || mediaItem?.item_type === 'podcast') && !isEpisode;
  // An album lists its tracks, and a comic or book series its books, the way a
  // show lists its episodes; all use the child list state and actions below.
  const isAlbum = mediaItem?.item_type === 'album' && !isEpisode;
  const isBookSeries = mediaItem?.item_type === 'series' && !isEpisode;
  // Tracks and books share one numbered list, grouped by disc or volume.
  const listsChildren = isAlbum || isBookSeries;
  const listWords = isBookSeries
    ? { noun: 'books', Noun: 'Books', one: 'book', group: 'Volume', ungrouped: 'No volume', parent: 'series', icon: faBook }
    : { noun: 'tracks', Noun: 'Tracks', one: 'track', group: 'Disc', ungrouped: 'Other', parent: 'album', icon: faMusic };
  // Items that are one playable file get the Media info card; books, comics and games don't report file details.
  const fileType = isEpisode ? 'episode' : mediaItem?.item_type ?? '';
  const hasFile = ['movie', 'episode', 'video', 'track', 'music_video'].includes(fileType);
  const isTrack = fileType === 'track';
  let mediaInfo: MediaInfo | null = null;
  try { mediaInfo = readMediaInfo(mediaItem?.media_info); } catch { mediaInfo = null; }
  const childNoun = listsChildren ? listWords.noun as 'tracks' | 'books' : 'episodes';
  const childSupported = isBookSeries ? mediaItem?.book_catalogue_supported === true : isAlbum ? mediaItem?.track_catalogue_supported === true : mediaItem?.episode_catalogue_supported === true;
  const episodeCode = isEpisode && mediaItem?.season_number != null && mediaItem?.episode_number != null
    ? `S${mediaItem.season_number.toString().padStart(2, '0')}E${mediaItem.episode_number.toString().padStart(2, '0')}`
    : null;

  useEffect(() => {
    loadMediaItem();
  }, [libraryId, mediaId]);

  useEffect(() => {
    if (childSupported && (isTVShow && activeTab === 'episodes' || listsChildren && activeTab === childNoun)) {
      loadEpisodes();
    }
  }, [libraryId, mediaId, activeTab, episodesPage, episodesSearch, episodesSortBy, episodesPerPage, isTVShow, listsChildren, childNoun, childSupported]);

  useEffect(() => {
    if (activeTab === 'activity') loadActivity();
  }, [libraryId, mediaId, episodeId, activeTab, activityDays, activityPage]);

  const loadActivity = async () => {
    if (!libraryId || !mediaId) return false;
    if (!view.current()) return false;
    const read = view.begin('activity', queries.activity);
    if (!read.current()) return false;
    try {
      setActivityLoading(true);
      const response = await requestJson<{ data?: any[]; meta?: { pagination?: { total_pages?: number } } }>(
        `/api/libraries/${libraryId}/media/${mediaId}${isEpisode ? `/episodes/${episodeId}` : ''}/activity?days=${activityDays}&page=${activityPage}&page_size=20`,
        { signal: read.signal, retryAuthentication: false });
      if (!read.current()) return false;
      setActivityData(response.data || []);
      setActivityTotalPages(response.meta?.pagination?.total_pages || 1);
      return true;
    } catch (err) {
      if (!read.current()) return false;
      console.error('Failed to load activity:', err);
      setActivityData([]);
      return false;
    } finally {
      read.finish();
      if (read.current()) setActivityLoading(false);
    }
  };

  const loadMediaItem = async () => {
    if (!libraryId || !mediaId) return;

    if (!view.current()) return false;
    const read = view.begin('item', queries.item);
    if (!read.current()) return false;
    try {
      setLoading(true);
      const response = await requestJson<{data?: MediaItem}>(
        isEpisode
          ? `/api/libraries/${libraryId}/media/${mediaId}/episodes/${episodeId}`
          : `/api/libraries/${libraryId}/media/${mediaId}?include_library=true`,
        { signal: read.signal, retryAuthentication: false });
      if (!read.current()) return false;

      const matches = isEpisode
        ? response.data?.id === Number(episodeId) && response.data?.show?.id === Number(mediaId)
        : response.data?.id === Number(mediaId);
      if (!matches || response.data?.library?.id !== Number(libraryId)) throw new Error('Media detail does not match this route');
      // The library's own server decides the address; a different server in
      // the address is replaced with the right one.
      const ownServer = response.data!.library?.server?.server_nickname;
      const ownServerSlug = ownServer && response.data!.library?.server?.service_type ? `${response.data!.library.server.service_type}/${serverNicknameSlug(ownServer)}` : '';
      if (!ownServerSlug) throw new Error('The media server could not be resolved.');
      if (ownServerSlug && ownServerSlug !== serverId) {
        if (isEpisode) {
          navigate({ ...appLinks.episode(ownServerSlug, libraryId, mediaId, episodeId!), search: (prev: { tab?: 'overview' | 'activity' }) => prev, replace: true });
        } else {
          navigate({ ...appLinks.media(ownServerSlug, libraryId, mediaId), search: (prev: { tab?: TabType }) => prev, replace: true });
        }
        return false;
      }
      if (response.data) {
        setMediaItem(response.data);
        setError(null);
      }
      return true;
    } catch (err) {
      if (!read.current()) return false;
      if (!mediaItem) setError(err instanceof Error ? err.message : 'Failed to load media item');
      return false;
    } finally {
      read.finish();
      if (read.current()) setLoading(false);
    }
  };

  const loadEpisodes = async () => {
    if (!libraryId || !mediaId || !childSupported) return false;

    if (!view.current()) return false;
    const read = view.begin('episodes', queries.episodes);
    if (!read.current()) return false;
    try {
      setEpisodesLoading(true);
      // An album's tracks or a series' books are listed in disc or volume
      // order, 100 at a time.
      const params = new URLSearchParams(listsChildren
        ? { page: episodesPage.toString(), page_size: '100', sort_by: 'season_episode_asc' }
        : { page: episodesPage.toString(), page_size: episodesPerPage, sort_by: episodesSortBy });
      if (episodesSearch && !listsChildren) {
        params.append('search', episodesSearch);
      }

      const response = await requestJson<{data?: {episodes?: Episode[]; tracks?: Episode[]; books?: Episode[]}; meta?: {pagination?: {total_pages?: number; total_items?: number}}}>(
        `/api/libraries/${libraryId}/media/${mediaId}/${childNoun}?${params}`,
        { signal: read.signal, retryAuthentication: false });
      if (!read.current()) return false;

      const children = response.data?.[childNoun];
      if (!Array.isArray(children) || !response.meta?.pagination) throw new Error(`Invalid ${childNoun} list`);
      if (response.data) {
        setEpisodes(children);
        setEpisodesTotalPages(response.meta?.pagination?.total_pages || 1);
        setEpisodesTotalItems(response.meta?.pagination?.total_items || 0);
      }
      return true;
    } catch (err) {
      if (!read.current()) return false;
      console.error('Failed to load episodes:', err);
      setEpisodes([]);
      return false;
    } finally {
      read.finish();
      if (read.current()) setEpisodesLoading(false);
    }
  };

  const refreshSavedState = async () => {
    if (!view.current()) return;
    const inspection = view.inspectionRevision();
    const detail = await loadMediaItem();
    if (!view.current()) return;
    const items = await loadEpisodes();
    if (!view.current()) return;
    if (detail && items && view.inspected(inspection)) setNeedsInspection(false);
  };

  const handleSyncEpisodes = async () => {
    if (!libraryId || !mediaId || !childSupported || mediaItem?.episode_revision == null) return;

    const mutation = view.beginMutation();
    if (!mutation) return;
    try {
      setSyncing(true);
      const outcome = await syncChildCatalogue(childNoun, Number(libraryId), Number(mediaId), mediaItem.episode_revision);
      if (!mutation.current()) return;
      view.requireInspection();
      setNeedsInspection(true);
      if (outcome.kind !== 'committed') {
        showError(outcome.message);
      } else {
        const { added, updated, removed } = outcome.receipt;
        if (added + updated + removed > 0) {
          success(outcome.receipt.message);
        } else {
          info(outcome.receipt.message || 'No changes detected');
        }
      }
      // Reload the saved state either way; a refused or unconfirmed outcome is never retried.
      await refreshSavedState();
    } finally {
      if (mutation.current()) setSyncing(false);
      mutation.finish();
    }
  };

  const handlePurgeEpisodes = async () => {
    if (!libraryId || !mediaId || !childSupported || mediaItem?.episode_revision == null) return;
    const confirmed = window.confirm(
      listsChildren
        ? `Purge all cached ${listWords.noun} for this ${listWords.parent}? They will need to be re-synced from the server.`
        : 'Purge all cached episodes for this show? They will need to be re-synced from the server.'
    );
    if (!confirmed) {
      return;
    }

    const mutation = view.beginMutation();
    if (!mutation) return;
    try {
      setPurgingEpisodes(true);
      const outcome = await purgeChildCatalogue(childNoun, Number(libraryId), Number(mediaId), mediaItem.episode_revision);
      if (!mutation.current()) return;
      view.requireInspection();
      setNeedsInspection(true);
      if (outcome.kind !== 'committed') {
        showError(outcome.message);
      } else {
        const deleted = outcome.receipt.deleted;
        success(`Purged ${deleted} ${listsChildren ? (deleted === 1 ? listWords.one : listWords.noun) : deleted === 1 ? 'episode' : 'episodes'}`);
        setEpisodesPage(1);
      }
      await refreshSavedState();
    } finally {
      if (mutation.current()) setPurgingEpisodes(false);
      mutation.finish();
    }
  };

  const setTab = (tab: TabType) => {
    if (isEpisode) {
      // An episode has only Overview and Activity.
      navigate({ from: EPISODE_ROUTE, search: (prev) => ({ ...prev, tab: tab === 'overview' || tab === 'activity' ? tab : undefined }) });
    } else {
      navigate({ from: MEDIA_ROUTE, search: (prev) => ({ ...prev, tab }) });
    }
  };

  const getServiceBadge = (serviceType?: ServiceType) => {
    if (!serviceType) return null;

    const badges = {
      plex: {
        bg: 'bg-plex-50 dark:bg-plex-400/10',
        text: 'text-plex-700 dark:text-plex-400',
        ring: 'ring-plex-600/20 dark:ring-plex-500/20',
        icon: (
          <svg className="w-3 h-3" viewBox="0 0 192 192" xmlns="http://www.w3.org/2000/svg" fill="currentColor" stroke="transparent" strokeLinejoin="round" strokeWidth="12">
            <path d="M22 25.5h48L116 94l-46 68.5H22L68.5 94Zm109.8 56L108 46l14-20.5h48zm-.3 23.5c10.979 17.625 25.52 38.875 38.5 49.5-11.149 13.635-34.323 32.278-62.5-14z"/>
          </svg>
        ),
        name: 'Plex'
      },
      jellyfin: {
        bg: 'bg-jellyfin-50 dark:bg-jellyfin-400/10',
        text: 'text-jellyfin-700 dark:text-jellyfin-400',
        ring: 'ring-jellyfin-600/20 dark:ring-jellyfin-500/20',
        icon: <FontAwesomeIcon icon={faCube} className="w-3 h-3" />,
        name: 'Jellyfin'
      },
      emby: {
        bg: 'bg-emby-50 dark:bg-emby-400/10',
        text: 'text-emby-700 dark:text-emby-400',
        ring: 'ring-emby-600/20 dark:ring-emby-500/20',
        icon: <FontAwesomeIcon icon={faCirclePlay} className="w-3 h-3" />,
        name: 'Emby'
      },
      kavita: {
        bg: 'bg-kavita-50 dark:bg-kavita-400/10',
        text: 'text-kavita-700 dark:text-kavita-400',
        ring: 'ring-kavita-600/20 dark:ring-kavita-500/20',
        icon: <FontAwesomeIcon icon={faBook} className="w-3 h-3" />,
        name: 'Kavita'
      },
      audiobookshelf: {
        bg: 'bg-audiobookshelf-50 dark:bg-audiobookshelf-400/10',
        text: 'text-audiobookshelf-700 dark:text-audiobookshelf-400',
        ring: 'ring-audiobookshelf-600/20 dark:ring-audiobookshelf-500/20',
        icon: <FontAwesomeIcon icon={faHeadphones} className="w-3 h-3" />,
        name: 'AudiobookShelf'
      },
      komga: {
        bg: 'bg-komga-50 dark:bg-komga-400/10',
        text: 'text-komga-700 dark:text-komga-400',
        ring: 'ring-komga-600/20 dark:ring-komga-500/20',
        icon: <FontAwesomeIcon icon={faBookOpen} className="w-3 h-3" />,
        name: 'Komga'
      },
      romm: {
        bg: 'bg-romm-50 dark:bg-romm-400/10',
        text: 'text-romm-700 dark:text-romm-400',
        ring: 'ring-romm-600/20 dark:ring-romm-500/20',
        icon: <FontAwesomeIcon icon={faGamepad} className="w-3 h-3" />,
        name: 'RomM'
      }
    };

    const badge = badges[serviceType];
    if (!badge) return null;

    return (
      <span className={`inline-flex items-center rounded-md ${badge.bg} px-2 py-1 text-xs font-medium ${badge.text} ring-1 ring-inset ${badge.ring} gap-1`}>
        {badge.icon}
        {badge.name}
      </span>
    );
  };

  // The Overview's figures, and watch time as "3 hrs 20 mins".
  const plays = readItemPlays(mediaItem?.plays);
  const watchedFor = (seconds: number) => seconds < 60 ? (seconds === 0 ? '0 mins' : '1 min')
    : watchTime(String(seconds)).filter(([n]) => Number(n) !== 0).map(([n, unit]) => `${n} ${unit}`).join(' ') || '0 mins';

  const formatDuration = (ms?: number) => {
    if (!ms) return null;
    const hours = Math.floor(ms / 3600000);
    const minutes = Math.floor((ms % 3600000) / 60000);
    if (hours > 0) {
      return `${hours}h ${minutes}m`;
    }
    return `${minutes}m`;
  };

  if (loading) {
    return (
      <div className="space-y-6">
        <Skeleton className="h-96 w-full rounded-xl" />
        <Skeleton className="h-12 w-full rounded-xl" />
        <Skeleton className="h-64 w-full rounded-xl" />
      </div>
    );
  }

  if (error || !mediaItem) {
    return (
      <div className="space-y-6">
        <Card className="border-destructive">
          <CardContent className="p-6 flex items-center gap-3">
            <FontAwesomeIcon icon={faTriangleExclamation} className="text-destructive" />
            <span className="text-destructive">{error || 'Media item not found'}</span>
          </CardContent>
        </Card>
        <Link {...appLinks.library(serverId, libraryId)} search={{ tab: 'media' }}>
          <Button>
            <FontAwesomeIcon icon={faArrowLeft} className="mr-2 h-4 w-4" />
            Back to Library
          </Button>
        </Link>
      </div>
    );
  }

  const serviceType = mediaItem.library?.server?.service_type;
  // Plays exist where MUM records them live or imports the server's history;
  // watch time only where it records them. Book, comic and game servers have neither.
  const recorded = serverLayout(serviceType).recorded === true;
  const hasPlays = recorded || HISTORY_SERVICES.has(serviceType ?? '');
  const showsActivity = hasPlays && canViewPlays;
  const shownTab: TabType = !showsActivity && activeTab === 'activity' ? 'overview' : activeTab;
  const childCount = (isTVShow || listsChildren) && mediaItem.episode_count != null;

  return (
    <div className="space-y-6" style={serverColorStyle(serviceType, colorServers.find(server => server.id === mediaItem.library?.server_id)?.color)}>
      {/* Hero Header Section */}
      <Card className="bg-linear-to-r from-primary/10 to-secondary/10">
        <CardContent className="p-8">
          <div className="flex flex-col lg:flex-row items-center gap-8">
            {/* Media Poster */}
            <div className="shrink-0">
              <div className="w-48 h-72 rounded-lg overflow-hidden shadow-lg bg-accent flex items-center justify-center text-6xl text-muted-foreground">
                <MediaPoster
                  key={mediaItem.thumb || ''}
                  src={mediaItem.thumb}
                  alt={mediaItem.title}
                  className="w-full h-full object-cover"
                  fallback={<FontAwesomeIcon icon={faFilm} className="h-24 w-24" />}
                />
              </div>
            </div>

            {/* Media Info */}
            <div className="text-center lg:text-left space-y-4 flex-1">
              <h1 className="text-3xl sm:text-4xl md:text-5xl lg:text-6xl font-bold wrap-break-word">
                {mediaItem.title}
              </h1>

              <div className="flex flex-wrap items-center justify-center lg:justify-start gap-3 text-sm">
                {getServiceBadge(serviceType)}

                <span className="inline-flex items-center rounded-md bg-muted px-2 py-1 text-xs font-medium text-muted-foreground ring-1 ring-inset ring-border gap-1">
                  <FontAwesomeIcon icon={faServer} className="w-3 h-3" />
                  {mediaItem.library?.server?.server_nickname}
                </span>

                <Link {...appLinks.library(serverId, libraryId)}>
                  <span className="inline-flex items-center rounded-md bg-blue-50 dark:bg-blue-400/10 px-2 py-1 text-xs font-medium text-blue-700 dark:text-blue-400 ring-1 ring-inset ring-blue-600/20 dark:ring-blue-500/20 gap-1 hover:bg-blue-100 dark:hover:bg-blue-400/20 transition-colors cursor-pointer">
                    <FontAwesomeIcon icon={faFolder} className="w-3 h-3" />
                    {mediaItem.library?.name}
                  </span>
                </Link>

                {isEpisode && mediaItem.show && (
                  <Link {...appLinks.media(serverId, libraryId, mediaId)} search={{ tab: 'episodes' }}>
                    <span className="inline-flex items-center rounded-md bg-blue-50 dark:bg-blue-400/10 px-2 py-1 text-xs font-medium text-blue-700 dark:text-blue-400 ring-1 ring-inset ring-blue-600/20 dark:ring-blue-500/20 gap-1 hover:bg-blue-100 dark:hover:bg-blue-400/20 transition-colors cursor-pointer">
                      <FontAwesomeIcon icon={faTv} className="w-3 h-3" />
                      {mediaItem.show.title}
                    </span>
                  </Link>
                )}

                {episodeCode && (
                  <span className="inline-flex items-center rounded-md bg-purple-50 dark:bg-purple-400/10 px-2 py-1 text-xs font-medium text-purple-700 dark:text-purple-400 ring-1 ring-inset ring-purple-600/20 dark:ring-purple-500/20 gap-1">
                    <FontAwesomeIcon icon={faList} className="w-3 h-3" />
                    {episodeCode}
                  </span>
                )}

                {(mediaItem as any).type && (
                  <span className="inline-flex items-center rounded-md bg-purple-50 dark:bg-purple-400/10 px-2 py-1 text-xs font-medium text-purple-700 dark:text-purple-400 ring-1 ring-inset ring-purple-600/20 dark:ring-purple-500/20 gap-1">
                    <FontAwesomeIcon icon={faTag} className="w-3 h-3" />
                    {(mediaItem as any).type}
                  </span>
                )}

                {mediaItem.year && (
                  <span className="inline-flex items-center rounded-md bg-orange-50 dark:bg-orange-400/10 px-2 py-1 text-xs font-medium text-orange-700 dark:text-orange-400 ring-1 ring-inset ring-orange-600/20 dark:ring-orange-500/20 gap-1">
                    <FontAwesomeIcon icon={faCalendar} className="w-3 h-3" />
                    {mediaItem.year}
                  </span>
                )}
              </div>

              {/* Summary */}
              {mediaItem.summary && (
                <div className="text-left max-w-2xl">
                  <ExpandableText text={mediaItem.summary} limit={300} className="text-sm text-muted-foreground leading-relaxed" />
                </div>
              )}

              {/* Additional Info */}
              <div className="flex flex-wrap gap-4 text-sm text-muted-foreground justify-center lg:justify-start">
                {mediaItem.rating && (
                  <div className="flex items-center gap-1">
                    <FontAwesomeIcon icon={faStar} className="h-4 w-4 text-yellow-500" />
                    <span>{mediaItem.rating.toFixed(1)}</span>
                  </div>
                )}
                {mediaItem.duration && (
                  <div className="flex items-center gap-1">
                    <FontAwesomeIcon icon={faClock} className="h-4 w-4" />
                    <span>{formatDuration(mediaItem.duration)}</span>
                  </div>
                )}
                {mediaItem.added_at && (
                  <div className="flex items-center gap-1">
                    <FontAwesomeIcon icon={faPlus} className="h-4 w-4" />
                    <span>Added {formatTimestamp(mediaItem.added_at, 'date')}</span>
                  </div>
                )}
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Tabs */}
      <Tabs value={shownTab} onValueChange={(value) => setTab(value as TabType)}>
        <TabsList className="w-full justify-start">
          <TabsTrigger value="overview">
            <FontAwesomeIcon icon={faCircleInfo} className="mr-2 h-4 w-4" />
            Overview
          </TabsTrigger>
          {isTVShow && (
            <TabsTrigger value="episodes">
              <FontAwesomeIcon icon={faList} className="mr-2 h-4 w-4" />
              Episodes
            </TabsTrigger>
          )}
          {listsChildren && (
            <TabsTrigger value={childNoun}>
              <FontAwesomeIcon icon={listWords.icon} className="mr-2 h-4 w-4" />
              {listWords.Noun}
            </TabsTrigger>
          )}
          {showsActivity && (
            <TabsTrigger value="activity">
              <FontAwesomeIcon icon={faChartLine} className="mr-2 h-4 w-4" />
              Activity
            </TabsTrigger>
          )}
        </TabsList>

        <TabsContent value="overview" className="space-y-6 mt-3">
          {/* Figures in the library Overview's tiles: every play on this server, from MUM's recordings and imported history. */}
          {(childCount || hasPlays) && <div className="dashboard-overview-grid">
            {childCount && mediaItem.episode_count != null && (
              <Tile icon={listsChildren ? listWords.icon : faList} label={listsChildren ? listWords.Noun : 'Episodes'} value={mediaItem.episode_count.toLocaleString()} note="In MUM’s catalogue" />
            )}
            {hasPlays && <Tile icon={faPlay} label="Plays" value={plays ? plays.plays.toLocaleString() : '—'}
              note={plays && plays.imported_plays > 0 ? `${plays.recorded_plays.toLocaleString()} recorded by MUM · ${plays.imported_plays.toLocaleString()} imported` : 'All plays on this server'} />}
            {recorded && <Tile icon={faClock} label="Watch time" value={plays ? watchedFor(plays.watch_seconds) : '—'} note="Recorded by MUM" />}
            {hasPlays && <Tile icon={faUsers} label="Viewers" value={plays ? plays.viewers.toLocaleString() : '—'} note={plays?.viewers === 1 ? 'Person who played it' : 'People who played it'} />}
            {hasPlays && <Tile icon={faClockRotateLeft} label="Last played" value={plays?.last_played_at ? formatRelative(plays.last_played_at) : 'Never'}
              note={plays?.last_played_at ? [isTVShow || isAlbum ? plays.last_played_title : null, plays.last_viewer].filter(Boolean).join(' · ') || formatTimestamp(plays.last_played_at) : undefined} />}
          </div>}

          {/* The file itself, the way a media info table lists it: shown for items that are a file, not a show or album. */}
          {hasFile && (
            <Card>
              <CardHeader><TabHeading icon={faFileLines} title="Media info" description={`The file on ${mediaItem.library?.server?.server_nickname || 'the server'}, as of the last library sync.`} /></CardHeader>
              <CardContent>
                {mediaInfo ? (
                  <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
                    {!isTrack && (
                      <div className="space-y-3">
                        <p className="text-xs uppercase tracking-wide text-muted-foreground">Video</p>
                        <Row label="Codec">{mediaInfo.video_codec ?? '—'}</Row>
                        <Row label="Resolution">{mediaInfo.video_resolution ?? '—'}</Row>
                        <Row label="Frame rate">{mediaInfo.video_frame_rate ?? '—'}</Row>
                      </div>
                    )}
                    <div className="space-y-3">
                      <p className="text-xs uppercase tracking-wide text-muted-foreground">Audio</p>
                      <Row label="Codec">{mediaInfo.audio_codec ?? '—'}</Row>
                      <Row label="Channels">{mediaInfo.audio_channels ? audioChannelsLabel(mediaInfo.audio_channels) : '—'}</Row>
                    </div>
                    <div className="space-y-3">
                      <p className="text-xs uppercase tracking-wide text-muted-foreground">File</p>
                      <Row label="Container">{mediaInfo.container ?? '—'}</Row>
                      <Row label="Bitrate">{mediaInfo.bitrate_kbps ? mediaBitrateLabel(mediaInfo.bitrate_kbps) : '—'}</Row>
                      <Row label="Size">{mediaInfo.size_bytes ? mediaSizeLabel(mediaInfo.size_bytes) : '—'}</Row>
                    </div>
                  </div>
                ) : (
                  <p className="text-sm text-muted-foreground">No file details saved yet. Sync the library to load them.</p>
                )}
              </CardContent>
            </Card>
          )}

          <Card>
            <CardHeader><TabHeading icon={faCircleInfo} title="Details" description={`This ${isEpisode ? 'episode' : listsChildren ? listWords.parent : isTVShow ? 'show' : 'title'} and its catalogue entry in MUM.`} /></CardHeader>
            <CardContent>
              <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                <div className="space-y-3">
                  <p className="text-xs uppercase tracking-wide text-muted-foreground">{isEpisode ? 'Episode' : isBookSeries ? 'Series' : isAlbum ? 'Album' : isTVShow ? 'Show' : 'Title'}</p>
                  <Row label="Title">{mediaItem.title}</Row>
                  {isEpisode && mediaItem.show && (
                    <Row label="Show">
                      <Link {...appLinks.media(serverId, libraryId, mediaId)} search={{ tab: 'episodes' }} className="text-primary hover:underline">{mediaItem.show.title}</Link>
                    </Row>
                  )}
                  {isEpisode && mediaItem.season_number != null && mediaItem.episode_number != null && (
                    <Row label="Episode">Season {mediaItem.season_number}, Episode {mediaItem.episode_number}</Row>
                  )}
                  {(mediaItem as any).type && <Row label="Type"><span className="capitalize">{(mediaItem as any).type}</span></Row>}
                  {mediaItem.year && <Row label="Year">{mediaItem.year}</Row>}
                  {mediaItem.rating && <Row label="Rating">{mediaItem.rating.toFixed(1)}/10</Row>}
                  {mediaItem.duration && <Row label="Duration">{formatDuration(mediaItem.duration)}</Row>}
                </div>
                <div className="space-y-3">
                  <p className="text-xs uppercase tracking-wide text-muted-foreground">Catalogue</p>
                  <Row label="Library">
                    <Link {...appLinks.library(serverId, libraryId)} className="text-primary hover:underline">{mediaItem.library?.name}</Link>
                  </Row>
                  <Row label="Server">{mediaItem.library?.server?.server_name || mediaItem.library?.server?.server_nickname || '—'}</Row>
                  <Row label="Service">{serviceType ? getServiceMeta(serviceType).label : '—'}</Row>
                  <Row label="External ID"><span className="font-mono text-sm">{mediaItem.external_id}</span></Row>
                  <Row label="Added">{mediaItem.added_at ? formatTimestamp(mediaItem.added_at) : '—'}</Row>
                  <Row label="Last synced">{mediaItem.last_synced ? formatTimestamp(mediaItem.last_synced) : 'Not synced yet'}</Row>
                </div>
              </div>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="episodes" className="space-y-6">
          {isTVShow && (
            <>
              {/* Episodes Header */}
              <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4">
                <h3 className="text-lg font-semibold flex items-center">
                  <FontAwesomeIcon icon={faList} className="text-primary mr-2 h-5 w-5" />
                  Episodes
                  <span className="text-sm text-muted-foreground ml-2">
                    ({episodesTotalItems} episodes)
                  </span>
                </h3>

                {/* Actions */}
                {canSync && <div className="flex flex-wrap gap-2">
                  <Button
                    variant="destructive"
                    size="sm"
                    onClick={handlePurgeEpisodes}
                    disabled={purgingEpisodes || syncing || needsInspection || !mediaItem?.episode_catalogue_supported}
                    title="Delete cached episodes for this show from the database"
                  >
                    {purgingEpisodes ? (
                      <>
                        <FontAwesomeIcon icon={faRotate} className="mr-2 h-4 w-4 animate-spin" />
                        Purging...
                      </>
                    ) : (
                      <>
                        <FontAwesomeIcon icon={faTrash} className="mr-2 h-4 w-4" />
                        Purge
                      </>
                    )}
                  </Button>
                  <Button onClick={refreshSavedState} disabled={syncing || purgingEpisodes || !mediaItem?.episode_catalogue_supported} size="sm" variant="outline">Refresh saved state</Button>
                  {needsInspection && <span>Inspect saved state before another action.</span>}
                  <Button onClick={handleSyncEpisodes} disabled={syncing || purgingEpisodes || needsInspection || !mediaItem?.episode_catalogue_supported} size="sm">
                    {syncing ? (
                      <>
                        <FontAwesomeIcon icon={faRotate} className="mr-2 h-4 w-4 animate-spin" />
                        Syncing...
                      </>
                    ) : (
                      <>
                        <FontAwesomeIcon icon={faRotate} className="mr-2 h-4 w-4" />
                        Sync
                      </>
                    )}
                  </Button>
                </div>}
              </div>

              {/* Search and Sort */}
              <Card>
                <CardContent>
                  <div className="flex flex-col sm:flex-row gap-4">
                    {/* Search Box */}
                    <div className="flex-1">
                      <div className="relative">
                        <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute left-3 top-1/2 transform -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                        <Input
                          type="text"
                          placeholder="Search episodes..."
                          className="pl-10 pr-10"
                          value={episodesSearch}
                          onChange={(e) => {
                            setEpisodesSearch(e.target.value);
                            setEpisodesPage(1);
                          }}
                        />
                        {episodesSearch && (
                          <button
                            type="button"
                            className="absolute right-3 top-1/2 transform -translate-y-1/2 text-muted-foreground hover:text-foreground"
                            onClick={() => setEpisodesSearch('')}
                          >
                            <FontAwesomeIcon icon={faXmark} className="h-4 w-4" />
                          </button>
                        )}
                      </div>
                    </div>

                    {/* Sort Dropdown */}
                    <div className="flex items-center gap-2">
                      <Label className="text-sm whitespace-nowrap">Sort by:</Label>
                      <Select value={episodesSortBy} onValueChange={setEpisodesSortBy}>
                        <SelectTrigger className="w-60">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="season_episode_asc">Season/Episode (S01E01)</SelectItem>
                          <SelectItem value="season_episode_desc">Season/Episode (Reverse)</SelectItem>
                          <SelectItem value="title_asc">Title (A to Z)</SelectItem>
                          <SelectItem value="title_desc">Title (Z to A)</SelectItem>
                          <SelectItem value="year_desc">Year (Newest First)</SelectItem>
                          <SelectItem value="year_asc">Year (Oldest First)</SelectItem>
                          <SelectItem value="added_at_desc">Date Added (Newest)</SelectItem>
                          <SelectItem value="added_at_asc">Date Added (Oldest)</SelectItem>
                          <SelectItem value="total_streams_desc">Streams (Most)</SelectItem>
                          <SelectItem value="total_streams_asc">Streams (Least)</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>

                    {/* Per Page Dropdown */}
                    <div className="flex items-center gap-2">
                      <Label className="text-sm whitespace-nowrap">Per page:</Label>
                      <Select
                        value={episodesPerPage}
                        onValueChange={(value) => {
                          setEpisodesPerPage(value);
                          setEpisodesPage(1);
                        }}
                      >
                        <SelectTrigger className="w-25">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="12">12</SelectItem>
                          <SelectItem value="24">24</SelectItem>
                          <SelectItem value="48">48</SelectItem>
                          <SelectItem value="96">96</SelectItem>
                          <SelectItem value="200">200</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                </CardContent>
              </Card>

              {/* Episodes Grid */}
              {episodesLoading ? (
                <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 xl:grid-cols-8 gap-4">
                  {Array.from({ length: 8 }).map((_, idx) => (
                    <div key={idx} className="space-y-2">
                      <Skeleton className="aspect-2/3 w-full rounded-lg" />
                      <Skeleton className="h-4 w-3/4 mx-auto" />
                    </div>
                  ))}
                </div>
              ) : episodes.length > 0 ? (
                <>
                  <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 xl:grid-cols-8 gap-4">
                    {episodes.map((episode) => (
                      <Link key={episode.id} {...appLinks.episode(serverId, libraryId, mediaId, episode.id)} className="group cursor-pointer block">
                        {/* Episode Poster Container */}
                        <div className="relative aspect-2/3 bg-accent rounded-lg overflow-hidden shadow-md hover:shadow-xl transition-all duration-300 group-hover:scale-105">
                          <MediaPoster
                            key={episode.thumb || ''}
                            src={episode.thumb}
                            alt={episode.title}
                            className="w-full h-full object-cover"
                            loading="lazy"
                            fallback={(
                              <div className="absolute inset-0 bg-accent flex items-center justify-center text-muted-foreground">
                                <FontAwesomeIcon icon={faTv} className="h-12 w-12" />
                              </div>
                            )}
                          />

                          {/* Hover Overlay */}
                          <div className="absolute inset-0 bg-black/60 opacity-0 group-hover:opacity-100 transition-opacity duration-300 flex items-center justify-center">
                            <div className="text-center text-white p-2">
                              <FontAwesomeIcon icon={faTv} className="h-8 w-8 mx-auto mb-2" />
                              <div className="text-xs">View Episode</div>
                            </div>
                          </div>

                          {/* Rating Badge */}
                          {episode.rating && (
                            <div className="absolute top-2 right-2 bg-black/70 text-white text-xs px-2 py-1 rounded-full flex items-center gap-1">
                              <FontAwesomeIcon icon={faStar} className="h-3 w-3 text-yellow-400" />
                              {episode.rating.toFixed(1)}
                            </div>
                          )}

                          {/* Episode Type Badge */}
                          <div className="absolute top-2 left-2 bg-primary/80 text-primary-foreground text-xs px-2 py-1 rounded-full capitalize">
                            Episode
                          </div>

                          {/* Stream Count Badge */}
                          {episode.stream_count !== undefined && episode.stream_count > 0 && (
                            <div className="absolute bottom-2 left-2 bg-black/70 text-white text-xs px-2 py-1 rounded-full flex items-center gap-1">
                              <FontAwesomeIcon icon={faEye} className="h-3 w-3" />
                              {episode.stream_count}
                            </div>
                          )}
                        </div>

                        {/* Episode Title and Details */}
                        <div className="mt-2 text-center">
                          <h4 className="font-medium text-sm line-clamp-2 group-hover:text-primary transition-colors" title={episode.title}>
                            {episode.title}
                          </h4>
                          {episode.season_number != null && episode.episode_number != null && (
                            <p className="text-xs text-muted-foreground mt-1">
                              S{episode.season_number.toString().padStart(2, '0')}E{episode.episode_number.toString().padStart(2, '0')}
                              {episode.year && ` • ${episode.year}`}
                            </p>
                          )}
                        </div>
                      </Link>
                    ))}
                  </div>

                  {/* Pagination */}
                  {episodesTotalPages > 1 && (
                    <div className="flex justify-center gap-2 flex-wrap">
                      {episodesPage > 1 && (
                        <Button variant="outline" size="sm" onClick={() => setEpisodesPage(episodesPage - 1)}>
                          <FontAwesomeIcon icon={faChevronLeft} />
                        </Button>
                      )}

                      {(() => {
                        const pages: (number | string)[] = [];
                        const maxPagesToShow = 7; // Show up to 7 page buttons
                        const halfWindow = Math.floor((maxPagesToShow - 3) / 2); // Pages on each side of current

                        if (episodesTotalPages <= maxPagesToShow) {
                          // Show all pages if total is small
                          for (let i = 1; i <= episodesTotalPages; i++) {
                            pages.push(i);
                          }
                        } else {
                          // Always show first page
                          pages.push(1);

                          // Calculate start and end of the middle range
                          let start = Math.max(2, episodesPage - halfWindow);
                          let end = Math.min(episodesTotalPages - 1, episodesPage + halfWindow);

                          // Adjust if we're near the start
                          if (episodesPage <= halfWindow + 2) {
                            end = Math.min(episodesTotalPages - 1, maxPagesToShow - 1);
                          }

                          // Adjust if we're near the end
                          if (episodesPage >= episodesTotalPages - halfWindow - 1) {
                            start = Math.max(2, episodesTotalPages - maxPagesToShow + 2);
                          }

                          // Add ellipsis after first page if needed
                          if (start > 2) {
                            pages.push('ellipsis-start');
                          }

                          // Add middle pages
                          for (let i = start; i <= end; i++) {
                            pages.push(i);
                          }

                          // Add ellipsis before last page if needed
                          if (end < episodesTotalPages - 1) {
                            pages.push('ellipsis-end');
                          }

                          // Always show last page
                          pages.push(episodesTotalPages);
                        }

                        return pages.map((page, index) => {
                          if (typeof page === 'string') {
                            return (
                              <span key={page} className="px-2 py-1 text-muted-foreground">
                                ...
                              </span>
                            );
                          }
                          return (
                            <Button
                              key={page}
                              variant={episodesPage === page ? "default" : "outline"}
                              size="sm"
                              onClick={() => setEpisodesPage(page)}
                            >
                              {page}
                            </Button>
                          );
                        });
                      })()}

                      {episodesPage < episodesTotalPages && (
                        <Button variant="outline" size="sm" onClick={() => setEpisodesPage(episodesPage + 1)}>
                          <FontAwesomeIcon icon={faChevronRight} />
                        </Button>
                      )}
                    </div>
                  )}
                </>
              ) : (
                <Card>
                  <CardContent className="p-12 text-center">
                    <div className="w-16 h-16 rounded-full bg-accent flex items-center justify-center mx-auto mb-4">
                      <FontAwesomeIcon icon={faList} className="h-8 w-8 text-muted-foreground" />
                    </div>
                    <h3 className="text-lg font-medium mb-2">{mediaItem?.episode_catalogue_supported ? 'No Episodes Found' : 'Episodes unavailable'}</h3>
                    <p className="text-sm text-muted-foreground max-w-md mx-auto">
                      {mediaItem?.episode_catalogue_supported ? 'No episodes are available for this show. Click the Sync button to fetch episodes.' : 'Episode synchronization is unavailable for this provider.'}
                    </p>
                  </CardContent>
                </Card>
              )}
            </>
          )}
        </TabsContent>

        <TabsContent value={listsChildren ? childNoun : 'tracks'} className="space-y-6">
          {listsChildren && (
            <>
              {/* The heading and actions share one panel, the same layout as a library's Media tab. */}
              <div className="space-y-4 rounded-lg border border-border/70 bg-muted/40 p-4">
                <div className="flex flex-wrap items-start justify-between gap-4">
                  <TabHeading icon={listWords.icon} title={listWords.Noun}
                    description={episodesLoading && !episodesTotalItems ? `${listWords.Noun} in ${mediaItem.title}` : `${episodesTotalItems.toLocaleString()} ${episodesTotalItems === 1 ? listWords.one : listWords.noun} in MUM’s catalogue`} />
                  {canSync && <div className="flex items-center gap-2">
                    <Button variant="outline" size="sm" onClick={handleSyncEpisodes} disabled={syncing || purgingEpisodes || needsInspection || !childSupported}>
                      <FontAwesomeIcon icon={faRotate} className={syncing ? 'animate-spin' : undefined} />
                      {syncing ? 'Syncing…' : `Sync ${listWords.noun}`}
                    </Button>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="outline" size="sm" aria-label={`More ${listWords.one} actions`}><FontAwesomeIcon icon={faEllipsis} /></Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem variant="destructive" onClick={handlePurgeEpisodes} disabled={purgingEpisodes || syncing || needsInspection || !childSupported}>
                          <FontAwesomeIcon icon={faTrash} />
                          {purgingEpisodes ? 'Purging…' : 'Purge DB'}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </div>}
                </div>
                {/* Shown only when the last sync or purge couldn't be confirmed: Sync stays locked until the saved state is read again. */}
                {needsInspection && (
                  <div className="flex flex-wrap items-center gap-3 text-sm">
                    <span>Inspect saved state before another action.</span>
                    <Button onClick={refreshSavedState} disabled={syncing || purgingEpisodes} variant="outline" size="sm">Refresh saved state</Button>
                  </div>
                )}
              </div>

              {/* In disc and track (or volume and book) order, each music video on its own row after its track */}
              {episodesLoading ? (
                <Card className="py-0 overflow-hidden">
                  <CardContent className="p-0 divide-y">
                    {Array.from({ length: 8 }).map((_, idx) => (
                      <div key={idx} className="flex items-center gap-4 px-4 py-3">
                        <Skeleton className="h-4 w-6" />
                        <Skeleton className="h-4 flex-1" />
                        <Skeleton className="h-4 w-12" />
                      </div>
                    ))}
                  </CardContent>
                </Card>
              ) : episodes.length > 0 ? (
                <>
                  <Card className="py-0 overflow-hidden">
                    <CardContent className="p-0 divide-y">
                      {episodes.map((track, index) => {
                        const isVideo = track.item_type === 'music_video';
                        const discs = new Set(episodes.map((t) => t.season_number ?? null));
                        const newDisc = discs.size > 1 && (index === 0 || episodes[index - 1].season_number !== track.season_number);
                        return (
                          <div key={track.id}>
                            {newDisc && (
                              <div className="px-4 py-2 text-xs font-semibold text-muted-foreground bg-muted/50">
                                {track.season_number != null ? `${listWords.group} ${track.season_number}` : listWords.ungrouped}
                              </div>
                            )}
                            <div className="flex items-center gap-4 px-4 py-3 hover:bg-accent/50 transition-colors">
                              <span className="w-8 text-right text-sm text-muted-foreground">
                                {isVideo ? '' : track.episode_number ?? '—'}
                              </span>
                              <div className="flex min-w-0 flex-1 items-center gap-2">
                                {isVideo && (
                                  <FontAwesomeIcon icon={faVideo} className="h-4 w-4 text-primary" title="Music video" />
                                )}
                                <span className="truncate font-medium" title={track.title}>{track.title}</span>
                              </div>
                              {track.stream_count !== undefined && track.stream_count > 0 && (
                                <span className="flex items-center gap-1 text-xs text-muted-foreground" title={`${track.stream_count} ${track.stream_count === 1 ? 'play' : 'plays'}`}>
                                  <FontAwesomeIcon icon={faEye} className="h-3 w-3" />
                                  {track.stream_count}
                                </span>
                              )}
                              {isAlbum && (
                                <span className="w-12 text-right text-sm text-muted-foreground">
                                  {track.duration == null ? '' : trackLength(track.duration)}
                                </span>
                              )}
                            </div>
                          </div>
                        );
                      })}
                    </CardContent>
                  </Card>
                  {episodesTotalPages > 1 && (
                    <Pagination
                      currentPage={episodesPage}
                      totalPages={episodesTotalPages}
                      onPageChange={setEpisodesPage}
                      loading={episodesLoading}
                    />
                  )}
                </>
              ) : (
                <Card>
                  <CardContent className="p-12 text-center">
                    <div className="w-16 h-16 rounded-full bg-accent flex items-center justify-center mx-auto mb-4">
                      <FontAwesomeIcon icon={listWords.icon} className="h-8 w-8 text-muted-foreground" />
                    </div>
                    <h3 className="text-lg font-medium mb-2">{childSupported ? `No ${listWords.Noun} Found` : `${listWords.Noun} unavailable`}</h3>
                    <p className="text-sm text-muted-foreground max-w-md mx-auto">
                      {childSupported ? `No ${listWords.noun} are saved for this ${listWords.parent}. Click the Sync button to fetch ${listWords.noun}.` : `${listWords.Noun} can't be synced from this server.`}
                    </p>
                  </CardContent>
                </Card>
              )}
            </>
          )}
        </TabsContent>

        <TabsContent value="activity" className="space-y-6">
          <ActivityTable
            days={activityDays}
            onDaysChange={(days) => { setActivityDays(days); setActivityPage(1); }}
            page={activityPage}
            totalPages={activityTotalPages}
            onPageChange={setActivityPage}
            loading={activityLoading}
            rows={activityData}
            emptyMessage={`No streaming activity found for this ${isEpisode ? 'episode' : isTVShow ? 'show' : isAlbum ? 'album' : 'item'} in the selected time period.`}
          />
        </TabsContent>
      </Tabs>

      {/* Back Button */}
      {isEpisode ? (
        <Link {...appLinks.media(serverId, libraryId, mediaId)} search={{ tab: 'episodes' }}>
          <Button variant="ghost">
            <FontAwesomeIcon icon={faArrowLeft} className="mr-2 h-4 w-4" />
            Back to Show
          </Button>
        </Link>
      ) : (
        <Link {...appLinks.library(serverId, libraryId)} search={{ tab: 'media' }}>
          <Button variant="ghost">
            <FontAwesomeIcon icon={faArrowLeft} className="mr-2 h-4 w-4" />
            Back to Library
          </Button>
        </Link>
      )}
    </div>
  );
};

export default MediaDetailPage;
