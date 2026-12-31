# What the browser runtime cannot do

Created: 2026-11-06 | Last updated: 2026-12-31

Tell the developer plainly when one of these blocks the request. Do not invent an action.

## Branches and loops, but no retry

Steps run in order and the first failure stops the run, except inside a loop with `onError`
`continue`. Branches: `if` / `elseif` / `else` / `endif` and a segment's `when`. Loops: `while` ...
`endwhile` and the script's `loops` (inline flow). There is no retry.

- **To do something for each row of a sheet:** a step loop in the browser segment that asks
  sheet-service `/row/next` for one row per pass (inline flow; `templates/inline-step-loop-sheet.json`), or, when
  each row must be its own run, a child script for one item started by a main job's sheet-service
  batch (main-child). Writing the steps out N times is
  right only for a fixed, known N: a copy with no value still runs, with `${...}` left in the step
  as text. See `loops-and-conditions.md`.
- **To read many matches on one page:** use `getTexts`, which reads them all in one go and hands
  the joined text on.
- **To choose between two paths in one script (inline flow):** `exists` or an earlier value, then
  `if` / `elseif` / `else` / `endif`; a `when` for a whole segment; a rule too hard for `if` is
  asked of a Go API with `http.post`. See `loops-and-conditions.md`,
  "Inline flow".
- **To have Go pick which child runs (main-child architecture):** the main job passes the values to
  a Go API, which checks the condition and queues the appropriate child. That branch API is not
  built yet: say so and create it first. See `loops-and-conditions.md`.

## No clock inside a script

A script has no timer and cannot repeat itself. To run at a time or on a repeating pattern, an
Orchestrator schedule (`POST /admin/schedules`) starts the published script on a cron pattern in
a named time zone. Starting a run from an event is not built. See `scheduling.md`.

## Only flat text comes back

A read publishes a single `value`. A table cannot be read into rows and columns; `getTexts`
joins the matches into one string with a separator, and anything beyond that has to be split by
whatever consumes it. There is no JSON path, no regular expression and no arithmetic in a browser
segment; a terminal segment works such values out (`../tracto-terminal-rpa/references/recipes.md`).

## No empty value in a field

`fill`, `type` and `select` refuse an empty value and the run ends. Guard a value that may be empty
with `if` … `notEmpty` (`actions.md`).

## No request headers

`http.get` and `http.post` send no headers of their own, so an API that needs an `Authorization` or
API-key header cannot be called with them (the `tracto-solution-design` skill).

## No CAPTCHA, and no bypassing one

Google answers automated Chromium with a CAPTCHA page (`/sorry/`). The runtime does not solve
or bypass CAPTCHAs and never will. Bing works for a search. If a site puts a CAPTCHA in the
path, that path cannot be automated.

## Your own Chrome cannot be driven

Since Chrome 136, Chrome ignores the debugging port on its normal profile, so the browser you
use day to day is off limits. A Tracto profile is always a separate browser folder owned by the
worker. This is a deliberate protection in Chrome, not a gap to work around.

## One run at a time per profile

A browser locks its profile folder while open. A second run naming the same profile fails until
the first finishes. Segments that each need the same signed-in account therefore queue behind
one another; segments needing no sign-in can run in parallel.

## Sign-ins expire and cannot be renewed by a script

A profile keeps cookies, not credentials. When the site ends the session or asks for MFA, the
run lands on a login page and fails. Someone has to run `--login` again. Plan for it on any
schedule that runs unattended for long (see `scheduling.md`).

## Files only inside the worker's file roots

`download` saves and `upload` reads only inside the folders set in `BROWSER_FILE_ROOTS` on the
worker (default: the Downloads folder of the user running it). A path outside them fails the
step. To use another folder, add it to that setting on the worker and restart it.

## No reading a page's structure

There is no action that returns the DOM, a list of elements or a page's HTML. You cannot
discover a selector from inside a script; you have to know it when you write the script. Use the
Designer's recorder, or look at the page yourself.

## CSS may be switched off

The host has an `AllowCss` policy. Where it is off, a `css` or `xpath` selector is rejected at
validation and only the semantic ones work. Prefer `role`, `label` and `placeholder` so a script
survives that setting.

## A stale selector fails late

Nothing checks a selector until the step runs. A page redesign turns every affected step into a
`TARGET_NOT_FOUND` at run time. Favour `role` and `label`, which survive a redesign far better
than a generated CSS id.
