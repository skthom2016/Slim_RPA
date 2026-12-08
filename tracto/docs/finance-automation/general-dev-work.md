# Finance automation: shared Tracto work for general-dev

Created: 2026-12-08 | Last updated: 2026-12-08

The finance automation needs some Tracto features that do not exist yet. They are not specific to finance: any client with a portal that sends a passcode, a SharePoint library or a notification needs them. They are built on `general-dev` in `H:\Neelitech\Slim_RPA`, tested, merged into `general`, then merged into the finance branch. Only the finance-specific use of them is built on the finance branch.

The finance stories each item unblocks are in `build-stories.md`. Why each is needed is in `feasibility.md`, sections 8.4, 8.5 and 13.

Sizes: S up to 3 days, M 1 to 2 weeks, L more than 2 weeks.

## Summary

| Id | Feature | Component | Size | Unblocks (finance) | Needed when |
|---|---|---|---|---|---|
| G-1 | `ask` step: a run pauses and waits for an answer | Browser runtime | M | B-4, B-5, B-6 | Before Giving.sg and Benevity |
| G-2 | Questions in the Orchestrator: store, answer, deliver | Orchestrator | M | B-4 to B-6 | With G-1 |
| G-3 | "Waiting for input" in the console | Orchestrator UI | S | B-6 | With G-1 |
| G-4 | A program answers a question (service sign-in) | Orchestrator | S | B-5 | Before Giving.sg |
| G-5 | Passcode read from a mailbox | Sheet service | M | B-5 | Before Giving.sg |
| G-6 | Whole files in a SharePoint folder: list, download, upload, move | Sheet service | S | FC-3, A1-2, A2-4, A2-6, B-12, B-19 | Before any real run |
| G-7 | SharePoint access as an application, limited to one site | Sheet service | S | FC-4 | Only if IT refuses a service account |
| G-8 | Notifications by email or Teams | Sheet service | S | FC-5 | Before go-live |
| G-9 | Downloaded files handed to a service on another machine | Browser runtime, Orchestrator | M | B-1 to B-8 | Only if the browser worker and the finance service run on different machines |
| G-10 | Shared Go client for services that queue child jobs | New shared Go package | S | All B stories | Optional; reduces copies |
| G-11 | Skills, validators and documents for all of the above | `.claude/skills`, `tracto/docs` | S | All | With each feature |

Recommended order: G-6 first (every process needs it, and it is small), then G-1 to G-3 together, then G-4 and G-5, then G-8. G-7 and G-9 only when the client's answers call for them.

## G-1 `ask` step (browser runtime)

**Story.** As a script author, I can write a step that stops the run, asks a question (usually a passcode), waits for the answer and types it into a field, so that a portal that sends a passcode can still be collected by a straight-line script.

**Today.** Nothing pauses a run for an answer. `HANDEDOFF` ends a run and hands it on; it does not pause it.

**Parameters** (all strings, like every action):

| Parameter | Meaning |
|---|---|
| `prompt` | The question shown to the person, for example "Benevity passcode sent by SMS" |
| `secret` | `true`: the answer is masked in every log and output, and cannot be stored as an output (`CREDENTIAL_IN_OUTPUT`) |
| `timeoutMs` | How long to wait; the step fails with `ASK_TIMEOUT` when no answer arrives |
| `answeredBy` | `person` (default): shown in the console. `program:<name>`: answered by a service (G-4), for example `program:mail` for G-5 |
| `answerHint` | For a program: what to look for, for example the sender and code pattern of a passcode email (G-5) |
| `onlyIfVisible` | A target. The question is asked only when that element is on the page; otherwise the step is skipped, so the script stays a straight line when a portal remembers the device |
| a target (`label`, `role`, ...) | Optional field the answer is typed into |
| `storeAs` | Publishes `asked` (`true`/`false`) and, if not secret, `value` |

**Behaviour.**
- The worker creates the question (G-2), keeps sending heartbeats so the lease does not expire, and waits for the answer.
- The browser stays open on the same page while it waits, so the session is kept.
- Cancelling the run while it waits ends the wait at once.
- The answer arrives sealed with the run's own key (the per-job RSA reply encryption already built for group variables) and is held only in memory.
- Desktop and terminal runtimes can get the same step later; the finance processes need only the browser.

**Done when.** A demo portal that asks for a passcode is collected: once answered by a person in the console, and once answered by a program.

## G-2 Questions in the Orchestrator

**Story.** As the Orchestrator, I keep each open question of a run, accept one answer, deliver it to the waiting worker and forget it.

- **Table** `RunQuestions`: run id, step, prompt, secret flag, answered-by, hint, state (`Open`, `Answered`, `Delivered`, `Expired`, `Cancelled`), asked at, expires at, answered by (user or program name), answered at. **The answer value is never stored in clear.** It is sealed for the run and deleted once delivered or expired.
- **Routes for the worker** (worker token): `POST /jobs/{runId}/questions` to ask; `GET /jobs/{runId}/questions/{id}/answer` to wait for it (long poll), answered sealed.
- **Routes for people** (signed-in session): `GET /questions?state=Open`; `POST /questions/{id}/answer`.
- **Routes for programs:** see G-4.
- **Permission:** a new `runs.answer` permission, given to Operator and Administrator.
- **Run state:** the run stays `RUNNING`, with a "waiting for input" flag and the question's prompt. No new terminal state, so schedules, continuations and child waits are unchanged.
- **Logging and cleanup:** the run log gets "Waiting for input: <prompt>" and "Answered by <name>", never the value. A question still open when the run ends is closed as `Cancelled`.

## G-3 "Waiting for input" in the console

**Story.** As the finance officer, I see that a run is waiting for me and answer it in the console.

- A badge on the Runs page with the number of open questions.
- On the run, the prompt, the time left and an answer field. It is a password field when the question is secret.
- Optional later: an email or Teams message when a question opens, using G-8.

## G-4 A program answers a question

**Story.** As a service (the finance service, or the mail reader of G-5), I list the open questions addressed to me and answer them, so that no person is needed when a passcode can be read automatically.

- Services sign in with their own service credential, separate from users and workers, which may only list and answer questions whose `answeredBy` names that service.
- `GET /questions?state=Open&answeredBy=program:mail`, then `POST /questions/{id}/answer`.
- The answer is sealed the same way as a person's answer.

## G-5 Passcode read from a mailbox

**Story.** As NeeliRPA, I read the passcode a portal emails to an agreed mailbox and answer the waiting `ask` step, so that a portal with email passcodes runs unattended. Giving.sg needs this twice per run: at sign-in and before the export opens.

- **Where:** in the sheet service, which already signs in to Microsoft Graph with a kept connection (`msauth`).
- **Graph scope:** add `Mail.Read`. With a dedicated service account, it reads only its own mailbox. With application access (G-7), an Exchange application access policy limits it to that one mailbox.
- **Mail answerer:** watches the open questions addressed to `program:mail` (G-4). For each one, it looks for a message received after the question was asked that matches the question's hint:
  - the sender;
  - the subject;
  - a pattern for the code, for example six digits.
- **When it finds the code:** it answers the question, then marks the message as read or moves it to a folder, so a code is never used twice.
- **When the message does not come in time:** the question expires and the step fails with a clear reason.
- **What is logged:** never the code. Only "code found in a message from <sender> received at <time>".
- **Configuration:** mail rules (mailbox, sender, subject, pattern) are kept as settings, not in the script; the script names the rule in `answerHint`.
- **Shared use:** the SIS work, which also reads mail, can share the mailbox reading.

## G-6 Whole files in a SharePoint folder

**Story.** As a service, I list, download, upload and move files of any type in a SharePoint library folder. Every finance input and output is a file in the library:
- the Whyze export;
- the payee reference file;
- the DBS payment file;
- the bank statement extract;
- the merged donations;
- the reconciliation.

**Today.** The sheet service reads and writes cells of an Excel workbook only.

**Add:**
- `GET /files?folder=`: name, size, modified, id.
- `GET /files/content?path=`: download the file into a local folder.
- `PUT /files/content?path=`: upload. Use an upload session above 4 MB.
- `POST /files/move`: move a file, for example into a `processed` folder.

These use the existing `Files.ReadWrite.All` scope and the existing kept connection. Paths are checked against the agreed library, so a service cannot write elsewhere.

## G-7 SharePoint access as an application (only if needed)

**Story.** As IT, we can refuse a user-type service account; NeeliRPA then signs in as an application limited to one SharePoint site.

- Client-credentials sign-in with a certificate.
- The `Sites.Selected` permission, granted to the one site.
- The same calls as G-6.
- No device-code sign-in is needed.

## G-8 Notifications

**Story.** As a service, I send a run's result to the people named in the settings, by email or Teams.

- **Email:** Graph `Mail.Send` from the service account.
- **Teams:** a channel webhook.
- **One shared route:** `POST /notify` with recipients, subject and text.
- **What a message may carry:** never account numbers, passwords or codes. Only counts, totals and ids.

## G-9 Downloaded files on another machine (only if needed)

**Story.** As a service, I can read a file a browser child downloaded, even when the browser worker runs on another machine.

**Today.** `download` saves the file in the browser worker's file roots. The finance service reads it directly only when both run on the same machine, as in the proof of concept.

**If they are on different machines**, there are two options:
- the browser worker uploads the downloaded file to a shared store (the Orchestrator or a SharePoint folder through G-6), and the step's output carries where it went;
- the file root is a network share both machines reach.

The choice depends on where the client runs NeeliRPA (open question q23).

## G-10 Shared Go client for queuing child jobs

**Story.** As a Go service, I submit a child job, wait for it and read its first error with one shared package. Today this code is a copy in the finance service (`internal/orch`), and similar code sits in the sheet service.

The package would hold submit (with trigger type and event id), get, wait and first error. It is optional; it removes duplication.

## G-11 Skills, validators and documents

With each feature:

- **Browser skill:**
  - the `ask` action in `references/actions.md` and `scripts/actions.json`;
  - recipes for a passcode by email, a passcode typed by a person, and a passcode asked only when shown;
  - the credentials reference.
- **Validators:** know `ask` and its parameters; reject a secret `ask` with a `storeAs` used as a value.
- **`tracto/CLAUDE.md`:** the "waiting for input" behaviour and the new permission.
- **`tracto/docs/`:**
  - the questions design;
  - the mail answerer settings;
  - the sheet service file routes;
  - the notification route.
- **Demo:** a demo portal that asks for a passcode, in `tracto/demo/`.

## What stays on the finance branch

These use the shared features, but are specific to this client:

- the Xero connector;
- the Whyze export reader;
- the DBS IDEAL file format;
- the four portal scripts;
- the bank statement matching;
- the donation system's browser children;
- the finance proof of concept's dummy portals.
