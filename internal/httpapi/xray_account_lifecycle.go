package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// setXrayAccountEnabled keeps the managed VLESS client in lockstep with the
// service-account state. The original client JSON is encrypted so disabling
// and later renewing an account does not discard flow or vendor metadata.
func (s *Server) setXrayAccountEnabled(r *http.Request, actorID, accountID string, enabled bool) error {
	if s.db == nil || s.secrets == nil {
		return fmt.Errorf("Xray account storage unavailable")
	}
	unlock, err := s.lockXray(r)
	if err != nil {
		return err
	}
	defer unlock()

	var secretOwner *string
	if actorID != "" {
		secretOwner = &actorID
	}
	var inboundID string
	var wasEnabled bool
	err = s.db.QueryRow(r.Context(), `SELECT inbound_id::text,enabled
		FROM xray_account_bindings WHERE account_id=$1`, accountID).Scan(&inboundID, &wasEnabled)
	if err != nil {
		// Accounts without a VLESS binding remain ordinary service accounts.
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("read Xray account binding: %w", err)
	}
	if wasEnabled == enabled {
		return nil
	}
	if s.xray == nil {
		return fmt.Errorf("Xray manager unavailable")
	}
	clientID, err := s.secrets.Get(r.Context(), xrayAccountSecretType, accountID, "client_id")
	if err != nil {
		return fmt.Errorf("read Xray client credential: %w", err)
	}
	var tag string
	if err := s.db.QueryRow(r.Context(), "SELECT tag FROM xray_inbounds WHERE id=$1", inboundID).Scan(&tag); err != nil {
		return fmt.Errorf("read bound Xray inbound: %w", err)
	}
	oldConfig, err := s.secrets.Get(r.Context(), "xray_inbound", inboundID, "config")
	if err != nil {
		return fmt.Errorf("read Xray inbound config: %w", err)
	}

	var updated []byte
	var savedClient []byte
	if enabled {
		savedClient, err = s.secrets.Get(r.Context(), xrayAccountSecretType, accountID, "client_config")
		if err != nil {
			return fmt.Errorf("saved Xray client configuration unavailable: %w", err)
		}
		updated, err = changeXrayClientRaw(oldConfig, tag, savedClient, "")
	} else {
		savedClient, err = extractXrayClientRaw(oldConfig, tag, string(clientID))
		if err == nil {
			err = s.secrets.Put(r.Context(), secretOwner, xrayAccountSecretType, accountID, "client_config", savedClient)
		}
		if err == nil {
			updated, err = changeXrayClientRaw(oldConfig, tag, nil, string(clientID))
		}
	}
	if err != nil {
		return fmt.Errorf("prepare Xray client state: %w", err)
	}
	var client xrayClientDTO
	if err := json.Unmarshal(savedClient, &client); err != nil || client.ID == "" || client.Email == "" {
		return fmt.Errorf("decode saved Xray client configuration")
	}
	if err = s.secrets.Put(r.Context(), secretOwner, "xray_inbound", inboundID, "config", updated); err != nil {
		return fmt.Errorf("save Xray inbound config: %w", err)
	}
	if _, err = s.db.Exec(r.Context(), "UPDATE xray_account_bindings SET enabled=$1,updated_at=now() WHERE account_id=$2", enabled, accountID); err != nil {
		_ = s.secrets.Put(r.Context(), secretOwner, "xray_inbound", inboundID, "config", oldConfig)
		return fmt.Errorf("update Xray binding state: %w", err)
	}
	if enabled {
		err = s.xray.AddVLESSClient(r.Context(), tag, client.Email, client.ID, client.Flow)
	} else {
		err = s.xray.RemoveClient(r.Context(), tag, client.Email)
	}
	if err != nil {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
		defer cancel()
		if restoreErr := s.secrets.Put(rollbackCtx, secretOwner, "xray_inbound", inboundID, "config", oldConfig); restoreErr != nil {
			s.logger.Error("restore Xray config after account state failure", "error", restoreErr, "account_id", accountID)
		}
		if _, restoreErr := s.db.Exec(rollbackCtx, "UPDATE xray_account_bindings SET enabled=$1,updated_at=now() WHERE account_id=$2", wasEnabled, accountID); restoreErr != nil {
			s.logger.Error("restore Xray binding state after account state failure", "error", restoreErr, "account_id", accountID)
		}
		// Best-effort reconciliation handles an RPC whose response was lost after
		// Xray may already have applied the operation.
		if wasEnabled {
			if reconcileErr := s.xray.AddVLESSClient(rollbackCtx, tag, client.Email, client.ID, client.Flow); reconcileErr != nil {
				s.logger.Error("reconcile Xray client after state rollback", "error", reconcileErr, "account_id", accountID)
			}
		} else if reconcileErr := s.xray.RemoveClient(rollbackCtx, tag, client.Email); reconcileErr != nil {
			s.logger.Error("reconcile Xray client removal after state rollback", "error", reconcileErr, "account_id", accountID)
		}
		return fmt.Errorf("apply Xray account state through HandlerService: %w", err)
	}
	return nil
}

func extractXrayClientRaw(config []byte, tag, clientID string) ([]byte, error) {
	_, inbounds, err := decodeXrayInboundConfig(config)
	if err != nil {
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
		var clients []json.RawMessage
		if len(settings["clients"]) > 0 {
			if err := json.Unmarshal(settings["clients"], &clients); err != nil {
				return nil, err
			}
		}
		for _, raw := range clients {
			var client struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &client); err != nil {
				return nil, err
			}
			if strings.EqualFold(client.ID, clientID) {
				return append([]byte(nil), raw...), nil
			}
		}
		return nil, fmt.Errorf("Xray client not found")
	}
	return nil, fmt.Errorf("Xray inbound not found")
}

func changeXrayClientRaw(config []byte, tag string, add []byte, removeID string) ([]byte, error) {
	root, inbounds, err := decodeXrayInboundConfig(config)
	if err != nil {
		return nil, err
	}
	foundInbound := false
	for _, inbound := range inbounds {
		var inboundTag string
		if err := json.Unmarshal(inbound["tag"], &inboundTag); err != nil {
			return nil, err
		}
		if inboundTag != tag {
			continue
		}
		foundInbound = true
		var settings map[string]json.RawMessage
		if err := json.Unmarshal(inbound["settings"], &settings); err != nil {
			return nil, err
		}
		clients := make([]json.RawMessage, 0)
		if len(settings["clients"]) > 0 {
			if err := json.Unmarshal(settings["clients"], &clients); err != nil {
				return nil, err
			}
		}
		if len(add) > 0 {
			var candidate struct {
				ID    string `json:"id"`
				Email string `json:"email"`
			}
			if err := json.Unmarshal(add, &candidate); err != nil || candidate.ID == "" || candidate.Email == "" {
				return nil, fmt.Errorf("invalid saved Xray client")
			}
			for _, raw := range clients {
				var current struct {
					ID    string `json:"id"`
					Email string `json:"email"`
				}
				if err := json.Unmarshal(raw, &current); err != nil {
					return nil, err
				}
				if strings.EqualFold(current.ID, candidate.ID) || strings.EqualFold(current.Email, candidate.Email) {
					return nil, fmt.Errorf("Xray client already exists")
				}
			}
			clients = append(clients, append(json.RawMessage(nil), add...))
		} else {
			remaining := make([]json.RawMessage, 0, len(clients))
			removed := false
			for _, raw := range clients {
				var current struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal(raw, &current); err != nil {
					return nil, err
				}
				if strings.EqualFold(current.ID, removeID) {
					removed = true
					continue
				}
				remaining = append(remaining, raw)
			}
			if !removed {
				return nil, fmt.Errorf("Xray client not found")
			}
			clients = remaining
		}
		encodedClients, err := json.Marshal(clients)
		if err != nil {
			return nil, err
		}
		settings["clients"] = encodedClients
		encodedSettings, err := json.Marshal(settings)
		if err != nil {
			return nil, err
		}
		inbound["settings"] = encodedSettings
	}
	if !foundInbound {
		return nil, fmt.Errorf("Xray inbound not found")
	}
	encodedInbounds, err := json.Marshal(inbounds)
	if err != nil {
		return nil, err
	}
	root["inbounds"] = encodedInbounds
	return json.Marshal(root)
}

func decodeXrayInboundConfig(config []byte) (map[string]json.RawMessage, []map[string]json.RawMessage, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(config, &root); err != nil {
		return nil, nil, err
	}
	var inbounds []map[string]json.RawMessage
	if err := json.Unmarshal(root["inbounds"], &inbounds); err != nil {
		return nil, nil, err
	}
	return root, inbounds, nil
}
