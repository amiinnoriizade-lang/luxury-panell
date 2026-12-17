# LUXURY PANEL — Project Master Brief

Last updated: 2026-12-17
Repository: https://github.com/amiinnoriizade-lang/luxury-panell
Default branch: main

This is the single source of truth for project requirements, engineering decisions and current status. Update this document in place; do not create a new progress/history document for every session. Git commits preserve code history.

## Owner's non-negotiable requirements

1. Build only in this repository.
2. Deliver a real multi-protocol, multi-node VPN control panel, not decorative UI or nonfunctional buttons.
3. Target Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard; keep adapters extensible.
4. One-command installer. Prompt for administrator username/password; do not impose arbitrary password length limits. Respect actual protocol constraints.
5. Support IP/domain access, optional TLS/ACME, configurable port and WebPath.
6. At install completion, display panel URL, port, WebPath, administrator username and API token. Reveal generated secrets only once.
7. Requested visual design: pink/turquoise login with Abbas Agha art; colorful dashboard with country/flag, CPU/RAM/disk/network, account counts and protocol logos.
8. At least eight themes; Persian/English, RTL and responsive mobile/desktop.
9. Independent menus for Inbounds, Outbounds, protocols, nodes, store, Telegram, resellers, subscriptions, settings, security, backups and logs.
10. Real account lifecycle: expiry, quota/unlimited, enable/disable, connection limits, truthful online/offline and reliable accounting.
11. Real Master/Node architecture with secure enrollment, TLS, scoped/revocable tokens; no arbitrary remote shell execution.
12. Store and Telegram: card transfer with receipt and manager approval, ZarinPal and crypto payment flows. Never mark a provider operational before tests.
13. Reseller roles and configurable permissions.
14. Settings for credentials, port, WebPath, API tokens, security, subscriptions and themes.
15. Persian and English documentation.
16. Never alter previous/live servers or other projects, especially the live VPN-UI host. Only this repo and explicitly designated LUXURY PANEL lab servers.
17. Installer must never flush/overwrite existing firewall policy. Back up, validate, log and support rollback.
18. Never claim incomplete/untested features complete. No public installer until clean-server tests pass.
19. Work continuously in cohesive batches; don't ask for continue confirmation. Ask only when a genuinely blocking or destructive decision is needed.
20. Prefer reliable extensible technology and avoid dead ends.

## Technology decisions

- Go: backend, Node Agent and host/service integration.
- TypeScript + React: web interface.
- PostgreSQL: production persistence and migrations.
- Python: optional tooling/testing only where it has a clear advantage, not the primary backend.
- Modular protocol/payment adapters; avoid premature microservices.

## Current repository implementation

- Go HTTP service, graceful shutdown, health/status endpoints and embedded React static serving.
- PostgreSQL connection pool and version-driven, concurrency-safe embedded migrations.
- One-time first-owner setup protected by a setup secret and transaction-level advisory lock.
- Argon2id password hashing; login/logout, 12-hour server-side sessions, HttpOnly/SameSite cookies and CSRF refresh.
- Administrator password change with revocation of other sessions.
- Owner-controlled administrator create/list/disable with initial role checks and concurrency-safe last-owner protection.
- API-token create/list/revoke; SHA-256 hash stored, raw token displayed only once; strict scope allowlist and Bearer introspection requiring `panel:read`.
- Central role permission matrix for administrator and API-token operations. API-token scopes are checked against the issuing administrator's role; unknown/duplicate scopes are rejected and read/write scopes are distinct. Reseller Bearer-token issuance remains blocked pending complete resource-level enforcement.
- Audit events for session, administrator, password and API-token security actions.
- React/TypeScript login and dashboard shell, responsive CSS, English/Persian labels and generated Abbas Agha-inspired mascot.
- Embedded UI is built before Go tests/build in CI; unknown API paths do not fall back to the SPA.
- Account API: session-authenticated list/create/get/update/renew/disable endpoints. Reseller-owned accounts are stamped with the authenticated reseller ID; every account query/mutation scopes reseller rows in SQL. Support is read-only; reseller writes require a valid session and CSRF. Quota reductions below recorded usage are rejected. Bearer-token access for reseller accounts remains disabled.
- Unit and PostgreSQL integration tests cover migrations, bootstrap, sessions, CSRF, administrator lifecycle, API-token lifecycle, password rotation and login throttling. The latest CI run also verifies the account API integration tests and Go formatting.

## Not implemented yet

- Complete resource-scoped RBAC and API-token enforcement across all resource APIs; node/protocol resource APIs are not implemented. Account update/renew/disable/delete endpoints are still missing. Reseller account list/get/create are session-only; do not enable reseller Bearer tokens until every account and protocol-instance route enforces tenant scope.
- Live hardware metrics, geo/country detection and real account counters.
- Full eight-theme design system and complete localization/accessibility review.
- Operational protocol adapters and service apply/rollback. An initial Xray/VLESS TLS/REALITY JSON config builder and unit tests exist, but there is no live provisioning or node integration yet. Xray/V2Ray remains the first protocol priority; see docs/PROTOCOL-XRAY.md.
- Credential secret storage, actual protocol provisioning, expiry enforcement, quota/traffic accounting and reliable online detection. Account API persists base metadata and lifecycle flags only; it does not provision VPN credentials or enforce traffic limits.
- Master/Node agent, enrollment and remote operations.
- Subscription, store, Telegram, payment providers and reseller portal.
- Production installer, upgrade/rollback and clean-server validation.

No VPN protocol is operational yet. No public installation command is available.

## Development order

1. Complete backend hardening and full resource-scoped RBAC/API-token permission enforcement.
2. Finish the React administration UI and real server metrics.
3. Implement secure Node enrollment and Master/Node control plane, including a real lab node.
4. Turn the initial Xray/VLESS config builder into a safe node adapter: apply/verify/rollback, then test VLESS TLS/REALITY end-to-end; add VMess and Trojan only after separate tests.
5. Implement protocol-aware expiry, quota/accounting and accurate online status for Xray.
6. Implement OpenVPN, L2TP/IPsec, IKEv2 and WireGuard as independently tested adapters.
7. Implement subscription, store, Telegram, payment and reseller flows.
8. Complete eight themes, Persian/English, settings and backup/restore.
9. Build idempotent non-destructive installer and test clean install/upgrade/rollback.
10. Release only after acceptance criteria pass.

## Release acceptance criteria

- Green CI for the exact release commit.
- Clean install and upgrade tested on Ubuntu Server 24.04 LTS x86_64 in a lab.
- No secrets in logs or repository.
- Firewall changes are scoped, owned and reversible.
- Every released protocol tested for create, renew, expiry, delete, quota and connection status.
- Master and at least one independent Node tested end-to-end.
- No UI feature represented as operational without a real backend implementation.
- Network compatibility limits documented honestly.

## Reporting

Report actual commits, commit links, tests actually run and their result, remaining work and risks. Disclose tests not run or unavailable real-server access. Keep reports concise.
