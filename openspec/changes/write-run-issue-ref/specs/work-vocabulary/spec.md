## MODIFIED Requirements

### Requirement: The run-to-issue reference is declared

SemTeams SHALL declare `run.issue.ref` as a string holding `owner/repo#number`, with owner and repository spelled as the
portfolio file spells them. It SHALL be on a run, or on the coordinator loop that a work-scoped message started, and name
the one GitHub issue the work was started for.

#### Scenario: A rule may name it

- **GIVEN** the registered vocabulary
- **WHEN** SemEngine checks whether a rule may use `run.issue.ref`
- **THEN** the check passes
