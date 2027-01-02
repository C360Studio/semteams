# Back up, restore and export a deployment (#532)

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:841dcc9feaf0

Track: `design`: it adds spec Requirements. Closes #532 (PR #538), part of #492, and merges after #531. It changes no gate
file (protocol § 2 *Gate files*), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **A backup holds everything SemTeams stores, except logs and health readings.** You get chats, runs, approvals and agent
  results as well as work. The other option is a hand-picked list, which would silently miss whatever the next feature stores.
- **You stop SemTeams before a backup and start it again afterwards.** NATS keeps running. The command makes one copy, and fails if
  it sees that anything changed meanwhile. It cannot prove that SemTeams is stopped, so that step is yours. The other option, a
  backup while SemTeams runs, cannot promise copies that belong together.
- **A backup that is damaged or not finished is refused,** before anything is restored from it. A failed or interrupted backup
  ends with an error.
- **Restore works only on empty storage,** and never mixes with or overwrites what is there.
- **Work, links, settings and finished runs come back. Some running work may not.** Chat messages waiting to be handled are kept for one hour and the
  live state of a run for one day, in a backup as in normal use. After a later restore they are gone. A run that was interrupted can
  do its work again, model calls included, or need you to start it again. The command says so each time.
- **The commands are part of the SemTeams program,** so the published image is all you need. This adds NATS's own management
  library as a dependency and makes the program about 3 MB larger. The other option is a script around NATS's separate tool.
- **The export is one JSON file with standard web addresses for its terms.** Programs and scripts can read it; a spreadsheet
  cannot open it directly. If you plan to open exports in a spreadsheet, name CSV instead. The export has current values only:
  who changed something, and when, is in the backup and not in the export.
- **Files outside SemTeams' storage are not in the backup:** the configuration, portfolio and sign-in files, secrets, and the
  report files that agents write. The command lists them each time, and the guide says to copy them yourself.
- **A backup is not encrypted.** Only the account that made it can read it, and the guide says to keep it on an encrypted disk.
  It holds names, chats, document text and later costs. It does not hold anyone's sign-in account; that is in the sign-in file.

## Why

Nothing today can copy a SemTeams deployment or bring one back. Items read from GitHub can be read again. Native tasks, links
people make and costs will exist only in SemTeams, so #492 puts this before the first of them is written.

## What changes

- **Three commands:** `semteams backup <dir>`, `semteams restore <dir>` and `semteams export <file>`.
- **A guide page,** `docs/backup.md`: how to run them, what is left out, how to keep a backup, and how to restore.
- **A new spec capability,** `backup-and-export`.
- **Tests** that back up a stopped stack and restore it into an empty one, at once and after short-lived data has expired.

## Non-goals

- Scheduled or off-site backup, and moving a deployment between versions.
- Importing an export. Restore reads backups only.
- Restoring part of a backup, or merging two deployments.
- Recording who changed a value. SemEngine keeps only the current value, so #533 adds that record. The backup will include it
  without a change here, and #533 adds it to the restore test.
- Writing costs. The export handles them, but nothing stores one yet.
