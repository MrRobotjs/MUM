package main

import (
	"app/server/providers/provider"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type attemptWindow struct {
	start time.Time
	count int
}
type App struct {
	locationCache provider.LocationCache
	// playback holds socket playback events until the next activity read.
	playback        playbackEvents
	logger          *slog.Logger
	scheduler       *syncScheduler
	providerSockets *providerSocketRuntime
	autoLanguages   *autoLanguageRuntime
	store           *Store
	queue           *LogQueue
	hub             *realtimeHub
	handler         http.Handler
	dummyHash       string
	passwordSlots   chan struct{}
	provisionSlots  chan struct{}
	// signInSlots bounds media server sign-ins in flight, apart from provisioning.
	signInSlots chan struct{}
	// quickConnect holds Jellyfin Quick Connect sign-ins in progress.
	quickConnect        quickConnectAttempts
	tofaLogin           tofaLoginAttempts
	phoneReach          phoneReachTests
	provisionMu         sync.Mutex
	provisionClosing    bool
	provisionWG         sync.WaitGroup
	provisionCtx        context.Context
	provisionCancel     context.CancelFunc
	loginMu             sync.Mutex
	attempts            map[string]attemptWindow
	startup             *startupSettings
	discordBot          *discordBotRuntime
	framePolicy         atomic.Pointer[framePolicy]
	SecureCookies       bool
	TrustedProxies      []netip.Prefix // Reverse proxies whose X-Forwarded-* headers are honoured.
	ProviderHTTP        *http.Client
	DiscordAPI          string // test-only override of the fixed Discord API base
	StripeAPI           string // test-only override of Stripe's API
	DiscordCDN          string // test-only override of Discord's image server
	syncRun             sync.Mutex
	refreshRun          sync.Mutex
	refreshUsersRun     sync.Mutex
	refreshLibrariesRun sync.Mutex
	refreshListSlot     chan struct{}
	syncMu              sync.Mutex
	syncState           map[string]any
	// Library item catalogue runs (bounded) and the per-process image URL key.
	// API route patterns, recorded at registration for the OpenAPI document.
	apiRoutes     []apiRoute
	catalogueMu   sync.Mutex
	catalogueRuns map[int64]*catalogueProgress
	episodeRuns   map[int64]bool
	// Library-wide episode runs continue after their request; they are
	// tracked so shutdown can cancel and wait for them, and each library's
	// last outcome is kept for its sync status.
	catalogueClosing bool
	catalogueWG      sync.WaitGroup
	catalogueCtx     context.Context
	catalogueCancel  context.CancelFunc
	episodeOutcomes  map[int64]map[string]any
	imageKey         []byte
	imageSlots       chan struct{}
	imageCache       imageCache
	diskImages       *diskImageCache
	debugLogs        *debugPayloadLog
	tautulli         tautulliBoard
	backups          backupRuntime
	seerr            seerrBoard
	plexCounts       plexCountCache
	refreshProgress  refreshProgressBoard
	liveLibraries    liveLibraryBoard
	libraryRequests  libraryRequestBoard
	healthNow        chan int64 // servers whose live connection connected or dropped
	arrHealth        integrationHealthCache
	// statisticsSlots bounds concurrent server statistics reads.
	statisticsSlots chan struct{}
	// tmdb reads titles for Discover; the limiters cap each account's Discover
	// reads and new requests.
	tmdb             *tmdbClient
	music            *musicCatalogue
	discoverLimits   *accountLimiter
	requestLimits    *accountLimiter
	issueLimits      *accountLimiter
	invitationLimits *accountLimiter
	inviteViewLimits *accountLimiter
	paymentLimits    *accountLimiter
	deviceTestLimits *accountLimiter
	// pushHTTP reaches the notification services of phones and computers. It
	// stays out of the debug log, because a device's address is a secret.
	pushHTTP *http.Client
	// newDeviceWait is how long a test message waits before it tries a new
	// device again.
	newDeviceWait time.Duration
	// issueWebhookMu orders privacy changes and webhook delivery without holding SQLite during HTTP.
	issueWebhookMu sync.Mutex
}

func NewApp(store *Store, queue *LogQueue, assets fs.FS) (*App, error) {
	dummy, err := hashPassword("invalid-login-dummy-password")
	if err != nil {
		return nil, err
	}
	a := &App{logger: slog.Default(), store: store, queue: queue, dummyHash: dummy, passwordSlots: make(chan struct{}, 4), attempts: make(map[string]attemptWindow)}
	schedulerCtx, schedulerCancel := context.WithCancel(context.Background())
	a.scheduler = &syncScheduler{ctx: schedulerCtx, cancel: schedulerCancel, done: make(chan struct{}), healthDone: make(chan struct{}), refreshDone: make(chan struct{}), keepSearchingDone: make(chan struct{}), autoLanguagesDone: make(chan struct{}), handoffDone: make(chan struct{}), albumEditionsDone: make(chan struct{}), planEndingsDone: make(chan struct{}), planEndingsWake: make(chan struct{}, 1), stripeDone: make(chan struct{}), backupsDone: make(chan struct{}), deviceNoticesDone: make(chan struct{}), stripeWake: make(chan struct{}, 1), handoffWake: make(chan struct{}, 1), requestCheckWake: make(chan struct{}, 1), runner: newUUID()}
	a.refreshListSlot = make(chan struct{}, 1)
	a.startup = defaultStartupSettings(store.dataDir)
	a.framePolicy.Store(newFramePolicy(a.frameSites(context.Background())))
	a.autoLanguages = newAutoLanguageRuntime()
	a.discordBot = newDiscordBotRuntime()
	a.healthNow = make(chan int64, 32)
	a.providerSockets = &providerSocketRuntime{workers: map[int64]*providerSocketWorker{}, done: make(chan struct{}), dialSlots: make(chan struct{}, 8)}
	store.activitySocketConnected = a.activitySocketConnected
	a.provisionSlots = make(chan struct{}, 2)
	a.signInSlots = make(chan struct{}, 8)
	a.catalogueRuns = map[int64]*catalogueProgress{}
	a.episodeRuns = map[int64]bool{}
	a.episodeOutcomes = map[int64]map[string]any{}
	a.catalogueCtx, a.catalogueCancel = context.WithCancel(context.Background())
	a.imageSlots = make(chan struct{}, 16)
	// Browsers and the disk cache keep images too; this only saves reading
	// the ones in demand again.
	a.imageCache.limit = 16 << 20
	a.imageCache.ttl = 30 * time.Minute
	if a.diskImages, err = openDiskImageCache(store.dataDir); err != nil {
		a.logger.Warn("Image cache unavailable", "error", err)
	} else {
		if err := a.reconcileImageCacheFolders(context.Background()); err != nil {
			a.logger.Warn("Could not reconcile image cache folders", "error", err)
		}
		if err := a.applyImageCachePolicy(); err != nil {
			a.logger.Warn("Could not enforce image cache limit", "error", err)
		}
	}
	a.statisticsSlots = make(chan struct{}, 4)
	a.tmdb = newTMDBClient(tmdbBuildKey)
	a.music = newMusicCatalogue()
	a.discoverLimits = &accountLimiter{limit: discoverAccountLimit, window: time.Minute}
	a.requestLimits = &accountLimiter{limit: requestAccountLimit, window: time.Hour}
	a.issueLimits = &accountLimiter{limit: issueAccountMax, window: time.Hour}
	a.inviteViewLimits = &accountLimiter{limit: 60, window: time.Minute}
	a.invitationLimits = &accountLimiter{limit: 120, window: time.Minute}
	a.deviceTestLimits = &accountLimiter{limit: 5, window: time.Minute}
	a.newDeviceWait = 2500 * time.Millisecond
	a.pushHTTP = &http.Client{Timeout: deliveryTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	a.paymentLimits = &accountLimiter{limit: 20, window: 10 * time.Minute}
	if err := a.loadTMDBKey(context.Background()); err != nil {
		return nil, err
	}
	// Provider HTTP goes through the debug log's transport, which records
	// responses only while a service's HTTP stream is switched on.
	a.debugLogs = newDebugPayloadLog(store)
	if err := a.debugLogs.load(context.Background()); err != nil {
		a.logger.Warn("Debug logging settings unavailable", "code", consoleErrorCode(err))
	}
	a.ProviderHTTP = &http.Client{Timeout: 8 * time.Second, Transport: debugTransport{log: a.debugLogs}}
	a.imageKey = make([]byte, 32)
	if _, err := rand.Read(a.imageKey); err != nil {
		return nil, err
	}
	a.provisionCtx, a.provisionCancel = context.WithCancel(context.Background())
	if err := a.recoverProvisioning(context.Background()); err != nil {
		return nil, err
	}
	if err := a.recoverEdit(context.Background()); err != nil {
		return nil, err
	}
	if err := a.recoverPlanAccess(context.Background()); err != nil {
		return nil, err
	}
	if err := recoverHistoryImports(context.Background(), store); err != nil {
		return nil, err
	}
	a.clearTautulliCopies()
	a.hub = newRealtimeHub(store)
	mux := http.NewServeMux()
	// Every API route pattern is recorded for the generated OpenAPI document,
	// so the document cannot drift from the routes actually served.
	handle := func(pattern string, handler func(http.ResponseWriter, *http.Request)) {
		// Traffic has its own limit so counting a view cannot exhaust sign-up attempts.
		if strings.Contains(pattern, "/api/public/invitations/{token}") && pattern != "POST /api/public/invitations/{token}/view" {
			handler = a.limitShortInvitationRequests(handler)
		}
		mux.HandleFunc(pattern, handler)
		if method, path, ok := strings.Cut(pattern, " "); ok && strings.HasPrefix(path, "/api/") {
			a.apiRoutes = append(a.apiRoutes, apiRoute{method, path})
		}
	}
	handle("GET /api/openapi/openapi.json", a.openAPIDocument)
	handle("GET /api/activity/images/{item}", a.activityImageProxy)
	handle("POST /api/servers/{server}/image-cache/clear", a.clearServerImageCache)
	handle("GET /api/settings/image-cache", a.getImageCacheSettings)
	handle("PUT /api/settings/image-cache", a.saveImageCacheSettings)
	handle("POST /api/settings/image-cache/clear", a.clearAllImageCache)
	handle("POST /api/settings/image-cache/catalogues/{catalogue}/clear", a.clearCatalogueImageCache)
	handle("GET /api/activity/history-images/{item}", a.activityHistoryImageProxy)
	handle("GET /api/activity/imported-history-images/{item}", a.importedHistoryImageProxy)
	handle("GET /api/activity/avatars/{item}", a.activityAvatarProxy)
	handle("GET /api/user-avatars/{item}", a.userAvatarProxy)
	handle("GET /api/service-avatars/{item}", a.serviceAvatarProxy)
	handle("GET /api/discord-avatars/{item}", a.discordAvatarProxy)
	handle("POST /api/public/invitations/{token}/plex-authorizations", a.startInvitationPlexAuthorization)
	handle("POST /api/public/invitations/{token}/receipt", a.publicProvisioningReceipt)
	handle("POST /api/public/invitations/{token}/plex-authorizations/{authorization}/poll", a.pollInvitationPlexAuthorization)
	handle("POST /api/public/invitations/{token}/plex-authorizations/{authorization}/confirm", a.confirmInvitationPlexAuthorization)
	handle("GET /api/account/profile", a.accountProfile)
	handle("POST /api/account/password", a.changeAccountPassword)
	handle("PATCH /api/account/email", a.changeAccountEmail)
	handle("GET /api/account/preferences", a.accountPreferences)
	handle("PUT /api/account/preferences", a.saveAccountPreferences)
	handle("GET /api/account/avatar", a.accountAvatar)
	handle("PUT /api/account/avatar", a.accountAvatar)
	handle("GET /api/account/display", a.accountDisplay)
	handle("GET /api/account/notification-settings", a.notificationSettings)
	handle("PUT /api/account/notification-settings", a.notificationSettings)
	handle("POST /api/account/notification-devices", a.addNotificationDevice)
	handle("POST /api/account/notification-devices/test", a.testNotificationDevice)
	handle("DELETE /api/account/notification-devices/{device}", a.removeNotificationDevice)
	handle("GET /api/settings/destinations", a.notificationDestinations)
	handle("GET /api/settings/discover", a.discoverSettingsView)
	handle("GET /api/settings/request-limits", a.defaultLimitsView)
	handle("PUT /api/settings/request-limits", a.saveDefaultLimits)
	handle("PUT /api/settings/discover", a.saveDiscoverSettings)
	handle("GET /api/settings/subscriptions", a.subscriptionSettingsView)
	handle("PUT /api/settings/subscriptions", a.saveSubscriptionSettings)
	handle("GET /api/settings/subscriptions/stripe", a.stripeSettingsView)
	handle("PUT /api/settings/subscriptions/stripe", a.saveStripeSettings)
	handle("POST /api/settings/subscriptions/stripe/disconnect", a.disconnectStripe)
	handle("GET /api/plans", a.plansView)
	handle("POST /api/plans", a.createPlan)
	handle("GET /api/plans/{plan}", a.planView)
	handle("PUT /api/plans/{plan}", a.updatePlan)
	handle("POST /api/plans/{plan}/archive", a.archivePlan)
	handle("POST /api/plans/{plan}/restore", a.restorePlan)
	handle("GET /api/plan-members", a.planMembersView)
	handle("GET /api/plan-members/people", a.planPeople)
	handle("POST /api/plan-members", a.addPlanMember)
	handle("POST /api/plan-members/{member}/access", a.giveMemberAccess)
	handle("POST /api/plan-members/{member}/remove", a.removePlanMember)
	handle("POST /api/plan-members/{member}/renew", a.renewPlanMember)
	handle("POST /api/plan-members/{member}/end", a.endPlanMember)
	handle("POST /api/plan-members/{member}/change", a.changeMemberPlan)
	handle("POST /api/plan-members/end-held", a.endHeldMembers)
	handle("PUT /api/users/subscriptions/shown", a.showSubscriptions)
	handle("POST /api/settings/destinations", a.saveNotificationDestination)
	handle("POST /api/settings/destinations/test", a.testNotificationDestination)
	handle("POST /api/settings/destinations/preview", a.previewNotificationDestination)
	handle("PUT /api/settings/destinations/{destination}", a.saveNotificationDestination)
	handle("PUT /api/settings/destinations/{destination}/enabled", a.changeNotificationDestination)
	handle("DELETE /api/settings/destinations/{destination}", a.changeNotificationDestination)
	handle("GET /api/account/authenticator", a.accountAuthenticator)
	handle("POST /api/account/authenticator/set-up", a.setUpAuthenticator)
	handle("POST /api/account/authenticator/turn-on", a.turnOnAuthenticator)
	handle("POST /api/account/authenticator/recovery-codes", a.makeRecoveryCodes)
	handle("POST /api/account/authenticator/turn-off", a.turnOffAuthenticator)
	handle("GET /api/account/sign-ins", a.waitingSignIns)
	handle("POST /api/account/sign-ins/{sign_in}/open", a.openSignInApproval)
	handle("POST /api/account/sign-ins/{sign_in}/approve", a.approveSignIn)
	handle("POST /api/account/sign-ins/{sign_in}/stop", a.stopSignIn)
	handle("GET /api/account/sessions", a.accountSessions)
	handle("GET /api/account/home", a.accountHomePage)
	handle("GET /api/account/profile-settings", a.ownProfileSettings)
	handle("PUT /api/account/profile-settings", a.saveProfileSettings)
	handle("GET /api/profiles/{user}", a.profileView)
	handle("GET /api/profiles/{user}/posters/{kind}/{item}", a.profilePoster)
	handle("GET /api/settings/profiles", a.profilesSettingView)
	handle("PUT /api/settings/profiles", a.saveProfilesSetting)
	handle("GET /api/account/watching", a.accountWatching)
	handle("GET /api/account/subscription", a.accountSubscription)
	handle("POST /api/account/subscription", a.startSubscription)
	handle("POST /api/account/subscription/access", a.retryOwnAccess)
	handle("POST /api/account/subscription/checkout", a.openCheckout)
	handle("POST /api/account/subscription/checkout/check", a.checkCheckout)
	handle("POST /api/account/subscription/portal", a.openPortal)
	handle("POST /api/account/subscription/portal/check", a.checkPortal)
	handle("DELETE /api/account/sessions/{session}", a.endAccountSessions)
	handle("POST /api/account/sessions/sign-out-others", a.endAccountSessions)
	handle("POST /api/account/sessions/sign-out-all", a.endAccountSessions)
	handle("PUT /api/account/display", a.saveAccountDisplay)
	handle("GET /api/account/username", a.accountUsername)
	handle("PATCH /api/account/username", a.changeAccountUsername)
	handle("GET /api/account/service-links", a.accountServiceLinks)
	handle("POST /api/account/service-links", a.linkAccountService)
	handle("DELETE /api/account/service-links/{service}", a.unlinkAccountService)
	handle("POST /api/account/initial-credentials", a.setInitialCredentials)
	handle("GET /api/account/discord", a.accountDiscord)
	handle("POST /api/account/discord", a.startDiscordLink)
	handle("DELETE /api/account/discord", a.unlinkDiscord)
	handle("GET /api/admin-requests", a.reviewRequests)
	handle("GET /api/admin-requests/summary", a.requestReviewSummary)
	handle("GET /api/admin-requests/blocklist", a.listBlocklist)
	handle("PUT /api/admin-requests/blocklist", a.blockTitle)
	handle("GET /api/admin-requests/seerr-import", a.seerrStatus)
	handle("DELETE /api/admin-requests/seerr-import", a.discardSeerr)
	handle("POST /api/admin-requests/seerr-import/check", a.checkSeerr)
	handle("POST /api/admin-requests/seerr-import/start", a.startSeerrImport)
	handle("DELETE /api/admin-requests/blocklist/{kind}/{title}", a.unblockTitle)
	handle("POST /api/admin-requests/{request}/approve", a.decideRequest("approved"))
	handle("POST /api/admin-requests/{request}/decline", a.decideRequest("declined"))
	handle("POST /api/admin-requests/{request}/retry", a.retryRequest)
	handle("GET /api/admin-requests/{request}/deletion", a.requestDeletion)
	handle("GET /api/admin-requests/{request}/arr-page", a.requestArrPageLink)
	handle("POST /api/admin-requests/{request}/delete", a.deleteRequest)
	handle("GET /api/admin-roles", a.adminRolesRead)
	handle("GET /api/admin-roles/{role}", a.adminRolesRead)
	handle("GET /api/admin-roles/everyone", a.everyonePermissionsRead)
	handle("PUT /api/admin-roles/everyone", a.changeEveryonePermissions)
	handle("GET /api/admin-roles/{role}/users", a.adminRoleMembersRead)
	handle("GET /api/admin-permissions", a.adminPermissionsRead)
	handle("POST /api/admin-roles", a.changeAdminRole)
	handle("PUT /api/admin-roles/{role}", a.changeAdminRole)
	handle("DELETE /api/admin-roles/{role}", a.changeAdminRole)
	handle("POST /api/admin-roles/reorder", a.changeAdminRole)
	handle("POST /api/admin-roles/{role}/memberships", a.changeAdminRoleMembership)
	handle("GET /api/admin-roles/{role}/candidates", a.adminRoleCandidatesRead)
	handle("POST /api/plex/authorizations", a.startPlexAuthorization)
	handle("POST /api/plex/authorizations/{authorization}/poll", a.pollPlexAuthorization)
	handle("POST /api/plex/authorizations/{authorization}/confirm", a.confirmPlexAuthorization)
	handle("GET /api/notifications", a.notificationList)
	handle("POST /api/notifications/state", a.notificationState)
	handle("GET /api/activity/current", a.activityRead)
	handle("POST /api/activity/current/{observation}/terminate", a.terminateStream)
	handle("GET /api/activity/history", a.activityRead)
	handle("GET /api/activity/summary", a.activitySummary)
	handle("GET /api/graphs/analytics", a.graphAnalytics)
	handle("GET /api/graphs/breakdowns", a.graphBreakdowns)
	handle("GET /api/graphs/play-history", a.graphPlayHistory)
	handle("GET /api/activity/identities/{identity}/current", a.activityRead)
	handle("GET /api/activity/identities/{identity}/history", a.activityRead)
	handle("GET /api/activity/identities/{identity}/timeline", a.identityTimeline)
	handle("POST /api/activity/identities/{identity}/timeline/delete", a.deleteTimelinePlays)
	handle("GET /api/activity/timeline", a.serverTimeline)
	handle("POST /api/activity/servers/{server}/timeline/delete", a.deleteServerTimelinePlays)
	handle("GET /api/activity/identities/{identity}/history-import", a.personHistoryImportStatus)
	handle("POST /api/activity/identities/{identity}/history-import", a.startPersonHistoryImport)
	handle("GET /api/activity/identities/{identity}/plays", a.identityPlayTotals)
	handle("GET /api/activity/identities/{identity}/summary", a.activitySummary)
	handle("GET /api/settings/activity-monitoring", a.activityMonitorSettings)
	handle("GET /api/settings/streaming-map", a.streamingMapSettings)
	handle("PUT /api/settings/streaming-map", a.streamingMapSettings)
	handle("GET /api/activity/map-tiles/{theme}/{z}/{x}/{y}", a.streamingMapTile)
	handle("PUT /api/settings/activity-monitoring/{server}", a.configureActivityMonitor)
	handle("GET /api/health", a.health)
	handle("GET /api/setup/status", a.setupStatus)
	handle("POST /api/setup/account", a.setupAccount)
	handle("POST /api/auth/login", a.login)
	handle("POST /api/auth/code", a.enterSignInCode)
	handle("POST /api/auth/code/set-up", a.setUpAtSignIn)
	handle("POST /api/auth/code/set-up/turn-on", a.turnOnAtSignIn)
	handle("POST /api/auth/code/approval", a.startSignInApproval)
	handle("POST /api/auth/code/approval/check", a.checkSignInApproval)
	handle("POST /api/auth/phone-test/{test}", a.phoneReached)
	handle("POST /api/auth/refresh", a.refresh)
	handle("POST /api/auth/logout", a.logout)
	handle("POST /api/auth/plex", a.startPlexLogin)
	handle("POST /api/auth/plex/{attempt}/poll", a.pollPlexLogin)
	handle("POST /api/auth/quick-connect", a.startQuickConnectLogin)
	handle("POST /api/auth/quick-connect/{attempt}/poll", a.pollQuickConnectLogin)
	handle("POST /api/auth/tofa", a.startTofaLogin)
	handle("POST /api/auth/tofa/{attempt}/poll", a.pollTofaLogin)
	handle("POST /api/auth/tofa/{attempt}/cancel", a.cancelTofaLogin)
	handle("GET /api/auth/methods", a.signInMethods)
	handle("POST /api/auth/service", a.serviceLogin)
	handle("POST /api/auth/discord", a.startDiscordLogin)
	handle("GET /api/auth/session", a.session)
	handle("POST /api/setup/app", a.setupConfig)
	handle("POST /api/setup/complete", a.setupComplete)
	handle("GET /api/settings/general", a.generalSettings)
	handle("PATCH /api/settings/general", a.saveGeneralSettings)
	handle("GET /api/settings/sessions", a.sessionSettings)
	handle("PUT /api/settings/sessions", a.saveSessionSettings)
	handle("GET /api/settings/network", a.networkSettings)
	handle("PATCH /api/settings/network", a.saveNetworkSettings)
	handle("POST /api/settings/network/phone-test", a.startPhoneReach)
	handle("GET /api/settings/network/phone-test/{test}", a.phoneReachResult)
	handle("PUT /api/settings/log-level", a.saveLogLevel)
	handle("GET /api/settings/backups", a.backupsPage)
	handle("POST /api/settings/backups", a.makeBackupNow)
	handle("PUT /api/settings/backups", a.saveBackupSettings)
	handle("POST /api/settings/backups/file", a.uploadBackup)
	handle("DELETE /api/settings/backups/restore", a.cancelRestore)
	handle("DELETE /api/settings/backups/{backup}", a.deleteBackup)
	handle("POST /api/settings/backups/{backup}/download", a.startBackupDownload)
	handle("GET /api/settings/backups/download/{ticket}", a.downloadBackup)
	handle("POST /api/settings/backups/{backup}/restore", a.restoreBackup)
	handle("PUT /api/settings/home-message", a.saveHomeMessage)
	handle("GET /api/settings/sign-in", a.signInSettings)
	handle("GET /api/settings/sign-in/passwordless", a.passwordlessAccounts)
	handle("PUT /api/settings/sign-in", a.saveSignInSettings)
	handle("GET /api/settings/runtime-info", a.runtimeInfo)
	handle("GET /api/activity/statistics", a.activityStatistics)
	handle("GET /api/audit-events", a.recentAuditEvents)
	handle("GET /api/settings/discord", a.getDiscordSettings)
	handle("PATCH /api/settings/discord", a.saveDiscordSettings)
	handle("POST /api/settings/discord/test", a.testDiscordSettings)
	handle("GET /api/settings/discord/add-members", a.discordAddMembers)
	handle("GET /api/settings/discord-bot", a.getDiscordBot)
	handle("PUT /api/settings/discord-bot", a.updateDiscordBot)
	handle("PUT /api/settings/discord-bot/token", a.setDiscordBotToken)
	handle("GET /api/settings/discord-bot/channels", a.discordBotChannels)
	handle("GET /api/arr-apps", a.listArrApps)
	handle("GET /api/arr-apps/health", a.readIntegrationHealth)
	handle("POST /api/arr-apps/health/check", a.refreshIntegrationHealth)
	handle("POST /api/arr-apps", a.createArrApp)
	handle("POST /api/arr-apps/test", a.testArrApp)
	handle("PUT /api/arr-apps/{app}", a.updateArrApp)
	handle("DELETE /api/arr-apps/{app}", a.deleteArrApp)
	handle("PUT /api/arr-apps/{app}/requests", a.setArrTakesRequests)
	handle("GET /api/arr-apps/overview", a.arrAppsOverview)
	handle("GET /api/arr-apps/keep-searching", a.listKeepSearching)
	handle("GET /api/arr-apps/keep-searching/summary", a.keepSearchingDashboard)
	handle("POST /api/arr-apps/{app}/keep-searching/reset", a.resetKeepSearchingTotals)
	handle("PUT /api/arr-apps/{app}/keep-searching", a.saveKeepSearching)
	handle("POST /api/arr-apps/{app}/keep-searching/run", a.runKeepSearchingNow)
	handle("GET /api/arr-apps/{app}/keep-searching/cooldowns", a.keepSearchingCooldowns)
	handle("GET /api/arr-apps/{app}/keep-searching/history", a.keepSearchingHistory)
	handle("GET /api/arr-apps/{app}/keep-searching/runs", a.keepSearchingRuns)
	handle("GET /api/arr-apps/stuck-downloads", a.listStuckDownloads)
	handle("GET /api/arr-apps/{app}/stuck-downloads/removals", a.stuckDownloadRemovals)
	handle("GET /api/arr-apps/{app}/stuck-downloads/runs", a.stuckDownloadRuns)
	handle("PUT /api/arr-apps/{app}/stuck-downloads", a.saveStuckDownloads)
	handle("POST /api/arr-apps/{app}/stuck-downloads/run", a.runStuckDownloadsNow)
	handle("GET /api/settings/tmdb", a.getTMDBSettings)
	handle("PUT /api/settings/tmdb", a.saveTMDBKey)
	handle("DELETE /api/settings/tmdb", a.removeTMDBKey)
	handle("GET /api/discover/search", a.discoverSearch)
	handle("GET /api/discover/movie/{tmdb}", a.discoverDetailsHandler("movie"))
	handle("GET /api/discover/tv/{tmdb}", a.discoverDetailsHandler("tv"))
	handle("GET /api/discover/tv/{tmdb}/season/{season}", a.discoverSeasonHandler)
	handle("GET /api/discover/images", a.discoverImage)
	handle("GET /api/discover/music", a.discoverMusic)
	handle("GET /api/discover/music/genres", a.discoverMusicGenres)
	handle("GET /api/discover/music/genres/pictures", a.discoverMusicGenrePictures)
	handle("GET /api/discover/music/genres/{genre}/rows", a.discoverMusicGenre)
	handle("GET /api/discover/music/{album}", a.discoverAlbumHandler)
	handle("GET /api/discover/music/{album}/artists", a.discoverAlbumArtists)
	handle("GET /api/discover/music/{album}/more", a.discoverMoreAlbums)
	handle("GET /api/discover/collection/{collection}", a.discoverCollectionHandler)
	handle("GET /api/discover/keyword/{keyword}", a.discoverKeywordHandler)
	handle("GET /api/discover/person/{person}", a.discoverPersonHandler)
	handle("GET /api/discover/lists/{list}", a.discoverList)
	handle("GET /api/discover/browse/{kind}", a.discoverBrowse)
	handle("GET /api/discover/genres/{kind}", a.discoverGenres)
	handle("GET /api/discover/genres/{kind}/pictures", a.discoverGenrePictures)
	handle("GET /api/discover/genres/{kind}/{genre}", a.discoverGenre)
	handle("GET /api/discover/languages", a.discoverLanguages)
	handle("GET /api/discover/regions", a.discoverRegions)
	handle("GET /api/discover/certifications/{kind}", a.discoverCertifications)
	handle("GET /api/discover/providers/{kind}", a.discoverProviders)
	handle("GET /api/discover/companies", a.discoverFind("/search/company", "companies"))
	handle("GET /api/discover/keywords", a.discoverFind("/search/keyword", "keywords"))
	handle("GET /api/requests", a.listRequests)
	handle("GET /api/requests/allowance", a.requestAllowance)
	handle("GET /api/requests/requesters", a.requesters)
	handle("GET /api/requests/advanced", a.advancedRequests)
	handle("GET /api/users/{user}/request-limits", a.userLimitsView)
	handle("PUT /api/users/{user}/request-limits", a.saveUserLimits)
	handle("POST /api/requests", a.createRequest)
	handle("POST /api/requests/follow", a.followRequests)
	handle("POST /api/requests/unfollow", a.unfollowRequests)
	handle("DELETE /api/requests/{request}", a.cancelRequest)
	handle("GET /api/issues", a.listIssues)
	handle("GET /api/issues/counts", a.issueCounts)
	handle("GET /api/issues/servers", a.listIssueServers)
	handle("GET /api/issues/summary", a.issueSummary)
	handle("GET /api/issues/similar", a.similarIssues)
	handle("POST /api/issues", a.createIssue)
	handle("POST /api/issues/bulk-status", a.bulkMarkIssues)
	handle("GET /api/issues/{issue}", a.issueThread)
	handle("PATCH /api/issues/{issue}", a.editIssue)
	handle("GET /api/issues/{issue}/edits", a.issueDetailsEdits)
	handle("DELETE /api/issues/{issue}", a.deleteIssue)
	handle("POST /api/issues/{issue}/posts", a.replyToIssue)
	handle("PATCH /api/issues/{issue}/posts/{post}", a.editIssuePost)
	handle("GET /api/issues/{issue}/posts/{post}/edits", a.issuePostEdits)
	handle("GET /api/issues/{issue}/posts/{post}/edits/{revision}", a.issuePostRevision)
	handle("PUT /api/issues/{issue}/status", a.setIssueStatus)
	handle("PUT /api/issues/{issue}/progress", a.setIssueProgress)
	handle("PUT /api/issues/{issue}/conversation-lock", a.setIssueConversationLock)
	handle("PUT /api/issues/{issue}/visibility", a.setIssueVisibility)
	handle("POST /api/issues/{issue}/follow", a.followIssue)
	handle("DELETE /api/issues/{issue}/follow", a.unfollowIssue)
	handle("GET /api/settings/scheduled-tasks", a.scheduledTasks)
	handle("GET /api/servers/{server}/refresh-settings", a.serverRefreshSettings)
	handle("GET /api/servers/{server}/refresh-runs", a.serverRefreshRuns)
	handle("GET /api/settings/debug-logging", a.getDebugLogging)
	handle("PUT /api/settings/debug-logging", a.saveDebugLogging)
	handle("GET /api/settings/debug-logging/entries", a.debugLogEntries)
	handle("GET /api/settings/debug-logging/files/{name}", a.downloadDebugLog)
	handle("DELETE /api/settings/debug-logging/files", a.clearDebugLogs)
	handle("PUT /api/servers/{server}/refresh-settings", a.serverRefreshSettings)
	handle("GET /api/servers/{server}/auto-languages", a.getAutoLanguages)
	handle("PUT /api/servers/{server}/auto-languages", a.saveAutoLanguages)
	handle("POST /api/servers/{server}/auto-languages/run", a.runAutoLanguagesNow)
	handle("GET /api/settings/auto-languages", a.listAutoLanguages)
	handle("POST /api/events", a.ingestEvents)
	handle("POST /api/chat", a.postChat)
	handle("GET /api/chat", a.getChat)
	handle("GET /api/providers", a.providers)
	handle("POST /api/providers/{provider}/enable", a.setProviderEnabled)
	handle("POST /api/providers/{provider}/disable", a.setProviderEnabled)
	handle("POST /api/providers/{provider}/test-connection", a.testProviderConnection)
	handle("GET /api/providers/{provider}/servers", a.listServers)
	handle("POST /api/providers/{provider}/servers", a.saveServer)
	handle("GET /api/servers", a.listServers)
	handle("POST /api/servers", a.saveServer)
	handle("GET /api/servers/{server}", a.getServer)
	handle("GET /api/servers/{server}/statistics/bandwidth", a.serverBandwidth)
	handle("GET /api/servers/{server}/statistics/resources", a.serverResources)
	handle("GET /api/servers/{server}/statistics/host", a.serverHostMetrics)
	handle("PATCH /api/servers/{server}", a.saveServer)
	handle("DELETE /api/servers/{server}", a.deleteServer)
	handle("POST /api/servers/{server}/test-connection", a.testSavedServer)
	handle("POST /api/servers/{server}/sync", a.syncServerEndpoint)
	handle("POST /api/servers/{server}/sync-libraries", a.syncServerEndpoint)
	handle("POST /api/servers/{server}/refresh-libraries", a.startLibrariesRefresh)
	handle("POST /api/servers/{server}/sync-users", a.syncServerEndpoint)
	handle("GET /api/servers/{server}/play-history", a.playHistoryStatus)
	handle("GET /api/servers/{server}/uptime", a.serverUptime)
	handle("GET /api/servers/uptime-summary", a.serversUptimeSummary)
	handle("GET /api/servers/{server}/accounts", a.serverAccounts)
	handle("GET /api/servers/{server}/accounts/lookup", a.lookupServerAccount)
	handle("GET /api/servers/{server}/library-activity", a.serverLibraryActivity)
	handle("POST /api/servers/{server}/play-history/import", a.startPlayHistoryImport)
	handle("GET /api/servers/{server}/play-history/imports", a.playHistoryImports)
	handle("GET /api/servers/{server}/play-history/tautulli", a.tautulliStatus)
	handle("DELETE /api/servers/{server}/play-history/tautulli", a.discardTautulli)
	handle("POST /api/servers/{server}/play-history/tautulli/connect", a.connectTautulli)
	handle("POST /api/servers/{server}/play-history/tautulli/file", a.uploadTautulli)
	handle("POST /api/servers/{server}/play-history/tautulli/import", a.importTautulli)
	handle("GET /api/libraries", a.listLibraries)
	handle("GET /api/libraries/{library}", a.listLibraries)
	handle("GET /api/libraries/{library}/media", a.libraryCatalogueItems)
	handle("GET /api/libraries/{library}/media-info", a.libraryMediaInfo)
	handle("GET /api/libraries/{library}/media/{item}", a.libraryCatalogueItem)
	// A series' episodes and an album's tracks share one child catalogue.
	for _, c := range childCatalogues {
		handle("GET /api/libraries/{library}/media/{item}/"+c.Noun, func(w http.ResponseWriter, r *http.Request) { a.listChildCatalogue(w, r, c) })
		handle("POST /api/libraries/{library}/media/{item}/"+c.Noun+"/sync", func(w http.ResponseWriter, r *http.Request) { a.syncChildCatalogue(w, r, c) })
		handle("POST /api/libraries/{library}/media/{item}/"+c.Noun+"/purge", func(w http.ResponseWriter, r *http.Request) { a.purgeChildCatalogue(w, r, c) })
	}
	handle("POST /api/libraries/{library}/sync", a.syncLibraryCatalogue)
	handle("POST /api/libraries/{library}/refresh", a.startLibraryRefresh)
	handle("POST /api/libraries/{library}/purge", a.purgeLibraryCatalogue)
	handle("GET /api/libraries/{library}/sync-status", a.librarySyncStatus)
	handle("GET /api/libraries/{library}/stats", a.libraryStats)
	handle("GET /api/libraries/{library}/activity", a.libraryActivity)
	handle("GET /api/libraries/{library}/media/{item}/activity", a.itemActivity)
	handle("GET /api/libraries/{library}/media/{item}/episodes/{episode}", a.catalogueEpisodeItem)
	handle("GET /api/libraries/{library}/media/{item}/episodes/{episode}/activity", a.episodeActivity)
	handle("GET /api/libraries/{library}/collections", a.libraryCollections)
	handle("GET /api/media/images/{item}", a.catalogueImageProxy)
	handle("GET /api/media/collections/images/{collection}", a.collectionImageProxy)
	handle("GET /api/media/backdrops/{item}", a.itemBackdropProxy)
	handle("GET /api/sync/status", a.getSyncStatus)
	handle("GET /api/users", a.listUsers)
	handle("POST /api/users", a.createUser)
	handle("GET /api/users/{user}", a.listUsers)
	handle("GET /api/users/servers", a.listUserServers)
	handle("GET /api/users/servers/{server}/libraries", a.listUserServerLibraries)
	handle("GET /api/users/{user}/notes", a.profileNotes)
	handle("PUT /api/users/{user}/notes", a.profileNotes)
	handle("GET /api/users/{user}/activation", a.humanActivation)
	handle("PUT /api/users/{user}/activation", a.humanActivation)
	handle("POST /api/users/{user}/sessions/sign-out", a.endUserSessions)
	handle("GET /api/users/{user}/local-credentials", a.humanCredentials)
	handle("PUT /api/users/{user}/local-credentials", a.humanCredentials)
	handle("GET /api/users/{user}/authenticator", a.userAuthenticator)
	handle("POST /api/users/{user}/authenticator/turn-off", a.turnOffUserAuthenticator)
	handle("GET /api/users/{user}/expiry", a.humanExpiry)
	handle("PUT /api/users/{user}/expiry", a.humanExpiry)
	handle("GET /api/service-accounts/{service}/expiry", a.serviceExpiry)
	handle("PUT /api/service-accounts/{service}/expiry", a.serviceExpiry)
	handle("GET /api/service-accounts/{service}/remote-access", a.serviceRemoteAccess)
	handle("POST /api/service-accounts/{service}/remote-access/disable", a.disableServiceRemoteAccess)
	handle("POST /api/service-accounts/{service}/remote-access/enable", a.enableServiceRemoteAccess)
	handle("POST /api/service-accounts/{service}/remote-access/delete", a.deleteServiceRemoteAccess)
	handle("GET /api/users/{user}/remote-access", a.profileRemoteAccess)
	handle("GET /api/users/{user}/debug", a.userDebug)
	handle("GET /api/badges", a.serviceBadges)
	handle("POST /api/users/sync-all", a.syncAllUsers)
	handle("POST /api/users/edit/prepare", a.prepareEdit)
	handle("GET /api/users/eligible-for-purge", a.eligibleForPurge)
	handle("GET /api/users/without-server-access", a.listAccessReviews)
	handle("POST /api/users/without-server-access/keep", a.keepAccessReviews)
	handle("POST /api/users/without-server-access/restore", a.restoreAccessReviews)
	handle("GET /api/users/link-suggestions", a.listLinkSuggestions)
	handle("POST /api/users/link-suggestions/accept", a.answerLinkSuggestion("accept"))
	handle("POST /api/users/link-suggestions/dismiss", a.answerLinkSuggestion("dismiss"))
	handle("POST /api/users/link-suggestions/restore", a.answerLinkSuggestion("restore"))
	handle("GET /api/users/your-accounts", a.listYourAccounts)
	handle("POST /api/users/your-accounts/link", a.answerYourAccount("link"))
	handle("POST /api/users/your-accounts/dismiss", a.answerYourAccount("dismiss"))
	handle("POST /api/users/your-accounts/restore", a.answerYourAccount("restore"))
	handle("POST /api/users/edit/expiry", a.editExpiry)
	handle("GET /api/users/edit/review", a.editsForReview)
	handle("POST /api/edit-operations/{operation}/ignore", a.ignoreEdit)
	handle("POST /api/edit-operations/{operation}/execute", a.executeEdit)
	handle("GET /api/edit-operations/{operation}", a.readEditReceipt)
	handle("POST /api/edit-operations/{operation}/reconcile", a.reconcileEdit)
	handle("GET /api/account-links/{user}/{service}", a.accountLinkCapabilities)
	handle("GET /api/account-links/{user}/accounts", a.accountLinkAccounts)
	handle("GET /api/account-links/{user}/leftover", a.accountLinkLeftover)
	handle("PUT /api/account-links/{user}/{service}", a.changeAccountLink)
	handle("DELETE /api/account-links/{user}/{service}", a.changeAccountLink)
	handle("POST /api/account-links/{user}/{service}/move", a.moveAccountLink)
	handle("GET /api/invitations", a.listInvitations)
	handle("POST /api/invitations", a.createInvitation)
	handle("GET /api/shareable-servers", a.listShareableServers)
	handle("GET /api/invitations/options", a.invitationChoices)
	handle("GET /api/invitations/{invitation}/traffic", a.inviteTraffic)
	handle("GET /api/invitations/{invitation}", a.getInvitation)
	handle("PATCH /api/invitations/{invitation}", a.updateInvitation)
	handle("GET /api/invitations/{invitation}/share-link", a.invitationShareLink)
	handle("POST /api/invitations/actions", a.invitationActions)
	handle("DELETE /api/invitations/{invitation}", a.revokeInvitation)
	handle("POST /api/public/invitations/{token}/view", a.recordInviteView)
	handle("GET /api/public/invitations/{token}", a.publicInvitation)
	handle("GET /api/public/invitation-paths/{path}", a.resolveInvitationPath)
	handle("POST /api/public/invitations/{token}/discord-authorizations", a.startInvitationDiscord)
	handle("GET /api/public/invitations/{token}/discord-authorization", a.invitationDiscordStatus)
	handle("GET /api/discord/callback", a.discordCallback)
	handle("POST /api/public/invitations/{token}/redeem", a.redeemInvitation)
	handle("POST /api/public/invitations/{token}/payment", a.openSignUpPayment)
	handle("POST /api/public/invitations/{token}/payment/check", a.checkSignUpPayment)
	handle("POST /api/public/invitations/{token}/payment/cancel", a.cancelSignUpPayment)
	handle("GET /api/provisioning-jobs/{job}", a.getProvisioningJob)
	handle("GET /api/provisioning-jobs", a.listProvisioningJobs)
	handle("POST /api/provisioning-jobs/{job}/plex/{server}/{plex_action}", a.plexAdministratorJobAction)
	handle("POST /api/provisioning-jobs/{job}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("action") == "resume" {
			a.resumeProvisioningJob(w, r)
			return
		}
		if r.PathValue("action") != "disable-accounts" && r.PathValue("action") != "cancel" {
			fail(w, 404, "NOT_FOUND", "Review action not found")
			return
		}
		a.reviewProvisioningJob(w, r)
	})
	handle("GET /ws", a.hub.serve)
	handle("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "NOT_FOUND", "API route not found") })
	handle("/socket.io/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "NOT_FOUND", "Route not found") })
	mux.Handle("/", spaHandler(assets, func(r *http.Request) bool { return a.setting(r.Context(), "SETUP_COMPLETE", "") == "true" }))
	crossOrigin := http.NewCrossOriginProtection()
	a.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = withSessionDevice(a.applyForwarded(r))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		a.framePolicy.Load().apply(w.Header())
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		// Requests that change something are refused when a browser sends them
		// from another site: by its Sec-Fetch-Site header, or, without one, by an
		// Origin naming another host. The scheme is not compared, so a sign-in
		// through an HTTPS reverse proxy works before the proxy is trusted.
		// Requests with neither header (tools, scripts) are allowed.
		if err := crossOrigin.Check(r); err != nil {
			fail(w, 403, "ORIGIN_REJECTED", "Origin is not permitted")
			return
		}
		mux.ServeHTTP(w, r)
	})
	return a, nil
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }
func (a *App) CloseRealtime() {
	a.hub.close()
	a.debugLogs.close()
}

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}
func fail(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func decodeBody(w http.ResponseWriter, r *http.Request, value any) bool {
	return decodeJSONBody(w, r, value, false)
}

func decodeStrictBody(w http.ResponseWriter, r *http.Request, value any) bool {
	return decodeJSONBody(w, r, value, true)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, value any, strict bool) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "JSON_REQUIRED", "Send application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if strict {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(value); err != nil {
		fail(w, 400, "INVALID_BODY", "Invalid JSON body")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		fail(w, 400, "INVALID_BODY", "One JSON object is required")
		return false
	}
	return true
}
func bearer(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if scheme != "Bearer" {
		return ""
	}
	return token
}

// principal admits any signed-in account; require also checks a permission.
func (a *App) principal(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	p, err := a.store.Authenticate(r.Context(), bearer(r))
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return p, false
	}
	return p, true
}

const passwordSlotWait = 10 * time.Second

func (a *App) passwordAdmission(w http.ResponseWriter, r *http.Request) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	a.loginMu.Lock()
	now := time.Now()
	window := a.attempts[ip]
	if now.Sub(window.start) >= time.Minute {
		window = attemptWindow{start: now}
	}
	window.count++
	if len(a.attempts) >= 4096 {
		for key, old := range a.attempts {
			if now.Sub(old.start) > time.Minute {
				delete(a.attempts, key)
			}
		}
	}
	allowed := window.count <= 20 && (len(a.attempts) < 4096 || !a.attempts[ip].start.IsZero())
	if allowed {
		a.attempts[ip] = window
	}
	a.loginMu.Unlock()
	if !allowed {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "RATE_LIMITED", "Try again later")
		return false
	}
	// Checking a password takes a lot of memory, so few are checked at once
	// and the others wait for their turn.
	wait := time.NewTimer(passwordSlotWait)
	defer wait.Stop()
	select {
	case a.passwordSlots <- struct{}{}:
		return true
	case <-wait.C:
	case <-r.Context().Done():
	}
	fail(w, 503, "BUSY", "Try again shortly")
	return false
}

func (a *App) setRefreshCookie(w http.ResponseWriter, r *http.Request, t sessionTokens) {
	cookie := &http.Cookie{Name: "mum_refresh", Value: t.Refresh, Path: "/api/auth", HttpOnly: true, Secure: a.secureCookie(r), SameSite: http.SameSiteStrictMode}
	if t.Remember {
		cookie.Expires = t.RefreshExpires
		cookie.MaxAge = int(time.Until(t.RefreshExpires).Seconds())
	}
	http.SetCookie(w, cookie)
}

func (a *App) setupAccount(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Confirm  string `json:"confirm_password"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Username) == "" || len(input.Username) > 255 || input.Password != input.Confirm {
		fail(w, 400, "INVALID_ACCOUNT", "Valid username and matching passwords required")
		return
	}
	if !a.passwordAdmission(w, r) {
		return
	}
	defer func() { <-a.passwordSlots }()
	hash, err := hashPassword(input.Password)
	if err != nil {
		fail(w, 400, "INVALID_PASSWORD", err.Error())
		return
	}
	uuid, err := a.store.CreateAccount(r.Context(), "", input.Username, hash, true)
	if errors.Is(err, ErrConflict) {
		fail(w, 409, "SETUP_CLOSED", "Owner already exists")
		return
	}
	if err != nil {
		fail(w, 500, "SETUP_FAILED", "Could not create owner")
		return
	}
	tokens, err := a.store.issuePasswordSession(r.Context(), uuid, hash, 1, false)
	if err != nil {
		fail(w, 500, "SESSION_FAILED", "Sign in to continue")
		return
	}
	a.setRefreshCookie(w, r, tokens)
	respond(w, 201, map[string]any{"access_token": tokens.Access})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	if !a.passwordAdmission(w, r) {
		return
	}
	// The place is given up once the password is checked: saving the session
	// can wait for the database.
	done := sync.OnceFunc(func() { <-a.passwordSlots })
	defer done()
	var uuid, hash string
	var revision int64
	err := a.store.reader.QueryRowContext(r.Context(), "SELECT uuid,password_hash,profile_revision FROM user_accounts WHERE local_username=?", strings.TrimSpace(input.Username)).Scan(&uuid, &hash, &revision)
	if err != nil {
		hash = a.dummyHash
	}
	valid := verifyPassword(hash, input.Password)
	if err != nil || !valid {
		fail(w, 401, "INVALID_CREDENTIALS", "Invalid username or password")
		return
	}
	var upgraded string
	if passwordNeedsRehash(hash) {
		upgraded, err = newPasswordHash(input.Password)
		if err != nil {
			fail(w, 500, "SIGN_IN_FAILED", "Sign-in is temporarily unavailable")
			return
		}
	}
	done()
	tokens, err := a.store.issuePasswordSessionWithUpgrade(r.Context(), uuid, hash, revision, input.Remember, upgraded)
	if err != nil {
		fail(w, 401, "INVALID_CREDENTIALS", "Account is unavailable")
		return
	}
	p, err := loadPrincipal(r.Context(), a.store.reader, uuid)
	if err != nil {
		fail(w, 401, "INVALID_CREDENTIALS", "Account is unavailable")
		return
	}
	a.answerSignIn(w, r, tokens, p, "")
}
func (a *App) refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("mum_refresh")
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	ctx := context.WithValue(r.Context(), backgroundRefreshKey{}, r.Header.Get("X-MUM-Background") == "1")
	tokens, p, err := a.store.refreshSession(ctx, cookie.Value)
	if errors.Is(err, errRefreshReused) {
		// Someone else used a copy of this sign-in; it has been ended.
		a.hub.closeAccountConnections(p.UUID)
		a.logger.Warn("Sign-in session ended: a replaced refresh key was used again", "user", p.UUID)
		http.SetCookie(w, &http.Cookie{Name: "mum_refresh", Path: "/api/auth", Value: "", MaxAge: -1, HttpOnly: true, Secure: a.secureCookie(r), SameSite: http.SameSiteStrictMode})
		fail(w, 401, "SESSION_ENDED", "This sign-in was ended because it was used from somewhere else. Sign in again.")
		return
	}
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Session expired")
		return
	}
	// Two tabs renewing at once: the slower one gets an access key and keeps
	// the cookie the faster one received.
	if tokens.Refresh != "" {
		a.setRefreshCookie(w, r, tokens)
	}
	respond(w, 200, map[string]any{"access_token": tokens.Access, "user": p})
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	refresh := ""
	if cookie, err := r.Cookie("mum_refresh"); err == nil {
		refresh = cookie.Value
	}
	if err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), "DELETE FROM app_sessions WHERE id IN(SELECT session_id FROM session_access_tokens WHERE token_hash=?) OR refresh_hash=?", tokenHash(bearer(r)), tokenHash(refresh))
		return err
	}); err != nil {
		fail(w, 500, "LOGOUT_FAILED", "Could not revoke session")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "mum_refresh", Path: "/api/auth", Value: "", MaxAge: -1, HttpOnly: true, Secure: a.secureCookie(r), SameSite: http.SameSiteStrictMode})
	respond(w, 200, map[string]any{"success": true})
}
func (a *App) session(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok {
		return
	}
	features, err := readDiscoverSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	subscriptions, err := readSubscriptionSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	flags := features.flags()
	var hidden bool
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT subscriptions_hidden FROM user_accounts WHERE uuid=?", p.UUID).Scan(&hidden); err != nil {
		domainError(w, err)
		return
	}
	flags["subscriptions"] = subscriptions.Enabled && (!hidden || p.can("view_subscriptions"))
	if flags["profiles"], err = profilesEnabled(r.Context(), a.store.reader); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"user": p, "permissions": p.Permissions, "setup_complete": a.setting(r.Context(), "SETUP_COMPLETE", "") == "true", "feature_flags": flags, "app_name": a.setting(r.Context(), "APP_NAME", "MUM")})
}

func (a *App) setting(ctx context.Context, key, fallback string) string {
	var value string
	if err := a.store.reader.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", key).Scan(&value); err != nil {
		return fallback
	}
	return value
}
func putSetting(ctx context.Context, tx *sql.Tx, key, value string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value,value_type) VALUES(?,?,'string') ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}
func (a *App) setupStatus(w http.ResponseWriter, r *http.Request) {
	var account bool
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE kind='owner')").Scan(&account); err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Database unavailable")
		return
	}
	configured := a.setting(r.Context(), "APP_CONFIGURED", "") == "true"
	complete := a.setting(r.Context(), "SETUP_COMPLETE", "") == "true"
	steps := []string{}
	if account {
		steps = append(steps, "account")
	}
	if configured {
		steps = append(steps, "app")
	}
	var providersConfigured bool
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type WHERE s.is_active=1 AND p.enabled=1)").Scan(&providersConfigured); err != nil {
		domainError(w, err)
		return
	}
	if providersConfigured {
		steps = append(steps, "media-servers")
	}
	respond(w, 200, map[string]any{"account_complete": account, "app_complete": configured, "media_servers_complete": providersConfigured, "discord_complete": false, "setup_complete": complete, "completed_steps": steps})
}
func (a *App) setupConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	if p.Kind != "owner" {
		fail(w, 403, "FORBIDDEN", "Owner permission required")
		return
	}
	var input struct {
		Name   string `json:"app_name"`
		Public string `json:"public_address"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	input.Public = strings.TrimRight(strings.TrimSpace(input.Public), "/")
	if code, message, valid := validAppSettings(input.Name, input.Public); !valid {
		fail(w, 400, code, message)
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		var closed bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM settings WHERE key='SETUP_COMPLETE' AND value='true')").Scan(&closed); err != nil {
			return err
		}
		if closed {
			return ErrConflict
		}
		for key, value := range map[string]string{"APP_NAME": input.Name, "APP_BASE_URL": input.Public, "APP_CONFIGURED": "true"} {
			if err := putSetting(r.Context(), tx, key, value); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, ErrConflict) {
		fail(w, 409, "SETUP_CLOSED", "Setup is complete")
		return
	}
	if err != nil {
		fail(w, 500, "SAVE_FAILED", "Could not save settings")
		return
	}
	respond(w, 200, map[string]any{"app_name": input.Name})
}
func (a *App) setupComplete(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	if p.Kind != "owner" {
		fail(w, 403, "FORBIDDEN", "Owner permission required")
		return
	}
	if a.setting(r.Context(), "APP_CONFIGURED", "") != "true" {
		fail(w, 409, "SETUP_INCOMPLETE", "Configure the application first")
		return
	}
	if err := a.store.write(r.Context(), func(tx *sql.Tx) error { return putSetting(r.Context(), tx, "SETUP_COMPLETE", "true") }); err != nil {
		fail(w, 500, "SAVE_FAILED", "Could not complete setup")
		return
	}
	respond(w, 200, map[string]any{"setup_complete": true})
}
func (a *App) generalSettings(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{"app_name": a.setting(r.Context(), "APP_NAME", "MUM")})
}
func (a *App) health(w http.ResponseWriter, r *http.Request) {
	if a.store.reader.PingContext(r.Context()) != nil || a.queue.Err() != nil {
		fail(w, 503, "UNHEALTHY", "Persistence is unavailable")
		return
	}
	respond(w, 200, map[string]any{"status": "ok"})
}
func (a *App) ingestEvents(w http.ResponseWriter, r *http.Request) {
	_, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var entry LogEntry
	if !decodeBody(w, r, &entry) {
		return
	}
	if err := a.queue.Enqueue(entry); err != nil {
		status := 400
		if errors.Is(err, ErrQueueFull) {
			status = 429
		} else if errors.Is(err, ErrQueueFailed) || errors.Is(err, ErrQueueClosed) {
			status = 503
		}
		fail(w, status, "EVENT_REJECTED", "Event could not be accepted")
		return
	}
	respond(w, 202, map[string]any{"accepted": true, "durable": false})
}

// spaHandler serves embedded assets and the SPA shell. Until first-run setup
// is complete, page requests outside the setup wizard redirect to it, as the
// Flask app's setup_required did; API, socket and asset requests are not
// redirected.
func spaHandler(assets fs.FS, setupComplete func(*http.Request) bool) http.Handler {
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "Method not allowed", 405)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		page := name == "index.html" || !strings.Contains(path.Base(name), ".") && !strings.HasPrefix(name, "api") && !strings.HasPrefix(name, "ws") && !strings.HasPrefix(name, "assets/") && !strings.HasPrefix(name, "static/")
		if page && name != "setup" && !strings.HasPrefix(name, "setup/") && !setupComplete(r) {
			http.Redirect(w, r, "/setup", http.StatusFound)
			return
		}
		if info, err := fs.Stat(assets, name); err == nil && !info.IsDir() {
			switch name {
			case "manifest.webmanifest":
				w.Header().Set("Content-Type", "application/manifest+json")
				w.Header().Set("Cache-Control", "no-cache")
			case "notifications-worker.js":
				w.Header().Set("Cache-Control", "no-cache")
			}
			files.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(name, "api") || strings.HasPrefix(name, "ws") || strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "static/") || strings.Contains(path.Base(name), ".") {
			http.NotFound(w, r)
			return
		}
		body, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			http.Error(w, "Frontend assets unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method != "HEAD" {
			_, _ = w.Write(body)
		}
	})
}
