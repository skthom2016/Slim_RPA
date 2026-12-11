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

### Removing it, and recovery if sign-in breaks

Before registering the sign-in extension on a PC, make a restore point, keep a second administrator
account on the PC, and write these steps down somewhere that does not depend on the PC. If the drive
is encrypted with BitLocker, have the recovery key ready, because the safe mode route below can ask
for it.

**Normal mode.** From an administrator PowerShell in the `unlock-agent` folder:

```powershell
.\uninstall.ps1
```

It stops and removes the service, removes the extension's registry entries, and deletes the installed
files. It is safe to run more than once. The extension stops being offered the next time the lock
screen starts.

**If the unlock screen does not let you in.** The extension only adds one option to the unlock screen.
First try **Sign-in options** and use the normal password or PIN. If that does not work:

1. On the sign-in screen, hold **Shift**, click the power icon and choose **Restart**.
2. Choose **Troubleshoot**, **Advanced options**, **Startup Settings**, **Restart**.
3. Press **6** for safe mode with command prompt. Sign-in extensions are not loaded in safe mode.
4. Sign in with the second administrator account. In the command prompt that opens, delete the registry
   entries directly (services do not run in safe mode, so do not rely on the script):

```
reg delete "HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\Credential Providers\{C0A9B6F2-5D34-4E71-8A21-7F3D9E4B1C58}" /f
reg delete "HKLM\SOFTWARE\Classes\CLSID\{C0A9B6F2-5D34-4E71-8A21-7F3D9E4B1C58}" /f
shutdown /r /t 0
```

The restart returns to a normal lock screen without the extension. Run `.\uninstall.ps1` afterwards to
remove the service and the files as well.

### One locked session at a time

The unlock service looks at the session on the screen, and the sign-in extension can only unlock the
session on the screen. So the account whose password is stored (the robot account) must be the one
signed in on the screen when it locks, with its desktop runtime running in that session. If another
person's account is switched to the screen, the robot's session is in the background, the desktop
runtime reports it as locked, jobs are held, and no unlock is possible until the robot's session is on
the screen again.

## Which PCs it works on

The unlock has been proven on one PC: Windows 11 Home, 64-bit Intel/AMD, a local robot account with a
password, the screen locked with Win+L, with the display on and with it off. Everything else below is
what is expected, not what has been seen.

### What a PC must have

| Needed | Why |
|---|---|
| Windows 10 or Windows 11, 64-bit (x64) | The service reads the session lock flag, and the sign-in extension is built for 64-bit Windows. |
| A robot account that signs in with a **password** | The extension hands a password to Windows. A PIN, a fingerprint or a face cannot be used. |
| Password sign-in allowed for that account (see "Settings to check") | If Windows only offers Windows Hello or a smart card, the password path is not available. |
| The robot account is the session on the screen when it locks | The unlock only reaches the session on the screen. |
| The Desktop runtime running inside the robot account's session | It types into that session's desktop. |
| The PC never sleeps or hibernates while jobs may arrive | A sleeping PC runs nothing, including the service. Switching only the display off is fine. |
| The .NET 10 runtime installed | The service needs it. |
| The Visual C++ runtime, unless the extension is built to carry its own | The extension uses it. |
| A path from the PC to the Orchestrator, outbound only | The service and the worker poll it. Use https on any network that is not a private test network. |
| Administrator rights once, to install | The service and the extension are installed system-wide. |

### Settings to check on each PC

- **Sign-in options.** In Windows 11, Settings, Accounts, Sign-in options: turn off "For improved
  security, only allow Windows Hello sign-in for Microsoft accounts". The robot account may have a PIN
  as well, as long as the password is still accepted on the lock screen. A local account is the
  simplest choice; a Microsoft account works only if its password sign-in is allowed.
- **Group Policy** (Pro, Enterprise, Education and domain PCs), under Computer Configuration, Administrative
  Templates, System, Logon: "Exclude credential providers" must not list the Tracto extension, and no
  policy may remove the password option for the robot account (for example one that requires Windows
  Hello or a smart card for sign-in).
- **Smart card required.** The robot account must not be set to "Smart card is required for interactive
  logon".
- **Fast user switching.** It may be on or off, but the robot's session must be the one on the screen.
  Keep other people's accounts signed out on the PC, or sign out of them first.
- **Power plan.** Sleep and hibernate set to never while plugged in. Display timeout may stay.
- **Application control.** If the PC uses Windows Defender Application Control, AppLocker, Smart App
  Control or an endpoint security product that blocks unsigned code, allow the extension and the
  service. Sign both files with the company's code-signing certificate so the allowance is a rule on
  the signer and not on a file.
- **Domain PCs.** Write the account as `DOMAIN\name`. The PC must reach a domain controller, or hold
  cached credentials for the account, when it unlocks. Some domains limit where an account may sign
  in: the robot account must be allowed on that PC.

### PCs it does not support

- **Windows 7, 8, and 32-bit Windows.** The lock flag works differently, or the build does not apply.
- **Windows on ARM.** The extension is built for x64. LogonUI on an ARM PC is an ARM process and cannot
  load it; an ARM build of the extension would be needed.
- **PCs that only allow Windows Hello, fingerprint, face, security keys or smart cards to sign in**, with
  no password option for the robot account. The extension has nothing to hand Windows.
- **PCs where policy blocks the extension** (the sign-in provider is excluded, or unsigned code may not
  load into the lock screen) until the policy allows it.
- **A PC that is asleep, hibernating, or has its lid closed with no external display** and a plan that
  sleeps on lid close. Nothing runs.
- **A PC on which a person uses the screen as another user** while jobs are due. The robot's session
  is in the background and cannot be unlocked.
- **Remote Desktop sessions as the lock target.** Not tried. A disconnected Remote Desktop session is
  reported as disconnected, and jobs wait for it to be reconnected.

### What to test before saying a kind of PC is supported

Run each of these on one PC of each kind (Home, Pro, domain-joined, laptop, Windows 10, Windows 11)
before the unlock is relied on there. Each step names what to watch.

1. Install the service and the extension. The service log and the extension log appear in
   `C:\ProgramData\Tracto`.
2. Lock with Win+L and check the worker shows the session as locked in the Orchestrator within a few
   seconds.
3. Schedule a desktop job for a minute or two ahead. It must be held while locked, the unlock request must
   go Open, Sent, Succeeded, and the job must run after the wait after unlock.
4. Repeat with the display off, and with a lock caused by the screen saver or the sign-in timeout and
   not Win+L.
5. Repeat after a restart, with the robot signed in and the Desktop runtime started again.
6. Give a wrong password once. The request must fail with a message, the failure count must go up, and
   after the allowed number of failures the attempts must stop until the count is reset. Then correct
   the password, reset the count, and check the unlock works again.
7. Stop the service while locked. The job must keep waiting and then fail with a clear message after the
   wait limit, not run.
8. On a domain PC, repeat steps 3 and 5 with a domain account, once with the domain controller
   reachable and once with the PC off the network.
9. Uninstall with `uninstall.ps1` and confirm the lock screen is back to normal.

A kind of PC is supported when every step has passed on it. A step that fails is noted here with the
setting that fixed it.

### Proven, and still to prove

Proven on a Windows 11 Home PC with a local robot account:

- Windows loads the extension on the lock screen at the moment the screen locks, and asks it to serve
  the sign-in type (not only the unlock type) when more than one user is signed in. The extension
  serves both.
- The sign-in with a local account is accepted, with the display on and with it off, after Win+L.
- A job waits while the screen is locked, the unlock request goes through, and the job runs.

Still to prove:

- A domain account, with and without the domain controller reachable.
- A lock caused by the screen saver or the sign-in timeout, and the unlock after a restart.
- Other kinds of PC and Windows versions, using the test list above.

## Order of work

1. **Lock status.** Done.
2. **Orchestrator side.** Done.
3. **Unlock service and sign-in extension.** Done, and proven on one PC (see above).
4. **Installer and documentation.** Done; the other kinds of PC are tested with the list above.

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
