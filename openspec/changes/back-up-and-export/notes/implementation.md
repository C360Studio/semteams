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
