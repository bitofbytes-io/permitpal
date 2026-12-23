package server

import (
	"net/http"
	"time"

	"github.com/drywaters/permitpal/internal/auth"
	"github.com/drywaters/permitpal/internal/config"
	"github.com/drywaters/permitpal/internal/handler"
	"github.com/drywaters/permitpal/internal/metrics"
	"github.com/drywaters/permitpal/internal/middleware"
	"github.com/drywaters/permitpal/internal/repository"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

const (
	maxLoginFailures   = 20
	loginFailureWindow = 15 * time.Minute

	// requestTimeout bounds each request's context, and with it every
	// database query. The write timeout leaves room to send the 504.
	requestTimeout    = 10 * time.Second
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = requestTimeout + 5*time.Second
	idleTimeout       = 2 * time.Minute
)

type Server struct {
	cfg   *config.Config
	store repository.Store
}

func New(cfg *config.Config, store repository.Store) *Server {
	return &Server{cfg: cfg, store: store}
}

// HTTPServer returns the listener configuration with every timeout set.
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Addr:              ":" + s.cfg.Port,
		Handler:           s.Router(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(middleware.RealIP(s.cfg.TrustedProxies))
	r.Use(middleware.Logger)
	r.Use(metrics.Middleware)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Timeout(requestTimeout))
	r.Use(middleware.SecurityHeaders)
	r.Use(http.NewCrossOriginProtection().Handler)
	r.Use(middleware.LimitBodyBytes(16 * 1024))

	// /health means the process is up; /ready also requires the database.
	r.Get("/health", handler.Health)
	r.Get("/ready", handler.Ready(s.store))

	fileServer := http.FileServer(filesOnly{http.Dir("static")})
	r.Handle("/static/*", http.StripPrefix("/static/", fileServer))
	r.Get("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		http.ServeFile(w, r, "static/icons/favicon.ico")
	})

	authManager := auth.NewManager(s.cfg)
	loginLimiter := auth.NewLoginLimiter(maxLoginFailures, loginFailureWindow)
	authHandler := handler.NewAuthHandler(authManager, s.store, loginLimiter)
	r.Get("/login", authHandler.LoginPage)
	r.Post("/login", authHandler.Login)
	r.Post("/logout", authHandler.Logout)

	dashboardHandler := handler.NewDashboardHandler(s.store, s.cfg.Location)
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequireAuth(authManager, s.store))
		r.Get("/", dashboardHandler.Dashboard)
		// Keep already-open dashboards working through the rollout.
		r.Post("/profile", dashboardHandler.UpdateProfile)
		r.Post("/requirements/{key}", dashboardHandler.UpdateRequirement)
		// New forms use these routes with and without htmx. A previous replica
		// must never accept a save without checking the rendered driver.
		r.Post("/save/profile", dashboardHandler.UpdateProfile)
		r.Post("/save/drive", dashboardHandler.AddDrive)
		r.Post("/save/requirements/{key}", dashboardHandler.UpdateRequirement)
	})

	return r
}
