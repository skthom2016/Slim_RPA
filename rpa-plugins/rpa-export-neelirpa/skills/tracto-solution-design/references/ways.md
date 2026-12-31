# Ways to do what is missing, and ways to connect

Created: 2026-12-31 | Last updated: 2026-12-31

Offer the ways that fit the case, not all of them. These are the usual ones; propose others when
they fit better (a file the other system exports on a schedule, a vendor's import folder, an
official client library, a message queue).

## Ways to do it

| Way | Fits when | Needs | What can go wrong |
|---|---|---|---|
| **An existing service and call** | `services.md` lists a call that does it | The service running; its settings | The reply holds lists the script cannot read; the call's folder restriction does not cover the files |
| **A new call in an existing service** | The ability belongs to what a service already does (another row operation, another mail operation) | Repository source, tests | A change that breaks the service's other callers |
| **A new service** | No service is about this subject | A port, settings, somewhere to run it | One more program to keep running |
| **A browser profile already signed in** | The system has a web page and keeps its users signed in | A person signs the profile in once on the browser worker (`tracto-browser-rpa`, `references/credentials.md`) | The sign-in expires; one run at a time per profile; the page changes |
| **An application already open and signed in** | A Windows program without an API, signed in by a person or at logon | An unlocked session on the desktop worker; the window left open (`app.launch` with `attachIfRunning`, `navigate`, `window.wait`) | It is closed after a restart or times out; the script cannot read the window; a person using the machine takes the keyboard |
| **A command-line tool** | The vendor or the system ships one, and one or two commands do the job | The tool on the terminal worker; a shell the worker allows (`tracto-terminal-rpa`) | It asks a question and there is no input; its output is one text; another version behaves differently |
| **A step left to a person** | Approval, a CAPTCHA, a code on a phone, a rare case not worth building | A place where the script writes what is left to do (a sheet, a report, a mail) | There is no action that pauses a run and waits for a person: the script ends before the step, and another run does the rest afterwards |

Also possible: an `http.post` or `http.get` straight to the system, when its API accepts a sign-in in
the address or body and answers with flat JSON (`building-a-service.md`, "What an http step can
do"). Then no service is needed.

A recommendation normally prefers, in this order: a call that exists, an API (service or direct)
over the screen, a web page over a Windows window, and a person for what cannot be checked
afterwards.

## Ways to connect

| Way | Fits when | Needs | What can go wrong |
|---|---|---|---|
| **A login from an Orchestrator group** | A user name and password | Secrets and a group; its number. `${env:GP100_NAME}` in the step | The group does not list the script; the system also asks for a second factor |
| **A one-time code** | A second factor from an authenticator app | A `totp` secret behind a group variable, which then gives the current code | The key was not saved when the app was set up; a code by SMS or mail is not this |
| **A signed-in session** | Single sign-on, or a second factor a person must give | A browser profile, an application left open, or a sign-in the service keeps (sheet-service `login` for Microsoft, a code entered once on any device) | It expires and only a person can renew it |
| **An application's key or secret** | The system issues credentials to programs (an API key, client id and secret, a service-account file, an application password) | An administrator creates it and grants permissions; keep it as a secret in a group, or in the service's settings | It expires; it has more rights than the job needs |
| **The Windows user of the worker** | The system trusts the Windows account: a file share, integrated database sign-in, a locally signed-in program | The worker or service started as an account with those rights. Not run | It works for the developer and not for the worker's account |

Where a credential is kept:

| Kept in | How it reaches the system | Use for |
|---|---|---|
| Orchestrator group | The script sends it: typed, filled, or in the body of an `http.post` | Values that differ per script, site or customer; several accounts |
| The service's own settings (`.env` or the machine's environment) | The script never sees it | One account the service always uses; key files and tokens the service renews |

A script cannot read a service's settings, and a service cannot read a group. A call that needs a
group value gets it in its request body.

## Putting the question

> Sending the approval mail has no Tracto action.
>
> 1. **`integration-service`, `POST /mail/send`** (recommended: the call exists and needs no screen;
>    needs a mailbox with an application password, or an application registration for Microsoft 365).
> 2. The webmail page in a signed-in browser profile (needs a person to sign in again when it expires).
> 3. The mail program open on the desktop worker (keystrokes only; the script cannot check that it
>    was sent).
> 4. A person sends it from the report the script writes.

Then, once the way is chosen, ask for what it needs: which mailbox, which group number. Ask for
names and numbers, never for the password itself.
