# Formulas of both bots in NeeliRPA

Created: 2026-12-31 | Last updated: 2026-12-31

The formulas of `expense-approval.v.json` (E, 33 different) and `employee-onboarding.v.json` (O, 21
different): 58 places, 50 different texts over both documents. Every text is listed once below, under its
kind. How the steps use them is in [expense-approval/mapping.md](expense-approval/mapping.md) and
[employee-onboarding/mapping.md](employee-onboarding/mapping.md).

Code references are relative to `tracto/`.

## Ways to work a value out

| Way | Use it for | Cost |
|---|---|---|
| `${...}` in the text of the parameter that needs it | Joining texts. No step of its own | None |
| `http.post` to sheet-service `/cell` | A cell as trimmed text | Milliseconds |
| `if` with an operator | Compare, contains, between | None |
| `shell.run` with `shell` `cmd`, `echo Approved` | A fixed word a later step reads | 36 ms measured |
| `shell.run` with PowerShell | Everything else | 0.6 to 0.9 s measured per step, nearly all of it starting PowerShell |

A PowerShell step hands on **one** value: its output is not split into fields, only `value`,
`firstLine`, `stdout`, `stderr`, `exitCode` and `lineCount` exist
(`terminal-runtime/src/Tracto.TerminalRuntime.Host/TerminalRunEngine.cs:662-675`). Two values are two steps.

## Rules that hold for every PowerShell step

| Rule | Why | Evidence |
|---|---|---|
| Put sheet text into a command only inside `@'` ... `'@` | Quotes, `$`, `&` and `%` stay as they are | `Meals & "Bar's" $5 %TEMP%` came out unchanged |
| Before the loop, refuse any cell with a line that starts with `'@` | Such a cell ends the here-string, and the rest of it **runs as PowerShell** | A made-up category `'@; Write-Output INJECTED; ...` printed `INJECTED`; so did the form with the curly quote `’@` |
| Keep a command under about 11,000 characters after filling in | It is passed as `-EncodedCommand` (`ShellRunner.cs:105`) and Windows limits a command line to 32,767 characters | 11,900 characters ran; 12,000 did not start |
| So never paste the rows of a workbook into a command; the command fetches them itself | Same limit | |
| Compare texts with `[string]::Equals($a, $b)` | `-eq` ignores letter case, and `-ceq` ignores invisible characters | `'exp2001' -eq 'EXP2001'` is `True`; with a soft hyphen inside, `-ceq` is `True` and `Equals` is `False` |
| Replace with `.Replace(' ', '.')`, not `-replace` | `-replace` takes a pattern | |
| Name the culture in the command | PowerShell takes the regional settings of the worker's account | On a PC set to `en-IN`, `N2` of 3500000.5 gave `35,00,000.50` |

`if`, `while` and `break` compare texts exactly, with letter case (`ignoreCase` is off by default), and
numbers as decimals in invariant form, so `1000.01` and not `1000,01`
(`shared/flow/ControlFlow.cs:544-560`). This is what VB does with `=` when nothing else is set.

## 1. Fixed texts and values

| Formula | Steps | Way |
|---|---|---|
| `"ExpenseApproval started. Reading claims..."` | E main-3 | Text in the log command (section 10) |
| `True`, `False` | E main-22, main-29, main-32 | No step: `decisionBy` other than `Policy` says the same (section 4) |
| `New DataTable()` | E main-7 | The list of finished ids is `\|`, in which nothing is found (section 7) |

## 2. Paths

| Formula | Steps |
|---|---|
| `Directory.GetCurrentDirectory()+"/"` | E main-2, O main-2 |
| `FullPath+"Data/Expenses.xlsx"` | E main-4 |
| `FullPath+"Reports/ExpenseReport.xlsx"` | E main-5, main-6, main-52 |
| `FullPath+"Data/Decisions.xlsx"` | E main-36 |
| `FullPath+"Data/Employees.xlsx"` | O main-5 |
| `FullPath+"Reports/OnboardingReport.xlsx"` | O main-21 |

**Way:** a job parameter `root` with a full path and no slash at the end, and `${param.root}/Data/Expenses.xlsx`
where the path is needed. The working directory of a terminal step is a folder of the worker
(`TerminalRunEngine.cs:470-490`), and sheet-service opens a relative path from its own folder, so
neither can stand in for the current directory.

## 3. A cell as text

`row("Claim ID").ToString.Trim` (E main-10), `row("Employee Name").ToString.Trim` (E main-14, O main-8),
`row("Employee Email").ToString.Trim` (E main-15), `row("Manager Email").ToString.Trim` (E main-16),
`row("Category").ToString.Trim` (E main-18), `row("Employee ID").ToString.Trim` (O main-9),
`row("Department").ToString.Trim` (O main-10).

**Way:** `POST /cell` with the row number and the column, `storeAs`. The reply is already trimmed; an empty
cell gives an empty text, as in VB (`sheet-service/internal/api/api.go:193-206`). No PowerShell.

An `.xlsx` cell comes back **as it is displayed**, not as it is stored. Read with a temporary Go test on
made-up cells: 3500 with format `#,##0.00` gave `3,500.00`, and 1000.4 with format `0` gave `1000`. An
amount whose format hides decimals can so end on the other side of a limit. Check the number format of
the Amount column before the script is used.

## 4. Conversion to a number

`CDbl(row("Amount").ToString)` (E main-17).

```powershell
Add-Type -AssemblyName Microsoft.VisualBasic
[Threading.Thread]::CurrentThread.CurrentCulture = [Globalization.CultureInfo]::GetCultureInfo('${param.culture}')
$t = @'
${cellAmount.value}
'@
$d = [Microsoft.VisualBasic.CompilerServices.Conversions]::ToDouble($t)
$d.ToString('0.##########', [Globalization.CultureInfo]::InvariantCulture)
```

This is the function behind `CDbl`. Output seen:

| Culture | Text | Output |
|---|---|---|
| en-US | `850`, `1000`, `1000.01`, `-5` | `850`, `1000`, `1000.01`, `-5` |
| en-US | `3,500.00`, `$1,200.50`, `(5)`, `1e3` | `3500`, `1200.5`, `-5`, `1000` |
| en-US | `3,50` | `350` |
| en-US | empty, `n/a`, `3.500,00` | Exit code 1, `Conversion from string "" to type 'Double' is not valid.` |
| de-DE | `3.500,00`, `3500.00` | `3500`, `350000` |
| en-IN | `35,00,000.50` | `3500000.5` |

- **Do not use `[double]`.** `[double]''` is `0`, so a claim without an amount would be approved
  automatically. `[double]'3,50'` is `350`, and the culture is ignored.
- The step prints the number in invariant form, which the operators of `if` read.
- `True` and `False` need no conversion. `needsMgr` is true exactly when `decisionBy` is `Manager` or
  `Director`, so `if ${decisionBy.value} notEquals Policy` replaces it.

## 5. Number format

`amount.ToString("N2")`, a part of formulas in E main-35 (twice), main-50 and main-51.

```powershell
([double]::Parse('${amount.value}', [Globalization.CultureInfo]::InvariantCulture)).ToString('N2', [Globalization.CultureInfo]::GetCultureInfo('${param.culture}'))
```

**Way:** once per claim, `storeAs` `amountText`; the four places use `${amountText.value}`.

| Culture | Number | Output |
|---|---|---|
| en-US | 3500, 1234567.5, 1000.01 | `3,500.00`, `1,234,567.50`, `1,000.01` |
| en-IN | 1234567.5 | `12,34,567.50` |
| de-DE | 3500 | `3.500,00` |

**Rounding differs from UiPath when there are more than two decimals.** The bot runs on .NET 8, Windows
PowerShell 5.1 on .NET Framework. Both were run:

| Number | .NET 8 | PowerShell 5.1 |
|---|---|---|
| 2.675 | `2.67` | `2.68` |
| 1.005 | `1.00` | `1.01` |
| 0.125 | `0.12` | `0.13` |
| 0.135, 8.345, 999.995, 1000.004 | `0.14`, `8.35`, `1,000.00`, `1,000.00` | the same |

Amounts with at most two decimals are written the same by both. Only the text is affected; the limits are compared with
the unrounded number.

## 6. If

`If(category="Travel","CC-100",If(category="Meals","CC-200",If(category="Equipment","CC-300","CC-000")))`
(E main-19). The cost centre is read by nothing but the reason text of main-23, so one command does both:

```powershell
$c = @'
${category.value}
'@
$cc = switch -CaseSensitive -Exact ($c) { 'Travel' {'CC-100'} 'Meals' {'CC-200'} 'Equipment' {'CC-300'} default {'CC-000'} }
"Category: $c | Cost center: $cc"
```

| Category | Output |
|---|---|
| `Meals` | `Category: Meals \| Cost center: CC-200` |
| `travel` | `Category: travel \| Cost center: CC-000` |
| `A $x 'b'` | `Category: A $x 'b' \| Cost center: CC-000` |

The `switch` alone gave `CC-100`, `CC-200`, `CC-300` for the three names, and `CC-000` for `travel`,
`Other` and an empty text. Without `-CaseSensitive`, `travel` would give `CC-100`.

## 7. Lookup by value

Every command that reads a whole sheet starts with this block, and leaves the rows in `$rows`:

```powershell
$w = New-Object Net.WebClient; $w.Encoding = [Text.Encoding]::UTF8
$rows = @(); $from = 2
do {
  $w.Headers['Content-Type'] = 'application/json'
  $q = @{ source = @{ path = '${param.root}/Data/Decisions.xlsx'; sheet = 'Sheet1' }; startRow = $from; endRow = $from + 4999 } | ConvertTo-Json
  $b = $w.UploadString('${param.sheetService}/batch', $q) | ConvertFrom-Json
  $rows += @($b.rows | Where-Object { $_ })
  $from = $b.nextStartRow
} until ($b.endOfData)
```

It was run with a stand-in for `$w` that answers from files, not against sheet-service. Two pages gave the
last row `5003`; a sheet with only headers gave no row. `Where-Object { $_ }` is needed because an empty
sheet answers `"rows": null`, and `@($null).Count` is `1`. `WebClient` is used because its encoding can be set:
sheet-service names no charset in its reply (`api.go:351`).

### Is the claim in the report?

`repDT.AsEnumerable().Any(Function(r) r("Claim ID").ToString.Trim = claimId)` (E main-11).

Once, before the loop, with the block above on the report; `storeAs` `settled`:

```powershell
if ($rows.Count -and $b.header -cnotcontains 'Claim ID') { throw 'the report has no column Claim ID' }
$list = '|' + ((@($rows | ForEach-Object { ([string]$_.values.'Claim ID').Trim() + '|' })) -join '')
if ($list.Length -gt 90000) { throw 'the list of finished claims is too long for one step output' }
$list
```

Output for made-up rows ` T1 `, `T1`, `t2`, `T3`: `|T1|T1|t2|T3|`; for an empty report: `|`.

Then per claim, without PowerShell: `if` `left` `${settled.value}`, `op` `contains`, `right`
`|${claimId.value}|`. `contains` looks at letter case. The list is read once, so a claim id listed twice
is handled twice, as in the source bot. The length check is there because a step keeps 100,000
characters and cuts the rest (`TerminalHostOptions.cs:43`); a cut list would send mails again. 90,000
characters hold about 11,000 ids of seven characters.

### What did the approver decide?

`If(decDT.AsEnumerable().Any(Function(r) r("Claim ID").ToString.Trim = claimId), decDT.AsEnumerable().First(Function(r) r("Claim ID").ToString.Trim = claimId)("Decision").ToString.Trim.ToUpper, "NO_DECISION")`
(E main-37). The block above on the decisions, then:

```powershell
$id = @'
${claimId.value}
'@
$hit = $rows | Where-Object { [string]::Equals(([string]$_.values.'Claim ID').Trim(), $id) } | Select-Object -First 1
if ($hit) { ([string]$hit.values.Decision).Trim().ToUpper() } else { 'NO_DECISION' }
```

| Made-up rows (id, decision) | Asked for | Output |
|---|---|---|
| ` T1 `, ` approved `; then `T1`, `REJECTED` | `T1` | `APPROVED` (the first row counts) |
| `t2`, `Rejected` | `t2` / `T2` | `REJECTED` / `NO_DECISION` |
| `T3`, empty | `T3` | empty, which goes to the pending branch as in VB |
| none | `T9` | `NO_DECISION` |

`/batch` with `pending` cannot do this lookup: it ignores letter case
(`sheet-service/internal/engine/engine.go:43`), and its rows are not reachable with `${...}`.

## 8. Rows of a table

`expDT.AsEnumerable().Cast(Of DataRow)()` (E main-8), `empDT.AsEnumerable().Cast(Of DataRow)()` (O main-6).

**Way:** the row number is worked out from the pass, and `/cell` reads that row. No status column is needed.

1. Before the loop, the block of section 7 on the input, then the check for here-strings and the last row:

   ```powershell
   $bad = @($rows | Where-Object { $_.values.PSObject.Properties | Where-Object { [string]$_.Value -match "(^|[\r\n])\s*['\u2018-\u201B]@" } })
   if ($bad.Count) { throw "row $($bad[0].row) holds a text that would end a here-string" }
   if ($rows.Count) { $rows[-1].row } else { 1 }
   ```

   Output: `6` for rows 2, 3, 4 and 6; `1` for a sheet with only headers; exit code 1 and
   `row 7 holds a text that would end a here-string` for a made-up bad cell.
2. In the loop, with `shell` `cmd`: `set /a ${loop.index}+1` (in a segment loop `${param.loop.index}+1`),
   `storeAs` `row`. Pass 3 gave `4`.
3. Leave when `${row.value}` is `gt` `${last.value}`.

## 9. Texts put together

| Formula | Steps | Text in NeeliRPA |
|---|---|---|
| `"Category: " + category + " \| Cost center: " + costCenter` | E main-23 | Section 6 |
| `"Approval request: " + decisionBy + " - Claim " + claimId + " (" + amount.ToString("N2") + ")"` | E main-35 | `Approval request: ${decisionBy.value} - Claim ${claimId.value} (${amountText.value})` |
| `"Approval needed for claim " + claimId + " - " + empName + " - Amount: " + amount.ToString("N2") + " - Category: " + category + "."` | E main-35 | `Approval needed for claim ${claimId.value} - ${empName.value} - Amount: ${amountText.value} - Category: ${category.value}.` |
| `decisionBy + " approved the claim"` | E main-41 | `echo ${decisionBy.value} approved the claim` (`cmd`) |
| `decisionBy + " rejected the claim"` | E main-45 | `echo ${decisionBy.value} rejected the claim` (`cmd`) |
| `"Pending " + decisionBy + " approval"` | E main-47 | `echo Pending ${decisionBy.value} approval` (`cmd`) |
| `"Claim " + claimId + " - " + status` | E main-50 | `Claim ${claimId.value} - ${status.value}` |
| `"Your expense claim " + claimId + " (" + amount.ToString("N2") + ") status: " + status + ". Reason: " + reason` | E main-50 | `Your expense claim ${claimId.value} (${amountText.value}) status: ${status.value}. Reason: ${reason.value}` |
| `New String(){in_To}` | E sendmail-2 | The one address |
| `"<prefix>" + empId`; the prefix stands in V in clear text and is not repeated here | O main-12 | `${env:GP<number>_TEMP_PASSWORD_PREFIX}${param.empId.value}`, only in the parameters that need it |

- `cmd` is used only where every part is a fixed word of the script. Text from a sheet never goes into a `cmd`
  command.
- A text for a mail or a log goes into a here-string of that command; a text for the report goes into
  the JSON body, where the runtime escapes it (`shared/http/HttpStep.cs:31-61`).
- VB joins an empty value as empty text. So does `${...}` when the step ran and stored an empty text.
  When the step did **not** run, `${name}` is left in the text as it is; `if` fails instead
  (`ControlFlow.cs`, `Condition.Resolve`).
- The prefix with the id is never the output of a step. Outputs are kept by the Orchestrator in clear text.

### Email address and folder name

`empName.Replace(" ", ".").ToLower + "@globalcorp.com"` (O main-11):

```powershell
$n = @'
${empName.value}
'@
$n.Replace(' ', '.').ToLower() + '@globalcorp.com'
```

`Ana  Maria Test`, with two spaces, gave `ana..maria.test@globalcorp.com`, as VB does. `ToLower` follows the
culture of the machine in both tools.

One command for three formulas:

- `FullPath+"Data/Onboarded/"+empId+"_"+empName.Replace(" ","_")` (O main-14, main-16)
- `FullPath+"Data/Onboarded/"+empId+"_"+empName.Replace(" ","_")+"/Documents"` (O main-17)
- `FullPath+"Data/Onboarded/"+empId+"_"+empName.Replace(" ","_")+"/Payroll"` (O main-18)

```powershell
$n = @'
${empName.value}
'@
$i = @'
${empId.value}
'@
$f = '${param.root}/Data/Onboarded/' + $i + '_' + $n.Replace(' ', '_')
if ([IO.Directory]::Exists($f)) { 'exists' } else {
  foreach ($d in $f, "$f/Documents", "$f/Payroll") { [void][IO.Directory]::CreateDirectory($d) }
  'new'
}
```

First run `new` with the three folders made, second run `exists`. These are the .NET calls behind the
source; `New-Item` and `Test-Path` without `-LiteralPath` treat `[` and `]` in a name as a pattern.

### File address

`"file:///" + FullPath.Replace("\","/") + "portal/HRPortal.html"` (O main-19):

```powershell
([Uri]'${param.root}/portal/HRPortal.html').AbsoluteUri
```

`C:\Data Bots\Emp#1` gave `file:///C:/Data%20Bots/Emp%231/portal/HRPortal.html`. The source formula leaves the
space and the `#` as they are, and a `#` cuts the address.

## 10. Log texts

| Formula | Steps |
|---|---|
| `"Claim " + claimId + " [" + empName + "] Status: " + status + " \| By: " + decisionBy` | E main-53 |
| `"Claim " + claimId + " already processed earlier - mails NOT resent."` | E main-55 |
| `"ExpenseApproval finished. Report: " + FullPath + "Reports/ExpenseReport.xlsx"` | E main-56 |
| `"Onboarding: " + empName + " (" + empId + ") - " + dept` | O main-13 |
| `"Onboarded " + empName + " - portal says: " + confirmationText` | O main-22 |
| `empName + " (" + empId + ") is already onboarded - skipping."` | O main-24 |
| `"EmployeeOnboarding finished. Report: " + FullPath + "Reports/OnboardingReport.xlsx"` | O main-25 |
| `"Portal confirmation: " + confirmationText` | O onboard-12 |

```powershell
$l = @'
Claim ${claimId.value} [${empName.value}] Status: ${status.value} | By: ${decisionBy.value}
'@
Add-Content -LiteralPath '${param.logFile}' -Encoding UTF8 -Value ("{0:yyyy-MM-dd HH:mm:ss}  {1}" -f (Get-Date), $l)
$l
```

Output `Claim T1 [O'Test] Status: Pending Manager approval | By: Manager`, and the same with date and time in
the file. The file is needed in a step loop: only the first 20 passes are logged step by step
(`ControlFlow.cs:279`).

## 11. Report row

| Formula | Steps |
|---|---|
| `New Dictionary(Of String, String) From { {"Claim ID", claimId}, {"Employee Name", empName}, {"Amount", amount.ToString("N2")}, {"Category", category}, {"Status", status}, {"Decision By", decisionBy}, {"Reason", reason} }` | E main-51 |
| `New Dictionary(Of String, String) From { {"Employee Name", empName}, {"Employee ID", empId}, {"Department", dept}, {"Company Email", empEmail}, {"Temp Password", empPassword}, {"Portal Confirmation", confirmationText}, {"Status", "Onboarded"} }` | O main-20 |
| `dataTable.Clone` | E appendreport-3, O append-3 |
| `dataTable.Columns.Cast(Of DataColumn)().[Select](Function(col) If(in_ExtractedResultsDict.ContainsKey(col.ColumnName), in_ExtractedResultsDict(col.ColumnName), String.Empty)).ToArray()` | E appendreport-4, O append-4 |

**Way:** the `values` object of the call that adds the row, one entry per column name. Writing by name
replaces reading the column order. Every value is written as text, as in the source
(`sheet-service/internal/sheet/xlsx.go:123`). An extra column in the report stays empty; a missing column
is an error, where the source loses the value without a word. Not a PowerShell pattern; the write was run in
the Go test described in the expense mapping.

## 12. Dates

Neither document has a date formula. `${now.date}`, `${now.local}` and `${now.stamp}` exist in every
runtime.
