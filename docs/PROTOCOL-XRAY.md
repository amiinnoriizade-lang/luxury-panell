# Xray Protocol Implementation Plan

## Priority

Xray is the first protocol adapter and the highest-priority protocol deliverable. The first customer-facing profile is VLESS, including TLS and REALITY where the selected Xray Core build and host configuration support it. VMess and Trojan follow as separate tested profile types. The UI must call these profiles Xray/V2Ray accounts without implying that all client transports are interchangeable.

## Scope of the first operational milestone

- Discover and pin a supported Xray-core release; verify its published checksum/signature before installation.
- Inspect an existing Xray installation and configuration. Never overwrite unmanaged configuration or restart an unrelated service.
- Model a managed inbound explicitly: protocol, listen address, port, transport, security mode, TLS/REALITY parameters and a stable inbound tag.
- Create a unique per-account client identity (UUID for VLESS/VMess; protocol-appropriate credential for Trojan), store only a protected credential representation, and never write secrets to logs or audit details.
- Generate a candidate config from managed state, validate it with the installed Xray binary's config-test mode, back up the active config, apply atomically, reload/restart only the managed service, and verify health. Roll back on failure.
- Return a client subscription/config link generated from persisted server metadata and the account credential. Never fabricate a working link if required public endpoint, SNI, public key, short ID, path or transport details are absent.
- Support renew, disable, delete and regenerate-credential operations with idempotent semantics.
- Report online state and traffic only when a reliable Xray stats source is configured. Otherwise report unknown/not available, never a guessed zero.

## Adapter boundary

The core control plane calls a narrow adapter interface: Capabilities, Validate, Plan, Apply, Verify, Rollback, GetStatus and Delete. Plans are immutable, scoped to one node and one managed inbound, and include an idempotency key. The adapter may invoke only fixed executable paths and fixed argument templates; no user-supplied shell command or arbitrary command string is accepted.

## Node safety

- All node operations require an authenticated node identity, explicit scope and replay-resistant request metadata.
- Master sends desired-state operations, not shell commands.
- Agent validates paths, ownership and service identity; it must not touch unrelated Xray installations.
- Config writes use restrictive permissions, temporary files in the same filesystem, fsync where supported, atomic rename, and a recoverable backup.
- Concurrent changes to the same inbound are serialized.
- A failed validation, apply, restart or health check leaves the previous known-good configuration active.

## Release acceptance tests

1. VLESS UUID create/list/get/renew/disable/delete and credential regeneration.
2. VLESS TLS and REALITY client output validated against a real Xray Core instance and at least two compatible clients.
3. VMess and Trojan only become selectable after their own end-to-end tests pass.
4. Duplicate inbound/port conflicts and malformed transport/security settings are rejected before mutation.
5. Apply failure, restart failure and rollback are tested.
6. Reboot persistence, service restart and concurrent account changes are tested.
7. Secret redaction, reseller ownership, role checks and audit events are tested.
8. Traffic/online status is marked unavailable unless measured from a supported stats source.

## Explicit non-goals for the first milestone

No fake online status, synthetic traffic counters, automatic firewall flush, arbitrary shell execution, or claim of compatibility with every V2Ray client. Client compatibility is documented per transport and security mode.