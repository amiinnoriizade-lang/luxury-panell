# Development status

Last updated: 2026-12-26
Repository: amiinnoriizade-lang/luxury-panell
Owner-approved roadmap: docs/PROJECT-MASTER.md (12 phases; exact order is mandatory).

## Current phase

**Stage 3 — in progress (Xray and Inbound/Outbound management).**

Phase 1 development acceptance passed on commit 3432ae0ff558d5dd4211a5b0399545a60976965c (CI run 50026480252). The installer remains a development draft; real clean-server, failure-injection, upgrade and rollback acceptance stays scheduled for phase 11. Phase 2's development acceptance criteria are now satisfied on the development branch: session-aware login/logout, real-data dashboard, responsive navigation, keyboard accessibility, fixed element geometry across Persian/English switching, frontend build, Playwright browser E2E, Go race/PostgreSQL tests and reviewed desktop/tablet/mobile screenshots. Final UI verification is CI run `51992631329` on commit `dc64149262fcf1971d7b0af9415653989483f` (success). Phase 3 work is experimental and is not a production release.

## Implemented foundation

- [x] Go HTTP service with graceful shutdown, health/status endpoints, embedded static UI serving and validated configurable WebPath mounting (including API routes and session-cookie scope).
- [x] PostgreSQL pool and versioned, concurrency-safe embedded migrations; migration DDL and version recording now execute in one transaction.
- [x] First-run owner bootstrap protected by a one-time setup token and database advisory lock.
- [x] Argon2id administrator password hashing.
- [x] Login/logout, 12-hour server-side sessions, HttpOnly/SameSite cookies and CSRF validation/refresh.
- [x] Administrator password rotation with other sessions revoked.
- [x] Owner-controlled administrator create/list/disable with last-owner protection.
- [x] API token create/list/revoke; raw token shown once and SHA-256 verifier stored.
- [x] API-token scope allowlist, Bearer introspection, case-insensitive Bearer scheme parsing, and current-role scope enforcement on every request.
- [x] Persistent login throttling: five failed attempts per normalized username + peer IP trigger a 15-minute lockout.
- [x] Audit events for session, administrator, password and API-token security actions.
- [x] Account metadata API: list/create/get/update/renew/soft-disable; reseller session queries are SQL-scoped; nullable display name, expiry and quota can be explicitly cleared with JSON null.
- [x] AES-256-GCM encrypted-secret vault with random nonces, resource-bound associated data, versioned ciphertext rows and PostgreSQL integration coverage. Installer generates a 32-byte master key; PostgreSQL never stores that key.
- [x] React/TypeScript login and dashboard shell embedded into the Go server.
- [x] Phase 2 login UX improvements: friendly authentication errors, show/hide password control, LTR credential inputs under RTL layout, session restoration and logout flow.
- [x] Dashboard reads live API/database/capability status, supports manual refresh, reports status-fetch failures without forcing logout, distinguishes API health from release maturity, and labels capability flags as implemented adapters rather than live tunnel connectivity.
- [x] Responsive mobile navigation with Escape/backdrop dismissal and correct stacking above the backdrop; keyboard focus indicators, accessible control labels, inline login-error recovery, localized administrator roles and RTL-aware layout adjustments.
- [x] Session bootstrap is guarded against React StrictMode's development effect replay, preventing concurrent CSRF-token rotations from leaving the browser with a stale verifier.
- [x] Logout only clears the local authenticated view after server-confirmed logout or a confirmed expired session; network/server failures retain the dashboard and expose a retry action.
- [x] Login validation errors are programmatically associated with both credential fields; initial session-check screen exposes its busy state. Dashboard metrics expose refresh activity, and cards receive a restrained visual hierarchy/hover treatment with reduced-motion support.
- [x] Mobile navigation traps keyboard focus within its open sidebar and cycles focus correctly with Tab/Shift+Tab; protocol readiness totals count only the five explicitly supported protocol adapters, ignoring unknown capability keys. The dashboard metric is explicitly labelled as implemented adapters, not active VPN tunnels.
- [x] Validated configurable WebPath across UI assets, API routing and session-cookie scope.
- [x] HSTS policy for TLS/Secure-cookie deployments.
- [x] Interactive installer draft covers administrator/domain/SSL/port/WebPath setup, generated master key and one-time API token; preflights port conflicts, avoids replacing existing Certbot assets, and has scoped rollback for app-owned resources and explicitly added UFW rules. Local API token verification is included. It is still untested on a disposable clean server and is not production-ready.
- [x] CI workflow configured for frontend build, Go formatting, race tests, PostgreSQL integration tests, go vet and binary build.
- [x] Phase 1 development acceptance gate passed; phase 2 is now active. This does not mark the installer production-ready.

## Known limitations — do not represent as completed

- [x] Baseline role/scope enforcement on every implemented endpoint; reseller account rows are SQL-scoped; integration tests cover owner/admin/support/read_only/reseller roles and token invalidation after role downgrade. Future Node/protocol/payment endpoints must apply the same policy before release.
- [x] Account deletion policy is soft-disable only; hard deletion is intentionally deferred until retention/audit policy is defined.
- [ ] Master-key rotation/key-ring support and full protocol/node/payment secret lifecycle integration.
- [ ] Production installation, upgrade, restart, uninstall and rollback acceptance (scheduled for phase 11).
- [ ] Real clean-server and failure-injection acceptance for the installer/firewall (scheduled for phase 11).
- [ ] Protocol adapters, live provisioning, quota accounting and truthful online/offline state.
- [ ] Master/Node, store, Telegram, payments, reseller portal and full theme system are later roadmap phases.

- [x] Login credential fields expose `aria-invalid` only after an explicit invalid-credentials response; network/server failures remain announced without falsely marking the entered username and password as invalid.

- [x] Both login and dashboard application roots explicitly pin layout direction to LTR, independently of document language; Persian/English changes therefore cannot mirror the shell even if the app is embedded under a differently directed host page.

- [x] Dashboard capability presentation now distinguishes an unavailable status response from a verified `false` capability: when status cannot be fetched, protocol rows show Unknown and the adapter total is unavailable rather than incorrectly reporting zero implemented adapters.

## Xray work already present (not yet operational)

- [x] Initial VLESS JSON config-builder groundwork for TLS and REALITY, with validation and unit tests.
- [ ] This builder is not an Xray service adapter: no Core installation, configuration apply/verify/rollback, live user provisioning or end-to-end client test exists.
- [ ] Xray is phase 3 of the owner's approved roadmap, not phase 1. Do not advance it ahead of phases 1 and 2.

## CI history and current verification

- Run 50454403802 on commit `39304da09f521e898adf26208a2a8e9a6bcca15e`: success (frontend build, npm audit, installer/firewall checks, Go race/PostgreSQL integration tests, vet and binary build).

- Run 50522973101 on commit `4b92719160f1eaa253564a466831d4bad02dc4d5`: success (Playwright browser E2E with screenshot evidence, frontend build, installer/firewall checks, Go race/PostgreSQL integration tests, vet and binary build).
- Run for latest HEAD `9cc83c0f65e769b298492786e3b50ba332884ed8`: success (run 50452657889).

- Run 50028037100 on commit 8c80fb0f7b4815aa77eae4085938220f7ae93ca6: success (final responsive/RTL CSS pass and stable protocol readiness counts; frontend build, installer checks, Go race/PostgreSQL tests, vet and binary build).
- Run 50027400236 on commit 4a2e4f729323b0703ddef7140afbc910a3f7870c: success (frontend TypeScript/Vite build plus all backend, installer and security checks).
- Run 50026480252 on commit 3432ae0ff558d5dd4211a5b0399545a60976965c: success (admin/support/read-only role integration tests added).
- Run 50025791258 on commit aa8cf1e7572c84f1ff1b0ff2cd8e372010609c9b: success (frontend build, installer syntax/firewall guard, gofmt, race/unit/PostgreSQL integration tests including nullable-field clearing, encrypted-secret round-trip and role-downgrade token revocation, go vet and binary build).
- Run 50024682665 on commit 98ae73b369840defaa9bf00c3ba20ef8a4cabd98: success (HSTS tests and local installer API-token smoke check included).
- Run 50022575046 on commit 33c2af749abd0c8b668492642bf07dbb61072d87: success (frontend build, installer syntax/firewall guard, gofmt, race/unit/PostgreSQL integration tests including encrypted-secret round-trip, go vet and binary build).
- Run 50018424727 on commit 16800be24e02b94d25a7d577dc76197a2687e9ee: success (frontend build, installer syntax/firewall guard, gofmt, race/unit/PostgreSQL integration tests, go vet and binary build).

- Run 50016125919 on commit 0ff70aa9528c211df7aa88d0915254d119e7bf7f: success (frontend build, gofmt, race/unit/PostgreSQL integration tests, go vet and binary build).

- Run 50015724809 on commit 57d55406418dbe4741a10ef7f924f01c559c57db: success (frontend build, gofmt, race/unit/PostgreSQL integration tests, go vet and binary build).

- Run 50014246886 on commit 52b1d7295a258ef7f14a9ecb0ed4cd2fd00f0d1d: success (frontend build, gofmt, race/unit/PostgreSQL integration tests, go vet and binary build).

- Run 50013908348 on commit 44957abed5acb5b82f9db16626fb2e8ed0e19cdc: success (frontend build, gofmt, race/unit/PostgreSQL integration tests including migration rollback, go vet and binary build).
- Run 50013414186 on commit 12391a96041aa7253a7963421f4bb50fb478d586: success (frontend build, gofmt, race/unit/PostgreSQL integration tests, go vet and binary build).
- Run 50010141912 on commit cfcdb913b427b22080997e4d90205b99dcc4431b: success.
- Run 50010988815 on prior HEAD 80a06cc552418a48618d7b45e7d786c24cf9f7e0: failure at Go format check; the next commit corrected it.
- Run 50010982939 and earlier concurrent runs: cancelled.

## Visual browser evidence — 2026-12-19

- [x] Playwright screenshots captured and reviewed for login and dashboard at desktop, tablet and mobile viewport projects; the dashboard was also captured at desktop and mobile dimensions within each project.
- [x] Visual review found no blocking overflow, clipped controls, or overlapping dashboard cards in the reviewed screenshots. Mobile dashboard cards reflow into two columns and the navigation collapses behind the menu control.
- [x] Browser E2E, frontend build, installer syntax/firewall safety, Go formatting, race/PostgreSQL integration tests, static analysis and binary build all passed on commit `4b92719160f1eaa253564a466831d4bad02dc4d5` (CI run `50522973101`). Artifact `luxury-panel-browser-test-evidence` contains the screenshot set and Playwright report.
- [ ] This is automated-browser evidence plus screenshot review, not production acceptance. Installer clean-server/upgrade/rollback/restart/uninstall and firewall non-destructiveness remain phase 11 gates.

## Next work

Continue phase 3 only: harden Xray inbound/client configuration, real-core integration and restart persistence; complete VLESS lifecycle correctness before adding VMess, Trojan or Shadowsocks. Do not start OpenVPN, L2TP/IPsec, IKEv2, WireGuard, nodes, store, resellers or phase-10 theme packs early. Keep the installer unreleased until phase 11 clean-server and rollback acceptance. Keep the 12-phase order in docs/PROJECT-MASTER.md authoritative.

## Release status

Development only. No VPN protocol is operational. No public install command or stable release is available.


## Language and layout direction
- Changing Persian/English updates translated text, the document language, and page title only.
- The application shell, dashboard, charts/graphs, navigation, cards, and controls retain a fixed left-to-right layout in both languages; changing language must not mirror or reposition the interface.


- [x] Persian/English selection is restored across reloads when browser storage is available; storage failures do not block language switching. The document and application layout direction remain fixed to LTR.

## Logout reliability
- A successful CSRF-protected logout clears the local session and returns to sign-in. The server now checks that session revocation actually succeeds before clearing the cookie, with PostgreSQL failure-injection coverage.
- If the server confirms the session is already expired or revoked (`authentication_required` / `invalid_session`), the UI also returns to sign-in.
- If the server rejects an outdated CSRF token, the UI obtains a fresh token and retries logout once; it does not loop indefinitely.
- If logout fails because of a network, timeout, or server error, the dashboard remains visible and an accessible retry action is shown; the UI does not claim the server session ended.

## Session restoration feedback
- If the initial session check fails because the user is signed out or the session expired, the login screen is shown normally without a false error.
- If session restoration fails for a network, timeout, server, or invalid-response reason, the login screen displays a localized alert instead of silently appearing as an ordinary signed-out state.
- The alert includes an in-place retry action; a successful retry restores the dashboard without requiring a full page reload. The action exposes its busy state and can be retried after another failure.

- [x] Final small-text contrast pass: login input placeholders and the dashboard capability honesty note now use the verified readable secondary-text color (`#91899f`) against the dark page background. This is a CSS readability correction only; it does not imply protocol operation or visual browser acceptance.


## Visual polish follow-up — 2026-12-19

- [x] Added a colorful rose/turquoise glass treatment to the login and dashboard, with restrained mascot motion and reduced-motion support.
- [x] Added a dedicated five-protocol ecosystem strip; labels remain roadmap/readiness indicators and do not imply live VPN functionality.
- [x] Added explicit Persian desktop/mobile screenshot evidence for login and dashboard; browser tests assert Persian document language and unchanged LTR direction.
- [ ] Review the new Persian screenshots and confirm final visual acceptance before closing phase 2.
- Latest visual polish commits: `1a705475859fea4942737f81ad4b6ec8726a4422`, `edccd93ef9990754a80f3b9c388c237c1122bbe4`.
- CI run `50524805462` for `edccd93ef9990754a80f3b9c388c237c1122bbe4`: success (frontend build, Playwright, installer/firewall checks, Go race/PostgreSQL integration tests, static analysis and build).


## Visual review follow-up — 2026-12-20

- [x] Reviewed the Persian login and dashboard Playwright screenshots from CI artifact `luxury-panel-browser-test-evidence` at desktop and mobile dimensions. The reviewed captures show no blocking clipping, overlap, or horizontal overflow.
- [x] Increased secondary dashboard caption and status text sizing for improved mobile readability. This is a presentation-only change; it does not add simulated host metrics or claim live VPN activity.
- [x] CI run `50596287618` passed on commit `8e4510385a51dc0b722c82e7cd31e71ccf89637e`, including browser E2E, frontend build, installer/firewall checks, Go formatting, PostgreSQL integration tests, static analysis and binary build.
- [ ] The newest caption-size adjustment is pending its own CI run; do not mark it verified until that run completes successfully.
- [ ] Dashboard host telemetry (CPU, memory, disk, network and server location) still needs a real authenticated backend data source and integration tests. Do not populate those fields with fabricated values.


## User-directed visual and footprint pass — 2026-12-20

- [x] Sidebar navigation now uses five distinct, opaque faceted/crystal color surfaces (rose, cyan, violet, amber and mint); labels remain high-contrast and planned entries are no longer faded out.
- [x] Replaced the low-resolution external mascot image element with an original inline SVG Cyberlink character. It scales cleanly at all viewport densities and adds no image request or runtime package.
- [x] Removed backdrop blur from the login card and mobile navigation backdrop; ambient effects use gradients without blur filters. No charting, icon, animation or image library was added.
- [x] Added browser assertions for all five crystal navigation variants, full-opacity readable navigation, absence of backdrop blur, and the vector login character.
- [ ] The web UI is intentionally dependency-light, but whole-server low-resource compatibility is not yet proven. The current installer still provisions local PostgreSQL, Nginx, Node.js and build tooling; minimum RAM/CPU/disk targets and clean-server measurements must be established before claiming broad server compatibility. Do not describe the installer as lightweight or universally installable yet.
- [ ] Desktop/mobile screenshots and the latest CI run for this visual pass are pending review. Keep phase 2 open.


## Phase 2 final verification — 2026-12-26

- [x] Language switch changes translated text without moving the login card, dashboard/sidebar, topbar or layout geometry at desktop, tablet and mobile breakpoints.
- [x] Dashboard protocol strip displays readable abbreviations and real capability state; CI asserts all five labels are present.
- [x] Final verification on commit `dc64149262fcf1971d7b0af9415653989483f`: CI run `51992631329` succeeded, including browser E2E, frontend build, Go race/PostgreSQL integration tests, installer/Xray config validation, static analysis and build.
- [x] Browser evidence artifact `luxury-panel-browser-test-evidence` was generated; desktop/mobile login and dashboard captures were reviewed.
- [ ] This is development-gate acceptance only, not production installation, VPN protocol or release acceptance.
