# Back up, restore and export

SemTeams keeps its work in NATS. Three commands of the `semteams` program copy it, bring it back, or write it to a file for other
programs:

| Command | What it does |
|---|---|
| `semteams backup <dir>` | Copies everything SemTeams stores to a new directory |
| `semteams restore <dir>` | Fills an empty NATS server from a backup |
| `semteams export <file>` | Writes work items, projects, programs, goals, links, people and costs to one JSON-LD file |

Each one reads the address of the NATS server from `SEMTEAMS_NATS_URLS` and exits with an error when anything goes wrong.

The examples use the container image. `<network>` is the Docker network NATS is on, `nats` is its name there, and `<version>` is
the version you run. Create the directory for backups once:

```bash
mkdir -p -m 700 ~/semteams-backups
```

With the program itself, leave out the Docker part: `SEMTEAMS_NATS_URLS=nats://localhost:4222 semteams backup ~/semteams-backups/monday`.

## Take a backup

1. **Stop SemTeams** and anything else that uses this NATS server. **Leave NATS running.**
2. Run the backup into a directory that does not exist yet:

   ```bash
   docker run --rm --user "$(id -u):$(id -g)" --network <network> \
     -e SEMTEAMS_NATS_URLS=nats://nats:4222 -v ~/semteams-backups:/backups \
     ghcr.io/c360studio/semteams:<version> backup /backups/2027-01-02
   ```

3. Check that it ends with `Backed up <platform ID>`, then start SemTeams again.

The command compares every store before and after the copy, and fails if something changed. That catches a SemTeams that is busy. It
cannot prove that SemTeams is stopped, because one with nothing to do changes nothing.

A backup that failed or was interrupted has no `manifest.json`, and restore refuses it.

### What is not in it

- **Your files:** the configuration file, the portfolio file (`SEMTEAMS_PORTFOLIO_PATH`) and the sign-in file (`SEMTEAMS_SIGN_IN`). You
  need the same configuration file to start a restored deployment: its `platform.org` and `platform.id` must match.
- **Secrets:** the sign-in client secret, the GitHub token and model API keys.
- **Report files** that agents wrote to disk, in the directories that `SEMTEAMS_RESEARCH_ARTIFACT_DIR`, `SEMTEAMS_PLAN_DIR` and
  `SEMTEAMS_AUTORESEARCH_ARTIFACT_DIR` name.
- **Logs, metrics and health readings.**

Copy the first three yourself, and keep secrets where you keep other secrets.

### Keep it safe

A backup is not encrypted. It holds people's names, chats, document text that agents read, and costs once SemTeams stores them. It
does not hold anyone's sign-in account: that is in the sign-in file. Only the account that made the backup can read it. Keep it
on an encrypted disk, on another machine than the one that runs SemTeams.

More NATS servers are not a backup. In a cluster, a deletion or a mistake reaches every copy. SemTeams also gains nothing from a
cluster today, because SemEngine creates its stores with one copy each
([semengine#1253](https://github.com/C360Studio/semengine/issues/1253)).

## Restore

1. Start NATS with **empty storage**, in the version that `manifest.json` names as `nats_version`. Do not start SemTeams.
2. Run the restore:

   ```bash
   docker run --rm --user "$(id -u):$(id -g)" --network <network> \
     -e SEMTEAMS_NATS_URLS=nats://nats:4222 -v ~/semteams-backups:/backups \
     ghcr.io/c360studio/semteams:<version> restore /backups/2027-01-02
   ```

3. Check that it ends with `Restored <platform ID>` and the list of streams that expire.
4. Start SemTeams with your own configuration, portfolio and sign-in files, in the version that made the backup.

Restore checks the whole backup before it writes, and refuses a server that holds anything. If it stops part-way, delete the NATS
storage and run it again.

**Do not run the old and the restored deployment at the same time.** They have the same platform ID.

### What does not come back

Work, links, settings and finished runs come back. Some stores keep messages for a limited time, in a backup as in normal use:

| Kept for | What |
|---|---|
| 1 hour | Chat messages waiting to be handled |
| 24 hours | The live state of runs, and their waiting model and tool calls |
| 7 days | Notices of messages that could not be handled |
| 31 days | Timers that rules set |
| 90 days | The record of governance verdicts |

After a restore, anything older is gone.

**A run that was working when SemTeams stopped** usually has to be started again: send the request again. This is what a research run
did that was killed during a model call:

- **Restored within 24 hours:** the model call was sent again, two minutes after the stop at the earliest. But the time that a step may
  take goes on counting while SemTeams is down. Here it had run out, so the step failed and the run ended as `failed`. The limit is
  the `timeout` of `teams-loop` in the configuration file, 5 minutes as shipped.
- **Restored after 24 hours:** no model was asked, and the run still shows as `executing`.

So let runs finish before you stop SemTeams for a backup.

## Export

```bash
docker run --rm --user "$(id -u):$(id -g)" --network <network> \
  -e SEMTEAMS_NATS_URLS=nats://nats:4222 -v ~/semteams-backups:/backups \
  ghcr.io/c360studio/semteams:<version> export /backups/work.jsonld
```

SemTeams can keep running. The file must not exist yet. It has current values only: who changed something, and when, is in a backup
and not in an export. An export cannot be restored. It can hold costs and names, so look after it like a backup.

### The format

The file is [JSON-LD](https://www.w3.org/TR/json-ld11/), which any JSON parser reads. `@graph` is the list of entities:

```json
{
  "@context": {
    "dc": "http://purl.org/dc/terms/",
    "rdf": "http://www.w3.org/1999/02/22-rdf-syntax-ns#",
    "xsd": "http://www.w3.org/2001/XMLSchema#"
  },
  "@graph": [
    {
      "@id": "https://semengine.semanticstream.ing/entities/acme/dep1/semteams/work/item/motors",
      "rdf:type": { "@id": "https://semteams.semanticstream.ing/vocab/work#Item" },
      "dc:title": "Buy the motors",
      "https://semteams.semanticstream.ing/vocab/work#cost-estimated-minor": 124050,
      "https://semteams.semanticstream.ing/vocab/work#cost-currency": "USD",
      "https://semteams.semanticstream.ing/vocab/work#item-due-date": { "@type": "xsd:date", "@value": "2027-03-01" },
      "https://semteams.semanticstream.ing/vocab/work#relation-part-of": {
        "@id": "https://semengine.semanticstream.ing/entities/acme/dep1/semteams/work/project/chassis"
      }
    }
  ]
}
```

- **`@id`** is the entity's address. Its last six parts are the entity ID. A link is an object with the `@id` of another entity.
- **Several values** of one field are a list. One value is not in a list. A link that both GitHub and a person state is in the list twice,
  so count different targets.
- **Money** is a whole number in the smallest unit of the currency: 124050 with `USD` is 1,240.50 dollars.
- **Dates** are calendar days.
- **Field names** are addresses. They are names, not pages to open. `cmd/semteams/vocab/work.go` describes each one.
