# Development status

Last updated: 2026-12-17

## Implemented in the repository

- [x] English and Persian project documentation, architecture and security baseline.
- [x] Go HTTP service with graceful shutdown, health/status endpoints and embedded static UI serving.
- [x] PostgreSQL connection pool and version-driven, concurrency-safe embedded migrations.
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
- [x] Unit tests and PostgreSQL integration tests for migrations, bootstrap, sessions, CSRF, administrator lifecycle, API tokens and password rotation.
- [x] CI configured for frontend build, Go formatting, race tests, PostgreSQL 16 integration tests, go vet and binary build.

## Not implemented yet

- [ ] Login throttling and broader security review.
- [ ] Full resource-scoped RBAC and API-token scope enforcement on resource APIs.
- [ ] Real system hardware metrics, country detection and live account counters.
- [ ] Operational Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard adapters.
- [ ] Account lifecycle, quotas, usage accounting and reliable online status.
- [ ] Master/node agent, secure enrollment and remote operations.
- [ ] Full eight-theme system and complete localization/accessibility review.
- [ ] Subscription service, store, Telegram, payment providers and reseller portal.
- [ ] Installer, upgrade/rollback and clean-server acceptance testing.

## Release status

Development only. No VPN protocol is operational and there is no production installer. Do not deploy on production servers. CI results must be checked against the exact latest commit before a green status is claimed.
