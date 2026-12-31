# Segments, loops and child jobs

Created: 2026-12-31 | Last updated: 2026-12-31

How each construct is written is in the `tracto-desktop-rpa` skill (`references/loops-and-conditions.md`) and the
matching files of the browser and terminal skills. This file says which one to take for a V document. The
`tracto-solution-design` skill covers services and questions to the developer. Status is as in
[document.md](document.md).

## 1. Give every V step a runtime

| V step | Runtime |
|---|---|
| Actions of `web`, `ui` with a target in a web application | browser |
| Actions of `app`, `ui`, `sap`, `image`, `ocr` on a Windows program | desktop |
| Files, folders, programs, calculations, text work | terminal |
| `excel`, `http`, `email`, `queue` | `http.post` or `shell.run`, in whichever segment needs the result |

`shell.run` runs only in a terminal segment. A desktop or browser segment that needs a command (a log line,
`throw`, ending a program, a queue claim) is split there, and a loop around it becomes a segment loop.

## 2. Cut into segments

- A new segment starts where the runtime has to change. `http.get` and `http.post` run in all three, so a call
  alone never needs a new segment.
- Only `storeAs` outputs cross, forward, as `${param.<name>.<field>}`. A browser page does not cross: a segment
  opens what it needs. A desktop window stays open, but the next desktop segment waits for it and addresses it
  again. Do not rely on the clipboard. Never make a secret an output.
- Each browser segment starts a browser of its own; keep the steps on one page session in one segment. A
  sign-in that must last is a `profile`.

## 3. Choose the loop

| The bot | Take | Status |
|---|---|---|
| No loop | Straight segments | not run |
| One loop, one item needs one runtime | **Step loop**: `while` ... `endwhile` in that segment | verified |
| One item needs several runtimes | **Segment loop**: `loops` over those segments | verified |
| Items with sub-items | Segment loop for the items, step loop for the sub-items. A step loop stays in one runtime; loops do not overlap or nest otherwise | not run |
| Each item has to be its own run (own retry, own line), or Go picks which script runs | **Main job and child jobs** | not run |

Default: one script that decides and repeats itself. Take child jobs when the developer asks, or when V needs a
run per item (a queue with retries per item, items that must be retried alone); say which was chosen and why.
A main job never waits for a child; only a Go service does.

An entry of `loops` has `name`, `from`, `to` (segment names) and `breakWhen`; `checkAfter`, `finallyFrom`,
`onError`, `item`, `maxIterations` and `timeoutMinutes` are optional (`tracto-desktop-rpa`,
`references/loops-and-conditions.md`, "Segment loop").

Cost: a segment loop takes about a second or more per segment and pass, and a browser segment opens its
browser again each pass. A step loop keeps it open.

## 4. How a pass gets its item

| Source of items | Way | Status |
|---|---|---|
| Sheet rows, and finished items are marked in a status column (one exists, or the developer allows adding it) | sheet-service `/row/reset`, then `/row/next` per pass; `break` on `${next.done}` `equals` `true`; write back with `/update` | not run |
| Sheet rows, no status column | Before the loop, a command reads the last row. Per pass `row` = `${loop.index}` + first data row - 1 (`${param.loop.index}` in a segment loop); leave when `${row.value}` `gt` the last row; read cells with `/cell`. A blank row inside the data is an item like any other: add a check if V skips blank rows | verified |
| Files of a folder | A command before the loop counts them, a command per pass gives the one with index `${loop.index}`, sorted the same way every time. When the loop moves or deletes files, list the names once into a file and read from that | not run |
| Queue, mailbox, API list | A call that hands out one item and says when none is left, else see the `tracto-solution-design` skill | not run |
| A list typed into the script | One `params` text, split by a command per pass | not run |

In a segment loop without a status column, the first segment of the loop stores a word on every path: none left
(`breakWhen` reads it), skip (finished before, or a row V skips) or handle. The other segments of the loop have a
`when` for handle. The steps are in the `tracto-terminal-rpa` skill, `references/loops-and-conditions.md`,
"A sheet without a status column".

The row number needs `shell.run`, so a step loop of this kind is in a terminal segment; in a browser or desktop segment use
`/row/next` or a segment loop. The full recipe is in the `tracto-terminal-rpa` skill, `references/loops-and-conditions.md`,
"A sheet without a status column".

The command for a row number:

```json
{ "action": "shell.run", "description": "Work out the next row number", "parameters": { "shell": "cmd", "command": "set /a ${loop.index}+1", "storeAs": "row" } }
```

## 5. Errors and reruns

| V | Script | Status |
|---|---|---|
| The first error ends the run | Loop `onError` `stop` | verified |
| A failed item is marked and the next one runs (`try` inside the loop, `continueOnError`, a queue) | `onError` `continue` with `finally` (step loop) or `finallyFrom` (segment loop) marking the item | not run |

- Keep the source's order of irreversible actions (mail, submit, write). Where a later step can fail after one,
  report that a rerun repeats it.
- Keep the source's mark of a finished item (status cell, report row, folder, moved file) and test it the way the
  source does. Where a segment loop makes the mark before the work is done, a failure hides the item from the
  next run: report it.
- A segment loop needs `breakWhen` on a value set in every pass, also when there is no item.

## 6. Limits to check against `run.volume`

| Limit | Value |
|---|---|
| Terminal run | Stopped after one hour by default |
| PowerShell step | About 0.6 to 0.9 s to start. `cmd` `echo` and `set /a` take milliseconds |
| Command length | Keep it under about 11,000 characters after filling in; a command fetches sheet rows itself |
| Output of a step | 100,000 characters per stream; the rest is cut. Fail when a list kept for later passes gets near it |
| Run log of a step loop | The first 20 passes and every failed pass step by step, later passes one line each. Write a log file when the log matters |
| `while`, `loops` | `maxIterations` above the largest expected count; reaching it fails the run. Without `run.volume`: `100000` for a loop over items that ends by `break` or `breakWhen`; a check loop takes timeout / pause, a retry its `count` |

## 7. More than one script

Write a second script only for: a child job, the work after a `manual` step, a part started by another trigger,
or a flow that another bot also uses as a job of its own.
