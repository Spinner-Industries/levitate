package testutil

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	authhandlers "github.com/Spinner-Industries/levitate/auth-kit/handlers"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/config"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/handlers"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/strava"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/wahoo"
	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/progress"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
)

// ServerOptions controls optional parameters for NewServerWithOptions.
type ServerOptions struct {
	AppConfig handlers.AppConfig
	// AppleAllowedAudiences configures Sign in with Apple aud validation.
	AppleAllowedAudiences []string
	// AppleSDKStub enables the local-only opaque Apple identity token fixture.
	AppleSDKStub bool
	// StagingDebugSecret overrides the STAGING_DEBUG_SECRET env var used by the
	// debug impersonate endpoint. Set to "" to test the no-secret code path.
	StagingDebugSecret string
	// QALoginSecret enables POST /auth/qa with this secret when non-empty. The
	// route still requires APP_ENV=staging, like the real server.
	QALoginSecret string
	// TrainerBotUserID overrides the TRAINER_BOT_USER_ID environment variable.
	// Set to a specific user ID to test the ?source=trainer-importer filter.
	TrainerBotUserID string
	// Science stands in for PubMed, OpenAlex and Unpaywall behind the admin
	// paper feed and lookup. Nil means every call fails as an upstream error,
	// so no test reaches the network.
	Science handlers.ScienceSource
	// AppleClient stands in for the configured set of Apple clients. Both calls
	// take the client ID selected from the verified token audience.
	AppleClient interface {
		ExchangeAuthorizationCode(ctx context.Context, clientID, code string) (apple.CodeExchange, error)
		Revoke(ctx context.Context, clientID, refreshToken string) error
	}
	// AppleVerifier stubs Apple identity-token verification so tests can pick
	// the verified audience without reaching Apple's JWKS endpoint.
	AppleVerifier    authhandlers.AppleTokenVerifier
	AppleTokenCipher *apple.TokenCipher
	// SendsOff runs the server as a copy that sends nothing outward
	// (OUTWARD_SENDS_OFF), as cmd/server/main.go does.
	SendsOff bool
	// Integrations replaces the provider registry; nil is every provider with
	// nothing configured. IntegrationCipher encrypts connected accounts'
	// tokens (INTEGRATION_TOKEN_KEY); nil is none.
	Integrations      *integrations.Registry
	IntegrationCipher *apple.TokenCipher
	// GoogleAPIBaseURL points the Google Calendar client at a stub
	// (googlecalendartest); empty is Google itself.
	GoogleAPIBaseURL string
	// Strava is the client the Strava connect flow uses; nil is one for
	// Strava itself with nothing configured. SiteURL is PUBLIC_SITE_URL.
	Strava  *strava.Client
	SiteURL string
	// StravaImporter imports what Strava's webhook and a new connection
	// bring; nil is one on Strava. StravaWebhookVerifyToken is
	// STRAVA_WEBHOOK_VERIFY_TOKEN.
	StravaImporter           *strava.Importer
	StravaWebhookVerifyToken string
	// Wahoo is the client the Wahoo connect flow uses; nil is one for Wahoo
	// itself with nothing configured.
	Wahoo *wahoo.Client
	// WahooImporter imports what Wahoo's webhook and a new connection
	// bring; nil is one on Wahoo. WahooWebhookToken is WAHOO_WEBHOOK_TOKEN.
	WahooImporter     *wahoo.Importer
	WahooWebhookToken string
	// Badges stands in for the badge evaluator run after each workout log is
	// saved. Nil means the real db.BadgeStore.
	Badges handlers.BadgeEvaluator
}

// NewServer builds the full chi router (identical to cmd/server/main.go), runs
// migrations, and returns an httptest.Server backed by the provided pool.
// t.Cleanup closes the server; the caller is responsible for cleaning up DB rows.
func NewServer(t *testing.T, pool *pgxpool.Pool, jwtSecret []byte) *httptest.Server {
	t.Helper()
	return NewServerWithOptions(t, pool, jwtSecret, ServerOptions{
		StagingDebugSecret: os.Getenv("STAGING_DEBUG_SECRET"),
		TrainerBotUserID:   os.Getenv("TRAINER_BOT_USER_ID"),
	})
}

// NewServerWithOptions is like NewServer but accepts explicit options, allowing
// callers to override values that NewServer reads from the environment (e.g.
// STAGING_DEBUG_SECRET) so that edge-case paths can be tested with the canonical
// middleware stack rather than a hand-rolled router.
func NewServerWithOptions(t *testing.T, pool *pgxpool.Pool, jwtSecret []byte, opts ServerOptions) *httptest.Server {
	t.Helper()

	ensureMigrated(t, pool)
	ugcFilter, err := ugc.New([]string{"objectionable"})
	if err != nil {
		t.Fatalf("create test UGC filter: %v", err)
	}
	if opts.AppleSDKStub && opts.AppleTokenCipher == nil {
		var err error
		opts.AppleTokenCipher, err = apple.NewTokenCipher(bytes.Repeat([]byte{1}, 32))
		if err != nil {
			t.Fatalf("create test Apple token cipher: %v", err)
		}
	}

	authHandler := authhandlers.NewAuthHandlerWithConfig(pool, jwtSecret, authhandlers.AuthHandlerConfig{
		AllowedAudiences: opts.AppleAllowedAudiences,
		AppleSDKStub:     opts.AppleSDKStub,
		AppleClients:     opts.AppleClient,
		AppleVerifier:    opts.AppleVerifier,
		TokenCipher:      opts.AppleTokenCipher,
		Tokens:           appmiddleware.Tokens(pool),
		SendsOff:         opts.SendsOff,
	})
	profileHandler := handlers.NewUserProfileHandler(db.NewUserProfileStore(pool), pool)
	ugcContentValidator := db.NewUGCContentValidator(pool, ugcFilter)
	if opts.Strava == nil {
		opts.Strava = strava.FromEnv(func(string) string { return "" })
	}
	if opts.Wahoo == nil {
		opts.Wahoo = wahoo.FromEnv(func(string) string { return "" })
	}
	if opts.Integrations == nil {
		opts.Integrations = integrations.FromEnv(func(string) string { return "" }, opts.IntegrationCipher != nil, opts.SendsOff).
			WithRevoke(strava.Provider, opts.Strava.Revoke).
			WithRevoke(wahoo.Provider, opts.Wahoo.Revoke)
	}
	profileHandler.WithIntegrations(opts.Integrations)
	integrationStore := db.NewIntegrationConnectionStore(pool, opts.IntegrationCipher)
	googleCalendar := googlecalendar.Register(opts.Integrations, integrationStore, db.NewGoogleCalendarSyncStore(pool), googlecalendar.Config{
		RedirectURI: "http://localhost:3000/settings/integrations/google-calendar/callback", BaseURL: opts.GoogleAPIBaseURL,
	})
	accountDeletionHandler := handlers.NewAccountDeletionHandler(pool, opts.AppleClient, opts.AppleTokenCipher).WithSendsOff(opts.SendsOff).
		WithIntegrations(opts.Integrations, integrationStore)
	adminUserHandler := handlers.NewAdminUserHandler(db.NewAdminUserStore(pool), accountDeletionHandler)
	bugReportHandler := handlers.NewBugReportHandler(db.NewBugReportStore(pool))
	crashReportHandler := handlers.NewCrashReportHandler(db.NewCrashReportStore(pool))
	movementSourceStore := db.NewMovementSourceStore(pool)
	movementRelationStore := db.NewMovementRelationStore(pool)
	movementVoteStore := db.NewMovementVoteStore(pool)
	movementHandler := handlers.NewMovementHandler(db.NewMovementStore(pool), movementSourceStore, movementRelationStore, movementVoteStore, opts.TrainerBotUserID)
	exerciseHandler := handlers.NewExerciseHandler(db.NewExerciseStore(pool), opts.TrainerBotUserID)
	exerciseFamilyHandler := handlers.NewExerciseFamilyHandler(db.NewExerciseFamilyStore(pool))
	poseHandler := handlers.NewPoseHandler(db.NewPoseStore(pool))
	studyHandler := handlers.NewStudyHandler(db.NewStudyStore(pool))
	if opts.Science == nil {
		opts.Science = offlineScience{}
	}
	adminScienceHandler := handlers.NewAdminScienceHandler(opts.Science, db.NewStudyStore(pool))
	adminStudyHandler := handlers.NewAdminStudyHandler(db.NewStudyStore(pool), opts.Science)
	workoutHandler := handlers.NewWorkoutHandler(db.NewWorkoutStore(pool), opts.TrainerBotUserID)
	catalogArchiveHandler := handlers.NewCatalogArchiveHandler(db.NewCatalogArchiveStore(pool))
	bulkCatalogDeleteHandler := handlers.NewBulkCatalogDeleteHandler(db.NewExerciseStore(pool), db.NewMovementStore(pool), db.NewWorkoutStore(pool))
	contentAccessHandler := handlers.NewContentAccessHandler(db.NewContentAccessStore(pool))
	progressionHandler := handlers.NewProgressionHandler(db.NewProgressionStore(pool))
	coachMarketplaceHandler := handlers.NewCoachMarketplaceHandler(db.NewCoachProfileStore(pool))
	adaptiveEngine := adaptive.NewEngine(pool, adaptive.DefaultConfig())
	workoutLogHandler := handlers.NewWorkoutLogHandler(db.NewWorkoutLogStore(pool), db.NewPersonalRecordStore(pool)).
		WithAdaptiveEngine(adaptiveEngine)
	if opts.Badges == nil {
		opts.Badges = db.NewBadgeStore(pool)
	}
	workoutLogHandler.WithBadges(opts.Badges)
	deloadHandler := handlers.NewDeloadHandler(adaptiveEngine)
	painSuggestionHandler := handlers.NewPainSuggestionHandler(db.NewPainSuggestionStore(pool), db.NewSuggestionStore(pool))
	suggestionHandler := handlers.NewSuggestionHandler(adaptiveEngine, db.NewSuggestionStore(pool))
	scheduleSuggestionHandler := handlers.NewScheduleSuggestionHandler(db.NewQueuedWorkoutStore(pool), adaptive.DefaultConfig())
	resistanceTypeHandler := handlers.NewResistanceTypeHandler(db.NewResistanceTypeStore(pool))
	weightTypeHandler := handlers.NewWeightTypeHandler(db.NewWeightTypeStore(pool))
	bandTypeHandler := handlers.NewBandTypeHandler(db.NewBandTypeStore(pool))
	machineTypeHandler := handlers.NewMachineTypeHandler(db.NewMachineTypeStore(pool))
	gymHandler := handlers.NewGymHandler(db.NewGymStore(pool))
	gymInventoryHandler := handlers.NewGymInventoryHandler(db.NewGymInventoryStore(pool))
	sportHandler := handlers.NewSportHandler(db.NewSportStore(pool))
	referenceListHandler := handlers.NewReferenceListHandler(db.NewReferenceListStore(pool))
	scheduledWorkoutHandler := handlers.NewScheduledWorkoutHandler(db.NewScheduledWorkoutStore(pool), ugcContentValidator)
	weekPlanHandler := handlers.NewWeekPlanHandler(db.NewWeekPlanStore(pool))
	weeklyTrainingTargetHandler := handlers.NewWeeklyTrainingTargetHandler(db.NewWeeklyTrainingTargetStore(pool))
	progressionEnrollmentHandler := handlers.NewProgressionEnrollmentHandler(db.NewProgressionEnrollmentStore(pool), db.NewScheduledWorkoutStore(pool), ugcContentValidator)
	catalogFlagStore := db.NewCatalogFlagStore(pool)
	contributorReputationStore := db.NewContributorReputationStore(pool)
	catalogFlagHandler := handlers.NewCatalogFlagHandler(catalogFlagStore, contributorReputationStore)
	movementSourceHandler := handlers.NewMovementSourceHandler(movementSourceStore)
	movementVoteHandler := handlers.NewMovementVoteHandler(movementVoteStore)
	movementRelationHandler := handlers.NewMovementRelationHandler(movementRelationStore)
	movementRevisionStore := db.NewMovementRevisionStore(pool)
	contributorReputationHandler := handlers.NewContributorReputationHandler(contributorReputationStore, movementRevisionStore)
	movementRevisionHandler := handlers.NewMovementRevisionHandler(movementRevisionStore)
	adminHandler := handlers.NewAdminHandler(
		db.NewAdminStore(pool),
		db.NewMovementStore(pool),
		db.NewExerciseStore(pool),
		db.NewWorkoutStore(pool),
		db.NewBandTypeStore(pool),
		db.NewMachineTypeStore(pool),
		catalogFlagStore,
	)
	catalogSuggestionDispatcher := handlers.NewCatalogSuggestionDispatcher(
		movementHandler.AdminPatch, exerciseHandler.AdminPatch, workoutHandler.AdminPatch, exerciseFamilyHandler.AdminPatch,
		movementHandler.AdminCreate, exerciseHandler.AdminCreate,
		adminHandler.ApproveMovement, adminHandler.ApproveExercise,
		func(entity string) http.HandlerFunc {
			if entity == "exercises" {
				return exerciseHandler.AdminSoftDelete
			}
			return workoutHandler.AdminSoftDelete
		},
		bulkCatalogDeleteHandler.ExecuteEntity,
		bulkCatalogDeleteHandler.PreviewEntity,
	)
	catalogSuggestionHandler := handlers.NewCatalogSuggestionHandler(db.NewCatalogSuggestionStore(pool), catalogSuggestionDispatcher)
	catalogReviewHandler := handlers.NewCatalogReviewHandler(db.NewCatalogReviewStore(pool))
	ccrStore := db.NewCoachClientRelationshipStore(pool)
	coachClientHandler := handlers.NewCoachClientRelationshipHandler(ccrStore, db.NewCoachProfileStore(pool), ugcContentValidator)
	coachMessageHandler := handlers.NewCoachMessageHandler(db.NewCoachMessageStore(pool), ugcFilter)
	userBlockHandler := handlers.NewUserBlockHandler(db.NewUserBlockStore(pool))
	userFollowHandler := handlers.NewUserFollowHandler(db.NewUserFollowStore(pool))
	notificationStore := db.NewNotificationStore(pool)
	notificationHandler := handlers.NewNotificationHandler(notificationStore)
	activityPostHandler := handlers.NewActivityPostHandler(db.NewActivityPostStore(pool), ugcFilter)
	inviteHandler := handlers.NewInviteHandler(db.NewInviteStore(pool))
	workoutShareHandler := handlers.NewWorkoutShareHandler(db.NewWorkoutShareStore(pool), db.NewWorkoutStore(pool), ugcFilter)
	togetherStore := db.NewTogetherStore(pool)
	togetherHub := handlers.NewTogetherHub(togetherStore)
	togetherHandler := handlers.NewTogetherHandler(togetherStore, db.NewWorkoutStore(pool), togetherHub)
	workoutLogHandler.WithTogetherHub(togetherHub)
	userReportHandler := handlers.NewUserReportHandler(db.NewUserReportStore(pool), ccrStore)
	fitnessGoalStore := db.NewFitnessGoalStore(pool)
	fitnessGoalHandler := handlers.NewFitnessGoalHandler(fitnessGoalStore)
	entitlementHandler := handlers.NewEntitlementHandler(db.NewEntitlementStore(pool))
	queuedWorkoutStore := db.NewQueuedWorkoutStore(pool)
	queuedWorkoutHandler := handlers.NewQueuedWorkoutHandler(queuedWorkoutStore, db.NewScheduledWorkoutStore(pool))
	recurringWorkoutStore := db.NewRecurringWorkoutStore(pool)
	recurringWorkoutHandler := handlers.NewRecurringWorkoutHandler(recurringWorkoutStore)
	weeklyQueueStore := db.NewWeeklyQueueStore(pool)
	weeklyQueueHandler := handlers.NewWeeklyQueueHandler(weeklyQueueStore, db.NewScheduledWorkoutStore(pool))
	userDocumentStore := db.NewUserDocumentStore(pool)
	userDocumentHandler := handlers.NewUserDocumentHandler(userDocumentStore)
	injuryHandler := handlers.NewInjuryHandler(db.NewInjuryStore(pool), os.Getenv("CLAUDE_BIN"))
	bodyweightHandler := handlers.NewBodyweightHandler(db.NewBodyweightStore(pool))
	exerciseSidesHandler := handlers.NewExerciseSidesHandler(db.NewExerciseSidesStore(pool))
	activityHandler := handlers.NewActivityHandler(db.NewActivityStore(pool))
	integrationHandler := handlers.NewIntegrationHandler(integrationStore, opts.Integrations)
	googleCalendarHandler := handlers.NewGoogleCalendarHandler(opts.Integrations, integrations.NewStates(pool, jwtSecret), googleCalendar)
	if opts.StravaImporter == nil {
		opts.StravaImporter = strava.NewImporter(opts.Strava, integrationStore, db.NewActivityStore(pool))
	}
	stravaHandler := handlers.NewStravaHandler(integrationStore, opts.Integrations, integrations.NewStates(pool, jwtSecret),
		opts.Strava, opts.StravaImporter, opts.SiteURL, opts.StravaWebhookVerifyToken)
	if opts.WahooImporter == nil {
		opts.WahooImporter = wahoo.NewImporter(opts.Wahoo, integrationStore, db.NewActivityStore(pool))
	}
	wahooHandler := handlers.NewWahooHandler(integrationStore, opts.Integrations, integrations.NewStates(pool, jwtSecret),
		opts.Wahoo, opts.WahooImporter, opts.SiteURL, opts.WahooWebhookToken)
	coachNoteHandler := handlers.NewCoachNoteHandler(db.NewCoachNoteStore(pool))
	badgeHandler := handlers.NewBadgeHandler(db.NewBadgeStore(pool))
	boardHandler := handlers.NewBoardHandler(db.NewBoardStore(pool))
	checkpointHandler := handlers.NewCheckpointHandler(db.NewCheckpointStore(pool))
	e1rmHandler := handlers.NewE1RMHandler(db.NewE1RMStore(pool))
	progressHandler := handlers.NewProgressHandler(db.NewE1RMStore(pool), progress.DefaultConfig())
	reportHandler := handlers.NewReportHandler(db.NewReportStore(pool))
	homeHandler := handlers.NewHomeHandler(db.NewHomeStore(pool), queuedWorkoutStore)
	debugImpersonateHandler := handlers.NewDebugImpersonateHandler(pool, jwtSecret, opts.StagingDebugSecret)
	appConfigHandler := handlers.NewAppConfigHandler(opts.AppConfig)

	r := chi.NewRouter()
	r.Use(chiMiddleware.Recoverer)
	r.Use(appmiddleware.BodyLimit(appmiddleware.DefaultMaxBody, handlers.BodyLimits))

	r.Route("/levitate", func(r chi.Router) {
		r.Get("/health", authhandlers.Health)

		r.Route("/v1", func(r chi.Router) {
			// Every payload with a pose serves v2 or the v1
			// projection by the X-Pose-Version header.
			r.Use(appmiddleware.PoseVersion)
			secretLimiter := appmiddleware.NewSecretLimiter(appmiddleware.SecretAttemptsPerMinute, time.Minute)
			if config.IsStaging() {
				r.With(secretLimiter.Limit).Post("/debug/impersonate", debugImpersonateHandler.Impersonate)
				r.With(secretLimiter.Limit).Get("/debug/users", debugImpersonateHandler.ListUsers)
			}

			if config.IsStaging() && opts.QALoginSecret != "" {
				r.With(secretLimiter.Limit).Post("/auth/qa", handlers.NewQALoginHandler(pool, jwtSecret, opts.QALoginSecret).Login)
			}

			r.Get("/app-config", appConfigHandler.Get)
			r.Post("/integrations/google-calendar/notifications", googleCalendarHandler.Notify)
			r.Post("/auth/apple", authHandler.SignInWithApple)
			r.Get("/movements/catalog", movementHandler.ListPublicCatalog)
			r.Get("/movements/{id}/photo", movementHandler.GetPhoto)
			r.Get("/movements/{id}/sources", movementSourceHandler.List)
			r.Get("/movements/{id}/relations", movementRelationHandler.List)
			r.Get("/movements/{id}/revisions/approved", movementRevisionHandler.ListApproved)
			r.Get("/movements/{id}/revisions/{revId}", movementRevisionHandler.GetRevision)
			r.Get("/movements/{slug}", movementHandler.GetBySlug)
			r.Get("/muscles", movementHandler.ListMuscles)
			r.Get("/contributors/{userId}/reputation", contributorReputationHandler.Get)
			r.Get("/contributors/{userId}/revisions", contributorReputationHandler.GetRevisions)
			r.Get("/reference/body-parts", injuryHandler.ListBodyParts)
			r.Get("/reference/injury-types", injuryHandler.ListInjuryTypes)
			// The share-card page's post summary: 404 unless the author
			// turned public cards on.
			r.Get("/posts/{id}/public", activityPostHandler.Public)
			// Strava sends the browser back here without a session; the
			// signed state says whose connection it is.
			r.Get("/integrations/strava/callback", stravaHandler.Callback)
			// Strava's webhook: its subscription check and its events.
			// An event is trusted only for the athlete and activity it
			// names; each fetch uses that athlete's stored token.
			r.Get("/integrations/strava/webhook", stravaHandler.ValidateWebhook)
			r.Post("/integrations/strava/webhook", stravaHandler.Webhook)
			// Wahoo sends the browser back here without a session; the
			// signed state says whose connection it is.
			r.Get("/integrations/wahoo/callback", wahooHandler.Callback)
			// Wahoo's webhook: a workout summary, trusted on its
			// webhook_token (WAHOO_WEBHOOK_TOKEN).
			r.Post("/integrations/wahoo/webhook", wahooHandler.Webhook)

			r.Group(func(r chi.Router) {
				r.Use(authmiddleware.JWTAuthWithConfig(jwtSecret, appmiddleware.Tokens(pool)))
				r.Use(appmiddleware.RejectsSuspendedUsers(pool))
				r.Use(appmiddleware.RequiresTermsAccepted(pool))
				r.Put("/bug-reports/{id}", bugReportHandler.Submit)
				r.Put("/crash-reports/{id}", crashReportHandler.Submit)
			})

			r.Group(func(r chi.Router) {
				r.Use(appmiddleware.Authenticates(pool, jwtSecret))
				r.Use(appmiddleware.RejectsSuspendedUsers(pool))
				r.Use(handlers.UGCBodyMiddleware(ugcFilter))
				r.Use(appmiddleware.LocalDate)
				r.Get("/user-profile", profileHandler.Get)
				r.Put("/user-profile", profileHandler.Upsert)
				r.Post("/user-profile/accept-terms", profileHandler.AcceptTerms)
				r.Put("/user-profile/training-start", profileHandler.SetTrainingStart)
				r.Put("/user-profile/onboarding", profileHandler.SetOnboarding)
				r.Get("/user-profile/getting-started", profileHandler.GetGettingStarted)
				r.Post("/user-profile/getting-started/dismiss", profileHandler.DismissGettingStarted)
				r.Delete("/users/me", accountDeletionHandler.Delete)
				r.With(appmiddleware.RejectsAccessTokens).Post("/auth/logout-all", authHandler.LogoutEverywhere)
				// Only for the 1.2 and 1.3 apps; see EntitlementHandler.
				r.Get("/user-entitlements", entitlementHandler.List)
				// Push: devices and preferences sit outside the social
				// group because coach messages push too.
				r.Put("/devices/{token}", notificationHandler.PutDevice)
				r.Delete("/devices/{token}", notificationHandler.DeleteDevice)
				r.Get("/me/notification-prefs", notificationHandler.GetPrefs)
				r.Patch("/me/notification-prefs", notificationHandler.PatchPrefs)
				// Profiles and follows, the feed, comments, the board,
				// invites and the share inbox are Free. Invite grants
				// stay admin-only.
				r.Patch("/me", profileHandler.Patch)
				r.Put("/me/avatar", profileHandler.PutAvatar)
				r.Delete("/me/avatar", profileHandler.DeleteAvatar)
				r.Get("/users/search", profileHandler.Search)
				r.Get("/users/{id}", profileHandler.GetPublic)
				r.Get("/users/{id}/avatar", profileHandler.GetAvatar)
				r.Post("/users/{id}/follow", userFollowHandler.Follow)
				r.Delete("/users/{id}/follow", userFollowHandler.Unfollow)
				r.Get("/users/{id}/followers", userFollowHandler.Followers)
				r.Get("/users/{id}/following", userFollowHandler.Following)
				r.Get("/follow-requests", userFollowHandler.ListRequests)
				r.Post("/follow-requests/{id}/accept", userFollowHandler.Accept)
				r.Post("/follow-requests/{id}/decline", userFollowHandler.Decline)
				// Activity posts and the feed.
				r.Post("/workout-logs/{id}/post", activityPostHandler.Create)
				r.Get("/posts/{id}", activityPostHandler.Get)
				r.Delete("/posts/{id}", activityPostHandler.Delete)
				r.Get("/feed", activityPostHandler.Feed)
				r.Get("/users/{id}/posts", activityPostHandler.ByUser)
				// Fist bumps and comments.
				r.Post("/posts/{id}/reaction", activityPostHandler.React)
				r.Delete("/posts/{id}/reaction", activityPostHandler.Unreact)
				r.Get("/posts/{id}/comments", activityPostHandler.ListComments)
				r.Post("/posts/{id}/comments", activityPostHandler.AddComment)
				r.Delete("/comments/{id}", activityPostHandler.DeleteComment)
				// The friends-only weekly board.
				r.Get("/board/weekly", boardHandler.Weekly)
				r.Post("/invites", inviteHandler.Create)
				r.Get("/invites", inviteHandler.List)
				r.Delete("/invites/{code}", inviteHandler.Delete)
				// Workout shares.
				r.Post("/workouts/{id}/share", workoutShareHandler.Share)
				r.Get("/shares/inbox", workoutShareHandler.Inbox)
				r.Post("/shares/{id}/accept", workoutShareHandler.Accept)
				r.Post("/shares/{id}/dismiss", workoutShareHandler.Dismiss)
				// Together sessions.
				r.Post("/together", togetherHandler.Create)
				r.Post("/together/join", togetherHandler.JoinByCode)
				r.Get("/together/invites", togetherHandler.Invites)
				r.Get("/together/{id}", togetherHandler.Get)
				r.Post("/together/{id}/join", togetherHandler.Join)
				r.Post("/together/{id}/leave", togetherHandler.Leave)
				r.Post("/together/{id}/finish", togetherHandler.Finish)
				// The shared clock: host controls, set events, the stream.
				r.Get("/together/{id}/events", togetherHandler.Events)
				r.Post("/together/{id}/start", togetherHandler.Start)
				r.Post("/together/{id}/advance", togetherHandler.Advance)
				r.Post("/together/{id}/skip-step", togetherHandler.SkipStep)
				r.Post("/together/{id}/pause", togetherHandler.Pause)
				r.Post("/together/{id}/resume", togetherHandler.Resume)
				r.Post("/together/{id}/rest-adjust", togetherHandler.AdjustRest)
				r.Post("/together/{id}/sets", togetherHandler.RecordSet)
				r.Post("/together/{id}/sets/{set_id}/bump", togetherHandler.Bump)
				r.Get("/together/{id}/summary", togetherHandler.Summary)
				r.Post("/together/{id}/invites", togetherHandler.Invite)
				r.Post("/invites/redeem", inviteHandler.Redeem)
				r.Get("/home", homeHandler.Get)
				if config.IsStaging() && opts.QALoginSecret != "" {
					r.Post("/qa/history", handlers.NewQAHistoryHandler(pool).Seed)
					qaReset := handlers.NewQAResetHandler(pool, accountDeletionHandler, adaptive.DefaultConfig().Deload.MinIntervalDays)
					r.Post("/qa/reset-offers", qaReset.ResetOffers)
					r.Post("/qa/reset", qaReset.ResetSecond)
				}
				r.Get("/user-documents", userDocumentHandler.List)
				r.Post("/user-documents", userDocumentHandler.Create)
				r.Get("/user-documents/{id}/content", userDocumentHandler.GetContent)
				r.Delete("/user-documents/{id}", userDocumentHandler.Delete)
				r.Get("/movements", movementHandler.List)
				r.Get("/workout-exercises/{exerciseId}/photo", workoutHandler.GetExercisePhoto)
				r.Get("/workout-exercises/{exerciseId}/suggest", workoutHandler.SuggestSlotExercise)
				r.Get("/my-movements", movementHandler.MyList)
				r.Post("/my-movements", movementHandler.MyCreate)
				r.Put("/my-movements/{id}", movementHandler.MyUpdate)
				r.Put("/my-movements/{id}/submit", movementHandler.MySubmit)
				r.Delete("/my-movements/{id}", movementHandler.MyDelete)
				r.Get("/exercises", exerciseHandler.List)
				r.Post("/exercises/{id}/clone", exerciseHandler.Clone)
				r.Post("/exercises/{id}/variants", exerciseHandler.CreateVariant)
				r.Get("/exercise-families", exerciseFamilyHandler.List)
				r.Get("/exercise-families/{id}", exerciseFamilyHandler.Get)
				r.Get("/studies", studyHandler.List)
				r.Get("/studies/tags", studyHandler.ListTags)
				r.Get("/studies/{id}", studyHandler.Get)
				r.Get("/my-exercises", exerciseHandler.MyList)
				r.Post("/my-exercises", exerciseHandler.MyCreate)
				r.Put("/my-exercises/{id}", exerciseHandler.MyUpdate)
				r.Put("/my-exercises/{id}/submit", exerciseHandler.MySubmit)
				r.Delete("/my-exercises/{id}", exerciseHandler.MyDelete)
				r.Post("/my-exercises/{id}/clone", exerciseHandler.Clone)
				r.Get("/workouts", workoutHandler.List)
				r.Get("/workouts/{id}", workoutHandler.Get)
				r.Post("/workouts/{id}/clone", workoutHandler.Clone)
				r.Get("/my-workouts", workoutHandler.MyList)
				r.Post("/my-workouts", workoutHandler.MyCreate)
				r.Get("/my-workouts/{id}", workoutHandler.MyGet)
				r.Put("/my-workouts/{id}", workoutHandler.MyUpdate)
				r.Delete("/my-workouts/{id}", workoutHandler.MyDelete)
				r.Post("/my-workouts/{id}/archive", workoutHandler.Archive)
				r.Post("/my-workouts/{id}/unarchive", workoutHandler.Unarchive)
				r.Put("/my-workouts/{id}/adaptive", workoutHandler.SetAdaptive)
				r.Get("/my-workouts/{id}/versions", workoutHandler.Versions)
				r.Get("/my-workouts/{id}/latest", workoutHandler.Latest)
				r.Post("/my-workouts/{id}/versions/{version}/revert", workoutHandler.Revert)
				r.Post("/my-workouts/{id}/clone", workoutHandler.Clone)
				r.Get("/my-workouts/{id}/history", workoutLogHandler.ListForWorkout)
				r.Get("/my-workouts/{id}/latest-sets", workoutLogHandler.LatestSetsPerExercise)
				r.Get("/latest-sets", workoutLogHandler.LatestSetsPerExercise)
				r.Get("/my-workouts/{id}/best-sets", workoutLogHandler.BestSetsPerExercise)
				r.Get("/best-sets", workoutLogHandler.BestSetsPerExercise)
				r.Get("/my-workouts/{id}/records", workoutLogHandler.Records)
				r.Get("/records", workoutLogHandler.Records)
				r.Post("/my-workouts/{id}/exercises", workoutHandler.AddExercise)
				r.Put("/my-workouts/{id}/exercises/reorder", workoutHandler.ReorderExercises)
				r.Put("/my-workouts/{id}/exercises/{exerciseId}", workoutHandler.UpdateExercise)
				r.Patch("/my-workouts/{id}/exercises/{exerciseId}", workoutHandler.PatchExercise)
				r.Put("/my-workouts/{id}/exercises/{exerciseId}/sets", workoutHandler.SetExerciseSets)
				r.Put("/my-workouts/{id}/exercises/{exerciseId}/alternatives", workoutHandler.SetExerciseAlternatives)
				r.Put("/my-workouts/{id}/exercises/{exerciseId}/interval", workoutHandler.SetExerciseInterval)
				r.Put("/my-workouts/{id}/exercises/{exerciseId}/cardio", workoutHandler.SetExerciseCardio)
				r.Delete("/my-workouts/{id}/exercises/{exerciseId}", workoutHandler.DeleteExercise)
				r.Post("/my-workouts/{id}/exercises/{exerciseId}/move", workoutHandler.MoveExercise)
				r.Post("/my-workouts/{id}/supersets", workoutHandler.CreateSuperset)
				r.Post("/my-workouts/{id}/supersets/with-exercises", workoutHandler.CreateSupersetWithExercises)
				r.Put("/my-workouts/{id}/supersets/{supersetId}", workoutHandler.UpdateSuperset)
				r.Delete("/my-workouts/{id}/supersets/{supersetId}", workoutHandler.DeleteSuperset)
				r.Post("/my-workouts/{id}/supersets/{supersetId}/move", workoutHandler.MoveSuperset)
				r.Post("/my-workouts/{id}/sections", workoutHandler.CreateSection)
				r.Put("/my-workouts/{id}/sections/reorder", workoutHandler.ReorderSections)
				r.Put("/my-workouts/{id}/sections/{sectionId}", workoutHandler.UpdateSection)
				r.Delete("/my-workouts/{id}/sections/{sectionId}", workoutHandler.DeleteSection)
				r.Post("/my-workouts/{id}/prepend-warmup-template", workoutHandler.PrependRotatorCuffWarmup)
				r.Get("/my-professional-workouts", workoutHandler.LibraryList)
				r.Post("/my-professional-workouts", workoutHandler.LibraryAdd)
				r.Delete("/my-professional-workouts/{workoutId}", workoutHandler.LibraryRemove)
				r.Get("/progressions", progressionHandler.MarketplaceList)
				r.Get("/progressions/{id}", progressionHandler.GetByID)
				r.Get("/marketplace/coaches", coachMarketplaceHandler.List)
				r.Get("/marketplace/coaches/{id}", coachMarketplaceHandler.Get)
				r.Post("/marketplace/coaches/{id}/connect", coachClientHandler.ClientRequest)
				r.Get("/my-progressions", progressionHandler.MyList)
				r.Post("/my-progressions", progressionHandler.MyCreate)
				r.Get("/my-progressions/{id}", progressionHandler.MyGet)
				r.Put("/my-progressions/{id}", progressionHandler.MyUpdate)
				r.Delete("/my-progressions/{id}", progressionHandler.MyDelete)
				r.Get("/workout-logs", workoutLogHandler.List)
				r.Post("/workout-logs", workoutLogHandler.Create)
				r.Get("/workout-logs/{id}", workoutLogHandler.GetDetail)
				r.Get("/resistance-types", resistanceTypeHandler.List)
				r.Get("/weight-types", weightTypeHandler.List)
				r.Get("/sports", sportHandler.List)
				r.Get("/band-types", bandTypeHandler.List)
				r.Get("/my-band-types", bandTypeHandler.MyList)
				r.Post("/my-band-types", bandTypeHandler.MyCreate)
				r.Put("/my-band-types/{id}", bandTypeHandler.MyUpdate)
				r.Put("/my-band-types/{id}/submit", bandTypeHandler.MySubmit)
				r.Delete("/my-band-types/{id}", bandTypeHandler.MyDelete)
				r.Get("/machine-types", machineTypeHandler.List)
				r.Get("/my-machine-types", machineTypeHandler.MyList)
				r.Post("/my-machine-types", machineTypeHandler.MyCreate)
				r.Put("/my-machine-types/{id}", machineTypeHandler.MyUpdate)
				r.Put("/my-machine-types/{id}/submit", machineTypeHandler.MySubmit)
				r.Delete("/my-machine-types/{id}", machineTypeHandler.MyDelete)
				r.Get("/gyms", gymHandler.List)
				r.Get("/gym-catalog", gymHandler.Catalog)
				r.Get("/my-gyms", gymHandler.List)
				r.Post("/my-gyms", gymHandler.Create)
				r.Put("/my-gyms/{id}", gymHandler.Update)
				r.Put("/my-gyms/{id}/submit", gymHandler.Submit)
				r.Delete("/my-gyms/{id}", gymHandler.Delete)
				r.Get("/gyms/{id}/inventory", gymInventoryHandler.List)
				r.Post("/gyms/{id}/inventory", gymInventoryHandler.Suggest)
				r.Get("/gyms/{id}/stats", gymHandler.Stats)
				r.Get("/scheduled-workouts", scheduledWorkoutHandler.List)
				r.Post("/scheduled-workouts", scheduledWorkoutHandler.Create)
				r.Put("/scheduled-workouts/{id}", scheduledWorkoutHandler.Update)
				r.Delete("/scheduled-workouts/{id}", scheduledWorkoutHandler.Delete)
				r.Get("/week-plan", weekPlanHandler.Get)
				r.Get("/weekly-training-targets", weeklyTrainingTargetHandler.List)
				r.Post("/weekly-training-targets", weeklyTrainingTargetHandler.Create)
				r.Put("/weekly-training-targets/{id}", weeklyTrainingTargetHandler.Update)
				r.Delete("/weekly-training-targets/{id}", weeklyTrainingTargetHandler.Delete)
				r.Get("/progression-enrollments", progressionEnrollmentHandler.List)
				r.Post("/progression-enrollments", progressionEnrollmentHandler.Create)
				r.Put("/progression-enrollments/{id}", progressionEnrollmentHandler.Update)
				r.Delete("/progression-enrollments/{id}", progressionEnrollmentHandler.Delete)
				r.Post("/progression-enrollments/{id}/schedule-week", progressionEnrollmentHandler.ScheduleWeek)
				r.Delete("/movements/{id}/sources/{sourceId}", movementSourceHandler.Delete)
				r.Post("/movements/{id}/votes", movementVoteHandler.Vote)
				r.Delete("/movements/{id}/relations/{relationId}", movementRelationHandler.Delete)
				r.Get("/movements/{id}/revisions", movementRevisionHandler.List)
				r.Post("/movements/{id}/revisions", movementRevisionHandler.Create)
				r.Get("/fitness-goals", fitnessGoalHandler.List)
				r.Post("/fitness-goals", fitnessGoalHandler.Create)
				r.Put("/fitness-goals/{id}", fitnessGoalHandler.Update)
				r.Delete("/fitness-goals/{id}", fitnessGoalHandler.Delete)
				r.Put("/fitness-goals/{id}/complete", fitnessGoalHandler.Complete)
				r.Put("/fitness-goals/{id}/abandon", fitnessGoalHandler.Abandon)
				r.Get("/queued-workouts", queuedWorkoutHandler.List)
				r.Post("/queued-workouts", queuedWorkoutHandler.Create)
				r.Put("/queued-workouts/{id}", queuedWorkoutHandler.Update)
				r.Delete("/queued-workouts/{id}", queuedWorkoutHandler.Delete)
				r.Post("/queued-workouts/{id}/assign", queuedWorkoutHandler.Assign)
				r.Post("/queued-workouts/{id}/skip", queuedWorkoutHandler.Skip)
				r.Get("/recurring-workouts", recurringWorkoutHandler.List)
				r.Post("/recurring-workouts", recurringWorkoutHandler.Create)
				r.Put("/recurring-workouts/{id}", recurringWorkoutHandler.Update)
				r.Delete("/recurring-workouts/{id}", recurringWorkoutHandler.Delete)
				r.Get("/weekly-queue", weeklyQueueHandler.List)
				r.Post("/weekly-queue", weeklyQueueHandler.Add)
				r.Delete("/weekly-queue/{id}", weeklyQueueHandler.Remove)
				r.Post("/weekly-queue/{id}/assign", weeklyQueueHandler.AssignDate)
				r.Get("/injuries", injuryHandler.List)
				r.Post("/injuries", injuryHandler.Create)
				r.Put("/injuries/{id}", injuryHandler.Update)
				r.Delete("/injuries/{id}", injuryHandler.Delete)
				r.Post("/exercise-pain-logs", injuryHandler.LogPain)
				r.Get("/injuries/{id}/pain-history", injuryHandler.PainHistory)
				r.Get("/exercises/{id}/pain-history", injuryHandler.PainHistoryForExercise)
				r.Post("/injuries/{id}/suggestions", injuryHandler.Suggestions)

				// Bodyweight
				r.Get("/bodyweight", bodyweightHandler.List)
				r.Post("/bodyweight", bodyweightHandler.Create)
				r.Put("/bodyweight/{id}", bodyweightHandler.Update)
				r.Delete("/bodyweight/{id}", bodyweightHandler.Delete)

				// The sides a user chose for an exercise mid-session
				r.Get("/exercise-sides", exerciseSidesHandler.List)
				r.Put("/exercise-sides", exerciseSidesHandler.Set)

				// Activities: private to their owner, never in a feed or share
				r.Get("/activities", activityHandler.List)
				r.Post("/activities", activityHandler.Create)
				r.Post("/activities/import/mountain-project", activityHandler.ImportMountainProject)
				r.Post("/activities/import/apple-health", activityHandler.ImportAppleHealth)
				r.Get("/activities/{id}", activityHandler.Get)
				r.Patch("/activities/{id}", activityHandler.Update)
				r.Delete("/activities/{id}", activityHandler.Delete)

				// Connected accounts: never a token in a response
				r.Get("/integrations", integrationHandler.List)
				r.Delete("/integrations/{provider}", integrationHandler.Disconnect)
				r.Get("/integrations/google-calendar/connect", googleCalendarHandler.Connect)
				r.Get("/integrations/google-calendar/callback", googleCalendarHandler.Callback)
				r.Get("/integrations/strava/connect", stravaHandler.Connect)
				r.Get("/integrations/wahoo/connect", wahooHandler.Connect)
				r.Get("/badges", badgeHandler.List)

				// Coach notes
				r.Get("/coach/notes", coachNoteHandler.List)
				r.Post("/coach/notes", coachNoteHandler.Create)
				r.Put("/coach/notes/{id}", coachNoteHandler.Update)
				r.Delete("/coach/notes/{id}", coachNoteHandler.Delete)

				// AMRAP checkpoints
				r.Get("/checkpoints", checkpointHandler.List)
				r.Post("/checkpoints", checkpointHandler.Schedule)
				r.Post("/checkpoints/{id}/result", checkpointHandler.Record)
				r.Delete("/checkpoints/{id}", checkpointHandler.Cancel)

				// Deloads
				r.Get("/deloads", deloadHandler.List)
				r.Post("/deloads/{id}/accept", deloadHandler.Accept)
				r.Post("/deloads/{id}/dismiss", deloadHandler.Dismiss)

				// Pain-triggered substitution suggestions
				r.Get("/pain-suggestions", painSuggestionHandler.List)
				r.Post("/pain-suggestions/{id}/dismiss", painSuggestionHandler.Dismiss)
				r.Post("/pain-suggestions/{id}/accept", painSuggestionHandler.Accept)

				// Suggestion surface and decision telemetry
				r.Get("/my-workouts/{id}/suggestions", suggestionHandler.ForWorkout)
				r.Post("/suggestions/{id}/decision", suggestionHandler.Decide)
				r.Post("/suggestion-decisions", suggestionHandler.RecordDecision)

				// Adherence-driven schedule suggestion
				r.Get("/schedule-suggestion", scheduleSuggestionHandler.Get)

				// Estimated 1RM (RIR-corrected)
				r.Get("/e1rm", e1rmHandler.ByMovement)
				r.Get("/progress", progressHandler.List)

				// History reports
				r.Get("/reports/history", reportHandler.History)
				r.Get("/reports/history.csv", reportHandler.HistoryCSV)
				r.Get("/reports/sets.csv", reportHandler.SetsCSV)

				r.Get("/coach-client-relationships", coachClientHandler.List)
				r.Put("/coach-client-relationships/{id}", coachClientHandler.Update)
				r.Get("/coach-client-relationships/{id}/messages", coachMessageHandler.List)
				r.Post("/coach-client-relationships/{id}/messages", coachMessageHandler.Send)
				r.Put("/coach-client-relationships/{id}/messages/read", coachMessageHandler.MarkRead)
				r.Get("/user-blocks", userBlockHandler.List)
				r.Post("/user-blocks", userBlockHandler.Create)
				r.Delete("/user-blocks/{id}", userBlockHandler.Delete)
				r.Post("/user-reports", userReportHandler.Create)

				r.Post("/movements/{id}/flag", catalogFlagHandler.Flag("movement"))
				r.Post("/band-types/{id}/flag", catalogFlagHandler.Flag("band_type"))
				r.Post("/machine-types/{id}/flag", catalogFlagHandler.Flag("machine_type"))
				r.Post("/exercises/{id}/flag", catalogFlagHandler.Flag("exercise"))
				r.Group(func(r chi.Router) {
					// Personal access tokens are never admin credentials.
					r.Use(appmiddleware.RejectsAccessTokens)
					r.Use(appmiddleware.RequiresRole(pool, "admin"))
					r.Post("/admin/catalog-suggestions", catalogSuggestionHandler.Create)
					r.Get("/admin/science/feed", adminScienceHandler.Feed)
					r.Get("/admin/science/lookup", adminScienceHandler.Lookup)
					r.Post("/admin/studies/draft", adminStudyHandler.CreateDraft)
					r.Get("/admin/studies", adminStudyHandler.List)
					r.Get("/admin/studies/{id}", adminStudyHandler.Get)
					r.Put("/admin/studies/{id}", adminStudyHandler.Update)
					r.Post("/admin/studies/{id}/publish", adminStudyHandler.Publish)
					r.Post("/admin/studies/{id}/archive", adminStudyHandler.Archive)
					r.Post("/admin/studies/{id}/redraft", adminStudyHandler.Redraft)
					r.Post("/admin/studies/draft-queue/claim", adminStudyHandler.ClaimDraft)
					r.Put("/admin/studies/{id}/ai-draft", adminStudyHandler.SubmitDraft)
					r.Post("/admin/studies/{id}/ai-draft/fail", adminStudyHandler.FailDraft)
					r.Post("/admin/studies/{id}/ai-draft/release", adminStudyHandler.ReleaseDraft)
					r.Post("/movements/{id}/sources", movementSourceHandler.Create)
					r.Put("/movements/{id}/sources/{sourceId}/verify", movementSourceHandler.Verify)
					r.Post("/movements/{id}/relations", movementRelationHandler.Create)
					r.Get("/admin/movements", movementHandler.AdminList)
					r.Get("/admin/suggestion-stats", suggestionHandler.Stats)
					r.Get("/admin/coach-profiles", coachMarketplaceHandler.AdminList)
					r.Post("/admin/coach-profiles", coachMarketplaceHandler.AdminCreate)
					r.Put("/admin/coach-profiles/{id}", coachMarketplaceHandler.AdminUpdate)
					r.Get("/admin/movements/{id}", movementHandler.AdminGet)
					r.Get("/admin/movements/{id}/delete-preview", movementHandler.DeletePreview)
					r.Post("/admin/movements", movementHandler.AdminCreate)
					r.Put("/admin/movements/{id}", movementHandler.AdminUpdate)
					r.Patch("/admin/movements/{id}", movementHandler.AdminPatch)
					r.Put("/admin/movements/{id}/soft-delete", movementHandler.AdminSoftDelete)
					r.Put("/admin/movements/{id}/restore", movementHandler.AdminRestore)
					r.Delete("/admin/movements/{id}", movementHandler.AdminDelete)
					r.Get("/admin/exercises", exerciseHandler.AdminList)
					r.Post("/admin/exercises", exerciseHandler.AdminCreate)
					r.Get("/admin/exercises/{id}", exerciseHandler.AdminGet)
					r.Get("/admin/exercises/{id}/delete-preview", exerciseHandler.DeletePreview)
					r.Patch("/admin/exercises/{id}", exerciseHandler.AdminPatch)
					r.Put("/admin/exercises/{id}", exerciseHandler.AdminUpdate)
					r.Put("/admin/exercises/{id}/soft-delete", exerciseHandler.AdminSoftDelete)
					r.Put("/admin/exercises/{id}/restore", exerciseHandler.AdminRestore)
					r.Delete("/admin/exercises/{id}", exerciseHandler.AdminDelete)
					r.Patch("/admin/exercise-families/{id}", exerciseFamilyHandler.AdminPatch)
					r.Get("/admin/poses", poseHandler.AdminList)
					r.Get("/admin/poses/{kind}/{id}", poseHandler.AdminGet)
					r.Put("/admin/movements/{id}/pose", poseHandler.PutMovement)
					r.Put("/admin/exercise-families/{id}/pose", poseHandler.PutFamily)
					r.Delete("/admin/exercise-families/{id}/pose", poseHandler.DeleteFamily)
					r.Get("/admin/progressions", progressionHandler.AdminList)
					r.Get("/admin/progressions/{id}", progressionHandler.AdminGet)
					r.Patch("/admin/progressions/{id}", progressionHandler.AdminPatch)
					r.Delete("/admin/progressions/{id}", progressionHandler.AdminDelete)
					r.Get("/admin/workouts", workoutHandler.AdminList)
					r.Get("/admin/workouts/{id}", workoutHandler.AdminGet)
					r.Get("/admin/workouts/{id}/delete-preview", workoutHandler.DeletePreview)
					r.Put("/admin/workouts/{id}", workoutHandler.AdminUpdate)
					r.Patch("/admin/workouts/{id}", workoutHandler.AdminPatch)
					r.Put("/admin/workouts/{id}/soft-delete", workoutHandler.AdminSoftDelete)
					r.Put("/admin/workouts/{id}/restore", workoutHandler.AdminRestore)
					r.Delete("/admin/workouts/{id}", workoutHandler.AdminDelete)
					r.Delete("/admin/{entity}/archive/{id}/purge", catalogArchiveHandler.Purge)
					for _, entity := range []string{"exercises", "movements", "workouts"} {
						r.Get("/admin/"+entity+"/archive", catalogArchiveHandler.ListEntity(entity))
						r.Post("/admin/"+entity+"/bulk-delete-preview", bulkCatalogDeleteHandler.PreviewEntity(entity))
						r.Delete("/admin/"+entity+"/bulk-delete", bulkCatalogDeleteHandler.ExecuteEntity(entity))
					}
					r.Post("/admin/{entity}/bulk-delete-preview", bulkCatalogDeleteHandler.Preview)
					r.Post("/admin/content-access-restrictions", contentAccessHandler.Restrict)
					r.Get("/admin/band-types", bandTypeHandler.AdminList)
					r.Post("/admin/band-types", bandTypeHandler.AdminCreate)
					r.Put("/admin/band-types/{id}", bandTypeHandler.AdminUpdate)
					r.Put("/admin/band-types/{id}/soft-delete", bandTypeHandler.AdminSoftDelete)
					r.Delete("/admin/band-types/{id}", bandTypeHandler.AdminDelete)
					r.Get("/admin/machine-types", machineTypeHandler.AdminList)
					r.Get("/admin/gyms", gymHandler.AdminList)
					r.Post("/admin/gyms", gymHandler.AdminCreate)
					r.Put("/admin/gyms/{id}", gymHandler.AdminUpdate)
					r.Put("/admin/gyms/{id}/approve", gymHandler.AdminApprove)
					r.Put("/admin/gyms/{id}/reject", gymHandler.AdminReject)
					r.Post("/admin/gyms/{id}/merge", gymHandler.AdminMerge)
					r.Delete("/admin/gyms/{id}", gymHandler.AdminDelete)
					r.Post("/admin/machine-types", machineTypeHandler.AdminCreate)
					r.Put("/admin/machine-types/{id}", machineTypeHandler.AdminUpdate)
					r.Put("/admin/machine-types/{id}/soft-delete", machineTypeHandler.AdminSoftDelete)
					r.Delete("/admin/machine-types/{id}", machineTypeHandler.AdminDelete)
					r.Post("/admin/resistance-types", resistanceTypeHandler.AdminCreate)
					r.Put("/admin/resistance-types/{id}", resistanceTypeHandler.AdminUpdate)
					r.Delete("/admin/resistance-types/{id}", resistanceTypeHandler.AdminDelete)
					r.Get("/admin/weight-types", weightTypeHandler.AdminList)
					r.Post("/admin/weight-types", weightTypeHandler.AdminCreate)
					r.Put("/admin/weight-types/{id}", weightTypeHandler.AdminUpdate)
					r.Delete("/admin/weight-types/{id}", weightTypeHandler.AdminDelete)
					r.Get("/admin/reference-lists/{list}", referenceListHandler.List)
					r.Post("/admin/reference-lists/{list}", referenceListHandler.Create)
					r.Put("/admin/reference-lists/{list}/{id}", referenceListHandler.Update)
					r.Delete("/admin/reference-lists/{list}/{id}", referenceListHandler.Delete)
					r.Get("/admin/revisions", movementRevisionHandler.ListPending)
					r.Get("/admin/revisions/{revId}", movementRevisionHandler.GetDetail)
					r.Put("/movements/{id}/revisions/{revId}/approve", movementRevisionHandler.Approve)
					r.Put("/movements/{id}/revisions/{revId}/reject", movementRevisionHandler.Reject)
					r.Get("/admin/catalog-suggestions", catalogSuggestionHandler.List)
					r.Get("/admin/catalog-suggestions/{id}", catalogSuggestionHandler.Get)
					r.Put("/admin/catalog-suggestions/{id}/approve", catalogSuggestionHandler.Approve)
					r.Put("/admin/catalog-suggestions/{id}/reject", catalogSuggestionHandler.Reject)
					r.Get("/admin/catalog-reviews/queue", catalogReviewHandler.Queue)
					r.Get("/admin/catalog-reviews/recent", catalogReviewHandler.Recent)
					r.Post("/admin/catalog-reviews", catalogReviewHandler.Create)
					r.Get("/admin/catalog-submissions", adminHandler.ListCatalogSubmissions)
					r.Get("/admin/gym-inventory", gymInventoryHandler.AdminList)
					r.Put("/admin/gym-inventory/{id}/approve", gymInventoryHandler.Approve)
					r.Put("/admin/gym-inventory/{id}/reject", gymInventoryHandler.Reject)
					r.Put("/admin/gyms/{id}/inventory", gymInventoryHandler.Replace)
					r.Get("/admin/media", adminHandler.ListMedia)
					r.Get("/admin/media/{entity}/{id}/{kind}/preview", adminHandler.PreviewMedia)
					r.Put("/admin/media/{entity}/{id}/{kind}", adminHandler.ReviewMedia)
					r.Delete("/admin/media/{entity}/{id}/{kind}", adminHandler.DeleteMedia)
					r.Put("/admin/movements/{id}/approve", adminHandler.ApproveMovement)
					r.Put("/admin/movements/{id}/reject", adminHandler.RejectMovement)
					r.Put("/admin/exercises/{id}/approve", adminHandler.ApproveExercise)
					r.Put("/admin/exercises/{id}/reject", adminHandler.RejectExercise)
					r.Put("/admin/workouts/{id}/approve", adminHandler.ApproveWorkout)
					r.Put("/admin/workouts/{id}/reject", adminHandler.RejectWorkout)
					r.Put("/admin/band-types/{id}/approve", adminHandler.ApproveBandType)
					r.Put("/admin/band-types/{id}/reject", adminHandler.RejectBandType)
					r.Put("/admin/machine-types/{id}/approve", adminHandler.ApproveMachineType)
					r.Put("/admin/machine-types/{id}/reject", adminHandler.RejectMachineType)
					r.Get("/admin/catalog-flags", adminHandler.ListCatalogFlags)
					r.Put("/admin/catalog-flags/{id}", adminHandler.ResolveCatalogFlag)
					r.Get("/admin/exercises/{id}/flags", adminHandler.ListExerciseFlags)
					r.Put("/admin/exercises/{id}/flags/resolve", adminHandler.ResolveExerciseFlags)
					r.Get("/admin/user-reports", userReportHandler.AdminList)
					r.Get("/admin/user-blocks", userBlockHandler.AdminList)
					r.Put("/admin/user-reports/{id}", userReportHandler.AdminResolve)
					r.Get("/admin/bug-reports", bugReportHandler.AdminList)
					r.Get("/admin/bug-reports/{id}", bugReportHandler.AdminGet)
					r.Get("/admin/bug-reports/{id}/screenshot", bugReportHandler.AdminScreenshot)
					r.Put("/admin/bug-reports/{id}", bugReportHandler.AdminUpdate)
					r.Get("/admin/crash-reports", crashReportHandler.AdminList)
					r.Get("/admin/crash-reports/{id}", crashReportHandler.AdminGet)
					r.Get("/admin/users", adminUserHandler.List)
					r.Get("/admin/users/{id}", adminUserHandler.Get)
					r.Patch("/admin/users/{id}", adminUserHandler.Patch)
					r.Put("/admin/users/{id}/entitlements", adminUserHandler.PutEntitlements)
					r.Delete("/admin/users/{id}/entitlements/{axis}", adminUserHandler.DeleteEntitlement)
					r.Get("/admin/users/{id}/delete-preview", adminUserHandler.DeletePreview)
					r.Delete("/admin/users/{id}", adminUserHandler.Delete)
				})
			})
		})
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

// SignedToken creates a HS256 JWT for userID, usable as "Bearer <token>" in
// Authorization headers. The token expires in one hour.
func SignedToken(t *testing.T, userID string, jwtSecret []byte) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": userID,
		"iss": appmiddleware.TokenIssuer,
		"aud": appmiddleware.TokenAudience,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := token.SignedString(jwtSecret)
	if err != nil {
		t.Fatalf("testutil.SignedToken: %v", err)
	}
	return signed
}

// offlineScience is the default ScienceSource in tests: it never touches the
// network.
type offlineScience struct{}

func (offlineScience) Feed(context.Context, string, string) (*science.FeedPage, error) {
	return nil, &science.UpstreamError{Service: "PubMed", Err: errors.New("offline in tests")}
}

func (offlineScience) Lookup(context.Context, string) (*science.Paper, error) {
	return nil, &science.UpstreamError{Service: "PubMed", Err: errors.New("offline in tests")}
}

func (offlineScience) PaperForDrafting(context.Context, string) (*science.Paper, error) {
	return nil, &science.UpstreamError{Service: "PubMed", Err: errors.New("offline in tests")}
}
