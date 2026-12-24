# LUXURY PANEL — Project Master Brief

Last updated: 2026-12-17
Repository: https://github.com/amiinnoriizade-lang/luxury-panell
Default branch: main

This is the single source of truth for requirements, the owner's exact development order, engineering decisions and current implementation status. Update this document in place. Do not create duplicate roadmaps or progress files.

## Non-negotiable boundaries

1. Work only in this repository. Do not modify any other project, panel, server, domain or service.
2. Follow the owner's 12 phases below in their exact order. Do not pull Xray, another protocol, UI, store or node work forward out of sequence.
3. Build real operational features, not decorative controls or mock status.
4. Never claim a feature is complete before its tests and acceptance criteria pass.
5. Never provide a public installer before clean-server, upgrade, rollback, restart and firewall-safety tests pass.
6. Never flush or replace an existing firewall policy. Managed changes must be scoped, logged, backed up and reversible.
7. Do not store passwords, API tokens, protocol secrets or payment credentials in plaintext. Reveal newly generated tokens once; store verifiers securely.
8. Do not impose arbitrary password length limits. Apply only genuine protocol or implementation limits and document them.
9. Keep network compatibility claims honest: no configuration can be guaranteed to work on every operator or network worldwide. Provide varied connection profiles, health checks and compatibility options instead.
10. Work continuously in cohesive batches without asking for "continue" confirmation. Ask only when a genuinely blocking or destructive decision requires owner input.
11. Update canonical project documents in place; do not create repeated session reports.
12. The live VPN-UI host and all other user projects are out of scope.

## Product scope

### Protocols and cores
- Xray and its supported protocol families.
- OpenVPN.
- L2TP/IPsec.
- IKEv2.
- WireGuard.
- Extensible adapters so additional cores and protocols can be added later.

Each protocol must have independent management, account creation, quota/unlimited allowance, expiry, connection limits, truthful online/offline state, disable/disconnect and renewal. Protocol adapters must expose validation, plan/apply, health/status and rollback behavior. Accounting and online status must be sourced from real protocol/node data.

### Installation
One-command installation must collect:
- Administrator username and chosen password, without arbitrary length restriction.
- Domain or IP.
- Optional SSL certificate acquisition or installation without SSL.
- Panel port and custom WebPath.
- Initial API settings.
- Security and firewall settings.

At completion, show the panel URL, port, WebPath, administrator login and API token securely. Raw generated API tokens are displayed once only.

### User interface
At least eight light/dark themes, Persian and English, correct RTL, responsive mobile and desktop layouts.

### Master and Nodes
A Node joins the Master using IP/domain, API port, WebPath and API Token. The Master manages accounts, traffic, expiry, connection state and node services. Use HTTPS, rotatable credentials, secure secret storage and least-privilege scopes. No arbitrary remote shell execution.

### Store and reseller system
Telegram bot, automated sales, card-to-card receipt upload and manager approval, ZarinPal, cryptocurrency payments and manager wallet, configurable reseller roles, order management, renewals and automated delivery.

### Administration
Administrators and users, password/port/WebPath changes, API tokens, subscriptions, inbounds/outbounds, security, backup/restore, audit logs for administrators and resellers, and subscription appearance/template management.

## Owner-approved development order — do not reorder

1. Architecture, database, security and installation system.
2. Login panel and professional dashboard.
3. Xray and Inbound/Outbound management.
4. OpenVPN.
5. L2TP and IKEv2.
6. WireGuard.
7. Master and Node.
8. Store and Telegram bot.
9. Resellers and permission levels.
10. Settings, themes, Persian and English translation.
11. Full testing, bug fixing and clean installation on a test server.
12. Bilingual documentation and stable release.

A phase is complete only when its implementation, tests, documentation and acceptance criteria are complete. A phase may have internal subtasks, but later phases must not be started ahead of the approved order except for a strictly necessary shared foundation.

### Phase 1 development acceptance gate

Phase 1 development is complete only when all of the following are demonstrated:

- Empty-database migrations and repeat/idempotency tests pass; failed migration work rolls back atomically.
- Authentication, CSRF, login throttling, session revocation, administrator lifecycle and last-owner protection pass unit and PostgreSQL integration tests.
- All currently implemented protected endpoints enforce session/Bearer authentication, current role/scope permissions and SQL tenant isolation. Future Node/protocol/payment endpoints must reuse these controls.
- Application secrets are encrypted before persistence, authenticated against their resource identity, excluded from logs and recoverable only with the separately backed-up master key.
- The installer draft prompts for and validates phase-1 settings, refuses to overwrite existing LUXURY PANEL resources or unrelated listeners, never flushes/replaces firewall policy, and contains scoped rollback for resources it creates.
- CI passes frontend build, installer syntax/firewall checks, gofmt, race/unit/PostgreSQL integration tests, go vet and binary build.
- Documentation reflects implemented behavior and explicitly lists what remains untested.

Do not begin phase 2 until this development gate passes.

### Phase 2 acceptance gate

Phase 2 is complete only when:

- Login restores an existing session, handles authentication/lockout errors clearly, supports password visibility, and performs CSRF-protected logout.
- The dashboard displays only real API/database/capability data; it never invents account counts, traffic, online nodes or active protocols.
- Desktop and mobile layouts remain usable, with working mobile navigation and keyboard focus visibility.
- English and Persian translations remain legible without changing the position, size, order or alignment of existing layout elements; the owner explicitly requires language switching to change text only, not mirror or rearrange the interface. Credential fields remain LTR.
- Frontend build and CI pass, and the UI has been reviewed at desktop, tablet and narrow-mobile widths.

Do not begin phase 3 until this gate passes. The eight-theme system and complete localization remain phase 10 work.

### Phase 11 release acceptance gate

Before a public/stable installer or release, run clean Ubuntu 24.04 tests covering domain SSL, IP SSL, no SSL, custom port/WebPath, active/inactive UFW, port conflicts, failure-injection rollback, restart/reboot persistence, upgrade and uninstall. Complete the end-to-end installation smoke test, including setup-token removal and one-time API-token verification. CI success alone does not replace these real-server tests.

## Technology decisions

- Go: backend, Node Agent and host/service integration.
- TypeScript + React: web interface.
- PostgreSQL: production persistence and migrations.
- Modular protocol/payment adapters; avoid premature microservices.
- Python only for supporting tasks where it has a clear advantage.

## Current implementation snapshot

- Go HTTP service, graceful shutdown, health/status endpoints and embedded React static serving.
- PostgreSQL pool and versioned, concurrency-safe migrations.
- One-time first-owner bootstrap protected by a setup token and advisory lock.
- Argon2id password hashing; login/logout, 12-hour server-side sessions, HttpOnly/SameSite cookies and CSRF validation/refresh.
- Administrator password change revokes other sessions.
- Owner-controlled administrator creation/list/disable with initial role checks and last-owner protection.
- API token create/list/revoke; raw token shown once and SHA-256 verifier stored; strict scope allowlist and Bearer introspection. Existing tokens are re-authorized against the current administrator role on each request.
- AES-256-GCM encrypted-secret vault with resource-bound associated data; master key supplied outside PostgreSQL and generated by the installer.
- HSTS for TLS deployments; installer draft includes port preflight, local API-token smoke verification and scoped rollback of resources it creates.
- Persistent login throttling: five failed attempts per normalized username and peer IP trigger a 15-minute lockout.
- Audit events for session, administrator, password and API-token security actions.
- React/TypeScript login and dashboard shell; responsive CSS, English/Persian labels, supplied login artwork and mascot asset. Phase 2 remains active: friendly login errors, session restore/logout, live API/database/capability status, manual refresh, mobile navigation, focus states and text-only language switching with fixed element geometry. Dashboard remains a development overview, not a fully operational VPN control panel.
- Account metadata API supports session-authenticated list/create/get/update/renew/soft-disable. Reseller account queries are SQL-scoped. This is metadata only unless a separately implemented protocol adapter is bound.
- The development branch contains experimental Xray/VLESS management code (HandlerService, StatsService, managed core service and account binding/lifecycle). This work was advanced before the approved phase-2 gate and is not accepted as completion of phase 3. VMess, Trojan, Shadowsocks and non-Xray protocols are not complete; live-server traffic/quota/expiry and cross-client compatibility remain unverified.

## Current gaps and truthful limitations

- Phase 1 development gate passed on CI run 50026480252. The installer remains a development draft: its scoped rollback and firewall logic have not been tested on a disposable real server. Clean install, failure-injection rollback, upgrade, restart and uninstall acceptance remain phase-11 release work.
- The generic account API remains metadata-first; protocol provisioning and accounting only apply to accounts explicitly bound to the experimental VLESS adapter. Quota enforcement and connection limits must not be described as generally supported.
- Master-key rotation/key-ring support and complete protocol/node/payment secret lifecycle integration are not implemented.
- No non-Xray VPN protocol is operational; Xray/VLESS work remains experimental pending its own phase-3 acceptance gate and real-core end-to-end verification.
- No Master/Node agent or enrollment is implemented.
- No store, Telegram, payment provider or reseller portal is operational.
- Eight complete themes and full localization are not implemented.
- No public installation command or stable release is available.

## Release acceptance

- Green CI on the exact release commit.
- Clean install and upgrade tested on a supported Ubuntu Server 24.04 LTS x86_64 lab host.
- Restart, rollback and uninstall tested.
- No secrets in repository, logs or support bundles.
- Firewall changes are scoped, owned and reversible.
- Every released protocol tested for create, renew, expiry, disable/delete, quota and connection status.
- Master and at least one independent Node tested end-to-end.
- No UI feature represented as operational without a real backend implementation.
- Network compatibility limits documented honestly.
- Persian and English documentation complete.

## Reporting

Report exact commits, CI runs and results, tests actually executed, remaining work and risks. A cancelled, queued or failed run is not a green CI result. Never claim tests were run when they were skipped.
