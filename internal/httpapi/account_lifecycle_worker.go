package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// RunAccountLifecycle periodically disables accounts whose expiry has passed.
// The database row lock is held until the Xray config and binding are updated,
// so a concurrent renewal cannot be overwritten by a stale expiry decision.
func (s *Server) RunAccountLifecycle(ctx context.Context) {
	if s.db == nil || s.secrets == nil {
		return
	}
	s.expireDueAccounts(ctx)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.expireDueAccounts(ctx)
		}
	}
}

func (s *Server) expireDueAccounts(ctx context.Context) {
	for processed := 0; processed < 100; processed++ {
		if ctx.Err() != nil {
			return
		}
		tx, err := s.db.Begin(ctx)
		if err != nil {
			s.logger.Error("begin account expiry transaction", "error", err)
			return
		}
		var accountID, ownerAdminID string
		err = tx.QueryRow(ctx, `SELECT id::text,COALESCE(owner_admin_id::text,'')
			FROM service_accounts
			WHERE enabled=TRUE AND expires_at IS NOT NULL AND expires_at<=now()
			ORDER BY expires_at,id
			LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&accountID, &ownerAdminID)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Rollback(ctx)
			return
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			s.logger.Error("find expired account", "error", err)
			return
		}

		request, requestErr := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/internal/account-expiry", nil)
		if requestErr == nil {
			requestErr = s.setXrayAccountEnabled(request, ownerAdminID, accountID, false)
		}
		if requestErr != nil {
			_ = tx.Rollback(ctx)
			s.logger.Error("disable expired Xray account; will retry", "error", requestErr, "account_id", accountID)
			return
		}
		if _, err = tx.Exec(ctx, "UPDATE service_accounts SET enabled=FALSE,updated_at=now() WHERE id=$1", accountID); err != nil {
			_ = tx.Rollback(ctx)
			s.logger.Error("mark expired account disabled", "error", err, "account_id", accountID)
			return
		}
		if err = tx.Commit(ctx); err != nil {
			s.logger.Error("commit expired account state", "error", err, "account_id", accountID)
			return
		}
		s.logger.Info("expired account disabled", "account_id", accountID)
	}
}
