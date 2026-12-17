# Architecture

## Goals

LUXURY PANEL is a control plane, not a monolithic shell script. The web application owns identity, policy, account metadata and orchestration. Protocol adapters own protocol-specific configuration and lifecycle operations. A node agent performs narrowly scoped operations on its own host.

## Logical components

- **Web/API:** administrator and reseller UI, authentication, RBAC, API versioning and validation.
- **Core domain:** users, plans, entitlements, quotas, expiry, nodes, audit events and subscriptions.
- **Persistence:** relational database with versioned migrations; encrypted secrets live in a dedicated ciphertext-only table and use an application-held AES-256-GCM master key. The key must be backed up independently from PostgreSQL.
- **Protocol adapters:** Xray, OpenVPN, L2TP/IPsec, IKEv2 and WireGuard. Each adapter exposes capability discovery, validation, plan/apply, status and rollback contracts.
- **Node agent:** outbound-initiated mutually authenticated TLS connection to the master where feasible; signed/authorized commands, replay protection, idempotency keys and bounded execution.
- **Workers:** usage accounting, expiry enforcement, health checks, notifications and payment reconciliation.
- **Integrations:** Telegram and payment providers behind interfaces; provider credentials are encrypted at rest.

## Configuration change lifecycle

1. Authenticate and authorize the actor.
2. Validate requested values against adapter capabilities and host constraints.
3. Create an immutable change plan and backup the current managed state.
4. Apply atomically where possible; otherwise use a staged operation with explicit rollback.
5. Verify service health and expected listeners.
6. Commit desired state only after verification; otherwise roll back and record failure.
7. Emit an audit event without secrets.

## Master/node trust

Nodes have stable identities and revocable credentials. Enrollment must be explicit. Tokens are scoped, rotatable and stored hashed when used for verification. Transport uses TLS; node commands are authorized per operation and include expiry, nonce and idempotency key. A node must never accept arbitrary shell commands from the master.

## Data model boundaries

Account identity and commercial entitlement are separate from protocol credentials. A single customer may have multiple protocol-specific service instances on different nodes. Usage counters must define their source and reset semantics per adapter; unsupported accounting must be reported honestly rather than fabricated.

## Network and firewall safety

The installer and adapters must inspect existing routes, listeners and firewall managers. They must not flush nftables/iptables, replace unrelated rules or assume exclusive ownership of the host firewall. Managed rules are tagged and independently reversible.

## Deployment

The initial supported target is Ubuntu 24.04 LTS x86_64. Installation should be non-interactive-capable, idempotent, checksum-verified and fail-safe. Domain/ACME setup is optional; IP-only operation must remain possible without falsely claiming browser-trusted HTTPS.


## URL mounting

The HTTP server supports a validated `LUXURY_WEB_PATH` mount prefix. The frontend is built with relative asset paths, API requests resolve under the configured prefix, and session cookies are scoped to that prefix. Root mounting remains the default.
