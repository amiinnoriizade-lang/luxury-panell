> [!CAUTION]
> **در حال اقدام و بازسازی — لطفاً فعلاً نصب نکنید.** این پروژه در حال بازسازی و تکمیل است؛ تا اعلام انتشار نسخه پایدار، آن را نصب یا روی سرور عملیاتی اجرا نکنید.
>
> **UNDER RECONSTRUCTION — PLEASE DO NOT INSTALL.** This project is being rebuilt. Do not install or deploy it on a production server until a stable release is explicitly announced.

---

# LUXURY PANEL

**A modular, multi-node VPN control plane** — Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard, with an extensible architecture.

> **Project status: phase 2 (login and professional dashboard) is in progress.** The phase-1 development gate has passed. PostgreSQL migrations, administrator bootstrap, session authentication, API-token lifecycle, responsive login and dashboard, live host telemetry and Persian/English text switching are implemented and under final review. Experimental VLESS/Xray management code exists on the development branch, but phase 3 has not been accepted and no VPN protocol is production-ready. The installer remains a development draft. Do not deploy this project on a production server.

## Vision

LUXURY PANEL aims to provide one control plane for managing VPN services on one or many Linux servers:

- Multi-protocol service management: Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard.
- Per-account expiry, data limits, enable/disable, connection visibility and audit history.
- Inbound/outbound configuration with protocol-specific validation.
- Master/node topology with authenticated, encrypted node communication.
- Web administration, role-based access control and API tokens.
- Subscription delivery, Telegram sales bot, manual receipt review, payment gateway and cryptocurrency address workflows.
- Persian (RTL) and English interfaces, multiple light/dark themes.
- Backup, restore, observability and safe upgrades.

## Implemented foundation

- Go API service, PostgreSQL connection pool and versioned embedded migrations.
- One-time owner bootstrap, Argon2id passwords, server-side sessions, CSRF and password rotation.
- Administrator management, audit events and hash-only API tokens with Bearer verification.
- AES-256-GCM encrypted-secret vault with per-record authenticated associated data; the master key is kept outside PostgreSQL.
- React/TypeScript login and dashboard shell, Persian/English labels, responsive styling and embedded Abbas Agha-inspired artwork.
- CI builds the frontend before embedding it in the Go binary and runs PostgreSQL integration tests.

This is not yet a complete VPN administration panel. The dashboard deliberately does not invent account counts, resource metrics or active protocol status.

## Local development

Use Go 1.26.2+, Node.js 22+ and PostgreSQL 16+. Configure the variables in `.env.example`, including a private `LUXURY_SETUP_TOKEN` and a unique 32-byte hexadecimal `LUXURY_MASTER_KEY` (the installer generates both), then run `npm ci && npm run build` in `web/`, followed by `go test ./...` and `go run ./cmd/server`. The API listens on `127.0.0.1:8787` by default. Set `LUXURY_WEB_PATH=/your/private/path/` to mount the UI and API under a custom path; frontend assets, API requests and session cookies follow that path. The first owner is created through `POST /api/v1/setup`; after that, use `POST /api/v1/auth/login`. Authenticated browser writes require the CSRF token returned by login or `GET /api/v1/auth/csrf`.

## Security principles

- Never expose a node agent directly without authenticated TLS communication.
- Store API tokens as hashes where verification permits; show newly generated secrets only once.
- Encrypt application secrets with AES-256-GCM and keep the master key outside PostgreSQL; back it up separately.
- Re-check token scopes against the current administrator role on every Bearer request; role downgrade must revoke effective access.
- Hash administrator passwords with a modern password-hashing algorithm.
- Use parameterized database access, CSRF protection, secure cookies, rate limits and audit logs.
- Validate all protocol settings before applying them.
- Back up managed configuration before changes and provide rollback on failed applies.
- Never flush or silently rewrite an existing firewall policy.
- Do not log passwords, private keys, payment secrets or bearer tokens.
- Treat certificate issuance, firewall changes and service restarts as explicit, observable operations.

## Installation

A development installer draft now includes port preflight, one-time API-token smoke verification and scoped rollback of resources it creates. Its rollback and firewall behavior have only passed CI syntax/static checks; it has not passed real clean-server, failure-injection, upgrade or rollback lab tests. **Do not use it on a production server; no production installer is released yet.**

## Supported platform target

The initial target is Ubuntu Server 24.04 LTS on x86_64. Other distributions and architectures will be documented only after CI and integration testing.

## Owner-approved development roadmap

The following 12 phases are the required development order. Do not start a later phase early.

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

The project is currently in phase 2. Experimental Xray/VLESS code is present on the development branch, but it does not mark phase 3 complete and must not be represented as production-ready. Roadmap items are goals, not claims that those features already exist. Each phase is complete only after implementation, tests and acceptance criteria pass. See [the canonical project brief](docs/PROJECT-MASTER.md).

## Documentation

- [Architecture and component boundaries](docs/ARCHITECTURE.md)
- [Security model and threat assumptions](docs/SECURITY.md)
- [Canonical project brief and 12-phase roadmap](docs/PROJECT-MASTER.md)
- [Development status](docs/STATUS.md)

## Contributing

Changes should be small, tested and documented. Never include real credentials, private keys, production IPs or customer data in commits or issue reports.

## License

A license has not yet been selected. Until one is added, all rights are reserved by the repository owner.
