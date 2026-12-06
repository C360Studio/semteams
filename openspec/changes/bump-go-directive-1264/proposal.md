# Raise go.mod to go 1.26.4 so CI's pinned ateam install needs no toolchain switch

Approved-by:

Track: quick. It edits `go.mod`, `README.md` and a `Taskfile.yml` comment: no gate file (protocol § 2 *Gate files*),
no Requirement (`skip_specs: true`), no exported surface, boot path or durability behavior.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Fix by raising `go.mod`, not by pinning the toolchain in CI (recommended, #431 option 1).** CI installs the Go
  version `go.mod` names, which will then already satisfy ateam, so no download of a newer Go happens during install.
  The other option (#431 option 2: pin `GOTOOLCHAIN` in the workflow install steps) edits `.github/workflows/`, a gate
  file, so only you could approve it, and it would leave CI's Go and ateam's minimum free to drift apart again.
- **Raise to exactly `go 1.26.4`, not the newest patch `go 1.26.11` (recommended).** 1.26.4 is the minimum ateam
  v0.4.14 declares and the Go this host runs, so `task doctor` keeps passing locally. Moving to 1.26.11 stays with the
  SemEngine port, which already plans it (`docs/migrations/semengine-port-ledger.md:181`, #404).
- **Leave `GOTOOLCHAIN=auto` in place (recommended).** Once `go.mod` meets ateam's minimum, `auto` switches nothing.
  If a later ateam pin raises its own `go` line, the switch comes back. A `Taskfile.yml` comment next to `ATEAM_VERSION`
  tells whoever bumps the pin to raise `go.mod` in the same change.
- **Do not file a `class:flake` for the 2026-11-10 failure (recommended).** A failed toolchain download is a network
  fetch that did not answer (protocol § 4 *Known flakes*), and this change removes that download.

## Why

On 2026-11-10 every CI job installing ateam with `GOTOOLCHAIN=auto` failed on PR #430 (run 42859250876): `go.mod`
says `go 1.26.3` (`go.mod:3`), `actions/setup-go` installs that (`go-version-file: go.mod`, `ci.yml:33,115`,
`merge-check.yml:51,98`), ateam declares `go 1.26.4` (v0.4.14 `go.mod:3`, still true at the current pin), so the
install switched to the newest advertised patch (`go1.26.11`), whose toolchain module 404ed while it was still being
published. It hits `Required` (Go lint, Governance) and `Merge check` on `main` too.

## What changes

- `go.mod:3` → `go 1.26.4`; `README.md:77` prerequisite → `1.26.4`.
- One comment line by `ATEAM_VERSION` in `Taskfile.yml:10` (the residual above).

## Non-goals

- Editing `.github/workflows/`, `GOTOOLCHAIN` settings, or any gate file.
- `docker/sandbox.Dockerfile` `GO_FULL_VERSION` (the Go inside the agent sandbox; its builder stage uses
  `golang:1.26`), the devcontainers' Go 1.25 images, or dependency bumps.

## Impact

- CI's ateam install runs on the Go setup-go installed; a mid-publish Go patch release can no longer break it.
- Contributors need Go ≥ 1.26.4 (`task doctor` reports it); with `GOTOOLCHAIN=auto` an older Go downloads 1.26.4.

Closes #431.
