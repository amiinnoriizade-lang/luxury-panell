package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/store"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/telemetry"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/webui"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	DB            *pgxpool.Pool
	SetupToken    string
	SecureCookies bool
	WebPath       string
	Secrets       *store.SecretRepository
	Xray          *xray.Manager
}

type Server struct {
	logger        *slog.Logger
	mux           *http.ServeMux
	db            *pgxpool.Pool
	setupToken    string
	secureCookies bool
	webPath       string
	secrets       *store.SecretRepository
	xray          *xray.Manager
}

func New(logger *slog.Logger, dependencies ...Dependencies) http.Handler {
	_, handler := NewServer(logger, dependencies...)
	return handler
}

// NewServer exposes the application lifecycle separately from its HTTP handler.
func NewServer(logger *slog.Logger, dependencies ...Dependencies) (*Server, http.Handler) {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{logger: logger, mux: http.NewServeMux(), webPath: "/"}
	if len(dependencies) > 0 {
		s.db = dependencies[0].DB
		s.setupToken = dependencies[0].SetupToken
		s.secureCookies = dependencies[0].SecureCookies
		s.secrets = dependencies[0].Secrets
		s.xray = dependencies[0].Xray
		if dependencies[0].WebPath != "" {
			s.webPath = dependencies[0].WebPath
		}
	}
	s.routes()
	return s, s.securityHeaders(s.mount(s.mux))
}

func (s *Server) mount(next http.Handler) http.Handler {
	if s.webPath == "/" {
		return next
	}
	prefix := strings.TrimSuffix(s.webPath, "/")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == prefix {
			http.Redirect(w, r, s.webPath, http.StatusPermanentRedirect)
			return
		}
		if !strings.HasPrefix(r.URL.Path, s.webPath) {
			http.NotFound(w, r)
			return
		}
		http.StripPrefix(prefix, next).ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.Handle("GET /", webui.Handler())
	s.mux.HandleFunc("GET /api/v1/status", s.status)
	s.mux.HandleFunc("GET /api/v1/dashboard", s.dashboard)
	s.mux.HandleFunc("POST /api/v1/setup", s.setup)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.login)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.me)
	s.mux.HandleFunc("GET /api/v1/auth/csrf", s.refreshCSRFToken)
	s.mux.HandleFunc("POST /api/v1/auth/password", s.changePassword)
	s.mux.HandleFunc("GET /api/v1/administrators", s.listAdministrators)
	s.mux.HandleFunc("POST /api/v1/administrators", s.createAdministrator)
	s.mux.HandleFunc("DELETE /api/v1/administrators/{id}", s.disableAdministrator)
	s.mux.HandleFunc("GET /api/v1/api-tokens", s.listAPITokens)
	s.mux.HandleFunc("POST /api/v1/api-tokens", s.createAPIToken)
	s.mux.HandleFunc("DELETE /api/v1/api-tokens/{id}", s.revokeAPIToken)
	s.mux.HandleFunc("GET /api/v1/integrations/whoami", s.inspectBearerToken)
	s.mux.HandleFunc("GET /api/v1/accounts", s.listAccounts)
	s.mux.HandleFunc("POST /api/v1/accounts", s.createAccount)
	s.mux.HandleFunc("GET /api/v1/accounts/{id}", s.getAccount)
	s.mux.HandleFunc("PATCH /api/v1/accounts/{id}", s.updateAccount)
	s.mux.HandleFunc("POST /api/v1/accounts/{id}/renew", s.renewAccount)
	s.mux.HandleFunc("DELETE /api/v1/accounts/{id}", s.disableAccount)
	s.mux.HandleFunc("POST /api/v1/accounts/{id}/xray", s.bindXrayAccount)
	s.mux.HandleFunc("GET /api/v1/accounts/{id}/xray", s.getXrayAccountBinding)
	s.mux.HandleFunc("DELETE /api/v1/accounts/{id}/xray", s.unbindXrayAccount)
	s.mux.HandleFunc("GET /api/v1/protocols/xray/inbounds", s.listXrayInbounds)
	s.mux.HandleFunc("POST /api/v1/protocols/xray/inbounds", s.createXrayInbound)
	s.mux.HandleFunc("DELETE /api/v1/protocols/xray/inbounds/{id}", s.deleteXrayInbound)
	s.mux.HandleFunc("POST /api/v1/protocols/xray/inbounds/{id}/clients", s.addXrayClient)
	s.mux.HandleFunc("DELETE /api/v1/protocols/xray/inbounds/{id}/clients/{clientID}", s.deleteXrayClient)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	status := "ok"
	if s.db != nil {
		if err := s.db.Ping(r.Context()); err != nil {
			status = "degraded"
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

// status reports application health and the protocol capabilities currently available.
func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	dbStatus := "not_configured"
	if s.db != nil {
		if err := s.db.Ping(r.Context()); err == nil {
			dbStatus = "connected"
		} else {
			dbStatus = "unavailable"
		}
	}
	apiStatus := "ok"
	if dbStatus != "connected" {
		apiStatus = "degraded"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "LUXURY PANEL", "status": apiStatus, "release": "development", "database": dbStatus,
		"timestamp":    time.Now().UTC().Format(time.RFC3339),
		"capabilities": map[string]bool{"xray": false, "openvpn": false, "l2tp_ipsec": false, "ikev2": false, "wireguard": false, "multi_node": false},
	})
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	var totalAccounts, expiredAccounts int64
	var err error
	if actor.Role == "reseller" {
		err = s.db.QueryRow(r.Context(), `SELECT count(*), count(*) FILTER (WHERE expires_at IS NOT NULL AND expires_at <= now())
			FROM service_accounts WHERE reseller_admin_id=$1`, actor.ID).Scan(&totalAccounts, &expiredAccounts)
	} else {
		err = s.db.QueryRow(r.Context(), `SELECT count(*), count(*) FILTER (WHERE expires_at IS NOT NULL AND expires_at <= now())
			FROM service_accounts`).Scan(&totalAccounts, &expiredAccounts)
	}
	if err != nil {
		s.logger.Error("dashboard account summary", "error", err)
		writeError(w, http.StatusInternalServerError, "dashboard_summary_failed")
		return
	}
	var onlineCount any
	if s.xray != nil {
		rows, queryErr := s.db.Query(r.Context(), `SELECT b.account_id::text,b.client_email
			FROM xray_account_bindings b JOIN service_accounts a ON a.id=b.account_id
			WHERE a.enabled=TRUE AND (a.expires_at IS NULL OR a.expires_at>now())
			AND (a.quota_bytes IS NULL OR a.used_bytes<a.quota_bytes)
			AND ($1 <> 'reseller' OR a.reseller_admin_id=$2)`, actor.Role, actor.ID)
		if queryErr == nil {
			bindings := make([]xrayAccountBinding, 0)
			for rows.Next() {
				var item xrayAccountBinding
				if rows.Scan(&item.id, &item.email) == nil {
					bindings = append(bindings, item)
				}
			}
			rowsErr := rows.Err()
			rows.Close()
			if rowsErr == nil {
				statuses, known := s.xrayOnlineStatuses(r.Context(), bindings)
				if len(known) == len(bindings) {
					count := int64(0)
					for _, binding := range bindings {
						if statuses[binding.email] {
							count++
						}
					}
					onlineCount = count
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts": map[string]any{
			"total": totalAccounts, "online": onlineCount, "expired": expiredAccounts,
		},
		"telemetry": telemetry.Collect(r.Context()),
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if s.secureCookies {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
