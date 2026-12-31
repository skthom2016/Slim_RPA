# Recipes: values, sheet lookups, report rows, mail

Created: 2026-12-31 | Last updated: 2026-12-31

**Verified** means that exactly this pattern was in a script that ran on a test bench with `.xlsx`
files and reached `SUCCEEDED`, with the result checked. Everything else says **not run**. Names of
files, columns and parameters here are examples.

## 1. Work out a value and hand it on (**verified**)

`${...}` only joins texts. Anything else (changing a text, a number, a choice between values, a
file address) is a `shell.run` step: it prints the value, `storeAs` names it, later steps read
`${name.value}` and later segments `${param.name.value}`.

| To get | Step |
|---|---|
| A fixed word that a later step or `when` reads | `"shell": "cmd", "command": "echo Done"` |
| Fixed words around a value the script itself set | `"shell": "cmd", "command": "echo ${level.value} checked"`. Never text from a sheet, a page or a file in a `cmd` command |
| Anything else | PowerShell |

```json
{ "stepNumber": 6, "action": "shell.run", "description": "Address from the name",
  "parameters": {
    "command": "$n = @'\n${name.value}\n'@\n$n.Replace(' ', '.').ToLower() + '@example.com'",
    "storeAs": "address" } }
```

A number as it is shown in a sheet, turned into the invariant form that `gt`, `lte` and the others
read, then formatted for a text. An empty or wrong text fails the step (a `[double]` cast would
give `0` for an empty one):

```json
{ "stepNumber": 7, "action": "shell.run", "description": "Amount as a number",
  "parameters": {
    "command": "Add-Type -AssemblyName Microsoft.VisualBasic\n[Threading.Thread]::CurrentThread.CurrentCulture = [Globalization.CultureInfo]::GetCultureInfo('${param.culture}')\n$t = @'\n${cell.value}\n'@\n$d = [Microsoft.VisualBasic.CompilerServices.Conversions]::ToDouble($t)\n$d.ToString('0.##########', [Globalization.CultureInfo]::InvariantCulture)",
    "storeAs": "amount" } },
{ "stepNumber": 8, "action": "shell.run", "description": "Amount with separators and two decimals",
  "parameters": {
    "command": "([double]::Parse('${amount.value}', [Globalization.CultureInfo]::InvariantCulture)).ToString('N2', [Globalization.CultureInfo]::GetCultureInfo('${param.culture}'))",
    "storeAs": "amountText" } }
```

A choice between several values:

```powershell
$c = @'
${kind.value}
'@
$code = switch -CaseSensitive -Exact ($c) { 'Alpha' {'A-1'} 'Beta' {'B-1'} default {'X-0'} }
"Kind: $c | Code: $code"
```

A folder made only when it is not there yet, with the answer to branch on:

```powershell
$ErrorActionPreference = 'Stop'
$root = @'
${param.workFolder}
'@
$n = @'
${name.value}
'@
$f = $root + '/Done/' + $n.Replace(' ', '_')
if ([IO.Directory]::Exists($f)) { 'exists' } else {
  foreach ($d in $f, "$f/Documents") { [void][IO.Directory]::CreateDirectory($d) }
  'new'
}
```

A local page as a `file:///` address for a browser segment: `([Uri]"$root/page.html").AbsoluteUri`.

A line in a log file, also printed (a long step loop logs only its first 20 passes step by step):

```powershell
$l = @'
Item ${id.value} Status: ${status.value}
'@
$work = @'
${param.workFolder}
'@
Add-Content -LiteralPath (Join-Path $work 'run.log') -Encoding UTF8 -Value ("{0:yyyy-MM-dd HH:mm:ss}  {1}" -f (Get-Date), $l)
$l
```

Rules:

- **One value per step.** The output is not split into fields; only `value`, `firstLine`,
  `stdout`, `stderr`, `exitCode` and `lineCount` exist. Two values are two steps.
- **Outside text goes in a here-string** (`SKILL.md`, rule 5).
- **A value stored by a step that did not run is not set:** `${name.value}` stays in a text as
  written, and `if` fails on it. Store it on every branch.
- `-eq` ignores letter case and `-ceq` ignores invisible characters; use
  `[string]::Equals($a, $b)` for an exact comparison. `-replace` takes a pattern; `.Replace()` takes
  text.
- Name the culture when a number or date is read or written: otherwise the worker account's
  regional settings decide.
- A PowerShell step takes most of a second to start; `cmd` takes a few milliseconds.
- Keep a command under about 11,000 characters after filling in, or it does not start. A command
  that needs the rows of a sheet fetches them itself (recipe 2).
- A value from a secret must not be a step's output.

## 2. Look a row up in a sheet by value (**verified**)

sheet-service has no lookup call. `/cell` takes a row number; `/batch` returns rows. A command
reads all rows with `/batch`, 5000 at a time, and searches them:

```powershell
$work = @'
${param.workFolder}
'@
$service = @'
${param.sheetService}
'@
$w = New-Object Net.WebClient; $w.Encoding = [Text.Encoding]::UTF8
$rows = @(); $from = 2
do {
  $w.Headers['Content-Type'] = 'application/json'
  $q = @{ source = @{ path = "$work/Data/Lookup.xlsx"; sheet = 'Sheet1' }; startRow = $from; endRow = $from + 4999 } | ConvertTo-Json
  $b = $w.UploadString("$service/batch", $q) | ConvertFrom-Json
  $rows += @($b.rows | Where-Object { $_ })
  $from = $b.nextStartRow
} until ($b.endOfData)
if ($rows.Count -and ($b.header -cnotcontains 'Id' -or $b.header -cnotcontains 'Result')) { throw 'the sheet lacks the column Id or Result' }
$id = @'
${id.value}
'@
$hit = $rows | Where-Object { [string]::Equals(([string]$_.values.'Id').Trim(), $id) } | Select-Object -First 1
if ($hit) { ([string]$hit.values.Result).Trim().ToUpper() } else { 'NOT_FOUND' }
```

- A column is `$_.values.'<header>'`, the row number `$_.row`. Check the header: a column that is
  not there reads as empty.
- `Where-Object { $_ }` is needed because an empty sheet answers `"rows": null`.

**Many "is it already there?" checks:** read the column once before the loop, print
`|a|b|c|`, and test each item with `if` … `contains`, without PowerShell in the pass:

```powershell
# after the /batch block above
$list = '|' + ((@($rows | ForEach-Object { ([string]$_.values.'Id').Trim() + '|' })) -join '')
if ($list.Length -gt 90000) { throw 'the list is too long for one step output' }
$list
```

```json
{ "stepNumber": 8, "action": "if", "description": "Check whether done.value contains |id.value|", "parameters": { "left": "${done.value}", "op": "contains", "right": "|${id.value}|" } }
```

A step keeps 100,000 characters of output and cuts the rest, hence the length check.

## 3. Go through the rows of a sheet that has no status column (**verified**)

`loops-and-conditions.md`, "A sheet without a status column".

## 4. Add a row to a report (**verified** with `.xlsx`; Google Sheets and SharePoint **not run**)

`POST /append` of sheet-service, from any runtime (run from terminal segments). The workbook and its header row must exist.
Values go by column name; rows are written below the data.

```json
{ "stepNumber": 42, "action": "http.post", "description": "Add the item to the report",
  "parameters": { "url": "${param.sheetService}/append",
    "body": "{\"source\":{\"path\":\"${param.workFolder}/Reports/Report.xlsx\",\"sheet\":\"Sheet1\"},\"rows\":[{\"Id\":\"${id.value}\",\"Status\":\"${status.value}\"}]}" } }
```

The reply is `{"rows":1,"row":12,"lastRow":12}`. A column that is not in the header, or a row with
no value at all, is a `400` and nothing is written.

## 5. Send a mail

`POST /mail/send` of `integration-service` (`tracto/integration-service`, default port 5110), from
any runtime. The service has to be running; it needs its own `.env` (see its README). The account
travels in the body, taken from group variables (`credentials.md`), so the service stays on the
same machine or is reached by `https`. Write the service address and the mail server into the
script, not as `${param...}`: whoever starts a job can override a parameter, and would then receive
the password.

```json
{ "stepNumber": 28, "action": "http.post", "description": "Mail the contact",
  "parameters": { "url": "http://127.0.0.1:5110/mail/send", "timeoutMs": "150000",
    "body": "{\"account\":{\"name\":\"gmail\",\"kind\":\"imap\",\"imap\":{\"smtpHost\":\"smtp.gmail.com\",\"smtpPort\":465,\"smtpTls\":\"tls\",\"user\":\"${env:GP100_MAIL_USER}\",\"password\":\"${env:GP100_MAIL_PASSWORD}\"}},\"to\":[\"${address.value}\"],\"subject\":\"Item ${id.value}\",\"body\":\"Status: ${status.value}.\"}" } }
```

| Field | Value |
|---|---|
| `account` | `name` and `kind` are required. `imap`: `smtpHost`, `smtpPort`, `smtpTls`, `user`, `password`. `graph-app` (`graph`): `tenantId`, `clientId`, `clientSecret`, `mailbox` |
| `to`, `cc` | Arrays, one address each; `to` needs at least one |
| `subject`, `body` | Text; the body is plain text |
| `attachments` | Array of file paths inside the service's `SIS_DEMO_ROOT` |

The reply is `{"ok":true}`; a failure is not 2xx and fails the step.

| Case | State |
|---|---|
| `imap` form, without attachments, to a local mail catcher (`smtpTls` `none`, accepted for this machine only) | **Verified** from a terminal segment |
| Gmail (`smtp.gmail.com`, port `465`, `smtpTls` `tls`, an app password) | **Not run** |
| `graph-app` (Outlook, Microsoft 365), `cc`, `attachments`, sending from a desktop or browser segment | **Not run** as a script |

A mail is not taken back: when a step after it fails, or the reply is lost, a rerun that decides
from the report sends it again. Write the record right after the mail.
