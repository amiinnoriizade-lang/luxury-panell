# Development status

Last updated: 2026-12-17

Latest verified CI: run 50010141912 on commit cfcdb913b427b22080997e4d90205b99dcc4431b — success. New Xray/VLESS builder commits are awaiting CI.

## Implemented in the repository

- [x] English and Persian project documentation, architecture and security baseline.
- [x] Go HTTP service with graceful shutdown, health/status endpoints and embedded static UI serving.
- [x] PostgreSQL connection pool and version-driven, concurrency-safe embedded migrations. Migration 000004 adds nullable `service_accounts.reseller_admin_id` and an indexed lookup path. Account list/create/get/update/renew/disable APIs enforce reseller ownership in SQL for session-authenticated requests.
- [x] First-run owner bootstrap protected by a one-time setup token and database advisory lock.
- [x] Argon2id administrator password hashing; no arbitrary password length restriction in the panel layer.
- [x] Login/logout, 12-hour server-side sessions, HttpOnly/SameSite cookies and CSRF validation/refresh.
- [x] Administrator password rotation with other sessions revoked.
- [x] Owner-controlled administrator creation/list/disable with basic role checks and concurrency-safe last-owner protection.
- [x] API token create/list/revoke; raw token is shown only once and SHA-256 verifier is stored.
- [x] Bearer API-token verification/introspection endpoint and last-used tracking.
- [x] Audit event writes for session, administrator, password and API-token security actions.
- [x] React/TypeScript login page and responsive dashboard shell; English/Persian labels and generated Abbas Agha-inspired mascot asset.
- [x] Embedded frontend build integrated into the Go server; unknown API routes do not fall back to the SPA.
- [x] Persistent login throttling: five failed attempts per normalized username + peer IP trigger a 15-minute lockout; successful login clears the bucket. PostgreSQL integration test covers lockout/reset.
- [x] API-token scope allowlist rejects unknown and duplicate scopes; Bearer introspection requires the exact `panel:read` scope. Read and write scopes are distinct.
- [x] Central role permission matrix for current administrator and API-token operations; role-based API-token scope grants are checked before token creation. Reseller API tokens remain blocked until all account and protocol-instance APIs enforce tenant ownership.
- [x] Unit tests and PostgreSQL integration tests for migrations, bootstrap, sessions, CSRF, administrator lifecycle, API-token lifecycle, password rotation and login throttling.
- [x] CI configured for frontend build, Go formatting, race tests, PostgreSQL 16 integration tests, go vet and binary build.

## Not implemented yet

- [ ] Hard delete and nullable-field clearing for accounts, protocol-instance ownership enforcement and broader resource-scoped RBAC. Account DELETE is a soft disable; reseller Bearer tokens remain deliberately unavailable.
- [ ] Real system hardware metrics, country detection and live account counters.
- [x] Initial Xray/VLESS JSON config builder with TLS and REALITY profiles, input validation, and unit tests. This is config-generation groundwork only; it does not yet install Xray, apply configs, provision live users or generate working subscriptions.
- [ ] Operational Xray node adapter and end-to-end VLESS client tests; then VMess and Trojan. See docs/PROTOCOL-XRAY.md.
- [ ] Credential secret storage, actual protocol provisioning, expiry enforcement, traffic/quota accounting and reliable online status. Account metadata APIs do not provision VPN credentials or enforce live traffic limits.
- [ ] Master/node agent, secure enrollment and remote operations.
- [ ] Full eight-theme system and complete localization/accessibility review.
- [ ] Subscription service, store, Telegram, payment providers and reseller portal.
- [ ] Installer, upgrade/rollback and clean-server acceptance testing.

## Release status

Development only. No VPN protocol is operational and there is no production installer. Do not deploy on production servers. CI results must be checked against the exact latest commit before a green status is claimed.
