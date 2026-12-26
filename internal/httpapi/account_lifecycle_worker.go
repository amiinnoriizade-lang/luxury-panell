package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
	"github.com/jackc/pgx/v5"
)

// RunAccountLifecycle periodically disables accounts whose expiry has passed.
// The database row lock is held until the Xray config and binding are updated,
// so a concurrent renewal cannot be overwritten by a stale expiry decision.
func (s *Server) RunAccountLifecycle(ctx context.Context) {
	if s.db == nil || s.secrets == nil {
		return
	}
	s.accountXrayTraffic(ctx)
	s.expireDueAccounts(ctx)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.accountXrayTraffic(ctx)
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
			WHERE enabled=TRUE AND (
				(expires_at IS NOT NULL AND expires_at<=now()) OR
				(quota_bytes IS NOT NULL AND used_bytes>=quota_bytes)
			)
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
		s.logger.Info("expired or quota-exhausted account disabled", "account_id", accountID)
	}
}

// accountTrafficDelta updates only directions for which Xray returned a
// counter. A temporarily absent direction must not reset its durable baseline.
func accountTrafficDelta(previousUpload, previousDownload int64, current xray.UserTrafficTotal) (nextUpload, nextDownload, delta int64) {
	nextUpload, nextDownload = previousUpload, previousDownload
	if current.UploadKnown {
		if current.UploadBytes >= previousUpload {
			delta = current.UploadBytes - previousUpload
		}
		nextUpload = current.UploadBytes
	}
	if current.DownloadKnown {
		if current.DownloadBytes >= previousDownload {
			down := current.DownloadBytes - previousDownload
			maxInt := int64(^uint64(0) >> 1)
			if delta > maxInt-down {
				delta = maxInt
			} else {
				delta += down
			}
		}
		nextDownload = current.DownloadBytes
	}
	return nextUpload, nextDownload, delta
}

// initialAccountTrafficBaseline treats a direction with no Xray stat yet as
// zero on the first observation. Once a durable row exists, later missing
// directions are handled by accountTrafficDelta and keep their prior baseline.
func initialAccountTrafficBaseline(current xray.UserTrafficTotal) (upload, download int64, ok bool) {
	if !current.UploadKnown && !current.DownloadKnown {
		return 0, 0, false
	}
	return current.UploadBytes, current.DownloadBytes, true
}

// accountXrayTraffic persists deltas from Xray's cumulative per-user counters.
// A durable baseline prevents duplicate charging and survives panel restarts.
func (s *Server) accountXrayTraffic(ctx context.Context) {
	if s.db == nil || s.xray == nil {
		return
	}
	totals, err := s.xray.UserTrafficTotals(ctx)
	if err != nil {
		s.logger.Warn("read Xray cumulative traffic counters", "error", err)
		return
	}
	if len(totals) == 0 {
		return
	}
	rows, err := s.db.Query(ctx, `SELECT account_id::text,client_email
		FROM xray_account_bindings WHERE enabled=TRUE`)
	if err != nil {
		s.logger.Error("list Xray traffic bindings", "error", err)
		return
	}
	type binding struct{ id, email string }
	bindings := make([]binding, 0)
	for rows.Next() {
		var item binding
		if err := rows.Scan(&item.id, &item.email); err != nil {
			rows.Close()
			s.logger.Error("read Xray traffic binding", "error", err)
			return
		}
		bindings = append(bindings, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		s.logger.Error("iterate Xray traffic bindings", "error", err)
		return
	}
	rows.Close()

	for _, item := range bindings {
		current, ok := totals[item.email]
		if !ok {
			continue // Missing counters are unknown, never treated as zero.
		}
		tx, err := s.db.Begin(ctx)
		if err != nil {
			s.logger.Error("begin Xray traffic accounting", "error", err, "account_id", item.id)
			return
		}
		var previousUpload, previousDownload int64
		err = tx.QueryRow(ctx, `SELECT upload_bytes,download_bytes
			FROM xray_traffic_counters WHERE account_id=$1 FOR UPDATE`, item.id).
			Scan(&previousUpload, &previousDownload)
		if errors.Is(err, pgx.ErrNoRows) {
			upload, download, ok := initialAccountTrafficBaseline(current)
			if !ok {
				_ = tx.Rollback(ctx)
				continue
			}
			_, err = tx.Exec(ctx, `INSERT INTO xray_traffic_counters(account_id,upload_bytes,download_bytes)
				VALUES($1,$2,$3) ON CONFLICT(account_id) DO NOTHING`,
				item.id, upload, download)
			if err == nil {
				err = tx.Commit(ctx)
			} else {
				_ = tx.Rollback(ctx)
			}
			if err != nil {
				s.logger.Error("initialize Xray traffic baseline", "error", err, "account_id", item.id)
			}
			continue
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			s.logger.Error("read Xray traffic baseline", "error", err, "account_id", item.id)
			continue
		}

		// Rebase each direction independently after a counter reset, and
		// preserve the baseline for directions omitted from this StatsService sample.
		nextUpload, nextDownload, delta := accountTrafficDelta(previousUpload, previousDownload, current)
		_, err = tx.Exec(ctx, `UPDATE xray_traffic_counters
			SET upload_bytes=$2,download_bytes=$3,updated_at=now() WHERE account_id=$1`,
			item.id, nextUpload, nextDownload)
		if err == nil && delta > 0 {
			maxInt := int64(^uint64(0) >> 1)
			err = tx.QueryRow(ctx, `UPDATE service_accounts
				SET used_bytes=CASE WHEN used_bytes > $2 THEN $3 ELSE used_bytes+$1 END,
				    updated_at=now()
				WHERE id=$4 RETURNING used_bytes`,
				delta, maxInt-delta, maxInt, item.id).Scan(new(int64))
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			s.logger.Error("persist Xray traffic usage", "error", err, "account_id", item.id)
			continue
		}
		if err := tx.Commit(ctx); err != nil {
			s.logger.Error("commit Xray traffic usage", "error", err, "account_id", item.id)
		}
	}
}
