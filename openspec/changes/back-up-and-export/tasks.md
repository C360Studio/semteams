# Tasks: back up, restore and export (#532)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

## 1. Approval

- [ ] 1.1 `proposal.md`, `design.md` (D1 to D7) and the spec delta are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval

## 2. Backup

- [ ] 2.1 Merge `main` once #531 is in, and read its writer: the restore test uses it, and design.md's stream table gets any bucket it adds. Acceptance: the table matches the streams of a fresh boot.
- [ ] 2.2 `cmd/semteams/backup`: one pass, the comparison of streams and state, manifest written last, permissions, and the list of what is left out (D1, D2, D3, D7). Add `jsm.go` at `v0.5.2` or its current release, checked first. Premise: no code copies a stream today. Acceptance: integration tests on `internal/natstest` for each scenario of the first three requirements, failing first, with each change made between the two readings: a write, a key delete, an object delete, a consumer that moves on, and a bucket added. `task mutate:check` reports `detection` when the second reading is removed, when added streams are ignored, and when a stream is skipped.
- [ ] 2.3 Handle the subcommand before the flags in `run()`. Premise: `cmd/semteams/main.go:80`, and the image's entrypoint is the binary (`docker/Dockerfile`). Acceptance: a start without a subcommand, `--validate`, `--help` and `--version` behave as before, and `--help` lists the three commands.

## 3. Restore

- [ ] 3.1 Check the manifest, refuse a target with streams, restore, compare, print what expires (D3, D4). Acceptance: integration tests for each refusal scenario and for the late restore of a stream with a limit of a few seconds, and a restore that stops part-way says what to delete. `task mutate:check` reports `detection` when the missing-store check is removed.
- [ ] 3.2 The immediate round trip: the composed stack writes work with #531's writer and is stopped, then backed up, restored into a second broker and started there. Compare the streams that do not expire record by record, the earlier versions, and the platform ID, without using the manifest. Premise: `cmd/semteams/composed_restart_integration_test.go`. Acceptance: the test fails when `ENTITY_STATES` is left out of the backup, and when a bucket's earlier versions are.
- [ ] 3.3 The delayed round trip: the same restore, with the messages of every expiring stream removed before SemTeams starts, which is the state the D4 probe shows after the limit. Acceptance: SemTeams starts, and the work entities, links, settings and platform ID equal the original. The guide says what was seen to happen to an interrupted run.

## 4. Export

- [ ] 4.1 Read the work entities with SemEngine's catalog reader, add the type and the text hint, count the statements, write JSON-LD (D6). Premise: `cmd/semteams/vocab/work_programs_test.go` has the program. Acceptance: tests for all three scenarios, with the expected values written by hand. `task mutate:check` reports `detection` when one statement is dropped and when the text hint is.

## 5. Guide

- [ ] 5.1 `docs/backup.md`, linked from `docs/getting-started.md` and `docs/README.md`: the commands as run from the published image, stopping SemTeams first, what is left out, what expires, where to keep a backup and who can read it, the restore steps, the export format with an example, and that the old and restored deployments must not run together. Acceptance: the backup and restore steps are run as written against a fresh stack, with the output in the pull request.

## 6. Verify, review, archive

- [ ] 6.1 Run `task validate` on a clean tree, once no other run is using the host. Acceptance: it passes, with the result in the pull request.
- [ ] 6.2 The `go-reviewer` lane of a cross-agent review records `Verdict: APPROVE`.
- [ ] 6.3 In one documents-only commit, archive this change with every task ticked and the spec synced. Acceptance: `task spec:check` and `task test:spec` pass.
