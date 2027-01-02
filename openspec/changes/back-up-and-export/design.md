# Design: back up, restore and export (#532)

## Context

SemTeams read at `f0dc6500`, SemEngine at the pin `v0.1.0-beta.1` (`SE/`), jsm.go at `v0.5.2`. Probes ran on 2027-01-02 with a
local build, sign-in off and the pinned NATS 2.15.0 image; nothing from them is committed.

- **What is stored:** one boot of `configs/flow-bootstrap.json` creates 20 JetStream streams, KV buckets and objects included.

  | Group | Streams | Can it be rebuilt? |
  |---|---|---|
  | Graph | `ENTITY_STATES` | Only observed GitHub items |
  | Identity and settings | `semengine_config_<org>_<stem>`, `PERSONAS` | No: holds the minted platform ID and edited rules |
  | Rule progress | `RULE_STATE`, `RULE_DEADLINES` (31 d), `GRAPH_INGEST_APPLIED_SEQ` | No |
  | Runs | `AGENT_LOOPS` (24 h), `AGENT_TRAJECTORIES`, `TOOL_CALL_OUTCOMES`, `AGENT_CONTENT` objects | No |
  | Messages in flight | `AGENT`, `TOOL` (24 h), `USER` (1 h) | No, but they expire |
  | Audit | `GOVERNANCE_VERDICT_AUDIT` (90 d), `MAX_DELIVERY_EVENTS` (7 d) | No, but they expire |
  | Telemetry | `LOGS` (1 h), `METRICS`, `HEALTH`, `FLOWS` (5 min), `GRAPH_STATUS` | Not needed |

- **The platform ID matters most:** the first boot adds a random suffix to `platform.id` and stores it only in the configuration
  bucket (`SE/config/manager.go:1310-1330`). Every entity ID contains it. Entities restored without that bucket would belong
  to a deployment that no longer exists. A file with another org or `platform.id` is refused (`:1533`).
- **No past values:** `ENTITY_STATES` keeps one version (`SE/graph/kvcatalog/kvcatalog.go`, `entityStates.History = 1`). What exists
  today is each statement's source and time, and five versions of each setting and persona.
- **SemEngine has no snapshot:** no code in it calls the JetStream snapshot API. NATS has one per stream, none across streams.
- **Probe, round trip:** the `nats` tool (0.5.1) backed up all 20 streams and restored them to a second server. Messages,
  sequence numbers, KV versions with their times, and consumers matched. Only stream creation times changed. SemTeams booted
  on the restored store with the same platform ID and entity IDs, also with `LOGS`, `METRICS`, `HEALTH` and `FLOWS` left out.
  200 MB of objects took under a second each way on a local disk.
- **Probe, damage:** a truncated or altered archive fails, but leaves the streams restored so far. **With the whole
  `ENTITY_STATES` directory deleted, the restore reports success,** so the tool alone does not meet #532.
- **Files outside NATS:** configuration, portfolio, sign-in and report files (`cmd/semteams/tools/emitartifact/executor.go:111`).
- **Sign-in identities:** a stored person has a name and an ID, no account or email (`signin/person.go`), unlike #532 expected.
- **Export:** `SE/vocabulary/export` writes Turtle, N-Triples and JSON-LD. It writes no entity type, drops source and time, and
  skips a statement with an empty subject or predicate without an error (`export.go:76-77`).

**Framework alignment** (ADR-061): this adds no tool, payload, bucket, stream or journal, and does not touch SemEngine's durability
work (SemEngine #24). It copies buckets that SemEngine owns unchanged, and restores them only where no SemTeams runs.

## Goals / Non-Goals

Goal: the published image, the deployment's files and a backup are enough to get it back. Non-goals are in the proposal.

## Decisions

### D1. What a backup holds

- **A (recommended): every stream in the account except a named list,** the five telemetry streams. Cost: larger backups that hold chats
  and agent content. **Adopter seam:** do nothing and a new bucket is backed up; add to the list only what a boot recreates.
- **B: a named list of what to keep.** Smaller, but a bucket that #531 or #533 adds is lost until someone adds it here.
  Without `RULE_STATE`, which says what each rule already matched, old records could look new to the rules.

### D2. Consistency across streams

- **A (recommended): SemTeams and every other writer and consumer stopped, NATS running, one pass.** Read the list of included streams
  and the state of each: creation time, last sequence, message count where nothing expires, and each consumer's position. Copy,
  then read again. A stream added, removed or changed, or a read that did not finish, fails the backup with no manifest and
  names the difference. Cost: SemTeams is down for the copy.
- **B: back up a live deployment,** with retries. No downtime, but equal readings do not prove that the copies belong together.
- **Adopter seam:** stopping is the operator's step. The comparison catches a forgotten SemTeams that is working, not an idle one:
  in a 30 s probe an idle one moved only telemetry streams. Probe: a key delete, a key purge and an object delete each move the last sequence.

### D3. Knowing that a backup is whole

- **A (recommended): a `manifest.json` written last,** through a rename. It lists each stream with its last sequence, message count and
  the SHA-256 of its files, plus the platform ID, the SemTeams and NATS versions and the time. Restore checks it all before it
  writes. No manifest means not finished.
- **B: rely on the checks in each archive.** A missing stream goes unnoticed. **Adopter seam:** the manifest detects damage, not
  tampering: whoever can edit the backup can edit it.

### D4. Restore

- **A (recommended): only into an account with no streams.** Afterwards compare each stream with the manifest: the last
  sequence exactly, and the message count exactly for streams that do not expire. A failure part-way says to delete the
  NATS storage and start again. A different SemTeams version gives a warning, because #532 leaves upgrades out.
  **B: replace what is there.** One wrong address would destroy a live deployment.
- **Short-lived streams keep their limits.** Probe: a bucket with a 4 s limit, restored after 6 s, came back with its last sequence and
  consumer position and lost its messages within a second. So a restore promises the streams, their last sequences, and exact
  counts where nothing expires. It does not promise chat messages after 1 h, or loop records and queued work after 24 h.
- **Interrupted work** can repeat, model calls included, or need the operator. Restore prints this with each stream that expires.
- **Adopter seam:** never run the old and the restored deployment together; they share one platform ID.

### D5. Where the code lives

- **A (recommended): subcommands of `semteams`, with `github.com/nats-io/jsm.go`** for the copy protocol. Publication is image-only,
  so an operator already has it. Cost: a dependency that brings parts of nats-server, and a binary of 38.5 MB instead of 35.5 MB.
- **B: our own protocol code.** No dependency, but we would follow NATS's archive formats ourselves. **C: a script around the
  `nats` tool.** Least Go, but the tool is not in the image, and the manifest would be shell code.
- **Address:** `SEMTEAMS_NATS_URLS`, required. An account with no SemTeams configuration bucket is refused, as a wrong address.
- **Adopter seam:** the subcommand is handled before the flags in `run()`; a start without one is unchanged.

### D6. Export format

- **A (recommended): JSON-LD,** from SemEngine's exporter and the addresses in `work-vocabulary`. It keeps links, whole-number money and
  dates, and is plain JSON to other tools. We add each entity's type, which the exporter leaves out.
- **B: CSV,** one file for each kind. It opens in a spreadsheet, but links need their own file and every new field changes the columns.
- **Text stays text:** a value whose predicate is declared a string, and that has no hint, gets the `xsd:string` hint on export.
  Probe: without it a title that is only a web address, or looks like an entity ID, becomes a link; with it both stay text and
  a real entity link is still a link. `work.source.url` is exported as text too.
- **Scope:** every entity whose type starts `work.`. An entity that cannot be read, or a statement the exporter would skip, fails
  the export. Costs are included: the file goes to the operator, not to a model.
- **Adopter seam:** a new `work.` type or predicate is exported without a change here.

### D7. Keeping it safe

- **A (recommended): directory mode 0700, files 0600, no encryption,** and a guide that says to use an encrypted disk.
- **B: encrypt with a passphrase.** Protects a copied file, but a lost passphrase is a lost backup.

## Risks / Trade-offs

- How each kind of interrupted run behaves after a delayed restore is not probed; task 3.3 tests that SemTeams starts and work is intact.
- Speed was measured on a local disk only, and restoring into another NATS version is untested.

## Migration Plan

None: it changes no stored data. Rollback is a revert.

## Open Questions

None.
