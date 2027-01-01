import {
  Outlet,
  RouterProvider,
  Navigate,
  redirect,
  createRouter,
  createRoute,
  createRootRoute,
} from '@tanstack/react-router'
import { lazy, Suspense } from 'react';
import { Spinner } from '@/components/ui/spinner'
import AppShell from './AppShell';
import AdminGuard from './AdminGuard';
import SignedInGuard from './SignedInGuard';
import { HOME_PATH } from './routePaths';
import { ARR_APP_SETTINGS_TABS, type ArrAppSettingsTab } from './appLinks';
import DashboardPage from '../pages/DashboardPage';
import GraphsPage from '../pages/GraphsPage';
import HomePage from '../pages/HomePage';
import ProfilePage from '../pages/ProfilePage';
import DiscoverPage from '../pages/DiscoverPage';
import DiscoverTitlePage from '../pages/DiscoverTitlePage';
import DiscoverCollectionPage from '../pages/DiscoverCollectionPage';
import DiscoverGenrePage from '../pages/DiscoverGenrePage';
import DiscoverMusicGenrePage from '../pages/DiscoverMusicGenrePage';
import DiscoverKeywordPage from '../pages/DiscoverKeywordPage';
import DiscoverPersonPage from '../pages/DiscoverPersonPage';
import DiscoverListPage from '../pages/DiscoverListPage';
import DiscoverMoviesPage from '../pages/DiscoverMoviesPage';
import DiscoverTvShowsPage from '../pages/DiscoverTvShowsPage';
import DiscoverMusicPage from '../pages/DiscoverMusicPage';
import DiscoverAlbumPage from '../pages/DiscoverAlbumPage';
import { browseSearch, genreSearch } from '../lib/discover';
import { discoverSearchAddress } from '../lib/discoverSearch';
import { albumId, musicSearch } from '../lib/music';
import DiscoverCreditsPage from '../pages/DiscoverCreditsPage';
import IssuePage from '../pages/IssuePage';
import IssuesPage from '../pages/IssuesPage';
import NewIssuePage from '../pages/NewIssuePage';
import { appPaths } from './appLinks';
import PeoplePage from '../pages/PeoplePage';
import UserDetailPage from '../pages/UserDetailPage';
import StreamingPage from '../pages/StreamingPage';
import HistoryPage from '../pages/HistoryPage';
import ArrAppPage from '../pages/ArrAppPage';
import ArrAppKeepSearchingPage from '../pages/ArrAppKeepSearchingPage';
import ArrAppStuckDownloadsPage from '../pages/ArrAppStuckDownloadsPage';
import ArrAppsOverviewPage from '../pages/ArrAppsOverviewPage';
import InvitesPage from '../pages/InvitesPage';
import InviteWizardPage from '../pages/InviteWizardPage';
import InviteLandingPage from '../pages/InviteLandingPage';
import LoginPage from '../pages/LoginPage';
import ServersPage from '../pages/ServersPage';
import LibraryDetailPage from '../pages/LibraryDetailPage';
import ServerDetailPage from '../pages/ServerDetailPage';
import MediaDetailPage, { EpisodeDetailPage } from '../pages/MediaDetailPage';
import RolesPage from '../pages/RolesPage';
import RoleEditPage from '../pages/RoleEditPage';
import RoleCreatePage from '../pages/RoleCreatePage';
import RoleEveryonePage from '../pages/RoleEveryonePage';
import AdminSettingsBadgesPage from '../pages/AdminSettingsBadgesPage';
import AdminSettingsGeneralPage from '../pages/AdminSettingsGeneralPage';
import AdminSettingsUserGeneralPage from '../pages/AdminSettingsUserGeneralPage';
import AdminSettingsMediaServersPage from '../pages/AdminSettingsMediaServersPage';
import AdminSettingsMediaServicePage from '../pages/AdminSettingsMediaServicePage';
import { AdminSettingsMediaServerAddPage } from '../pages/AdminSettingsMediaServerAddPage';
import { AdminSettingsMediaServerEditPage } from '../pages/AdminSettingsMediaServerEditPage';
import AdminSettingsDiscordPage from '../pages/AdminSettingsDiscordPage';
import AdminSettingsDiscordBotPage from '../pages/AdminSettingsDiscordBotPage';
import AdminSettingsArrAppsPage from '../pages/AdminSettingsArrAppsPage';
import AdminSettingsArrAppPage from '../pages/AdminSettingsArrAppPage';
import AdminSettingsIntegrationsPage from '../pages/AdminSettingsIntegrationsPage';
import AdminSettingsDestinationsPage from '../pages/AdminSettingsDestinationsPage';
import AdminSettingsDiscoverPage from '../pages/AdminSettingsDiscoverPage';
import AdminSettingsSubscriptionsPage from '../pages/AdminSettingsSubscriptionsPage';
import SubscriptionsPage from '../pages/SubscriptionsPage';
import PlanCreatePage from '../pages/PlanCreatePage';
import PlanEditPage from '../pages/PlanEditPage';
import AdminSettingsJobsPage from '../pages/AdminSettingsJobsPage';
import AdminSettingsCachePage from '../pages/AdminSettingsCachePage';
import AdminSettingsInfoPage from '../pages/AdminSettingsInfoPage';
import AdminSettingsNetworkPage from '../pages/AdminSettingsNetworkPage';
import AdminSettingsBackupsPage from '../pages/AdminSettingsBackupsPage';
import AdminSettingsApiDebugPage from '../pages/AdminSettingsApiDebugPage';
import AdminSettingsPage from '../pages/AdminSettingsPage';
import RequestsPage from '../pages/RequestsPage';
const ApiDocsPage = lazy(() => import('../pages/ApiDocsPage'));
import AccountSettingsPage from '../pages/AccountSettingsPage';
import SetupAccountPage from '../pages/SetupAccountPage';
import SetupAppConfigPage from '../pages/SetupAppConfigPage';
import SetupMediaServersPage from '../pages/SetupMediaServersPage';
import SetupMediaServicePage from '../pages/SetupMediaServicePage';
import SetupServerAddPage from '../pages/SetupServerAddPage';
import { ApproveSignInPage, PhoneTestPage } from '../pages/ApproveSignInPage';
import { SignInWindowPage } from '../pages/SignInWindowPage';
import SetupFinishPage from '../pages/SetupFinishPage';
import { PageTitle } from '../components/layout/PageTitle';

// Build TanStack Router route tree mirroring the previous React Router setup

// Root with outlet
const rootRoute = createRootRoute({
  component: () => <><PageTitle /><Outlet /></>,
})

// Admin login route (actual admin login page)
const userLoginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: 'login',
  component: LoginPage,
  validateSearch: (search): { next?: string; error?: string; discord?: string } => {
    return {
      next: typeof search.next === 'string' ? (search.next as string) : undefined,
      error: typeof search.error === 'string' ? (search.error as string) : undefined,
      // The outcome of Sign in with Discord.
      discord: typeof search.discord === 'string' ? (search.discord as string) : undefined,
    }
  },
})

// Opened by QR codes on a phone. The first says itself when nobody is signed in.
const approveRoute = createRoute({ getParentRoute: () => rootRoute, path: 'approve', component: ApproveSignInPage })
const phoneTestRoute = createRoute({ getParentRoute: () => rootRoute, path: 'reach', component: PhoneTestPage })
// Where a sign-in window ends.
const signInWindowRoute = createRoute({ getParentRoute: () => rootRoute, path: 'sign-in-window', component: SignInWindowPage })

// Admin layout wrapped with guard
function AdminLayout() {
  return (
    <AdminGuard>
      <AppShell />
    </AdminGuard>
  )
}

const adminRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: 'admin',
  component: AdminLayout,
})

const adminWildcardRedirect = createRoute({ getParentRoute: () => adminRoute, path: '$', component: () => <Navigate to={HOME_PATH} replace /> })

// Admin children
const adminIndexRedirect = createRoute({
  getParentRoute: () => adminRoute,
  path: '/',
  component: () => <Navigate to="/admin/dashboard" replace />,
})
const adminDashboard = createRoute({ getParentRoute: () => adminRoute, path: 'dashboard', component: DashboardPage })
const adminGraphs = createRoute({ getParentRoute: () => adminRoute, path: 'graphs', component: GraphsPage })
const homeRoute = createRoute({ getParentRoute: () => rootRoute, path: 'home', component: () => <SignedInGuard><AppShell /></SignedInGuard> })
const homeIndex = createRoute({ getParentRoute: () => homeRoute, path: '/', component: HomePage })
// Your own profile, or somebody else's by their account's UUID.
const profileRoute = createRoute({ getParentRoute: () => rootRoute, path: 'profile', component: () => <SignedInGuard><AppShell /></SignedInGuard> })
const ownProfile = createRoute({ getParentRoute: () => profileRoute, path: '/', component: ProfilePage })
const personProfile = createRoute({ getParentRoute: () => profileRoute, path: '$userUuid', component: ProfilePage })
// Issues don't need Discover: they can be about a server or anything else.
const issuesRoute = createRoute({ getParentRoute: () => rootRoute, path: 'issues', component: () => <SignedInGuard><AppShell /></SignedInGuard> })
const issuesIndex = createRoute({ getParentRoute: () => issuesRoute, path: '/', component: IssuesPage })
const newIssue = createRoute({
  getParentRoute: () => issuesRoute,
  path: 'new',
  component: NewIssuePage,
  // A title's page opens the form with its title chosen.
  validateSearch: (search: Record<string, unknown>): { media_type?: 'movie' | 'tv' | 'album'; tmdb_id?: number; album_id?: string; tvdb?: number } => {
    if (search.media_type === 'album' && albumId(search.album_id)) return { media_type: 'album', album_id: search.album_id }
    const tmdb = Number(search.tmdb_id)
    if ((search.media_type !== 'movie' && search.media_type !== 'tv') || !Number.isSafeInteger(tmdb) || tmdb < 1 || tmdb > 2147483648) return {}
    return { media_type: search.media_type, tmdb_id: tmdb, ...(search.media_type === 'tv' ? tvdbSearch(search) : {}) }
  },
})
const issueThread = createRoute({ getParentRoute: () => issuesRoute, path: '$issueId', component: IssuePage })
const discoverRoute = createRoute({ getParentRoute: () => rootRoute, path: 'discover', component: () => <SignedInGuard><AppShell discoverOnly /></SignedInGuard> })
const discoverIndex = createRoute({
  getParentRoute: () => discoverRoute,
  path: '/',
  component: DiscoverPage,
  // The search is kept in the address so title pages can carry it on and Back returns to it.
  validateSearch: discoverSearchAddress,
})
const tvdbSearch = (search: Record<string, unknown>): { tvdb?: number } => {
  const tvdb = Number(search.tvdb)
  return Number.isSafeInteger(tvdb) && tvdb > 0 && tvdb <= 2147483648 ? { tvdb } : {}
}
const discoverCredits = createRoute({ getParentRoute: () => discoverRoute, path: '$mediaType/$tmdbId/$part', component: DiscoverCreditsPage, validateSearch: tvdbSearch })
const discoverCollection = createRoute({ getParentRoute: () => discoverRoute, path: 'collection/$collectionId', component: DiscoverCollectionPage })
const discoverKeyword = createRoute({
  getParentRoute: () => discoverRoute,
  path: 'keyword/$keywordId',
  component: DiscoverKeywordPage,
  validateSearch: (search): { type: 'movie' | 'tv' } => ({ type: search.type === 'tv' ? 'tv' : 'movie' }),
})
const discoverPerson = createRoute({ getParentRoute: () => discoverRoute, path: 'person/$personId', component: DiscoverPersonPage })
const discoverMovies = createRoute({ getParentRoute: () => discoverRoute, path: 'movies', component: DiscoverMoviesPage, validateSearch: (search: Record<string, unknown>) => browseSearch(search, 'movie') })
const discoverTvShows = createRoute({ getParentRoute: () => discoverRoute, path: 'tv', component: DiscoverTvShowsPage, validateSearch: (search: Record<string, unknown>) => browseSearch(search, 'tv') })
const discoverMovieGenre = createRoute({ getParentRoute: () => discoverRoute, path: 'movies/genre/$genreId', component: () => <DiscoverGenrePage type="movie" />, validateSearch: genreSearch })
const discoverTvGenre = createRoute({ getParentRoute: () => discoverRoute, path: 'tv/genre/$genreId', component: () => <DiscoverGenrePage type="tv" />, validateSearch: genreSearch })
const discoverMusic = createRoute({ getParentRoute: () => discoverRoute, path: 'music', component: DiscoverMusicPage, validateSearch: musicSearch })
const discoverMusicGenre = createRoute({
  getParentRoute: () => discoverRoute,
  path: 'music/genre/$genre',
  component: DiscoverMusicGenrePage,
  validateSearch: (search: Record<string, unknown>): { q?: string } => {
    const { q } = musicSearch({ q: search.q })
    return q ? { q } : {}
  },
})
const discoverAlbum = createRoute({ getParentRoute: () => discoverRoute, path: 'music/$albumId', component: DiscoverAlbumPage })
const discoverList = createRoute({ getParentRoute: () => discoverRoute, path: 'list/$listId', component: DiscoverListPage })
const discoverTitle = createRoute({
  getParentRoute: () => discoverRoute,
  path: '$mediaType/$tmdbId',
  component: DiscoverTitlePage,
  validateSearch: tvdbSearch,
})
const requestsRoute = createRoute({ getParentRoute: () => rootRoute, path: 'requests', component: () => <SignedInGuard><AppShell discoverOnly /></SignedInGuard> })
const requestsIndex = createRoute({ getParentRoute: () => requestsRoute, path: '/', component: RequestsPage })
const adminAccountTabs = ['overview', 'privacy', 'credentials', 'linked-accounts', 'subscription', 'preferences', 'notifications'] as const
type AdminAccountTab = typeof adminAccountTabs[number]
const accountRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: 'account',
  component: () => <SignedInGuard><AppShell /></SignedInGuard>,
  validateSearch: (search): { tab?: AdminAccountTab; discord?: string; payment?: 'done' | 'changed' } => {
    const tabVal = typeof search.tab === 'string' && (adminAccountTabs as readonly string[]).includes(search.tab)
      ? (search.tab as AdminAccountTab)
      : undefined
    // The outcome of linking Discord, and coming back from paying or from managing payments.
    return { tab: tabVal, discord: typeof search.discord === 'string' ? search.discord : undefined, payment: search.payment === 'done' || search.payment === 'changed' ? search.payment : undefined }
  },
})
const adminStreaming = createRoute({ getParentRoute: () => adminRoute, path: 'streaming', component: StreamingPage })
const adminHistory = createRoute({ getParentRoute: () => adminRoute, path: 'history', component: HistoryPage })
// Arr Apps: an overview of them all, then each app's overview and its own pages.
const adminArrAppsOverview = createRoute({ getParentRoute: () => adminRoute, path: 'arr-apps', component: ArrAppsOverviewPage })
const adminArrApp = createRoute({ getParentRoute: () => adminRoute, path: 'arr-apps/$appId', component: ArrAppPage })
const adminArrAppKeepSearching = createRoute({ getParentRoute: () => adminRoute, path: 'arr-apps/$appId/keep-searching', component: ArrAppKeepSearchingPage })
const adminArrAppStuckDownloads = createRoute({ getParentRoute: () => adminRoute, path: 'arr-apps/$appId/stuck-downloads', component: ArrAppStuckDownloadsPage })
// The search box, so a refresh or a shared link keeps it. The Badges page
// links with a badge and server to filter by.
const peopleSearch = (search: Record<string, unknown>): { search?: string; badge?: string; server?: string } => ({
  search: typeof search.search === 'string' && search.search !== '' ? search.search : undefined,
  badge: typeof search.badge === 'string' && search.badge !== '' ? search.badge : undefined,
  server: typeof search.server === 'string' || typeof search.server === 'number' ? String(search.server) : undefined,
})
const adminPeople = createRoute({ getParentRoute: () => adminRoute, path: 'settings/people', component: PeoplePage, validateSearch: peopleSearch })
// Each person's page is below this address, so it leads to the list of them.
const adminUsers = createRoute({
  getParentRoute: () => adminRoute,
  path: 'users',
  validateSearch: peopleSearch,
  beforeLoad: ({ search }) => { throw redirect({ to: appPaths.people, search, replace: true }) },
})
const userTabs = ['profile', 'history', 'settings', 'linked-accounts', 'security'] as const
type UserTab = typeof userTabs[number]

const adminUserByUuid = createRoute({
  getParentRoute: () => adminRoute,
  path: 'users/$uuid',
  component: UserDetailPage,
  validateSearch: (search): { tab?: UserTab } => {
    const tabVal = typeof search.tab === 'string' && (userTabs as readonly string[]).includes(search.tab)
      ? (search.tab as UserTab)
      : undefined
    return { tab: tabVal }
  },
})
const adminInvites = createRoute({ getParentRoute: () => adminRoute, path: 'invites', component: InvitesPage,
  // A plan's Invite someone button opens Create Invite with the plan chosen.
  validateSearch: (search: Record<string, unknown>): { plan?: number } => {
    const plan = Number(search.plan)
    return Number.isSafeInteger(plan) && plan > 0 ? { plan } : {}
  } })
const adminSubscriptions = createRoute({ getParentRoute: () => adminRoute, path: 'subscriptions', component: SubscriptionsPage,
  validateSearch: (search): { tab?: 'plans' } => (search.tab === 'plans' ? { tab: 'plans' } : {}) })
const adminPlanCreate = createRoute({ getParentRoute: () => adminRoute, path: 'subscriptions/plans/new', component: PlanCreatePage })
const adminPlanEdit = createRoute({ getParentRoute: () => adminRoute, path: 'subscriptions/plans/$planId', component: PlanEditPage })
const adminServersList = createRoute({ getParentRoute: () => adminRoute, path: 'servers', component: ServersPage })
// A server's Overview, Users and Libraries are separate pages sharing the hero.
const adminServerDetail = createRoute({ getParentRoute: () => adminRoute, path: 'servers/$serverType/$serverId', component: () => <ServerDetailPage section="overview" /> })
const adminServerUsers = createRoute({ getParentRoute: () => adminRoute, path: 'servers/$serverType/$serverId/users', component: () => <ServerDetailPage section="users" /> })
const adminServerUserProfile = createRoute({
  getParentRoute: () => adminRoute,
  path: 'servers/$serverType/$serverId/users/$username',
  component: UserDetailPage,
  validateSearch: (search): { tab?: UserTab; id?: string } => {
    const tabVal = typeof search.tab === 'string' && (userTabs as readonly string[]).includes(search.tab)
      ? (search.tab as UserTab) : undefined
    return { tab: tabVal, id: typeof search.id === 'string' ? search.id : undefined }
  },
})
const adminServerLibraries = createRoute({ getParentRoute: () => adminRoute, path: 'servers/$serverType/$serverId/libraries', component: () => <ServerDetailPage section="libraries" /> })
const adminServerGraphs = createRoute({ getParentRoute: () => adminRoute, path: 'servers/$serverType/$serverId/graphs', component: () => <ServerDetailPage section="graphs" /> })
const adminServerHistory = createRoute({ getParentRoute: () => adminRoute, path: 'servers/$serverType/$serverId/history', component: () => <ServerDetailPage section="history" /> })
const adminServerResources = createRoute({ getParentRoute: () => adminRoute, path: 'servers/$serverType/$serverId/resources', component: () => <ServerDetailPage section="resources" /> })
const adminServerUptime = createRoute({ getParentRoute: () => adminRoute, path: 'servers/$serverType/$serverId/uptime', component: () => <ServerDetailPage section="uptime" /> })
const adminLibraryDetail = createRoute({
  getParentRoute: () => adminRoute,
  // A library lives under its server: /admin/servers/<server>/libraries/<library>.
  path: 'servers/$serverType/$serverId/libraries/$libraryId',
  component: LibraryDetailPage,
  // Validate search param "tab" for stronger typing
  validateSearch: (search): { tab?: 'overview' | 'media' | 'media-info' | 'collections' | 'stats' | 'activity' } => {
    const allowed = ['overview', 'media', 'media-info', 'collections', 'stats', 'activity'] as const
    const tabVal = typeof search.tab === 'string' && allowed.includes(search.tab as any) ? (search.tab as typeof allowed[number]) : undefined
    return { tab: tabVal }
  },
})
const mediaTabs = ['overview', 'episodes', 'tracks', 'books', 'activity'] as const
type MediaTab = typeof mediaTabs[number]
const adminMediaDetail = createRoute({
  getParentRoute: () => adminRoute,
  path: 'servers/$serverType/$serverId/libraries/$libraryId/$mediaId',
  component: MediaDetailPage,
  validateSearch: (search): { tab?: MediaTab } => {
    const tabVal = typeof search.tab === 'string' && (mediaTabs as readonly string[]).includes(search.tab)
      ? (search.tab as MediaTab)
      : undefined
    return { tab: tabVal }
  },
})
// An episode lives under its show: .../libraries/<library>/<show>/episodes/<episode>.
const episodeTabs = ['overview', 'activity'] as const
type EpisodeTab = typeof episodeTabs[number]
const adminEpisodeDetail = createRoute({
  getParentRoute: () => adminRoute,
  path: 'servers/$serverType/$serverId/libraries/$libraryId/$mediaId/episodes/$episodeId',
  component: EpisodeDetailPage,
  validateSearch: (search): { tab?: EpisodeTab } => {
    const tabVal = typeof search.tab === 'string' && (episodeTabs as readonly string[]).includes(search.tab)
      ? (search.tab as EpisodeTab)
      : undefined
    return { tab: tabVal }
  },
})
const adminSettings = createRoute({
  getParentRoute: () => adminRoute,
  path: 'settings',
  component: AdminSettingsPage,
})
const adminSettingsGeneral = createRoute({ getParentRoute: () => adminRoute, path: 'settings/general', component: AdminSettingsGeneralPage })
const adminSettingsInfo = createRoute({
  getParentRoute: () => adminRoute,
  path: 'settings/info',
  component: AdminSettingsInfoPage,
})
const adminSettingsNetwork = createRoute({ getParentRoute: () => adminRoute, path: 'settings/network', component: AdminSettingsNetworkPage })
const adminSettingsBackups = createRoute({ getParentRoute: () => adminRoute, path: 'settings/backups', component: AdminSettingsBackupsPage })
const adminSettingsJobs = createRoute({
  getParentRoute: () => adminRoute,
  path: 'settings/jobs',
  component: AdminSettingsJobsPage,
  // task: a job to open, from the top bar's Activity menu.
  validateSearch: (search): { task?: string } => ({ task: typeof search.task === 'string' && /^provider-sync-\d+-(users|libraries)$/.test(search.task) ? search.task : undefined }),
})
const adminSettingsCache = createRoute({ getParentRoute: () => adminRoute, path: 'settings/cache', component: AdminSettingsCachePage })
const adminRoles = createRoute({ getParentRoute: () => adminRoute, path: 'settings/roles', component: RolesPage })
const adminRoleCreate = createRoute({ getParentRoute: () => adminRoute, path: 'settings/roles/new', component: RoleCreatePage })
const adminRoleEveryone = createRoute({ getParentRoute: () => adminRoute, path: 'settings/roles/everyone', component: RoleEveryonePage })
const adminRoleEdit = createRoute({ getParentRoute: () => adminRoute, path: 'settings/roles/$roleId/edit', component: RoleEditPage })
const adminBadges = createRoute({ getParentRoute: () => adminRoute, path: 'settings/badges', component: AdminSettingsBadgesPage })
const adminMediaServers = createRoute({ getParentRoute: () => adminRoute, path: 'settings/media-servers', component: AdminSettingsMediaServersPage })
const adminMediaService = createRoute({ getParentRoute: () => adminRoute, path: 'settings/media-servers/$serviceId', component: AdminSettingsMediaServicePage })
const adminServerAdd = createRoute({ getParentRoute: () => adminRoute, path: 'settings/media-servers/$serviceId/servers/add', component: AdminSettingsMediaServerAddPage })
const adminServerEdit = createRoute({ getParentRoute: () => adminRoute, path: 'settings/media-servers/$serviceId/servers/$serverId/edit', component: AdminSettingsMediaServerEditPage })
const adminIntegrations = createRoute({ getParentRoute: () => adminRoute, path: 'settings/integrations', component: AdminSettingsIntegrationsPage })
const adminDiscoverSettings = createRoute({ getParentRoute: () => adminRoute, path: 'settings/discover', component: AdminSettingsDiscoverPage })
const adminSubscriptionSettings = createRoute({ getParentRoute: () => adminRoute, path: 'settings/subscriptions', component: AdminSettingsSubscriptionsPage })
const adminDestinations = createRoute({ getParentRoute: () => adminRoute, path: 'settings/destinations', component: AdminSettingsDestinationsPage })
const adminDiscord = createRoute({ getParentRoute: () => adminRoute, path: 'settings/integrations/discord', component: AdminSettingsDiscordPage })
const adminDiscordBot = createRoute({ getParentRoute: () => adminRoute, path: 'settings/integrations/discord/bot', component: AdminSettingsDiscordBotPage })
// Radarr and Sonarr; the page answers any other value with a notice.
const adminArrApps = createRoute({ getParentRoute: () => adminRoute, path: 'settings/arr-apps', component: AdminSettingsArrAppsPage })
const adminArrAppSettings = createRoute({
  getParentRoute: () => adminRoute,
  path: 'settings/arr-apps/$appId',
  component: AdminSettingsArrAppPage,
  validateSearch: (search): { tab?: ArrAppSettingsTab } => ({
    tab: typeof search.tab === 'string' && (ARR_APP_SETTINGS_TABS as readonly string[]).includes(search.tab) ? search.tab as ArrAppSettingsTab : undefined,
  }),
})
const adminApiDebug = createRoute({ getParentRoute: () => adminRoute, path: 'settings/api-debug', component: AdminSettingsApiDebugPage })
const adminUsersGeneral = createRoute({ getParentRoute: () => adminRoute, path: 'settings/users/general', component: AdminSettingsUserGeneralPage })
// API Docs is a standalone administrator page.
const adminApiDocsStandalone = createRoute({
  getParentRoute: () => rootRoute,
  path: 'admin/api-docs',
  component: () => (
    <AdminGuard>
      <Suspense
        fallback={
          <div className="flex min-h-[50vh] items-center justify-center px-6 py-10 text-muted-foreground">
            <div className="flex items-center gap-3 text-base sm:text-lg">
              <Spinner className="size-5 sm:size-6 text-muted-foreground" />
              <span>Loading API docs...</span>
            </div>
          </div>
        }
      >
        <ApiDocsPage />
      </Suspense>
    </AdminGuard>
  ),
})

// Invite routes
const inviteRoute = createRoute({ getParentRoute: () => rootRoute, path: 'invite' })
const inviteLanding = createRoute({ getParentRoute: () => inviteRoute, path: '/', component: InviteLandingPage })
const inviteWizard = createRoute({ getParentRoute: () => inviteRoute, path: '$token', component: InviteWizardPage })

const accountIndex = createRoute({ getParentRoute: () => accountRoute, path: '/', component: AccountSettingsPage })

// Setup UI
const setupRoute = createRoute({ getParentRoute: () => rootRoute, path: 'setup' })
const setupAccount = createRoute({ getParentRoute: () => setupRoute, path: 'account', component: SetupAccountPage })
const setupApp = createRoute({ getParentRoute: () => setupRoute, path: 'app', component: SetupAppConfigPage })
const setupMediaServers = createRoute({ getParentRoute: () => setupRoute, path: 'media-servers', component: SetupMediaServersPage })
const setupMediaService = createRoute({ getParentRoute: () => setupRoute, path: 'media-servers/$serviceId', component: SetupMediaServicePage })
const setupServerAdd = createRoute({ getParentRoute: () => setupRoute, path: 'media-servers/$serviceId/servers/add', component: SetupServerAddPage })
const setupFinish = createRoute({ getParentRoute: () => setupRoute, path: 'finish', component: SetupFinishPage })
const setupRootRedirect = createRoute({ getParentRoute: () => setupRoute, path: '/', component: () => <Navigate to="/setup/account" replace /> })
const setupWildcardRedirect = createRoute({ getParentRoute: () => setupRoute, path: '*', component: () => <Navigate to="/setup/account" replace /> })

// Root redirects
const rootIndexRedirect = createRoute({ getParentRoute: () => rootRoute, path: '/', component: () => <Navigate to={HOME_PATH} replace /> })
const rootWildcardRedirect = createRoute({ getParentRoute: () => rootRoute, path: '$', component: () => <Navigate to={HOME_PATH} replace /> })

const routeTree = rootRoute.addChildren([
  userLoginRoute,
  approveRoute,
  phoneTestRoute,
  signInWindowRoute,
  homeRoute.addChildren([homeIndex]),
  discoverRoute.addChildren([discoverIndex, discoverMovies, discoverTvShows, discoverMovieGenre, discoverTvGenre, discoverMusic, discoverMusicGenre, discoverAlbum, discoverList, discoverCollection, discoverKeyword, discoverPerson, discoverTitle, discoverCredits]),
  issuesRoute.addChildren([issuesIndex, newIssue, issueThread]),
  requestsRoute.addChildren([requestsIndex]),
  accountRoute.addChildren([accountIndex]),
  profileRoute.addChildren([ownProfile, personProfile]),
  adminRoute.addChildren([
    adminIndexRedirect,
    adminWildcardRedirect,
    adminDashboard,
    adminGraphs,
    adminStreaming,
    adminHistory,
    adminArrAppsOverview,
    adminArrApp,
    adminArrAppKeepSearching,
    adminArrAppStuckDownloads,
    adminPeople,
    adminUsers,
    adminUserByUuid,
    adminInvites,
    adminSubscriptions,
    adminPlanCreate,
    adminPlanEdit,
    adminServersList,
    adminServerDetail,
    adminServerUsers,
    adminServerUserProfile,
    adminServerLibraries,
    adminServerGraphs,
    adminServerHistory,
    adminServerResources,
    adminServerUptime,
    adminLibraryDetail,
    adminMediaDetail,
    adminEpisodeDetail,
    adminSettings,
    adminSettingsGeneral,
    adminSettingsInfo,
    adminSettingsNetwork, adminSettingsBackups,
    adminSettingsJobs,
    adminSettingsCache,
    adminRoles,
    adminRoleCreate,
    adminRoleEveryone,
    adminRoleEdit,
    adminBadges,
    adminMediaServers,
    adminMediaService,
    adminServerAdd,
    adminServerEdit,
    adminIntegrations,
    adminDiscoverSettings,
    adminSubscriptionSettings,
    adminDestinations,
    adminDiscord,
    adminDiscordBot,
    adminArrApps,
    adminArrAppSettings,
    adminApiDebug,
    adminUsersGeneral,
  ]),
  adminApiDocsStandalone,
  inviteRoute.addChildren([inviteLanding, inviteWizard]),
  setupRoute.addChildren([setupAccount, setupApp, setupMediaServers, setupMediaService, setupServerAdd, setupFinish, setupRootRedirect, setupWildcardRedirect]),
  rootIndexRedirect,
  rootWildcardRedirect,
])

const router = createRouter({
  routeTree,
  // Keep '+' characters unencoded in path params (e.g., server nicknames like 'Kavita++')
  pathParamsAllowedCharacters: ['+'],
})

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
  interface HistoryState {
    from?: string
    userUuid?: string
    /** Opens Movies, TV Shows or Music with the filters dialog open. */
    filtering?: boolean
    /** The visit started on Movies or TV Shows, so the search box above a title's page searches there. */
    searchIn?: 'movie' | 'tv'
    /** Opens Movies or TV Shows with the cursor in the search box, to keep typing. */
    searching?: boolean
  }
}

export const AppRouter = () => <RouterProvider router={router} />

export default AppRouter;
