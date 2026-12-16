# Automating SAP with Tracto

Created: 2026-12-14 | Last updated: 2026-12-16

A guide for building SAP processes with Tracto for a client. Every client's SAP is different (its
system, users, transactions, tables, fields and values), so this guide describes how the work is
done and what to agree with the client, not one fixed process. The worked example is
`invoice-list-export.md` in this folder.

For writing the scripts themselves, Claude Code uses the `tracto-sap-rpa` skill
(`.claude/skills/tracto-sap-rpa/`), together with the desktop, browser and terminal skills.

## Ways to work with SAP

| Method | What it is | Needs from the client | Works with the screen locked | Strength | Weakness | Tried in Tracto |
|---|---|---|---|---|---|---|
| Keyboard driving of SAP GUI | The Desktop runtime types and presses keys in SAP GUI for Windows, as a person does | SAP GUI on the robot PC, a robot user | No; the screen must be unlocked (the Orchestrator can unlock it) | No change on the SAP side | Depends on timing, layout, theme and language; cannot read the screen | Yes |
| SAP GUI Scripting | A program uses SAP GUI's own scripting interface to read and set fields and press buttons by id | Scripting allowed on the SAP server and in SAP GUI on the robot PC | Yes | Reads values and the status bar, knows when a screen is ready | Often switched off for security | No |
| RFC, BAPI or OData | A service calls SAP functions or APIs directly, without the GUI | A technical user, network access, approval | Yes | Fast and exact | Needs the SAP team's work and approval | No |
| Fiori or SAP GUI for HTML | The Browser runtime works in the SAP web interface | The apps in Fiori, a launchpad URL | Yes | Browser can wait for and read elements | Only for apps the client has in Fiori | No |
| Background export | SAP writes a file on a schedule; Tracto reads the file | An SAP background job and a shared folder | Yes | No GUI at all | Needs the SAP team | No |

Keyboard driving is the fallback that every client allows, and it is the only method proven so far.
Ask early whether one of the others is allowed: each removes most of the fragility.

## Questions for the client

System and access

1. Which SAP system (the entry name in SAP Logon), which client number, which logon language?
2. A dedicated robot user, with only the authorisations the process needs. Is its password set to not expire, or how is it renewed?
3. Does the robot user see any popup at logon (system messages, multiple logon, password change)?
4. Which SAP GUI version and theme will the robot PC have?

Process

5. Which transactions (T-codes) does the process use, in which order, and with which selection values?
6. Is `SE16N` (table display) allowed for the robot user in production? If not, which transaction or report gives the same list (for billing documents, for example, `VF05` or `VF03`)?
7. Which rows are in scope (for example billing type `F2` only, certain sales organisations or company codes, a date range)?
8. How many rows at most? (SE16N cuts off at the Max. Number of Hits.)
9. Where may files be written, and in which format?

Other methods

10. May SAP GUI Scripting be used? May the robot call RFC/BAPI or OData services? Is the process available in Fiori?

## Robot PC setup for SAP

- SAP GUI for Windows installed; the client's system entry added to SAP Logon and selected once by hand (Alt+L logs on to the selected entry).
- The robot user's password in an Orchestrator secret; `SAP_USERNAME`, `SAP_PASSWORD` (pointing to the secret), `SAP_CLIENT` and `SAPLOGON_PATH` (the full path of `saplogon.exe` on the robot PC, which differs from PC to PC) as variables of a group that lists the script.
- A SAP GUI security rule allowing writes to the export folder, so no "allow file access" prompt appears at run time.
- One logon language and one theme on every robot PC, because labels and window titles depend on them.
- Screen lock handling as in `../unlocking-locked-machines.md`, because keyboard driving needs an unlocked screen.

## How an SAP process is usually built

1. **Main job:** log on, open the list (a table or a report) with the selection values from `params`, export it to a fixed path, log off (`/nex`).
2. **One child job per row:** sheet-service runs a child for each row of the exported file and writes `Done` or `Failed` and a message back into the row. The child logs on (or uses `/n` in an open session), works on one document number given as a parameter, and ends.
3. **Results** go into the row or into a folder per document.

## Which keys hold on every SAP system

Standard in SAP GUI for Windows:

| Key | Meaning |
|---|---|
| F8 | Execute |
| Ctrl+/ | Cursor to the command field |
| `/n<T-code>` | End the open transaction and start another |
| `/nex` | Log off and close every session without asking; unsaved data is lost (`/nend` asks first) |
| F3 / F12 | Back / Cancel |
| Shift+F10 | Context menu of the focused element, including the ALV grid |

Depend on the language, the screen or the PC's setup, so they are checked on each client's system:

| Key in the worked example | Why it can change | What to do |
|---|---|---|
| `s`, `s` in the grid's cell menu (Set Filter..., Spreadsheet...) | The letter comes from the English label; some systems hide or grey out Set Filter (SAP knowledge-base articles 3624495, 3757046) | Fix the robot user's logon language, or pass the letters as parameters |
| Alt+A / Alt+D in SAP GUI Security | English labels; the prompt does not appear once a security rule exists | Set a rule for the export folder on the robot PC and drop these steps |
| Alt+L in SAP Logon | English label | Same SAP GUI language on every robot PC |
| Five Tabs and one Right into the grid | Layout, theme, display variant, column order | Count once on the client's screen |
| Esc | Acts as Back and leaves the screen | Never used |

SAP notes that the key for the same function can differ from screen to screen, so every key in the
second table is confirmed on the client's system before a script goes live.

## Known traps

- Max. Number of Hits in SE16N (500 by default) cuts off a larger table without warning.
- The Number of Hits shown after a grid filter is still the number read, not the number filtered.
- Document numbers with leading zeros must stay text in the exported file.
- Dates and numbers follow the user's settings.
- SAP logs an idle user off; each run logs on at its start.
- Exported file names that already exist raise a "replace?" prompt.
- SE16N has a **Maintain Entries** checkbox; never press keys on that screen without knowing where the cursor is.
- Esc in SAP means Back: it leaves the screen, not only the popup.
- Every local file SAP writes or opens raises a **SAP GUI Security** prompt until a rule allows the folder in the SAP GUI options of the robot PC.

## What is verified

See the `tracto-sap-rpa` skill, section "Verified and not verified", which is kept up to date with
this folder. In short: logon through SAP Logon with group variables, starting a T-code, SE16N to the
result list, filtering the result grid and exporting it to `.xlsx` by keyboard are verified, end to
end, by the worked example running to `SUCCEEDED` on the Desktop Runtime. Selection values on
the SE16N selection screen, and every method other than keyboard driving, are not verified.

## Documents in this folder

| File | What it holds |
|---|---|
| `README.md` | This guide |
| `invoice-list-export.md` | Worked example: list the F2 invoices from table VBRK and export them, then download each invoice's documents |
