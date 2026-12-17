# Development status

Last updated: 2026-12-17

## Implemented in the repository

- [x] English and Persian project documentation, architecture and security baseline.
- [x] Go HTTP service with graceful shutdown, health and capability-status endpoints.
- [x] Environment configuration; loopback binding by default.
- [x] PostgreSQL connection pool and embedded, versioned schema migrations (initial schema plus admin sessions).
- [x] First-run owner bootstrap protected by a one-time setup token and a database advisory lock.
- [x] Argon2id administrator password hashing.
- [x] Login/logout, 12-hour server-side sessions, HttpOnly/SameSite cookies and CSRF validation for state-changing session routes.
- [x] Administrator self-service password rotation with other sessions revoked.
- [x] Owner-controlled administrator creation/listing/disable with basic role checks and last-owner protection.
- [x] API token create/list/revoke; raw token is shown only once and SHA-256 verifier is stored.
- [x] Audit event writes for administrator and API-token security actions.
- [x] Unit tests for configuration, password hashing and token generation.
- [x] PostgreSQL integration test for migrations, bootstrap, session, API-token lifecycle and logout.
- [x] CI configured for Go formatting, race tests, PostgreSQL 16 integration tests and build.

## Not implemented yet

- [ ] Login throttling and broader security hardening/review.
- [ ] Full permission matrix and resource-scoped RBAC.
- [ ] Frontend, responsive dashboard, themes and localization.
- [ ] Operational Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard adapters.
- [ ] Account lifecycle, quotas, usage accounting and reliable online status.
- [ ] API-token authentication for node/integration requests.
- [ ] Master/node agent, secure enrollment and remote operations.
- [ ] Subscription service, store, Telegram, payment providers and reseller portal.
- [ ] Installer, upgrade/rollback and clean-server acceptance testing.

## Release status

Development only. No VPN protocol is operational and there is no production installer. Do not deploy on production servers. CI results must be checked against the latest commit before a green status is claimed.
