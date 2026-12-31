# V to NeeliRPA: test bench and samples

Created: 2026-12-31 | Last updated: 2026-12-31

NeeliRPA scripts built from the V documents in [../uipath-to-v](../uipath-to-v/README.md), and a safe place
to run them. The stories are in
[v-to-neelirpa-stories.md](../../docs/v-design/v-to-neelirpa-stories.md).

| Path | Content |
|---|---|
| `bench/` | The test bench: `bench.js`, the mail stand-ins, the comparison and two check scripts |
| `formulas.md` | Each kind of formula in both bots and how a terminal step works it out |
| `<bot>/<bot>_1.0.0.json` | The NeeliRPA script |
| `<bot>/<bot>.v.json` | The V document with its blocking questions marked |
| `<bot>/mapping.md` | Every V step and how NeeliRPA does it |
| `<bot>/data/sample`, `<bot>/data/edges` | The shipped data, and a second set with edge cases |
| `<bot>/expected.md`, `<bot>/expected.<set>.json` | What a correct run gives, for people and for a program |

## Test bench

Needs Node 18 or newer, Go, .NET 10, and the PostgreSQL container `tracto-postgres`. Run it in `bench/`:

```powershell
node bench.js start                              # services, mail stand-ins, terminal and browser worker
node bench.js reset expense-approval edges       # fresh copy of a data set, mails cleared
node bench.js run <script.json> name=value       # publish, start, wait, show the result
node bench.js mails                              # the mails that were caught
node bench.js compare expense-approval edges     # report rows, mails and folders against the expected ones
node bench.js status
node bench.js stop                               # end the programs and remove the bench's tables
```

`start --desktop` also starts the desktop worker. It uses the real keyboard and mouse, so leave it out
unless a script has a desktop segment. Its log file stays empty; `orchestrator.log` shows that it is connected.

| Part | Bench | Daily use |
|---|---|---|
| Orchestrator | port 5099, schema `vbench_orchestrator` | port 5080, schema `orchestrator` |
| sheet-service | port 5191, schema `vbench_sheets` | port 5090, schema `sheets` |
| integration-service | port 5210, schema `vbench_integration` | port 5110, schema `integration` |
| Mail, Gmail form | catcher on 127.0.0.1:2525, delivers nothing, accepts any login | Gmail |
| Mail, Outlook form | stand-in for Microsoft on 127.0.0.1:5291, delivers nothing | Microsoft 365 |
| Workbooks and folders | copies in `%TEMP%\neelirpa-bench\work` | the real files |

- `start` starts nothing when one of its ports is in use.
- `stop` ends only the programs that the bench started, and removes its schemas.
- `start` creates group 100 with made-up values: `MAIL_USER`, `MAIL_PASSWORD`, `MS_TENANT_ID`, `MS_CLIENT_ID`,
  `MS_CLIENT_SECRET`, `MS_MAILBOX` and `TEMP_PASSWORD_PREFIX`.
- `compare <bot> <set> second` expects the results of the first and the second run together.
- Google and Microsoft logins are switched off in the bench's sheet-service.
- The browser worker runs without a window.
- Logs and mails stay in `%TEMP%\neelirpa-bench` after `stop`.

## Check scripts

| Script | Shows |
|---|---|
| `bench/scripts/check-mail_1.0.0.json` | A terminal step sends a mail over SMTP, and the catcher receives it |
| `bench/scripts/check-file-page_1.0.0.json` | The browser runtime opens a `file:///` page and reads it; pass `pageUrl` |
