# Security model

## Sensitive assets

Administrator credentials, API/node credentials, VPN credentials, private keys, TLS private keys, payment-provider secrets, customer usage records and node configuration are sensitive assets.

## Implemented controls

- Administrator passwords are hashed with Argon2id (64 MiB memory, 3 iterations, parallelism 2).
- Initial owner creation requires a one-time setup token and is serialized with a PostgreSQL advisory lock.
- Session identifiers and API-token verifiers are stored as SHA-256 hashes, never as plaintext.
- A dedicated AES-256-GCM vault encrypts application secrets before they reach PostgreSQL. Random nonces and resource-bound associated data protect ciphertext integrity and prevent swapping ciphertext between fields.
- The 32-byte vault master key is generated during installation and kept in the root-owned, service-readable configuration file; it is never stored in PostgreSQL. Back it up separately because losing it makes encrypted secrets unrecoverable.
- Newly created API tokens are returned once; later list operations never reveal their raw value.
- Browser sessions use HttpOnly and SameSite=Strict cookies, a 12-hour server-side expiry and CSRF header validation.
- HSTS is emitted only when the deployment is configured for Secure cookies/TLS.
- Authenticated clients can rotate their CSRF token after a page reload.
- Password changes revoke the administrator's other active sessions.
- Owner-only administrator creation/disable checks include protection against disabling the last owner.
- Security-sensitive session, administrator, password and token operations write audit events.
- Persistent login throttling: five failed attempts per normalized username and peer IP trigger a 15-minute lockout; successful login clears the bucket. X-Real-IP is considered only when the immediate peer is loopback, for the local reverse-proxy deployment.
- The API binds to loopback by default and sets same-origin security headers.
- Bearer requests require both the token scope and the administrator role to allow the requested scope at request time; role downgrade therefore removes existing token permissions immediately.
- API and database operations use parameterized SQL.
- No arbitrary shell execution endpoint exists.

## TLS certificate lifecycle

- Domain certificates use the standard ACME webroot HTTP-01 flow.
- IP-address certificates use Certbot 5.4+ with the Let's Encrypt `shortlived` profile; these certificates are valid for 160 hours and require automated renewal plus an Nginx reload deploy hook. See [Let's Encrypt IP certificate availability](https://letsencrypt.org/2026/01/15/6day-and-ip-general-availability) and [Certbot IP certificate instructions](https://letsencrypt.org/2026/03/11/shorter-certs-certbot).

## Required before production

- Complete resource-level RBAC and API-token scope enforcement on every protected endpoint.
- Master-key rotation/key-ring support and complete secret redaction across future protocol, node and payment workflows.
- TLS termination, strict Secure cookies, HSTS and trusted-proxy configuration must be reviewed in the installer.
- Node enrollment, per-node token rotation and mutual trust boundaries.
- Signed/versioned configuration plans, backups and rollback.
- Least-privilege service accounts and narrowly scoped privileged helpers.
- Payment callback signature verification and replay protection.
- Dependency vulnerability checks and reproducible release artifacts.
- Security review of installer behavior and firewall ownership.
- Audit coverage for all administrator, reseller, node, account, protocol and payment actions.

## Threat assumptions

A compromised administrator account can control only the services explicitly delegated to that account. A compromised node must not automatically compromise every other node. Node credentials must be independently revocable. The system cannot guarantee VPN reachability through every ISP, firewall, NAT or national network policy.

## Operational requirements

Production releases require review of authentication, authorization, enrollment, token rotation, payment callbacks, file permissions, firewall changes and installer rollback. Security-sensitive changes require tests. Never use real production credentials in test fixtures.
