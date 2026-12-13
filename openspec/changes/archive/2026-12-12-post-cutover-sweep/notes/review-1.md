# Review round 1 evidence (local runs on the author's host)

## 5.1 Standalone broker lifecycle

`task --dry dev:nats:start` and `dev:nats:status` now render `docker ps -a --format '{{.Names}}'` and
`--format "table {{.Status}}\t{{.Ports}}"`; before the fix Task consumed the template and printed `--format ''`.
The full lifecycle ran on a disposable `semstreams-nats` created by this run, with ports 4222/8222 free and no
earlier container present:

- `task dev:nats:start` created it; `docker inspect semstreams-nats --format '{{.Config.Image}}'` printed
  `nats:2.15.0-alpine@sha256:ac8f88a6494bffc2c2a5289a0ca61cb28a9145c11ba5677cf24265d07f46d8d4`.
- `task dev:nats:status` printed `[OK] NATS is running` with status and ports.
- `task dev:nats:stop`, then status printed `[--] NATS is not running`.
- A second `task dev:nats:start` restarted the existing container (`docker start` path, exit 0, no name conflict).
- `task dev:nats:clean` removed it; `docker ps -a --filter name=semstreams-nats` listed nothing.

## 5.2 new-payload example

The skill's four Go blocks were written verbatim into a scratch module outside the repository (`types.go`,
`payload_registry.go`, `types_test.go`, requiring SemEngine `v0.1.0-alpha.16`) and run with Go 1.26.11:

- As written: `--- PASS: TestYourMessage_RoundTrip`.
- Mutant, registration `Version: "v2"`: `--- FAIL` with `PayloadRegistry.Register: schema consistency check failed`
  (detection).
- Mutant, `RegisterPayloads` not called: `BaseMessage.UnmarshalJSON: payload type lookup failed: unregistered payload
  type: yourdomain.your_category.v1` (detection). The skill's troubleshooting rows quote both errors.
