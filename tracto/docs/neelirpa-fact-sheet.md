# NeeliRPA fact sheet

Created: 2026-12-02 | Last updated: 2026-12-04

Automate repetitive work on websites and desktop programs, from one place, without sharing passwords.

## The problem

Teams spend hours every day on work that follows the same steps: signing in to websites, downloading documents, typing data into forms, copying figures between spreadsheets and programs. It is slow, mistakes creep in, and passwords get shared between people with no record of who used them.

## What NeeliRPA does

NeeliRPA uses software robots to do this work. A robot works on websites and in Windows programs the way a person would, but faster and without mistakes. Robots run when someone starts them, or automatically on a schedule. A central website shows every job: what ran, when, and with what result.

## Key benefits

- **One automation, many items.** The same automation repeats itself for every item in a list, whether that is 5 websites or 500.
- **No more shared passwords.** Passwords are locked away and given to a robot only for the job it is doing. They never appear on screen or in reports.
- **Full record.** Every job, every look at a password and every change is recorded with the person and the time.
- **Works on its own.** Daily and weekly jobs start by themselves, with nobody at the desk.
- **Works with what you already use.** Websites, Windows programs, Excel, Google Sheets, SharePoint, e-mail, SAP and other business systems.
- **Safe changes.** Every change to an automation is saved as a new version, so a change can be tried and undone.

## Key facts

| | |
|---|---|
| Product | NeeliRPA |
| Vendor | Neelitech |
| Type | Robotic process automation (software robots) |
| Automates | Websites, Windows programs, spreadsheets, e-mail and other business systems |
| How jobs start | By a person, by another system, or automatically on a schedule |
| Managed from | A website (the NeeliRPA console) |
| Where it runs | On one computer, on the client's own servers, in the client's cloud, or hosted by Neelitech |

## Features

| Feature | What it gives you |
|---|---|
| Control centre | Keeps all automations, starts them on time, holds passwords safely and records who did what |
| Console | One website to start jobs, see results, set schedules and manage passwords and users |
| Website robot | Signs in, fills forms, clicks, downloads and uploads files, and reads information from web pages |
| Desktop robot | Opens Windows programs, types, clicks, saves files and moves data between programs |
| Helper services | Small add-ons that link NeeliRPA to other systems: Excel, Google Sheets, SharePoint, e-mail, SAP, databases, file storage and online services |
| Mixed jobs | One automation can work in a website and a desktop program, passing information between them |
| Links to other software | Other systems can start a NeeliRPA job and collect its results, and robots can send data to other systems |
| Designer | An optional visual tool for building automations |

## Security

- Passwords and keys are locked with industry-standard AES-256 encryption.
- The key that unlocks them is kept apart from the stored data.
- Each automation can use only the passwords it has been given access to.
- A robot receives a password only for the job it is doing. The password is never saved on the robot's computer.
- Passwords never appear in logs, screens or reports. They show as ●●●●.
- Each person has a role that decides what they can see and change.
- A full record shows who viewed, copied, used or changed each password, and when.
- A password can be given an end date, after which it is no longer used.
- Supports the one-time codes used for two-step sign-in.

## Typical uses

- Sign in to a supplier or customer website and download invoices or statements.
- Collect attachments from a mailbox and file them by name.
- Work through a list in Excel, Google Sheets or SharePoint: repeat the same steps for every row, such as every invoice or customer, and write the result back into the sheet.
- Copy figures between a desktop program and a website.
- Run the same check on hundreds of websites every morning.

## Ways to install NeeliRPA

NeeliRPA has two kinds of parts:

- **The central parts:** the control centre, the console, the database and the helper services. They can run on one computer, on a server, in the cloud, or with Neelitech.
- **The robots:** the website robot and the desktop robot. They do the work, and they always run on the computers of the people who use NeeliRPA.

The robots contact the control centre to collect their jobs. The control centre never contacts a robot's computer, so the client does not need to open anything in its firewall.

| Option | Central parts | Robots | Helper services |
|---|---|---|---|
| 1. End user system (laptop, local PC or VM) | One Windows computer or one virtual computer, together with the robots | Same computer | Same computer |
| 2. Client's own servers (on-premise) | A server in the client's office or data centre | Users' Windows laptops and PCs | On the server, including helpers that read shared folders. A helper for files kept only on one person's PC runs on that PC |
| 3. Client's cloud | The client's cloud account, for example Azure, AWS or Google Cloud | Users' Windows laptops and PCs | Helpers for online systems (Google Sheets, SharePoint, e-mail) in the cloud. Helpers for files on a PC run on that PC |
| 4. Hosted by Neelitech (SaaS) | Run by Neelitech | Users' Windows laptops and PCs | Helpers for online systems run by Neelitech. Helpers for files on a PC run on that PC |

Good to know:

- Each robot does one job at a time. To run more jobs at once, add more computers with robots.
- While the desktop robot works, it uses the computer's keyboard, mouse and screen, so nobody can use that computer at the same time. For jobs that run alone, use a computer set aside for the robot.
- A helper in the cloud cannot open a file that sits on someone's PC. Such files need a helper on that PC, or they can be moved to SharePoint or another online store.

## Hardware needed

### Option 1: End user system (laptop, local PC or VM)

Everything runs on one computer. It suits a trial, a first process, or a single team. One website job and one desktop job can run at the same time.

| | Recommended |
|---|---|
| Operating system | Windows 11 Pro, 64-bit. Windows Server 2019 or later for a virtual computer |
| Processor | 8 cores |
| Memory (RAM) | 16 GB |
| Free disk space | 100 GB, solid-state drive (SSD) |
| Screen | 1920 x 1080, with text size at 100 % |

- Add memory for the programs the robot works in, such as Excel or SAP.
- The computer must stay signed in, with sleep and screen lock turned off while jobs run.
- On a virtual computer, keep the remote session open. A minimised or closed remote window stops the desktop robot.

### Option 2: Client's own servers

**Server** for the control centre, console, database and helper services (Windows Server or Linux):

| Number of computers running robots | Recommended |
|---|---|
| Up to 15 | 4 cores, 16 GB memory, 200 GB SSD |
| 15 to 50 | 8 cores, 32 GB memory, 500 GB SSD |
| Over 50 | Two servers. Application server: 8 cores, 16 GB memory, 200 GB SSD. Database server: 8 cores, 32 GB memory, 500 GB SSD, with a standby copy |

- Each computer can run one website robot and one desktop robot.
- Add 1 GB of memory for every 20 helper services.
- Helpers that read shared folders need permission to open those folders.
- Back up the database every day.

**User computer** (each laptop or PC that runs robots):

| | Recommended |
|---|---|
| Operating system | Windows 11 Pro, 64-bit |
| Processor | 8 cores |
| Memory (RAM) | 16 GB |
| Free disk space | 20 GB SSD, plus space for downloaded files |
| Screen | 1920 x 1080, with text size at 100 % |
| Network | Secure (HTTPS) connection to the NeeliRPA server |

The robots and any helper on the PC use 1 to 2 GB of memory on top of the user's own work.

### Option 3: Client's cloud

User computers are the same as in option 2. In the cloud, NeeliRPA can run on a single cloud server, sized as in option 2. For larger setups, it runs on a group of cloud servers. The size of the group grows with the number of helper services, because each type of job can have its own helper service.

Example with 50 separate helper services:

| | Recommended |
|---|---|
| Cloud servers | 3 servers, each 4 cores and 16 GB memory |
| Database service | 4 cores, 16 GB memory, 250 GB storage |

The setup grows by adding servers when more helper services are added.

### Option 4: Hosted by Neelitech (SaaS)

Neelitech runs the central parts. The client provides only the user computers, as in option 2, with a secure (HTTPS) connection to the NeeliRPA service.

## Next step

To see NeeliRPA run on one of your own processes, contact Neelitech for a demonstration.
