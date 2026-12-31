# Services and their calls

Created: 2026-12-31 | Last updated: 2026-12-31

Needs the NeeliRPA repository; without it, see "With and without the NeeliRPA repository" in
`SKILL.md`. The list is read from the source; before relying on a call, look at its
handler, since calls are added: `tracto/sheet-service/internal/api/api.go` and
`tracto/integration-service/internal/api/api.go` hold the routes. A branch may not have every
folder.

## Ports of daily use

| Program | Port | Setting | Listens on |
|---|---|---|---|
| Orchestrator (Go) | 5080 | `ORCHESTRATOR_PORT` | this machine only; every interface with `TRACTO_MODE=connected` |
| Orchestrator UI | 4000 | `UI_PORT` | |
| Sample REST API, `hello-world` (C#) | 3000 | | |
| sheet-service (Go) | 5090 | `SHEET_SERVICE_PORT` | every interface, no sign-in |
| integration-service (Go) | 5110 | `INTEGRATION_PORT` | every interface, no sign-in |
| PostgreSQL | 5432 | `docker-compose.yml` | this machine only |

Leave these alone when testing. Before choosing a port for something new:
`Get-NetTCPConnection -LocalPort 5120 -State Listen`.

`localhost` in a script means the machine of the worker that runs the step, and a file path in a
request means a file on the service's machine.

## sheet-service (`tracto/sheet-service`)

Spreadsheet rows in `.xlsx` files, Google Sheets and OneDrive or SharePoint. Start: `go run .`.
Needs `DATABASE_URL` and `TRACTO_SECRET_KEY`. Errors are `{"error":"text"}`.

Every body starts with `"source": {"path": "...", "sheet": "...", "headerRow": 1}`.

| Call | Does | Reply a script can read |
|---|---|---|
| `GET /health` | Is it up | `status` |
| `POST /cell` | One cell, by row number and column name; `required` makes an empty cell a `422` | `value`, `found`, `row`, `column` |
| `POST /row/next` | The next row whose status is open, marked `Working` | `done`, `row`, one field per column |
| `POST /row/reset` | Clears `Working` | `reset` |
| `POST /update` | Writes cells of rows | `rows`, `cells` |
| `POST /append` | Adds rows after the data | `rows`, `row`, `lastRow` |
| `POST /batch` | A range of rows, optionally only pending ones (`rows` is a list) | `count`, `scanned`, `endOfData`, `nextStartRow`, `text` (tab-separated) |
| `POST /apply` | Sets the same values on the first `limit` pending rows (`rows` is a list) | `updated`, `text` |
| `POST /process/start` | Runs a child job for each pending row, in the background | `batchId`, `state`, `total`, `childVersion`, `message` |
| `GET /process/{id}` | Progress of a batch | `state` and counts |
| `POST /process/{id}/cancel` | Stops a batch | `batchId`, `state` |

Request details: `tracto/sheet-service/README.md`. Its Google and Microsoft credentials come from
its own settings, never from a request; `go run . login` signs in to Microsoft once. `.xlsx` files
must be closed in Excel while written. Google Sheets and SharePoint are tested against stand-ins
only for `/append`: with real accounts not run.

## integration-service (`tracto/integration-service`)

Mail, files under one folder, and work items. Start: `go run .`. Needs `DATABASE_URL` and
`SIS_DEMO_ROOT` (the one folder every file call and attachment must be under), also when only mail
is used. All calls are `POST` with JSON except `GET /healthz`. Errors are
`{"error":{"code":"...","message":"..."}}`.

| Call | Does | Reply a script can read |
|---|---|---|
| `/mail/test` | Signs in to the mailbox | `ok` |
| `/mail/send` | Sends, with attachments from the folder; `replyToId` for an answer | `ok` |
| `/mail/fetch` | Lists messages not yet processed | a list only |
| `/mail/save` | Saves attachments or the `.eml` to the folder | a list only |
| `/mail/processed` | Records a message as processed | `ok` |
| `/files/exists` | | `exists`, `isDir`, `size` |
| `/files/copy`, `/files/move` | Never overwrite (copy does with `overwrite`) | `to`, the name used |
| `/files/delete` | Deletes a file, or a folder with all it holds | `ok` |
| `/files/hash` | | `sha256` |
| `/files/mkdirs`, `/files/list` | | a list only |
| `/workitems/add` | Adds an item to a queue, once per key | `id`, `created` |
| `/workitems/update` | Sets status and reason | `ok` |
| `/workitems/claim`, `/workitems/list` | Takes or lists items | a list only |
| `/workitems/reset` | Empties a queue **and the processed-message record of every account** | `ok` |

"A list only": a script cannot read the items (only the whole reply as text in `json`). A script
that has to loop over them needs a call that hands out one per pass with a `done` field, as
`/row/next` does. That call is added to this service.

Mail accounts are sent in every request (`account`), so the values come from a group. Settings:
`tracto/integration-service/README.md`.

## Orchestrator (`tracto/orchestrator-go`)

The platform, not a place for business abilities. Calls a service or a person uses:

| Call | Does |
|---|---|
| `GET /health` | Is it up |
| `POST /jobs`, `GET /jobs`, `GET /jobs/{runId}`, `POST /jobs/{runId}/cancel` | Start, follow and stop runs |
| `PUT /artifacts/{id}/versions/{version}`, `GET /artifacts`, `PUT /artifacts/{id}/aliases/{alias}` | Publish and tag scripts |
| `/admin/schedules` | Start a script at a time |

A script does not start a job and wait for it: with one worker of a kind that never ends. A
service that runs child jobs can reuse `sheet-service/internal/process/orch.go`; see
`tracto-desktop-rpa`, `references/loops-and-conditions.md`, "Any other source of items".

## Worked case: sending a mail

No runtime has a mail action; `integration-service` sends it. The account is Gmail (IMAP kind,
SMTP with an application password) or Outlook (an application registered in Microsoft 365 with
the permission to send, and its client secret). A script holds one of the two forms, chosen with
the developer.

The step, the fields of the body and what has been run are in `tracto-terminal-rpa`,
`references/recipes.md`, "Send a mail"; the step is the same in the other runtimes. Real Gmail and
Outlook accounts: not run.

What to settle when designing it:

- Which of the two forms, which mailbox, and the group that holds its values.
- `to` and `cc` are lists written into the body. A list whose length is not known when the script
  is written needs a call that takes it another way.
- Attachments are paths under `SIS_DEMO_ROOT` on the service's machine.
- A reply that is lost, or a failure between sending and recording it, sends the mail again on the
  next run. Where that matters, give the call a key and let the service remember it.
- To test without sending: a mail catcher on `127.0.0.1` with `"smtpTls":"none"` and an empty
  `user`, which the service accepts for this machine only.
