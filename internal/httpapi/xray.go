package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
)

var xrayClientIDPattern = regexp.MustCompile("(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

type xrayClientDTO struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Flow  string `json:"flow,omitempty"`
}

type xrayInboundDTO struct {
	ID        string          `json:"id"`
	Tag       string          `json:"tag"`
	Port      int             `json:"port"`
	Transport string          `json:"transport"`
	Security  string          `json:"security"`
	Enabled   bool            `json:"enabled"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
	Clients   []xrayClientDTO `json:"clients"`
}

func (s *Server) xrayAuthorization(w http.ResponseWriter, r *http.Request, write bool) (principal, bool) {
	scope := "protocols:read"
	if write {
		scope = "protocols:write"
	}
	if len(r.Header.Values("Authorization")) > 0 {
		identity, ok := s.authenticateBearer(w, r, scope)
		if !ok {
			return principal{}, false
		}
		if identity.Administrator.Role != "owner" && identity.Administrator.Role != "admin" {
			writeError(w, http.StatusForbidden, "permission_denied")
			return principal{}, false
		}
		return identity.Administrator, true
	}
	actor, ok := s.authenticate(w, r, write)
	if !ok {
		return principal{}, false
	}
	if actor.Role != "owner" && actor.Role != "admin" {
		writeError(w, http.StatusForbidden, "permission_denied")
		return principal{}, false
	}
	return actor, true
}

func (s *Server) listXrayInbounds(w http.ResponseWriter, r *http.Request) {
	_, ok := s.xrayAuthorization(w, r, false)
	if !ok {
		return
	}
	if s.db == nil || s.secrets == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT id::text,tag,port,transport,security,enabled,created_at,updated_at
		FROM xray_inbounds ORDER BY created_at DESC LIMIT 500`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_list_failed")
		return
	}
	items := make([]xrayInboundDTO, 0)
	for rows.Next() {
		var item xrayInboundDTO
		if err := rows.Scan(&item.ID, &item.Tag, &item.Port, &item.Transport, &item.Security, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "xray_inbound_list_failed")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, "xray_inbound_list_failed")
		return
	}
	rows.Close()
	for index := range items {
		secret, secretErr := s.secrets.Get(r.Context(), "xray_inbound", items[index].ID, "config")
		if secretErr != nil {
			writeError(w, http.StatusInternalServerError, "xray_inbound_secret_missing")
			return
		}
		items[index].Clients, secretErr = extractXrayClients(secret, items[index].Tag)
		if secretErr != nil {
			writeError(w, http.StatusInternalServerError, "xray_inbound_config_invalid")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"inbounds": items})
}

func (s *Server) createXrayInbound(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.xrayAuthorization(w, r, true)
	if !ok {
		return
	}
	if s.db == nil || s.secrets == nil || s.xray == nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_unavailable")
		return
	}
	var req struct {
		Tag         string        `json:"tag"`
		Listen      string        `json:"listen"`
		Port        int           `json:"port"`
		Security    string        `json:"security"`
		Transport   string        `json:"transport"`
		Path        string        `json:"path"`
		Host        string        `json:"host"`
		ServiceName string        `json:"service_name"`
		Clients     []xray.Client `json:"clients"`
		Certificate string        `json:"certificate"`
		PrivateKey  string        `json:"private_key"`
		RealityDest string        `json:"reality_dest"`
		ServerNames []string      `json:"server_names"`
		RealityKey  string        `json:"reality_key"`
		ShortIDs    []string      `json:"short_ids"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	in := xray.Inbound{
		Tag: req.Tag, Listen: req.Listen, Port: req.Port, Security: xray.Security(req.Security),
		Transport: xray.Transport(req.Transport), Path: req.Path, Host: req.Host, ServiceName: req.ServiceName,
		Clients: req.Clients, Certificate: req.Certificate, PrivateKey: req.PrivateKey,
		RealityDest: req.RealityDest, ServerNames: req.ServerNames, RealityKey: req.RealityKey, ShortIDs: req.ShortIDs,
	}
	if in.Transport == "" {
		in.Transport = xray.TransportRaw
	}
	config, err := xray.BuildConfig(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_xray_inbound")
		return
	}
	id, err := randomUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	unlock, err := s.lockXray(r)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_busy")
		return
	}
	defer unlock()
	_, err = s.db.Exec(r.Context(), `INSERT INTO xray_inbounds(id,tag,port,transport,security)
		VALUES($1,$2,$3,$4,$5)`, id, in.Tag, in.Port, in.Transport, in.Security)
	if err != nil {
		writeError(w, http.StatusConflict, "xray_inbound_conflict")
		return
	}
	if err = s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", config); err != nil {
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_inbounds WHERE id=$1", id)
		writeError(w, http.StatusInternalServerError, "xray_inbound_secret_store_failed")
		return
	}
	if err = s.applyStoredXrayConfig(r); err != nil {
		_, _ = s.db.Exec(r.Context(), "DELETE FROM xray_inbounds WHERE id=$1", id)
		if _, cleanupErr := s.secrets.Delete(r.Context(), "xray_inbound", id, "config"); cleanupErr != nil {
			s.logger.Error("remove failed Xray inbound secret", "error", cleanupErr, "inbound_id", id)
		}
		writeError(w, http.StatusBadGateway, "xray_apply_failed")
		return
	}
	s.audit(r, actor.ID, "xray.inbound.created", "xray_inbound", id, "success")
	var item xrayInboundDTO
	err = s.db.QueryRow(r.Context(), `SELECT id::text,tag,port,transport,security,enabled,created_at,updated_at
		FROM xray_inbounds WHERE id=$1`, id).Scan(&item.ID, &item.Tag, &item.Port, &item.Transport, &item.Security, &item.Enabled, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_readback_failed")
		return
	}
	item.Clients = make([]xrayClientDTO, 0, len(in.Clients))
	for _, client := range in.Clients {
		item.Clients = append(item.Clients, xrayClientDTO{ID: client.ID, Email: client.Email, Flow: client.Flow})
	}
	writeJSON(w, http.StatusCreated, map[string]any{"inbound": item})
}

func (s *Server) deleteXrayInbound(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.xrayAuthorization(w, r, true)
	if !ok {
		return
	}
	if s.db == nil || s.secrets == nil || s.xray == nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_unavailable")
		return
	}
	id := r.PathValue("id")
	unlock, err := s.lockXray(r)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_busy")
		return
	}
	defer unlock()
	var previous xrayInboundDTO
	err = s.db.QueryRow(r.Context(), `SELECT id::text,tag,port,transport,security,enabled,created_at,updated_at
		FROM xray_inbounds WHERE id=$1`, id).Scan(&previous.ID, &previous.Tag, &previous.Port, &previous.Transport, &previous.Security, &previous.Enabled, &previous.CreatedAt, &previous.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "xray_inbound_not_found")
		return
	}
	secret, err := s.secrets.Get(r.Context(), "xray_inbound", id, "config")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_secret_missing")
		return
	}
	if _, err = s.db.Exec(r.Context(), "DELETE FROM xray_inbounds WHERE id=$1", id); err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_delete_failed")
		return
	}
	if _, err = s.secrets.Delete(r.Context(), "xray_inbound", id, "config"); err != nil {
		_, restoreErr := s.db.Exec(r.Context(), `INSERT INTO xray_inbounds(id,tag,port,transport,security,enabled,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, previous.ID, previous.Tag, previous.Port, previous.Transport, previous.Security, previous.Enabled, previous.CreatedAt, previous.UpdatedAt)
		if restoreErr != nil {
			s.logger.Error("restore Xray inbound after secret deletion failure", "error", restoreErr, "inbound_id", id)
		}
		writeError(w, http.StatusInternalServerError, "xray_inbound_secret_delete_failed")
		return
	}
	if err = s.applyStoredXrayConfig(r); err != nil {
		_, restoreErr := s.db.Exec(r.Context(), `INSERT INTO xray_inbounds(id,tag,port,transport,security,enabled,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, previous.ID, previous.Tag, previous.Port, previous.Transport, previous.Security, previous.Enabled, previous.CreatedAt, previous.UpdatedAt)
		secretErr := s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", secret)
		if restoreErr != nil || secretErr != nil {
			s.logger.Error("restore Xray inbound after failed apply", "database_error", restoreErr, "secret_error", secretErr)
		}
		writeError(w, http.StatusBadGateway, "xray_apply_failed")
		return
	}
	s.audit(r, actor.ID, "xray.inbound.deleted", "xray_inbound", id, "success")
	w.WriteHeader(http.StatusNoContent)
}

func xrayManagementAPIOutbound() json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"tag":%q,"protocol":"freedom","settings":{}}`, xray.ManagementAPITag))
}

func (s *Server) applyStoredXrayConfig(r *http.Request) error {
	rows, err := s.db.Query(r.Context(), "SELECT id::text FROM xray_inbounds WHERE enabled=TRUE ORDER BY created_at,id")
	if err != nil {
		return fmt.Errorf("list Xray inbounds: %w", err)
	}
	defer rows.Close()
	inbounds := make([]json.RawMessage, 0)
	outbounds := []json.RawMessage{
		xrayManagementAPIOutbound(),
		json.RawMessage(`{"tag":"direct","protocol":"freedom","settings":{}}`),
		json.RawMessage(`{"tag":"blocked","protocol":"blackhole","settings":{}}`),
	}
	logConfig := json.RawMessage(`{"loglevel":"warning"}`)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		secret, err := s.secrets.Get(r.Context(), "xray_inbound", id, "config")
		if err != nil {
			return fmt.Errorf("load Xray inbound %s: %w", id, err)
		}
		var part struct {
			Log      json.RawMessage   `json:"log"`
			Inbounds []json.RawMessage `json:"inbounds"`
		}
		if err := json.Unmarshal(secret, &part); err != nil {
			return fmt.Errorf("decode Xray inbound %s: %w", id, err)
		}
		if len(part.Log) > 0 {
			logConfig = part.Log
		}
		inbounds = append(inbounds, part.Inbounds...)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Xray's management API is exposed only on loopback. It needs both an
	// API listener and a dedicated dokodemo-door inbound routed to the API
	// outbound; configuring the API service alone does not make it reachable.
	// The stats policy enables online-session signals and per-user counters.
	apiConfig := json.RawMessage(fmt.Sprintf(`{"tag":%q,"services":["HandlerService","StatsService"]}`, xray.ManagementAPITag))
	statsConfig := json.RawMessage(`{}`)
	policyConfig := json.RawMessage(`{"levels":{"0":{"statsUserOnline":true,"statsUserUplink":true,"statsUserDownlink":true}}}`)
	apiInbound := json.RawMessage(fmt.Sprintf(
		`{"tag":%q,"listen":"127.0.0.1","port":%d,"protocol":"dokodemo-door","settings":{"address":"127.0.0.1","port":%d,"network":"tcp"}}`,
		xray.ManagementAPITag, xray.ManagementAPIPort, xray.ManagementAPIPort,
	))
	routingConfig := json.RawMessage(fmt.Sprintf(
		`{"rules":[{"type":"field","inboundTag":[%q],"outboundTag":%q}]}`,
		xray.ManagementAPITag, xray.ManagementAPITag,
	))
	allInbounds := append([]json.RawMessage{apiInbound}, inbounds...)
	allOutbounds := outbounds
	combined, err := json.Marshal(struct {
		Log       json.RawMessage   `json:"log"`
		API       json.RawMessage   `json:"api"`
		Stats     json.RawMessage   `json:"stats"`
		Policy    json.RawMessage   `json:"policy"`
		Routing   json.RawMessage   `json:"routing"`
		Inbounds  []json.RawMessage `json:"inbounds"`
		Outbounds []json.RawMessage `json:"outbounds"`
	}{Log: logConfig, API: apiConfig, Stats: statsConfig, Policy: policyConfig, Routing: routingConfig, Inbounds: allInbounds, Outbounds: allOutbounds})
	if err != nil {
		return err
	}
	if err := s.xray.Apply(r.Context(), combined); err != nil {
		return fmt.Errorf("apply Xray configuration: %w", err)
	}
	return nil
}

func (s *Server) lockXray(r *http.Request) (func(), error) {
	conn, err := s.db.Acquire(r.Context())
	if err != nil {
		return nil, fmt.Errorf("acquire Xray configuration lock: %w", err)
	}
	if _, err = conn.Exec(r.Context(), "SELECT pg_advisory_lock(731942683)"); err != nil {
		conn.Release()
		return nil, fmt.Errorf("lock Xray configuration: %w", err)
	}
	return func() {
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock(731942683)")
		conn.Release()
	}, nil
}

func extractXrayClients(config []byte, tag string) ([]xrayClientDTO, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(config, &root); err != nil {
		return nil, err
	}
	var inbounds []map[string]json.RawMessage
	if err := json.Unmarshal(root["inbounds"], &inbounds); err != nil {
		return nil, err
	}
	for _, inbound := range inbounds {
		var inboundTag string
		if err := json.Unmarshal(inbound["tag"], &inboundTag); err != nil {
			return nil, err
		}
		if inboundTag != tag {
			continue
		}
		var settings map[string]json.RawMessage
		if err := json.Unmarshal(inbound["settings"], &settings); err != nil {
			return nil, err
		}
		clients := make([]xrayClientDTO, 0)
		if len(settings["clients"]) == 0 {
			return clients, nil
		}
		if err := json.Unmarshal(settings["clients"], &clients); err != nil {
			return nil, err
		}
		return clients, nil
	}
	return nil, fmt.Errorf("inbound %q is absent from stored Xray config", tag)
}

func changeXrayClients(config []byte, tag string, add *xrayClientDTO, removeID string) ([]byte, []xrayClientDTO, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(config, &root); err != nil {
		return nil, nil, err
	}
	var inbounds []map[string]json.RawMessage
	if err := json.Unmarshal(root["inbounds"], &inbounds); err != nil {
		return nil, nil, err
	}
	for _, inbound := range inbounds {
		var inboundTag string
		if err := json.Unmarshal(inbound["tag"], &inboundTag); err != nil {
			return nil, nil, err
		}
		if inboundTag != tag {
			continue
		}
		var settings map[string]json.RawMessage
		if err := json.Unmarshal(inbound["settings"], &settings); err != nil {
			return nil, nil, err
		}
		clients := make([]map[string]json.RawMessage, 0)
		if len(settings["clients"]) > 0 {
			if err := json.Unmarshal(settings["clients"], &clients); err != nil {
				return nil, nil, err
			}
		}
		if add != nil {
			for _, existing := range clients {
				current, err := decodeXrayClient(existing)
				if err != nil {
					return nil, nil, err
				}
				if strings.EqualFold(current.ID, add.ID) || strings.EqualFold(current.Email, add.Email) {
					return nil, nil, fmt.Errorf("client identifier or email already exists")
				}
			}
			encoded, err := json.Marshal(add)
			if err != nil {
				return nil, nil, err
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &raw); err != nil {
				return nil, nil, err
			}
			clients = append(clients, raw)
		} else {
			found := false
			remaining := make([]map[string]json.RawMessage, 0, len(clients))
			for _, existing := range clients {
				current, err := decodeXrayClient(existing)
				if err != nil {
					return nil, nil, err
				}
				if strings.EqualFold(current.ID, removeID) {
					found = true
					continue
				}
				remaining = append(remaining, existing)
			}
			if !found {
				return nil, nil, fmt.Errorf("client not found")
			}
			clients = remaining
		}
		encodedClients, err := json.Marshal(clients)
		if err != nil {
			return nil, nil, err
		}
		settings["clients"] = encodedClients
		encodedSettings, err := json.Marshal(settings)
		if err != nil {
			return nil, nil, err
		}
		inbound["settings"] = encodedSettings
		encodedInbounds, err := json.Marshal(inbounds)
		if err != nil {
			return nil, nil, err
		}
		root["inbounds"] = encodedInbounds
		updated, err := json.Marshal(root)
		if err != nil {
			return nil, nil, err
		}
		result := make([]xrayClientDTO, 0, len(clients))
		for _, raw := range clients {
			encoded, err := json.Marshal(raw)
			if err != nil {
				return nil, nil, err
			}
			var client xrayClientDTO
			if err := json.Unmarshal(encoded, &client); err != nil {
				return nil, nil, err
			}
			result = append(result, client)
		}
		return updated, result, nil
	}
	return nil, nil, fmt.Errorf("inbound not found in stored config")
}

func decodeXrayClient(raw map[string]json.RawMessage) (xrayClientDTO, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return xrayClientDTO{}, err
	}
	var client xrayClientDTO
	if err := json.Unmarshal(encoded, &client); err != nil {
		return xrayClientDTO{}, err
	}
	return client, nil
}

func (s *Server) addXrayClient(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.xrayAuthorization(w, r, true)
	if !ok {
		return
	}
	if s.db == nil || s.secrets == nil || s.xray == nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_unavailable")
		return
	}
	var req xrayClientDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Email = strings.TrimSpace(req.Email)
	if !xrayClientIDPattern.MatchString(req.ID) || req.Email == "" || len(req.Email) > 128 || strings.ContainsAny(req.Email, "\r\n\x00") || (req.Flow != "" && req.Flow != "xtls-rprx-vision") {
		writeError(w, http.StatusBadRequest, "invalid_xray_client")
		return
	}
	unlock, err := s.lockXray(r)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "xray_management_busy")
		return
	}
	defer unlock()
	id := r.PathValue("id")
	var tag, transport string
	if err = s.db.QueryRow(r.Context(), "SELECT tag,transport FROM xray_inbounds WHERE id=$1", id).Scan(&tag, &transport); err != nil {
		writeError(w, http.StatusNotFound, "xray_inbound_not_found")
		return
	}
	if req.Flow == "xtls-rprx-vision" && transport != "raw" {
		writeError(w, http.StatusBadRequest, "xray_flow_requires_raw_transport")
		return
	}
	oldConfig, err := s.secrets.Get(r.Context(), "xray_inbound", id, "config")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_secret_missing")
		return
	}
	updated, clients, err := changeXrayClients(oldConfig, tag, &req, "")
	if err != nil {
		writeError(w, http.StatusConflict, "xray_client_conflict")
		return
	}
	if err = s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", updated); err != nil {
		writeError(w, http.StatusInternalServerError, "xray_client_store_failed")
		return
	}
	if err = s.xray.AddVLESSClient(r.Context(), tag, req.Email, req.ID, req.Flow); err != nil {
		if restoreErr := s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", oldConfig); restoreErr != nil {
			s.logger.Error("restore Xray client config after HandlerService failure", "error", restoreErr, "inbound_id", id)
		}
		// Reconcile an RPC that may have succeeded before its response was lost.
		if reconcileErr := s.xray.RemoveClient(r.Context(), tag, req.Email); reconcileErr != nil {
			s.logger.Error("reconcile Xray client after add failure", "error", reconcileErr, "inbound_id", id)
		}
		writeError(w, http.StatusBadGateway, "xray_client_apply_failed")
		return
	}
	s.audit(r, actor.ID, "xray.client.created", "xray_inbound", id, "success")
	writeJSON(w, http.StatusCreated, map[string]any{"clients": clients})
}

func (s *Server) deleteXrayClient(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.xrayAuthorization(w, r, true)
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
	id, clientID := r.PathValue("id"), r.PathValue("clientID")
	var tag string
	if err = s.db.QueryRow(r.Context(), "SELECT tag FROM xray_inbounds WHERE id=$1", id).Scan(&tag); err != nil {
		writeError(w, http.StatusNotFound, "xray_inbound_not_found")
		return
	}
	oldConfig, err := s.secrets.Get(r.Context(), "xray_inbound", id, "config")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "xray_inbound_secret_missing")
		return
	}
	updated, _, err := changeXrayClients(oldConfig, tag, nil, clientID)
	if err != nil {
		writeError(w, http.StatusNotFound, "xray_client_not_found")
		return
	}
	if err = s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", updated); err != nil {
		writeError(w, http.StatusInternalServerError, "xray_client_store_failed")
		return
	}
	originalClients, err := extractXrayClients(oldConfig, tag)
	if err != nil {
		_ = s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", oldConfig)
		writeError(w, http.StatusInternalServerError, "xray_inbound_config_invalid")
		return
	}
	var removed xrayClientDTO
	for _, client := range originalClients {
		if strings.EqualFold(client.ID, clientID) {
			removed = client
			break
		}
	}
	if removed.ID == "" {
		_ = s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", oldConfig)
		writeError(w, http.StatusNotFound, "xray_client_not_found")
		return
	}
	if err = s.xray.RemoveClient(r.Context(), tag, removed.Email); err != nil {
		if restoreErr := s.secrets.Put(r.Context(), &actor.ID, "xray_inbound", id, "config", oldConfig); restoreErr != nil {
			s.logger.Error("restore Xray client config after HandlerService failure", "error", restoreErr, "inbound_id", id)
		}
		if reconcileErr := s.xray.AddVLESSClient(r.Context(), tag, removed.Email, removed.ID, removed.Flow); reconcileErr != nil {
			s.logger.Error("reconcile Xray client after delete failure", "error", reconcileErr, "inbound_id", id)
		}
		writeError(w, http.StatusBadGateway, "xray_client_remove_failed")
		return
	}
	s.audit(r, actor.ID, "xray.client.deleted", "xray_inbound", id, "success")
	w.WriteHeader(http.StatusNoContent)
}
