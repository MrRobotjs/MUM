import type { DescribedTitleRef, TitleRef } from '../lib/requests'

// Shared destinations keep route templates and their parameters together.
// Server arguments are already-resolved URL nicknames, never numeric IDs.
export const appPaths = {
  people: '/admin/settings/people',
  user: '/admin/users/$uuid',
  server: '/admin/servers/$serverType/$serverId',
  serverUsers: '/admin/servers/$serverType/$serverId/users',
  serverUser: '/admin/servers/$serverType/$serverId/users/$username',
  serverLibraries: '/admin/servers/$serverType/$serverId/libraries',
  serverHistory: '/admin/servers/$serverType/$serverId/history',
  serverGraphs: '/admin/servers/$serverType/$serverId/graphs',
  serverResources: '/admin/servers/$serverType/$serverId/resources',
  serverUptime: '/admin/servers/$serverType/$serverId/uptime',
  library: '/admin/servers/$serverType/$serverId/libraries/$libraryId',
  media: '/admin/servers/$serverType/$serverId/libraries/$libraryId/$mediaId',
  episode: '/admin/servers/$serverType/$serverId/libraries/$libraryId/$mediaId/episodes/$episodeId',
  mediaService: '/admin/settings/media-servers/$serviceId',
  serverAdd: '/admin/settings/media-servers/$serviceId/servers/add',
  serverEdit: '/admin/settings/media-servers/$serviceId/servers/$serverId/edit',
  integrations: '/admin/settings/integrations',
  discoverSettings: '/admin/settings/discover',
  subscriptionSettings: '/admin/settings/subscriptions',
  subscriptions: '/admin/subscriptions',
  newPlan: '/admin/subscriptions/plans/new',
  plan: '/admin/subscriptions/plans/$planId',
  destinations: '/admin/settings/destinations',
  discordSettings: '/admin/settings/integrations/discord',
  discordBot: '/admin/settings/integrations/discord/bot',
  arrAppsOverview: '/admin/arr-apps',
  arrApp: '/admin/arr-apps/$appId',
  arrAppKeepSearching: '/admin/arr-apps/$appId/keep-searching',
  arrAppStuckDownloads: '/admin/arr-apps/$appId/stuck-downloads',
  arrAppsSettings: '/admin/settings/arr-apps',
  arrAppSettings: '/admin/settings/arr-apps/$appId',
  discover: '/discover',
  discoverTitle: '/discover/$mediaType/$tmdbId',
  issues: '/issues',
  newIssue: '/issues/new',
  issue: '/issues/$issueId',
  discoverCollection: '/discover/collection/$collectionId',
  discoverKeyword: '/discover/keyword/$keywordId',
  discoverMovies: '/discover/movies',
  discoverTvShows: '/discover/tv',
  discoverMovieGenre: '/discover/movies/genre/$genreId',
  discoverTvGenre: '/discover/tv/genre/$genreId',
  discoverMusic: '/discover/music',
  discoverMusicGenre: '/discover/music/genre/$genre',
  discoverAlbum: '/discover/music/$albumId',
  discoverList: '/discover/list/$listId',
  discoverPerson: '/discover/person/$personId',
  discoverCredits: '/discover/$mediaType/$tmdbId/$part',
  requests: '/requests',
  ownProfile: '/profile',
  profile: '/profile/$userUuid',
  invites: '/admin/invites',
} as const;

type ID = string | number;
/** The tabs of an Arr app's settings page. */
export const ARR_APP_SETTINGS_TABS = ['connection', 'keep-searching', 'stuck-downloads'] as const;
export type ArrAppSettingsTab = typeof ARR_APP_SETTINGS_TABS[number];
export const serverAddress = (type:string, slug:string) => `${type}/${slug}`;
const serverParams = (address:string) => { const [serverType,serverId] = address.split('/'); return {serverType,serverId}; };
export const appLinks = {
  plan: (planId: ID) => ({to: appPaths.plan, params: {planId: String(planId)}}),
  user: (uuid: string) => ({to: appPaths.user, params: {uuid}}),
  userHistory: (uuid: string) => ({to: appPaths.user, params: {uuid}, search: {tab: 'history' as const}}),
  // Opens Create Invite with the plan chosen.
  inviteToPlan: (planId: number) => ({to: appPaths.invites, search: {plan: planId}}),
  server: (serverId: string) => ({to: appPaths.server, params: serverParams(serverId)}),
  serverUsers: (serverId: string) => ({to: appPaths.serverUsers, params: serverParams(serverId)}),
  serverUser: (serverId: string, username: string) => ({to: appPaths.serverUser, params: {...serverParams(serverId), username}}),
  serverLibraries: (serverId: string) => ({to: appPaths.serverLibraries, params: serverParams(serverId)}),
  serverHistory: (serverId: string) => ({to: appPaths.serverHistory, params: serverParams(serverId)}),
  serverGraphs: (serverId: string) => ({to: appPaths.serverGraphs, params: serverParams(serverId)}),
  serverResources: (serverId: string) => ({to: appPaths.serverResources, params: serverParams(serverId)}),
  serverUptime: (serverId: string) => ({to: appPaths.serverUptime, params: serverParams(serverId)}),
  library: (serverId: string, libraryId: ID) => ({to: appPaths.library, params: {...serverParams(serverId), libraryId: String(libraryId)}}),
  media: (serverId: string, libraryId: ID, mediaId: ID) => ({to: appPaths.media, params: {...serverParams(serverId), libraryId: String(libraryId), mediaId: String(mediaId)}}),
  episode: (serverId: string, libraryId: ID, mediaId: ID, episodeId: ID) => ({to: appPaths.episode, params: {...serverParams(serverId), libraryId: String(libraryId), mediaId: String(mediaId), episodeId: String(episodeId)}}),
  mediaService: (serviceId: string) => ({to: appPaths.mediaService, params: {serviceId}}),
  serverAdd: (serviceId: string) => ({to: appPaths.serverAdd, params: {serviceId}}),
  // Arr apps are addressed by their page slug (arrAppSlug).
  arrAppsOverview: () => ({to: appPaths.arrAppsOverview}),
  arrApp: (appId: string) => ({to: appPaths.arrApp, params: {appId}}),
  arrAppKeepSearching: (appId: string) => ({to: appPaths.arrAppKeepSearching, params: {appId}}),
  arrAppStuckDownloads: (appId: string) => ({to: appPaths.arrAppStuckDownloads, params: {appId}}),
  arrAppsSettings: () => ({to: appPaths.arrAppsSettings}),
  arrAppSettings: (appId: string, tab?: ArrAppSettingsTab) => ({to: appPaths.arrAppSettings, params: {appId}, search: tab && tab !== 'connection' ? {tab} : {}}),
  serverEdit: (serviceId: string, serverId: string) => ({to: appPaths.serverEdit, params: {serviceId, serverId}}),
  // A show's TVDB ID lets Sonarr describe it when TMDB can't.
  discoverCredits: (title: {media_type: 'movie' | 'tv'; tmdb_id: number; tvdb_id?: number | null}, part: 'cast' | 'crew') => ({to: appPaths.discoverCredits, params: {mediaType: title.media_type, tmdbId: String(title.tmdb_id), part}, search: title.media_type === 'tv' && title.tvdb_id ? {tvdb: title.tvdb_id} : {}}),
  discoverCollection: (id: number) => ({to: appPaths.discoverCollection, params: {collectionId: String(id)}}),
  discoverKeyword: (id: number, type: 'movie' | 'tv') => ({to: appPaths.discoverKeyword, params: {keywordId: String(id)}, search: {type}}),
  discoverGenre: (type: 'movie' | 'tv', id: number) => ({to: type === 'tv' ? appPaths.discoverTvGenre : appPaths.discoverMovieGenre, params: {genreId: String(id)}}),
  discoverList: (list: string) => ({to: appPaths.discoverList, params: {listId: list}}),
  discoverMusicGenre: (genre: string) => ({to: appPaths.discoverMusicGenre, params: {genre}}),
  discoverAlbum: (id: string) => ({to: appPaths.discoverAlbum, params: {albumId: id}}),
  requestedTitle: (title: TitleRef) => title.media_type === 'album' ? appLinks.discoverAlbum(title.album_id) : appLinks.discoverTitle(title),
  discoverPerson: (id: number) => ({to: appPaths.discoverPerson, params: {personId: String(id)}}),
  profile: (userUuid: string) => ({to: appPaths.profile, params: {userUuid}}),
  issue: (id: number) => ({to: appPaths.issue, params: {issueId: String(id)}}),
  // A title's page opens the form with the title chosen.
  newIssue: (title?: DescribedTitleRef) => ({to: appPaths.newIssue, search: !title ? {} : title.media_type === 'album' ? {media_type: title.media_type, album_id: title.album_id} : {media_type: title.media_type, tmdb_id: title.tmdb_id, ...(title.media_type === 'tv' && title.tvdb_id ? {tvdb: title.tvdb_id} : {})}}),
  discoverTitle: (title: {media_type: 'movie' | 'tv'; tmdb_id: number; tvdb_id?: number | null}) => ({to: appPaths.discoverTitle, params: {mediaType: title.media_type, tmdbId: String(title.tmdb_id)}, search: title.media_type === 'tv' && title.tvdb_id ? {tvdb: title.tvdb_id} : {}}),
};

/** An Arr app's page when it's known, otherwise Settings → Arr Apps. */
export const arrAppPageLink = (arrAppSlug: string | undefined) => arrAppSlug ? appLinks.arrApp(arrAppSlug) : appLinks.arrAppsSettings();

export const LOGIN_PATH = "/login";
export const HOME_PATH = "/home";
export const ACCOUNT_PATH = "/account";

export type UserProfilePathInput = {
  uuid: string;
  username?: string | null;
  server_nickname?: string | null;
};

// UUIDs are globally unique even when server names and usernames coincide.
export const buildUserProfilePath = ({ uuid }: UserProfilePathInput) => `/admin/users/${uuid}`;

// Pathnames for sidebar selection use the same route templates as links.
export const serverRoutePath = (template: string, serverId: string) => template.replace("$serverType/$serverId", () => serverId);
