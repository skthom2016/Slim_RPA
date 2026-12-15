# Loop restart and when

Created: 2026-12-15 | Last updated: 2026-12-15

A terminal-only segment loop for two checks: an Orchestrator restart in the middle of a loop, and
a segment with a `when` inside a loop. No sheet, group or login is needed.

| File | What it is |
|---|---|
| `loop-restart-when_1.0.0.json` | Five terminal segments and one segment loop |
| `out\log.txt` | One line per piece of work, with the time (not kept in git) |

## The segments

| # | Segment | In the loop |
|---|---|---|
| 1 | Start the log | runs once |
| 2 | Count the pass: `next` is `true` after `passes` (5) passes; `kind` is `odd` or `even` | from, checkAfter |
| 3 | Slow work: waits 8 seconds, then logs the pass | yes |
| 4 | Even passes only: `when` `${param.kind.value}` equals `even` | to |
| 5 | Close the log | runs once |

Passes 1 to 5 log `work`; passes 2 and 4 also log `even`. In passes 1, 3 and 5 segment 4 is
`SKIPPED`, and because it is the loop's last segment the next pass starts. Pass 6 finds `next`
`true` and the loop ends.

## The restart check

1. Start the run, and stop the Orchestrator while pass 2's "Slow work" is running.
2. Leave it stopped until the worker logs `Result for run ... not delivered`.
3. Start the Orchestrator again.

Expected: the worker delivers the result as soon as the Orchestrator answers, the loop carries on
from pass 2, and `out\log.txt` has `pass 2 work` **once**. The run ends `SUCCEEDED` with 6 passes.
