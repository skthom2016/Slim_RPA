# VB.NET and C# expressions in cloud and desktop flows

Created: 2026-12-31 | Last updated: 2026-12-31

Marks are as in [document.md](document.md): `verified` ran in Power Platform, `not run` did not.

**Cloud:** Logic Apps functions, `@{...}` inside a text, `@...` for a whole value
([reference](https://learn.microsoft.com/en-us/azure/logic-apps/expression-functions-reference)).
**Desktop:** flows without Power Fx. Outside a text an expression stands bare (`SET Total TO Price * Qty`); inside a text it stands between
percent signs (`$'''Total %Price * Qty%'''`). `%...%` outside a text makes the script unreadable. Most text and date work is an
action, not a function ([notation](https://learn.microsoft.com/en-us/power-automate/desktop-flows/variable-manipulation)).

Take the first way that fits: a plain reference or joined text; a function or action of the table; a `Compose` or `SET` with several of
them; a script in a desktop flow. A long cloud expression is split into named `Compose` actions, so that an error names its place.

`x` stands for a value: cloud `outputs('X')`, `variables('x')` or `items('Loop')?['X']`; desktop the variable name.

## Text from data

A script that reads a value from a file still needs the path in its text: use a fixed file name below `$env:TEMP`.

Text from a sheet, page, mail or file is data. It must not become part of a script, filter, address or markup unescaped.

| Goes into | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| An OData filter (`$filter`) | Double each apostrophe: `concat('Title eq ''', replace(x, '''', ''''''), '''')` | The same with **Replace text** before it is put into the filter | not run |
| Filter on a list already read | `Query` with `equals(item()?['Name'], x)`: nothing to escape. Prefer it for short lists | **Filter data table**, or `IF` in a loop | cloud verified |
| HTML of a mail | `replace(replace(replace(x, '&', '&amp;'), '<', '&lt;'), '>', '&gt;')`, `&` first; line breaks to `<br>` last | The same with **Replace text**, or send as plain text | not run |
| An address | `uriComponent(x)` for each part | **Invoke web service** encodes the body only: escape in a .NET script (`Uri.EscapeDataString`) | not run |
| JSON | Build an object, not a joined text: `{ "name": "@{x}" }` as action input is encoded by itself | A custom object `{ 'name': x }`, then **Convert custom object to JSON** | not run |
| SQL | **Get rows**, **Insert row** or a stored procedure with parameters; not a joined text | The SQL action has no parameters: a .NET script with `SqlParameter`, or double each apostrophe and put numbers in as checked numbers | not run |
| XPath | No escaping exists for a text with both kinds of quotes: compare in a `Query` instead, or refuse such a text | Read the nodes and compare with `IF` | not run |
| PowerShell, VBScript, JavaScript, command line | No script in a cloud flow | `%x%` is put into the script text **before** it runs, so a quote in the data ends the text and the rest runs as code. Use one of the ways below | not run |
| Keys sent to a window | None | `{` and `}` mean special keys in **Send keys**. Use **Populate text field**, which takes the text as it is | not run |
| A workbook | A text that starts with `=`, `+`, `-` or `@` can be taken as a formula: format the column as text | The same; or an apostrophe in front . Not run: whether the apostrophe is kept as a character. Ids with leading zeros need a text column | not run |
| A log line or file name | Remove line breaks; for a file name replace `\ / : * ? " < > \|` as the source does | The same | not run |

Safe ways to give data to a script of a desktop flow, best first:

1. **Run .NET script with script parameters.** The value is handed over as a parameter and never becomes part of the code
   ([scripting actions](https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/scripting)). The form of the parameters in the Robin text: check the name.
2. **A file.** Write the value with **Write text to file** to a path the flow made itself, and read it in the script with
   `Get-Content -Raw -LiteralPath`. Delete the file afterwards.
3. **Checked values only:** a number that came from **Convert text to number**, or a word from a fixed list.

A single-quoted PowerShell text with doubled apostrophes is not enough: PowerShell also takes the curly quotes as quotes.

## Text

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `a & b`, `a + b`, `$"..{x}.."`, `String.Format` | `concat(a, b)` or `text @{x} text` | `$'''%a% text %b%'''` | desktop verified |
| `.Trim()`, `Trim(x)` | `trim(x)` | `Text.Trim`, or `x.Trimmed` | not run |
| `.TrimStart`, `.TrimEnd` | None for one side; loop or desktop | `Text.Trim` with the side | not run |
| `.ToUpper`, `.ToLower`, `UCase`, `LCase` | `toUpper(x)`, `toLower(x)` | `Text.ChangeCase`, or `x.ToUpper`, `x.ToLower` | not run |
| `.Replace(a, b)` | `replace(x, a, b)`; letter case counts | `Text.Replace.ReplaceText` with `IgnoreCase: False`, `ActivateEscapeSequences: False` | not run |
| `.Length`, `Len` | `length(x)` | `x.Length` | not run |
| `.Contains(a)` | `contains(x, a)`; letter case counts | `Contains(x, a, False)` | not run |
| `.StartsWith(a)` | `equals(take(x, length(a)), a)`; `startsWith` ignores letter case | `StartsWith(x, a, False)` | not run |
| `.EndsWith(a)` | `equals(slice(x, sub(length(x), length(a))), a)`; `endsWith` ignores letter case | `EndsWith(x, a, False)` | not run |
| `.IndexOf(a)` | `indexOf(x, a)`: from 0, -1 when missing, **ignores letter case**. Exact: `if(contains(x, a), length(first(split(x, a))), -1)` | `Text.ParseText.ParseForFirstOccurrence`; from 0, -1 when missing (check with a test) | not run |
| `InStr(x, a)` | `add(indexOf(x, a), 1)`: from 1, 0 when missing | The same plus 1 | not run |
| `.Substring(s, n)` | `substring(x, s, n)`: fails outside the text, as the source | `Text.GetSubtext.GetSubtext`, position from 0 | not run |
| `Left(x, n)` | `take(x, n)` | `Text.GetSubtext.GetSubtextFromStartTo` | not run |
| `Right(x, n)` | `slice(x, sub(length(x), n))`; a text shorter than n needs an `if` | `Text.GetSubtext.GetSubtextFrom` with `x.Length - n` | not run |
| `Mid(x, s, n)` | `slice(x, sub(s, 1), add(sub(s, 1), n))`: Mid counts from 1 and does not fail at the end | `Text.GetSubtext.GetSubtext` with `s - 1` | not run |
| `.Split(","c)` | `split(x, ',')` | `Text.SplitText.SplitWithDelimiter`; a list from 0 | not run |
| `String.Join(",", list)` | `join(list, ',')` | `Text.JoinText.JoinWithCustomDelimiter` | not run |
| `.PadLeft(5, "0"c)` | `formatNumber(int(x), '00000')` for a number; `slice(concat('00000', x), -5)` for a text of up to 5 characters | `Text.Pad` | not run |
| `Regex.IsMatch`, `Match`, `Matches` | None. Often `split` and `indexOf` do it; else a desktop flow | `Text.ParseText.RegexParseForFirstOccurrence`, `.RegexParse`. Groups: a .NET script | not run |
| `Regex.Replace` | None | `Text.Replace.ReplaceTextWithRegex` | not run |
| `vbCrLf`, `Environment.NewLine`, `"\n"` | `decodeUriComponent('%0D%0A')`; in a mail body `<br>` | A real line break inside the text | not run |
| `Guid.NewGuid()` | `guid()` | .NET script | not run |
| `x = y`, `x == y`, `.Equals` of texts | `equals(x, y)` | `x = y` | cloud verified |
| `Option Compare Text`, `OrdinalIgnoreCase` | `equals(toLower(x), toLower(y))` | `x.ToLower = y.ToLower` | not run |

## Nothing, null and empty

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `x Is Nothing`, `x == null` | `equals(x, null)` | **Is blank**; an empty text for values from a sheet | not run |
| `String.IsNullOrEmpty(x)` | `empty(coalesce(x, ''))` | `IsEmpty(x)` | not run |
| `String.IsNullOrWhiteSpace(x)` | `empty(trim(coalesce(x, '')))` | `IsEmpty(x.Trimmed)` | not run |
| `If(x, "a")`, `x ?? "a"` | `coalesce(x, 'a')`; an empty text is not null | `IF IsEmpty(x) THEN` with `SET` | not run |
| `row("A").ToString` of an empty cell | `string(item()?['A'])` gives an empty text; without `string` a function gets `null` and fails | `Row['A']`; an empty cell can be blank or empty text: test it | not run |
| VB joins `Nothing` as empty text | `concat` does the same (test it) | The same | not run |

## Numbers and culture

The source works with the regional settings of its PC or with a named culture. A cloud flow uses `en-US` unless a function gets another one.
A desktop flow uses the settings of its PC. Ask in which culture the data is written, and name it.

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `CInt(x)`, `Integer.Parse`, `Convert.ToInt32` | `int(x)`: whole numbers only, `'12.5'` fails. `CInt` of a fraction rounds half to even: see "Rounding" | `Text.ToNumber` | cloud verified |
| `CDbl(x)`, `Double.Parse`, `CDec`, `Decimal.Parse` | `float(x, 'de-DE')`. An empty text fails. It accepts odd separators: `'12,3,4'` is 1234, so test the form of doubtful data | `Text.ToNumber`: which separators it takes depends on the PC (check). For sure: **Replace text** to the form `1234.56`, or a .NET script with `CultureInfo` | not run |
| Money in `Decimal` | `decimal(x)` keeps the digits but gives a number: wrap the result in `string()`. Sums: count in the smallest unit as whole numbers | A .NET script with `decimal` when the last digit matters | not run |
| `Double.TryParse`, `IsNumeric` | `isFloat(x, 'de-DE')`, `isInt(x)` | `Text.ToNumber` with `ON ERROR` | not run |
| `x.ToString("N2")`, `"F2"`, `"#,##0.00"` | `formatNumber(x, 'N2', 'de-DE')`; x is a number, not a text | `Text.FromNumber` with decimal places and separator. It **cuts off** further digits, it does not round: round first | not run |
| `x.ToString()` of a number | `string(x)`: always a point | `$'''%x%'''`: form depends on the PC (check) | not run |
| `+ - * /`, `Mod`, `%`, `\` | `add`, `sub`, `mul`, `div`, `mod`. `div` of two whole numbers cuts off (`\` in VB, `/` in C#); for VB `/` make one side a fraction: `div(x, float(y))` | `+ - * /`. Whole part: `Variables.TruncateNumber.GetIntegerPart`. No remainder: `x - y * whole part` | not run |
| `Math.Max`, `Math.Min` | `max(a, b)`, `min(a, b)` | `IF` | not run |
| `Math.Abs` | `if(less(x, 0), mul(x, -1), x)` | `IF` | not run |
| `Math.Floor`, `Ceiling` | Whole part of a positive number: `int(first(split(string(x), '.')))`. Negative numbers differ | `GetIntegerPart`, correct negative numbers | not run |

### Rounding

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `Math.Round(x, 2)`, `CInt`: half goes to the even digit | No round function. `float(formatNumber(x, 'F2', 'en-US'), 'en-US')` rounds, but a half goes away from zero (check with 0.125) | `Variables.TruncateNumber.RoundNumber`; what happens with a half is not documented: check, or a .NET script with `Math.Round` | not run |
| `Math.Round(x, 2, MidpointRounding.AwayFromZero)` | The same expression | The same | not run |

Test amounts at the boundary (for example 1000.005 against 1000) before relying on either.

## Choosing a value

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `If(c, a, b)`, `c ? a : b` | `if(c, a, b)` | `IF c THEN` / `SET` / `ELSE` / `SET` / `END` | cloud verified |
| Several `If` on one value | Nested `if`; many values: an object as a table of values, `outputs('Map')?[x]` with `coalesce` for the default | `SWITCH`, or a custom object `Map[x]` | not run |
| `AndAlso`, `OrElse`, `Not`, `&&`, `\|\|`, `!` | `and(a, b)`, `or(a, b)`, `not(a)`; do not count on the second part being skipped | `(a) AND (b)`, `(a) OR (b)`, `NOT(a)` | not run |
| `CBool(x)`, `Boolean.Parse` | `bool(x)`, or `equals(toLower(x), 'true')` | `x = $'''True'''` | not run |

## Lists, tables and dictionaries

A table is an array of objects in a cloud flow and a data table in a desktop flow. Rows and lists count from 0.

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `row("A")`, `row.Item("A")` | `item()?['A']`, `items('Loop')?['A']` | `CurrentRow['A']` | not run |
| `dt.Rows(0)("A")` | `first(x)?['A']`, `x[2]?['A']` | `Table[0]['A']` | not run |
| `dt.Rows.Count`, `list.Count` | `length(x)` | `Table.RowsCount`, `List.Count` | not run |
| `dt.Columns` | None; take the names from V | `Table.Columns` | not run |
| `.Where(...)`, `dt.Select("...")` | `Query` | `Variables.FilterDataTable`, or loop and `IF` | cloud verified |
| `.Any(...)` | `greater(length(body('Filter')), 0)`; for a list of keys `contains(keys, x)` | `Variables.FindOrReplaceInDataTable.FindItemInDataTableByColumnIndex`; result has rows | not run |
| `.First(...)`, `.FirstOrDefault` | `first(body('Filter'))?['A']`; `null` when none. `.First` of the source fails instead: add a check | Loop with `EXIT LOOP`, or the filter and `[0]` after a check of the count | cloud verified |
| `.Last()` | `last(x)` | `List[List.Count - 1]` | not run |
| `.Select(...)` | `Select` | `Variables.RetrieveDataTableColumnIntoList`, or a loop | not run |
| `.Sum(...)` | No function. Loop with `IncrementVariable`; or for a list of numbers `xpath(xml(json(concat('{"r":{"n":', string(body('Numbers')), '}}'))), 'sum(/r/n)')`; an empty list needs a check | Loop with `Variables.IncreaseVariable` | not run |
| `.Max`, `.Min` | `max(list)`, `min(list)` | Sort and take the first | not run |
| `.OrderBy(...)`, `dt.DefaultView.Sort` | `sort(x, 'A')`, `reverse(sort(x, 'A'))`; numbers held as text sort as text | `Variables.SortDataTable.SortWithColumnName` | not run |
| `.Distinct()`, `ToTable(True, "A")` | `union(x, x)` | `Variables.RemoveDuplicateItemsFromList`, `Variables.DeleteDuplicateRowsFromDataTable` | not run |
| `.GroupBy(...)` | `union` of the keys, loop over them, `Query` per key | The same | not run |
| Join of two tables | `Query` inside a loop over the first | `Variables.JoinDataTable` | not run |
| `New List(Of String) From {...}` | `createArray('a', 'b')` | `[$'''a''', $'''b''']` | not run |
| `list.Add(x)` | `AppendToArrayVariable` | `Variables.AddItemToList` | not run |
| `New Dictionary ... From {{"a", 1}}` | An object in a `Compose` | `{ 'a': 1 }` | not run |
| `dict("a") = x` | `setProperty(d, 'a', x)` into another action or variable | `SET d['a'] TO x` | not run |
| `dict.ContainsKey("a")` | `contains(d, 'a')` | No test; give each key a start value | not run |
| `JObject.Parse(x)("a")` | `json(x)?['a']`, or `ParseJson` | `Variables.ConvertJsonToCustomObject`, then `Obj['a']` | not run |
| XML, XPath | `xpath(xml(x), '/a/b/text()')`; the result is a list: `first(...)`. Namespaces: `local-name()` | `XML.ExecuteXPathQuery.ExecuteXPath` | not run |

## Dates

`utcNow()` is universal time. A cloud flow has no local time: name the time zone. A desktop flow uses the clock of its PC.

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `Now`, `DateTime.Now` | `convertTimeZone(utcNow(), 'UTC', '<Windows time zone>')` | `DateTime.GetCurrentDateTime.Local` | not run |
| `Today`, `Now.Date` | The same with `'yyyy-MM-dd'` as format | The same with `DateTime.DateTimeFormat.DateOnly` | not run |
| `.ToString("dd/MM/yyyy")` | `formatDateTime(x, 'dd/MM/yyyy', 'en-GB')`. `MM` is month, `mm` is minutes; `/` and `:` follow the culture | `Text.ConvertDateTimeToText.FromCustomDateTime` | not run |
| `DateTime.Parse`, `CDate`, `ParseExact` | `parseDateTime(x, 'en-GB', 'dd/MM/yyyy')`. Ask for the form: `03/04` is read differently per culture | `Text.ConvertTextToDateTime.ToDateTimeCustomFormat` | not run |
| `.AddDays(n)`, `.AddHours`, `.AddMinutes` | `addDays(x, n)`, `addHours`, `addMinutes` | `DateTime.Add`; a minus sign subtracts | not run |
| `.AddMonths(n)`, `.AddYears` | `addToTime(x, n, 'Month')`, `'Year'` | None: `DateTime.Add` knows seconds to days. .NET script | not run |
| `(a - b).Days`, `DateDiff` | `div(sub(ticks(a), ticks(b)), 864000000000)` | `DateTime.Subtract` | not run |
| `.DayOfWeek` | `dayOfWeek(x)`: Sunday is 0 | `x.DayOfWeek`: the name of the day (check its language) | not run |
| `.Year`, `.Month`, `.Day` | `int(formatDateTime(x, 'yyyy'))`, `dayOfMonth(x)` | `x.Year`, `x.Month`, `x.Day` | not run |
| First, last day of the month | `startOfMonth(x)`; last: `addDays(startOfMonth(addToTime(x, 1, 'Month')), -1)` | .NET script | not run |
| `a < b` for dates | `less(ticks(a), ticks(b))` | `a < b` for two dates | not run |
| Date in a workbook | Excel Online gives the serial number unless the read action has `dateTimeFormat` `ISO 8601`. From a serial number: `addDays('1899-12-30', int(x))` | Read as typed values gives a date; as plain text what the cell shows | not run |
| Date part in a file name | `formatDateTime(..., 'yyyyMMdd-HHmmss')` | The same format in the custom form | not run |

Working days and holidays have no function in either: ask for the calendar and keep it as a list.

## Paths and surroundings

| Source | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `Directory.GetCurrentDirectory()`, project folder | Environment variable with site, library and folder | Input `RootFolder` | not run |
| `Path.Combine(a, b)` | `concat(a, '/', b)` | `$'''%a%\\%b%'''`; a backslash before `%` has to be doubled | not run |
| `Path.GetFileName`, `GetExtension`, `GetDirectoryName` | `last(split(x, '/'))`, `last(split(x, '.'))` | `File.GetPathPart`; or `CurrentFile.Name`, `.Extension`, `.Directory` | not run |
| `Environment.UserName`, `Environment.GetEnvironmentVariable` | None: a setting | `System.GetEnvironmentVariable.GetEnvironmentVariable` | not run |
| `Environment.GetFolderPath` | None | `Folder.GetSpecialFolder` | not run |
| `config("Name")`, `in_Config("Name").ToString` | `@parameters('<key>')` | Input of the flow | not run |
| `ex.Message`, `exception.Source` | `result()` of the scope, see [steps.md](steps.md) | **Get last error** | cloud verified |

An expression that is not in these tables: work out what it computes from its `intent` and the text, write it, and check it with two or
three values from the source, a boundary and an empty value included. When it needs .NET objects, use a script in a desktop flow.
