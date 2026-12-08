# Secrets and variables in a terminal script

Created: 2026-12-07 | Last updated: 2026-12-07

**A password never belongs in a script.** A script is published to the Orchestrator and read by
anyone who can see the job. When a command needs a password, key, token, user id, server address
or folder that differs per installation, it names an environment variable kept in the
Orchestrator, and the worker hands the value to the command's process while the run goes.

```json
{ "stepNumber": 1, "action": "shell.run", "description": "Sign in to the registry",
  "parameters": { "command": "${env:GP100_REGISTRY_TOKEN} | docker login ${env:GP100_REGISTRY_HOST} -u ${env:GP100_REGISTRY_USER} --password-stdin" } }
```

## Where a script's environment variables live

The values a script reads at run time are kept in the **Orchestrator database**, as group
variables and secrets. They are not environment variables of the worker machine and not settings
of the services. `.env` files, `PORT`, `DATABASE_URL` and `CREDENTIAL_MASTER_KEY` belong to the
Orchestrator, sheet-service and worker processes themselves; a script cannot read them and nothing
for a script goes there.

Two pages of the Orchestrator UI hold them:

- **Secrets** (`+ Add secret`): a named, sealed value. The name uses small letters, digits, `-`
  and `.` (`registry-token`), starting with a letter or digit. Kind `text`, or `totp` for the key
  of an authenticator app (the variable then gives the current 6-digit code). Optional expiry and
  description. The value shows as dots.
- **Groups** (`+ New group`): a group has a name (any text without a comma), a **group number**,
  **Scripts allowed to read the variables**, and **Environment variables**. A variable is a name
  (letters, digits and `_`, not starting with a digit) with either a plain value (a host, a user
  id, a folder) or a pointer to a secret, picked from `Choose a secret…`.

Changing them needs a signed-in user with the **Credential admin** or **Administrator** role.

## Group numbers and variable names

- Every group gets a number automatically, starting at 100 (`GP100`, `GP101`, ...). A number is
  never given again, and renaming the group keeps it.
- A variable's full name is `GP<group number>_<name>`: `REGISTRY_TOKEN` in group 100 is read as
  `${env:GP100_REGISTRY_TOKEN}`. The group page shows the `GP100_` prefix in front of the name
  box; only the rest is typed.
- **Ask the user for the group number. Never guess it.**
- A name is written out, or built from job parameters after the prefix only:
  `${env:GP100_${param.server}_PASSWORD}`.

## When the secrets, group or variables do not exist yet

Do not create them yourself and do not ask for the values in the chat. Creating them needs the
user's own sign-in, and the values are passwords only the user should type. Instead:

1. List every value the script needs and decide, for each, the variable name and whether it is a
   plain value or a secret.
2. Give the user this checklist, filled in with the real names and the script's id:

   > **Set up in the Orchestrator UI (Credential admin or Administrator):**
   > 1. **Secrets → + Add secret**, once per password or key. Name: `registry-token`. Kind: `text`
   >    (`totp` for an authenticator key). Type the value yourself.
   > 2. **Groups → + New group.** Name: `Container registry`. Save, and note the group number the
   >    page shows (for example 100). Skip this if you already have a group for it; then tell me its
   >    number.
   > 3. In the group, under **Scripts allowed to read the variables**, add `<script id>`. It need
   >    not be published yet.
   > 4. Under **Environment variables**, add (type only the part after the `GP…_` prefix):
   >
   >    | Name | Value |
   >    |---|---|
   >    | `REGISTRY_HOST` | plain value: `registry.example.com` |
   >    | `REGISTRY_USER` | plain value: the user id |
   >    | `REGISTRY_TOKEN` | secret: `registry-token` |
   >
   >    Save.
   > 5. Reply with the **group number** only. Do not paste any password here.

3. When the number arrives, write every reference as `${env:GP<number>_<NAME>}`, validate, and
   hand back the script with the same table, so the user can check the group holds every name.

If the user already has a group, ask for its number and which variable names it holds, and list
only the ones still missing. Until the script's id is listed in the group, a run that reads its
variables is refused before the first step, with the variable named; nothing is damaged.

## How a terminal step uses them

- In `command`, `args` and `env`, `${env:GP100_NAME}` becomes an environment variable of the
  command's process, and the reference is rewritten the shell's way: PowerShell keeps
  `${env:GP100_NAME}`, cmd gets `!GP100_NAME!` (the step runs with delayed expansion; avoid `!`
  in its text), bash gets `${GP100_NAME}` (quote it: `"${GP100_NAME}"`). The value never appears in
  the command text.
- PowerShell: write it outside single quotes. `"user ${env:GP100_USER}"` works;
  `'user ${env:GP100_USER}'` is printed literally.
- In other parameters (`workingDir`, `timeoutMs`, ...) a plain variable is inserted as text; a
  secret is refused.
- Hand a secret to another tool through its standard input (`--password-stdin`) or as an
  environment variable (`$env:PGPASSWORD = ${env:GP100_DB_PASSWORD}`, then `docker exec -e PGPASSWORD`),
  not as a command-line argument: other processes on the machine can read command lines.
- Secret values are masked as `●●●●` in every log, error and output. A step with `storeAs` whose
  output holds a secret fails with `CREDENTIAL_IN_OUTPUT`; drop `storeAs` or do not print it.
- The worker fetches the values after accepting the job and before the first step, encrypted for
  a key pair made for that job only. A refused or unknown name fails the run before any command
  runs, naming the variable.
- `${secret:NAME}` reads `TRACTO_SECRET_NAME` from the worker's own environment, for one-off use
  only. `${credential:...}` and `${setting:...}` no longer exist; the validator reports them.

Template: `templates/password-step.json`.
