# Questions for the client and robot PC setup

Created: 2026-12-16 | Last updated: 2026-12-16

Ask these before building an SAP process, and set the robot PC up as below.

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
- The screen lock handled: keyboard driving needs an unlocked screen, so the unlock service must be installed on the robot PC and the Orchestrator lets it sign in before a desktop job runs.

