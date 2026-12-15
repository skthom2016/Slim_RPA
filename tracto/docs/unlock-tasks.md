# Unlock locked machines: task list

Created: 2026-12-10 | Last updated: 2026-12-10

Temporary working list for the work designed in `unlocking-locked-machines.md`. Delete this file
when every task is done. Mark a task `[x]` only when it is built and checked.

Branch: `general-dev`. Nothing is committed until asked.

## A. Lock status

- [x] **A1. Detect a locked session in the Desktop Runtime.** Already exists
      (`WindowsSessionStateProvider`); reused as it is.
- [x] **A2. Send the status on every job pull.** The pull request carries `sessionState`.
- [x] **A3. Store it in the Orchestrator.** Migration adds the session state, the time it was
      last reported to the worker record. (Unlock settings come with B2.)
- [x] **A4. Do not hand a desktop job to a locked worker.** The pull returns "no pending job"
      for a locked desktop worker, and the job stays queued. Browser and terminal workers are not
      affected. Go test.
- [x] **A5. Show it in the Orchestrator UI.** Workers tab: a Session column (Locked / Unlocked /
      unknown) and the time it was last reported.

## B. Unlock requests in the Orchestrator

- [x] **B1. Unlock request records.** A table of requests (worker, run, state, attempts, error,
      times). A locked desktop worker with a waiting job gets one open request at a time.
- [x] **B2. Per-worker settings.** "Unlock when locked" switch, the robot account name, the
      password secret to use, the wait limit. API to read and change them.
- [x] **B3. Service endpoints.** The unlock service polls for a request and posts the result. It
      authenticates as the worker. The password is sent encrypted to a key made for that one
      request (reuse the existing reply encryption).
- [x] **B4. Failure handling.** After the wait limit, or after the allowed number of failed
      attempts, the waiting run ends with a clear "could not unlock" state and the request stops.
      No more attempts until an administrator resets it.
- [x] **B5. Permission and audit.** New permission "Unlock machines" for the settings. Every
      request, attempt and result is written to the audit log. The run view shows an
      "Unlock machine" system step.
- [x] **B6. UI.** Worker settings form, request history, and the reset action.

## C. On the PC

- [x] **C1. Unlock service.** A Windows service (SYSTEM): reports status, polls for requests,
      decrypts the password in memory, passes it on, wipes it, checks the result and reports it.
      Calls out only, no listening port.
- [x] **C2. Local pipe.** Between the service and the sign-in extension. Access restricted to SYSTEM.
- [~] **C3. Sign-in extension (credential provider).** Native component loaded by the lock screen.
      Accepts a request only from the service and submits the robot account and password.
- [~] **C4. Installer and uninstaller.** Admin only, signed binaries, configuration readable by
      SYSTEM only, recovery notes.

## D. Verification and documents

- [x] **D1. Tests** for A4, B1 to B5 against a test Orchestrator on its own ports.
- [ ] **D2. Test on a virtual machine.** The service and the extension on a VM with a locked
      session. Not on a working PC.
- [x] **D3. Documents.** Update `unlocking-locked-machines.md` for what was built, add the worker
      settings to the Orchestrator guide, and add the "locked machine" notes to the desktop skill
      references and `GETTING-STARTED.md` where relevant.
- [ ] **D4. Delete this file.**

## Stage 1 on this PC (done)

Service installed without the sign-in extension; a scheduled desktop job fired while the screen
was locked, was held, and ran after the unlock. Found and fixed on the way: the lock was missed by
the desktop worker's own check (now also uses Windows' session flag), the service read the wrong
field offsets, and the worker list's last heartbeat was never updated.

## Stage 2 on this PC (done)

The extension, registered with the service, unlocked the real lock screen with the display on and
with it off. Found and fixed on the way: Windows loaded the extension with the sign-in scenario
(`CPUS_LOGON`), which it refused; it now serves both scenarios. Both components write logs in
`C:\ProgramData\Tracto`. The details are in `unlocking-locked-machines.md`, "How it was built, what
was found, and the values that matter". The virtual machine test (D2) and uninstall are not done.

## Cannot be finished from this PC alone

C3 and D2 need a C++ build setup and a virtual machine with a lock screen to prove the unlock.
They are written and built here if the tools are present, but only counted as done after the VM
test.
