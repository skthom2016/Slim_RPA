---
name: tracto-solution-design
description: Use before writing a Tracto (NeeliRPA) solution from a new requirement or from an existing automation, and whenever something in it has no Tracto action (sending or reading mail, calling a system that needs headers or a token, a database, a PDF, a file transfer, a calculation or lookup too hard for a script, a sign-in of a kind not covered) or a new feature is asked that the platform does not have. Covers choosing the design (straight segments, inline flow, segment loop, main job with child jobs), finding the ways to do what is missing and asking the developer which to use, choosing how to connect and sign in, and, when a Go service is chosen, extending one or creating one, testing it and calling it from the script with http.post or http.get. Lists the Go services of the NeeliRPA repository and their calls. The script itself is written with the tracto-desktop-rpa, tracto-browser-rpa, tracto-terminal-rpa and tracto-sap-rpa skills. Not for publishing or running.
---

# Tracto solution design

Created: 2026-12-31 | Last updated: 2026-12-31

This skill decides **how** a job is built. The four Tracto skills decide how each part is written:

| Part | Skill |
|---|---|
| Windows applications, keyboard, files | `tracto-desktop-rpa` |
| Web pages | `tracto-browser-rpa` |
| Commands and command-line tools, working out values | `tracto-terminal-rpa` |
| SAP | `tracto-sap-rpa`, with those above |

## How to work

1. List what the job has to do, one line per action, decision, repeat and system signed in to.
2. Beside each line write the Tracto action that does it, from the skills above, or `missing`.
3. Choose the design (below).
4. For each `missing` line and each sign-in, find the ways (`references/ways.md`).
5. **Ask the developer** which way to use, all questions together, and record the answers.
6. Build what was chosen. For a Go service: `references/services.md` first, then
   `references/building-a-service.md`.
7. Write the script with the four skills and validate it with their validators. A script with
   `params` uses the segmented form, also with one segment: a flat script (`targetRuntime`) cannot
   declare them.
8. Hand over (below). Do not publish or run the script unless asked.

## Choosing the design

Take the first row that fits. A developer who names a design gets that one.

| The job | Design | Described in |
|---|---|---|
| Runs once from top to bottom; stages may differ in runtime | **Straight segments** | `tracto-desktop-rpa`, "Several desktop segments in one flow"; each skill's format section |
| Decides, or repeats steps that one runtime can do for every item | **Inline flow**: `if`, `when`, a step loop (`while`) | `tracto-desktop-rpa`, `references/loops-and-conditions.md`, "Inline flow" |
| Each item needs several runtimes | **Segment loop** (`loops`); a step loop inside it for sub-items | the same file, "Segment loop" and "A loop inside a loop" |
| Each item must be its own run (own line in the Orchestrator, own retry), or Go picks which script runs | **Main job with child jobs** | the same file, "Main-child architecture" |

- A loop gets its items one per pass from a service. For a sheet that is sheet-service `/row/next`,
  which needs a status column in the sheet. Ask whether one may be added; without it, see
  `tracto-terminal-rpa`, `references/loops-and-conditions.md`, "A sheet without a status column".
- **One call for all items, or one per item.** When a service can do the whole work for every item
  with nothing for the script to do in between, one call does it all and the script needs no step
  per item: it replies with counts (`done`, `failed`). Hand out one item per call when the script
  has steps of its own for each (a screen, a page, a command), or when each item must be its own
  run or retried alone. Work of more than a few minutes is answered with `202` and followed with a
  status call, whichever it is.
- A sheet may mark what is pending by an output column ("empty means not done yet").
  `/row/next` cannot be told that: it takes a fixed list of `doneValues` and hands out every other
  row, so a filled output column would be handed out again. Either add a status column (ask), or
  read the output cell with `/cell` and `continue` when it has a value, numbering the rows as in
  "A sheet without a status column" below, or give the service a call that applies the rule.
- Values pass between steps and segments as `storeAs` outputs. A service keeps what has to outlive
  a run.
- A job that starts at a time is started by an Orchestrator schedule
  (`references/scheduling.md` in the desktop or browser skill), not by the script.

## What is missing

A line is `missing` when no action of the four skills does it. Read their `references/limits.md`
before saying so. Working out a text, number or date from values the script already has is not
missing: a terminal step does it, as do the recipes of `tracto-terminal-rpa`,
`references/recipes.md`.

**A feature that needs a protocol, a library, request headers, stored state or its own tests goes
into a Go service**, called with `http.post` or `http.get`. It is not left out, and not grown as
PowerShell inside the script. It is still asked first, because another way may be better here.

A service cannot see or drive the screen of the worker's session. What needs the screen stays with
a runtime; what no runtime can do either (reading text off a desktop window) is reported as not
built, with a proposal. A new runtime action is a change to the platform: propose it, for all
three runtimes, and do not build it unless asked.

## Asking

The developer chooses. For each missing ability, and for each system signed in to:

- Give the ways that fit this case (`references/ways.md`), each in one line with what it needs.
  The lists there are not complete: offer any other way that fits.
- Recommend one and say why.
- Use the question tool when there is one. Put all open questions in one round, one question per
  ability or system.
- **Ask once.** Record the answer and use it for every later occurrence. Ask again only when the
  chosen way turns out not to work, saying what failed.
- With nobody to answer, build what needs no choice, choose nothing silently, and report the open
  questions with the recommendations.

Record the answers in the setup notes or report that belongs to the script; when there is none,
in `<script-id>.setup.md` beside it, with `Created: <date> | Last updated: <date>` under the title:

| Need | Way | Connects with | Values needed (names only) | To start |
|---|---|---|---|---|
| Send the result mail | `integration-service` `POST /mail/send` | Application password from group 100 | `MAIL_USER`, `MAIL_PASSWORD` | `integration-service`, port 5110 |

Never write a password, key or token in the record, in the script or in the chat. For group
numbers and the checklist to hand the user, see `references/credentials.md` of the skill that
writes the step.

## Handing over

Say, besides what the four skills ask for:

- **What was created or changed**: folder, calls, settings.
- **What has to be started**: each service with its folder, port, settings in `.env` and the
  command `go run .`, on which machine, before the script runs.
- **What to set up**: group variables, a signed-in profile, a tool to install.
- **What was run and what was not.** A call tested only against a stand-in is said to be so.

## With and without the NeeliRPA repository

The Orchestrator, the runtimes, `sheet-service` and `integration-service` are not part of the
plugin. They come from the NeeliRPA repository: ask Neelitech for it, or for the addresses of
a running installation. A path that starts with `tracto/` names a file of that repository.

| Needs the NeeliRPA repository (service source) | Without it |
|---|---|
| Using, reading or extending `tracto/sheet-service` and `tracto/integration-service` | Ask the developer which services are installed, at which address, and check `GET /health` or `/healthz` only when asked to. Do not assume a call exists. When the developer does not know, recommend a new service that does the whole job, reading and writing the sheets itself, so that nothing unconfirmed is needed |
| Copying their packages (`envfile`, `guard`, `apperr`, the Orchestrator client) into a new service | Start from `references/templates/service/`, in a folder the developer names |
| Looking up what a runtime does in its source | Rely on the four skills |

Everything else in this skill applies with or without it. A new service needs Go 1.25
or newer on the machine that runs it (the template uses `os.Root`), and 1.26.0 or newer when it
handles `.xlsx` files with the current `excelize`.

## Files in this skill

- `references/ways.md`: ways to do what is missing and ways to connect: when each fits, what it
  needs, what goes wrong.
- `references/services.md`: the services and their calls, ports of daily use, and mail as a worked
  case.
- `references/building-a-service.md`: what an http step can send and read, when to add a call or
  make a service, the shape of the API, tests, running.
- `references/templates/service/`: a small service to copy, which reads and writes files in one
  folder, with tests.
