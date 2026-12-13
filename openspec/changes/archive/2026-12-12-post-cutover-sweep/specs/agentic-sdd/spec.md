## MODIFIED Requirements

### Requirement: Governed State Instead Of Private Workflow Buckets

The system SHALL represent live routing and category progress through SemEngine graph facts, lifecycle, component
ports, rules, and registered payload contracts rather than a product-local workflow bucket.

#### Scenario: Research rules fan out and join through governed state

- GIVEN the coordinator emits `research`
- WHEN the research pack plans and gathers evidence
- THEN bounded gatherer loops may fan out and synthesis waits for their required completion facts
- AND approved synthesis returns to the coordinator with recoverable source evidence

#### Scenario: Rules and UI share run authority

- GIVEN a research or autoresearch run is active
- WHEN rules or UI status models inspect it
- THEN they read current graph and lifecycle facts
- AND no private SemTeams planning bucket becomes a second authority

### Requirement: Run Health Surface

The system SHALL describe run and trajectory evidence according to the surfaces actually available: SemEngine serves
graph queries, and the UI reads trajectory pages from SemTeams via `GET /trajectory-gateway/trajectories/{loopId}`.

#### Scenario: Trajectory facts omit evidence bodies

- GIVEN the UI reads a trajectory page from the SemTeams trajectory gateway
- WHEN the page returns its facts
- THEN the UI receives bounded previews and `StorageReference` values rather than tool-argument evidence bodies
- AND ArtifactCard content, artifact-context handoff, rich model prose, and proof-card rendering are not claimed live

#### Scenario: Terminal lifecycle remains visible

- GIVEN a live research or autoresearch run completes or fails
- WHEN the UI and rules inspect its graph state
- THEN the run outcome and lifecycle phase remain observable
- AND absence of an evidence body is not interpreted as successful artifact rendering
