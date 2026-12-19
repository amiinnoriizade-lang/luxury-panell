package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const sessionCookieName = "luxury_session"
const sessionLifetime = 12 * time.Hour

type principal struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type authResponse struct {
	Administrator principal `json:"administrator"`
	CSRFToken     string    `json:"csrf_token"`
}

func randomToken(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func hashPassword(password string) (string, error) {
	if len(password) == 0 {
		return "", fmt.Errorf("password cannot be empty")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	const memory = uint32(64 * 1024)
	const iterations = uint32(3)
	const parallelism = uint8(2)
	key := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, 32)
	return fmt.Sprintf("argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memory, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "argon2id" || parts[1] != "v=19" {
		return false
	}
	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[2], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false
	}
	if memory < 8*1024 || memory > 256*1024 || iterations < 1 || iterations > 10 || parallelism < 1 || parallelism > 8 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(salt) < 16 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(expected) != 32 {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	if s.setupToken == "" {
		writeError(w, http.StatusServiceUnavailable, "initial_setup_disabled")
		return
	}
	var req struct {
		SetupToken string `json:"setup_token"`
		Username   string `json:"username"`
		Password   string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.SetupToken == "" || subtle.ConstantTimeCompare([]byte(req.SetupToken), []byte(s.setupToken)) != 1 {
		writeError(w, http.StatusUnauthorized, "invalid_setup_token")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 1 || len(req.Username) > 128 || strings.ContainsAny(req.Username, "\r\n\x00") {
		writeError(w, http.StatusBadRequest, "invalid_username")
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "password_required")
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		writeError(w, 500, "password_hash_failed")
		return
	}
	id, err := randomUUID()
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(731942681)"); err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	var current int
	if err = tx.QueryRow(r.Context(), "SELECT count(*) FROM administrators").Scan(&current); err != nil || current != 0 {
		writeError(w, http.StatusConflict, "setup_already_completed")
		return
	}
	_, err = tx.Exec(r.Context(), "INSERT INTO administrators(id,username,password_hash,role) VALUES($1,$2,$3,'owner')", id, req.Username, hash)
	if err != nil {
		writeError(w, http.StatusConflict, "administrator_creation_failed")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	s.issueSession(w, r, principal{ID: id, Username: req.Username, Role: "owner"})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeError(w, 503, "database_unavailable")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	key := loginThrottleKey(r, req.Username)
	var locked bool
	if err := s.db.QueryRow(r.Context(), "SELECT COALESCE((SELECT locked_until > now() FROM login_throttles WHERE throttle_key=$1), FALSE)", key).Scan(&locked); err != nil && err.Error() != "no rows in result set" {
		s.logger.Error("check login throttle", "error", err)
		writeError(w, http.StatusServiceUnavailable, "authentication_temporarily_unavailable")
		return
	}
	if locked {
		w.Header().Set("Retry-After", "900")
		writeError(w, http.StatusTooManyRequests, "login_temporarily_locked")
		return
	}
	var p principal
	var hash string
	err := s.db.QueryRow(r.Context(), "SELECT id::text,username,role,password_hash FROM administrators WHERE username=$1 AND enabled=TRUE", strings.TrimSpace(req.Username)).Scan(&p.ID, &p.Username, &p.Role, &hash)
	if err != nil || !verifyPassword(hash, req.Password) {
		var attempts int
		throttleErr := s.db.QueryRow(r.Context(), `INSERT INTO login_throttles(throttle_key,failed_attempts,window_started_at)
			VALUES($1,1,now())
			ON CONFLICT(throttle_key) DO UPDATE SET
			failed_attempts=CASE WHEN login_throttles.window_started_at < now()-interval '15 minutes' THEN 1 ELSE login_throttles.failed_attempts+1 END,
			window_started_at=CASE WHEN login_throttles.window_started_at < now()-interval '15 minutes' THEN now() ELSE login_throttles.window_started_at END,
			locked_until=CASE WHEN (CASE WHEN login_throttles.window_started_at < now()-interval '15 minutes' THEN 1 ELSE login_throttles.failed_attempts+1 END) >= 5 THEN now()+interval '15 minutes' ELSE NULL END,
			updated_at=now() RETURNING failed_attempts`, key).Scan(&attempts)
		if throttleErr != nil {
			s.logger.Error("record failed login", "error", throttleErr)
			writeError(w, http.StatusServiceUnavailable, "authentication_temporarily_unavailable")
			return
		}
		if attempts >= 5 {
			w.Header().Set("Retry-After", "900")
			writeError(w, http.StatusTooManyRequests, "login_temporarily_locked")
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if _, err := s.db.Exec(r.Context(), "DELETE FROM login_throttles WHERE throttle_key=$1", key); err != nil {
		s.logger.Error("clear login throttle", "error", err)
	}
	s.issueSession(w, r, p)
}

func loginThrottleKey(r *http.Request, username string) string {
	remoteIP := r.RemoteAddr
	if host, _, err := net.SplitHostPort(remoteIP); err == nil {
		remoteIP = host
	}
	if proxyIP := net.ParseIP(remoteIP); proxyIP != nil && proxyIP.IsLoopback() {
		if clientIP := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); clientIP != nil {
			remoteIP = clientIP.String()
		}
	}
	identity := strings.ToLower(strings.TrimSpace(username)) + "\x00" + remoteIP
	sum := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(sum[:])
}

func (s *Server) cookiePath() string {
	if s.webPath == "" {
		return "/"
	}
	return s.webPath
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, p principal) {
	session, err := randomToken(32)
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	csrf, err := randomToken(32)
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	id, err := randomUUID()
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	expires := time.Now().UTC().Add(sessionLifetime)
	_, err = s.db.Exec(r.Context(), "INSERT INTO admin_sessions(id,administrator_id,token_hash,csrf_hash,expires_at) VALUES($1,$2,$3,$4,$5)", id, p.ID, tokenHash(session), tokenHash(csrf), expires)
	if err != nil {
		s.logger.Error("create admin session", "error", err)
		writeError(w, 500, "session_creation_failed")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: session, Path: s.cookiePath(), HttpOnly: true, Secure: s.secureCookies, SameSite: http.SameSiteStrictMode, Expires: expires, MaxAge: int(sessionLifetime.Seconds())})
	s.audit(r, p.ID, "admin.session_created", "session", id, "success")
	writeJSON(w, http.StatusOK, authResponse{Administrator: p, CSRFToken: csrf})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	cookie, _ := r.Cookie(sessionCookieName)
	if _, err := s.db.Exec(r.Context(), "DELETE FROM admin_sessions WHERE token_hash=$1", tokenHash(cookie.Value)); err != nil {
		s.logger.Error("revoke admin session during logout", "error", err)
		writeError(w, http.StatusInternalServerError, "logout_failed")
		return
	}
	s.audit(r, p.ID, "admin.session_revoked", "session", "", "success")
	http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: "", Path: s.cookiePath(), HttpOnly: true, Secure: s.secureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, 200, map[string]any{"administrator": p})
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, csrfRequired bool) (principal, bool) {
	if s.db == nil {
		writeError(w, 503, "database_unavailable")
		return principal{}, false
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		writeError(w, 401, "authentication_required")
		return principal{}, false
	}
	var p principal
	var csrfHash []byte
	err = s.db.QueryRow(r.Context(), `SELECT a.id::text,a.username,a.role,s.csrf_hash
		FROM admin_sessions s JOIN administrators a ON a.id=s.administrator_id
		WHERE s.token_hash=$1 AND s.expires_at>now() AND a.enabled=TRUE`, tokenHash(cookie.Value)).Scan(&p.ID, &p.Username, &p.Role, &csrfHash)
	if err != nil {
		writeError(w, 401, "invalid_session")
		return principal{}, false
	}
	if csrfRequired {
		provided := r.Header.Get("X-CSRF-Token")
		if provided == "" || subtle.ConstantTimeCompare(tokenHash(provided), csrfHash) != 1 {
			writeError(w, 403, "csrf_validation_failed")
			return principal{}, false
		}
	}
	_, _ = s.db.Exec(r.Context(), "UPDATE admin_sessions SET last_seen_at=now() WHERE token_hash=$1", tokenHash(cookie.Value))
	return p, true
}

func (s *Server) createAPIToken(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	if !roleAllows(p.Role, "api_tokens:write") {
		writeError(w, 403, "permission_denied")
		return
	}
	var req struct {
		Label         string   `json:"label"`
		ExpiresInDays int      `json:"expires_in_days"`
		Scopes        []string `json:"scopes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Label = strings.TrimSpace(req.Label)
	if req.Label == "" || len(req.Label) > 120 {
		writeError(w, 400, "invalid_label")
		return
	}
	if req.ExpiresInDays < 0 || req.ExpiresInDays > 3650 {
		writeError(w, 400, "invalid_expiry")
		return
	}
	raw, err := randomToken(32)
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	id, err := randomUUID()
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	scopes := req.Scopes
	if len(scopes) == 0 {
		scopes = []string{"panel:read"}
	}
	seenScopes := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if !validAPIScope(scope) {
			writeError(w, http.StatusBadRequest, "unsupported_scope")
			return
		}
		if !roleAllowsAPIScope(p.Role, scope) {
			writeError(w, http.StatusForbidden, "scope_not_allowed_for_role")
			return
		}
		if _, exists := seenScopes[scope]; exists {
			writeError(w, http.StatusBadRequest, "duplicate_scope")
			return
		}
		seenScopes[scope] = struct{}{}
	}
	var expires any
	if req.ExpiresInDays > 0 {
		expires = time.Now().UTC().Add(time.Duration(req.ExpiresInDays) * 24 * time.Hour)
	}
	_, err = s.db.Exec(r.Context(), "INSERT INTO api_tokens(id,administrator_id,label,token_hash,scopes,expires_at) VALUES($1,$2,$3,$4,$5,$6)", id, p.ID, req.Label, tokenHash(raw), scopes, expires)
	if err != nil {
		s.logger.Error("create API token", "error", err)
		writeError(w, 500, "token_creation_failed")
		return
	}
	s.audit(r, p.ID, "api_token.created", "api_token", id, "success")
	writeJSON(w, 201, map[string]any{"id": id, "label": req.Label, "token": raw, "scopes": scopes, "expires_at": expires, "warning": "Copy this token now. It will not be shown again."})
}

func (s *Server) listAPITokens(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT id::text,label,scopes,last_used_at,expires_at,revoked_at,created_at FROM api_tokens WHERE administrator_id=$1 ORDER BY created_at DESC`, p.ID)
	if err != nil {
		writeError(w, 500, "token_list_failed")
		return
	}
	defer rows.Close()
	type item struct {
		ID       string     `json:"id"`
		Label    string     `json:"label"`
		Scopes   []string   `json:"scopes"`
		LastUsed *time.Time `json:"last_used_at"`
		Expires  *time.Time `json:"expires_at"`
		Revoked  *time.Time `json:"revoked_at"`
		Created  time.Time  `json:"created_at"`
	}
	items := []item{}
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.ID, &v.Label, &v.Scopes, &v.LastUsed, &v.Expires, &v.Revoked, &v.Created); err != nil {
			writeError(w, 500, "token_list_failed")
			return
		}
		items = append(items, v)
	}
	writeJSON(w, 200, map[string]any{"tokens": items})
}

func (s *Server) revokeAPIToken(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	tag, err := s.db.Exec(r.Context(), "UPDATE api_tokens SET revoked_at=now() WHERE id=$1 AND administrator_id=$2 AND revoked_at IS NULL", id, p.ID)
	if err != nil {
		writeError(w, 400, "invalid_token_id")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, 404, "token_not_found")
		return
	}
	s.audit(r, p.ID, "api_token.revoked", "api_token", id, "success")
	w.WriteHeader(http.StatusNoContent)
}

func randomUUID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	hexed := hex.EncodeToString(raw)
	return hexed[:8] + "-" + hexed[8:12] + "-" + hexed[12:16] + "-" + hexed[16:20] + "-" + hexed[20:], nil
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	var currentHash string
	if err := s.db.QueryRow(r.Context(), "SELECT password_hash FROM administrators WHERE id=$1 AND enabled=TRUE", p.ID).Scan(&currentHash); err != nil {
		writeError(w, 500, "password_lookup_failed")
		return
	}
	if !verifyPassword(currentHash, req.CurrentPassword) {
		writeError(w, 401, "current_password_incorrect")
		return
	}
	newHash, err := hashPassword(req.NewPassword)
	if err != nil {
		writeError(w, 400, "invalid_new_password")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "UPDATE administrators SET password_hash=$1,updated_at=now() WHERE id=$2", newHash, p.ID); err != nil {
		writeError(w, 500, "password_update_failed")
		return
	}
	cookie, _ := r.Cookie(sessionCookieName)
	if _, err = tx.Exec(r.Context(), "DELETE FROM admin_sessions WHERE administrator_id=$1 AND token_hash<>$2", p.ID, tokenHash(cookie.Value)); err != nil {
		writeError(w, 500, "session_rotation_failed")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	s.audit(r, p.ID, "admin.password_changed", "administrator", p.ID, "success")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listAdministrators(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	if !roleAllows(p.Role, "administrators:list") {
		writeError(w, 403, "permission_denied")
		return
	}
	rows, err := s.db.Query(r.Context(), "SELECT id::text,username,role,enabled,created_at,updated_at FROM administrators ORDER BY created_at")
	if err != nil {
		writeError(w, 500, "administrator_list_failed")
		return
	}
	defer rows.Close()
	type item struct {
		ID       string    `json:"id"`
		Username string    `json:"username"`
		Role     string    `json:"role"`
		Enabled  bool      `json:"enabled"`
		Created  time.Time `json:"created_at"`
		Updated  time.Time `json:"updated_at"`
	}
	items := []item{}
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.ID, &v.Username, &v.Role, &v.Enabled, &v.Created, &v.Updated); err != nil {
			writeError(w, 500, "administrator_list_failed")
			return
		}
		items = append(items, v)
	}
	writeJSON(w, 200, map[string]any{"administrators": items})
}

func (s *Server) createAdministrator(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	if !roleAllows(p.Role, "administrators:write") {
		writeError(w, 403, "permission_denied")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 1 || len(req.Username) > 128 || strings.ContainsAny(req.Username, "\r\n\x00") {
		writeError(w, 400, "invalid_username")
		return
	}
	switch req.Role {
	case "admin", "reseller", "support", "read_only":
	default:
		writeError(w, 400, "invalid_role")
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		writeError(w, 400, "invalid_password")
		return
	}
	id, err := randomUUID()
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	_, err = s.db.Exec(r.Context(), "INSERT INTO administrators(id,username,password_hash,role) VALUES($1,$2,$3,$4)", id, req.Username, hash, req.Role)
	if err != nil {
		writeError(w, 409, "administrator_creation_failed")
		return
	}
	s.audit(r, p.ID, "admin.created", "administrator", id, "success")
	writeJSON(w, 201, map[string]any{"id": id, "username": req.Username, "role": req.Role})
}

func (s *Server) disableAdministrator(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	if !roleAllows(p.Role, "administrators:write") {
		writeError(w, 403, "permission_denied")
		return
	}
	id := r.PathValue("id")
	if id == p.ID {
		writeError(w, 400, "cannot_disable_self")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(731942682)"); err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	var targetRole string
	err = tx.QueryRow(r.Context(), "SELECT role FROM administrators WHERE id=$1 AND enabled=TRUE FOR UPDATE", id).Scan(&targetRole)
	if err != nil {
		writeError(w, 404, "administrator_not_found")
		return
	}
	if targetRole == "owner" {
		var owners int
		if err = tx.QueryRow(r.Context(), "SELECT count(*) FROM administrators WHERE role='owner' AND enabled=TRUE").Scan(&owners); err != nil {
			writeError(w, 500, "internal_error")
			return
		}
		if owners <= 1 {
			writeError(w, 409, "cannot_disable_last_owner")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), "UPDATE administrators SET enabled=FALSE,updated_at=now() WHERE id=$1", id); err != nil {
		writeError(w, 500, "administrator_disable_failed")
		return
	}
	if _, err = tx.Exec(r.Context(), "DELETE FROM admin_sessions WHERE administrator_id=$1", id); err != nil {
		writeError(w, 500, "administrator_disable_failed")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	s.audit(r, p.ID, "admin.disabled", "administrator", id, "success")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) audit(r *http.Request, actor, action, resourceType, resourceID, outcome string) {
	_, err := s.db.Exec(r.Context(), "INSERT INTO audit_events(actor_admin_id,action,resource_type,resource_id,outcome,details) VALUES($1,$2,$3,$4,$5,'{}'::jsonb)", actor, action, resourceType, resourceID, outcome)
	if err != nil {
		s.logger.Error("write audit event", "action", action, "error", err)
	}
}

type bearerIdentity struct {
	Administrator principal `json:"administrator"`
	TokenID       string    `json:"token_id"`
	Label         string    `json:"label"`
	Scopes        []string  `json:"scopes"`
}

var supportedAPIScopes = map[string]struct{}{
	"panel:read": {}, "nodes:read": {}, "nodes:write": {},
	"accounts:read": {}, "accounts:write": {},
	"protocols:read": {}, "protocols:write": {},
}

func validAPIScope(scope string) bool {
	_, ok := supportedAPIScopes[scope]
	return ok
}

func hasAPIScope(scopes []string, required string) bool {
	for _, scope := range scopes {
		if scope == required {
			return true
		}
	}
	return false
}

func (s *Server) authenticateBearer(w http.ResponseWriter, r *http.Request, requiredScope string) (bearerIdentity, bool) {
	if s.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable")
		return bearerIdentity{}, false
	}
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		writeError(w, http.StatusUnauthorized, "bearer_token_required")
		return bearerIdentity{}, false
	}
	raw := parts[1]
	var identity bearerIdentity
	err := s.db.QueryRow(r.Context(), `SELECT a.id::text,a.username,a.role,t.id::text,t.label,t.scopes
		FROM api_tokens t JOIN administrators a ON a.id=t.administrator_id
		WHERE t.token_hash=$1 AND t.revoked_at IS NULL
		AND (t.expires_at IS NULL OR t.expires_at>now()) AND a.enabled=TRUE`, tokenHash(raw)).Scan(
		&identity.Administrator.ID, &identity.Administrator.Username, &identity.Administrator.Role,
		&identity.TokenID, &identity.Label, &identity.Scopes)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_bearer_token")
		return bearerIdentity{}, false
	}
	if !hasAPIScope(identity.Scopes, requiredScope) || !roleAllowsAPIScope(identity.Administrator.Role, requiredScope) {
		writeError(w, http.StatusForbidden, "api_scope_required")
		return bearerIdentity{}, false
	}
	if _, err = s.db.Exec(r.Context(), "UPDATE api_tokens SET last_used_at=now() WHERE id=$1", identity.TokenID); err != nil {
		s.logger.Error("update API token last-used time", "error", err)
		writeError(w, http.StatusInternalServerError, "token_usage_update_failed")
		return bearerIdentity{}, false
	}
	return identity, true
}

func (s *Server) inspectBearerToken(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.authenticateBearer(w, r, "panel:read")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, identity)
}

func (s *Server) refreshCSRFToken(w http.ResponseWriter, r *http.Request) {
	_, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	csrf, err := randomToken(32)
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE admin_sessions SET csrf_hash=$1 WHERE token_hash=$2 AND expires_at>now()", tokenHash(csrf), tokenHash(cookie.Value))
	if err != nil || tag.RowsAffected() != 1 {
		writeError(w, 401, "invalid_session")
		return
	}
	writeJSON(w, 200, map[string]string{"csrf_token": csrf})
}
