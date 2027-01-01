# Tasks: work vocabulary pack (#490)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

## 1. Approval

- [x] 1.1 `proposal.md`, `design.md` (D1 to D7) and the spec delta are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit.

## 2. Vocabulary

- [x] 2.1 Failing tests first, in `cmd/semteams/vocab/work_test.go`: the declared names and datatypes, registering twice, a conflicting datatype, the two alias predicates, the IRIs and superclasses with the expected addresses written out as text, and `run.issue.ref`. Update the count in `vocab_test.go` from 38 to 60. Premise: `vocab_test.go:226`. Acceptance: they fail before 2.2 and pass after it.
- [x] 2.2 Add the pack in `cmd/semteams/vocab/work.go` with a constant for each name and for the five CCO IRIs, citing the `semvocab/catalog/cco` symbols at `v0.2.2`, registered by `vocab.Register` through `vocabulary.RegisterPack`. Put `run.issue.ref` in the existing table. Each description says the value format, and the comments on `WorkNamespace` and on the predicate constants in `work.go` say that the namespace is local and how to use `Source` (D5). Premise: `vocab.go:36-44`. Acceptance: 2.1 passes, `go.mod` and `go.sum` are unchanged, and `task mutate:check` reports `detection` for a changed datatype, a dropped alias and two predicates given one IRI.

## 3. Reference programs

- [x] 3.1 Write both programs in `cmd/semteams/vocab/work_programs_test.go`. The C360 one is built from `configs/portfolio-c360.json` through `portfolio.LoadFile`; the hardware-plus-software one is invented and names no real customer. Acceptance: one check covers both, the expected answers are written out by hand, and the check fails on an undeclared predicate, a missing authority, a cost given as a fraction, and the quote and the receipt swapped between the estimate and the actual.
- [x] 3.2 Test that the cost and the date survive the stored JSON form and RDF export. Acceptance: it fails when the datatype of the cost is removed, and when the date loses its hint.

## 4. Verify, review, archive

- [x] 4.1 Run `task validate` on a clean tree, once no other run is using the host. Acceptance: it passes, with the result in the pull request.
- [x] 4.2 The `go-reviewer` lane of a cross-agent review records `Verdict: APPROVE`.
- [x] 4.3 In one documents-only commit, archive this change with every task ticked and the spec synced. Acceptance: `task spec:check` and `task test:spec` pass.
