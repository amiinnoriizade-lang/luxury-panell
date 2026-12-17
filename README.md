# LUXURY PANEL

**A modular, multi-node VPN control plane** — Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard, with an extensible architecture.

> **Project status: backend foundation and first web UI in development.** PostgreSQL migrations, administrator bootstrap, session authentication, API-token lifecycle, a React login screen and an honest status dashboard are implemented. VPN protocol adapters, node agent, store/payment flows and production installer are not available. Do not deploy this project on a production server.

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
- React/TypeScript login and dashboard shell, Persian/English labels, responsive styling and embedded Abbas Agha-inspired artwork.
- CI builds the frontend before embedding it in the Go binary and runs PostgreSQL integration tests.

This is not yet a complete VPN administration panel. The dashboard deliberately does not invent account counts, resource metrics or active protocol status.

## Local development

Use Go 1.24+, Node.js 22+ and PostgreSQL 16+. Configure the variables in `.env.example`, including a private `LUXURY_SETUP_TOKEN`, then run `npm ci && npm run build` in `web/`, followed by `go test ./...` and `go run ./cmd/server`. The API listens on `127.0.0.1:8787` by default. The first owner is created through `POST /api/v1/setup`; after that, use `POST /api/v1/auth/login`. Authenticated browser writes require the CSRF token returned by login or `GET /api/v1/auth/csrf`.

## Security principles

- Never expose a node agent directly without authenticated TLS communication.
- Store API tokens as hashes where verification permits; show newly generated secrets only once.
- Hash administrator passwords with a modern password-hashing algorithm.
- Use parameterized database access, CSRF protection, secure cookies, rate limits and audit logs.
- Validate all protocol settings before applying them.
- Back up managed configuration before changes and provide rollback on failed applies.
- Never flush or silently rewrite an existing firewall policy.
- Do not log passwords, private keys, payment secrets or bearer tokens.
- Treat certificate issuance, firewall changes and service restarts as explicit, observable operations.

## Installation

An installation command will be published only after the installer has been implemented and tested on clean supported systems. **There is no production installer yet.**

## Supported platform target

The initial target is Ubuntu Server 24.04 LTS on x86_64. Other distributions and architectures will be documented only after CI and integration testing.

## Development roadmap

1. Repository bootstrap, architecture, threat model and CI.
2. Backend foundation, database migrations, authentication, RBAC and audit events.
3. Responsive Persian/English web application and dashboard.
4. Protocol adapters, beginning with Xray, followed by OpenVPN, L2TP/IPsec, IKEv2 and WireGuard.
5. Safe configuration apply/rollback and per-protocol account lifecycle.
6. Master/node registration, token rotation, health and remote operations.
7. Subscription service, Telegram bot and payment-provider interfaces.
8. Reseller roles, themes, backup/restore and operational settings.
9. Automated tests, clean-install tests, upgrade tests and security review.
10. Release packaging and bilingual operational documentation.

Roadmap items are goals, not claims that those features already exist. Each item will be marked complete only after implementation and tests.

## Documentation

- [Architecture and component boundaries](docs/ARCHITECTURE.md)
- [Security model and threat assumptions](docs/SECURITY.md)
- [Development status](docs/STATUS.md)

## Contributing

Changes should be small, tested and documented. Never include real credentials, private keys, production IPs or customer data in commits or issue reports.

## License

A license has not yet been selected. Until one is added, all rights are reserved by the repository owner.
