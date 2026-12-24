package httpapi

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
)

const xrayAccountSecretType = "xray_account"

type xrayAccountBindingDTO struct {
	AccountID   string `json:"account_id"`
	InboundID   string `json:"inbound_id"`
	ClientEmail string `json:"client_email"`
	Enabled     bool   `json:"enabled"`
	CreatedAt   string `json:"created_at"`
}

func xrayAccountEmail(accountID string) string {
	return "account-" + strings.ReplaceAll(accountID, "-", "") + "@luxury.local"
}

func xrayClientHash(clientID string) []byte {
	sum := sha256.Sum256([]byte(strings.ToLower(clientID)))
	return sum[:]
}

func (s *Server) bindXrayAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, true)
	if !ok {
		return
	}
	if s.db == nil || s.secrets == nil || s.xray == nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_unavailable")
		return
	}
	var req struct {
		InboundID string `json:"inbound_id"`
		Flow      string `json:"flow"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.InboundID = strings.TrimSpace(req.InboundID)
	req.Flow = strings.TrimSpace(req.Flow)
	if req.InboundID == "" || (req.Flow != "" && req.Flow != "xtls-rprx-vision") {
		writeError(w, http.StatusBadRequest, "invalid_xray_binding")
		return
	}

	unlock, err := s.lockXray(r)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_busy")
		return
	}
	defer unlock()

	accountID := r.PathValue("id")
	var accountEnabled bool
	var expiresAt *time.Time
	err = s.db.QueryRow(r.Context(), `SELECT enabled,expires_at FROM service_accounts
		WHERE id=$1 AND ($2 <> 'reseller' OR reseller_admin_id=$3)`,
		accountID, actor.Principal.Role, actor.Principal.ID).Scan(&accountEnabled, &expiresAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "account_not_found")
		return
	}
	if !accountEnabled || (expiresAt != nil && !expiresAt.After(time.Now())) {
		writeError(w, http.StatusConflict, "account_not_active")
		return
	}

	var tag, transport string
	err = s.db.QueryRow(r.Context(), "SELECT tag,transport FROM xray_inbounds WHERE id=$1 AND enabled=TRUE", req.InboundID).Scan(&tag, &transport)
	if err != nil {
		writeError(w, http.StatusNotFound, "xray_inbound_not_found")
		return
	}
	if req.Flow == "xtls-rprx-vision" && transport != string(xray.TransportRaw) {
		writeError(w, http.StatusBadRequest, "xray_flow_requires_raw_transport")
		return
	}
	var exists bool
	if err = s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM xray_account_bindings WHERE account_id=$1)", accountID).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "xray_binding_check_failed")
		return
	}
	if exists {
		writeError(w, http.StatusConflict, "account_already_bound")
		return
	}

	clientID, err := randomUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	email := xrayAccountEmail(accountID)
	oldConfig, err := s.secrets.Get(r.Context(), "xray_inbound", req.InboundID, "config")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_secret_missing")
		return
	}
	updatedConfig, _, err := changeXrayClients(oldConfig, tag, &xrayClientDTO{ID: clientID, Email: email, Flow: req.Flow}, "")
	if err != nil {
		writeError(w, http.StatusConflict, "xray_client_conflict")
		return
	}

	_, err = s.db.Exec(r.Context(), `INSERT INTO xray_account_bindings(account_id,inbound_id,client_id_hash,client_email)
		VALUES($1,$2,$3,$4)`, accountID, req.InboundID, xrayClientHash(clientID), email)
	if err != nil {
		writeError(w, http.StatusConflict, "xray_binding_conflict")
		return
	}
	// Seed accounting from the current Xray counters. This prevents a rebind
	// from charging traffic accumulated before the new binding was created.
	totals, err := s.xray.UserTrafficTotals(r.Context())
	if err != nil {
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_account_bindings WHERE account_id=$1", accountID)
		writeError(w, http.StatusBadGateway, "xray_traffic_baseline_unavailable")
		return
	}
	baseline := totals[email]
	if _, err = s.db.Exec(r.Context(), `INSERT INTO xray_traffic_counters(account_id,upload_bytes,download_bytes)
		VALUES($1,$2,$3)`, accountID, baseline.UploadBytes, baseline.DownloadBytes); err != nil {
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_account_bindings WHERE account_id=$1", accountID)
		writeError(w, http.StatusInternalServerError, "xray_traffic_baseline_failed")
		return
	}
	rollbackBinding := func() {
		if _, cleanupErr := s.db.Exec(r.Context(), "DELETE FROM xray_account_bindings WHERE account_id=$1", accountID); cleanupErr != nil {
			s.logger.Error("rollback Xray account binding", "error", cleanupErr, "account_id", accountID)
		}
		if _, cleanupErr := s.db.Exec(r.Context(), "DELETE FROM xray_traffic_counters WHERE account_id=$1", accountID); cleanupErr != nil {
			s.logger.Error("rollback Xray traffic baseline", "error", cleanupErr, "account_id", accountID)
		}
		for _, field := range []string{"client_id", "client_config"} {
			if _, cleanupErr := s.secrets.Delete(r.Context(), xrayAccountSecretType, accountID, field); cleanupErr != nil {
				s.logger.Error("rollback Xray account credential", "error", cleanupErr, "account_id", accountID)
			}
		}
		if restoreErr := s.secrets.Put(r.Context(), &actor.Principal.ID, "xray_inbound", req.InboundID, "config", oldConfig); restoreErr != nil {
			s.logger.Error("restore Xray inbound config after binding failure", "error", restoreErr, "inbound_id", req.InboundID)
		}
	}
	if err = s.secrets.Put(r.Context(), &actor.Principal.ID, xrayAccountSecretType, accountID, "client_id", []byte(clientID)); err != nil {
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_account_bindings WHERE account_id=$1", accountID)
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_traffic_counters WHERE account_id=$1", accountID)
		writeError(w, http.StatusInternalServerError, "xray_credential_store_failed")
		return
	}
	clientConfig, marshalErr := json.Marshal(xrayClientDTO{ID: clientID, Email: email, Flow: req.Flow})
	if marshalErr != nil || s.secrets.Put(r.Context(), &actor.Principal.ID, xrayAccountSecretType, accountID, "client_config", clientConfig) != nil {
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_account_bindings WHERE account_id=$1", accountID)
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_traffic_counters WHERE account_id=$1", accountID)
		_, _ = s.secrets.Delete(r.Context(), xrayAccountSecretType, accountID, "client_id")
		writeError(w, http.StatusInternalServerError, "xray_client_config_store_failed")
		return
	}
	if err = s.secrets.Put(r.Context(), &actor.Principal.ID, "xray_inbound", req.InboundID, "config", updatedConfig); err != nil {
		rollbackBinding()
		writeError(w, http.StatusInternalServerError, "xray_client_store_failed")
		return
	}
	if err = s.xray.AddVLESSClient(r.Context(), tag, email, clientID, req.Flow); err != nil {
		rollbackBinding()
		if reconcileErr := s.xray.RemoveClient(r.Context(), tag, email); reconcileErr != nil {
			s.logger.Error("reconcile Xray client after bind failure", "error", reconcileErr, "account_id", accountID)
		}
		writeError(w, http.StatusBadGateway, "xray_client_apply_failed")
		return
	}
	s.audit(r, actor.Principal.ID, "xray.account.bound", "service_account", accountID, "success")
	writeJSON(w, http.StatusCreated, map[string]any{
		"binding":   xrayAccountBindingDTO{AccountID: accountID, InboundID: req.InboundID, ClientEmail: email, Enabled: true},
		"client_id": clientID,
	})
}

func (s *Server) getXrayAccountBinding(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, false)
	if !ok {
		return
	}
	if s.db == nil || s.secrets == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	accountID := r.PathValue("id")
	var binding xrayAccountBindingDTO
	err := s.db.QueryRow(r.Context(), `SELECT b.account_id::text,b.inbound_id::text,b.client_email,b.enabled,b.created_at::text
		FROM xray_account_bindings b JOIN service_accounts a ON a.id=b.account_id
		WHERE b.account_id=$1 AND ($2 <> 'reseller' OR a.reseller_admin_id=$3)`,
		accountID, actor.Principal.Role, actor.Principal.ID).Scan(&binding.AccountID, &binding.InboundID, &binding.ClientEmail, &binding.Enabled, &binding.CreatedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "xray_binding_not_found")
		return
	}
	clientID, err := s.secrets.Get(r.Context(), xrayAccountSecretType, accountID, "client_id")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_credential_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"binding": binding, "client_id": string(clientID)})
}

func (s *Server) unbindXrayAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.accountAuthorization(w, r, true)
	if !ok {
		return
	}
	if s.db == nil || s.secrets == nil || s.xray == nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_unavailable")
		return
	}
	unlock, err := s.lockXray(r)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_busy")
		return
	}
	defer unlock()

	accountID := r.PathValue("id")
	var inboundID, email string
	err = s.db.QueryRow(r.Context(), `SELECT b.inbound_id::text,b.client_email FROM xray_account_bindings b
		JOIN service_accounts a ON a.id=b.account_id
		WHERE b.account_id=$1 AND ($2 <> 'reseller' OR a.reseller_admin_id=$3)`,
		accountID, actor.Principal.Role, actor.Principal.ID).Scan(&inboundID, &email)
	if err != nil {
		writeError(w, http.StatusNotFound, "xray_binding_not_found")
		return
	}
	var tag string
	if err = s.db.QueryRow(r.Context(), "SELECT tag FROM xray_inbounds WHERE id=$1", inboundID).Scan(&tag); err != nil {
		writeError(w, http.StatusConflict, "xray_inbound_missing")
		return
	}
	oldConfig, err := s.secrets.Get(r.Context(), "xray_inbound", inboundID, "config")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_secret_missing")
		return
	}
	clientID, err := s.secrets.Get(r.Context(), xrayAccountSecretType, accountID, "client_id")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_credential_unavailable")
		return
	}
	savedClient, err := extractXrayClientRaw(oldConfig, tag, string(clientID))
	if err != nil {
		writeError(w, http.StatusConflict, "xray_client_missing")
		return
	}
	var client xrayClientDTO
	if err := json.Unmarshal(savedClient, &client); err != nil {
		writeError(w, http.StatusInternalServerError, "xray_client_config_invalid")
		return
	}
	updatedConfig, _, err := changeXrayClients(oldConfig, tag, nil, string(clientID))
	if err != nil {
		writeError(w, http.StatusConflict, "xray_client_missing")
		return
	}
	if err = s.secrets.Put(r.Context(), &actor.Principal.ID, "xray_inbound", inboundID, "config", updatedConfig); err != nil {
		writeError(w, http.StatusInternalServerError, "xray_client_store_failed")
		return
	}
	if _, err = s.db.Exec(r.Context(), "DELETE FROM xray_account_bindings WHERE account_id=$1", accountID); err != nil {
		_ = s.secrets.Put(r.Context(), &actor.Principal.ID, "xray_inbound", inboundID, "config", oldConfig)
		writeError(w, http.StatusInternalServerError, "xray_binding_delete_failed")
		return
	}
	if err = s.xray.RemoveClient(r.Context(), tag, email); err != nil {
		_, restoreErr := s.db.Exec(r.Context(), `INSERT INTO xray_account_bindings(account_id,inbound_id,client_id_hash,client_email)
			VALUES($1,$2,$3,$4)`, accountID, inboundID, xrayClientHash(string(clientID)), email)
		configErr := s.secrets.Put(r.Context(), &actor.Principal.ID, "xray_inbound", inboundID, "config", oldConfig)
		if restoreErr != nil || configErr != nil {
			s.logger.Error("restore Xray binding after HandlerService failure", "database_error", restoreErr, "config_error", configErr, "account_id", accountID)
		}
		// If Xray applied the removal but the RPC response was lost, restore it.
		if reconcileErr := s.xray.AddVLESSClient(r.Context(), tag, email, string(clientID), client.Flow); reconcileErr != nil {
			s.logger.Error("reconcile Xray client after unbind failure", "error", reconcileErr, "account_id", accountID)
		}
		writeError(w, http.StatusBadGateway, "xray_client_remove_failed")
		return
	}
	if _, err = s.db.Exec(r.Context(), "DELETE FROM xray_traffic_counters WHERE account_id=$1", accountID); err != nil {
		s.logger.Error("delete detached Xray traffic baseline", "error", err, "account_id", accountID)
	}
	for _, field := range []string{"client_id", "client_config"} {
		if _, err = s.secrets.Delete(r.Context(), xrayAccountSecretType, accountID, field); err != nil {
			s.logger.Error("delete detached Xray credential", "error", err, "account_id", accountID)
		}
	}
	s.audit(r, actor.Principal.ID, "xray.account.unbound", "service_account", accountID, "success")
	w.WriteHeader(http.StatusNoContent)
}
