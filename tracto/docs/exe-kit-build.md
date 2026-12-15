# Building the NeeliRPA Kit

Created: 2026-12-15 | Last updated: 2026-12-15

The NeeliRPA Kit is a build-only package of this repository. Five programs ship as ready-made
`.exe` files without their source code. Everything people are meant to read, run as source or
extend ships as plain files. The kit is shared as a zip.

This guide describes how the kit was produced on 2026-12-09 and how to produce it again from
`general-dev` (through `general`).

## The rule in short

**Built as `.exe`, source removed (five programs):**

| Program | Source folder (removed from the kit) | In the kit |
|---|---|---|
| Orchestrator | `tracto\orchestrator-go` | `tracto\runtime\orchestrator\orchestrator.exe` |
| Desktop runtime | `tracto\desktop-runtime` | `tracto\runtime\desktop\Tracto.Desktop.Host.exe` |
| Browser runtime | `tracto\browser-runtime` | `tracto\runtime\browser\TractoRuntime.Browser.Host.exe` (a folder, with Playwright) |
| Terminal runtime | `tracto\terminal-runtime` | `tracto\runtime\terminal\Tracto.TerminalRuntime.Host.exe` |
| Designer | `tracto\designer` | `tracto\runtime\designer\Tracto.Designer.App.exe` |

The C# code these five share is removed with them: `tracto\contract`, `tracto\shared` (`flow`, `http`,
`net`, `testing`, linked into the runtimes at build time) and the old top-level `tracto-*` folders.

**Not built; shipped as plain files:**

| Part | Why it stays source |
|---|---|
| **Go services** (`tracto\sheet-service` today, and every service added later; section 2.4) | Run with `go run .`; a project adapts or extends them |
| Dashboard `tracto\orchestrator-ui` | Node.js; `npm install` at setup |
| `tracto\docker-compose.yml` | The database |
| `setup.sh`, `start.sh`, `tracto\scripts\tab.ps1`, `demo-tools\` | Setup and start |
| `tracto\demo`, `.claude\skills\tracto-*-rpa`, `tracto\CLAUDE.md`, `tracto\script.schema.json`, usage documents | Writing and running scripts |

**Removed without a replacement:** tests, build files, specifications, internal design and planning
documents, client project documents (section 4).

**Deciding for a path not listed here:** source code of one of the five programs, or code compiled
into them, is removed after the build. A service is kept as source and added to the kit the way
section 2.4 says. A document is kept only when it tells a kit user how to use something; design,
planning, specification and client documents are removed. When unsure, list it under "needs a
decision" in Step 5 and ask; never ship it by default.

| Item | Value |
|---|---|
| Kit folder | `H:\Neelitech\Slim_RPA-exe` (a git worktree) |
| Branch of the worktree | `exe`, made from `general` (commit `0c496bf`) |
| Commits on `exe` | None. Every kit change is uncommitted in the worktree. |
| Size without `.git` | About 103 MB |

## 1. Layout of the finished kit

```
setup.sh                    one-time setup (Git Bash)
start.sh                    daily start, one Windows Terminal tab per service
README.md                   short version of setup and use
GETTING-STARTED.md          full guide for a new machine
.gitignore
.claude\skills\             tracto-browser-rpa, tracto-desktop-rpa, tracto-terminal-rpa
demo-tools\                 clear-demo-database.ps1, clear-browser-profile.ps1
tracto\
  CLAUDE.md                 script format, API and rules
  README.md
  docker-compose.yml        PostgreSQL, password fixed in the file
  script.schema.json
  runtime\
    orchestrator\           orchestrator.exe, .env, .env.example
    desktop\                Tracto.Desktop.Host.exe
    browser\                TractoRuntime.Browser.Host.exe, its .dll files, appsettings.json,
                            .playwright\ (Playwright driver and its Node.js), playwright.ps1
    terminal\               Tracto.TerminalRuntime.Host.exe, appsettings.json,
                            appsettings.Development.json
    designer\               Tracto.Designer.App.exe
  orchestrator-ui\          dashboard, Node.js source (server.js, public\, package*.json)
  sheet-service\            Go source, .env, .env.example, docs\ (Google and Microsoft setup)
  scripts\tab.ps1           runs one service in a tab (renamed from demo-tab.ps1)
  demo\                     example scripts and workbooks
  docs\                     action-catalog.md, designer.md, designer-building-steps.md,
                            main-child-architecture.md, scheduling.md
```

Sizes of the runtime folders: orchestrator 13 MB, browser 82 MB, desktop 4.4 MB, terminal 1.5 MB,
designer 1.5 MB.

## 2. What is built, and how

All commands are Git Bash. They run from the `tracto` folder of a worktree that still has the source
code. Output goes to `tracto\runtime\<name>`.

| Part | Built | Technology | Output folder |
|---|---|---|---|
| Orchestrator | Yes | Go | `tracto\runtime\orchestrator` |
| Desktop runtime | Yes | .NET 10, single file | `tracto\runtime\desktop` |
| Browser runtime | Yes | .NET 10, folder | `tracto\runtime\browser` |
| Terminal runtime | Yes | .NET 10, single file | `tracto\runtime\terminal` |
| Designer | Yes | .NET 10 (WPF), single file | `tracto\runtime\designer` |
| Go services (sheet-service today) | No, ship as Go source | Go | each runs with `go run .` (section 2.4) |
| Unlock agent | No, not part of the kit | .NET | none |
| Hello World sample API | Built once, then removed from the kit | .NET | none |

The .NET programs are **framework-dependent**: they need the .NET 10 Desktop Runtime (x64) on the
machine. A first build was self-contained, which made the kit about 580 MB because each program
carried its own copy of .NET. The framework-dependent build brought it to about 103 MB.

### 2.1 Orchestrator (Go)

```bash
cd H:/Neelitech/Slim_RPA-exe/tracto
mkdir -p runtime
(cd orchestrator-go && go build -ldflags "-s -w" -o ../runtime/orchestrator/orchestrator.exe .)
cp orchestrator-go/.env.example runtime/orchestrator/.env.example
```

`-s -w` strips the symbol table and debug information. The `.env` next to the exe is made from
`.env.example` (section 4).

### 2.2 .NET runtimes and Designer

Shared options:

```bash
P="-c Release -r win-x64 --self-contained false -p:DebugType=None -p:DebugSymbols=false"
R=H:/Neelitech/Slim_RPA-exe/tracto/runtime
```

**Desktop runtime.** `-p:Platform=x64` is required for this project.

```bash
dotnet publish desktop-runtime/src/Tracto.Desktop.Host -p:Platform=x64 $P -p:PublishSingleFile=true -o $R/desktop
```

**Browser runtime.** Published as a folder, not a single file. In a single-file build Playwright
looks for its driver next to the extracted files and fails with
`Driver not found: ...\.playwright\node\win32_x64\node.exe`. The project sets `UseAppHost=false`,
so `-p:UseAppHost=true` is needed to get an `.exe`.

```bash
dotnet publish browser-runtime/src/TractoRuntime.Browser.Host $P -p:UseAppHost=true -o $R/browser
```

**Terminal runtime.**

```bash
dotnet publish terminal-runtime/src/Tracto.TerminalRuntime.Host $P -p:PublishSingleFile=true -o $R/terminal
```

**Designer.**

```bash
dotnet publish designer/src/Tracto.Designer.App $P -p:PublishSingleFile=true -o $R/designer
```

**Remove the documentation files** that `dotnet publish` writes next to each program
(`Tracto.Contract.*.xml`, `Tracto.Desktop.*.xml` and so on). They describe the internal classes.

```bash
find $R -name '*.xml' -delete
find $R -name '*.pdb' -delete
```

On 2026-12-09 the four .NET programs were published to a scratch folder and copied into
`tracto\runtime` with `tar --exclude='*.xml' --exclude='*.pdb'`. The result is the same.

### 2.3 Browser runtime and Chromium

- The kit ships the Playwright driver in `tracto\runtime\browser\.playwright` (`node` and
  `package`). Playwright's own Node.js is most of the 82 MB.
- The kit does **not** ship Chromium. `appsettings.json` has `"AutoInstallBrowser": true`, so the
  first start downloads the bundled Chromium. That machine needs internet access once.
- The folder Chromium is downloaded to is not confirmed here (Playwright's default browser folder
  is expected).

### 2.4 Go services

A **service** is a Go program next to the Orchestrator that scripts call over HTTP: it answers a
question or hands out work. Services are **not built into an `.exe`**. Each ships as Go source and
`tab.ps1` starts it with `go run .`, so Go 1.22 or newer is required on the machine. A project can
read and change a service, and a freshly built service `.exe` is what antivirus blocks most often.

| Service | Folder | Port | Status |
|---|---|---|---|
| Sheet service: Excel, Google and SharePoint sheets, `/row/next`, `/update`, `/process/start` | `tracto\sheet-service` | 5090 | In the kit |
| Decision API: business rules an inline flow asks before it branches | not built yet | to be chosen | Planned |
| Item APIs for other sources: files in a folder, records of an API, pages of a PDF (one item per call, `done` at the end) | not built yet | to be chosen | Planned |
| Branch API: Go picks which child job runs (main-child) | not built yet | to be chosen | Planned |

**Adding a service to the kit** (do every step, or the kit will not start it):

1. Keep its folder `tracto\<service>` as source, with a `.env.example` and a `.env` in which
   `DATABASE_URL` is set and every key or secret is **empty**.
2. `setup.sh`: fill its `.env` (database address, a new key where one is empty) the way
   `fill_env` does for `sheet-service`.
3. `tracto\scripts\tab.ps1`: a case for its name that runs `go run .` in its folder.
4. `start.sh`: its tab, after `orchestrator` and before the runtimes.
5. Section 1, the table above, section 3 and the check list (section 7) of this guide.
6. Compile check, then Step 4: one script that calls it, run from a clean copy.

```bash
cd tracto/<service> && go build -o /dev/null ./...
```

## 3. What ships as plain files

| Part | Form |
|---|---|
| `tracto\orchestrator-ui` | Node.js source; `setup.sh` runs `npm install` |
| `tracto\sheet-service` and every other Go service (section 2.4) | Go source, `.env.example`, its setup documents |
| `tracto\docker-compose.yml` | PostgreSQL 16 |
| `tracto\scripts\tab.ps1`, `setup.sh`, `start.sh`, `demo-tools\` | Scripts |
| `tracto\demo` | Example scripts and workbooks |
| `tracto\docs` | Documents ready for use (list in section 1) |
| `.claude\skills` | Claude skills for desktop, browser and terminal scripts |
| `tracto\CLAUDE.md`, `tracto\README.md`, `tracto\script.schema.json` | Reference |
| `.env.example` files | Orchestrator and each Go service |

## 4. Kept, removed and changed

### Kept or removed

| Path | Kept / removed | Why |
|---|---|---|
| `tracto\runtime\*` | Kept (new) | The built programs |
| `tracto\orchestrator-ui`, `tracto\sheet-service` and any other Go service | Kept | Meant to be read and extended |
| `.claude\skills\tracto-*-rpa` | Kept | Writing scripts |
| `tracto\demo`, `demo-tools` | Kept | Trying the platform |
| `tracto\docs\action-catalog.md`, `designer-building-steps.md`, `main-child-architecture.md`, `scheduling.md` | Kept | Usage documents |
| `tracto\docs\designer.md`, `README.md`, `GETTING-STARTED.md`, `setup.sh` | Kept (new) | Kit setup and use |
| `tracto\orchestrator-go` | Removed | Source of a built program |
| `tracto\desktop-runtime`, `tracto\browser-runtime`, `tracto\terminal-runtime`, `tracto\designer` | Removed | Source of built programs |
| `tracto\contract`, `tracto\shared`, `tracto-contract`, `tracto-designer`, `tracto-desktop-runtime` | Removed | Shared and older .NET source, compiled into the five programs |
| `tracto\hello-world`, `tracto\runtime\hello-world` | Removed | Not needed by the kit |
| `tracto\e2e`, `tracto\run-e2e.ps1`, `tracto\tracto.slnx` | Removed | Test and build files for the source |
| `tracto\db` (`tracto-schema.sql`, `build-schema-sql.js`) | Removed | Each service creates its own schema and tables on start |
| `Final\` | Removed | Specifications, sprint plans, design and test records |
| `Tracto_Functional_Spec_Updates_v1_0\` | Removed (by hand) | Specifications |
| `tracto\docs\neelirpa-fact-sheet.md`, `.docx` | Removed | Not for the kit |
| `tracto\docs\SIS\`, `tracto\docs\finance-automation\` | Removed | Client project documents |
| `tracto\docs\migration-sqlite-to-postgres\`, `credential-store-design.md`, `credential-store-stories.md` | Removed | Design documents |
| `tracto\docs\UIPATH-*.md`, `PROJECT-MAP.md` (both copies), `next-task.md` | Removed | Internal planning |
| `tracto\docs\TEAMMATE-ONBOARDING.md`, `SETUP-FROM-SCRATCH.md` | Removed | Assume the source code; replaced by `GETTING-STARTED.md` |
| `DEMO.md` | Removed | Replaced by `tracto\docs\designer.md` |
| `*\CERTIFICATION.md`, `SPRINT*_EVIDENCE.md`, `TestResults\` | Removed | With the source folders |
| `tracto\runtime\terminal\work` | Removed | Left over from a test run |

### Renamed or changed

| File | Change |
|---|---|
| `start-demo.sh` | Renamed `start.sh`; starts the exes from `tracto\runtime` |
| `tracto\scripts\demo-tab.ps1` | Renamed `tab.ps1`; each tab runs an exe, except the sheet service (`go run .`) and the dashboard (`node server.js`) |
| `tracto\docker-compose.yml` | Fixed password, project name `tracto-kit`, optional port and container name (section 5) |
| `.gitignore` | Adds `setup.log` |
| `README.md` (root) | Rewritten as the kit README |
| `tracto\README.md`, `tracto\CLAUDE.md`, browser skill files, demo READMEs | Paths point at `tracto\runtime`; the browser sign-in command is `cd tracto\runtime\browser` then `.\TractoRuntime.Browser.Host.exe --login` instead of `dotnet run -- --login` |

The path change in the documents was made with:

```bash
cd H:/Neelitech/Slim_RPA-exe
sed -i 's#cd tracto\\browser-runtime\\src\\TractoRuntime.Browser.Host#cd tracto\\runtime\\browser#; s#dotnet run -- --login#.\\TractoRuntime.Browser.Host.exe --login#g' \
  .claude/skills/tracto-browser-rpa/references/credentials.md \
  .claude/skills/tracto-browser-rpa/references/recipes.md \
  .claude/skills/tracto-browser-rpa/SKILL.md \
  tracto/CLAUDE.md tracto/demo/acme-batch/README.md
```

## 5. Settings

### Database password in `docker-compose.yml`

The password is written in the file, not read from a `.env`. This is a development setup.

| Setting | Value |
|---|---|
| Image | `postgres:16-alpine` |
| Compose project name | `tracto-kit` (volume `tracto-kit_pgdata`) |
| User / password / database | `tracto` / `Admin@123` / `tracto` |
| Port | `127.0.0.1:${TRACTO_DB_PORT:-5432}` |
| Container name | `${TRACTO_DB_CONTAINER:-tracto-postgres}` |
| Address used by the services | `postgres://tracto:Admin%40123@localhost:5432/tracto?sslmode=disable` (`@` written `%40`) |

`TRACTO_DB_PORT` and `TRACTO_DB_CONTAINER` are only for a machine where port 5432 or the container
name is already taken, and for tests.

### `.env` files

| File | Ships with | Filled in by `setup.sh` |
|---|---|---|
| `tracto\runtime\orchestrator\.env` | Every setting from `.env.example`; `DATABASE_URL` set; `CREDENTIAL_MASTER_KEY` empty | `DATABASE_URL`, new `CREDENTIAL_MASTER_KEY` |
| `tracto\sheet-service\.env` | Every setting from `.env.example` (Google, Microsoft, port); `DATABASE_URL` set; `TRACTO_SECRET_KEY` empty | `DATABASE_URL`, new `TRACTO_SECRET_KEY` |

The keys must be empty in the shipped kit so that every machine makes its own. The per-job RSA key
pair is made automatically and needs no setting. The first Orchestrator start creates the user
`admin` with the password `Admin@123#`.

The runtimes need no `.env`. They read `appsettings.json` (browser, terminal) or environment
variables (desktop: `ORCHESTRATOR_URL`, `WORKER_ID`); the default Orchestrator address is
`http://localhost:5080`.

### What `setup.sh` does

Run once, from the kit folder, in Git Bash. Its output is also written to `setup.log`.

1. Checks the tools: Docker, Node.js, npm, Go, the .NET 10 Desktop Runtime x64 (both
   `Microsoft.WindowsDesktop.App 10.x` and `Microsoft.NETCore.App 10.x`), Windows Terminal. Checks
   that the four runtime exes are in `tracto\runtime`.
2. Starts Docker Desktop when it is not running, and waits up to 4 minutes.
3. Pulls `postgres:16-alpine` if needed and starts the database with `docker compose up -d postgres`.
   When a container with the same name exists and this kit did not create it, it asks: keep it
   (and find a password that works), replace it with a new empty database, or stop.
   `TRACTO_SETUP_CHOICE=1|2|3` answers without a prompt.
4. Fills in both `.env` files: the database address and a new key where the key is empty. An
   existing key is kept, so running it again is safe.
5. Runs `npm install` in `tracto\orchestrator-ui`.

At the end it keeps the window open for 60 seconds (`TRACTO_NO_PAUSE` turns this off).

### What `start.sh` does

1. Stops with a message when setup has not finished (missing `.env`, empty `DATABASE_URL` or key).
2. Asks what to do with saved data: keep everything (default after 60 seconds), start fresh
   (runs `demo-tools\clear-demo-database.ps1`), or clear the saved browser sign-in (runs
   `demo-tools\clear-browser-profile.ps1`).
3. Opens one Windows Terminal window with a PowerShell tab per service, in this order: database,
   orchestrator, sheet-service, orchestrator-ui, desktop-runtime, browser-runtime, terminal-runtime,
   designer. Each tab runs `tracto\scripts\tab.ps1 <name>` and waits for the database and the
   Orchestrator (`http://127.0.0.1:5080/health`) before it starts.
4. `./start.sh <name> ...` opens only the named tabs, in the last-used window.

## 6. Rebuilding the kit after a change on `general-dev`

The kit files made for the kit (`setup.sh`, `start.sh`, `tab.ps1`, the two READMEs,
`GETTING-STARTED.md`, `designer.md`, `docker-compose.yml`, the two `.env` files) exist only in
`H:\Neelitech\Slim_RPA-exe`, uncommitted. Copy them somewhere safe before removing that worktree.

### Step 1: a worktree with the source

The 2026-12-09 kit was made from `general`. Bring the `general-dev` change into `general` first,
then make a new worktree. The branch name `exe` is already taken, so use a new one.

```bash
cd H:/Neelitech/Slim_RPA
git worktree add ../Slim_RPA-exe2 -b exe2 general
```

### Step 2: build

Run section 2.1 and 2.2 in the new worktree, with `R` pointing at its `tracto/runtime`.

### Step 3: put the kit files in

- Copy `setup.sh`, `start.sh`, `README.md`, `GETTING-STARTED.md`, `tracto\docs\designer.md`,
  `tracto\docker-compose.yml` and `tracto\runtime\orchestrator\.env` and
  `tracto\sheet-service\.env` from the previous kit.
- Rename `start-demo.sh` and `tracto\scripts\demo-tab.ps1` (`git mv`), then replace the renamed
  files with the previous kit's `start.sh` and `tab.ps1`. Compare them first: a change made on
  `general-dev` to `start-demo.sh` or `demo-tab.ps1` has to be carried over by hand.
- Do not copy `tracto\CLAUDE.md`, `tracto\README.md` or the skills from the previous kit; they would
  undo newer content. Run the `sed` command in section 4 on the new copies instead, and search for
  any other source path:

```bash
grep -rIn 'orchestrator-go\|desktop-runtime/src\|browser-runtime\|terminal-runtime/src\|dotnet run\|start-demo\|demo-tab' \
  --include=*.md --include=*.sh --include=*.ps1 --include=*.json . | grep -v 'node_modules\|tracto/runtime'
```

- Copy `tracto\orchestrator-go\.env.example` to `tracto\runtime\orchestrator\.env.example` if it
  changed, and add any new setting to the two `.env` files.
- Add `setup.log` to `.gitignore`.

### Step 4: test from scratch, before deleting

Copy the worktree to a scratch folder without `.git` and `node_modules`, and run setup against a
new, empty database on its own port and container name, so an existing database is not touched:

```bash
S=C:/Temp/kit-test
rm -rf "$S"; mkdir -p "$S"
cd H:/Neelitech/Slim_RPA-exe2 && tar --exclude=.git --exclude=node_modules -cf - . | (cd "$S" && tar xf -)
cd "$S" && TRACTO_DB_PORT=5433 TRACTO_DB_CONTAINER=tracto-kit-test bash ./setup.sh
```

Then start each program from the copy and check:

- Orchestrator: `http://localhost:5080/health` answers `Healthy`.
- Sheet service answers on 5090, dashboard on 4000.
- The desktop, browser and terminal workers are listed as online on `/workers`.
- One job runs on each runtime (for example a PowerShell command, a page read in Chromium, a desktop
  HTTP call), and a main and child batch from `tracto\demo` runs through the sheet service.
- The Designer window opens.

The runtimes can be pointed at a test Orchestrator on another port without editing files:

```bash
cd runtime/orchestrator  && DATABASE_URL='postgres://tracto:...@localhost:5433/tracto?sslmode=disable' ORCHESTRATOR_PORT=5099 CREDENTIAL_MASTER_KEY="$(openssl rand -base64 32)" ./orchestrator.exe
cd runtime/terminal      && Terminal__OrchestratorUrl=http://localhost:5099 Terminal__WorkerId=test-terminal ./Tracto.TerminalRuntime.Host.exe
cd runtime/desktop       && ORCHESTRATOR_URL=http://localhost:5099 WORKER_ID=test-desktop ./Tracto.Desktop.Host.exe
cd runtime/browser       && Host__OrchestratorUrl=http://localhost:5099 Host__WorkerId=test-browser Host__Mode=headless ./TractoRuntime.Browser.Host.exe
```

Afterwards remove the test container and volume (`docker rm -f tracto-kit-test`,
`docker volume rm tracto-kit_pgdata`) and the scratch folder.

### Step 5: delete what is hidden

```bash
cd H:/Neelitech/Slim_RPA-exe2
git rm -rq tracto/orchestrator-go tracto/desktop-runtime tracto/browser-runtime tracto/terminal-runtime \
  tracto/designer tracto/contract tracto/hello-world tracto/e2e tracto/run-e2e.ps1 tracto/tracto.slnx \
  tracto-contract tracto-designer tracto-desktop-runtime tracto/db Final Tracto_Functional_Spec_Updates_v1_0 \
  tracto/docs/neelirpa-fact-sheet.md tracto/docs/neelirpa-fact-sheet.docx \
  tracto/docs/SIS tracto/docs/finance-automation tracto/docs/migration-sqlite-to-postgres \
  tracto/docs/PROJECT-MAP.md tracto/PROJECT-MAP.md tracto/docs/TEAMMATE-ONBOARDING.md \
  tracto/docs/SETUP-FROM-SCRATCH.md tracto/docs/UIPATH-MIGRATION-OPTIONS.md \
  tracto/docs/UIPATH-MIGRATION-RECOMMENDATION.md tracto/docs/UIPATH-TRACTO-CAPABILITY-MAPPING.md \
  tracto/docs/credential-store-design.md tracto/docs/credential-store-stories.md tracto/docs/next-task.md DEMO.md
rm -rf tracto/orchestrator-go tracto/desktop-runtime tracto/browser-runtime tracto/terminal-runtime \
  tracto/designer tracto/contract tracto/hello-world tracto/e2e tracto/db
```

`git rm` leaves untracked `bin` and `obj` folders behind, hence the `rm -rf`.

Folders and files on `general-dev` that did not exist when the 2026-12-09 kit was made, and need
a decision:

| Path | Notes |
|---|---|
| `tracto\shared` | C# source compiled into the runtimes and the Designer (`flow`: if and loops; `net`: result delivery; `http`; `testing`). Delete after building. |
| `tracto\unlock-agent` | Source of the unlock agent. Not part of the kit; delete unless the agent is added as a built program. |
| `tracto\docs\loop-design.md`, `script-control-flow-design.md` | Design documents; remove. What a script author needs is in the skills' `loops-and-conditions.md`. |
| `tracto\demo\acme-loop`, `acme-segment-loop`, `nested-loop`, `loop-restart-when`, `if-else`, `role-flow` | Inline flow demos; keep. Their absolute paths point at this machine; the skills' templates use `C:\data\...`. |
| `tracto\docs\exe-kit-build.md` | This guide; remove from the kit. |
| `tracto\logs`, `tracto\PROJECT-MAP.md` | Remove. |
| `tracto\docs\unlock-tasks.md`, `unlocking-locked-machines.md` | Unlock agent documents. |
| `tracto\docs\SAP\`, `.claude\skills\tracto-sap-rpa` | Not decided. |

After deleting, run Step 4 again on a clean copy of the stripped tree.

### Step 6: package

Delete the worktree's `.git` file (or copy the folder without it), then zip. Do not include
`node_modules`, `setup.log`, `tracto\logs`, or anything a test run left in `tracto\runtime`.

## 7. Check list

**Nothing hidden is left.** Each command prints nothing:

```bash
cd H:/Neelitech/Slim_RPA-exe2
find . -path ./.git -prune -o -path ./tracto/orchestrator-ui/node_modules -prune -o -type f \
  \( -name '*.cs' -o -name '*.csproj' -o -name '*.slnx' -o -name '*.xaml' -o -name '*.props' \) -print
# list every .go file outside the services kept as source; add each new service to the pattern
find . -path ./.git -prune -o -type f -name '*.go' -print | grep -v 'tracto/sheet-service/'
find tracto/runtime \( -name '*.xml' -o -name '*.pdb' \)
ls -d Final Tracto_Functional_Spec_Updates_v1_0 tracto-* tracto/shared tracto/unlock-agent tracto/db 2>/dev/null
ls tracto/docs | grep -i 'fact-sheet\|SIS\|finance\|UIPATH\|PROJECT-MAP\|credential-store\|next-task\|SETUP-FROM\|ONBOARDING\|design'
```

The last command will list `designer.md` and `designer-building-steps.md`; those are kept.

**Nothing needed is missing.**

- [ ] `tracto\runtime\orchestrator\orchestrator.exe`, `.env`, `.env.example`
- [ ] `tracto\runtime\desktop\Tracto.Desktop.Host.exe`
- [ ] `tracto\runtime\browser\TractoRuntime.Browser.Host.exe`, `appsettings.json`, `.playwright\`
- [ ] `tracto\runtime\terminal\Tracto.TerminalRuntime.Host.exe`, `appsettings.json`
- [ ] `tracto\runtime\designer\Tracto.Designer.App.exe`
- [ ] Every Go service compiles: `go build -o /dev/null ./...` in each, and has a tab in `tab.ps1` and `start.sh`
- [ ] `tracto\orchestrator-ui\package.json`, `server.js`, `public\`
- [ ] `tracto\docker-compose.yml` has `POSTGRES_PASSWORD: Admin@123` and `name: tracto-kit`
- [ ] `setup.sh`, `start.sh`, `tracto\scripts\tab.ps1`, `demo-tools\` present; `bash -n setup.sh && bash -n start.sh` passes
- [ ] `README.md`, `GETTING-STARTED.md`, `tracto\docs\designer.md`, `tracto\CLAUDE.md`, `.claude\skills\`
- [ ] Both `.env` files have `DATABASE_URL` set and `CREDENTIAL_MASTER_KEY=` / `TRACTO_SECRET_KEY=` **empty**
- [ ] No `node_modules`, `setup.log` or test output
- [ ] Setup and one job per runtime pass on a clean copy with a new database (Step 4)

## 8. Known issues

- **Antivirus.** A freshly built `.exe` can be blocked or removed by antivirus software. The source
  setup runs the Go services with `go run .` for this reason, and the kit runs every service that
  way. If a kit program vanishes or will not start, check the antivirus quarantine
  and add an exclusion for the kit folder.
- **.NET Desktop Runtime.** The programs need the .NET 10 Desktop Runtime for x64
  (`https://aka.ms/dotnet/10.0/windowsdesktop-runtime-win-x64.exe`). The plain .NET Runtime, the
  ASP.NET Core Runtime, the SDK and the x86 or Arm64 installers are not enough; the Designer and
  the desktop runtime will not start.
- **Chromium download.** The first start of the browser runtime needs internet access.
- **Not confirmed:** which branch the checkout `H:\Neelitech\Slim_RPA` was on when the final .NET
  programs were published from it on 2026-12-09 (the source had already been deleted from the
  worktree, so that build used the main checkout). The Orchestrator was built from the worktree
  (`general`, commit `0c496bf`). `start.sh` itself was not run end to end in the tests; each
  `tab.ps1` command was run by hand.
