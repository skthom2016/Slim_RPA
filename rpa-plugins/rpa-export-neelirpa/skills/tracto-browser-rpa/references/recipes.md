# Browser recipes

Created: 2026-11-06 | Last updated: 2026-12-31

Worked patterns. Each says whether it has been run on a live worker (**verified**) or only
checked against the runtime code (**not verified**).

Every parameter value is a string. Every step may add `timeoutMs`; only the readers,
`download` and `upload` accept a useful `storeAs`.

---

## Choosing the action

| The page asks you to... | Action | Mandatory beyond the element |
|---|---|---|
| Go somewhere | `navigate` | `url` (absolute) |
| Put a value in a field | `fill` | `value` |
| Type so the page reacts as you go | `type` | `value` |
| Press a key | `press` | `key` |
| Press a button or link | `click` | — |
| Open a menu, reveal something | `hover` | — |
| Tick or untick | `check` / `uncheck` | — |
| Pick from a `<select>` | `select` | `value` (the option value) |
| Wait for something to appear | `wait` | — |
| Prove exactly one thing matches | `find` | — |
| Read text / a field value / an attribute | `getText` / `getValue` / `getAttr` | `attribute` for `getAttr` |
| Read every match at once | `getTexts` | — |
| Check the page is right | `assert` | `kind`, plus `expected` for `urlEquals` and `textEquals` |
| Wait for something to change | `wait`, or a check loop with `exists` (`loops-and-conditions.md`, "Waiting: check, never sleep") | — |
| Pause between checks inside a loop | `delay` | `ms` |
| Save a file the page offers | `download` | — (optional `folder`) |
| Put a file into an upload field | `upload` | `path` (full path) |

The element itself is mandatory for every action in that table except `navigate`, `press`,
`delay`, and `assert kind=urlEquals`. `download` accepts no element but should always get one
(recipe 12).

---

## 1. Search a public page and read a result (**verified**)

Ran to `SUCCEEDED` on a live browser worker; the heading reached a later desktop segment.

```json
{ "stepNumber": 1, "action": "navigate", "description": "Open Bing",
  "parameters": { "url": "https://www.bing.com/" } },
{ "stepNumber": 2, "action": "fill", "description": "Type the search (fill waits for the box)",
  "parameters": { "placeholder": "Search the web", "value": "${param.query}" } },
{ "stepNumber": 3, "action": "while", "description": "Press Enter until results show (Bing swallows an Enter sent too early)",
  "parameters": { "maxIterations": "5", "onError": "stop" } },
{ "stepNumber": 4, "action": "press", "description": "Search",
  "parameters": { "placeholder": "Search the web", "key": "Enter" } },
{ "stepNumber": 5, "action": "exists", "description": "Did the results come?",
  "parameters": { "css": "#b_results .b_algo h2 >> nth=0", "waitMs": "4000", "storeAs": "results" } },
{ "stepNumber": 6, "action": "break", "description": "They did",
  "parameters": { "left": "${results.found}", "op": "equals", "right": "true" } },
{ "stepNumber": 7, "action": "endwhile", "description": "End of the loop" },
{ "stepNumber": 8, "action": "getText", "description": "Read the first heading",
  "parameters": { "css": "#b_results .b_algo h2 >> nth=0", "storeAs": "headline" } }
```

Pressing Enter straight after `fill` is swallowed while Bing is still attaching its handlers
(observed). The loop does not guess how long that takes: it presses Enter, checks for results
for up to 4 s, and presses again only when none came. A fast page needs one pass; a page that
never answers fails the run with `LOOP_LIMIT` after 5. **Verified** with an 800 ms `delay` before
a single Enter; the loop form is not yet run.

Template: `templates/search-and-read.json`.

---

## 2. Reach a site you are already signed in to (**verified**)

A person signs the profile in once, by hand:

```powershell
cd <NeeliRPA folder>\tracto\browser-runtime\src\TractoRuntime.Browser.Host
dotnet run -- --login default https://outlook.office.com
```

Then the segment names it. No password anywhere in the script:

```json
{ "name": "Read the mail", "runtime": "browser", "profile": "default", "steps": [
  { "stepNumber": 1, "action": "navigate", "description": "Open the mailbox",
    "parameters": { "url": "https://outlook.office.com/mail/" } },
  { "stepNumber": 2, "action": "wait", "description": "Wait for the message list",
    "parameters": { "css": "[aria-label='Message list']", "timeoutMs": "60000" } }
] }
```

**Verified:** a profile signed in to Outlook by hand was still signed in on a later run, and the
mailbox opened without a login page (with a fixed wait; the `wait` on the message list is not yet
run, so check the selector on the client's mailbox).

Close the sign-in window before running anything: the folder is locked while a browser has it
open, and a run naming the same profile fails until it is free.

Template: `templates/signed-in-profile.json`.

---

## 3. Sign in where the site keeps no cookie (**not verified**)

Only for sites that present a login form every visit. Read `credentials.md` first.

```json
{ "stepNumber": 2, "action": "wait", "description": "Wait for the form",
  "parameters": { "label": "Username", "timeoutMs": "20000" } },
{ "stepNumber": 3, "action": "fill", "description": "Type the username",
  "parameters": { "label": "Username", "value": "${param.username}" } },
{ "stepNumber": 4, "action": "fill", "description": "Type the password",
  "parameters": { "label": "Password", "value": "${secret:PORTAL_PASSWORD}" } },
{ "stepNumber": 5, "action": "click", "description": "Sign in",
  "parameters": { "role": "button", "name": "Sign in" } },
{ "stepNumber": 6, "action": "wait", "description": "Wait for the dashboard",
  "parameters": { "text": "Balance", "timeoutMs": "30000" } }
```

Set `TRACTO_SECRET_PORTAL_PASSWORD` on the machine running the browser worker and restart it.
A missing secret stops the script before a browser opens, naming the variable to define.

Template: `templates/login-with-secret.json`.

---

## 4. A field that only reacts to real typing (**verified**)

A recipient box, a search-as-you-type list, any autocomplete. `fill` sets the value in one go
and often leaves the suggestion list closed, so the next step finds nothing.

```json
{ "stepNumber": 5, "action": "click", "description": "Put the caret in the To field",
  "parameters": { "css": "[aria-label='To']" } },
{ "stepNumber": 6, "action": "type", "description": "Type the recipient",
  "parameters": { "css": "[aria-label='To']", "value": "${param.recipient}" } },
{ "stepNumber": 7, "action": "wait", "description": "Wait for the suggestion list",
  "parameters": { "css": "[role='listbox'] [role='option'] >> nth=0", "timeoutMs": "15000" } },
{ "stepNumber": 8, "action": "press", "description": "Accept the recipient",
  "parameters": { "css": "[aria-label='To']", "key": "Enter" } }
```

**Verified** against Outlook, with a 3.5 s `delay` at step 7: these four steps ran green where a
single `fill` had produced no suggestion list at all. The `wait` on the suggestion list replaces
that delay and is not yet run; check the selector on the client's Outlook.

---

## 5. Fill an ordinary form (**not verified**)

```json
{ "stepNumber": 2, "action": "fill", "description": "Full name",
  "parameters": { "label": "Full name", "value": "${param.name}" } },
{ "stepNumber": 3, "action": "select", "description": "Country",
  "parameters": { "label": "Country", "value": "IN" } },
{ "stepNumber": 4, "action": "check", "description": "Accept the terms",
  "parameters": { "role": "checkbox", "name": "I accept the terms" } },
{ "stepNumber": 5, "action": "click", "description": "Submit",
  "parameters": { "role": "button", "name": "Submit" } }
```

`select` takes the option's **value attribute**, not the text you see. If the markup is
`<option value="IN">India</option>`, write `IN`.

---

## 6. Read a whole list in one step (**verified**)

`getTexts` is the one action where a target matching many elements is the point.

```json
{ "stepNumber": 7, "action": "getTexts", "description": "Read the first five headings",
  "parameters": { "css": "#b_results .b_algo h2", "limit": "5", "separator": " | ",
                  "storeAs": "headings" } }
```

`limit` caps how many (`"0"` means all), `separator` joins them (a newline by default).

It publishes **two** fields: `${headings.value}`, the joined text, and `${headings.count}`, how
many it read. **Verified:** this step read five Bing headings and published a `count` of `5`.

There is no way to get them back as a list; whatever consumes it has to split on the separator.

---

## 7. Check the page is what you think (**not verified**)

```json
{ "stepNumber": 9, "action": "assert", "description": "We landed on the inbox",
  "parameters": { "kind": "urlEquals", "expected": "https://outlook.office.com/mail/" } },
{ "stepNumber": 10, "action": "assert", "description": "The Send button is usable",
  "parameters": { "kind": "enabled", "role": "button", "name": "Send" } }
```

`urlEquals` is the only kind that needs no element. `urlEquals` and `textEquals` need
`expected`; `visible`, `enabled` and `checked` do not. All comparisons are exact.

A failing assert fails the run, which is the point: use one before anything irreversible.

---

## 8. Hand a value to a desktop segment (**verified**)

The browser reads, the desktop writes. The only thing that crosses is a `storeAs` output.

```json
{ "name": "Search", "runtime": "browser", "steps": [
  { "stepNumber": 3, "action": "getText", "description": "Read the first heading",
    "parameters": { "css": "#b_results .b_algo h2 >> nth=0", "storeAs": "topResult" } }
] },
{ "name": "Write it down", "runtime": "desktop", "steps": [
  { "stepNumber": 3, "action": "notepad.type", "description": "Type what was found",
    "parameters": { "text": "Top result: ${param.topResult.value}",
                    "windowTitle": "Untitled - Notepad" } }
] }
```

`topResult` was published in an earlier segment, so it carries `param.`. Inside its own segment
it would be `${topResult.value}`.

**Verified:** a Bing heading reached Notepad this way and was saved to disk.

Template: `templates/browser-then-desktop.json`. Write the desktop steps with the
`tracto-desktop-rpa` skill.

---

## 9. Name an element that has no good name (**verified**)

Many apps generate ids per session, so the id itself is useless but its ending is stable.

```json
{ "parameters": { "css": "input[id$='_SUBJECT']" } }
```

**Verified** against Outlook, whose subject box is `MSG_66b5df4d3f8_SUBJECT`: the middle changes
every time the window opens, the `_SUBJECT` ending does not.

Order of preference, best first: `role` + `name`, `label`, `placeholder`, `testId`, `text`, then
`css`. A `css` that leans on layout (`div > div:nth-of-type(1)`) breaks on the next redesign.

---

## 10. When a step says the element was not found (**verified**)

Almost always one of three things.

1. **You named part of a value.** Matching is whole-value. `name: "New"` does not match a button
   named `New mail`. Write the whole accessible name.
2. **You used `name` without `role`.** On its own it is rejected; it describes a role.
3. **The page had not finished.** `navigate` waits for DOM ready, not for the app to render. Put
   a `wait` on the element you need, not a guess at a `delay`.

**Verified** on Outlook: `role: button, name: "New"` once matched three elements (`New`,
`Newsletters`, `Expand to see more New options`) and failed as ambiguous. The whole name fixed it.

When a step does fail, the host logs the page URL and title and saves a screenshot under
`bin/Debug/net10.0/evidence/<runId>-<stepId>.png`. Look at the screenshot first.

---

## 11. Repeating something

For each row of a sheet, use a step loop in the browser segment (**verified**,
`templates/inline-step-loop-sheet.json`): sign in once, then

```
while  maxIterations 1000
  http.post  sheet-service /row/next            storeAs next
  break      ${next.done} equals true
  ...search ${next.Id}, getText the results...
  http.post  sheet-service /update  row ${next.row}: values, Status Done
finally
  if ${loop.failed} equals true → /update Status Failed, Message ${loop.error}
endwhile
```

Call `/row/reset` once before the `while`. A sheet without a status column:
`loops-and-conditions.md`, "A sheet without a status column". A value from a sheet that may be
empty needs `if` … `notEmpty` around its `fill` or `select` (`actions.md`). Full rules: `loops-and-conditions.md`, "Step loop". When each
row must be its own run, use the main-child batch instead (same file).

To read many matches on one page, use `getTexts` and let whatever consumes the result split it.
To walk the rows of a table one by one, a step loop can name the row by its pass number
(`css: "table tbody tr:nth-child(${loop.index}) td:nth-child(2)"`) and `break` when an `exists`
on that row finds nothing. **Not run**; check the selector on the real page first.

---

## 12. Download a file from a page (**verified**)

The `download` step is the click that starts the file. It clicks, catches the file the page
sends, and saves it inside the worker's file roots (`BROWSER_FILE_ROOTS`, default Downloads).

```json
{ "stepNumber": 1, "action": "navigate", "description": "Open the reports page",
  "parameters": { "url": "https://portal.example.com/reports" } },
{ "stepNumber": 2, "action": "download", "description": "Download the report",
  "parameters": { "role": "link", "name": "Download report", "folder": "portal",
                  "expectedFileName": "donations.csv", "storeAs": "report" } }
```

- `${report.path}` is the saved file's full path; `${report.fileName}` and `${report.size}`
  too. In a later segment: `${param.report.path}`.
- `folder` `"portal"` means `<first file root>\portal`. A full path must be inside a file root.
- The saved name gets the date and time down to the second (`donations_2026-11-27_14-14-21.csv`),
  so nothing is replaced. Use `${report.path}` rather than building the name yourself.
  `"stampName": "false"` keeps the site's name instead.

**Verified:** through the Orchestrator and a browser worker, a CSV was downloaded into
`<root>\portal`, byte for byte the same as the original; a `folder` outside the roots was refused
with `POLICY_DENIED` and nothing was created.

## 13. Download an email attachment (**not verified**)

Open the mailbox through a signed-in profile (recipe 2), find the message, then let `download`
click the attachment's download control. The script never knows the message in advance, so
search for it with a value from `params` (a subject, a sender) rather than clicking "the first
mail". In Outlook on the web the control is behind the attachment's menu: open the menu with a
`click`, then `download` clicks its "Download" item.

```json
{ "name": "Fetch the invoice", "runtime": "browser", "profile": "finance-mail", "steps": [
  { "stepNumber": 1, "action": "navigate", "description": "Open the inbox",
    "parameters": { "url": "https://outlook.office.com/mail/" } },
  { "stepNumber": 2, "action": "fill", "description": "Search for the message",
    "parameters": { "placeholder": "Search", "value": "${param.subject}" } },
  { "stepNumber": 3, "action": "press", "description": "Run the search",
    "parameters": { "placeholder": "Search", "key": "Enter" } },
  { "stepNumber": 4, "action": "click", "description": "Open the newest result",
    "parameters": { "css": "[role='option'] >> nth=0" } },
  { "stepNumber": 5, "action": "click", "description": "Open the attachment's menu",
    "parameters": { "role": "button", "name": "More actions" } },
  { "stepNumber": 6, "action": "download", "description": "Download the attachment",
    "parameters": { "role": "menuitem", "name": "Download", "folder": "mail\\${now.date}",
                    "contentType": "application/pdf", "storeAs": "invoice" } }
] }
```

- The element names above are examples: record the real mailbox once and copy the names it
  shows. A message with several attachments needs the attachment named, for example
  `css: "[title='invoice.pdf']"`, or the step fails as ambiguous.
- A mail that arrives triggers nothing by itself. Run the script on a schedule
  (`references/scheduling.md`) and search for what is new, such as today's date in the subject.
- Several messages, each with an attachment, is a loop: a child script per message started by a
  main job (`references/loops-and-conditions.md`).

## 14. Upload a file (**verified**)

`upload` fills the file field; the page's own button sends it.

```json
{ "stepNumber": 3, "action": "upload", "description": "Choose the file",
  "parameters": { "label": "Import file", "path": "${report.path}" } },
{ "stepNumber": 4, "action": "click", "description": "Send it",
  "parameters": { "role": "button", "name": "Import" } }
```

- The element is the `<input type="file">` or the button that opens the file picker.
- `path` is a full path inside the worker's file roots, or a variable holding one.

**Verified:** the file downloaded in recipe 12 was put into a file field and the page read it
whole.

---

## 15. Sign in to many sites with one script (**verified**)

Two hundred portals are one child script and a list, not two hundred scripts. The sites are rows
of a sheet (`site`, `url`); each `site` is the middle of two variables (`SITE1` gives
`SITE1_USERNAME` and `SITE1_PASSWORD`, read as `GP100_SITE1_USERNAME` and `GP100_SITE1_PASSWORD`
when the group's number is 100), all in one group whose list of allowed scripts holds the child.
Each `_PASSWORD` variable points at its own secret. Use the number shown on the group page.

```json
{ "name": "Sign in to one portal", "runtime": "browser", "steps": [
  { "stepNumber": 1, "action": "navigate", "description": "Open the page", "parameters": { "url": "${param.url}" } },
  { "stepNumber": 2, "action": "fill", "description": "Enter the user name",
    "parameters": { "label": "User ID", "value": "${env:GP100_${param.site}_USERNAME}" } },
  { "stepNumber": 3, "action": "fill", "description": "Enter the password",
    "parameters": { "label": "Password", "value": "${env:GP100_${param.site}_PASSWORD}" } },
  { "stepNumber": 4, "action": "click", "description": "Click Sign in", "parameters": { "role": "button", "name": "Sign in" } },
  { "stepNumber": 5, "action": "assert", "description": "Check that the status reads Signed in",
    "parameters": { "kind": "textEquals", "css": "#status", "expected": "Signed in" } }
] }
```

A main job starts the batch (`loops-and-conditions.md`): `"params": {"site": "site", "url": "url"}`
maps the sheet's columns to the child's parameters, so each row is one run with its own
variables. The child does the work after signing in (a download, a read); add those steps.

- **A row whose variable is missing, or not readable by the script, fails on its own** with a
  message naming the variable; the other rows go on.
- Sites that differ in layout need their own child script; the variable names work the same way.
- Sites with a code by SMS or e-mail, or a CAPTCHA, cannot be done this way (`credentials.md`).

**Verified:** three local portals with different accounts, one child script, one group of variables; all three
rows signed in with their own account, and no password was found in any log, output or
database table. Templates: `templates/many-sites-main.json` (main job) and `templates/many-sites-child.json` (child).

---
## When a script misbehaves

| Symptom | Likely cause |
|---|---|
| `TARGET_NOT_FOUND` | Part of a value instead of the whole; `name` without `role`; the page had not rendered. |
| Ambiguous / matched several | Two elements share that name. Narrow with `role` + `name`, or `css` with `>> nth=0`. |
| A site asks to sign in although a profile is named | The sign-in expired, or the sign-in browser is still open and holding the folder. Run `--login` again. |
| The run is refused before a browser opens | A missing secret, an unknown action, a relative `url`, a step with no element. The message names the step. |
| Enter did nothing after `fill` | The page had not attached its handlers. Press it in a retry loop that checks for the result (recipe 1), or use `type`. |
| A suggestion list never appeared | `fill` set the value without keystrokes. Use `type`. |
| `${param.x.value}` appears literally in the page or a file | The name is not published, or the prefix is wrong: no `param.` inside the same segment, `param.` from a later one. |
| A CAPTCHA page | Google blocks automated Chromium. Nothing can be done; use a site that does not. |
