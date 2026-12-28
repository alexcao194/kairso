package rest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	_ "github.com/alexcao194/kairso/docs"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/internal/features/admin"
	"github.com/alexcao194/kairso/internal/features/apikey"
	"github.com/alexcao194/kairso/internal/features/attendance"
	"github.com/alexcao194/kairso/internal/features/auth"
	"github.com/alexcao194/kairso/internal/features/dashboard"
	"github.com/alexcao194/kairso/internal/features/device"
	"github.com/alexcao194/kairso/internal/features/docpdf"
	"github.com/alexcao194/kairso/internal/features/event"
	"github.com/alexcao194/kairso/internal/features/files"
	"github.com/alexcao194/kairso/internal/features/gitint"
	"github.com/alexcao194/kairso/internal/features/jira"
	"github.com/alexcao194/kairso/internal/features/mcp"
	"github.com/alexcao194/kairso/internal/features/meeting"
	"github.com/alexcao194/kairso/internal/features/module"
	"github.com/alexcao194/kairso/internal/features/notification"
	"github.com/alexcao194/kairso/internal/features/oauth"
	"github.com/alexcao194/kairso/internal/features/org"
	"github.com/alexcao194/kairso/internal/features/payroll"
	"github.com/alexcao194/kairso/internal/features/performance"
	"github.com/alexcao194/kairso/internal/features/project"
	"github.com/alexcao194/kairso/internal/features/projectfeedback"
	"github.com/alexcao194/kairso/internal/features/quote"
	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/alexcao194/kairso/internal/features/telemetry"
	"github.com/alexcao194/kairso/internal/features/user"
	"github.com/alexcao194/kairso/internal/features/webhook"
	"github.com/alexcao194/kairso/internal/features/whatsnew"
	"github.com/alexcao194/kairso/internal/features/workspace"
	"github.com/alexcao194/kairso/pkg/firebase"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/jwt"
	"github.com/alexcao194/kairso/pkg/mailer"
	storage "github.com/alexcao194/kairso/pkg/minio"
	"github.com/alexcao194/kairso/pkg/realtime"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"
	httpSwagger "github.com/swaggo/http-swagger"
)

type Server struct {
	cfg              config.Config
	db               *pgxpool.Pool
	http             *http.Server
	authHandler      *auth.Handler
	userHandler      *user.Handler
	workspaceHandler *workspace.Handler
	projectHandler   *project.Handler
	moduleHandler    *module.Handler
	taskHandler      *task.Handler
	attendance       *attendance.Handler
	performance      *performance.Handler
	payroll          *payroll.Handler
	gate             access.Gate
	dashboard        *dashboard.Handler
	event            *event.Handler
	files            *files.Handler
	device           *device.Handler
	quote            *quote.Handler
	webhook          *webhook.Handler
	git              *gitint.Handler
	jira             *jira.Handler
	notificationSvc  notification.Service
	notification     *notification.Handler
	whatsNewHandler  *whatsnew.Handler
	meeting          *meeting.Handler
	uploadHandler    *UploadHandler
	realtimeHandler  *RealtimeHandler
	projectFeedback  *projectfeedback.Handler
	publicFeedback   *projectfeedback.PublicHandler
	telemetry        *telemetry.Handler
	apiKeySvc        apikey.Service
	apiKey           *apikey.Handler
	oauth            *oauth.Handler
	org              *org.Handler
	admin            *admin.Handler
	authMid          *middleware.AuthMiddleware
	appTokenMid      *middleware.AppTokenMiddleware
	errorLogMid      *middleware.ErrorLogMiddleware
	corsMid          *middleware.CORSMiddleware
	backgroundCancel context.CancelFunc
}

func NewServer(cfg config.Config, db *pgxpool.Pool) *Server {
	jwtSvc := jwt.NewJWTService(cfg.App.JWTSecret)
	// Firebase is optional: without it people sign in with email and password, and there is no push.
	firebaseVerifier, err := auth.NewFirebaseVerifier(context.Background(), cfg.App.FirebaseCredentialsPath)
	if err != nil && cfg.App.FirebaseCredentialsPath != "" {
		slog.Warn("Firebase verifier is not available", "error", err)
	}

	authRepo := auth.NewRepository(db)
	authSvc := auth.NewService(authRepo, firebaseVerifier, jwtSvc, &cfg.App)

	notificationRepo := notification.NewRepository(db)
	notificationPubSub := gochannel.NewGoChannel(gochannel.Config{
		Persistent:                     true,
		BlockPublishUntilSubscriberAck: true,
	}, watermill.NewStdLogger(false, false))
	notificationSvc := notification.NewService(notificationRepo, notificationPubSub)
	if err := notificationSvc.StartConsumer(context.Background(), notificationPubSub); err != nil {
		slog.Warn("Notification consumer is not available", "error", err)
	}

	// Push notifications (FCM). The messenger is optional: without Firebase
	// credentials the device service still stores tokens but sends nothing.
	messenger, err := firebase.NewMessenger(context.Background(), cfg.App.FirebaseCredentialsPath)
	if err != nil && cfg.App.FirebaseCredentialsPath != "" {
		slog.Warn("Push messenger is not available", "error", err)
	}
	deviceSvc := device.NewService(device.NewRepository(db), messenger)
	notificationSvc.SetPusher(deviceSvc)

	minIOClient, err := storage.NewClient(cfg.Storage)
	if err != nil {
		slog.Warn("MinIO client is not available", "error", err)
	} else if err := minIOClient.EnsureBucketReady(context.Background()); err != nil {
		slog.Warn("MinIO bucket is not ready yet, will retry on first upload", "error", err)
	}

	realtimeHub := realtime.NewHub()
	// Every event goes to connected clients (hub) and to outgoing webhooks.
	webhookSvc := webhook.NewService(webhook.NewRepository(db), cfg.App.WebhookAllowPrivateHosts)
	events := realtime.Fanout(realtimeHub, webhookSvc)

	notificationSvc.SetRealtime(events)

	userRepo := user.NewRepository(db)
	userSvc := user.NewService(userRepo)
	userSvc.SetRealtime(events)

	workspaceRepo := workspace.NewRepository(db)
	workspaceSvc := workspace.NewService(workspaceRepo, workspace.NewNotificationPublisher(notificationSvc))
	workspaceSvc.SetRealtime(events)

	// Instance administration: sign-up policy, disabled accounts, quotas, admin console.
	var storagePinger admin.Pinger
	if minIOClient != nil {
		storagePinger = minIOClient
	}
	adminSvc := admin.NewService(admin.NewRepository(db), &cfg.App, storagePinger, messenger != nil)
	authSvc.SetPolicy(adminSvc)
	adminSvc.SetAccounts(authSvc)
	adminSvc.SetWorkspaceCreator(func(ctx context.Context, ownerID, name string, withSampleData bool) (string, error) {
		ws, err := workspaceRepo.CreateWorkspace(ctx, ownerID, workspace.CreateWorkspaceRequest{Name: name, WithSampleData: withSampleData})
		if err != nil {
			return "", err
		}
		return ws.ID, nil
	})
	if smtp := cfg.App.SMTP; smtp.Host != "" {
		m, err := mailer.New(mailer.Config(smtp))
		if err != nil {
			slog.Error("Email is off: invalid SMTP settings", "error", err)
		} else {
			authSvc.SetMailer(m)
			if cfg.App.PublicURL == "" {
				slog.Warn("Email is off: PUBLIC_URL is needed for the links in emails")
			}
		}
	}
	if db != nil {
		authSvc.AnnounceSetup(context.Background())
	}

	// Anonymous instance count: every server pings the collector daily; only the project's own
	// server (TELEMETRY_COLLECTOR=true) receives the pings.
	telemetryRepo := telemetry.NewRepository(db)
	telemetrySvc := telemetry.NewService(telemetryRepo, &cfg.App)
	workspaceSvc.SetQuota(adminSvc)

	projectRepo := project.NewRepository(db)
	projectSvc := project.NewService(projectRepo, project.NewNotificationPublisher(notificationSvc))
	projectSvc.SetRealtime(events)

	moduleRepo := module.NewRepository(db)
	moduleSvc := module.NewService(moduleRepo)
	moduleSvc.SetRealtime(events)

	taskRepo := task.NewRepository(db)
	taskSvc := task.NewService(taskRepo, task.NewNotificationPublisher(notificationSvc))
	taskSvc.SetRealtime(events)

	gitSvc := gitint.NewService(gitint.NewRepository(db), taskSvc, task.NewNotificationPublisher(notificationSvc))
	gitSvc.SetRealtime(events)

	// Jira import/export. Reading from a Jira on a private network follows the same switch as
	// outgoing webhooks.
	var jiraStorage jira.Storage
	if minIOClient != nil {
		jiraStorage = minIOClient
	}
	jiraSvc := jira.NewService(jira.NewRepository(db), jiraStorage, cfg.App.WebhookAllowPrivateHosts)
	jiraSvc.SetRealtime(events)

	attendanceRepo := attendance.NewRepository(db)
	attendancePublisher := attendance.NewNotificationPublisher(notificationSvc)
	attendanceCoreSvc, attendanceSettingsSvc, attendanceSvc, workScheduleSvc, attendanceStatsSvc, taskStatsSvc, workWeekSvc, checkRequestSvc, dailyReportSvc := attendance.NewServices(attendanceRepo, attendancePublisher)
	attendanceCoreSvc.SetRealtime(events)
	backgroundCtx, backgroundCancel := context.WithCancel(context.Background())
	webhookSvc.Start(backgroundCtx)
	if db != nil {
		jiraSvc.Start(backgroundCtx)
	}
	if db != nil {
		attendance.NewAttendanceReminderService(attendanceRepo, attendancePublisher).Start(backgroundCtx)
		task.NewDeadlineReminderService(taskRepo, task.NewNotificationPublisher(notificationSvc)).Start(backgroundCtx)
		telemetry.NewSender(telemetryRepo, &cfg.App).Start(backgroundCtx)
	}

	performanceRepo := performance.NewRepository(db)
	performanceCoreSvc, initiativeSvc, lateLogSvc, feedbackSvc, kpiSvc := performance.NewServices(performanceRepo, performance.NewNotificationPublisher(notificationSvc))
	performanceCoreSvc.SetRealtime(events)
	if db != nil {
		performanceCoreSvc.Start(backgroundCtx)
	}
	payrollSvc := payroll.NewService(db, performanceCoreSvc, attendanceCoreSvc)
	payrollSvc.SetRealtime(events)
	if minIOClient != nil {
		payrollSvc.SetFileURL(minIOClient.ObjectURL)
	}

	eventRepo := event.NewRepository(db)
	eventSvc := event.NewService(eventRepo)

	whatsNewSvc := whatsnew.NewService(whatsnew.NewRepository(db))

	meetingSvc := meeting.NewService(meeting.NewRepository(db))
	meetingSvc.SetRealtime(events)

	projectFeedbackRepo := projectfeedback.NewRepository(db)
	projectFeedbackSvc := projectfeedback.NewService(projectFeedbackRepo)
	projectFeedbackSvc.SetNotifier(notificationSvc)

	filesRepo := files.NewRepository(db)
	var filesStorage files.Storage
	if minIOClient != nil {
		filesStorage = minIOClient
	}
	filesSvc := files.NewService(filesRepo, filesStorage)

	quoteSvc := quote.NewService(quote.NewRepository(db))
	quoteSvc.SetRealtime(events)

	// Custom roles, org chart and office map.
	orgSvc := org.NewService(org.NewRepository(db))
	orgSvc.SetRealtime(events)

	apiKeySvc := apikey.NewService(apikey.NewRepository(db))
	authMid := middleware.NewAuthMiddleware(jwtSvc)
	authMid.SetAPIKeyResolver(apiKeySvc)
	authMid.SetUserGate(adminSvc)
	appTokenMid := middleware.NewAppTokenMiddleware(cfg.App.AppTokenSecret)
	appTokenMid.SetAPIKeyResolver(apiKeySvc)

	s := &Server{
		cfg:              cfg,
		db:               db,
		authHandler:      auth.NewHandler(authSvc),
		admin:            admin.NewHandler(adminSvc),
		userHandler:      user.NewHandler(userSvc),
		workspaceHandler: workspace.NewHandler(workspaceSvc),
		projectHandler:   project.NewHandler(projectSvc),
		moduleHandler:    module.NewHandler(moduleSvc),
		taskHandler:      task.NewHandler(taskSvc),
		attendance:       attendance.NewHandler(attendanceSettingsSvc, attendanceSvc, workScheduleSvc, attendanceStatsSvc, taskStatsSvc, workWeekSvc, checkRequestSvc, dailyReportSvc),
		performance:      performance.NewHandler(initiativeSvc, lateLogSvc, feedbackSvc, kpiSvc),
		payroll:          payroll.NewHandler(payrollSvc),
		gate:             access.NewGate(database.New(db)),
		dashboard:        dashboard.NewHandler(dashboard.NewService(db, performanceCoreSvc, attendanceCoreSvc)),
		event:            event.NewHandler(eventSvc),
		files:            files.NewHandler(filesSvc),
		device:           device.NewHandler(deviceSvc),
		quote:            quote.NewHandler(quoteSvc),
		webhook:          webhook.NewHandler(webhookSvc),
		git:              gitint.NewHandler(gitSvc),
		jira:             jira.NewHandler(jiraSvc),
		notificationSvc:  notificationSvc,
		notification:     notification.NewHandler(notificationSvc, &workspaceResolver{svc: workspaceSvc}),
		whatsNewHandler:  whatsnew.NewHandler(whatsNewSvc),
		meeting:          meeting.NewHandler(meetingSvc),
		uploadHandler:    NewUploadHandler(minIOClient),
		realtimeHandler:  NewRealtimeHandler(realtimeHub, jwtSvc, database.New(db)),
		projectFeedback:  projectfeedback.NewHandler(projectFeedbackSvc),
		publicFeedback:   projectfeedback.NewPublicHandler(projectFeedbackSvc, minIOClient),
		telemetry: telemetry.NewHandler(telemetrySvc, func(r *http.Request, userID string) bool {
			return adminSvc.IsOwner(r.Context(), userID)
		}),
		apiKeySvc:        apiKeySvc,
		apiKey:           apikey.NewHandler(apiKeySvc),
		oauth:            oauth.NewHandler(oauth.NewService(oauth.NewRepository(db))),
		org:              org.NewHandler(orgSvc),
		authMid:          authMid,
		appTokenMid:      appTokenMid,
		errorLogMid:      middleware.NewErrorLogMiddleware(),
		corsMid:          middleware.NewCORSMiddleware(),
		backgroundCancel: backgroundCancel,
	}
	s.realtimeHandler.SetUserGate(adminSvc)
	pdf := docpdf.New(cfg.PDF.FontDir, database.New(db))
	s.quote.SetPDF(pdf)
	s.meeting.SetPDF(pdf)
	s.performance.SetPDF(pdf)
	mux := http.NewServeMux()
	s.setupRoutes(mux)
	s.http = &http.Server{
		Addr:         ":8080",
		Handler:      middleware.Locale(s.errorLogMid.Handle(mux)),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	return s
}

func (s *Server) setupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)
	s.realtimeHandler.RegisterRoutes(mux)

	publicMux := http.NewServeMux()
	s.publicFeedback.RegisterRoutes(publicMux)
	s.files.RegisterPublicRoutes(publicMux)
	s.telemetry.RegisterPublicRoutes(publicMux)
	s.git.RegisterPublicRoutes(publicMux)
	mux.Handle("/public/", s.corsMid.Handle(publicMux))

	apiMux := http.NewServeMux()
	s.authHandler.RegisterRoutes(apiMux, s.authMid)
	s.userHandler.RegisterRoutes(apiMux, s.authMid)
	s.device.RegisterRoutes(apiMux, s.authMid)
	s.quote.RegisterRoutes(apiMux, s.authMid)
	s.webhook.RegisterRoutes(apiMux, s.authMid)
	s.git.RegisterRoutes(apiMux, s.authMid)
	s.jira.RegisterRoutes(apiMux, s.authMid)
	s.workspaceHandler.RegisterRoutes(apiMux, s.authMid)
	s.org.RegisterRoutes(apiMux, s.authMid)
	s.projectHandler.RegisterRoutes(apiMux, s.authMid)
	s.moduleHandler.RegisterRoutes(apiMux, s.authMid)
	s.projectFeedback.RegisterRoutes(apiMux, s.authMid)
	s.taskHandler.RegisterRoutes(apiMux, s.authMid)
	s.attendance.RegisterRoutes(apiMux, s.authMid)
	s.performance.RegisterRoutes(apiMux, s.authMid, s.gate)
	s.payroll.RegisterRoutes(apiMux, s.authMid, s.gate)
	s.dashboard.RegisterRoutes(apiMux, s.authMid)
	s.event.RegisterRoutes(apiMux, s.authMid)
	s.files.RegisterRoutes(apiMux, s.authMid)
	s.notification.RegisterRoutes(apiMux, s.authMid)
	s.whatsNewHandler.RegisterRoutes(apiMux, s.authMid)
	s.meeting.RegisterRoutes(apiMux, s.authMid)
	s.uploadHandler.RegisterRoutes(apiMux, s.authMid)
	s.apiKey.RegisterRoutes(apiMux, s.authMid)
	s.oauth.RegisterRoutes(apiMux, s.authMid)
	s.admin.RegisterRoutes(apiMux, s.authMid)
	s.telemetry.RegisterRoutes(apiMux, s.authMid)

	mux.Handle("/api/", s.appTokenMid.Handle(http.StripPrefix("/api", apiMux)))
	// MCP for AI assistants: API key auth, tools run through apiMux as the key's owner.
	mcp.NewHandler(apiMux, s.apiKeySvc).RegisterRoutes(mux)
	// OAuth for MCP connectors: client registration and token endpoint are public.
	s.oauth.RegisterPublicRoutes(mux)
}

func (s *Server) Run() error {
	slog.Info("REST Server is listening", "addr", ":8080")
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	slog.Info("Shutting down REST server")
	s.backgroundCancel()
	err := s.http.Shutdown(ctx)
	return err
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "unhealthy: database is not configured")
		return
	}
	if err := s.db.Ping(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, fmt.Sprintf("unhealthy: %s", err.Error()))
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "healthy"})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"message": "Chào mừng đến với Kairso API"})
}

type workspaceResolver struct {
	svc workspace.Service
}

func (r *workspaceResolver) GetWorkspaceID(ctx context.Context, workspaceAlias string) (string, error) {
	ws, err := r.svc.GetWorkspace(ctx, workspaceAlias)
	if err != nil {
		return "", err
	}
	return ws.ID, nil
}
