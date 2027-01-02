# Notes: choices the design does not spell out

- **Consumers (D2):** only durable consumers are compared and counted. The others belong to a client's session and go away by
  themselves, so they would make a good backup fail.
- **Checksums:** the copy asks NATS to check every stored message first, so a store that is already damaged fails the backup.
- **After a failed backup** the copied streams are deleted, because they hold private data. The empty directory stays.
- **Streams that expire:** a stream counts as one when it has an age limit or allows a limit for each message.
- **Another NATS version** gives a warning on restore, like another SemTeams version.
- **Export shape (D6):** SemEngine's exporter drops the `@graph` list when there is only one entity. We always write the list, so a
  reader needs one shape. A deployment with sign-in off has exactly one work entity.
- **Export of an undeclared type** fails and names the entity. Without a declaration there is no address for its type.
- **Statement count:** it is taken from the written document, not from the exporter, and compared with what went in.
- **Citations:** tests cite `backup-and-export / <Requirement>`, which resolves before and after the archive commit.

## After #531 merged (`4e2cc42a`)

- **Stream table (2.1):** a fresh boot with the work observation on made the same 20 streams as the table in design.md, with the same
  limits, so the design is unchanged. #531 writes only to `ENTITY_STATES`.
- **Round trip (3.2, 3.3):** `TestABackupBringsWorkBack` uses #531's observation and link routes. It reads the records from both servers
  itself and not from the manifest. The late case purges every stream with a limit before SemTeams starts.
- **Interrupted run (3.3), a probe and not a test:** a graceful stop waits for the model call in flight, so an in-process test cannot
  stop in the middle of one. The `semteams` program ran the `research-fanout` journey with the mock model. The model held the gather
  steps' calls, and SemTeams was sent SIGTERM and killed 10 s later. Restored at once, the calls were sent again when the queue's wait
  of 2 minutes had passed, and both steps failed with `loop timeout exceeded` (`internal/agentic/loop/handlers.go`). The run became
  `failed`. That configuration allows a step 60 s and the shipped one 300 s. Restored with the expiring streams empty, no model was
  asked in 20 s and the run stayed `executing`. A restart without a restore was not probed.
- **A link stated twice:** GitHub and a person can state one link (#531). The export keeps both statements.
