# Role flow: manager or developer onboarding

Created: 2026-12-14 | Last updated: 2026-12-14

One script reads a person's role from Excel and takes a different path for each role. The Orchestrator decides which segments run: each role-specific segment has a `when`, and a segment whose `when` does not hold is shown as `SKIPPED`.

| File | What it is |
|---|---|
| `joiner.xlsx` | The input, sheet `Joiner`, row 2: `Name`, `Email`, `Role`, `Status`. Change `Role` between runs. The run writes `Status`. |
| `role-flow_1.0.0.json` | The flow (five segments, below). |
| `out/` | Created by a manager run: one folder per person with three files. Not kept in git. |

## The segments

| # | Runtime | Runs when | What it does |
|---|---|---|---|
| 1 | desktop | always | Reads `Name`, `Email` and `Role` from row 2 through sheet-service `/cell` (`required`, so an empty cell stops the run). Stores `name`, `email`, `role`. |
| 2 | terminal | `Role` is `Manager` | Creates `out\<name>\` with `approvals.txt`, `team-list.txt` and `welcome-pack.txt`, then checks all three are there. |
| 3 | browser | `Role` is `Manager` | Sends the manager email in Outlook to the `Email` of the row. The Outlook steps are written in this segment, copied from `demo/batchemail/email-child-send-one`; no child job is called. |
| 4 | browser | `Role` is `Developer` | Sends the developer email. No files are created for this role. |
| 5 | desktop | always | Writes `Status` with an `if` / `else` block: `Done: manager flow ...`, `Done: developer flow ...`, or `No flow for role <role> ...`. |

The role is compared without case (`ignoreCase`), so `manager` works too.

## Before a run

1. Orchestrator (5080) and sheet-service (5090) running.
2. Desktop, terminal and browser workers running. The browser worker uses the signed-in profile `default`; sign Outlook into it once with `dotnet run -- --login default https://outlook.cloud.microsoft/mail/` in `browser-runtime/src/TractoRuntime.Browser.Host`.
3. `params.sheetPath` points at this folder's `joiner.xlsx`; change it if the repository is elsewhere. Keep the file closed in Excel while the flow runs, because the last segment writes to it.
4. Put a test address in `Email`: each manager or developer run sends one email to it.
5. Publish `role-flow_1.0.0.json`.

## Checking a run

| Role | Segments | Files | Email | `Status` |
|---|---|---|---|---|
| Manager | 1, 2, 3, 5 ran; 4 `SKIPPED` | `out\asha-kumar\` with three files | manager email | `Done: manager flow (files and email) <time>` |
| Developer | 1, 4, 5 ran; 2, 3 `SKIPPED` | none | developer email | `Done: developer flow (email only) <time>` |
| Anything else | 1, 5 ran; 2, 3, 4 `SKIPPED` | none | none | `No flow for role <role> <time>` |

The run view in the Orchestrator UI (Logs tab, open the run) lists the segments with their states; the timeline has a `SEGMENT_SKIPPED` entry for each skipped segment, with the values compared.

**Verified** on 2026-12-14 with all three roles: each run `SUCCEEDED` with the segment states, files, emails and `Status` in the table.
