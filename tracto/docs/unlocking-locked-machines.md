# Unlocking a locked machine for desktop jobs

Created: 2026-12-09 | Last updated: 2026-12-10

Status: built and tested except the unlock on a real lock screen, which is still to be proven on a virtual machine (see "What is built").

## The problem

The Desktop Runtime drives an application by sending real keys and mouse clicks to the window in
front. That needs an unlocked, signed-in session. When Windows locks, the lock screen runs on a
separate protected desktop. A normal program in the user's session cannot send input to it, so a
desktop job that runs on a locked machine either does nothing or types into the wrong place, and the
run can still report `SUCCEEDED`.

What keeps working on a locked machine, because it does not send keys to a focused window:

- the Browser Runtime (Playwright);
- the Terminal Runtime;
- desktop steps that only call HTTP, read files or read the clipboard;
- applications driven through their own interface (SAP GUI Scripting, Office automation, an API).

Everything else needs the session unlocked. Two cases must be told apart:

| State | Worker running? | Fix |
|---|---|---|
| **Locked** (signed in, then locked by Win+L, a timeout or a screen saver) | Yes | Unlock the session |
| **Signed out or restarted** | No | Auto sign-in (out of scope here) |

## Order of preference

1. Stop the machine from locking where that is allowed: no screen-saver lock, no inactivity lock,
   no sleep on power.
2. Use an interface that does not need the screen (browser, terminal, SAP GUI Scripting, COM or an
   API) wherever the application has one.
3. Unlock the session automatically when a desktop job needs it. This document designs that part.

## Architecture diagram

Letters in circles are the components. Numbers in circles are the steps of one unlock, in order.

```
   (A)  ORCHESTRATOR
 +-------------------------------------------------+
 |  job queue        worker status (locked/unlocked)|
 |  robot password (secret)        audit log        |
 +------------------------+------------------------+
                          |
                          |   (1) a desktop job is waiting for a locked worker
                          |   (2) unlock request, tied to that job
                          |   (3) robot password, encrypted for this request
                          |
                          |   HTTPS. The PC calls out; it opens no port.
                          |
 ========================= ROBOT PC (Windows) ===========================
                          |
                          v
   (B)  UNLOCK SERVICE   (Windows service, runs as SYSTEM)
 +-------------------------------------------------+
 |  reports locked / unlocked to (A)                |
 |  decrypts the password in memory, then wipes it  |
 +------------------------+------------------------+
                          |
                          |   (4) local pipe, only SYSTEM can open it
                          v
   (C)  SIGN-IN EXTENSION   (loaded by the Windows lock screen)
 +-------------------------------------------------+
 |  hands the robot user and password to Windows    |
 +------------------------+------------------------+
                          |
                          |   (5) Windows unlocks the session
                          v
   (D)  DESKTOP RUNTIME   (runs in the robot user's session)
 +-------------------------------------------------+
 |  (7) the job runs: SAP or any other application  |
 +-------------------------------------------------+

   (6) back at (B): the service checks the session is unlocked and tells (A),
       which then releases the job to (D).
```

| Circle | What it is |
|---|---|
| (A) | Orchestrator: holds the queue, the worker status, the robot password and the audit log |
| (B) | Unlock service: the only part that talks to the Orchestrator about unlocking |
| (C) | Sign-in extension: the only part that gives the password to Windows |
| (D) | Desktop Runtime: does the real work once the screen is unlocked |
| (1) to (7) | The order of one unlock, from a waiting job to the job running |

The password moves only from (A) to (B) to (C) to Windows, always in memory and never written to disk.

## Design

Two small components are installed on the PC, plus changes in the Orchestrator.

### On the PC

**Unlock service.** A Windows service running as SYSTEM.

- Reports whether the session is locked or unlocked to the Orchestrator.
- Opens no listening port. It only calls out to the Orchestrator, with the worker's token over TLS.
- On request, obtains the robot password, passes it to the sign-in extension and wipes it from memory.
- Checks that the session is unlocked afterwards and reports the result.

**Sign-in extension (credential provider).** A small component loaded by the Windows lock screen.
It is the supported way to submit credentials to that screen.

- Accepts an unlock request only from the unlock service, over a pipe that only SYSTEM can open.
- Submits the robot account's username and password to Windows and nothing else.

### In the Orchestrator

- **Lock status.** Each worker reports `locked` or `unlocked` with its heartbeat. The Workers page
  shows it.
- **Robot password.** Stored as a secret, sealed with `CREDENTIAL_MASTER_KEY`, and linked to a
  worker. It is never written to the PC.
- **Automatic unlock.** Before a desktop job is handed to a locked worker, the Orchestrator asks that
  worker's service to unlock. The script needs no unlock step. A main job can also request it
  explicitly with an HTTP call (`ensure unlocked`), then queue the child job that drives the
  application.
- **Permission.** A separate permission, "Unlock machines", controls who may set or change the robot
  password.
- **Audit.** Every unlock attempt is recorded with the time, worker, job and result.

### Flow

1. A desktop job is queued for a worker that reports `locked`.
2. The Orchestrator sends the worker's service an unlock request tied to that job.
3. The service receives the password encrypted to a key it generated for this request, decrypts it in
   memory and hands it to the sign-in extension.
4. Windows unlocks. The service confirms `unlocked` and the Orchestrator releases the job.
5. If the unlock fails, the job fails with a clear message. Nothing is typed into the lock screen.

## Security

- **Dedicated robot account.** Use a separate local, non-administrator Windows account for the
  robot. Do not store a personal account's password.
- **No password on the PC.** The password is held only in the Orchestrator and delivered encrypted for
  one request. It is masked in every log and output.
- **Strict conditions for an unlock.** The service unlocks only when the session is actually locked,
  the request belongs to a queued job for that worker, and the request is signed by the Orchestrator
  and has not expired.
- **Lockout protection.** After two or three failed attempts the service stops and raises an alert, so
  the account is not locked out by repeated wrong passwords.
- **Hardening.** Signed binaries, install and uninstall by an administrator only, configuration
  readable by SYSTEM only, the pipe between service and sign-in extension restricted to SYSTEM.
- **Audit trail.** Unlock attempts are logged centrally, not only on the PC.

Limits that remain: anyone with administrator rights or physical access to the PC can still get into
that session. This design prevents remote misuse and keeps the password off the machine; it does not
defend against a person sitting at it.

## Conditions and limits

- **Sleep.** A sleeping PC is not woken by an unlock request. Set the PC to never sleep on power, and
  review "sleep on lid close" for laptops.
- **Restart and sign-out.** No worker runs, so no unlock is possible. This needs auto sign-in, which
  is a separate piece of work.
- **PIN.** A Windows PIN cannot be submitted this way. The robot account uses a password.
- **Risk of a faulty sign-in extension.** A defective credential provider can block sign-in on that PC.
  Build and test it on a virtual machine or a spare PC first, never a working machine, and keep a
  recovery route (safe mode).

## What is built

| Part | State |
|---|---|
| Worker reports its session state (locked, unlocked, disconnected, no desktop) with every job pull | Built and tested |
| Orchestrator stores it, shows it on the Workers tab, and holds desktop jobs for a locked worker | Built and tested |
| Unlock requests, per-worker settings, failure limit and block, reset, permission "Unlock machines", audit events, run timeline entries | Built and tested |
| Unlock service (`unlock-agent/src/Tracto.UnlockAgent`): reports the console session state, polls, opens the sealed password, hands it over, reports the result | Built and tested; opens a reply sealed by the Orchestrator's own code |
| Local pipe between the service and the extension (SYSTEM only) | Built and tested |
| Sign-in extension (`unlock-agent/signin-extension`) | Builds; its message reading is tested; **not yet tried on a real lock screen** |
| Install and uninstall scripts (`unlock-agent/install.ps1`, `uninstall.ps1`) | Written and checked for syntax; **not yet run on a machine** |

### Detecting a locked session

On Windows 10 and 11 the lock screen picture runs inside the user's own session, on the normal
desktop. The input desktop is refused to a program only for the moments the PIN box is up, so
that test alone misses most of a lock. Windows' own session information (the session lock flag)
reports the lock for the whole time. Two things use it:

- the desktop worker, which sends its session state with every job pull;
- the unlock service, which reports it separately.

The Orchestrator keeps the two reports apart and holds desktop jobs when either says locked. It also
keeps a history of each change of state (who reported it and when) to show what the machine did.

Verified on a Windows 11 PC on 2026-12-10: a run-once schedule that fired at 12:11 while the screen
was locked (12:10:31 to 12:12:39) was held in the queue, handed to the worker 5 seconds after the
unlock, and ran to success.

### Settings per worker

On the Workers tab a desktop worker has an **Unlock...** button. It holds:

- **Unlock this machine when it is locked**: the switch. Off by default.
- **Windows account**: the robot account. A local account is written as `name`; a domain account as `DOMAIN\name`.
- **Secret that holds its password**: the name of a text secret. The password is never shown.
- **Wait after unlock (seconds)**: after the screen is unlocked, a waiting desktop job is held for this
  long so the desktop can settle (0 to 120, default 5). It applies even when automatic unlocking is off.
  0 starts the job at once.
- **Wait limit**: how long a waiting job may wait for the unlock (30 to 900 seconds, default 120).
- **Failed unlocks allowed**: 1 to 5, default 3. After that the attempts stop and the waiting job fails
  with a message, until **Reset failures** is used.

Changing these needs the permission "Unlock machines" (Administrator and Credential admin roles).

### Installing on a PC

1. Publish the service: `dotnet publish unlock-agent/src/Tracto.UnlockAgent -c Release -r win-x64 --self-contained false -o unlock-agent/service`.
2. Build the extension when it is wanted: `unlock-agent/signin-extension/build.bat`.
3. From an administrator PowerShell in `unlock-agent`:
   `.\install.ps1 -OrchestratorUrl https://orchestrator -WorkerId <the desktop worker's id>`.
   Add `-RegisterSignInExtension` to let it unlock the screen. Without it the service only reports the
   lock state.
4. On the Workers tab, open **Unlock...** for that worker, give it the account and the secret, and
   turn it on.

`.\uninstall.ps1` removes both. If sign-in ever fails because of the extension, start Windows in safe
mode and run it, or delete the registry key
`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\Credential Providers\{C0A9B6F2-5D34-4E71-8A21-7F3D9E4B1C58}`.

### Still to prove on a virtual machine

- That the lock screen loads the extension while the screen is locked, so credentials can arrive
  without anyone touching the keyboard. If Windows only loads it after the lock screen picture is
  dismissed, one extra step is needed before the unlock.
- That the packed sign-in is accepted for a local account and for a domain account.
- That the unlock works after the screen saver lock, a timeout lock and Win+L.

## Order of work

1. **Lock status.** Done.
2. **Orchestrator side.** Done.
3. **Unlock service and sign-in extension.** Built; the extension is to be proven on a virtual machine.
4. **Installer and documentation.** Scripts and this document are written; the scripts are to be run
   on the virtual machine as part of the same test.

## Optional method, not recommended: the service types the password into the lock screen

Instead of a sign-in extension, the unlock service starts a helper process attached to the Windows
sign-in desktop and sends the password to the lock screen as keystrokes, as a person would.

It looks simpler because there is only one component and no extension to load into the lock screen.
It is not recommended for these reasons:

- **The password travels as keystrokes.** Every character is turned into an input event that other
  software on that desktop can observe or intercept. The extension passes the credential to Windows
  directly and never as typed input.
- **It is fragile.** It depends on which field has focus, the lock screen layout, the keyboard layout
  and language, timing, and Windows updates that change the sign-in screen. A wrong focus can type
  the password somewhere else, and a failed attempt counts towards an account lockout.
- **It is hard to verify.** There is no clear success signal until the screen disappears, so the
  service must guess when to stop and retry, and each retry risks more failed sign-ins.
- **It uses an unsupported way of reaching the sign-in screen.** Both methods need SYSTEM-level code.
  The difference is what that code does. The recommended method uses an interface Windows documents
  for exactly this purpose: the extension hands the credential to Windows. This method has a SYSTEM
  process attach itself to the sign-in desktop and inject input, which Windows does not document as
  a way to sign in. Windows updates can change it, and security software may block or flag it.
- **It has no PIN support and no clean way to separate users.** Only a plain password can be typed,
  and the helper cannot easily tell which account the screen is showing.

If this method is ever used, keep it to a test machine, make sure the robot account is dedicated and
has no other access, and treat it as temporary until a sign-in extension replaces it.
