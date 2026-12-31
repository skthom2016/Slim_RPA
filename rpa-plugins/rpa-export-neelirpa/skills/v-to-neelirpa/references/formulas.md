# VB and C# expressions in NeeliRPA

Created: 2026-12-31 | Last updated: 2026-12-31

Status is as in [document.md](document.md). Worked steps are in the `tracto-terminal-rpa` skill,
`references/recipes.md`. For an expression, take the first way that fits.

| Way | For | Status |
|---|---|---|
| `${...}` in the parameter that needs it | Joining texts. No step | verified |
| sheet-service `/cell` | A cell as trimmed text (`row("<c>").ToString.Trim`) | verified |
| `if` with an operator | Compare, contains, empty | verified |
| `shell.run` `cmd` `echo` / `set /a` | A fixed word, or whole-number arithmetic on numbers the script made | verified |
| `shell.run` PowerShell | Everything else | verified |
| A Go service | A rule that changes without republishing, or work PowerShell cannot do; see the `tracto-solution-design` skill | not run |

A PowerShell step hands on one value (`value`, `firstLine`, `stdout`, `exitCode`, `lineCount`): two results, two steps.
Name one step per V expression unless only one later step reads the parts.

## Text from data

| Rule | Status |
|---|---|
| Text from a sheet, page, file or mail enters a command only inside a single-quoted here-string (`@'` ends its line, `'@` starts its own). Not in `'...'`, `"..."`, bare, or in `cmd` or bash | verified |
| A value with a line that starts with `'@` (or a curly quote and `@`) ends the here-string and runs as code. The terminal runtime refuses it. Only for a worker built before 2026-12-31, or of unknown age, also check the input before a loop and fail with the row | verified |
| Never put workbook rows into a command: the command fetches them | verified |

```powershell
$t = @'
${name.value}
'@
```

## Culture

The source runs with the regional settings of its machine or a named culture; PowerShell takes those of the worker
account. Ask which culture the data is written in, keep it in a `param` `culture`, and name it in every command that
reads or writes numbers or dates.

| Source | PowerShell | Status |
|---|---|---|
| `CDbl(x)`, `CDec`, `CInt` of a text (VB, current culture) | `Add-Type -AssemblyName Microsoft.VisualBasic`, set `[Threading.Thread]::CurrentThread.CurrentCulture`, then `[Microsoft.VisualBasic.CompilerServices.Conversions]::ToDouble($t)` (`ToDecimal`, `ToInteger`). Accepts separators, currency sign and `(5)` as VB does; an empty or wrong text fails | verified |
| `Convert.ToDouble(x)`, `double.Parse(x)`, `decimal.Parse` (C# or VB) | `[double]::Parse($t, [Globalization.CultureInfo]::GetCultureInfo('${param.culture}'))`. `Convert.ToDouble` of null is 0; `Parse` fails | not run |
| `[double]$t` | Never: it ignores the culture and turns an empty text into 0 | verified |
| A number for `if` (`gt`, `lte` ...) | Print it invariant: `$d.ToString('0.##########', [Globalization.CultureInfo]::InvariantCulture)` | verified |
| `x.ToString("N2")`, `"F2"`, `"#,##0.00"` | `([double]::Parse('${n.value}', [Globalization.CultureInfo]::InvariantCulture)).ToString('N2', [Globalization.CultureInfo]::GetCultureInfo('${param.culture}'))`. Do it once and reuse the text | verified |

## Rounding and number types

| Case | Rule | Status |
|---|---|---|
| `CInt`, `Math.Round(x)`, `Convert.ToInt32` | Round half to even, as `[Math]::Round` and `[int]` do in PowerShell. `Math.Floor`, `Truncate`, `Math.Ceiling` keep their names | not run |
| `Math.Round(x, n, MidpointRounding.AwayFromZero)` | The same call | not run |
| Money in `Decimal` (`Decimal`, `decimal`, `CDec`, `m` literals) | Use `[decimal]` throughout; `double` gives other sums and boundaries | not run |
| Formatting a value with more decimals than shown | The source on .NET 6 or later and Windows PowerShell 5.1 (.NET Framework) can differ in the last digit (`2.675` as `N2`). On a source built for .NET Framework they agree. Where it matters, round with `[Math]::Round([decimal]$x, n)` in the source's mode first | not run |
| `\`, `Mod`, `/` on integers (VB); `/` on integers (C#) | VB `\`: `[Math]::Truncate($a / $b)`; `Mod` is `%`; VB `/` gives a fraction, C# `/` of integers truncates | not run |

## Text

| Source | PowerShell or NeeliRPA | Status |
|---|---|---|
| `a & b`, `a + b`, `$"..{x}.."`, `String.Format` | `${...}` in the text | verified |
| `.Trim`, `.ToUpper`, `.ToLower` | The same methods. `/cell` already trims | verified |
| `.Replace(a, b)` | `.Replace(a, b)`, not `-replace`, which takes a pattern | verified |
| `=`, `==`, `.Equals` | `[string]::Equals($a, $b)`; `-eq` ignores letter case. In a script, `equals` is exact. `Option Compare Text`: `ignoreCase` | verified |
| `String.IsNullOrEmpty`, `IsNullOrWhiteSpace` | `isEmpty` (counts blanks as empty), or the same .NET call in a command | not run |
| `.Contains`, `.StartsWith`, `.IndexOf`, `.Substring` | The same methods (case-sensitive, 0-based) | not run |
| `Left`, `Right`, `Mid`, `InStr` (VB, 1-based) | `Add-Type -AssemblyName Microsoft.VisualBasic`, `[Microsoft.VisualBasic.Strings]::Left(...)` and the others | not run |
| `.Split`, `String.Join` | `.Split([char[]]',')`, `[string]::Join`. Hand on one part per step | not run |
| `Regex.Match`, `IsMatch`, `Replace` | `[regex]::Match(...)`; `-match` and `-replace` ignore case, the .NET calls do not | not run |

## Choosing a value

| Source | PowerShell | Status |
|---|---|---|
| `If(c, a, b)`, `c ? a : b` | A script `if` / `else` with `echo` steps, or `if ($c) { $a } else { $b }` inside a command | verified |
| Nested `If` on one value | `switch -CaseSensitive -Exact ($v) { '<x>' {'<r>'} default {'<r>'} }` | verified |
| `IIf` (both sides evaluated), `??`, `If(a, b)` (two arguments) | `if`/`else`; test for null or empty | not run |

## Lists, tables and dictionaries

| Source | PowerShell or NeeliRPA | Status |
|---|---|---|
| `dt.AsEnumerable().Any(...)` over a sheet | Read the rows once (below), then `Where-Object` in the command; for a test per item, join the keys as `\|a\|b\|` before the loop and use `if` `contains` `\|${key.value}\|` | verified |
| `.First(...)`, `.FirstOrDefault` | `Where-Object { [string]::Equals(...) } \| Select-Object -First 1`, and a fixed word when nothing is found | verified |
| `.Where`, `.Select`, `.Count`, `.Sum`, `.Max` | `Where-Object`, `ForEach-Object`, `@(...).Count`, `Measure-Object` (converts with the invariant culture: parse first) | not run |
| `.OrderBy`, `.GroupBy`, `.Distinct`, joins | `Sort-Object` (not stable as `OrderBy` is: add the row number as second key), `Group-Object -CaseSensitive`, `[Collections.Generic.HashSet[string]]` | not run |
| `New Dictionary(...) From {...}`, `New Object() {...}` for a row | The `values` object of `/append` or `/update`, by column name | verified |
| `New DataTable()`, `.Clone()`, `New List(...)` | No object is held between steps; write to the sheet or a file | verified |

A list kept in one output is limited to 100,000 characters: throw when it comes near.

## Paths

| Source | NeeliRPA | Status |
|---|---|---|
| `Directory.GetCurrentDirectory()`, `Environment.CurrentDirectory`, project folder | A `param` with the full base folder; a command's and sheet-service's own folders are not it | verified |
| `Path.Combine`, `+ "\"` | `${param.<base>}/<part>`; in a command `Join-Path` | verified |
| `"file:///" + path` | `([Uri]'<path>').AbsoluteUri`, which also escapes spaces and `#` | verified |
| `Path.GetFileName`, `GetFileNameWithoutExtension`, `GetExtension` | `[IO.Path]::...` | not run |
| `Environment.UserName`, `GetFolderPath` | `$env:USERNAME`, `[Environment]::GetFolderPath(...)`: those of the worker account | not run |

## Dates

| Source | NeeliRPA | Status |
|---|---|---|
| `Now`, `DateTime.Now`, `Today` | `${now.date}`, `${now.time}`, `${now.local}`, `${now.stamp}` (file names), `${now.iso}` (UTC); other formats `(Get-Date).ToString('<format>', [Globalization.CultureInfo]::InvariantCulture)` | not run |
| `DateTime.Parse`, `CDate` | `[datetime]::ParseExact($t, '<format>', [Globalization.CultureInfo]::InvariantCulture)`; ask the format of the data rather than guess day and month | not run |
| `.ToString("dd/MM/yyyy")`, `Format(d, ...)` | `.ToString(format, culture)`: `/` and `:` are replaced by the culture's separators | not run |
| `.AddDays`, `.AddMonths`, differences | The same methods. Working days and holidays: ask for the calendar | not run |

## Nothing and empty

`Nothing`, `null`: a value that was never stored is left as literal `${...}` text in a parameter and fails in an `if`. Store
it in every branch. VB joins `Nothing` as empty text; so does a stored empty value.

## Rows of a sheet

For work over all rows of a workbook inside one command:

```powershell
$w = New-Object Net.WebClient; $w.Encoding = [Text.Encoding]::UTF8
$rows = @(); $from = 2
do {
  $w.Headers['Content-Type'] = 'application/json'
  $q = @{ source = @{ path = '<full path>'; sheet = '<sheet>' }; startRow = $from; endRow = $from + 4999 } | ConvertTo-Json
  $b = $w.UploadString('${param.sheetService}/batch', $q) | ConvertFrom-Json
  $rows += @($b.rows | Where-Object { $_ })
  $from = $b.nextStartRow
} until ($b.endOfData)
```

`Where-Object { $_ }` is needed because an empty sheet answers `"rows": null`. A row has `row` and `values.<column>`;
`$b.header` lists the columns, so a missing one can be refused with `throw`. A path from a `param` is put in by a
here-string. The check for unsafe text (only where "Text from data" asks for it) and the last row:

```powershell
$bad = @($rows | Where-Object { $_.values.PSObject.Properties | Where-Object { [string]$_.Value -match "(^|[\r\n])\s*['\u2018-\u201B]@" } })
if ($bad.Count) { throw "row $($bad[0].row) holds a text that would end a here-string" }
if ($rows.Count) { $rows[-1].row } else { 1 }
```

Status of both blocks: verified, with `.xlsx`.
