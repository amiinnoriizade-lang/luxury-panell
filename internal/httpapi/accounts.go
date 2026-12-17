package httpapi

import (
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
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	DisplayName *string    `json:"display_name"`
	Enabled     bool       `json:"enabled"`
	ExpiresAt   *time.Time `json:"expires_at"`
	QuotaBytes  *int64     `json:"quota_bytes"`
	UsedBytes   int64      `json:"used_bytes"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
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
		DisplayName *string    `json:"display_name"`
		Enabled     *bool      `json:"enabled"`
		ExpiresAt   *time.Time `json:"expires_at"`
		QuotaBytes  *int64     `json:"quota_bytes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.DisplayName == nil && req.Enabled == nil && req.ExpiresAt == nil && req.QuotaBytes == nil {
		writeError(w, http.StatusBadRequest, "no_account_fields")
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
	if req.ExpiresAt != nil && !req.ExpiresAt.After(time.Now()) {
		writeError(w, http.StatusBadRequest, "expiry_must_be_future")
		return
	}
	if req.QuotaBytes != nil && *req.QuotaBytes < 0 {
		writeError(w, http.StatusBadRequest, "invalid_quota")
		return
	}
	query := `UPDATE service_accounts SET
		display_name=COALESCE($1, display_name),
		enabled=COALESCE($2, enabled),
		expires_at=COALESCE($3, expires_at),
		quota_bytes=COALESCE($4, quota_bytes),
		updated_at=now()
		WHERE id=$5 AND ($6 <> 'reseller' OR reseller_admin_id=$7)
		AND ($4 IS NULL OR $4 >= used_bytes)
		RETURNING id::text, username, display_name, enabled, expires_at, quota_bytes, used_bytes, created_at, updated_at`
	a, err := scanAccount(s.db.QueryRow(r.Context(), query,
		req.DisplayName, req.Enabled, req.ExpiresAt, req.QuotaBytes,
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
			} else if exists && req.QuotaBytes != nil {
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
	s.audit(r, actor.Principal.ID, "account.renewed", "service_account", a.ID, "success")
	writeJSON(w, http.StatusOK, map[string]any{"account": a})
}

func (s *Server) disableAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, true)
	if !ok {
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
	s.audit(r, actor.Principal.ID, "account.disabled", "service_account", a.ID, "success")
	writeJSON(w, http.StatusOK, map[string]any{"account": a})
}
