package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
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
	"github.com/Spinner-Industries/levitate/levitate/api/internal/push"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
)

func main() {
	dbURL := mustEnv("DATABASE_URL")
	jwtSecret := []byte(mustEnv("JWT_SECRET"))
	ugcFilter, err := ugc.LoadFromEnv()
	if err != nil {
		log.Fatalf("load UGC deny list: %v", err)
	}
	port := getEnv("PORT", "8080")
	// a copy of the API (pre-production) runs with every send that
	// leaves the deployment or reaches a user turned off, whatever credentials it
	// holds, and needs none of them to start.
	sendsOff, err := config.OutwardSendsOffFromEnv()
	if err != nil {
		log.Fatalf("outward sends: %v", err)
	}
	if sendsOff {
		log.Printf("outward sends off: no push, no Apple calls (sign-in refused, deletion skips revocation), no model calls, no paper lookups")
	}
	appleSDKStub := os.Getenv("APPLE_SDK_STUB") == "true"
	if appleSDKStub && os.Getenv("APP_ENV") != "development" {
		log.Fatal("APPLE_SDK_STUB may only be enabled when APP_ENV=development")
	}
	appleTeamID := os.Getenv("APPLE_TEAM_ID")
	appleKeyID := os.Getenv("APPLE_KEY_ID")
	applePrivateKey := os.Getenv("APPLE_PRIVATE_KEY")
	appleClientID := os.Getenv("APPLE_CLIENT_ID")
	// The web sign-in popup authenticates as a Services ID, not the iOS bundle
	// ID, and Apple rejects a code exchanged against the wrong client. Apple
	// also requires the web flow's redirect_uri to match the one the JS SDK was
	// initialised with (the site origin, no trailing slash).
	appleWebClientID := os.Getenv("APPLE_WEB_CLIENT_ID")
	appleWebRedirectURI := os.Getenv("APPLE_WEB_REDIRECT_URI")
	appleEncryptionKey := os.Getenv("APPLE_REFRESH_TOKEN_ENCRYPTION_KEY")
	if os.Getenv("APP_ENV") != "development" && !sendsOff {
		for key, value := range map[string]string{
			"APPLE_TEAM_ID": appleTeamID, "APPLE_KEY_ID": appleKeyID,
			"APPLE_PRIVATE_KEY": applePrivateKey, "APPLE_CLIENT_ID": appleClientID,
			"APPLE_REFRESH_TOKEN_ENCRYPTION_KEY": appleEncryptionKey,
		} {
			if value == "" {
				log.Fatalf("missing required env var: %s", key)
			}
		}
	}
	if appleWebClientID != "" && appleWebRedirectURI == "" {
		log.Fatal("APPLE_WEB_REDIRECT_URI is required when APPLE_WEB_CLIENT_ID is set")
	}
	var appleClients *apple.ClientSet
	var tokenCipher *apple.TokenCipher
	if appleEncryptionKey != "" {
		key, decodeErr := base64.StdEncoding.DecodeString(appleEncryptionKey)
		if decodeErr != nil {
			log.Fatal("APPLE_REFRESH_TOKEN_ENCRYPTION_KEY must be base64-encoded")
		}
		var cipherErr error
		tokenCipher, cipherErr = apple.NewTokenCipher(key)
		if cipherErr != nil {
			log.Fatal("invalid APPLE_REFRESH_TOKEN_ENCRYPTION_KEY")
		}
	}
	if appleSDKStub && tokenCipher == nil {
		developmentKey := sha256.Sum256(jwtSecret)
		tokenCipher, _ = apple.NewTokenCipher(developmentKey[:])
	}
	// Connected accounts' tokens are encrypted with INTEGRATION_TOKEN_KEY, as
	// Apple refresh tokens are with theirs. Without it every integration is
	// unavailable.
	var integrationCipher *apple.TokenCipher
	if integrationKey := os.Getenv("INTEGRATION_TOKEN_KEY"); integrationKey != "" {
		key, decodeErr := base64.StdEncoding.DecodeString(integrationKey)
		if decodeErr != nil {
			log.Fatal("INTEGRATION_TOKEN_KEY must be base64-encoded")
		}
		var cipherErr error
		integrationCipher, cipherErr = apple.NewTokenCipher(key)
		if cipherErr != nil {
			log.Fatal("invalid INTEGRATION_TOKEN_KEY")
		}
	}
	if os.Getenv("GOOGLE_CALENDAR_CLIENT_ID") != "" && os.Getenv("GOOGLE_CALENDAR_REDIRECT_URI") == "" {
		log.Print("google calendar: WARNING GOOGLE_CALENDAR_REDIRECT_URI is not set — Google will refuse every connect")
	}
	appleAllowedAudiences := commaSeparatedEnv("APPLE_ALLOWED_AUDIENCES")
	// With no allowed audiences every Apple identity token is refused, so a
	// deployment that forgets the list would have no Apple sign-in at all.
	// Say so at startup instead.
	if len(appleAllowedAudiences) == 0 && os.Getenv("APP_ENV") != "development" && !sendsOff {
		log.Fatal("missing required env var: APPLE_ALLOWED_AUDIENCES")
	}
	if appleWebClientID != "" && len(appleAllowedAudiences) > 0 && !slices.Contains(appleAllowedAudiences, appleWebClientID) {
		// Not fatal — the API stays up and iOS keeps working — but web sign-in
		// will fail verification before it ever reaches client selection, which
		// is precisely the class of silent misconfiguration this wiring exists
		// to prevent. Say so loudly at startup.
		log.Printf("apple sign-in: WARNING APPLE_WEB_CLIENT_ID=%s is missing from APPLE_ALLOWED_AUDIENCES — web sign-in will be rejected",
			appleWebClientID)
	}
	if !sendsOff && appleTeamID != "" && appleKeyID != "" && applePrivateKey != "" && appleClientID != "" {
		privateKey := []byte(strings.ReplaceAll(applePrivateKey, `\n`, "\n"))
		// One client per accepted audience. The allowlist is deployment config,
		// not caller input, so every audience that can pass verification has a
		// client to exchange against — including the staging bundle ID. Only
		// the web Services ID carries a redirect URI; Apple requires it for the
		// JS flow and rejects it for native ones.
		clientIDs := []string{appleClientID}
		for _, audience := range appleAllowedAudiences {
			if !slices.Contains(clientIDs, audience) {
				clientIDs = append(clientIDs, audience)
			}
		}
		if appleWebClientID != "" && !slices.Contains(clientIDs, appleWebClientID) {
			clientIDs = append(clientIDs, appleWebClientID)
		}
		clientConfigs := make([]apple.ClientConfig, 0, len(clientIDs))
		for _, clientID := range clientIDs {
			config := apple.ClientConfig{
				TeamID: appleTeamID, KeyID: appleKeyID, ClientID: clientID,
				PrivateKey: privateKey,
			}
			if clientID == appleWebClientID {
				config.RedirectURI = appleWebRedirectURI
			}
			clientConfigs = append(clientConfigs, config)
		}
		var clientErr error
		appleClients, clientErr = apple.NewClientSet(clientConfigs...)
		if clientErr != nil {
			log.Fatal("invalid Apple client configuration")
		}
	}
	var authAppleClients authhandlers.AppleCodeExchanger
	var appleRevoker interface {
		Revoke(ctx context.Context, clientID, refreshToken string) error
	}
	if appleClients != nil {
		authAppleClients = appleClients
		appleRevoker = appleClients
		log.Printf("apple sign-in: configured clients=%s web_redirect_uri_set=%t",
			strings.Join(appleClients.ClientIDs(), ","), appleWebRedirectURI != "")
	}

	poolConfig, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		log.Fatalf("parse db url: %v", err)
	}
	poolConfig.ConnConfig.Tracer = telemetry.DBTracer{}
	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	// Attribute pre-multi-client Apple credentials to the native iOS client,
	// which is the only client that could have created them. Without this
	// they carry no client ID and account deletion cannot revoke them.
	if err := authkitdb.BackfillAppleCredentialClientIDs(context.Background(), pool, appleClientID); err != nil {
		log.Fatalf("backfill Apple credential client IDs: %v", err)
	}

	// Staging-only seed: create the 5 persona users with real entitlements.
	// Not a migration — migrations run in every environment.
	if config.IsStaging() {
		if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
			log.Fatalf("staging seed: %v", err)
		}
	}
	srv := newServer(pool, serverConfig{
		jwtSecret:             jwtSecret,
		ugcFilter:             ugcFilter,
		sendsOff:              sendsOff,
		appleSDKStub:          appleSDKStub,
		appleAllowedAudiences: appleAllowedAudiences,
		appleClients:          authAppleClients,
		appleRevoker:          appleRevoker,
		tokenCipher:           tokenCipher,
		integrationCipher:     integrationCipher,
	})

	// Weekly recurrence job: at the start of each new Sunday-anchored week,
	// regenerate repeat_weekly items from the previous week into the new week's queue.
	go weeklyRecurrenceJob(context.Background(), srv.queuedWorkouts)

	// Archival job: delete declined/removed coach-client relationship rows older than 90 days.
	go ccrArchivalJob(context.Background(), srv.coachClients)

	// Retention job: drop bug-report screenshots older than 90 days.
	go bugReportScreenshotPurgeJob(context.Background(), srv.bugReports)

	// Retention job: delete crash reports older than 30 days.
	go crashReportPruneJob(context.Background(), srv.crashReports)

	// Google Calendar: write queued users' scheduled workouts to their
	// Levitate calendars.
	if srv.calendarSync != nil {
		go srv.calendarSync.Run(context.Background(), 10*time.Second)
	}

	// Push: drain the notification outbox to APNs when a key is
	// configured and sends are on. Otherwise the API runs with push disabled,
	// and only pruning keeps the outbox from growing.
	apnsSender, pushStatus := pushSender(sendsOff)
	if pushStatus != "" {
		log.Print(pushStatus)
	}
	if apnsSender == nil {
		go notificationOutboxPruneJob(context.Background(), srv.notifications)
	} else {
		go push.NewWorker(srv.notifications, apnsSender, 5*time.Second).Run(context.Background())
	}

	// The alert on a report open more than 24 hours reads this.
	telemetry.RegisterGauge("levitate.user_reports.oldest_open_age_seconds",
		"Seconds the oldest open user report has waited; 0 when none is open",
		func(ctx context.Context) (float64, error) {
			age, err := srv.userReports.OldestOpenAge(ctx)
			return age.Seconds(), err
		})
	shutdownTelemetry := telemetry.Init(context.Background(), "levitate-api")
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(ctx); err != nil {
			log.Printf("telemetry shutdown: %v", err)
		}
	}()

	addr := fmt.Sprintf(":%s", port)
	log.Printf("Listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, srv.router))
}

// serverConfig is what newServer takes from main's environment checks.
type serverConfig struct {
	jwtSecret             []byte
	ugcFilter             *ugc.Filter
	sendsOff              bool
	appleSDKStub          bool
	appleAllowedAudiences []string
	appleClients          authhandlers.AppleCodeExchanger
	appleRevoker          interface {
		Revoke(ctx context.Context, clientID, refreshToken string) error
	}
	tokenCipher *apple.TokenCipher
	// integrationCipher encrypts connected accounts' tokens; nil leaves every
	// integration unavailable.
	integrationCipher *apple.TokenCipher
}

// server is the API's router and the stores main's background jobs use.
type server struct {
	router         http.Handler
	queuedWorkouts *db.QueuedWorkoutStore
	coachClients   *db.CoachClientRelationshipStore
	bugReports     *db.BugReportStore
	crashReports   *db.CrashReportStore
	notifications  *db.NotificationStore
	userReports    *db.UserReportStore
	// calendarSync writes scheduled workouts to Google Calendar; nil when
	// Google Calendar is not available.
	calendarSync *googlecalendar.Syncer
}

// newServer builds every handler and registers every route. It starts no
// background job and makes no database call, so a test can build the same
// router main serves (openapi_test.go walks it).
func newServer(pool *pgxpool.Pool, cfg serverConfig) *server {
	jwtSecret, ugcFilter, sendsOff := cfg.jwtSecret, cfg.ugcFilter, cfg.sendsOff
	appleSDKStub, appleAllowedAudiences := cfg.appleSDKStub, cfg.appleAllowedAudiences
	authAppleClients, appleRevoker, tokenCipher := cfg.appleClients, cfg.appleRevoker, cfg.tokenCipher

	authHandler := authhandlers.NewAuthHandlerWithConfig(pool, jwtSecret, authhandlers.AuthHandlerConfig{
		AllowedAudiences: appleAllowedAudiences,
		AppleSDKStub:     appleSDKStub,
		AppleClients:     authAppleClients,
		TokenCipher:      tokenCipher,
		Tokens:           appmiddleware.Tokens(pool),
		SendsOff:         sendsOff,
	})
	profileHandler := handlers.NewUserProfileHandler(db.NewUserProfileStore(pool), pool)
	ugcContentValidator := db.NewUGCContentValidator(pool, ugcFilter)
	stravaClient := strava.FromEnv(os.Getenv)
	wahooClient := wahoo.FromEnv(os.Getenv)
	integrationRegistry := integrations.FromEnv(os.Getenv, cfg.integrationCipher != nil, sendsOff).
		WithRevoke(strava.Provider, stravaClient.Revoke).
		WithRevoke(wahoo.Provider, wahooClient.Revoke)
	profileHandler.WithIntegrations(integrationRegistry)
	integrationStore := db.NewIntegrationConnectionStore(pool, cfg.integrationCipher)
	googleCalendarQueue := db.NewGoogleCalendarSyncStore(pool)
	googleCalendar := googlecalendar.Register(integrationRegistry, integrationStore, googleCalendarQueue, googlecalendar.Config{
		RedirectURI: os.Getenv("GOOGLE_CALENDAR_REDIRECT_URI"), BaseURL: os.Getenv("GOOGLE_API_BASE_URL"),
	})
	accountDeletionHandler := handlers.NewAccountDeletionHandler(pool, appleRevoker, tokenCipher).WithSendsOff(sendsOff).
		WithIntegrations(integrationRegistry, integrationStore)
	adminUserHandler := handlers.NewAdminUserHandler(db.NewAdminUserStore(pool), accountDeletionHandler)
	movementSourceStore := db.NewMovementSourceStore(pool)
	movementRelationStore := db.NewMovementRelationStore(pool)
	movementVoteStore := db.NewMovementVoteStore(pool)
	trainerBotUserID := os.Getenv("TRAINER_BOT_USER_ID")
	movementHandler := handlers.NewMovementHandler(db.NewMovementStore(pool), movementSourceStore, movementRelationStore, movementVoteStore, trainerBotUserID)
	exerciseHandler := handlers.NewExerciseHandler(db.NewExerciseStore(pool), trainerBotUserID)
	exerciseFamilyHandler := handlers.NewExerciseFamilyHandler(db.NewExerciseFamilyStore(pool))
	poseHandler := handlers.NewPoseHandler(db.NewPoseStore(pool))
	studyHandler := handlers.NewStudyHandler(db.NewStudyStore(pool))
	workoutHandler := handlers.NewWorkoutHandler(db.NewWorkoutStore(pool), trainerBotUserID)
	catalogArchiveHandler := handlers.NewCatalogArchiveHandler(db.NewCatalogArchiveStore(pool))
	bulkCatalogDeleteHandler := handlers.NewBulkCatalogDeleteHandler(db.NewExerciseStore(pool), db.NewMovementStore(pool), db.NewWorkoutStore(pool))
	contentAccessHandler := handlers.NewContentAccessHandler(db.NewContentAccessStore(pool))
	progressionHandler := handlers.NewProgressionHandler(db.NewProgressionStore(pool))
	coachMarketplaceHandler := handlers.NewCoachMarketplaceHandler(db.NewCoachProfileStore(pool))
	adaptiveConfig, err := adaptive.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("adaptive config: %v", err)
	}
	adaptiveEngine := adaptive.NewEngine(pool, adaptiveConfig)
	workoutLogHandler := handlers.NewWorkoutLogHandler(db.NewWorkoutLogStore(pool), db.NewPersonalRecordStore(pool)).
		WithAdaptiveEngine(adaptiveEngine).
		WithBadges(db.NewBadgeStore(pool))
	deloadHandler := handlers.NewDeloadHandler(adaptiveEngine)
	painSuggestionHandler := handlers.NewPainSuggestionHandler(db.NewPainSuggestionStore(pool), db.NewSuggestionStore(pool))
	suggestionHandler := handlers.NewSuggestionHandler(adaptiveEngine, db.NewSuggestionStore(pool))
	scheduleSuggestionHandler := handlers.NewScheduleSuggestionHandler(db.NewQueuedWorkoutStore(pool), adaptiveConfig)
	resistanceTypeHandler := handlers.NewResistanceTypeHandler(db.NewResistanceTypeStore(pool))
	weightTypeHandler := handlers.NewWeightTypeHandler(db.NewWeightTypeStore(pool))
	bandTypeHandler := handlers.NewBandTypeHandler(db.NewBandTypeStore(pool))
	machineTypeHandler := handlers.NewMachineTypeHandler(db.NewMachineTypeStore(pool))
	gymHandler := handlers.NewGymHandler(db.NewGymStore(pool))
	gymInventoryHandler := handlers.NewGymInventoryHandler(db.NewGymInventoryStore(pool))
	sportHandler := handlers.NewSportHandler(db.NewSportStore(pool))
	referenceListHandler := handlers.NewReferenceListHandler(db.NewReferenceListStore(pool))
	equipmentHandler := handlers.NewEquipmentHandler(db.NewEquipmentStore(pool))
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
	// Staging only: the training partner the QA user invites.
	togetherBotUser, err := config.TogetherQABotUserFromEnv()
	if err != nil {
		log.Fatalf("together QA bot: %v", err)
	}
	handlers.StartTogetherBot(context.Background(), togetherStore, db.NewWorkoutLogStore(pool), togetherHub, togetherBotUser)
	userReportStore := db.NewUserReportStore(pool)
	userReportHandler := handlers.NewUserReportHandler(userReportStore, ccrStore)
	fitnessGoalStore := db.NewFitnessGoalStore(pool)
	fitnessGoalHandler := handlers.NewFitnessGoalHandler(fitnessGoalStore)
	entitlementHandler := handlers.NewEntitlementHandler(db.NewEntitlementStore(pool))
	queuedWorkoutStore := db.NewQueuedWorkoutStore(pool)
	queuedWorkoutHandler := handlers.NewQueuedWorkoutHandler(queuedWorkoutStore, db.NewScheduledWorkoutStore(pool))
	userDocumentStore := db.NewUserDocumentStore(pool)
	userDocumentHandler := handlers.NewUserDocumentHandler(userDocumentStore)
	recurringWorkoutStore := db.NewRecurringWorkoutStore(pool)
	recurringWorkoutHandler := handlers.NewRecurringWorkoutHandler(recurringWorkoutStore)
	weeklyQueueStore := db.NewWeeklyQueueStore(pool)
	weeklyQueueHandler := handlers.NewWeeklyQueueHandler(weeklyQueueStore, db.NewScheduledWorkoutStore(pool))
	injuryHandler := handlers.NewInjuryHandler(db.NewInjuryStore(pool), modelBinary(sendsOff))
	bodyweightHandler := handlers.NewBodyweightHandler(db.NewBodyweightStore(pool))
	exerciseSidesHandler := handlers.NewExerciseSidesHandler(db.NewExerciseSidesStore(pool))
	activityHandler := handlers.NewActivityHandler(db.NewActivityStore(pool))
	integrationHandler := handlers.NewIntegrationHandler(integrationStore, integrationRegistry)
	googleCalendarHandler := handlers.NewGoogleCalendarHandler(integrationRegistry, integrations.NewStates(pool, jwtSecret), googleCalendar)
	var calendarSync *googlecalendar.Syncer
	if p, _ := integrationRegistry.Get(googlecalendar.Provider); p.Available {
		calendarSync = googlecalendar.NewSyncer(googleCalendar, googleCalendarQueue, db.NewWorkoutStore(pool), db.NewScheduledWorkoutStore(pool), os.Getenv("PUBLIC_SITE_URL"))
		calendarSync.NotificationURL = os.Getenv("GOOGLE_CALENDAR_NOTIFICATION_URL")
	}
	stravaHandler := handlers.NewStravaHandler(integrationStore, integrationRegistry, integrations.NewStates(pool, jwtSecret),
		stravaClient, strava.NewImporter(stravaClient, integrationStore, db.NewActivityStore(pool)),
		os.Getenv("PUBLIC_SITE_URL"), os.Getenv("STRAVA_WEBHOOK_VERIFY_TOKEN"))
	wahooHandler := handlers.NewWahooHandler(integrationStore, integrationRegistry, integrations.NewStates(pool, jwtSecret),
		wahooClient, wahoo.NewImporter(wahooClient, integrationStore, db.NewActivityStore(pool)),
		os.Getenv("PUBLIC_SITE_URL"), os.Getenv("WAHOO_WEBHOOK_TOKEN"))
	coachNoteHandler := handlers.NewCoachNoteHandler(db.NewCoachNoteStore(pool))
	badgeHandler := handlers.NewBadgeHandler(db.NewBadgeStore(pool))
	boardHandler := handlers.NewBoardHandler(db.NewBoardStore(pool))
	checkpointHandler := handlers.NewCheckpointHandler(db.NewCheckpointStore(pool))
	progressConfig, err := progress.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("progress config: %v", err)
	}
	e1rmHandler := handlers.NewE1RMHandler(db.NewE1RMStore(pool))
	progressHandler := handlers.NewProgressHandler(db.NewE1RMStore(pool), progressConfig)
	reportHandler := handlers.NewReportHandler(db.NewReportStore(pool))
	homeHandler := handlers.NewHomeHandler(db.NewHomeStore(pool), queuedWorkoutStore)
	qaLogin, err := config.QALoginFromEnv()
	if err != nil {
		log.Fatalf("qa login: %v", err)
	}
	qaLoginHandler := handlers.NewQALoginHandler(pool, jwtSecret, qaLogin.Secret)
	qaHistoryHandler := handlers.NewQAHistoryHandler(pool)
	qaResetHandler := handlers.NewQAResetHandler(pool, accountDeletionHandler, adaptiveConfig.Deload.MinIntervalDays)
	scienceConfig, err := science.ConfigFromEnv()
	if err != nil {
		log.Fatalf("science config: %v", err)
	}
	scienceConfig.SendsOff = sendsOff
	scienceService := science.NewService(scienceConfig)
	adminScienceHandler := handlers.NewAdminScienceHandler(scienceService, db.NewStudyStore(pool))
	adminStudyHandler := handlers.NewAdminStudyHandler(db.NewStudyStore(pool), scienceService)
	bugReportStore := db.NewBugReportStore(pool)
	bugReportHandler := handlers.NewBugReportHandler(bugReportStore)
	crashReportStore := db.NewCrashReportStore(pool)
	crashReportHandler := handlers.NewCrashReportHandler(crashReportStore)
	stagingDebugSecret, err := config.StagingDebugSecretFromEnv()
	if err != nil {
		log.Fatalf("staging debug: %v", err)
	}
	debugImpersonateHandler := handlers.NewDebugImpersonateHandler(pool, jwtSecret, stagingDebugSecret)
	secretLimiter := appmiddleware.NewSecretLimiter(appmiddleware.SecretAttemptsPerMinute, time.Minute)
	appConfigHandler := handlers.NewAppConfigHandler(handlers.AppConfig{
		MinSupportedVersion: mustEnv("APP_CONFIG_MIN_SUPPORTED_VERSION"),
		LatestVersion:       mustEnv("APP_CONFIG_LATEST_VERSION"),
		AppStoreURL:         mustEnv("APP_CONFIG_APP_STORE_URL"),
	})

	r := chi.NewRouter()
	// First, so every log line below it — Recoverer's panic log included — and
	// every response, a panic's 500 too, carries the request's X-Request-Id.
	r.Use(telemetry.RequestID)
	r.Use(chiMiddleware.Recoverer)
	// After Recoverer so a panicking handler is still counted — as the 500 the
	// client actually received, which is exactly the case the 5xx panel exists
	// for. Registered before the routes so it wraps every one of them.
	r.Use(telemetry.Middleware)
	// Every body is capped, public routes and auth-kit's included; only the
	// photo and document uploads get more.
	r.Use(appmiddleware.BodyLimit(appmiddleware.DefaultMaxBody, handlers.BodyLimits))

	r.Route("/levitate", func(r chi.Router) {
		r.Get("/health", authhandlers.Health)

		r.Route("/v1", func(r chi.Router) {
			// every payload with a pose serves v2 or the v1
			// projection by the X-Pose-Version header.
			r.Use(appmiddleware.PoseVersion)
			// Staging-only routes that mint a session from a shared secret,
			// so wrong guesses are rate limited per address.
			if config.IsStaging() {
				r.With(secretLimiter.Limit).Post("/debug/impersonate", debugImpersonateHandler.Impersonate)
				r.With(secretLimiter.Limit).Get("/debug/users", debugImpersonateHandler.ListUsers)
			}

			// Staging-only: the QA user's login. Absent (404) unless
			// QA_LOGIN_ENABLED=true with a secret on a staging API.
			if qaLogin.Enabled {
				r.With(secretLimiter.Limit).Post("/auth/qa", qaLoginHandler.Login)
			}

			// Public
			r.Get("/app-config", appConfigHandler.Get)
			// Google's change notifications: trusted only by the channel id
			// and token, which must match a channel this API opened.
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

			// Bug and crash reports are private, so they skip the UGC filter,
			// which would also read the body before the handler's size cap
			// applies.
			r.Group(func(r chi.Router) {
				r.Use(authmiddleware.JWTAuthWithConfig(jwtSecret, appmiddleware.Tokens(pool)))
				r.Use(appmiddleware.RejectsSuspendedUsers(pool))
				r.Use(appmiddleware.RequiresTermsAccepted(pool))
				r.Put("/bug-reports/{id}", bugReportHandler.Submit)
				r.Put("/crash-reports/{id}", crashReportHandler.Submit)
			})

			// Authenticated
			r.Group(func(r chi.Router) {
				r.Use(appmiddleware.Authenticates(pool, jwtSecret))
				r.Use(appmiddleware.RejectsSuspendedUsers(pool))
				r.Use(appmiddleware.RequiresTermsAccepted(pool))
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
				// Signs the caller out of every session; an access
				// token is not a session and cannot call it.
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
				// Staging-only, beside /auth/qa: the QA user's backdated
				// history seeding, answered only for the QA user.
				if qaLogin.Enabled {
					r.Post("/qa/history", qaHistoryHandler.Seed)
					r.Post("/qa/reset-offers", qaResetHandler.ResetOffers)
					r.Post("/qa/reset", qaResetHandler.ResetSecond)
				}
				r.Get("/user-documents", userDocumentHandler.List)
				r.Post("/user-documents", userDocumentHandler.Create)
				r.Get("/user-documents/{id}/content", userDocumentHandler.GetContent)
				r.Delete("/user-documents/{id}", userDocumentHandler.Delete)
				r.Get("/movements", movementHandler.List)
				r.Get("/workout-exercises/{exerciseId}/photo", workoutHandler.GetExercisePhoto)
				r.Get("/workout-exercises/{exerciseId}/suggest", workoutHandler.SuggestSlotExercise)

				// User custom movements
				r.Get("/my-movements", movementHandler.MyList)
				r.Post("/my-movements", movementHandler.MyCreate)
				r.Put("/my-movements/{id}", movementHandler.MyUpdate)
				r.Put("/my-movements/{id}/submit", movementHandler.MySubmit)
				r.Delete("/my-movements/{id}", movementHandler.MyDelete)

				// Exercise catalog
				r.Get("/exercises", exerciseHandler.List)
				r.Post("/exercises/{id}/clone", exerciseHandler.Clone)
				r.Post("/exercises/{id}/variants", exerciseHandler.CreateVariant)
				r.Get("/exercise-families", exerciseFamilyHandler.List)
				r.Get("/exercise-families/{id}", exerciseFamilyHandler.Get)

				// Science library
				r.Get("/studies", studyHandler.List)
				r.Get("/studies/tags", studyHandler.ListTags)
				r.Get("/studies/{id}", studyHandler.Get)

				// User custom exercises
				r.Get("/my-exercises", exerciseHandler.MyList)
				r.Post("/my-exercises", exerciseHandler.MyCreate)
				r.Put("/my-exercises/{id}", exerciseHandler.MyUpdate)
				r.Put("/my-exercises/{id}/submit", exerciseHandler.MySubmit)
				r.Delete("/my-exercises/{id}", exerciseHandler.MyDelete)
				r.Post("/my-exercises/{id}/clone", exerciseHandler.Clone)

				// Marketplace workouts (professional, read-only)
				r.Get("/workouts", workoutHandler.List)
				r.Get("/workouts/{id}", workoutHandler.Get)
				r.Post("/workouts/{id}/clone", workoutHandler.Clone)

				// User workouts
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
				r.Get("/my-workouts/{id}/best-sets", workoutLogHandler.BestSetsPerExercise)
				r.Get("/my-workouts/{id}/records", workoutLogHandler.Records)
				// Same handler without a workout in the path: a free-form
				// session has no workout to name, and history is per-user
				// anyway.
				r.Get("/latest-sets", workoutLogHandler.LatestSetsPerExercise)
				r.Get("/best-sets", workoutLogHandler.BestSetsPerExercise)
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

				// Professional workout library (trainer-assigned / marketplace-added)
				r.Get("/my-professional-workouts", workoutHandler.LibraryList)
				r.Post("/my-professional-workouts", workoutHandler.LibraryAdd)
				r.Delete("/my-professional-workouts/{workoutId}", workoutHandler.LibraryRemove)

				// Progressions
				r.Get("/progressions", progressionHandler.MarketplaceList)
				r.Get("/progressions/{id}", progressionHandler.GetByID)
				r.Get("/marketplace/coaches", coachMarketplaceHandler.List)
				r.Get("/marketplace/coaches/{id}", coachMarketplaceHandler.Get)
				r.Post("/marketplace/coaches/{id}/connect", coachClientHandler.ClientRequest)

				// User progressions
				r.Get("/my-progressions", progressionHandler.MyList)
				r.Post("/my-progressions", progressionHandler.MyCreate)
				r.Get("/my-progressions/{id}", progressionHandler.MyGet)
				r.Put("/my-progressions/{id}", progressionHandler.MyUpdate)
				r.Delete("/my-progressions/{id}", progressionHandler.MyDelete)

				// Workout logs
				r.Get("/workout-logs", workoutLogHandler.List)
				r.Post("/workout-logs", workoutLogHandler.Create)
				r.Get("/workout-logs/{id}", workoutLogHandler.GetDetail)

				// Reference types (read-only for users)
				r.Get("/resistance-types", resistanceTypeHandler.List)
				r.Get("/weight-types", weightTypeHandler.List)
				r.Get("/sports", sportHandler.List)
				r.Get("/equipment", equipmentHandler.List)

				// Band types
				r.Get("/band-types", bandTypeHandler.List)
				r.Get("/my-band-types", bandTypeHandler.MyList)
				r.Post("/my-band-types", bandTypeHandler.MyCreate)
				r.Put("/my-band-types/{id}", bandTypeHandler.MyUpdate)
				r.Put("/my-band-types/{id}/submit", bandTypeHandler.MySubmit)
				r.Delete("/my-band-types/{id}", bandTypeHandler.MyDelete)

				// Machine types
				r.Get("/machine-types", machineTypeHandler.List)
				r.Get("/my-machine-types", machineTypeHandler.MyList)
				r.Post("/my-machine-types", machineTypeHandler.MyCreate)
				r.Put("/my-machine-types/{id}", machineTypeHandler.MyUpdate)
				r.Put("/my-machine-types/{id}/submit", machineTypeHandler.MySubmit)
				r.Delete("/my-machine-types/{id}", machineTypeHandler.MyDelete)

				// Gyms (user-scoped)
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

				// Scheduled workouts
				r.Get("/scheduled-workouts", scheduledWorkoutHandler.List)
				r.Post("/scheduled-workouts", scheduledWorkoutHandler.Create)
				r.Put("/scheduled-workouts/{id}", scheduledWorkoutHandler.Update)
				r.Delete("/scheduled-workouts/{id}", scheduledWorkoutHandler.Delete)

				// Week planner
				r.Get("/week-plan", weekPlanHandler.Get)
				r.Get("/weekly-training-targets", weeklyTrainingTargetHandler.List)
				r.Post("/weekly-training-targets", weeklyTrainingTargetHandler.Create)
				r.Put("/weekly-training-targets/{id}", weeklyTrainingTargetHandler.Update)
				r.Delete("/weekly-training-targets/{id}", weeklyTrainingTargetHandler.Delete)

				// Progression enrollments
				r.Get("/progression-enrollments", progressionEnrollmentHandler.List)
				r.Post("/progression-enrollments", progressionEnrollmentHandler.Create)
				r.Put("/progression-enrollments/{id}", progressionEnrollmentHandler.Update)
				r.Delete("/progression-enrollments/{id}", progressionEnrollmentHandler.Delete)
				r.Post("/progression-enrollments/{id}/schedule-week", progressionEnrollmentHandler.ScheduleWeek)

				// Movement sources
				r.Delete("/movements/{id}/sources/{sourceId}", movementSourceHandler.Delete)

				// Movement votes
				r.Post("/movements/{id}/votes", movementVoteHandler.Vote)

				// Movement relations
				r.Delete("/movements/{id}/relations/{relationId}", movementRelationHandler.Delete)

				// Movement revisions (any authenticated user)
				r.Get("/movements/{id}/revisions", movementRevisionHandler.List)
				r.Post("/movements/{id}/revisions", movementRevisionHandler.Create)

				// Fitness goals
				r.Get("/fitness-goals", fitnessGoalHandler.List)
				r.Post("/fitness-goals", fitnessGoalHandler.Create)
				r.Put("/fitness-goals/{id}", fitnessGoalHandler.Update)
				r.Delete("/fitness-goals/{id}", fitnessGoalHandler.Delete)
				r.Put("/fitness-goals/{id}/complete", fitnessGoalHandler.Complete)
				r.Put("/fitness-goals/{id}/abandon", fitnessGoalHandler.Abandon)

				// This Week queue (replaces retired /weekly-goals)
				r.Get("/queued-workouts", queuedWorkoutHandler.List)
				r.Post("/queued-workouts", queuedWorkoutHandler.Create)
				r.Put("/queued-workouts/{id}", queuedWorkoutHandler.Update)
				r.Delete("/queued-workouts/{id}", queuedWorkoutHandler.Delete)
				r.Post("/queued-workouts/{id}/assign", queuedWorkoutHandler.Assign)
				r.Post("/queued-workouts/{id}/skip", queuedWorkoutHandler.Skip)

				// Recurring workouts (weekly recurrence schedule)
				r.Get("/recurring-workouts", recurringWorkoutHandler.List)
				r.Post("/recurring-workouts", recurringWorkoutHandler.Create)
				r.Put("/recurring-workouts/{id}", recurringWorkoutHandler.Update)
				r.Delete("/recurring-workouts/{id}", recurringWorkoutHandler.Delete)

				// Weekly queue (auto-populated from recurring workouts)
				r.Get("/weekly-queue", weeklyQueueHandler.List)
				r.Post("/weekly-queue", weeklyQueueHandler.Add)
				r.Delete("/weekly-queue/{id}", weeklyQueueHandler.Remove)
				r.Post("/weekly-queue/{id}/assign", weeklyQueueHandler.AssignDate)

				// Injuries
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

				// Coach-client relationships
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
				// Admin only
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
					// Sources and relations are public catalog data.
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
					r.Get("/admin/bug-reports", bugReportHandler.AdminList)
					r.Get("/admin/bug-reports/{id}", bugReportHandler.AdminGet)
					r.Get("/admin/bug-reports/{id}/screenshot", bugReportHandler.AdminScreenshot)
					r.Put("/admin/bug-reports/{id}", bugReportHandler.AdminUpdate)
					r.Get("/admin/crash-reports", crashReportHandler.AdminList)
					r.Get("/admin/crash-reports/{id}", crashReportHandler.AdminGet)
					r.Get("/admin/user-reports", userReportHandler.AdminList)
					r.Get("/admin/user-blocks", userBlockHandler.AdminList)
					r.Put("/admin/user-reports/{id}", userReportHandler.AdminResolve)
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

	return &server{
		router:         r,
		queuedWorkouts: queuedWorkoutStore,
		coachClients:   ccrStore,
		bugReports:     bugReportStore,
		crashReports:   crashReportStore,
		notifications:  notificationStore,
		userReports:    userReportStore,
		calendarSync:   calendarSync,
	}
}

// weeklyRecurrenceJob regenerates repeat_weekly queued_workouts rows for each
// new Sunday-anchored week. Runs at startup and then checks hourly.
func weeklyRecurrenceJob(ctx context.Context, store *db.QueuedWorkoutStore) {
	for {
		sunday := thisSunday()
		if err := store.RegenerateWeek(ctx, sunday); err != nil {
			log.Printf("weeklyRecurrenceJob: RegenerateWeek: %v", err)
		}
		time.Sleep(time.Hour)
	}
}

// ccrArchivalJob deletes terminal (declined/removed) coach-client relationship rows
// older than 90 days. Runs at startup and then checks daily.
func ccrArchivalJob(ctx context.Context, store *db.CoachClientRelationshipStore) {
	for {
		n, err := store.ArchiveTerminalRelationships(ctx)
		if err != nil {
			log.Printf("ccrArchivalJob: ArchiveTerminalRelationships: %v", err)
		} else {
			log.Printf("ccrArchivalJob: archived %d terminal coach-client relationship row(s)", n)
		}
		time.Sleep(24 * time.Hour)
	}
}

// bugReportScreenshotPurgeJob nulls bug-report screenshots older than 90 days.
// Runs at startup and then daily.
func bugReportScreenshotPurgeJob(ctx context.Context, store *db.BugReportStore) {
	for {
		n, err := store.PurgeScreenshots(ctx)
		if err != nil {
			log.Printf("bugReportScreenshotPurgeJob: PurgeScreenshots: %v", err)
		} else {
			log.Printf("bugReportScreenshotPurgeJob: purged %d screenshot(s)", n)
		}
		time.Sleep(24 * time.Hour)
	}
}

// crashReportPruneJob deletes crash reports received more than 30 days ago.
// Runs at startup and then daily.
func crashReportPruneJob(ctx context.Context, store *db.CrashReportStore) {
	for {
		n, err := store.Prune(ctx)
		if err != nil {
			log.Printf("crashReportPruneJob: Prune: %v", err)
		} else {
			log.Printf("crashReportPruneJob: deleted %d crash report(s)", n)
		}
		time.Sleep(24 * time.Hour)
	}
}

// notificationOutboxPruneJob deletes outbox rows older than a day while push
// is disabled, when no worker drains them. Runs at startup and then hourly.
func notificationOutboxPruneJob(ctx context.Context, store *db.NotificationStore) {
	for {
		if _, err := store.PruneNotifications(ctx, 24*time.Hour); err != nil {
			log.Printf("notificationOutboxPruneJob: PruneNotifications: %v", err)
		}
		time.Sleep(time.Hour)
	}
}

// thisSunday returns the most recent Sunday at midnight UTC.
func thisSunday() time.Time {
	now := time.Now().UTC()
	wd := int(now.Weekday()) // time.Sunday == 0
	return now.AddDate(0, 0, -wd).Truncate(24 * time.Hour)
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("missing required env var: %s", key)
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func commaSeparatedEnv(key string) []string {
	var values []string
	for _, value := range strings.Split(os.Getenv(key), ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}
