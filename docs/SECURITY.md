# Security model

## Assets

Administrator credentials, API/node credentials, VPN credentials, private keys, TLS private keys, payment-provider secrets, customer usage records and node configuration are sensitive assets.

## Baseline controls

- Password hashing using Argon2id (or a documented platform-supported equivalent).
- One-time display of generated API credentials; store verifier hashes rather than plaintext where possible.
- TLS for browser and node traffic. Plain HTTP is permitted only as an explicitly selected bootstrap/development mode and must be clearly warned.
- Secure, HttpOnly, SameSite cookies; CSRF defenses; session rotation; login throttling.
- Role- and resource-scoped authorization, including node-level permissions.
- Strict input validation and parameterized database operations.
- Secret redaction in logs, errors, support bundles and audit records.
- Signed/versioned configuration plans, backups and rollback.
- Least-privilege service accounts and narrowly scoped privileged helpers.
- No arbitrary remote shell execution through the node API.
- Dependency pinning, automated vulnerability checks and reproducible release artifacts where feasible.

## Threat assumptions

A compromised administrator account can control the services explicitly delegated to that account. A compromised node must not automatically compromise every other node. Node credentials must be independently revocable. The system cannot guarantee VPN reachability through every ISP, firewall, NAT or national network policy.

## Operational requirements

Production releases require review of authentication, authorization, enrollment, token rotation, payment callbacks, file permissions, firewall changes and installer rollback. Security-sensitive changes require tests. Never use real production credentials in test fixtures.
