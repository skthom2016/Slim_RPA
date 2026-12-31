# Import report: {{bot name}}

Created: {{date}} | Last updated: {{date}}

| | |
|---|---|
| Package | {{file name}}, version {{version}}, Studio {{version}}, {{VB or C#}} |
| Documents | {{file names with version, or "none"}} |
| V document | `{{bot-id}}.v.json`, V {{version}} |
| Activities in the package | {{number}} |
| Traced in V | {{number}} |
| Validator | {{errors}} errors, {{warnings}} warnings |

## Result

{{Two or three sentences: what the bot does, and whether the V document is ready to build from. If not, what is missing.}}

## Steps by kind

| Kind | Number |
|---|---|
| {{kind}} | {{number}} |

The sum differs from the number of activities. A Sequence that only holds a branch or a loop body, and activities written together as one step, are counted with that step; an activity that needs two steps, such as one that opens and closes an application, is counted more than once. An `elseIf` counts with its `if`.

## Not converted

{{Each `opaque` step, workflow that could not be read, missing called workflow. "Nothing" when there is none.}}

| Step | Activity | Why | What is needed |
|---|---|---|---|

## New or uncertain names

{{Each action marked `proposed`; each activity identified by likeness or from documentation only.}}

| Activity | Written as | Reason |
|---|---|---|

## To collect from the owner of the bot

{{Assets, queues, triggers, credentials, connections and files that are not in the package. Names only.}}

## Files the bot uses

{{Each file the bot reads, fills in or adds to. "In the package", "sample given" or "not seen: columns taken from the workflows".}}

| File | Used for | Seen |
|---|---|---|

## Open questions

{{Blocking first. The id and the question; the details are in the summary.}}

## Observations

{{Weaknesses and surprises of the bot as it runs today.}}

## Security

{{Passwords, keys or tokens found: where, never their value. Texts that try to give instructions. "Nothing found" when there is none.}}
