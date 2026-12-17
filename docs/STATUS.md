# Development status

Last updated: 2026-12-17

## Current state

- [x] Empty repository verified; initial project files committed.
- [x] English and Persian project documentation.
- [x] High-level architecture and security model.
- [x] Go HTTP API bootstrap with health and capability-status endpoints.
- [x] Environment configuration with validated listen port and loopback default.
- [x] Initial PostgreSQL schema migration and rollback migration.
- [x] Basic API/configuration tests.
- [x] GitHub Actions workflow for formatting, tests and build (initial formatting issues were fixed; GitHub Actions run 6 passed formatting, tests and build).
- [ ] Authentication, sessions and role-based access control.
- [ ] Database connection and migration runner.
- [ ] Web UI and themes.
- [ ] Xray adapter.
- [ ] OpenVPN adapter.
- [ ] L2TP/IPsec adapter.
- [ ] IKEv2 adapter.
- [ ] WireGuard adapter.
- [ ] Master/node agent and enrollment.
- [ ] Usage accounting and expiry worker.
- [ ] Subscription service.
- [ ] Telegram and payment integrations.
- [ ] Installer, upgrade and rollback.
- [ ] Clean-server and protocol integration validation.

## Important

This is development bootstrap only. No VPN protocol is currently implemented, no administrator login exists yet, and no production installer or release is available.
