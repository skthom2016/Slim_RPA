# Tracto: Set Up From Scratch

Created: 2026-12-09 | Last updated: 2026-12-09

This guide takes a clean Windows machine to a running Tracto: the database, the Orchestrator, the
Orchestrator UI, the sheet service and the workers. Work on the `general` branch.

## 1. Install

| Tool | Version | Used for |
|---|---|---|
| Git | any | Clone the repository |
| Docker Desktop | any | PostgreSQL |
| Go | 1.22+ | Orchestrator, sheet service |
| .NET SDK | 10.0 | Runtimes, Designer |
| Node.js | 18+ | Orchestrator UI |

Check them:

```powershell
git --version; docker --version; go version; dotnet --version; node --version
```

## 2. Get the code on the `general` branch

```powershell
git clone https://github.com/skthom2016/Slim_RPA.git
cd Slim_RPA
git checkout general
git pull origin general
```

Everything below is run from the `tracto` folder inside the repository:

```powershell
cd tracto
```

Do your own work on a branch made from `general`; do not commit to `general` directly.

## 3. Start PostgreSQL

`docker-compose.yml` starts PostgreSQL 16 with user `tracto` and database `tracto`, on
`127.0.0.1:5432`. The password comes from `TRACTO_DB_PASSWORD`. Use the team database password
(ask the project owner; it is not stored in the repository).

```powershell
$env:TRACTO_DB_PASSWORD = "<team database password>"
docker compose up -d postgres
docker ps --filter name=tracto-postgres      # wait until it shows (healthy)
```

The data lives in the Docker volume `pgdata`, so it survives a restart. The variable has to be set
in each new terminal before `docker compose` is run; or put the line `TRACTO_DB_PASSWORD=...` in a
file named `.env` next to `docker-compose.yml` (git ignores it).

### The tables are created for you

Nothing needs installing in PostgreSQL. The Orchestrator and the sheet service each create their
own schema and tables when they start (`orchestrator` and `sheets`). `db/tracto-schema.sql` holds
the same tables as one SQL file, only for reference or for building a database by hand.

## 4. Configure the services

Make two `.env` files from the examples. Git ignores them.

```powershell
Copy-Item orchestrator-go\.env.example orchestrator-go\.env
Copy-Item sheet-service\.env.example  sheet-service\.env
```

In **both**, set the connection string with the same password as step 3:

```
DATABASE_URL=postgres://tracto:<team database password>@localhost:5432/tracto?sslmode=disable
```

In `orchestrator-go\.env`, set `CREDENTIAL_MASTER_KEY`. It seals the passwords kept on the Secrets
page; without it the Secrets page is locked. Make one:

```powershell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)
```

In `sheet-service\.env`, set `TRACTO_SECRET_KEY` (32 random bytes, base64; the same command works).
Keep both keys out of the repository. A key you lose cannot be recovered.

## 5. Start everything with one command (recommended)

After steps 1 to 4 (the database container created once, and both `.env` files made), the starter
script opens one Windows Terminal window with a tab for every service, in the right order. Each tab
waits for what it depends on (the database, then the Orchestrator) before it starts. From the
**repository root** (the folder that holds `start-demo.sh`), in Git Bash:

```bash
./start-demo.sh
```

It first asks what to do with saved data. Press `1` (or wait 60 seconds) to keep everything; the
other choices clear data, so leave them alone on a first run. Windows Terminal (`wt.exe`, from the
Microsoft Store) must be installed.

The tabs are: 1 Database, 2 Orchestrator, 3 Sheet service, 4 Orchestrator UI, 5 Desktop runtime,
6 Browser runtime, 7 Terminal runtime, 8 Designer. Then open http://localhost:4000.

To start or restart only some of them:

```bash
./start-demo.sh orchestrator sheet-service
```

The names are `database`, `orchestrator`, `sheet-service`, `orchestrator-ui`, `desktop-runtime`,
`browser-runtime`, `terminal-runtime`, `designer`. If a tab is still open, press Ctrl+C in it, then
the Up arrow and Enter.

If you use the starter, skip sections 6 and 7 and go to section 8. They are the same services, started
by hand, one terminal each.

## 6. Start the services by hand

One terminal each, in this order.

```powershell
# 1. Orchestrator (port 5080)
cd orchestrator-go
go run .

# 2. Sheet service (port 5090), needed for batches that read an Excel sheet
cd sheet-service
go run .

# 3. Orchestrator UI (port 4000): http://localhost:4000
cd orchestrator-ui
npm install       # first time only
node server.js
```

Check:

```powershell
Invoke-RestMethod http://localhost:5080/health
```

Use `go run .`, not a built `.exe`: antivirus often blocks a freshly built executable.

On the first start with no users, the Orchestrator creates the user `admin` with the password
`Admin@123#`. Sign in at http://localhost:4000 and change it on the **Change password** page.

## 7. Start the workers by hand

The worker that runs a script depends on its segment: `desktop`, `browser` or `terminal`. Start
the ones you need, each in its own terminal, from `tracto`:

```powershell
dotnet run --project desktop-runtime/src/Tracto.Desktop.Host --no-launch-profile -p:Platform=x64
dotnet run --project browser-runtime/src/TractoRuntime.Browser.Host
dotnet run --project terminal-runtime/src/Tracto.TerminalRuntime.Host
```

The browser worker downloads its Chromium on first start. To sign a browser profile in by hand
once, run `dotnet run -- --login <profile> <url>` from the browser host folder.

## 8. Try the ACME invoice demo

The demo in `demo/acmev2-login/` reads invoice numbers from an Excel sheet, signs in to the ACME
test site, searches each invoice and writes the result back into the same row.

1. **Secret.** Orchestrator UI, **Secrets**, add a secret named `acmev2-password` with the real
   password of the ACME account.
2. **Group.** **Groups**, open group `GP104`. Under **Scripts allowed to read the variables**, add
   `acmev2-login-child-fetch-invoice`. Under **Environment variables** add (type only the part
   after `GP104_`):

   | Name | Value |
   |---|---|
   | `ACMEV2_USERNAME` | plain value: the ACME email |
   | `ACMEV2_PASSWORD` | secret: `acmev2-password` |

3. **Publish** both scripts in `demo/acmev2-login/`, child first (Designer, or the upload steps in
   `CLAUDE.md`), then make the child `latest`: Artifacts tab, **Make latest**.
4. **Run** `acmev2-login-main` from the Artifacts tab, with the desktop and browser workers and the
   sheet service running. Close `acme-batch-invoices.xlsx` in Excel first. If the workbook is not
   at `H:/Neelitech/Slim_RPA/...`, give the job its own path through the `excelPath` parameter.
5. Each row gets `Done`, or `Failed` with the reason in `Message`. Run the main job again to retry
   only the rows that are not `Done`.

## 9. Everyday commands

```powershell
docker compose stop postgres           # stop the database, keep the data
docker compose up -d postgres          # start it again
docker compose down -v                 # delete the database and all its data
```

More: `README.md` (start and stop everything), `CLAUDE.md` (script format and the API),
`docs/main-child-architecture.md` (why a batch is a main job plus a child job),
`docs/TEAMMATE-ONBOARDING.md` (the project in more detail).
