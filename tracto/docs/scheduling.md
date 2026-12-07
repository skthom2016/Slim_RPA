# Scheduled runs

Created: 2026-11-13 | Last updated: 2026-12-07

The Orchestrator starts a published script on a cron schedule, or once at a set date and time. A loop inside the Orchestrator (`internal/scheduler`) looks every 15 seconds for enabled schedules whose `nextRunAt` has passed and queues the script through the same code `POST /jobs` uses. The run is tagged `triggerType: Schedule`.

A queued run still needs a worker of the script's runtime to be running, and a desktop worker needs an unlocked, logged-in session. The scheduler only queues.

## API

```
POST   /admin/schedules
GET    /admin/schedules
PATCH  /admin/schedules/{scheduleId}
DELETE /admin/schedules/{scheduleId}
```

Create:

```json
{
  "cronExpression": "0 8 * * 1-5",
  "timeZone": "Asia/Kolkata",
  "artifactId": "email-batch-send",
  "version": "1.0.1",
  "params": { "sheetName": "Sheet1" },
  "overlapPolicy": "skip",
  "graceSeconds": 900,
  "enabled": true
}
```

| Field | Meaning |
|---|---|
| `cronExpression` | Five fields (minute hour day-of-month month day-of-week) or a descriptor such as `@hourly`. Read as wall-clock time in `timeZone`. There is no year field: `20 12 7 12 *` runs every 7 December. |
| `runOnceAt` | Instead of `cronExpression`, for a schedule that runs once: a date and time such as `2026-12-07T12:20`, read in `timeZone` (a space for the `T`, and `:00` seconds, are accepted). A time that has passed is refused. Give one of the two, not both. |
| `timeZone` | Required. An IANA name such as `Asia/Kolkata` or `UTC`. `Local` is refused, and so is a `CRON_TZ=` prefix inside the expression. |
| `artifactId`, `version` | The published script to run. Refused with `422` if it is not published. |
| `params` | Overrides for the script's params, as a run of `POST /jobs` takes them. |
| `overlapPolicy` | `skip` (default): a fire is skipped while the schedule's previous run is still active. `queue`: it is queued behind it. |
| `graceSeconds` | How late a fire may still run (default 900, between 60 and 86400). See "After downtime". |
| `enabled` | Default true. |

The reply, and each item of `GET`, also carries `runOnceAt` (null for a repeating schedule; `cronExpression` is then empty for a run-once one), `nextRunAt` (UTC), `nextRunLocal` (in the schedule's zone), `lastFireAt`, `lastRunId`, `lastStatus` (`Queued`, `Skipped`, `Failed` or `Disabled`) and `lastError`.

`PATCH` takes any of the fields above except `artifactId`. Enabling a schedule, or changing its expression, run-once time or time zone, works out the next fire from now, so a schedule that was off owes nothing for the time it was off. Sending `cronExpression` turns a run-once schedule into a repeating one, and sending `runOnceAt` does the reverse.

Run once:

```json
{ "runOnceAt": "2026-12-07T12:20", "timeZone": "Asia/Kolkata", "artifactId": "email-batch-send", "version": "1.0.1" }
```

## Rules

- **Each fire happens at most once.** `nextRunAt` is moved on with a compare-and-swap before anything is queued, so two ticks, or two Orchestrator processes on one database, cannot both fire it. The run carries `eventId` `<scheduleId>:<fire time>`.
- **Schedules due together run oldest first.**
- **A script that cannot be queued** (its version was deleted) is recorded in `lastStatus` and `lastError`, and the schedule moves on to its next fire.
- **A schedule that can never fire** (a stored expression or zone that does not parse) is disabled with the reason in `lastError`.
- **A run-once schedule switches itself off** when its time comes, whether the run was queued, skipped (too late, or the previous run still active) or failed to queue; `lastStatus` says which. To run it again, edit it with a new date and time and switch it on; switching it on with the old time is refused because that time has passed.

## After downtime

If the Orchestrator was down when fires were due, every missed fire of a schedule is collapsed into the most recent one. That one runs once if it is no later than `graceSeconds`; otherwise it is skipped and recorded. Missed fires are never replayed one by one.

Example: a schedule that fires every 15 minutes, with the system down from before 08:00 until 08:16. Only the 08:15 fire runs. Two different schedules due together, one at 08:00 and one at 08:15, are judged separately: each runs if inside its own grace window, the 08:00 one queued first.

Queued runs are taken by workers oldest first. Runs for different runtimes (desktop, browser) are taken by different workers and can overlap in time.

## Daylight saving

A cron time, and a run-once time, is wall-clock time in the schedule's zone.

- A time that does not exist (clocks go forward over it) fires once, moved later by the length of the gap: `30 2 * * *` in `America/New_York` fires at 03:30 on the day clocks go forward.
- A time that happens twice (clocks go back over it) fires once, the first time.

Windows has no time zone database of its own; the binary embeds one (`time/tzdata`).

## Not covered

- Event triggers (a run started by an incoming event) are a separate piece of work; they can use the same queueing code.
- Ramping up to a target concurrency, and per-schedule retry.

## Schedules page

The console has a **Schedules** page. A drop-down chooses what it lists:

- **Upcoming**: every schedule, with its cron expression or "Once" and its date and time, the one that fires soonest first and the latest at the bottom; a schedule that is switched off has no next fire and comes last. A badge shows QUEUED or RUNNING while the schedule's last run has not finished. Each row has Edit and Delete, and **New schedule** opens the same form. The form's **Runs** choice is either repeatedly (a cron expression) or once (a date and time).
- **Completed**: the runs a schedule started that have finished (succeeded, failed, cancelled, timed out), most recently finished first, with a limit field. A run whose schedule was deleted is still listed. A fire that was skipped is not a run; it shows as the schedule's last status in Upcoming.

API behind it: `GET /admin/schedules?view=upcoming`, `GET /admin/schedules/completed?limit=&offset=&scheduleId=`, and the existing `POST`, `PATCH` and `DELETE` on `/admin/schedules`.

On the **Artifacts** page, the **Run** dialog of a script with the trigger type **Scheduled** starts nothing: it opens New schedule with that script and version chosen.
