# Framework adoption specification

## Purpose

Define evidence-backed framework adoption and native autoresearch return contracts while keeping SemTeams
qualification and SemSource readiness independent; the SemEngine cutover itself is recorded by ADR-065.
## Requirements
### Requirement: Frozen framework adoption preserves qualified product behavior

SemTeams SHALL pin the owner-selected SemEngine module (`v0.1.0-alpha.16`, `fc5b464e9a921702b0ab50a9589830023b2132f5`)
and qualify its live product composition using recorded baseline evidence and isolated infrastructure before asserting
compatibility. The frozen SemStreams pin (`8b99efe9c66a4faa4fa509f9f62cc6bad8392128`) SHALL remain the historical
baseline and the provenance of the absorbed agent runtime.

#### Scenario: Exact engine dependency

- **GIVEN** the owner-selected SemEngine tag `v0.1.0-alpha.16`
- **WHEN** the product dependency is resolved
- **THEN** it resolves to `github.com/c360studio/semengine v0.1.0-alpha.16` without a local replacement
- **AND** the frozen SemStreams module `v1.0.0-beta.162.0.20260930150212-8b99efe9c66a` is not a dependency and is named only as baseline and donor provenance

#### Scenario: Honest qualification and approval boundaries

- **GIVEN** research and autoresearch are the live product packs
- **WHEN** compatibility is qualified
- **THEN** routing, fan-out/join/review, terminal and cancellation behavior, approval and sandbox boundaries,
  trajectory access, and graph/UI behavior have explicit observed outcomes or named qualification gaps
- **AND** unavailable evidence bodies are not represented as restored artifact rendering
- **AND** approval policy remains fail-closed and sandbox attestation is not bypassed

#### Scenario: Independent ecosystem adoption

- **GIVEN** SemSource dogfooding has its own readiness contract and SemEngine is the adopted consumer engine
- **WHEN** a SemEngine re-pin or ecosystem change is reviewed
- **THEN** dependency measurements inform each re-pin without automatically expanding its scope
- **AND** SemSource-backed dogfooding stays held until SemSource is ready

#### Scenario: Post-v0.3.0 SemEngine port acceptance floor

- **GIVEN** `main` after Milestone 1 preparation (`#398`–`#402`) on frozen SemStreams `v1.0.0-beta.162.0.20260930150212-8b99efe9c66a` (`8b99efe9c66a4faa4fa509f9f62cc6bad8392128`)
- **WHEN** the SemEngine port acceptance floor is recorded under `docs/migrations/semengine-port-baseline/` and referenced from `docs/migrations/semengine-port-ledger.md`
- **THEN** exact commit SHAs, NATS broker versions and content-addressed image digests, Go unit/contract and `-p 1` integration counts (including `#289`, `#293`, and `#295`), UI Vitest counts, mock-LLM Playwright E2E and boundary outcomes, the 9-finding startup composition diagnostic ledger on the 9-factory catalog, and cold-start `/teams-dispatch/loops` `503` readiness behavior are recorded reproducibly as the historical baseline
- **AND** pre-existing E2E harness or spec defects on `main` (`#420`) and parked donor exclusions remain explicitly attributed rather than represented as passing or misattributed to SemEngine during Milestones 3 and 4

#### Scenario: Carried donor runtime preserves its tested behavior

- **GIVEN** agent-runtime packages absorbed under `internal/` from the frozen SemStreams pin with their donor tests
- **WHEN** those carried tests run on SemEngine
- **THEN** the absorbed runtime retains the behavior they test, except for swap adaptations recorded in the `semengine-swap` change notes
- **AND** each carried test is marked as inherited coverage carried from the frozen pin, distinct from new qualification tests

### Requirement: Autoresearch returns use the run's authoritative origin

SemTeams SHALL deliver approved results, descended clarification and non-budgeted failure reports through the
existing run origin using native typed coordinator ancestry, without moving iteration-state ownership or requiring
SemStreams changes. An operator retry run SHALL be its own origin, and a parent link alone SHALL never authorize
forwarding.

#### Scenario: Approved result preserves current run association

- **GIVEN** an autoresearch run completed after reviewer approval
- **AND** its origin coordinator also carries an older inherited run anchor
- **WHEN** the category return rules publish the result coordinator
- **THEN** native parent and run identifiers name the current run's origin loop
- **AND** the run's existing origin and terminal phase remain unchanged
- **AND** typed dispatch delivers the reply to that origin's user channel

#### Scenario: Return authorization and failure accounting

- **GIVEN** a category source emits a return fact
- **WHEN** the run is evaluated for forwarding
- **THEN** exactly one source and one canonical same-authority, same-instance origin are required
- **AND** approved, clarification and failure facts require completed, executing and failed phases respectively
- **AND** a cancelled run does not qualify
- **AND** a budgeted execute failure consumes its existing iteration budget without producing a run-failure reply

#### Scenario: Existing state and replay semantics remain explicit

- **GIVEN** the run owns its cap, journal, empirical best and stop state
- **WHEN** result handoff or persisted rule-state replay occurs
- **THEN** it does not rearm the iteration driver or duplicate a persisted return action
- **AND** configured caps above three remain governed by the run cap
- **AND** no transactional publication guarantee is asserted across a publication/state-persistence crash

#### Scenario: Linked retry run returns through its own entry step

- **GIVEN** an operator retry run R whose origin is its own self-rooted `autoresearch-baseline` loop
  (`agent.loop.run` equals R, parent loop is the original coordinator C, `agent.run.parent-entity-id` names the failed run)
- **WHEN** R reaches an approved result, a descended clarification or a non-budgeted failure
- **THEN** the unchanged same-instance return rules stamp the reply on R's origin loop
- **AND** a result, clarification or failure coordinator is published with parent and run identifiers naming R
- **AND** typed dispatch delivers the reply to C's user channel
- **AND** no return fact is written on C or on the failed run

