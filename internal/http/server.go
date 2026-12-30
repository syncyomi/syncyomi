package http

import (
	"context"
	"fmt"
	"github.com/SyncYomi/SyncYomi/internal/changelog"
	"github.com/SyncYomi/SyncYomi/internal/config"
	"github.com/SyncYomi/SyncYomi/internal/database"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/internal/netaddr"
	"github.com/SyncYomi/SyncYomi/web"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/sessions"
	"github.com/r3labs/sse/v2"
	"github.com/rs/zerolog"
	"net"
	"net/http"
	"time"
)

const (
	readHeaderTimeout = 15 * time.Second
	requestTimeout    = 10 * time.Minute
	idleTimeout       = 2 * time.Minute

	defaultStreamRecheckInterval = 15 * time.Second
)

type Server struct {
	log zerolog.Logger
	sse *sse.Server
	db  *database.DB

	config      *config.AppConfig
	cookieStore *sessions.CookieStore

	version string
	commit  string
	date    string

	apiService          apikeyService
	authService         authService
	notificationService notificationService
	updateService       updateService
	passkeyService      passkeyService
	appearanceService   appearanceService

	syncService syncService

	networkAddresses func() ([]string, error)

	streamRecheckInterval time.Duration
}

// newCookieStore sets an explicit baseline because gorilla/sessions v1.4.0 defaults to Secure+SameSite=None, which browsers drop over plain HTTP outside localhost.
func newCookieStore(cfg *domain.Config) *sessions.CookieStore {
	store := sessions.NewCookieStore([]byte(cfg.SessionSecret))
	store.Options.Path = cfg.BaseURL
	store.Options.HttpOnly = true
	store.Options.Secure = cfg.SecureCookie
	store.Options.SameSite = http.SameSiteLaxMode
	return store
}

func NewServer(
	log logger.Logger,
	config *config.AppConfig,
	sse *sse.Server,
	db *database.DB,
	version string,
	commit string,
	date string,
	apiService apikeyService,
	authService authService,
	notificationSvc notificationService,
	updateSvc updateService,
	syncService syncService,
	passkeySvc passkeyService,
	appearanceSvc appearanceService,
) Server {
	return Server{
		log:     log.With().Str("module", "http").Logger(),
		config:  config,
		sse:     sse,
		db:      db,
		version: version,
		commit:  commit,
		date:    date,

		cookieStore: newCookieStore(config.Config),

		apiService:          apiService,
		authService:         authService,
		notificationService: notificationSvc,
		updateService:       updateSvc,
		syncService:         syncService,
		passkeyService:      passkeySvc,
		appearanceService:   appearanceSvc,

		networkAddresses: netaddr.Lookup,
	}
}

func (s Server) Open() error {
	addr := fmt.Sprintf("%v:%v", s.config.Config.Host, s.config.Config.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	server := newHTTPServer(s.Handler())

	s.log.Info().Msgf("Starting server. Listening on %s", listener.Addr().String())

	return server.Serve(listener)
}

func newHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       requestTimeout,
		WriteTimeout:      requestTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func (s Server) cancelWhenSessionEnds(ctx context.Context, cancel context.CancelFunc, r *http.Request) {
	interval := s.streamRecheckInterval
	if interval == 0 {
		interval = defaultStreamRecheckInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			session, _ := s.cookieStore.Get(r, sessionName)
			authenticated, err := sessionAuthenticated(ctx, session, s.authService)
			if err != nil {
				if ctx.Err() == nil {
					s.log.Warn().Err(err).Msg("could not re-check the session of an open event stream")
				}
				continue
			}
			if !authenticated {
				cancel()
				return
			}
		}
	}
}

func streamForever(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
}

func (s Server) Handler() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(LoggerMiddleware(&s.log))

	r.Use(newCORS(s.config.Config.CorsAllowedOrigins))

	encoder := encoder{}
	syncHandler := newSyncHandler(encoder, s.log, s.syncService, s.config.Config.SyncMaxBodyBytes(), s.config.Config.SyncMaxInflatedBytes())

	r.Route("/api", func(r chi.Router) {
		authHandler := newAuthHandler(encoder, s.log, s.config.Config, s.cookieStore, s.authService)
		passkeys := newPasskeyHandler(authHandler, s.passkeyService)
		r.Route("/auth", func(r chi.Router) {
			authHandler.Routes(r)
			passkeys.Routes(r)
		})
		r.Route("/healthz", newHealthHandler(encoder, s.db).Routes)

		r.Group(func(r chi.Router) {
			r.Use(s.IsSessionAuthenticated)

			r.Route("/sync/admin", syncHandler.AdminRoutes)
			r.Route("/config", newConfigHandler(encoder, s, s.config).Routes)
			r.Route("/keys", newAPIKeyHandler(encoder, s.apiService, s.syncService).Routes)
			r.Route("/logs", newLogsHandler(s.config).Routes)
			r.Route("/notification", newNotificationHandler(encoder, s.notificationService).Routes)
			r.Route("/updates", newUpdateHandler(encoder, s.updateService).Routes)
			r.Route("/preferences", newPreferencesHandler(encoder, s.log, s.appearanceService).Routes)
			r.Route("/changelog", newChangelogHandler(encoder, s.log, s.version, changelog.Releases).Routes)

			r.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
				streamForever(w)

				s.sse.Headers = map[string]string{
					"Content-Type":      "text/event-stream",
					"Cache-Control":     "no-cache",
					"Connection":        "keep-alive",
					"X-Accel-Buffering": "no",
				}

				ctx, cancel := context.WithCancel(r.Context())
				watcherDone := make(chan struct{})
				go func() {
					defer close(watcherDone)
					s.cancelWhenSessionEnds(ctx, cancel, r)
				}()
				defer func() {
					cancel()
					<-watcherDone
				}()

				s.sse.ServeHTTP(w, r.WithContext(ctx))
			})
		})

		r.Group(func(r chi.Router) {
			r.Use(s.IsKeyAuthenticated)

			r.Route("/sync", syncHandler.Routes)
		})
	})

	registerChangePasswordRedirect(r, s.config.Config.BaseURL)

	web.RegisterHandler(r, s.version, s.config.Config.BaseURL)

	return r
}
