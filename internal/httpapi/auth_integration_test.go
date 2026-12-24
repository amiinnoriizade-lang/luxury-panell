package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/secure"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xtls/xray-core/app/proxyman/command"
	statsService "github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type fakeXrayCommandRunner struct{}

func (fakeXrayCommandRunner) Run(context.Context, string, ...string) error { return nil }

type fakeXrayAPI struct {
	command.UnimplementedHandlerServiceServer
	statsService.UnimplementedStatsServiceServer
	stats []*statsService.Stat
}

func (f *fakeXrayAPI) setStats(stats ...*statsService.Stat) {
	f.stats = stats
}

func (fakeXrayAPI) AlterInbound(context.Context, *command.AlterInboundRequest) (*command.AlterInboundResponse, error) {
	return &command.AlterInboundResponse{}, nil
}

func (f *fakeXrayAPI) QueryStats(_ context.Context, req *statsService.QueryStatsRequest) (*statsService.QueryStatsResponse, error) {
	response := &statsService.QueryStatsResponse{}
	for _, stat := range f.stats {
		if req.GetPattern() == "" || strings.Contains(stat.GetName(), req.GetPattern()) {
			response.Stat = append(response.Stat, proto.Clone(stat).(*statsService.Stat))
		}
	}
	return response, nil
}

func (fakeXrayAPI) GetAllOnlineUsers(context.Context, *statsService.GetAllOnlineUsersRequest) (*statsService.GetAllOnlineUsersResponse, error) {
	return &statsService.GetAllOnlineUsersResponse{}, nil
}

func TestAuthLifecyclePostgres(t *testing.T) {
	dsn := os.Getenv("LUXURY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("LUXURY_TEST_DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.Database != "luxury_test" {
		t.Fatalf("refusing to reset database %q; integration tests require a database named luxury_test", cfg.ConnConfig.Database)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "DROP SCHEMA public CASCADE"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "CREATE SCHEMA public"); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, pool); err != nil {
		t.Fatalf("second migration run must be idempotent: %v", err)
	}

	// The vault persists only authenticated ciphertext and binds it to its resource identity.
	vault, err := secure.NewVault([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	secretRepo, err := store.NewSecretRepository(pool, vault)
	if err != nil {
		t.Fatal(err)
	}
	secretPlaintext := []byte("private-xray-client-secret")
	if err = secretRepo.Put(ctx, nil, "protocol_instance", "test-instance-1", "client_secret", secretPlaintext); err != nil {
		t.Fatal(err)
	}
	var storedCiphertext []byte
	if err = pool.QueryRow(ctx, "SELECT ciphertext FROM encrypted_secrets WHERE resource_type=$1 AND resource_id=$2 AND field_name=$3",
		"protocol_instance", "test-instance-1", "client_secret").Scan(&storedCiphertext); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(storedCiphertext, secretPlaintext) {
		t.Fatal("database contains protocol secret in plaintext")
	}
	secretRead, err := secretRepo.Get(ctx, "protocol_instance", "test-instance-1", "client_secret")
	if err != nil || !bytes.Equal(secretRead, secretPlaintext) {
		t.Fatalf("secret round trip failed: value=%q error=%v", secretRead, err)
	}
	if _, err = secretRepo.Get(ctx, "protocol_instance", "another-instance", "client_secret"); err == nil {
		t.Fatal("secret lookup escaped its resource identity")
	}
	deleted, err := secretRepo.Delete(ctx, "protocol_instance", "test-instance-1", "client_secret")
	if err != nil || !deleted {
		t.Fatalf("secret delete failed: deleted=%v error=%v", deleted, err)
	}
	var hasResellerColumn, hasResellerIndex bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_schema='public' AND table_name='service_accounts'
		AND column_name='reseller_admin_id'
	)`).Scan(&hasResellerColumn); err != nil {
		t.Fatal(err)
	}
	if !hasResellerColumn {
		t.Fatal("reseller ownership column was not created by migrations")
	}
	if err = pool.QueryRow(ctx, "SELECT to_regclass('public.idx_accounts_reseller_expiry') IS NOT NULL").Scan(&hasResellerIndex); err != nil {
		t.Fatal(err)
	}
	if !hasResellerIndex {
		t.Fatal("reseller account lookup index was not created by migrations")
	}

	xrayRoot := t.TempDir()
	xrayBinary := filepath.Join(xrayRoot, "xray")
	if err = os.WriteFile(xrayBinary, []byte("test binary"), 0700); err != nil {
		t.Fatal(err)
	}
	xrayConfigDir := filepath.Join(xrayRoot, "state")
	if err = os.Mkdir(xrayConfigDir, 0700); err != nil {
		t.Fatal(err)
	}
	xrayListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	xrayGRPC := grpc.NewServer()
	fakeAPI := &fakeXrayAPI{}
	command.RegisterHandlerServiceServer(xrayGRPC, fakeAPI)
	statsService.RegisterStatsServiceServer(xrayGRPC, fakeAPI)
	go func() { _ = xrayGRPC.Serve(xrayListener) }()
	t.Cleanup(func() {
		xrayGRPC.Stop()
		_ = xrayListener.Close()
	})
	xrayManager := &xray.Manager{
		BinaryPath: xrayBinary,
		ConfigPath: filepath.Join(xrayConfigDir, "config.json"),
		APIAddress: xrayListener.Addr().String(),
		Runner:     fakeXrayCommandRunner{},
	}
	handler := New(nil, Dependencies{DB: pool, SetupToken: "one-time-setup-secret", SecureCookies: true, Secrets: secretRepo, Xray: xrayManager})
	setupBody := map[string]any{"setup_token": "one-time-setup-secret", "username": "owner", "password": "a very long test password"}
	setup := postJSON(t, handler, "/api/v1/setup", setupBody, nil, "")
	if setup.Code != http.StatusOK {
		t.Fatalf("setup status=%d body=%s", setup.Code, setup.Body.String())
	}
	var session authResponse
	if err = json.Unmarshal(setup.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.Administrator.Role != "owner" || session.CSRFToken == "" {
		t.Fatalf("unexpected setup response: %+v", session)
	}
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("session cookie security attributes missing")
	}

	secondSetup := postJSON(t, handler, "/api/v1/setup", setupBody, nil, "")
	if secondSetup.Code != http.StatusConflict {
		t.Fatalf("second setup status=%d, want conflict", secondSetup.Code)
	}

	me := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(cookies[0])
	handler.ServeHTTP(me, req)
	if me.Code != http.StatusOK {
		t.Fatalf("me status=%d body=%s", me.Code, me.Body.String())
	}

	csrfRefresh := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil)
	req.AddCookie(cookies[0])
	handler.ServeHTTP(csrfRefresh, req)
	if csrfRefresh.Code != http.StatusOK {
		t.Fatalf("CSRF refresh status=%d body=%s", csrfRefresh.Code, csrfRefresh.Body.String())
	}
	var refreshed struct {
		Token string `json:"csrf_token"`
	}
	if err = json.Unmarshal(csrfRefresh.Body.Bytes(), &refreshed); err != nil {
		t.Fatal(err)
	}
	if refreshed.Token == "" || refreshed.Token == session.CSRFToken {
		t.Fatal("CSRF token was not rotated")
	}

	// Xray inbound creation applies the combined configuration while persisting
	// Reality private material only through the authenticated encrypted vault.
	const realityPrivateKey = "VERY-SECRET-REALITY-PRIVATE-KEY"
	xrayCreate := postJSON(t, handler, "/api/v1/protocols/xray/inbounds", map[string]any{
		"tag": "vless-reality-main", "port": 443, "security": "reality", "transport": "raw",
		"reality_dest": "example.com:443", "server_names": []string{"example.com"},
		"reality_key": realityPrivateKey, "short_ids": []string{"a1b2"},
		"clients": []map[string]string{{"id": "123e4567-e89b-12d3-a456-426614174000", "email": "integration-test"}},
	}, cookies[0], refreshed.Token)
	if xrayCreate.Code != http.StatusCreated {
		t.Fatalf("Xray inbound create status=%d body=%s", xrayCreate.Code, xrayCreate.Body.String())
	}
	var createdXray struct {
		Inbound xrayInboundDTO `json:"inbound"`
	}
	if err = json.Unmarshal(xrayCreate.Body.Bytes(), &createdXray); err != nil || createdXray.Inbound.ID == "" {
		t.Fatalf("invalid Xray inbound response: %+v error=%v", createdXray, err)
	}
	var encryptedXraySecret []byte
	if err = pool.QueryRow(ctx, "SELECT ciphertext FROM encrypted_secrets WHERE resource_type='xray_inbound' AND resource_id=$1 AND field_name='config'", createdXray.Inbound.ID).Scan(&encryptedXraySecret); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encryptedXraySecret, []byte(realityPrivateKey)) {
		t.Fatal("Xray Reality private key was stored in plaintext")
	}
	xrayList := httptest.NewRecorder()
	xrayListReq := httptest.NewRequest(http.MethodGet, "/api/v1/protocols/xray/inbounds", nil)
	xrayListReq.AddCookie(cookies[0])
	handler.ServeHTTP(xrayList, xrayListReq)
	if xrayList.Code != http.StatusOK || bytes.Contains(xrayList.Body.Bytes(), []byte(realityPrivateKey)) {
		t.Fatalf("Xray inbound list exposed secret or failed: status=%d body=%s", xrayList.Code, xrayList.Body.String())
	}
	xrayClient := map[string]string{"id": "123e4567-e89b-12d3-a456-426614174001", "email": "second-client"}
	xrayAdd := postJSON(t, handler, "/api/v1/protocols/xray/inbounds/"+createdXray.Inbound.ID+"/clients", xrayClient, cookies[0], refreshed.Token)
	if xrayAdd.Code != http.StatusCreated {
		t.Fatalf("Xray client create status=%d body=%s", xrayAdd.Code, xrayAdd.Body.String())
	}
	xrayDuplicate := postJSON(t, handler, "/api/v1/protocols/xray/inbounds/"+createdXray.Inbound.ID+"/clients", xrayClient, cookies[0], refreshed.Token)
	if xrayDuplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate Xray client status=%d body=%s", xrayDuplicate.Code, xrayDuplicate.Body.String())
	}
	xrayClientDeleteReq := httptest.NewRequest(http.MethodDelete, "/api/v1/protocols/xray/inbounds/"+createdXray.Inbound.ID+"/clients/"+xrayClient["id"], nil)
	xrayClientDeleteReq.AddCookie(cookies[0])
	xrayClientDeleteReq.Header.Set("X-CSRF-Token", refreshed.Token)
	xrayClientDelete := httptest.NewRecorder()
	handler.ServeHTTP(xrayClientDelete, xrayClientDeleteReq)
	if xrayClientDelete.Code != http.StatusNoContent {
		t.Fatalf("Xray client delete status=%d body=%s", xrayClientDelete.Code, xrayClientDelete.Body.String())
	}
	xrayDeleteReq := httptest.NewRequest(http.MethodDelete, "/api/v1/protocols/xray/inbounds/"+createdXray.Inbound.ID, nil)
	xrayDeleteReq.AddCookie(cookies[0])
	xrayDeleteReq.Header.Set("X-CSRF-Token", refreshed.Token)
	xrayDelete := httptest.NewRecorder()
	handler.ServeHTTP(xrayDelete, xrayDeleteReq)
	if xrayDelete.Code != http.StatusNoContent {
		t.Fatalf("Xray inbound delete status=%d body=%s", xrayDelete.Code, xrayDelete.Body.String())
	}
	var remainingXray int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM xray_inbounds").Scan(&remainingXray); err != nil || remainingXray != 0 {
		t.Fatalf("Xray inbound row remains: count=%d error=%v", remainingXray, err)
	}

	tokenResp := postJSON(t, handler, "/api/v1/api-tokens", map[string]any{"label": "node-test", "expires_in_days": 30, "scopes": []string{"panel:read"}}, cookies[0], refreshed.Token)
	if tokenResp.Code != http.StatusCreated {
		t.Fatalf("token create status=%d body=%s", tokenResp.Code, tokenResp.Body.String())
	}
	var token struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	if err = json.Unmarshal(tokenResp.Body.Bytes(), &token); err != nil {
		t.Fatal(err)
	}
	if token.Token == "" || token.ID == "" {
		t.Fatal("new API token was not returned once")
	}

	unsupportedScope := postJSON(t, handler, "/api/v1/api-tokens", map[string]any{"label": "invalid-scope", "scopes": []string{"admin:*"}}, cookies[0], refreshed.Token)
	if unsupportedScope.Code != http.StatusBadRequest {
		t.Fatalf("unsupported API scope status=%d body=%s", unsupportedScope.Code, unsupportedScope.Body.String())
	}
	limitedTokenResp := postJSON(t, handler, "/api/v1/api-tokens", map[string]any{"label": "node-read-only", "scopes": []string{"nodes:read"}}, cookies[0], refreshed.Token)
	if limitedTokenResp.Code != http.StatusCreated {
		t.Fatalf("limited token create status=%d body=%s", limitedTokenResp.Code, limitedTokenResp.Body.String())
	}
	var limitedToken struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	if err = json.Unmarshal(limitedTokenResp.Body.Bytes(), &limitedToken); err != nil {
		t.Fatal(err)
	}
	limitedInspect := httptest.NewRecorder()
	limitedReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/whoami", nil)
	limitedReq.Header.Set("Authorization", "Bearer "+limitedToken.Token)
	handler.ServeHTTP(limitedInspect, limitedReq)
	if limitedInspect.Code != http.StatusForbidden {
		t.Fatalf("token without panel:read scope status=%d body=%s", limitedInspect.Code, limitedInspect.Body.String())
	}

	inspect := httptest.NewRecorder()
	inspectReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/whoami", nil)
	inspectReq.Header.Set("Authorization", "Bearer "+token.Token)
	handler.ServeHTTP(inspect, inspectReq)
	if inspect.Code != http.StatusOK {
		t.Fatalf("Bearer token inspection status=%d body=%s", inspect.Code, inspect.Body.String())
	}

	lowercaseScheme := httptest.NewRecorder()
	lowercaseReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/whoami", nil)
	lowercaseReq.Header.Set("Authorization", "bearer "+token.Token)
	handler.ServeHTTP(lowercaseScheme, lowercaseReq)
	if lowercaseScheme.Code != http.StatusOK {
		t.Fatalf("case-insensitive Bearer scheme status=%d body=%s", lowercaseScheme.Code, lowercaseScheme.Body.String())
	}
	var stored []byte
	if err = pool.QueryRow(ctx, "SELECT token_hash FROM api_tokens WHERE id=$1", token.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, tokenHash(token.Token)) {
		t.Fatal("API token is not stored as a SHA-256 hash")
	}

	list := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/api-tokens", nil)
	req.AddCookie(cookies[0])
	handler.ServeHTTP(list, req)
	if list.Code != http.StatusOK {
		t.Fatalf("token list status=%d body=%s", list.Code, list.Body.String())
	}

	adminResp := postJSON(t, handler, "/api/v1/administrators", map[string]any{"username": "reseller-one", "password": "reseller test password", "role": "reseller"}, cookies[0], refreshed.Token)
	if adminResp.Code != http.StatusCreated {
		t.Fatalf("administrator create status=%d body=%s", adminResp.Code, adminResp.Body.String())
	}
	var createdAdmin struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(adminResp.Body.Bytes(), &createdAdmin); err != nil {
		t.Fatal(err)
	}

	resellerLogin := postJSON(t, handler, "/api/v1/auth/login", map[string]any{
		"username": "reseller-one", "password": "reseller test password",
	}, nil, "")
	if resellerLogin.Code != http.StatusOK {
		t.Fatalf("reseller login status=%d body=%s", resellerLogin.Code, resellerLogin.Body.String())
	}
	var resellerSession authResponse
	if err = json.Unmarshal(resellerLogin.Body.Bytes(), &resellerSession); err != nil {
		t.Fatal(err)
	}
	resellerCookies := resellerLogin.Result().Cookies()
	if len(resellerCookies) != 1 {
		t.Fatal("reseller login did not issue session cookie")
	}
	ownAccount := postJSON(t, handler, "/api/v1/accounts", map[string]any{
		"username": "reseller-owned", "quota_bytes": int64(1024),
	}, resellerCookies[0], resellerSession.CSRFToken)
	if ownAccount.Code != http.StatusCreated {
		t.Fatalf("reseller account create status=%d body=%s", ownAccount.Code, ownAccount.Body.String())
	}

	// Explicit JSON null clears nullable account metadata (unlimited quota and no expiry).
	var ownAccountResult struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err = json.Unmarshal(ownAccount.Body.Bytes(), &ownAccountResult); err != nil {
		t.Fatal(err)
	}
	clearReq := httptest.NewRequest(http.MethodPatch, "/api/v1/accounts/"+ownAccountResult.Account.ID,
		bytes.NewBufferString(`{"quota_bytes":null,"expires_at":null,"display_name":null}`))
	clearReq.AddCookie(resellerCookies[0])
	clearReq.Header.Set("Content-Type", "application/json")
	clearReq.Header.Set("X-CSRF-Token", resellerSession.CSRFToken)
	clearRec := httptest.NewRecorder()
	handler.ServeHTTP(clearRec, clearReq)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear nullable account fields status=%d body=%s", clearRec.Code, clearRec.Body.String())
	}
	var cleared struct {
		Account accountDTO `json:"account"`
	}
	if err = json.Unmarshal(clearRec.Body.Bytes(), &cleared); err != nil {
		t.Fatal(err)
	}
	if cleared.Account.QuotaBytes != nil || cleared.Account.ExpiresAt != nil || cleared.Account.DisplayName != nil {
		t.Fatalf("JSON null must clear nullable account fields: %+v", cleared.Account)
	}
	secondReseller := postJSON(t, handler, "/api/v1/administrators", map[string]any{
		"username": "reseller-two", "password": "another reseller password", "role": "reseller",
	}, cookies[0], refreshed.Token)
	if secondReseller.Code != http.StatusCreated {
		t.Fatalf("second reseller create status=%d body=%s", secondReseller.Code, secondReseller.Body.String())
	}
	secondResellerLogin := postJSON(t, handler, "/api/v1/auth/login", map[string]any{
		"username": "reseller-two", "password": "another reseller password",
	}, nil, "")
	if secondResellerLogin.Code != http.StatusOK {
		t.Fatalf("second reseller login status=%d body=%s", secondResellerLogin.Code, secondResellerLogin.Body.String())
	}
	var secondSession authResponse
	if err = json.Unmarshal(secondResellerLogin.Body.Bytes(), &secondSession); err != nil {
		t.Fatal(err)
	}
	secondResellerCookies := secondResellerLogin.Result().Cookies()
	secondAccount := postJSON(t, handler, "/api/v1/accounts", map[string]any{
		"username": "other-reseller-owned",
	}, secondResellerCookies[0], secondSession.CSRFToken)
	if secondAccount.Code != http.StatusCreated {
		t.Fatalf("second reseller account create status=%d body=%s", secondAccount.Code, secondAccount.Body.String())
	}
	var secondAccountResult struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err = json.Unmarshal(secondAccount.Body.Bytes(), &secondAccountResult); err != nil {
		t.Fatal(err)
	}
	crossTenant := httptest.NewRecorder()
	crossTenantReq := httptest.NewRequest(http.MethodGet, "/api/v1/accounts/"+secondAccountResult.Account.ID, nil)
	crossTenantReq.AddCookie(resellerCookies[0])
	handler.ServeHTTP(crossTenant, crossTenantReq)
	if crossTenant.Code != http.StatusNotFound {
		t.Fatalf("cross-reseller account lookup status=%d, want 404 body=%s", crossTenant.Code, crossTenant.Body.String())
	}
	resellerList := httptest.NewRecorder()
	resellerListReq := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	resellerListReq.AddCookie(resellerCookies[0])
	handler.ServeHTTP(resellerList, resellerListReq)
	if resellerList.Code != http.StatusOK {
		t.Fatalf("reseller account list status=%d body=%s", resellerList.Code, resellerList.Body.String())
	}
	var resellerListBody struct {
		Accounts []accountDTO `json:"accounts"`
	}
	if err = json.Unmarshal(resellerList.Body.Bytes(), &resellerListBody); err != nil {
		t.Fatal(err)
	}
	if len(resellerListBody.Accounts) != 1 || resellerListBody.Accounts[0].ID != ownAccountResult.Account.ID {
		t.Fatalf("reseller account list leaked another tenant: %+v", resellerListBody.Accounts)
	}
	adminList := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/administrators", nil)
	req.AddCookie(cookies[0])
	handler.ServeHTTP(adminList, req)
	if adminList.Code != http.StatusOK {
		t.Fatalf("administrator list status=%d body=%s", adminList.Code, adminList.Body.String())
	}
	disable := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/administrators/"+createdAdmin.ID, nil)
	req.AddCookie(cookies[0])
	req.Header.Set("X-CSRF-Token", refreshed.Token)
	handler.ServeHTTP(disable, req)
	if disable.Code != http.StatusNoContent {
		t.Fatalf("administrator disable status=%d body=%s", disable.Code, disable.Body.String())
	}

	// Existing API tokens must lose permissions immediately when the owner's role is reduced.
	roleChangeAdmin := postJSON(t, handler, "/api/v1/administrators", map[string]any{
		"username": "role-change-admin", "password": "temporary admin password", "role": "admin",
	}, cookies[0], refreshed.Token)
	if roleChangeAdmin.Code != http.StatusCreated {
		t.Fatalf("role-change administrator create status=%d body=%s", roleChangeAdmin.Code, roleChangeAdmin.Body.String())
	}
	roleChangeLogin := postJSON(t, handler, "/api/v1/auth/login", map[string]any{
		"username": "role-change-admin", "password": "temporary admin password",
	}, nil, "")
	if roleChangeLogin.Code != http.StatusOK {
		t.Fatalf("role-change administrator login status=%d body=%s", roleChangeLogin.Code, roleChangeLogin.Body.String())
	}
	var roleChangeSession authResponse
	if err = json.Unmarshal(roleChangeLogin.Body.Bytes(), &roleChangeSession); err != nil {
		t.Fatal(err)
	}
	roleChangeCookies := roleChangeLogin.Result().Cookies()
	roleChangeTokenResponse := postJSON(t, handler, "/api/v1/api-tokens", map[string]any{
		"label": "role-change-test", "scopes": []string{"panel:read"},
	}, roleChangeCookies[0], roleChangeSession.CSRFToken)
	if roleChangeTokenResponse.Code != http.StatusCreated {
		t.Fatalf("role-change token create status=%d body=%s", roleChangeTokenResponse.Code, roleChangeTokenResponse.Body.String())
	}
	var roleChangeToken struct {
		Token string `json:"token"`
	}
	if err = json.Unmarshal(roleChangeTokenResponse.Body.Bytes(), &roleChangeToken); err != nil {
		t.Fatal(err)
	}

	adminAccountCreate := postJSON(t, handler, "/api/v1/accounts", map[string]any{
		"username": "admin-created-account", "display_name": "Created by admin", "quota_bytes": 2048,
	}, roleChangeCookies[0], roleChangeSession.CSRFToken)
	if adminAccountCreate.Code != http.StatusCreated {
		t.Fatalf("admin account create status=%d body=%s", adminAccountCreate.Code, adminAccountCreate.Body.String())
	}
	adminCannotCreateAdmin := postJSON(t, handler, "/api/v1/administrators", map[string]any{
		"username": "admin-created-admin", "password": "another temporary password", "role": "support",
	}, roleChangeCookies[0], roleChangeSession.CSRFToken)
	if adminCannotCreateAdmin.Code != http.StatusForbidden {
		t.Fatalf("admin unexpectedly created another administrator: status=%d body=%s", adminCannotCreateAdmin.Code, adminCannotCreateAdmin.Body.String())
	}
	if _, err = pool.Exec(ctx, "UPDATE administrators SET role='support' WHERE username='role-change-admin'"); err != nil {
		t.Fatal(err)
	}
	downgradedToken := httptest.NewRecorder()
	downgradedReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/whoami", nil)
	downgradedReq.Header.Set("Authorization", "Bearer "+roleChangeToken.Token)
	handler.ServeHTTP(downgradedToken, downgradedReq)
	if downgradedToken.Code != http.StatusForbidden {
		t.Fatalf("token retained panel scope after role downgrade: status=%d body=%s", downgradedToken.Code, downgradedToken.Body.String())
	}

	supportCreate := postJSON(t, handler, "/api/v1/administrators", map[string]any{
		"username": "support-agent", "password": "temporary support password", "role": "support",
	}, cookies[0], refreshed.Token)
	if supportCreate.Code != http.StatusCreated {
		t.Fatalf("support administrator create status=%d body=%s", supportCreate.Code, supportCreate.Body.String())
	}
	supportLogin := postJSON(t, handler, "/api/v1/auth/login", map[string]any{
		"username": "support-agent", "password": "temporary support password",
	}, nil, "")
	if supportLogin.Code != http.StatusOK {
		t.Fatalf("support login status=%d body=%s", supportLogin.Code, supportLogin.Body.String())
	}
	var supportSession authResponse
	if err = json.Unmarshal(supportLogin.Body.Bytes(), &supportSession); err != nil {
		t.Fatal(err)
	}
	supportCookies := supportLogin.Result().Cookies()
	supportRead := httptest.NewRecorder()
	supportReadReq := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	supportReadReq.AddCookie(supportCookies[0])
	handler.ServeHTTP(supportRead, supportReadReq)
	if supportRead.Code != http.StatusOK {
		t.Fatalf("support account read status=%d body=%s", supportRead.Code, supportRead.Body.String())
	}
	supportWrite := postJSON(t, handler, "/api/v1/accounts", map[string]any{
		"username": "support-created-account",
	}, supportCookies[0], supportSession.CSRFToken)
	if supportWrite.Code != http.StatusForbidden {
		t.Fatalf("support unexpectedly wrote an account: status=%d body=%s", supportWrite.Code, supportWrite.Body.String())
	}
	supportTokenAttempt := postJSON(t, handler, "/api/v1/api-tokens", map[string]any{
		"label": "support-token", "scopes": []string{"accounts:read"},
	}, supportCookies[0], supportSession.CSRFToken)
	if supportTokenAttempt.Code != http.StatusForbidden {
		t.Fatalf("support unexpectedly created an API token: status=%d body=%s", supportTokenAttempt.Code, supportTokenAttempt.Body.String())
	}

	readOnlyCreate := postJSON(t, handler, "/api/v1/administrators", map[string]any{
		"username": "readonly-agent", "password": "temporary readonly password", "role": "read_only",
	}, cookies[0], refreshed.Token)
	if readOnlyCreate.Code != http.StatusCreated {
		t.Fatalf("read-only administrator create status=%d body=%s", readOnlyCreate.Code, readOnlyCreate.Body.String())
	}
	readOnlyLogin := postJSON(t, handler, "/api/v1/auth/login", map[string]any{
		"username": "readonly-agent", "password": "temporary readonly password",
	}, nil, "")
	if readOnlyLogin.Code != http.StatusOK {
		t.Fatalf("read-only login status=%d body=%s", readOnlyLogin.Code, readOnlyLogin.Body.String())
	}
	readOnlyCookies := readOnlyLogin.Result().Cookies()
	readOnlyRead := httptest.NewRecorder()
	readOnlyReadReq := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	readOnlyReadReq.AddCookie(readOnlyCookies[0])
	handler.ServeHTTP(readOnlyRead, readOnlyReadReq)
	if readOnlyRead.Code != http.StatusForbidden {
		t.Fatalf("read-only role unexpectedly read account data: status=%d body=%s", readOnlyRead.Code, readOnlyRead.Body.String())
	}

	secondLogin := postJSON(t, handler, "/api/v1/auth/login", map[string]any{"username": "owner", "password": "a very long test password"}, nil, "")
	if secondLogin.Code != http.StatusOK {
		t.Fatalf("second login status=%d body=%s", secondLogin.Code, secondLogin.Body.String())
	}
	secondCookies := secondLogin.Result().Cookies()
	if len(secondCookies) != 1 {
		t.Fatal("second login did not issue session cookie")
	}
	change := postJSON(t, handler, "/api/v1/auth/password", map[string]any{"current_password": "a very long test password", "new_password": "a different very long password"}, cookies[0], refreshed.Token)
	if change.Code != http.StatusNoContent {
		t.Fatalf("password change status=%d body=%s", change.Code, change.Body.String())
	}
	oldSession := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(secondCookies[0])
	handler.ServeHTTP(oldSession, req)
	if oldSession.Code != http.StatusUnauthorized {
		t.Fatalf("other session after password change status=%d", oldSession.Code)
	}
	oldPassword := postJSON(t, handler, "/api/v1/auth/login", map[string]any{"username": "owner", "password": "a very long test password"}, nil, "")
	if oldPassword.Code != http.StatusUnauthorized {
		t.Fatalf("old password login status=%d", oldPassword.Code)
	}
	newPassword := postJSON(t, handler, "/api/v1/auth/login", map[string]any{"username": "owner", "password": "a different very long password"}, nil, "")
	if newPassword.Code != http.StatusOK {
		t.Fatalf("new password login status=%d body=%s", newPassword.Code, newPassword.Body.String())
	}

	revoke := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/api-tokens/%s", token.ID), nil)
	req.AddCookie(cookies[0])
	req.Header.Set("X-CSRF-Token", refreshed.Token)
	handler.ServeHTTP(revoke, req)
	if revoke.Code != http.StatusNoContent {
		t.Fatalf("token revoke status=%d body=%s", revoke.Code, revoke.Body.String())
	}

	revokedInspect := httptest.NewRecorder()
	revokedReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/whoami", nil)
	revokedReq.Header.Set("Authorization", "Bearer "+token.Token)
	handler.ServeHTTP(revokedInspect, revokedReq)
	if revokedInspect.Code != http.StatusUnauthorized {
		t.Fatalf("revoked Bearer token status=%d", revokedInspect.Code)
	}

	if _, err = pool.Exec(ctx, `
		CREATE FUNCTION public.reject_session_delete() RETURNS trigger
		LANGUAGE plpgsql
		AS 'BEGIN
			RAISE EXCEPTION ''simulated session-store failure'';
		END;'
	`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `
		CREATE TRIGGER reject_session_delete BEFORE DELETE ON admin_sessions
		FOR EACH ROW EXECUTE FUNCTION public.reject_session_delete()
	`); err != nil {
		t.Fatal(err)
	}
	failedLogout := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(cookies[0])
	req.Header.Set("X-CSRF-Token", refreshed.Token)
	handler.ServeHTTP(failedLogout, req)
	if failedLogout.Code != http.StatusInternalServerError {
		t.Fatalf("failed logout status=%d body=%s", failedLogout.Code, failedLogout.Body.String())
	}
	if len(failedLogout.Result().Cookies()) != 0 {
		t.Fatal("failed logout must not clear the browser session cookie")
	}
	stillAuthenticated := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(cookies[0])
	handler.ServeHTTP(stillAuthenticated, req)
	if stillAuthenticated.Code != http.StatusOK {
		t.Fatalf("session should remain valid after failed revocation: status=%d body=%s", stillAuthenticated.Code, stillAuthenticated.Body.String())
	}
	if _, err = pool.Exec(ctx, "DROP TRIGGER reject_session_delete ON admin_sessions"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "DROP FUNCTION public.reject_session_delete()"); err != nil {
		t.Fatal(err)
	}

	logout := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(cookies[0])
	req.Header.Set("X-CSRF-Token", refreshed.Token)
	handler.ServeHTTP(logout, req)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d body=%s", logout.Code, logout.Body.String())
	}
	after := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(cookies[0])
	handler.ServeHTTP(after, req)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session status=%d, want unauthorized", after.Code)
	}

	for i := 1; i <= 5; i++ {
		failed := postJSON(t, handler, "/api/v1/auth/login", map[string]any{"username": "owner", "password": "incorrect password"}, nil, "")
		want := http.StatusUnauthorized
		if i == 5 {
			want = http.StatusTooManyRequests
		}
		if failed.Code != want {
			t.Fatalf("failed login %d status=%d, want %d body=%s", i, failed.Code, want, failed.Body.String())
		}
	}
	blocked := postJSON(t, handler, "/api/v1/auth/login", map[string]any{"username": "owner", "password": "a different very long password"}, nil, "")
	if blocked.Code != http.StatusTooManyRequests || blocked.Header().Get("Retry-After") == "" {
		t.Fatalf("valid credentials during lockout status=%d, Retry-After=%q", blocked.Code, blocked.Header().Get("Retry-After"))
	}
	if _, err = pool.Exec(ctx, "DELETE FROM login_throttles"); err != nil {
		t.Fatal(err)
	}
	unlocked := postJSON(t, handler, "/api/v1/auth/login", map[string]any{"username": "owner", "password": "a different very long password"}, nil, "")
	if unlocked.Code != http.StatusOK {
		t.Fatalf("login after throttle reset status=%d body=%s", unlocked.Code, unlocked.Body.String())
	}

	// Exercise durable per-account traffic accounting against PostgreSQL. The
	// fake Xray executable exposes counters that can be advanced or reset.
	var ownerID string
	if err = pool.QueryRow(ctx, "SELECT id::text FROM administrators WHERE username='owner'").Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	inboundID, err := randomUUID()
	if err != nil {
		t.Fatal(err)
	}
	trafficAccountID, err := randomUUID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO xray_inbounds(id,tag,port,transport,security) VALUES($1,'quota-test',19090,'raw','reality')", inboundID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO service_accounts(id,owner_admin_id,username,quota_bytes) VALUES($1,$2,'traffic-account',1000)", trafficAccountID, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO xray_account_bindings(account_id,inbound_id,client_id_hash,client_email) VALUES($1,$2,$3,'quota-test-user')", trafficAccountID, inboundID, bytes.Repeat([]byte{7}, 32)); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO xray_traffic_counters(account_id,upload_bytes,download_bytes) VALUES($1,0,0)", trafficAccountID); err != nil {
		t.Fatal(err)
	}
	setTrafficCounters := func(upload, download int64) {
		t.Helper()
		fakeAPI.setStats(
			&statsService.Stat{Name: "user>>>quota-test-user>>>traffic>>>uplink", Value: upload},
			&statsService.Stat{Name: "user>>>quota-test-user>>>traffic>>>downlink", Value: download},
		)
	}
	lifecycle := &Server{logger: slog.Default(), db: pool, secrets: secretRepo, xray: xrayManager}
	setTrafficCounters(100, 200)
	lifecycle.accountXrayTraffic(ctx)
	lifecycle.accountXrayTraffic(ctx) // repeated samples must not double charge
	var used int64
	if err = pool.QueryRow(ctx, "SELECT used_bytes FROM service_accounts WHERE id=$1", trafficAccountID).Scan(&used); err != nil || used != 300 {
		t.Fatalf("initial Xray usage=%d err=%v, want 300", used, err)
	}
	setTrafficCounters(10, 250) // uplink reset; valid downlink delta must survive
	lifecycle.accountXrayTraffic(ctx)
	setTrafficCounters(40, 300)
	lifecycle.accountXrayTraffic(ctx)
	if err = pool.QueryRow(ctx, "SELECT used_bytes FROM service_accounts WHERE id=$1", trafficAccountID).Scan(&used); err != nil || used != 430 {
		t.Fatalf("Xray usage after reset=%d err=%v, want 430", used, err)
	}

	// Accounts without a protocol binding must still expire safely.
	expiredID, err := randomUUID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO service_accounts(id,owner_admin_id,username,expires_at) VALUES($1,$2,'already-expired',now()-interval '1 minute')", expiredID, ownerID); err != nil {
		t.Fatal(err)
	}
	lifecycle.expireDueAccounts(ctx)
	var enabled bool
	if err = pool.QueryRow(ctx, "SELECT enabled FROM service_accounts WHERE id=$1", expiredID).Scan(&enabled); err != nil || enabled {
		t.Fatalf("expired account enabled=%v err=%v, want disabled", enabled, err)
	}
}

func postJSON(t *testing.T, h http.Handler, path string, value any, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
