# integration-service

Created: 2026-11-30 | Last updated: 2026-11-30

General capabilities for the SIS flows: read, save and send mail (Gmail over IMAP/SMTP, Outlook over Microsoft Graph with an application token), file operations confined to one folder, work items and the processed-message record. The contract is in `tracto/docs/SIS/mock-demo-design.md`.

## Run

```
cd tracto/integration-service
copy .env.example .env      # then fill it in
go run .
```

The service reads `.env` from the working directory and from the folder of the executable; a real environment variable wins. `.env` is git-ignored. Tests: `go test ./...` (the work-item tests use a scratch schema `integration_test_<random>` in the PostgreSQL named by `DATABASE_URL` or `TEST_DATABASE_URL`, and drop it afterwards).

## Settings

| Variable | Meaning |
|---|---|
| `INTEGRATION_PORT` | default 5110 |
| `DATABASE_URL` | PostgreSQL connection string (required) |
| `INTEGRATION_SCHEMA` | schema of the service's tables, default `integration`; created at start |
| `SIS_DEMO_ROOT` | the run data folder (required); every file call stays under it |
| `SIS_TIMEZONE` | time zone of the date folders, default `Asia/Kolkata` (checked at start) |
| `GRAPH_BASE_URL` | default `https://graph.microsoft.com/v1.0` |
| `GRAPH_LOGIN_URL` | default `https://login.microsoftonline.com` |

## Endpoints

All are `POST` with JSON, except `GET /healthz`. A failure is `{"error":{"code":"...","message":"..."}}`. Codes: `AUTH_FAILED` (401), `MAIL_UNREACHABLE` (502), `PATH_NOT_ALLOWED` (403), `MAIL_SEND_FAILED` (502), `INVALID_REQUEST` (400), `NOT_FOUND` (404). A password, client secret or token is never in a reply or a log line.

| Call | Body | Reply |
|---|---|---|
| `GET /healthz` | | `{"status":"ok"}` |
| `/mail/test` | `{account}` | `{"ok":true}` |
| `/mail/fetch` | `{account, folder, max, subjectContains, sinceDays}` | `{messages:[{id, messageId, from, subject, date, body, attachments:[{name,size,type}]}]}` oldest first; processed messages are left out |
| `/mail/save` | `{account, id, what:"attachments"\|"eml", folder}` | `{files:[{name, original, path, size, sha256}]}` |
| `/mail/processed` | `{account:"name", id}` | `{"ok":true}` |
| `/mail/send` | `{account, to, cc, subject, body, attachments:[path], replyToId}` | `{"ok":true}` |
| `/files/exists`, `/files/list`, `/files/mkdirs`, `/files/copy`, `/files/move`, `/files/delete`, `/files/hash` | see the design document | |
| `/workitems/add`, `/claim`, `/update`, `/list`, `/reset` | see the design document | |

### Accounts

```json
{ "name": "gmail", "kind": "imap",
  "imap": { "host": "imap.gmail.com", "port": 993, "smtpHost": "smtp.gmail.com", "smtpPort": 465,
            "user": "", "password": "", "tls": "tls", "smtpTls": "tls" } }
{ "name": "outlook", "kind": "graph-app",
  "graph": { "tenantId": "", "clientId": "", "clientSecret": "", "mailbox": "" } }
```

`tls` (IMAP) and `smtpTls` (SMTP) take `tls` (implicit TLS, the default; for SMTP the default is `tls` on port 465 and `starttls` otherwise), `starttls`, and the test-only `none` (plain TCP) and `insecure` (implicit TLS, certificate not verified). `none` and `insecure` are refused with `INVALID_REQUEST` unless the host is `127.0.0.1`, `localhost` or `::1`. An empty `user` skips SMTP sign-in (local capture server).

### Behaviour notes

- A message is identified by its Message-ID header (`uid:<n>` when absent) on IMAP, and by the Graph message id on Outlook. Mailboxes are opened read-only; nothing is marked read or deleted.
- Attachment names are made safe (no path parts, `..`, control or reserved characters, reserved device names such as CON/NUL, at most 150 characters); a taken name gets ` (2)`, ` (3)` and so on. `original` keeps the sender's name.
- `files/copy` and `files/move` never overwrite: they return the name used. `files/copy` with `overwrite:true` replaces the target.
- A Graph application token is cached per tenant and client until two minutes before it expires.
