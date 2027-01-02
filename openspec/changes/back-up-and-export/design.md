# Design: back up, restore and export (#532)

## Context

SemTeams read at `f0dc6500`, SemEngine at the pin `v0.1.0-beta.1` (`SE/`), jsm.go at `v0.5.2`. Probes ran on 2027-01-02 with a
local build, sign-in off and the pinned NATS 2.15.0 image; nothing from them is committed.

- **What is stored:** one boot of `configs/flow-bootstrap.json` creates 20 JetStream streams (KV buckets and the object store
  are streams too).

  | Group | Streams | Can it be rebuilt? |
  |---|---|---|
  | Graph | `ENTITY_STATES` | Only observed GitHub items |
  | Identity and settings | `semengine_config_<org>_<stem>`, `PERSONAS` | No: holds the minted platform ID and edited rules |
  | Rule progress | `RULE_STATE`, `RULE_DEADLINES`, `GRAPH_INGEST_APPLIED_SEQ` | No |
  | Runs | `AGENT_LOOPS` (24 h), `AGENT_TRAJECTORIES`, `TOOL_CALL_OUTCOMES`, `AGENT_CONTENT` objects | No |
  | Messages in flight | `AGENT`, `TOOL` (24 h), `USER` (1 h) | No, but they expire |
  | Audit | `GOVERNANCE_VERDICT_AUDIT` (90 d), `MAX_DELIVERY_EVENTS` (7 d) | No, but they expire |
  | Telemetry | `LOGS` (1 h), `METRICS`, `HEALTH`, `FLOWS` (5 min), `GRAPH_STATUS` | Not needed |

- **The platform ID matters most:** the first boot adds a random suffix to `platform.id` and stores it only in the configuration
  bucket (`SE/config/manager.go:1310-1330`). Every entity ID contains it. Entities restored without that bucket would belong
  to a deployment that no longer exists. A file with another org or `platform.id` is refused (`:1533`).
- **No past values:** `ENTITY_STATES` keeps one version (`SE/graph/kvcatalog/kvcatalog.go`, `entityStates.History = 1`). What exists
  today is each statement's source and time, and five versions of each setting and persona.
- **SemEngine has no snapshot** of a bucket or across buckets: no code in it calls the JetStream snapshot API. NATS offers one
  per stream, and nothing across streams.
- **Probe, round trip:** the `nats` tool (0.5.1) backed up all 20 streams and restored them to a second server. Messages,
  sequence numbers, KV versions with their times, and consumers matched. Only stream creation times changed. SemTeams booted
  on the restored store with the same platform ID and entity IDs, also with `LOGS`, `METRICS`, `HEALTH` and `FLOWS` left out.
  200 MB of objects took under a second each way on a local disk.
- **Probe, damage:** a truncated or altered archive fails, but leaves the streams restored so far. **With the whole
  `ENTITY_STATES` directory deleted, the restore reports success,** so the tool alone does not meet #532.
- **Probe, idle:** over 30 s with no work, only `LOGS`, `METRICS`, `HEALTH` and `GRAPH_STATUS` moved.
- **Files outside NATS:** the configuration, portfolio and sign-in files, and report files
  (`cmd/semteams/tools/emitartifact/executor.go:111`, `SEMTEAMS_RESEARCH_ARTIFACT_DIR`).
- **Sign-in identities:** a stored person has a name and an ID, no account or email (`signin/person.go`), unlike #532 expected.
- **Export:** `SE/vocabulary/export` writes Turtle, N-Triples and JSON-LD. It writes no entity type, drops source and time, and
  skips a statement with an empty subject or predicate without an error (`export.go:76-77`).

**Framework alignment** (ADR-061): this adds no tool, payload, bucket, stream or journal, and does not touch SemEngine's durability
work (SemEngine #24). It copies buckets that SemEngine owns unchanged, and restores them only where no SemTeams runs.

## Goals / Non-Goals

Goal: the published image, the deployment's files and a backup are enough to get it back. Non-goals are in the proposal.

## Decisions

### D1. What a backup holds

- **A (recommended): every stream in the account except a named list,** the five telemetry streams. A new bucket is included
  without a change here. Cost: larger backups that hold chats and agent content.
- **B: a named list of what to keep.** Smaller, but a bucket that #531 or #533 adds is lost until someone adds it here.
  Without `RULE_STATE`, which says what each rule already matched, old records could look new to the rules.
- **Adopter seam:** do nothing and a new bucket is backed up. Add to the list only what a boot recreates.

### D2. Consistency across streams

- **A (recommended): compare before and after.** Read every included stream's last sequence, copy them all, read again. If all are
  equal, no write happened during the copy, so the copies belong together. Otherwise start again, three tries in all, then fail and
  name the streams that moved. It works while SemTeams is idle. Cost: a busy deployment must be stopped.
- **B: always require a stop.** Simpler to explain, but the command cannot tell reliably whether SemTeams is stopped. **C: no
  check.** A run could be in one stream and missing from another, with no sign of it.
- **Adopter seam:** the check sees writes, not expiry. That a delete also moves the last sequence is not probed; task 2.2 tests it.

### D3. Knowing that a backup is whole

- **A (recommended): a `manifest.json` written last,** through a rename. It lists each stream with its last sequence, message count and
  the SHA-256 of its files, plus the platform ID, the SemTeams and NATS versions and the time. Restore checks it all before it
  writes. No manifest means not finished.
- **B: rely on the checks in each archive.** The probe shows that a missing stream goes unnoticed.
- **Adopter seam:** the manifest detects damage, not tampering: whoever can edit the backup can edit the manifest.

### D4. Restore

- **A (recommended): only into an account with no streams.** Afterwards compare each stream with the manifest: the last
  sequence exactly, and the message count exactly for streams that do not expire. A failure part-way says to delete the
  NATS storage and start again. A different SemTeams version gives a warning, because #532 leaves upgrades out.
- **B: replace what is there.** One wrong address would destroy a live deployment.
- **Messages in flight are restored,** so a run continues as it does after a restart. Without them an
  active run could wait for ever. Cost: work done between the backup and the failure is done again, model calls included.
- **Adopter seam:** never run the old and the restored deployment together; both have the same platform ID.

### D5. Where the code lives

- **A (recommended): subcommands of `semteams`, with `github.com/nats-io/jsm.go`** for the copy protocol. Publication is image-only,
  so an operator already has it. Cost: a dependency that brings parts of nats-server, and a binary of 38.5 MB instead of 35.5 MB.
- **B: subcommands with our own protocol code.** No dependency, but we would follow NATS's archive formats ourselves.
- **C: a script around the `nats` tool.** Least Go, but it is not in the image, and the manifest would be shell code.
- **Address:** `SEMTEAMS_NATS_URLS`, required. Backup refuses an account with no SemTeams configuration bucket, so a wrong address does
  not give a valid-looking empty backup.
- **Adopter seam:** the subcommand is handled before the flags in `run()`; a start without one is unchanged.

### D6. Export format

- **A (recommended): JSON-LD,** from SemEngine's exporter and the addresses in `work-vocabulary`. It keeps links, whole-number money and
  dates, and is plain JSON to other tools. We add each entity's type, which the exporter leaves out.
- **B: CSV,** one file for each kind. It opens in a spreadsheet, but links need their own file and every new field changes the columns.
- **Scope:** every entity whose type starts `work.`. An entity that cannot be read, or a statement the exporter would skip, fails
  the export. Costs are included: the file goes to the operator, not to a model.
- **Adopter seam:** a new `work.` type or predicate is exported without a change here.

### D7. Keeping it safe

- **A (recommended): directory mode 0700, files 0600, no encryption,** and a guide that says to use an encrypted disk.
- **B: encrypt with a passphrase.** Protects a copied file, but a lost passphrase is a lost backup.

## Risks / Trade-offs

- The exporter writes a text value that is itself a web address as a link. A task titled with only an address exports that way.
- Speed was measured on a local disk only, and restoring into another NATS version is untested.

## Migration Plan

None: it changes no stored data. Rollback is a revert.

## Open Questions

None.
