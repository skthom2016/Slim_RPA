# Building a Go service or call

Created: 2026-12-31 | Last updated: 2026-12-31

## What an http step can do

The same in desktop, browser and terminal segments. Design every API to fit this.

| Can | Cannot |
|---|---|
| `http.get` and `http.post` to an `http` or `https` address | `PUT`, `PATCH`, `DELETE` |
| A text body, `contentType` (default `application/json`) | **Set a header**: no `Authorization`, no API key header |
| `timeoutMs` (default 30000; browser and terminal refuse more than 600000) | Send a file's bytes or a multipart form |
| Read `statusCode`, `body`, `json` and each top-level text, number and boolean field of the reply | Read inside a list or a nested object |
| Group variables in `url` and `body`, masked in logs | Keep a secret: a `storeAs` whose reply holds one fails with `CREDENTIAL_IN_OUTPUT` |

- A reply that is not 2xx **fails the step**. There is no retry, and the script cannot look at the
  failed reply (inside a loop with `onError` `continue` the pass ends and the next goes on).
- In a JSON body, a `${...}` inside a string is escaped; outside a string it goes in as written, so
  put only numbers the script controls there. A body that is not valid JSON fails the step unsent.
- Do not rely on cookies from one step to the next.
- A system that needs headers, other methods, file upload or a token exchange is called by a
  service (or by a command-line tool in a terminal step).

## Add a call, or make a service

1. Search the existing routes and READMEs for the ability (`services.md`).
2. A call does it: use it.
3. A service is about the same subject (rows of sheets, mail, files): add the call there.
4. Otherwise make a service: `tracto/<name>-service/` in the NeeliRPA repository, without it a
   folder the developer names, its own port and settings.

Say which of the three it is before building. When the service is to be created or changed, the
developer has chosen that way (SKILL.md, "Asking").

## Layout

`references/templates/service/` is a small working start: settings and `.env`, `/health`, two
`POST` calls, errors, a folder guard (`os.Root`), safe file writing and tests. Its tests pass
(`go test ./...`); it has not been started as a server. Copy it, or follow
`tracto/sheet-service` and `tracto/integration-service` when the repository is there.

```
<name>-service/
  main.go            load .env, read settings, open what is needed, serve
  go.mod             module tracto/<name>-service
  .env.example       every setting with a comment, no real value
  .gitignore         .env, *.exe
  README.md          run, settings, calls, behaviour; dates under the title
  internal/api/      routes, handlers, the error reply, with their tests
  internal/envfile/  .env loading
  internal/<thing>/  the work itself (`files` in the template), behind an interface when
                     another system has to be stood in for in tests
```

Add `internal/config/`, `internal/guard/` or `internal/apperr/`, as `integration-service` does,
when settings, path checks or error codes outgrow `main.go` and `api`.

Write the `README.md` only as part of creating a service, where it belongs to the deliverable. A
new call in an existing service is added to the README that is there.

### Libraries

| Need | Library |
|---|---|
| `.xlsx` | `github.com/xuri/excelize/v2` (used by sheet-service; the current release needs Go 1.26.0) |
| PostgreSQL | `github.com/jackc/pgx/v5` (used by the services) |
| Reading mail (IMAP) | `github.com/emersion/go-imap/v2` (used by integration-service) |
| CSV, JSON, XML, zip, HTTP, SMTP | the standard library |
| QR code images | `github.com/skip2/go-qrcode` (not tried here) |
| PDF | `github.com/pdfcpu/pdfcpu` (not tried here; check it does what is needed) |
| SFTP | `github.com/pkg/sftp` with `golang.org/x/crypto/ssh` (not tried here) |
| SQL Server | `github.com/microsoft/go-mssqldb` (not tried here) |

The first `go mod tidy`, `go test` or `go run .` downloads the modules, so it needs internet
access (or a module proxy of the organisation). Say so in the hand-over.

## Rules

| Subject | Rule |
|---|---|
| Settings | From environment variables, `.env` read at start, a real variable wins. Refuse to start when a required one is missing. Port as `<NAME>_PORT` |
| Listening | `127.0.0.1` by default. The existing services listen on every interface with no sign-in; do not copy that for a service that acts with its own credentials. An http step sends no header, so a caller cannot show a token; reaching it from another machine is a decision to ask about, with TLS in front when a secret travels |
| Requests | `POST` with a JSON body, one call one job, a size limit on the body |
| Replies | Flat JSON. A result the script decides on (not found, nothing left, refused by a rule) is a `200` with a field; `4xx` and `5xx` are for requests and failures that must stop the step. Items one per call, with `done` |
| Errors | JSON, `{"error":{"code":"...","message":"..."}}`, with a status that fits: `400` request, `401` sign-in, `403` not allowed, `404` not there, `409` conflict, `502` the other system. No text of an underlying error that may quote input or a connection string |
| Secrets | Never in a reply, a log line or an error. Log method, path and code, never a body. Do not return tokens |
| Files | Only inside a folder named by a setting; refuse `..` and links that lead out. Never overwrite a different file without being asked; the same content again is not an error. Save to a temporary file beside the target and rename it, so a failure leaves the old file whole. A target held open (a workbook in Excel) is a `409` that says to close it |
| Repeats | A call may be made again after a lost reply or a rerun. Where doing it twice matters, take a key and remember it |
| Long work | Over a few minutes: answer `202` with an id, work in the background, offer a status call |
| State | PostgreSQL through `DATABASE_URL`, in the service's own schema, created at start |
| Libraries | The standard library first |

## Tests and running

- Test each call: the good case, a bad request, a failure of the other system, a path or value that
  must be refused, and that no secret appears in the reply or the log. Stand in for the other
  system with `httptest` or an interface; never a real account, mailbox or file.
- Database tests use a scratch schema and drop it.
- `gofmt -l .`, `go vet ./...`, `go test ./...`.
- Run with `go run .`. Never build an `.exe`.
- After the tests, check a new service live once: start it on a free port that is not one of daily
  use, with a temporary folder and its own schema, call `/health` and one call with made-up data,
  and stop it. `go run` starts the program as a child process: stop the process listening on that
  port (`Get-NetTCPConnection -LocalPort <port>`), after checking the port was free before. Leave it
  running only when asked.
- `5120` is only the template's default and is not reserved. Keep it when it is free and no other
  service of the solution uses it; otherwise choose another, set it in `.env` and in the script's
  address.

## Many items in one call

A call that works through all items answers `200` with counts, also when some failed, and records
each item's result where a person can see it. A run must not succeed over failed items unnoticed:
test the count and fail the run from a terminal segment.

```json
{ "stepNumber": 1, "action": "http.post", "description": "Process every row",
  "parameters": { "url": "${param.jobApi}/rows/process", "body": "{\"file\":\"${param.file}\"}",
                  "timeoutMs": "300000", "storeAs": "run" } },
{ "stepNumber": 2, "action": "if", "description": "Some rows failed",
  "parameters": { "left": "${run.failed}", "op": "gt", "right": "0" } },
{ "stepNumber": 3, "action": "shell.run", "description": "Fail the run",
  "parameters": { "command": "[Console]::Error.WriteLine('${run.failed} row(s) failed'); exit 1" } },
{ "stepNumber": 4, "action": "endif", "description": "End of the condition" }
```

`/rows/process` stands for the call that is built. In a desktop or browser script the last three
steps go in a terminal segment after it and read `${param.run.failed}`.

## Connecting the script

- Put the address in `params` (`"fileApi": "http://127.0.0.1:5120"`) and write
  `"url": "${param.fileApi}/text/find"`. A job can override a parameter, so whoever starts the job
  can send the call elsewhere. For a call that carries a secret, an address written in the step or
  read from a plain group variable avoids that.
- `storeAs` on the step, then `${name.field}` in the same segment and `${param.name.field}` in a
  later one.

```json
{ "stepNumber": 1, "action": "http.post", "description": "Look for the text",
  "parameters": { "url": "${param.fileApi}/text/find",
                  "body": "{\"path\":\"${param.file}\",\"contains\":\"${param.word}\"}",
                  "storeAs": "hit" } },
{ "stepNumber": 2, "action": "if", "description": "Found",
  "parameters": { "left": "${hit.found}", "op": "equals", "right": "true" } }
```

Validate the script with the validator of its runtime's skill. Say in the hand-over that the
service has to run before the script does.
