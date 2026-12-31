# Writing a cloud flow: `flows/<key>.cloud.json`

Created: 2026-12-31 | Last updated: 2026-12-31

What to use for a V step is in [actions.md](actions.md) and [steps.md](steps.md). This file gives the JSON.

Marks: `verified` ran in Power Platform. `seen in an export` was read in public flows of others. `not run` is built from Microsoft's
description of the connector and did not run. In a heading, the mark holds for the whole part.

## The file

`{ "triggers": { one trigger }, "actions": { ... } }`, nothing else. `build-solution.js` adds the rest: connection references,
`$connections`, `$authentication`, the parameters of environment variables. Do not write `authentication` or `$schema` yourself.

| In the file | Meaning |
|---|---|
| `"connectionName": "sharepoint"` | `key` of an entry in `connectionReferences` of `solution.json` |
| `@parameters('MailRedirect')` | Value of the environment variable with this `key`. Not for the type `secret` |
| `{{flow:desk}}` | Id of the flow with this `key` |
| `{{env:ApiKey}}` | Schema name of the environment variable with this `key` |

Start from `templates/cloud-flow.cloud.json`.

## Rules

**Names**
- The name of an action is its key in the JSON. It is unique in the **whole flow**, also across scopes, branches and loops.
- Write `_` for each space: `Get_rows` is shown as "Get rows". Use letters, digits and `_` only, at most 80 characters.
- Renaming an action means changing every `runAfter`, `outputs()`, `body()`, `items()` and `result()` that names it.

**Order**
- `runAfter` names actions of the **same** block only. The first action of each block has `"runAfter": {}`.
- States: `Succeeded`, `Failed`, `Skipped`, `TimedOut`. Several names in `runAfter`: all of them must have ended in one of their states.
- Two actions with the same `runAfter` run side by side.

**Expressions**
- `"@int(outputs('Amount'))"` keeps the type. `"Total: @{outputs('Amount')}"` is always a text. `"@{...}"` alone also gives a text:
  use it for a text, never for a number, list, boolean or file content.
- A text in an expression stands in `'...'`; an apostrophe is written twice: `'it''s'`. A text that starts with a real `@` is written `@@`.
- `?['field']` gives `null` for a missing field, `['field']` fails.
- Results: `outputs('Compose_name')`, `body('Action')`, `outputs('Action')?['body/value']`, `triggerBody()?['field']`,
  `items('Loop_name')?['Column']`, `item()` inside Query and Select, `variables('name')`.
- A function that does not exist (`now`, `isNull`, `toString`, `padLeft`) is often noticed only in the run. Use the names of the
  [function list](https://learn.microsoft.com/en-us/azure/logic-apps/workflow-definition-language-functions-reference).

**Designer-safe forms:** the flow also has to open in the designer.
- Connector actions have the type `OpenApiConnection`; those that wait for an answer `OpenApiConnectionWebhook`.
- Nested fields are written flat with a slash: `"emailMessage/To"`, `"item/Status"`, not as objects in objects.
- A Condition is `and` or `or` with a list of single comparisons, even for one.
- `InitializeVariable` stands at the top level only, before all scopes and loops, one variable each.
- `description` holds the V step ids and at most 256 characters.

**Limits:** 500 actions, 8 levels of nesting, 25 cases in a Switch
([limits](https://learn.microsoft.com/en-us/power-automate/limits-and-config)).

## Triggers

- `timeZone` takes Windows names: `Europe/London` is `GMT Standard Time`, `Europe/Vienna` and `Europe/Berlin` are
  `W. Europe Standard Time`.
- Every 15 minutes on weekdays: `frequency` `Week` with `schedule` `weekDays`, `hours` `0` to `23`, `minutes` `[0,15,30,45]`
  (not run).
- With no mail to a real receiver, `MailRedirect` still holds for the failure mail; a flow without any mail needs none.

**Button** `seen in an export`. Also the trigger of a child flow. Inputs are read with `triggerBody()?['folder']`.

```json
{
  "manual": {
    "type": "Request",
    "kind": "Button",
    "description": "added: started by hand",
    "inputs": {
      "schema": {
        "type": "object",
        "properties": {
          "folder": { "type": "string", "title": "Folder", "description": "Folder to read", "x-ms-dynamically-added": true, "x-ms-content-hint": "TEXT" }
        },
        "required": ["folder"]
      }
    }
  }
}
```

**Recurrence.** `verified` with frequency, interval and `endTime`; `not run`: `schedule`, `timeZone`. Without a `startTime` in the
future it runs at once when the flow is turned on. `timeZone` takes Windows names such as `India Standard Time`; `startTime` then has no `Z`.

```json
{
  "Recurrence": {
    "type": "Recurrence",
    "description": "added: every working day at 07:30",
    "recurrence": {
      "frequency": "Week",
      "interval": 1,
      "timeZone": "India Standard Time",
      "schedule": { "weekDays": ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday"], "hours": ["7"], "minutes": [30] }
    }
  }
}
```

**A mail arrives** `not run`. Fields: `folderPath`, `to`, `cc`, `toOrCc`, `from`, `importance`, `fetchOnlyWithAttachment`,
`includeAttachments`, `subjectFilter` ([connector](https://learn.microsoft.com/en-us/connectors/office365/)). A shared mailbox has
`SharedMailboxOnNewEmailV2` with `mailboxAddress`, `folderId`, `hasAttachments`.

```json
{
  "When_a_new_email_arrives": {
    "type": "OpenApiConnectionNotification",
    "description": "added: one run per mail",
    "splitOn": "@triggerOutputs()?['body/value']",
    "inputs": {
      "host": { "connectionName": "outlook", "operationId": "OnNewEmailV3", "apiId": "/providers/Microsoft.PowerApps/apis/shared_office365" },
      "parameters": { "folderPath": "Inbox", "subjectFilter": "Invoice", "importance": "Any", "fetchOnlyWithAttachment": true, "includeAttachments": true }
    }
  }
}
```

**A file is created in a SharePoint library** `not run`. Gives the properties; read the content with `GetFileContent` and
`triggerBody()?['{Identifier}']`. For a list row use `GetOnNewItems`, for new or changed `GetOnUpdatedFileItems` and `GetOnUpdatedItems`,
with the same shape.

```json
{
  "When_a_file_is_created": {
    "type": "OpenApiConnection",
    "description": "added: one run per file",
    "recurrence": { "frequency": "Minute", "interval": 1 },
    "splitOn": "@triggerOutputs()?['body/value']",
    "conditions": [ { "expression": "@equals(triggerBody()?['{IsFolder}'], false)" } ],
    "runtimeConfiguration": { "concurrency": { "runs": 1 } },
    "inputs": {
      "host": { "connectionName": "sharepoint", "operationId": "GetOnNewFileItems", "apiId": "/providers/Microsoft.PowerApps/apis/shared_sharepointonline" },
      "parameters": { "dataset": "@parameters('SiteUrl')", "table": "@parameters('LibraryId')" }
    }
  }
}
```

- `splitOn` starts one run per entry. Without it one run gets the list.
- `conditions` are checked before a run starts. `runs: 1` lets one run work at a time.
- OneDrive: `OnNewFileV2` with `folderId` (an id, not a path): add this trigger once in the designer and copy it.
- A trigger may not accept an environment variable in `dataset` or `table` (`not run`). When the flow cannot be turned on, write the real value.
- **A row in Excel has no trigger.** Use a recurrence and a status column.

## Data

`?['Column']` gives empty for a missing column and hides it: read key columns and columns V needs with `['Column']`.

**Compose** holds a value that does not change `verified`.

```json
{
  "Amount": { "type": "Compose", "description": "main-2: amount as number", "runAfter": {}, "inputs": "@int(triggerBody()?['amount'])" },
  "Decision": {
    "type": "Compose", "description": "main-3: above 1000 needs approval", "runAfter": { "Amount": ["Succeeded"] },
    "inputs": "@if(greater(outputs('Amount'), 1000), 'needs approval', 'approved')"
  }
}
```

**Variables** hold what changes `seen in an export`. Types: `string`, `integer`, `float`, `boolean`, `array`, `object`. A `SetVariable` may not
read the same variable: compute it in a Compose first.

```json
{
  "Init_count": { "type": "InitializeVariable", "description": "added: counter", "runAfter": {}, "inputs": { "variables": [ { "name": "count", "type": "integer", "value": 0 } ] } },
  "Init_errors": { "type": "InitializeVariable", "description": "added: failed rows", "runAfter": { "Init_count": ["Succeeded"] }, "inputs": { "variables": [ { "name": "errors", "type": "array", "value": [] } ] } },
  "Add_one": { "type": "IncrementVariable", "description": "main-4: count", "runAfter": { "Init_errors": ["Succeeded"] }, "inputs": { "name": "count", "value": 1 } },
  "Set_count": { "type": "SetVariable", "description": "main-5: start again", "runAfter": { "Add_one": ["Succeeded"] }, "inputs": { "name": "count", "value": 0 } },
  "Add_error": { "type": "AppendToArrayVariable", "description": "main-6: keep the row", "runAfter": { "Set_count": ["Succeeded"] }, "inputs": { "name": "errors", "value": { "Row": 4, "Text": "No amount" } } }
}
```

**Filter array, Select, Join, HTML table, Parse JSON.** Filter array `verified`; the others `seen in an export`.

```json
{
  "Open_rows": {
    "type": "Query", "description": "main-7: open rows only", "runAfter": {},
    "inputs": { "from": "@outputs('List_rows')?['body/value']", "where": "@equals(trim(coalesce(item()?['Status'], '')), 'Open')" }
  },
  "Mail_rows": {
    "type": "Select", "description": "main-8: columns of the mail", "runAfter": { "Open_rows": ["Succeeded"] },
    "inputs": { "from": "@body('Open_rows')", "select": { "Number": "@item()?['Number']", "Amount": "@formatNumber(float(item()?['Amount']), '0.00', 'en-US')" } }
  },
  "Rows_as_table": {
    "type": "Table", "description": "main-8: table of the mail", "runAfter": { "Mail_rows": ["Succeeded"] },
    "inputs": { "from": "@body('Mail_rows')", "format": "HTML" }
  },
  "Numbers_only": {
    "type": "Select", "description": "main-9: list of numbers", "runAfter": { "Open_rows": ["Succeeded"] },
    "inputs": { "from": "@body('Open_rows')", "select": "@item()?['Number']" }
  },
  "Numbers_as_text": {
    "type": "Join", "description": "main-9: numbers in one text", "runAfter": { "Numbers_only": ["Succeeded"] },
    "inputs": { "from": "@body('Numbers_only')", "joinWith": "; " }
  },
  "Parse_answer": {
    "type": "ParseJson", "description": "main-10: read the answer", "runAfter": {},
    "inputs": { "content": "@body('Call_service')", "schema": { "type": "object", "properties": { "id": { "type": "string" }, "total": { "type": ["number", "null"] } } } }
  }
}
```

## Control

**Condition** `seen in an export`. `else` may be left out. Several branches of `elseIf` nest in `else`.

```json
{
  "Amount_above_limit": {
    "type": "If", "description": "main-11: above 1000", "runAfter": {},
    "expression": { "and": [ { "greater": ["@float(item()?['Amount'])", 1000] }, { "not": { "equals": ["@item()?['Status']", "Done"] } } ] },
    "actions": { "Needs_approval": { "type": "Compose", "description": "main-12: result", "runAfter": {}, "inputs": "needs approval" } },
    "else": { "actions": { "No_approval": { "type": "Compose", "description": "main-13: result", "runAfter": {}, "inputs": "approved" } } }
  }
}
```

Names of comparisons: `equals`, `greater`, `greaterOrEquals`, `less`, `lessOrEquals`, `contains`, `startsWith`, `endsWith`; `not` goes around one.

**Switch** `seen in an export`. `case` is a fixed text or whole number. `default` is needed, also when empty.

```json
{
  "By_department": {
    "type": "Switch", "description": "main-14: per department", "runAfter": {},
    "expression": "@toLower(trim(outputs('Department')))",
    "cases": {
      "Finance": { "case": "finance", "actions": { "Folder_finance": { "type": "Compose", "description": "main-15: folder", "runAfter": {}, "inputs": "/Finance" } } },
      "Sales": { "case": "sales", "actions": { "Folder_sales": { "type": "Compose", "description": "main-16: folder", "runAfter": {}, "inputs": "/Sales" } } }
    },
    "default": { "actions": {} }
  }
}
```

**Apply to each, one at a time** `seen in an export`. `repetitions: 1` keeps the order and is needed when the loop changes variables, one
workbook or one list. More than 1 only when the passes do not touch each other.

```json
{
  "For_each_row": {
    "type": "Foreach", "description": "main-17: every open row", "runAfter": {},
    "foreach": "@body('Open_rows')",
    "runtimeConfiguration": { "concurrency": { "repetitions": 1 } },
    "actions": {
      "Row_number": { "type": "Compose", "description": "main-18: number of the row", "runAfter": {}, "inputs": "@items('For_each_row')?['Number']" }
    }
  }
}
```

**Do until** `seen in an export`. The expression is the condition to **stop**, checked after each pass. Set both limits. Reaching a limit does
not fail the flow: test the condition again after the loop.

```json
{
  "Until_ready": {
    "type": "Until", "description": "main-19: wait for the result", "runAfter": {},
    "expression": "@equals(variables('status'), 'ready')",
    "limit": { "count": 20, "timeout": "PT1H" },
    "actions": {
      "Wait_a_minute": { "type": "Wait", "description": "main-20: pause", "runAfter": {}, "inputs": { "interval": { "count": 1, "unit": "Minute" } } },
      "Read_status": { "type": "SetVariable", "description": "main-21: new status", "runAfter": { "Wait_a_minute": ["Succeeded"] }, "inputs": { "name": "status", "value": "ready" } }
    }
  }
}
```

**Terminate** ends the whole run with `Succeeded`, `Failed` or `Cancelled` `verified` (`Failed`). It is not allowed inside `Foreach` and `Until`:
set a variable there and terminate after the loop.

**HTTP** `seen in an export`, premium.

```json
{
  "Call_service": {
    "type": "Http", "description": "main-22: send the order", "runAfter": {},
    "inputs": {
      "method": "POST",
      "uri": "@concat(parameters('ServiceUrl'), '/orders?number=', encodeUriComponent(outputs('Number')))",
      "headers": { "Content-Type": "application/json", "Accept": "application/json" },
      "body": { "number": "@outputs('Number')", "amount": "@outputs('Amount')" },
      "retryPolicy": { "type": "none" }
    },
    "limit": { "timeout": "PT2M" }
  }
}
```

- The status is `outputs('Call_service')?['statusCode']`. A status from 400 on fails the action; handle it with `runAfter` `Failed`.
- Retry forms: `{"type": "none"}`, `{"type": "fixed", "count": 3, "interval": "PT20S"}`, `{"type": "exponential", "count": 4, "interval": "PT10S"}`.
  Without one, a failed call is repeated. Set `none` where a repeat would do the work twice: mail, new row, payment.

## The flow reports its own error

`verified`. Without this the run history of the environment only says "An action failed". All work stands in the scope `Main`; the next
action finds what failed there; the last one ends the run with its name and message.

```json
{
  "Main": {
    "type": "Scope", "description": "added: all work", "runAfter": {},
    "actions": { "Amount": { "type": "Compose", "description": "main-2: amount", "runAfter": {}, "inputs": "1200" } }
  },
  "Failed_actions": {
    "type": "Query", "description": "added: what failed", "runAfter": { "Main": ["Failed", "TimedOut"] },
    "inputs": { "from": "@result('Main')", "where": "@equals(item()?['status'], 'Failed')" }
  },
  "Report_error": {
    "type": "Terminate", "description": "added: end the run with the error", "runAfter": { "Failed_actions": ["Succeeded"] },
    "inputs": {
      "runStatus": "Failed",
      "runError": {
        "code": "@{first(body('Failed_actions'))?['name']}",
        "message": "@{coalesce(first(body('Failed_actions'))?['error']?['message'], string(first(body('Failed_actions'))))}"
      }
    }
  }
}
```

- `InitializeVariable` stands **before** `Main`, because it is not allowed in a scope.
- `result('Main')` lists the actions directly in `Main`. When a loop or condition in it fails, the message is only "An action failed". For a
  part whose error matters, use the same pattern inside: a scope in the loop, `result('<that scope>')`, and the message in a variable.
- A failure that the flow handled, such as the 404 of a "does this file exist" test, is in the list too. Leave it out, or a later error is
  reported as that one: `"where": "@and(equals(item()?['status'], 'Failed'), not(equals(item()?['name'], 'Look_for_report')))"`.
- `result()` on an `If` or on a skipped scope was not tried: use it on scopes that ran.
- When only `TimedOut` occurred the list may be empty and the message is empty too.
- To add a mail about the error, put it between `Failed_actions` and `Report_error`; `Report_error` then runs after the mail on
  `Succeeded` **and** `Failed`.
- `string(...)` of a failed action can hold its inputs. Do not use it in a scope that handles secrets.

## Only 404 means "not there"

`not run`. A test for a file fails for a missing permission too. Treat only the status 404 as missing and end on every other failure,
otherwise finished work is done again.

```json
{
  "Look_for_report": {
    "type": "OpenApiConnection", "description": "main-5: is there a report", "runAfter": {},
    "inputs": {
      "host": { "connectionName": "sharepoint", "operationId": "GetFileMetadataByPath", "apiId": "/providers/Microsoft.PowerApps/apis/shared_sharepointonline" },
      "parameters": { "dataset": "@parameters('SiteUrl')", "path": "/Shared Documents/Reports/report.xlsx" }
    }
  },
  "Failed_for_another_reason": {
    "type": "If", "description": "added: only 404 means that there is no report", "runAfter": { "Look_for_report": ["Succeeded", "Failed", "TimedOut"] },
    "expression": { "and": [
      { "not": { "equals": [ "@coalesce(outputs('Look_for_report')?['statusCode'], 0)", 200 ] } },
      { "not": { "equals": [ "@coalesce(outputs('Look_for_report')?['statusCode'], 0)", 404 ] } }
    ] },
    "actions": {
      "Stop_on_lookup": {
        "type": "Terminate", "description": "added: end the run", "runAfter": {},
        "inputs": { "runStatus": "Failed", "runError": { "code": "Look_for_report", "message": "The report could not be looked up." } }
      }
    }
  }
}
```

## The first failed item ends the run

`not run`. `Terminate` is not allowed in a loop. `Stopped` (boolean, `false`) and `Stop_message` (string) are initialised before the
outermost scope; the loop runs one pass at a time.

```json
{
  "Each_item": {
    "type": "Foreach", "description": "main-7: each item", "runAfter": {}, "foreach": "@outputs('Items')",
    "runtimeConfiguration": { "concurrency": { "repetitions": 1 } },
    "actions": {
      "Not_stopped": {
        "type": "If", "description": "added: skip the rest after a failure", "runAfter": {},
        "expression": { "and": [ { "equals": [ "@variables('Stopped')", false ] } ] },
        "actions": {
          "Pass": {
            "type": "Scope", "description": "added: one item", "runAfter": {},
            "actions": { "Amount": { "type": "Compose", "description": "main-8: amount", "runAfter": {}, "inputs": "@int(items('Each_item'))" } }
          },
          "Stop": {
            "type": "SetVariable", "description": "added: remember the failure", "runAfter": { "Pass": ["Failed", "TimedOut"] },
            "inputs": { "name": "Stopped", "value": true }
          },
          "Failed_part": {
            "type": "Query", "description": "added: what failed", "runAfter": { "Stop": ["Succeeded"] },
            "inputs": { "from": "@result('Pass')", "where": "@equals(item()?['status'], 'Failed')" }
          },
          "Keep_message": {
            "type": "SetVariable", "description": "added: keep its message", "runAfter": { "Failed_part": ["Succeeded"] },
            "inputs": { "name": "Stop_message", "value": "@{first(body('Failed_part'))?['name']}: @{first(body('Failed_part'))?['error']?['message']}" }
          }
        }
      }
    }
  },
  "End_as_failed": {
    "type": "If", "description": "added: the first failed item ends the run", "runAfter": { "Each_item": ["Succeeded"] },
    "expression": { "and": [ { "equals": [ "@variables('Stopped')", true ] } ] },
    "actions": {
      "Stop_run": {
        "type": "Terminate", "description": "added: end the run", "runAfter": {},
        "inputs": { "runStatus": "Failed", "runError": { "code": "Item", "message": "@variables('Stop_message')" } }
      }
    }
  }
}
```

## Connector calls

All have this shape. `apiId` ends with the `connector` of the connection reference.

```json
{
  "Get_file": {
    "type": "OpenApiConnection", "description": "main-23: read the file", "runAfter": {},
    "inputs": {
      "host": { "connectionName": "sharepoint", "operationId": "GetFileContentByPath", "apiId": "/providers/Microsoft.PowerApps/apis/shared_sharepointonline" },
      "parameters": { "dataset": "@parameters('SiteUrl')", "path": "/Shared Documents/In/orders.csv", "inferContentType": false }
    }
  }
}
```

The tables below give `operationId` and `parameters`. Bold parameters are required.

### SharePoint: `shared_sharepointonline`

`GetItems`, `GetFileItems`, `PostItem`, `PatchItem`, `PatchFileItem`, `CreateFile`, `CopyFileAsync`, `HttpRequest` `seen in an export`; the others `not run`.
Source: [connector](https://learn.microsoft.com/en-us/connectors/sharepointonline/).

| Operation | Parameters | Result |
|---|---|---|
| `GetFileContentByPath` | **`dataset`** (site address), **`path`**, `inferContentType` | `body(...)` is the content |
| `GetFileContent` | **`dataset`**, **`id`** (file identifier, not the number) | The same |
| `GetFileMetadataByPath` | **`dataset`**, **`path`** | `body/Id`, `body/Name`, `body/Path`. Fails when the file is missing |
| `GetFileItems` | **`dataset`**, **`table`** (library), `folderPath`, `$filter`, `$orderby`, `$top`, `viewScopeOption` | `body/value` with `{Identifier}`, `{FilenameWithExtension}`, `{IsFolder}`, `ID` |
| `CreateFile` | **`dataset`**, **`folderPath`** (starts with the library), **`name`**, **`body`** | `body/Id`, `body/Path` |
| `UpdateFile` | **`dataset`**, **`id`**, **`body`** | |
| `DeleteFile` | **`dataset`**, **`id`** | |
| `CopyFileAsync`, `MoveFileAsync` | **`dataset`**, **`parameters/sourceFileId`**, **`parameters/destinationDataset`**, **`parameters/destinationFolderPath`**, **`parameters/nameConflictBehavior`** (whole number; `1` was seen; copy others from the designer) | |
| `CreateNewFolder` | **`dataset`**, **`table`**, **`parameters/path`** (form with the slash not run) | |
| `GetItems` | **`dataset`**, **`table`** (list), `$filter`, `$orderby`, `$top`, `folderPath`, `viewScopeOption` | `body/value` |
| `PostItem` | **`dataset`**, **`table`**, `item/<Column>`; choice column `item/<Column>/Value` | `body/ID` |
| `PatchItem`, `PatchFileItem` | **`dataset`**, **`table`**, **`id`** (number), `item/<Column>`. `PatchItem` also needs the required columns of the list | |
| `HttpRequest` | **`dataset`**, **`parameters/method`**, **`parameters/uri`**, `parameters/headers`, `parameters/body` | |

- `table` takes the id of the list or library. A name was accepted in public flows for lists; the designer writes the id.
- `<Column>` is the internal name of the column, which does not change when the column is renamed.
- Filter values: `"$filter": "Status eq 'Open' and FileLeafRef eq '@{replace(outputs('Name'), '''', '''''')}'"`.
- `GetItems` and `GetFileItems` return 100 entries unless `$top` or paging (below) is set.
- A large file: add `"runtimeConfiguration": { "contentTransfer": { "transferMode": "Chunked" } }` to `CreateFile` (`seen in an export`).

### OneDrive for Business: `shared_onedriveforbusiness`

`not run`. Source: [connector](https://learn.microsoft.com/en-us/connectors/onedriveforbusiness/).

| Operation | Parameters |
|---|---|
| `GetFileContentByPath`, `GetFileMetadataByPath` | **`path`** such as `/In/orders.csv` |
| `GetFileContent`, `GetFileMetadata`, `DeleteFile` | **`id`** |
| `FindFilesByPath` | **`query`**, **`path`**, **`findMode`** (copy its value once from the designer), `maxFileCount` (1 to 100) |
| `ListFolderV2` | **`id`** of the folder; `body/value` holds the entries |
| `CreateFile` | **`folderPath`**, **`name`**, **`body`** |
| `UpdateFile` | **`id`**, **`body`** |
| `CopyDriveFileByPath`, `MoveFileByPath` | **`source`**, **`destination`** (with the file name), `overwrite` |
| `ExtractFolderV2` | **`source`**, **`destination`**, `overwrite`. 50 MB and 100 files at most |

### Excel Online (Business): `shared_excelonlinebusiness`

Not run: whether an empty text in `PatchItem` clears a cell, and whether `table` accepts an environment variable.

`not run`. Source: [connector](https://learn.microsoft.com/en-us/connectors/excelonlinebusiness/).

| Operation | Parameters besides the four for the table |
|---|---|
| `GetItems` (list rows) | `$filter`, `$orderby`, `$top`, `$skip`, `$select`, `dateTimeFormat` |
| `GetItem` | **`idColumn`**, **`id`**, `dateTimeFormat` |
| `AddRowV2` | **`item/<Column>`** for each column, `dateTimeFormat` |
| `PatchItem` (update) | **`idColumn`**, **`id`**, `item/<Column>` for the columns to change |
| `DeleteItem` | **`idColumn`**, **`id`** |
| `CreateTable` | **`Range`** such as `Sheet1!A1:F200`, `TableName`, `ColumnsNames`; without `table`. Whether these stand flat or below a prefix: copy once from the designer |

The four for the table:

| Parameter | Value |
|---|---|
| `source` | `me` for the OneDrive of the connection, or the address of the SharePoint site |
| `drive` | Id of the document library. Pick the workbook once in the designer and copy `source`, `drive` and `file` from the action's code view |
| `file` | Id of the file, or its path below the library: `In/orders.xlsx` |
| `table` | Name or id of the table |

```json
{
  "List_rows": {
    "type": "OpenApiConnection", "description": "main-24: read the rows", "runAfter": {},
    "inputs": {
      "host": { "connectionName": "excel", "operationId": "GetItems", "apiId": "/providers/Microsoft.PowerApps/apis/shared_excelonlinebusiness" },
      "parameters": { "source": "@parameters('ExcelSource')", "drive": "@parameters('ExcelDrive')", "file": "@parameters('ExcelFile')", "table": "Orders", "dateTimeFormat": "ISO 8601" }
    },
    "runtimeConfiguration": { "paginationPolicy": { "minimumItemCount": 5000 } }
  },
  "Update_row": {
    "type": "OpenApiConnection", "description": "main-25: set the status", "runAfter": { "List_rows": ["Succeeded"] },
    "inputs": {
      "host": { "connectionName": "excel", "operationId": "PatchItem", "apiId": "/providers/Microsoft.PowerApps/apis/shared_excelonlinebusiness" },
      "parameters": {
        "source": "@parameters('ExcelSource')", "drive": "@parameters('ExcelDrive')", "file": "@parameters('ExcelFile')", "table": "Orders",
        "idColumn": "Number", "id": "@outputs('Row_number')", "item/Status": "Done", "item/Checked on": "@utcNow('yyyy-MM-dd')"
      }
    }
  },
  "Add_row": {
    "type": "OpenApiConnection", "description": "main-26: write to the log", "runAfter": { "Update_row": ["Succeeded"] },
    "inputs": {
      "host": { "connectionName": "excel", "operationId": "AddRowV2", "apiId": "/providers/Microsoft.PowerApps/apis/shared_excelonlinebusiness" },
      "parameters": {
        "source": "@parameters('ExcelSource')", "drive": "@parameters('ExcelDrive')", "file": "@parameters('ExcelFile')", "table": "Log",
        "item/Number": "@outputs('Row_number')", "item/Text": "Done"
      },
      "retryPolicy": { "type": "none" }
    }
  }
}
```

- **The rows must be in an Excel table.** Without one the connector cannot read or write them: make the range a table once, or use a desktop flow.
- **256 rows without paging.** `minimumItemCount` turns paging on. The highest value depends on the licence (5,000 or 100,000).
- All values come back as texts. Without `dateTimeFormat` `ISO 8601` dates come back as serial numbers.
- `PatchItem` changes the row with that key. Keys must be unique, and the name of the key column is case-sensitive.
- The filter knows one function per column and only simple comparisons. Filter more with `Query`.
- Writes can be visible up to 30 seconds later, the workbook can stay locked up to 6 minutes, and it may have 25 MB at most. Read before the loop,
  write one row at a time, and do not read back at once what was written.
- Characters in column names that have a meaning in JSON paths (`/`, `~`, `[`): copy the parameter name once from the designer.

### Outlook: `shared_office365`

`SendEmailV2` with attachments `seen in an export`; the others `not run`. Source: [connector](https://learn.microsoft.com/en-us/connectors/office365/).

```json
{
  "Send_mail": {
    "type": "OpenApiConnection", "description": "main-27: send the result", "runAfter": {},
    "inputs": {
      "host": { "connectionName": "outlook", "operationId": "SendEmailV2", "apiId": "/providers/Microsoft.PowerApps/apis/shared_office365" },
      "parameters": {
        "emailMessage/To": "@if(equals(parameters('MailRedirect'), 'off'), outputs('Recipient'), parameters('MailRedirect'))",
        "emailMessage/Subject": "Order @{outputs('Row_number')}",
        "emailMessage/Body": "<p>Name: @{replace(replace(replace(outputs('Name'), '&', '&amp;'), '<', '&lt;'), '>', '&gt;')}</p>",
        "emailMessage/Importance": "Normal",
        "emailMessage/Attachments": [ { "Name": "orders.csv", "ContentBytes": "@body('Get_file')" } ]
      },
      "retryPolicy": { "type": "none" }
    }
  }
}
```

- `ContentBytes` takes the body of the action that read or made the file.
- The body is HTML: replace `&`, `<` and `>` in values and line breaks with `<br>`.
- `MailRedirect` is required: the test mailbox, or the word `off` for the real receivers. Empty ends the run before anything is read, with
  this as the first action:

```json
{
  "Redirect_is_set": {
    "type": "If", "description": "added: never mail real people by a forgotten setting", "runAfter": {},
    "expression": { "and": [ { "equals": [ "@empty(parameters('MailRedirect'))", true ] } ] },
    "actions": {
      "Stop_without_redirect": {
        "type": "Terminate", "description": "added: end the run", "runAfter": {},
        "inputs": { "runStatus": "Failed", "runError": { "code": "MailRedirect", "message": "Set MailRedirect to the test mailbox, or to off." } }
      }
    }
  }
}
```

- `emailMessage/Cc`, `Bcc`, `From`, `ReplyTo`. Several addresses are separated with `;`. `Cc` and `Bcc` also have to follow the redirect of the tests.
- Shared mailbox: `SharedMailboxSendEmailV2` with **`emailMessage/MailboxAddress`**.
- `GetEmailsV3`: `folderPath`, `fetchOnlyUnread`, `subjectFilter`, `from`, `includeAttachments`, `top` (10 without it). `MarkAsRead_V3`: **`messageId`**,
  **`isRead`**. `MoveV2`: **`messageId`**, **`folderPath`**. `GetAttachment_V2`: **`messageId`**, **`attachmentId`**, gives `body/contentBytes`.

### Approvals: `shared_approvals`

`seen in an export`. The run waits; a run ends after 30 days at most.

```json
{
  "Ask_for_approval": {
    "type": "OpenApiConnectionWebhook", "description": "main-28: approval", "runAfter": {},
    "limit": { "timeout": "P3D" },
    "inputs": {
      "host": { "connectionName": "approvals", "operationId": "StartAndWaitForAnApproval", "apiId": "/providers/Microsoft.PowerApps/apis/shared_approvals" },
      "parameters": {
        "approvalType": "Basic",
        "WebhookApprovalCreationInput/title": "Order @{outputs('Row_number')}",
        "WebhookApprovalCreationInput/assignedTo": "@parameters('Approver')",
        "WebhookApprovalCreationInput/details": "Amount: @{outputs('Amount')}",
        "WebhookApprovalCreationInput/enableNotifications": true,
        "WebhookApprovalCreationInput/enableReassignment": true
      }
    }
  }
}
```

- `Basic` is "first to respond", `BasicAwaitAll` "everyone must approve".
- The answer: `outputs('Ask_for_approval')?['body/outcome']` is `Approve` or `Reject`; comment
  `first(outputs('Ask_for_approval')?['body/responses'])?['comments']`. Compare the outcome with `Approve`; everything else is not approved.
- No answer in the time of `limit`: the action ends as `TimedOut`; add an action with that `runAfter`.
- To do something between asking and waiting: `CreateAnApproval` (`OpenApiConnection`, fields below `ApprovalCreationInput/`), then
  `WaitForAnApproval` (`OpenApiConnectionWebhook`) with **`approvalName`** `@outputs('Create_approval')?['body/name']`.

### Teams: `shared_teams`

`seen in an export` for a chat; the channel form is `not run`.

```json
{
  "Tell_in_Teams": {
    "type": "OpenApiConnection", "description": "main-29: message", "runAfter": {},
    "inputs": {
      "host": { "connectionName": "teams", "operationId": "PostMessageToConversation", "apiId": "/providers/Microsoft.PowerApps/apis/shared_teams" },
      "parameters": { "poster": "Flow bot", "location": "Chat with Flow bot", "body/recipient": "@parameters('TeamsRecipient')", "body/messageBody": "<p>Finished: @{variables('count')} orders</p>" }
    }
  }
}
```

A channel: `"location": "Channel"`, `"body/recipient/groupId"`, `"body/recipient/channelId"`. An adaptive card: `PostCardToConversation`, with the card
as JSON text in `body/messageBody`.

### Run a desktop flow: `shared_uiflow`

`not run`. Premium, and a registered machine that is not Windows Home. Source: [connector](https://learn.microsoft.com/en-us/connectors/uiflow/).

```json
{
  "Run_desktop_flow": {
    "type": "OpenApiConnection", "description": "main-30: work in the program", "runAfter": {},
    "limit": { "timeout": "PT2H" },
    "inputs": {
      "host": { "connectionName": "desktopflows", "operationId": "RunUIFlow_V2", "apiId": "/providers/Microsoft.PowerApps/apis/shared_uiflow" },
      "parameters": { "uiFlowId": "{{flow:desk}}", "runMode": "attended", "runPriority": "normal", "item/RootFolder": "@parameters('RootFolder')" },
      "retryPolicy": { "type": "none" }
    }
  },
  "Desktop_result": { "type": "Compose", "description": "main-31: its result", "runAfter": { "Run_desktop_flow": ["Succeeded"] }, "inputs": "@outputs('Run_desktop_flow')?['body/Result']" }
}
```

- `runMode` is `attended` or `unattended`. The inputs are `item/<name of the input>`, the outputs `body/<name of the output>`.
- When the action fails after an import, add it once in the designer, compare the parameters in its code view, and correct them here.
- An input and its answer hold 2 MB at most. Pass a file path instead of the content.
- Default is to wait for the end. Do not switch off the asynchronous pattern: then cancelling does not reach the desktop flow.

### Run a child flow

`seen in an export`. No connection. The child is a cloud flow of the same solution with a Button trigger and a **Response**.

```json
{
  "Run_child": {
    "type": "Workflow", "description": "main-32: one invoice", "runAfter": {},
    "inputs": { "host": { "workflowReferenceName": "{{flow:child}}" }, "body": { "number": "@outputs('Row_number')" } }
  },
  "Child_result": { "type": "Compose", "description": "main-33: its answer", "runAfter": { "Run_child": ["Succeeded"] }, "inputs": "@outputs('Run_child')?['body/result']" }
}
```

The end of the child:

```json
{
  "Answer": {
    "type": "Response", "kind": "PowerApp", "description": "child-9: result", "runAfter": { "Main": ["Succeeded"] },
    "inputs": {
      "statusCode": 200,
      "body": { "result": "@{outputs('Decision')}" },
      "schema": { "type": "object", "properties": { "result": { "type": "string", "title": "result", "x-ms-dynamically-added": true } } }
    }
  }
}
```

In the child every connection has to be set to "Use this connection" under **Run only users**; otherwise the parent cannot be saved or turned
on ([child flows](https://learn.microsoft.com/en-us/power-automate/create-child-flows)). This is done by the developer in the portal.

### One site, two address forms

`not run`. One setting `SiteUrl` serves `dataset` of the SharePoint actions. Their paths begin with `/` and the library
(`/Shared Documents/In/orders.csv`); a root folder setting ends without `/` and is joined as `@concat(parameters('RootFolder'), '/In/orders.csv')`.
`source`, `drive` and `file` of Excel Online are not built from these: copy them once from the designer's code view into settings.

## Sensitive values

`seen in an export`. Hides the values of this action in the run history. Set it on every action that takes or gives the value, also the ones
after it.

```json
{
  "Get_secret": {
    "type": "OpenApiConnection", "description": "added: key of the service", "runAfter": {},
    "inputs": {
      "host": { "connectionName": "dataverse", "operationId": "PerformUnboundAction", "apiId": "/providers/Microsoft.PowerApps/apis/shared_commondataserviceforapps" },
      "parameters": { "actionName": "RetrieveEnvironmentVariableSecretValue", "item/EnvironmentVariableName": "{{env:ApiKey}}" }
    },
    "runtimeConfiguration": { "secureData": { "properties": ["inputs", "outputs"] } }
  }
}
```

The value is `outputs('Get_secret')?['body/EnvironmentVariableSecretValue']`. Use it directly in the action that needs it, whose inputs are secured
too, not in a variable or Compose.

## Settings of an action

| Place | Setting | Meaning |
|---|---|---|
| `runtimeConfiguration` | `"paginationPolicy": { "minimumItemCount": 5000 }` | Paging of an action that lists |
| `runtimeConfiguration` | `"concurrency": { "repetitions": 1 }` / `{ "runs": 1 }` | Loop / trigger |
| `runtimeConfiguration` | `"secureData": { "properties": ["inputs", "outputs"] }` | Hidden in the run history |
| action | `"limit": { "timeout": "PT10M" }` | Longest time of a waiting action |
| `inputs` | `"retryPolicy": { "type": "none" }` | Repeats after 408, 429, 5xx |

An action that is not in this file: add it once in the designer, open its code view, and copy type, `operationId` and parameter names. Do not guess them.
