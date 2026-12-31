# V to Power Platform: skill tests

Created: 2027-01-01 | Last updated: 2027-01-01

Each bot was converted by a fresh session that had only the skill and the V document (for the two samples also
made-up sample files). The sessions built and checked files. **No solution of these tests was pushed, imported or run.**

| Bot | Component chosen | Check | Not built |
|---|---|---|---|
| ExpenseApproval (sample) | One cloud flow | 0 errors, 0 warnings, 48 steps built | None |
| EmployeeOnboarding (sample) | One desktop flow, 9 elements written by hand | 0 errors, 1 warning, 37 steps built | 1 step, left out by an agreed change |
| Log cleanup (made up) | Scheduled cloud flow and unattended desktop flow | 0 errors, 0 warnings, 19 steps | None |
| Stock entry, Windows program (made up) | One desktop flow | 0 errors, 0 warnings, 16 steps | None |
| Rate import, HTTP and list (made up) | One cloud flow | 0 errors, 0 warnings, 14 steps | None |
| Leave approval (made up) | One cloud flow with approval | 0 errors, 0 warnings, 18 steps | A proposed change, as intended |
| Ticket queue (made up) | One cloud flow with a work queue | 0 errors, 0 warnings, 22 steps | None; Dataverse parameters from memory |
| Legacy screen, image recognition (made up) | Scheduled cloud flow and desktop flow | 0 errors, 1 warning, 4 steps | 14 steps: barcode, pictures and what depends on them |
| Invoice sorting with a blocking question (made up) | None, plan only | Not run | Everything, as intended |

The results of the two samples as they were before the skill was corrected are in
`expense-approval/skill-test/` and `employee-onboarding/skill-test/`.

## Made-up bots against the expected design

| Bot | Result |
|---|---|
| Log cleanup | As expected. The time zone came from the given answer, the machine clock is named in the report |
| Stock entry | As expected, except that the CSV is read and written as UTF-8 instead of windows-1252 (reported) |
| Rate import | As expected |
| Leave approval | As expected, except that a column was added to the workbook without asking |
| Ticket queue | As expected |
| Legacy screen | Differs: independent steps behind the missing ones were not built, and the barcode step is listed as waiting instead of needs redesign |
| Invoice sorting | As expected |

## Skill changes from the tests

- Test mail setting is required; empty ends the run before anything is read.
- Only a 404 counts as "file not there"; handled failures are kept out of the error report.
- Secrets and connections with a recommended way are built and listed as to be confirmed.
- Independent steps are built when another step cannot be; steps that wait for an answer are counted apart
  (`--waiting`).
- A change to a file of the user is asked about first.
- Patterns for waiting days for approval, an unknown licence, work queues, time zones and schedules.
- The password scan no longer reports a form body built with functions.

The corrected skill was not run again on these bots.

## Installed plugin

| Check | Result |
|---|---|
| `claude plugin validate --strict`, marketplace and plugin | Passed |
| Install into an empty configuration | Passed; `rpa-v-core` comes with it, the NeeliRPA exporter is not needed |
| "Build this V document in Power Automate", "Migrate ... to Power Automate Desktop", "Convert this bot to Power Platform" | The Power Platform skill starts |
| "Make a NeeliRPA script from this V document" | The NeeliRPA skill starts |
| "Convert this V document" | Asks which platform |
| "Make a Power Automate flow that mails me every Monday", "What does ... do?" | No export skill starts |

The wording requests ran with only reading allowed, so they show which skill starts, not a build.
