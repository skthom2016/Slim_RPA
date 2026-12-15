# Tracto Browser Runtime

Created: 2026-11-03 | Last updated: 2026-12-15

A worker that runs browser scripts with Playwright (Chromium). It registers with the
Orchestrator as `runtimeType=browser`, pulls one job at a time, drives a fresh, isolated
browser context for each run and reports the result.

Two projects:

| Project | Purpose |
|---|---|
| `src/TractoRuntime.Browser` | Library: actions, locators, contexts, dialogs, tabs, files, failure classification. |
| `src/TractoRuntime.Browser.Host` | Executable: Orchestrator client, worker loop, flat-script translation, run engine. |

## Start the worker

```powershell
cd tracto\browser-runtime\src\TractoRuntime.Browser.Host
dotnet run
```

On the first start the host downloads the Playwright-bundled Chromium (about 140 MB) into
`%LOCALAPPDATA%\ms-playwright`. Every machine therefore runs the same browser build.
To use an installed browser instead, set `BROWSER_CHANNEL=chrome` or `msedge`.

Settings come from environment variables, then `appsettings.json` (`Host` section), then defaults:

| Environment variable | Default | Meaning |
|---|---|---|
| `ORCHESTRATOR_URL` | `http://localhost:5080` | Orchestrator base URL |
| `WORKER_ID` | `browser-runtime-001` | Worker identity |
| `BROWSER_MODE` | `headed` | `headed` (visible window) or `headless` |
| `BROWSER_CHANNEL` | empty | empty = bundled Chromium; `chrome`, `msedge` = installed browser |
| `BROWSER_AUTO_INSTALL` | `true` | Install the bundled Chromium when missing |
| `BROWSER_VIEWPORT_WIDTH` / `_HEIGHT` | `1280` / `720` | Page size |
| `LOCATOR_WAIT_MS` | `15000` | How long a step waits for its target to appear |
| `BROWSER_ALLOW_CSS` | `true` | Allow `css` selectors in scripts |
| `PAUSE_AFTER_RUN_MS` | `2000` | Keep the window open after the last step (headed only). Host setting only — not a script field. |
| `BROWSER_PROFILE` | empty | Profile used when a script names none. Empty = a fresh browser every run. |
| `BROWSER_PROFILE_ROOT` | `%LOCALAPPDATA%\Tracto\browser-profiles` | Folder holding the named profiles |
| `BROWSER_FILE_ROOTS` | `%USERPROFILE%\Downloads` | Folders `download` may save into and `upload` may read from, separated by `;`. The first is where `download` saves when a step names no folder |
| `RUN_TIMEOUT_MS` | `600000` | Whole-run limit |
| `PULL_WAIT_MS` | `20000` | How long the Orchestrator may hold a request for work open until a job is queued, so a job starts within a moment. `0` asks every `POLL_INTERVAL_MS` instead |
| `TRACTO_SECRET_<NAME>` | – | Value for `${secret:NAME}` in a script |

The Orchestrator reads `targetRuntime` from each published script and routes the job to a
worker of that runtime, so desktop and browser workers can run on the same Orchestrator.

## Staying signed in between runs

By default every run gets a throwaway browser with nothing signed in, so a script that needs a
site has to sign in each time. A **profile** avoids that: a folder on the worker that keeps the
browser's cookies, exactly as a normal browser remembers a login.

Sign in once:

```powershell
cd tracto\browser-runtime\src\TractoRuntime.Browser.Host
dotnet run -- --login client-demo https://outlook.office.com
```

A browser opens. Sign in to whatever the scripts need, then close the window. Then name that
profile on a browser segment:

```json
{ "name": "Read mail", "runtime": "browser", "profile": "client-demo", "steps": [ ... ] }
```

That segment starts already signed in, so the script needs no sign-in steps and holds no
password. A flat browser script takes the same `profile` field at the top level.

Worth knowing:

- **One run at a time per profile.** The browser locks the folder while it is open, so a second
  run naming the same profile fails with a clear message until the first finishes. Close the
  sign-in window before running scripts.
- **Sign-ins still expire.** Microsoft and other sites end a session or ask for MFA after a
  while. When that happens the script lands on a login page and fails; run `--login` again.
- **Treat the folder as a credential.** Anyone who can read it, or sign in as the Windows
  account the worker runs as, can act as whoever is signed in. `BROWSER_PROFILE_ROOT` defaults
  to a per-user folder; keep it that way.
- **Your own Chrome cannot be used.** Since Chrome 136, Chrome ignores the debugging port on
  its normal profile, so automation cannot drive the browser you use day to day. A profile is a
  separate browser folder owned by the worker.

## Script format

The same flat format as desktop scripts: `id`, `name`, `version`, `targetRuntime: "browser"`,
`steps[]` with `stepNumber`, `action`, optional `description` and string-only `parameters`.
Steps run in order; the first failure stops the run. `${name}` expands variables; a step with
`storeAs` exposes its outputs as `${name.key}`; `${now.iso}`, `${now.local}`, `${now.date}`,
`${now.time}`, `${now.stamp}` are built in; `${secret:NAME}` is read from the worker's environment and never logged.

### Target element

Every element action takes one of these parameters (tried in this order):

| Parameter | Matches |
|---|---|
| `role` (+ `name`) | ARIA role and accessible name, e.g. `role: button`, `name: Login` |
| `label` | Form label text |
| `placeholder` | Input placeholder |
| `testId` | `data-testid` attribute |
| `text` | Exact visible text |
| `css` | CSS selector (Playwright syntax; `>> nth=0` picks one of several matches) |
| `xpath` | XPath |

A selector that matches more than one element fails with `TARGET_AMBIGUOUS`; the runtime
never silently takes the first. Narrow it (`nth=0`, a parent, role + name).

### Actions

| Action (short name) | Parameters | Notes |
|---|---|---|
| `navigate` | `url`, optional target | Waits for DOM ready; with a target also waits for it |
| `fill` | target, `value` | Sets a field's value (clears first) |
| `type` | target, `value` | Types key by key; for autocomplete fields |
| `press` | `key`, optional target | `Enter`, `Tab`, `Control+a`; with a target the element is focused first |
| `click`, `dblclick`, `hover`, `scroll` | target | |
| `check`, `uncheck` | target | Checkbox / radio |
| `select` | target, `value` | Option value of a `<select>` |
| `wait` | target, `timeoutMs` | Until visible |
| `find` | target | Fails unless exactly one match |
| `getText`, `getValue` | target, `storeAs` | Output `${x.value}` |
| `getAttr` | target, `attribute`, `storeAs` | Output `${x.value}` |
| `assert` | `kind`, `expected`, target | `visible`, `enabled`, `checked`, `urlEquals`, `textEquals` |
| `download` | optional target, `folder`, `storeAs` | Clicks the target and saves the file the site sends; without a target waits for a download already started. The saved name gets the local date and time (`report_2026-11-27_14-14-21.csv`) unless `stampName` is `false`. Output `${x.path}`, `${x.fileName}`, `${x.size}`. Only inside `BROWSER_FILE_ROOTS` |
| `upload` | target, `path` | Puts the file into a file field (or the button that opens the file picker). Only from inside `BROWSER_FILE_ROOTS` |
| `exists` | target, `waitMs`, `storeAs` | Whether the element is there; waits up to `waitMs` (0 to 300000) and never fails. Output `${x.found}` (`true`/`false`), `${x.count}` |
| `if`, `elseif`, `else`, `endif` | `left`, `op`, `right` | Block markers, as in desktop and terminal segments; see `docs/action-catalog.md` |
| `delay` | `ms` | Fixed pause |
| `http.get`, `http.post` | `url`, `body`, `contentType`, `timeoutMs`, `storeAs` | Calls an API (sheet-service, a Go service) without a page. Values put into a JSON body are escaped. Outputs `${x.statusCode}`, `${x.body}`, and the reply's top-level fields (`${x.done}`). A reply that is not 2xx fails the step. See `docs/action-catalog.md` |

Full runtime names (`browser.page.navigate`, `browser.element.click`, …) are accepted too.
Every step accepts `timeoutMs`.

## Recording a script in the Designer

In the Designer choose **Engine: Browser**, pick the browser (bundled Chromium by default), set
the start URL and press **Start**. The Designer opens a fresh browser with its own throwaway
profile and records what you do: field entries, clicks, checkboxes, selects and Enter/Tab/Escape.
Elements are recorded by role and name, label, placeholder, test id, text or CSS, in that order of
preference, and password fields are written as `${secret:NAME}` references, never as text.
**Stop**, then **Generate Draft** produces a flat browser script that the host runs as is.
Untick **Launch** to attach to a browser you started yourself with `--remote-debugging-port`.

If the launched browser reports "Sandbox cannot access executable", endpoint protection is
blocking Chromium's sandbox helper; allow it rather than turning the sandbox off.

## Samples

`samples/` holds scripts verified against the runtime and `run-sample.ps1`, which publishes a
script and submits one job:

```powershell
cd tracto\browser-runtime\samples
.\run-sample.ps1 -File bing-search_1.0.0.json
$env:TRACTO_SECRET_DEMO_PASSWORD = 'SuperSecretPassword!'   # set where the worker runs
.\run-sample.ps1 -File login-demo_1.0.0.json
```

Observed while verifying:

- Google answers automated Chromium with a reCAPTCHA page (`/sorry/`). The runtime does not
  bypass CAPTCHAs, so Google cannot be scripted this way; Bing works.
- Pressing `Enter` immediately after `fill` on Bing's search box is swallowed while the page is
  still attaching its handlers. A `delay` of 500 ms before `press` fixes it.
- When a step fails the host logs the page URL and title and saves a screenshot under
  `bin/Debug/net10.0/evidence/<runId>-<stepId>.png`.

## Tests

```powershell
cd tracto\browser-runtime
dotnet test
```
