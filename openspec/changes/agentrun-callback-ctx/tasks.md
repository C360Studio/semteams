# Tasks: milestone callbacks run under Start's ctx again (#457)

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md` and `design.md` (D1, D2) at the digest `task spec:queue` prints. The fix-or-disclose
  choice is the owner's (protocol § 4 *Hold-my-beer*), so no judge approves it.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Fix

- [ ] 2.1 D1: `consumeLane` takes `runCtx` and runs each delivery on a ctx that ends with `msgCtx` or `runCtx`
  (`internal/agentic/agentrun/milestone_settlement.go:258-277`; callers `agentrun.go:1001,1065` and the internal
  tests). Acceptance: `go build ./...`; existing `internal/agentic/agentrun` tests pass.
- [ ] 2.2 Re-check the Start doc comment (`agentrun.go:932-935`) against the new behavior; name SemEngine's
  per-message timeout as the other bound. Acceptance: review.
- [ ] 2.3 D1/D2 test: drive `consumeLane` with a handler blocked on `ctx.Done()`, cancel `runCtx`, assert the handler
  returns and the message is NAKed with `milestoneRetryDelay` (oracle: the settlement the fake message records), and
  that a live `runCtx` leaves the handler running until `msgCtx` ends. Cites the `framework-adoption` Requirement.
  Acceptance: `task mutate:check` detection with the merge removed.

## 3. Land

- [ ] 3.1 `task validate` on a clean tree; review request (`go-reviewer`, cross-agent).
- [ ] 3.2 Archive the change (`openspec archive agentrun-callback-ctx`) after `Verdict: APPROVE`.
