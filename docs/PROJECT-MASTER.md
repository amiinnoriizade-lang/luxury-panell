# LUXURY PANEL — Project Master Brief

Last updated: 2026-12-17
Repository: https://github.com/amiinnoriizade-lang/luxury-panell
Default branch: main

This is the single source of truth for project requirements, engineering choices, constraints and current status. Update this document in place as work progresses; do not create a new progress/history document for every session. Git commits preserve code history. Source files remain separate, normal repository files.

## Owner's non-negotiable requirements

1. Build only in `amiinnoriizade-lang/luxury-panell`.
2. Deliver a real, production-oriented multi-protocol and multi-node VPN control panel, not decorative UI or nonfunctional buttons.
3. Target protocols: Xray and its supported protocols, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard; keep adapters extensible.
4. One-command installer. Prompt for administrator username/password; do not impose arbitrary password length limits. Respect actual protocol constraints and explain security implications for unusual credentials.
5. Panel reachable by IP or domain. Optional TLS/ACME, configurable port and WebPath.
6. At install completion, display full panel URL, port, WebPath, administrator username and API token. Generate secure tokens; reveal raw token only at creation/rotation.
7. Attractive pink/turquoise login page with login box and Abbas Agha character/art. Colorful animated dashboard with country/flag, CPU, RAM, disk, network, total/online/expired accounts and protocol logos.
8. At least eight light/dark themes; Persian and English; RTL; responsive mobile and desktop UI.
9. Separate menus for Inbounds, Outbounds, each protocol, nodes, store, Telegram bot, resellers, subscriptions, settings, security, backups and logs.
10. Real account lifecycle: expiry, quota or unlimited, enable/disable, supported simultaneous-connection limits, truthful online/offline state and reliable usage accounting.
11. Real Master/Node architecture. A new Node install enrolls using endpoint/IP/domain, port, WebPath and token. Master manages users/services. Use TLS, scoped/revocable/rotatable credentials; never expose arbitrary remote shell execution.
12. Store and Telegram sales bot: card transfer with receipt upload and manager approval, payment providers such as ZarinPal, cryptocurrency wallet address and payment flow. Mark providers operational only after real implementation and tests.
13. Reseller roles and configurable permissions.
14. Settings for admin username/password, panel port, WebPath, API token, security, subscription and themes.
15. Complete Persian and English documentation.
16. Never alter previous/live servers or other projects, especially the live VPN-UI host. Only modify this repository and explicitly designated LUXURY PANEL test servers.
17. Installer must never flush or silently overwrite existing firewall policy. Back up, validate, log and support rollback for changes.
18. Never claim incomplete, experimental or untested features are complete. Do not publish a public installer until clean-server testing passes.
19. Work in cohesive batches; avoid repeatedly asking for approval on trivial implementation details. Ask only for genuinely blocking or destructive decisions.
20. Choose the most reliable extensible technology; document tradeoffs and use safe alternatives when blocked.

## Technology decisions

- **Backend and Node Agent: Go.** Use for Linux services, concurrency, efficient resource use, standalone binaries and straightforward deployment. Core control plane and privileged host operations should be Go.
- **Frontend: TypeScript + React**, with a modern build tool such as Vite.
- **Database: PostgreSQL** for production and multi-node deployments, with versioned migrations.
- **Python** may be used for development tooling, test helpers or analysis when it has a clear advantage, but not as the primary backend or Node Agent.
- Modular architecture: protocol adapters, payment-provider interfaces and Telegram integration boundaries. Avoid premature microservices and unnecessary complexity.

## Repository state at bootstrap

The repository was initially empty. Bootstrap files committed to main:
- English README and README.fa.md.
- docs/ARCHITECTURE.md, docs/SECURITY.md and docs/STATUS.md.
- Go module and HTTP API bootstrap: GET /healthz and GET /api/v1/status.
- Initial environment configuration with validated listen host/port and loopback default.
- Basic API and configuration tests.
- Initial PostgreSQL schema and down migration.
- GitHub Actions for gofmt, go test and go build.
- .gitignore, .env.example and Makefile.

GitHub Actions run 6 passed formatting, unit tests and build for commit `4b37a061df297ea2330d38369def400d25f44fa1`. Recheck CI for subsequent commits before claiming the latest revision passes.

## Not implemented yet

- Administrator authentication, sessions, password changes and RBAC.
- Real PostgreSQL connection and migration runner.
- Web UI, login, dashboard, themes and localization.
- Operational adapters for Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard.
- Reliable usage/expiry accounting and live connection detection.
- Master/Node agent and secure enrollment.
- Subscription, store, Telegram, ZarinPal and crypto payment flows.
- Resellers, complete settings and backup/restore.
- Installer, upgrade, rollback and clean-server validation.

No VPN protocol is operational in the bootstrap. Do not create or advertise a public installation command yet.

## Development order

1. Inspect current GitHub state and CI; stabilize project architecture.
2. Implement PostgreSQL, migrations, administrator model, password hashing, secure sessions, RBAC, API tokens and audit log.
3. Build base web UI and requested login/dashboard experience.
4. Define protocol adapter contracts and safe configuration lifecycle; implement and integration-test Xray.
5. Implement OpenVPN, then L2TP/IPsec, IKEv2 and WireGuard, with dedicated integration tests.
6. Implement quota accounting, expiry, truthful online state and subscriptions.
7. Implement secure Node enrollment and remote operations; test with two independent servers.
8. Implement store, Telegram and payment providers; then reseller system.
9. Complete settings, eight themes, Persian/English and backup/restore.
10. Build idempotent, non-destructive installer; test clean install, upgrade and rollback.
11. Publish bilingual documentation and release only after acceptance criteria pass.

## Release acceptance criteria

- Green CI and unit/integration tests for released functionality.
- Clean install and upgrade tested on Ubuntu Server 24.04 LTS x86_64 in a lab.
- No secrets in logs or repository.
- Firewall changes are scoped, owned and reversible.
- For every released protocol: test create, renew, expiry, delete, quota and connection status.
- Master and at least one independent Node tested end-to-end.
- No UI feature represented as operational without a real backend implementation.
- State network compatibility limits honestly; never guarantee operation on every ISP/network.

## Reporting to owner

For each substantial update, report actual committed work, commit SHA/link, tests actually run and their result, remaining work and risks. Explicitly disclose tests not run or unavailable real-server access. Keep reports concise and avoid repeating old details.
