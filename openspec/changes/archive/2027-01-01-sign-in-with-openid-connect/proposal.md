# Sign in with a real account (#491)

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:28f4c6224b57

Track: `design`: it adds spec Requirements, changes what startup needs, and is a trust boundary. Closes #491 (PR #530), part
of #492. It changes no gate file (protocol § 2 *Gate files*), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **SemTeams does the sign-in itself,** using a standard provider, Google first. The other option is a separate sign-in
  program in front of it, which is one more service to run.
- **Only people you list can get in.** You keep the list in a file on the machine, outside the repository. Changing it takes
  a restart, which also signs everyone out.
- **You find out someone's account number by letting them try.** A person who is not on the list sees a refusal page with the
  two values to paste into your file. Email addresses are never used to decide who someone is.
- **Each person gets read, write or admin, for one program or for all of them.** Someone with access to one program sees only
  that program in Work. Runs, Chat and the graph need access to all programs, because a run does not yet say which program it
  belongs to. All programs is its own setting, so no program's name can grant it by accident.
- **Reading a program means reading everything in it,** including text from a document the person cannot open at its source.
- **Sign-in must be set up, or switched off on purpose.** With neither, SemTeams refuses to start and says what to set. With
  it off, everyone is one local person with full access, and the screen says so. Your development commands switch it off.
- **You stay signed in for 24 hours, or until SemTeams restarts.** After you sign out, a page that is still open can receive
  live updates for at most two more minutes. The other option survives a restart, but signing out would not stop a copied
  session, and you would have a second secret to keep.
- **Each person on the list becomes one record in the graph,** with their name, which agents can read. Their account number
  stays out of it. A person has one account at a time; to change provider, replace the account and keep the person.
- **Scripts cannot sign in yet.** With sign-in on, only a browser works; scripts and tests run with it off.
- **We add two well-known libraries** for the sign-in protocol, and add a few stricter checks of our own on top.

Three values only you can supply are in `design.md` *Open Questions*: the address people sign in at, the Google registration,
and who is on the list. They go in your file, not in this change, so they do not hold up the code.

## Why

Anyone who can reach SemTeams today can act as anyone: the caller's name is a header the browser fills in. Approvals are
recorded against that name. The first deployment has two operators and visible money, and the native tasks planned in #492
need a real author.

## What changes

- **Sign-in, sign-out and "who am I"** on the backend, and a check in front of every backend route except the health checks.
- **The browser's claimed name is thrown away.** Runs, chat messages and approvals are recorded against the signed-in person.
- **The work pages' server** asks the backend who is calling, and shows only the programs that person may read.
- **The UI** shows a sign-in screen, the person's name and a sign-out button. The stored fake name is removed.
- **A new spec capability,** `sign-in`, and setup instructions in `docs/getting-started.md`.

Runs started under the old fake name can no longer be continued or cancelled from chat.

## Non-goals

- SAML, passwords, local accounts, self-service sign-up, and sign-in for scripts.
- Permissions on single graph records, or hiding cost fields from a signed-in person.
- NATS credentials: anyone who can publish there can still forge an approval. Its port, the metrics port and the debug port
  must stay unreachable from outside.
- Two providers at the same time, and linking a person to their GitHub login. That waits for a second source that names people.
- Setting up HTTPS, or the address itself.
