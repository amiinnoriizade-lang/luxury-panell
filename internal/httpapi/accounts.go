package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type accountActor struct {
	Principal principal
}

type accountDTO struct {
	ID                     string     `json:"id"`
	Username               string     `json:"username"`
	DisplayName            *string    `json:"display_name"`
	Enabled                bool       `json:"enabled"`
	ExpiresAt              *time.Time `json:"expires_at"`
	QuotaBytes             *int64     `json:"quota_bytes"`
	UsedBytes              int64      `json:"used_bytes"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
	Online                 *bool      `json:"online"`
	UploadBytesPerSecond   *int64     `json:"upload_bytes_per_second"`
	DownloadBytesPerSecond *int64     `json:"download_bytes_per_second"`
}

func (s *Server) accountAuthorization(w http.ResponseWriter, r *http.Request, write bool) (accountActor, bool) {
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		scope := "accounts:read"
		if write {
			scope = "accounts:write"
		}
		identity, ok := s.authenticateBearer(w, r, scope)
		if !ok {
			return accountActor{}, false
		}
		if identity.Administrator.Role == "reseller" || !roleAllowsAPIScope(identity.Administrator.Role, scope) {
			writeError(w, http.StatusForbidden, "permission_denied")
			return accountActor{}, false
		}
		return accountActor{Principal: identity.Administrator}, true
	}

	p, ok := s.authenticate(w, r, write)
	if !ok {
		return accountActor{}, false
	}
	if write {
		if p.Role != "owner" && p.Role != "admin" && p.Role != "reseller" {
			writeError(w, http.StatusForbidden, "permission_denied")
			return accountActor{}, false
		}
	} else if p.Role != "owner" && p.Role != "admin" && p.Role != "reseller" && p.Role != "support" {
		writeError(w, http.StatusForbidden, "permission_denied")
		return accountActor{}, false
	}
	return accountActor{Principal: p}, true
}

const accountSelect = `SELECT id::text, username, display_name, enabled, expires_at, quota_bytes, used_bytes, created_at, updated_at FROM service_accounts`

func scanAccount(row interface{ Scan(...any) error }) (accountDTO, error) {
	var a accountDTO
	err := row.Scan(
		&a.ID, &a.Username, &a.DisplayName, &a.Enabled, &a.ExpiresAt,
		&a.QuotaBytes, &a.UsedBytes, &a.CreatedAt, &a.UpdatedAt,
	)
	return a, err
}

type xrayAccountBinding struct {
	id, email string
}

func (s *Server) xrayOnlineStatuses(ctx context.Context, bindings []xrayAccountBinding) (map[string]bool, map[string]bool) {
	statuses := make(map[string]bool, len(bindings))
	known := make(map[string]bool, len(bindings))
	if s.xray == nil || len(bindings) == 0 {
		return statuses, known
	}
	users, err := s.xray.OnlineUsers(ctx)
	if err != nil {
		return statuses, known
	}
	online := make(map[string]bool, len(users))
	for _, email := range users {
		online[email] = true
	}
	for _, binding := range bindings {
		statuses[binding.email] = online[binding.email]
		known[binding.id] = true
	}
	return statuses, known
}

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, false)
	if !ok {
		return
	}
	query := accountSelect + ` WHERE ($1 <> 'reseller' OR reseller_admin_id=$2) ORDER BY created_at DESC LIMIT 500`
	rows, err := s.db.Query(r.Context(), query, actor.Principal.Role, actor.Principal.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "account_list_failed")
		return
	}
	defer rows.Close()

	items := make([]accountDTO, 0)
	for rows.Next() {
		a, scanErr := scanAccount(rows)
		if scanErr != nil {
			writeError(w, http.StatusInternalServerError, "account_list_failed")
			return
		}
		items = append(items, a)
	}
	if rows.Err() != nil {
		writeError(w, http.StatusInternalServerError, "account_list_failed")
		return
	}
	if s.xray != nil && len(items) > 0 {
		ids := make([]string, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		rows, err := s.db.Query(r.Context(), "SELECT account_id::text,client_email FROM xray_account_bindings WHERE account_id=ANY($1::uuid[])", ids)
		if err == nil {
			bindings := make([]xrayAccountBinding, 0)
			for rows.Next() {
				var item xrayAccountBinding
				if rows.Scan(&item.id, &item.email) == nil {
					bindings = append(bindings, item)
				}
			}
			rows.Close()
			statuses, known := s.xrayOnlineStatuses(r.Context(), bindings)
			rates, ratesReady, ratesErr := s.xray.UserTrafficRates(r.Context())
			if ratesErr != nil {
				s.logger.Warn("read Xray live traffic rates", "error", ratesErr)
			}
			for i := range items {
				for _, binding := range bindings {
					if binding.id != items[i].ID {
						continue
					}
					if known[binding.id] {
						value := statuses[binding.email]
						items[i].Online = &value
					}
					if ratesReady && ratesErr == nil {
						if rate, exists := rates[binding.email]; exists {
							upload, download := rate.UploadBytesPerSecond, rate.DownloadBytesPerSecond
							items[i].UploadBytesPerSecond = &upload
							items[i].DownloadBytesPerSecond = &download
						}
					}
					break
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": items})
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, false)
	if !ok {
		return
	}
	query := accountSelect + ` WHERE id=$1 AND ($2 <> 'reseller' OR reseller_admin_id=$3)`
	a, err := scanAccount(s.db.QueryRow(
		r.Context(), query, r.PathValue("id"), actor.Principal.Role, actor.Principal.ID,
	))
	if err != nil {
		writeError(w, http.StatusNotFound, "account_not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": a})
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, true)
	if !ok {
		return
	}

	var req struct {
		Username    string     `json:"username"`
		DisplayName *string    `json:"display_name"`
		ExpiresAt   *time.Time `json:"expires_at"`
		QuotaBytes  *int64     `json:"quota_bytes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || len(req.Username) > 255 || strings.ContainsAny(req.Username, "\r\n\x00") {
		writeError(w, http.StatusBadRequest, "invalid_username")
		return
	}
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if len(name) > 255 || strings.ContainsAny(name, "\r\n\x00") {
			writeError(w, http.StatusBadRequest, "invalid_display_name")
			return
		}
		req.DisplayName = &name
	}
	if req.QuotaBytes != nil && *req.QuotaBytes < 0 {
		writeError(w, http.StatusBadRequest, "invalid_quota")
		return
	}
	if req.ExpiresAt != nil && !req.ExpiresAt.After(time.Now()) {
		writeError(w, http.StatusBadRequest, "expiry_must_be_future")
		return
	}

	id, err := randomUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	var resellerID any
	if actor.Principal.Role == "reseller" {
		resellerID = actor.Principal.ID
	}
	_, err = s.db.Exec(r.Context(), `INSERT INTO service_accounts
		(id, owner_admin_id, reseller_admin_id, username, display_name, expires_at, quota_bytes)
		VALUES($1,$2,$3,$4,$5,$6,$7)`,
		id, actor.Principal.ID, resellerID, req.Username, req.DisplayName, req.ExpiresAt, req.QuotaBytes,
	)
	if err != nil {
		s.logger.Error("create account", "error", err)
		writeError(w, http.StatusInternalServerError, "account_creation_failed")
		return
	}

	s.audit(r, actor.Principal.ID, "account.created", "service_account", id, "success")
	a, err := scanAccount(s.db.QueryRow(r.Context(), accountSelect+" WHERE id=$1", id))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "account_readback_failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"account": a})
}

func (s *Server) updateAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, true)
	if !ok {
		return
	}
	var req struct {
		DisplayName json.RawMessage `json:"display_name"`
		Enabled     json.RawMessage `json:"enabled"`
		ExpiresAt   json.RawMessage `json:"expires_at"`
		QuotaBytes  json.RawMessage `json:"quota_bytes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	displayPresent := len(req.DisplayName) != 0
	enabledPresent := len(req.Enabled) != 0
	expiryPresent := len(req.ExpiresAt) != 0
	quotaPresent := len(req.QuotaBytes) != 0
	if !displayPresent && !enabledPresent && !expiryPresent && !quotaPresent {
		writeError(w, http.StatusBadRequest, "no_account_fields")
		return
	}

	var displayName *string
	if displayPresent && string(req.DisplayName) != "null" {
		if err := json.Unmarshal(req.DisplayName, &displayName); err != nil || displayName == nil {
			writeError(w, http.StatusBadRequest, "invalid_display_name")
			return
		}
		name := strings.TrimSpace(*displayName)
		if len(name) > 255 || strings.ContainsAny(name, "\r\n\x00") {
			writeError(w, http.StatusBadRequest, "invalid_display_name")
			return
		}
		displayName = &name
	}

	var enabled *bool
	if enabledPresent {
		if string(req.Enabled) == "null" || json.Unmarshal(req.Enabled, &enabled) != nil || enabled == nil {
			writeError(w, http.StatusBadRequest, "invalid_enabled")
			return
		}
	}

	var expiresAt *time.Time
	if expiryPresent && string(req.ExpiresAt) != "null" {
		if err := json.Unmarshal(req.ExpiresAt, &expiresAt); err != nil || expiresAt == nil || !expiresAt.After(time.Now()) {
			writeError(w, http.StatusBadRequest, "expiry_must_be_future")
			return
		}
	}

	var quotaBytes *int64
	if quotaPresent && string(req.QuotaBytes) != "null" {
		if err := json.Unmarshal(req.QuotaBytes, &quotaBytes); err != nil || quotaBytes == nil || *quotaBytes < 0 {
			writeError(w, http.StatusBadRequest, "invalid_quota")
			return
		}
	}

	var previousEnabled bool
	if enabledPresent {
		if err := s.db.QueryRow(r.Context(), `SELECT enabled FROM service_accounts WHERE id=$1 AND ($2 <> 'reseller' OR reseller_admin_id=$3)`, r.PathValue("id"), actor.Principal.Role, actor.Principal.ID).Scan(&previousEnabled); err != nil {
			writeError(w, http.StatusNotFound, "account_not_found")
			return
		}
	}

	query := `UPDATE service_accounts SET
		display_name=CASE WHEN $1 THEN $2::text ELSE display_name END,
		enabled=CASE WHEN $3 THEN $4::boolean ELSE enabled END,
		expires_at=CASE WHEN $5 THEN $6::timestamptz ELSE expires_at END,
		quota_bytes=CASE WHEN $7 THEN $8::bigint ELSE quota_bytes END,
		updated_at=now()
		WHERE id=$9 AND ($10 <> 'reseller' OR reseller_admin_id=$11)
		AND (NOT $7 OR $8::bigint IS NULL OR $8::bigint >= used_bytes)
		RETURNING id::text, username, display_name, enabled, expires_at, quota_bytes, used_bytes, created_at, updated_at`
	a, err := scanAccount(s.db.QueryRow(r.Context(), query,
		displayPresent, displayName,
		enabledPresent, enabled,
		expiryPresent, expiresAt,
		quotaPresent, quotaBytes,
		r.PathValue("id"), actor.Principal.Role, actor.Principal.ID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			checkErr := s.db.QueryRow(r.Context(),
				`SELECT EXISTS(SELECT 1 FROM service_accounts WHERE id=$1 AND ($2 <> 'reseller' OR reseller_admin_id=$3))`,
				r.PathValue("id"), actor.Principal.Role, actor.Principal.ID,
			).Scan(&exists)
			if checkErr != nil {
				writeError(w, http.StatusInternalServerError, "account_update_failed")
			} else if exists && quotaPresent && quotaBytes != nil {
				writeError(w, http.StatusConflict, "quota_below_used_bytes")
			} else {
				writeError(w, http.StatusNotFound, "account_not_found")
			}
		} else {
			s.logger.Error("update account", "error", err)
			writeError(w, http.StatusInternalServerError, "account_update_failed")
		}
		return
	}
	if enabledPresent && *enabled != previousEnabled {
		if syncErr := s.setXrayAccountEnabled(r, actor.Principal.ID, a.ID, *enabled); syncErr != nil {
			if _, rollbackErr := s.db.Exec(r.Context(), "UPDATE service_accounts SET enabled=$1,updated_at=now() WHERE id=$2", previousEnabled, a.ID); rollbackErr != nil {
				s.logger.Error("restore service account state after Xray sync failure", "error", rollbackErr, "account_id", a.ID)
			}
			s.logger.Error("synchronize Xray account state", "error", syncErr, "account_id", a.ID)
			writeError(w, http.StatusBadGateway, "xray_account_sync_failed")
			return
		}
	}
	s.audit(r, actor.Principal.ID, "account.updated", "service_account", a.ID, "success")
	writeJSON(w, http.StatusOK, map[string]any{"account": a})
}

func (s *Server) renewAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, true)
	if !ok {
		return
	}
	var req struct {
		ExpiresAt time.Time `json:"expires_at"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ExpiresAt.IsZero() || !req.ExpiresAt.After(time.Now()) {
		writeError(w, http.StatusBadRequest, "expiry_must_be_future")
		return
	}
	var previousEnabled bool
	if err := s.db.QueryRow(r.Context(), `SELECT enabled FROM service_accounts WHERE id=$1 AND ($2 <> 'reseller' OR reseller_admin_id=$3)`, r.PathValue("id"), actor.Principal.Role, actor.Principal.ID).Scan(&previousEnabled); err != nil {
		writeError(w, http.StatusNotFound, "account_not_found")
		return
	}
	query := `UPDATE service_accounts SET expires_at=$1, enabled=TRUE, updated_at=now()
		WHERE id=$2 AND ($3 <> 'reseller' OR reseller_admin_id=$4)
		RETURNING id::text, username, display_name, enabled, expires_at, quota_bytes, used_bytes, created_at, updated_at`
	a, err := scanAccount(s.db.QueryRow(r.Context(), query,
		req.ExpiresAt, r.PathValue("id"), actor.Principal.Role, actor.Principal.ID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "account_not_found")
		} else {
			writeError(w, http.StatusInternalServerError, "account_renewal_failed")
		}
		return
	}
	// Always reconcile the protocol binding on renewal. An expiry worker may have
	// disabled the binding while this request was waiting on the account row.
	if syncErr := s.setXrayAccountEnabled(r, actor.Principal.ID, a.ID, true); syncErr != nil {
		_, rollbackErr := s.db.Exec(r.Context(), "UPDATE service_accounts SET enabled=$1,updated_at=now() WHERE id=$2", previousEnabled, a.ID)
		if rollbackErr != nil {
			s.logger.Error("restore account after renewal sync failure", "error", rollbackErr, "account_id", a.ID)
		}
		s.logger.Error("synchronize renewed Xray account", "error", syncErr, "account_id", a.ID)
		writeError(w, http.StatusBadGateway, "xray_account_sync_failed")
		return
	}
	s.audit(r, actor.Principal.ID, "account.renewed", "service_account", a.ID, "success")
	writeJSON(w, http.StatusOK, map[string]any{"account": a})
}

func (s *Server) disableAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, true)
	if !ok {
		return
	}
	var previousEnabled bool
	if err := s.db.QueryRow(r.Context(), `SELECT enabled FROM service_accounts WHERE id=$1 AND ($2 <> 'reseller' OR reseller_admin_id=$3)`, r.PathValue("id"), actor.Principal.Role, actor.Principal.ID).Scan(&previousEnabled); err != nil {
		writeError(w, http.StatusNotFound, "account_not_found")
		return
	}
	query := `UPDATE service_accounts SET enabled=FALSE, updated_at=now()
		WHERE id=$1 AND ($2 <> 'reseller' OR reseller_admin_id=$3)
		RETURNING id::text, username, display_name, enabled, expires_at, quota_bytes, used_bytes, created_at, updated_at`
	a, err := scanAccount(s.db.QueryRow(r.Context(), query,
		r.PathValue("id"), actor.Principal.Role, actor.Principal.ID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "account_not_found")
		} else {
			writeError(w, http.StatusInternalServerError, "account_disable_failed")
		}
		return
	}
	if previousEnabled {
		if syncErr := s.setXrayAccountEnabled(r, actor.Principal.ID, a.ID, false); syncErr != nil {
			_, rollbackErr := s.db.Exec(r.Context(), "UPDATE service_accounts SET enabled=TRUE,updated_at=now() WHERE id=$1", a.ID)
			if rollbackErr != nil {
				s.logger.Error("restore account after disable sync failure", "error", rollbackErr, "account_id", a.ID)
			}
			s.logger.Error("synchronize disabled Xray account", "error", syncErr, "account_id", a.ID)
			writeError(w, http.StatusBadGateway, "xray_account_sync_failed")
			return
		}
	}
	s.audit(r, actor.Principal.ID, "account.disabled", "service_account", a.ID, "success")
	writeJSON(w, http.StatusOK, map[string]any{"account": a})
}
