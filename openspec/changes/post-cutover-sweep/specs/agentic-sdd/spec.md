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
