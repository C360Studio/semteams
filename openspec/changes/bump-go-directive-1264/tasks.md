# Tasks: raise go.mod to go 1.26.4 (#431)

## 1. Approval

- [ ] 1.1 Approve `proposal.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 Set `go 1.26.4` at `go.mod:3` and `1.26.4` at `README.md:77`; add a comment by `ATEAM_VERSION` (`Taskfile.yml:10`) saying a pin whose `go` line exceeds `go.mod`'s needs `go.mod` raised in the same change (#431). Acceptance: `go mod tidy -diff` prints nothing; `task doctor` reports `go 1.26.4 (go.mod: 1.26.4)`; `go version -m "$(go env GOPATH)/bin/ateam"` after `GOTOOLCHAIN=go1.26.4 go install github.com/c360studio/ateam/cmd/ateam@v0.4.14` shows `go1.26.4`.

## 3. Gates, review and archive

- [ ] 3.1 Run `task validate` on a clean tree; once the PR is ready, confirm from the `Repository CI` and `Merge check` logs at the head that the `Install pinned` steps print no `switching to go` line. Acceptance: both quoted in the PR's `Review request`; request a cross-agent `go-reviewer` review (`go.mod` makes this a code PR, protocol § 4).
- [ ] 3.2 After the approving review record, archive this change (`openspec archive bump-go-directive-1264`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
