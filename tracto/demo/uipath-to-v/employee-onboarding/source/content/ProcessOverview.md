# 👔 EmployeeOnboarding — UI-Based Employee Onboarding

**EmployeeOnboarding** is a UiPath UI-automation demo: the robot reads new-employee details
from Excel, generates their company credentials, creates their IT folder structure, then
**opens a local HR Onboarding Portal in Microsoft Edge and fills the form live** — typing
fields, selecting the department, ticking equipment checkboxes, clicking Submit, and reading
the portal's confirmation back. Every onboarding is appended to an Excel report.

Fully offline and repeatable — the "portal" is a local HTML page (`portal\HRPortal.html`), so
no internet, no accounts, and no external systems are needed. Only prerequisite: the **UiPath
extension for Edge** (already installed and configured on this machine).

---

## 🔄 Process Overview (reference)

1. `Main.xaml` reads the new-employee list from `Data\Employees.xlsx`
   (columns: Employee Name, Employee ID, Department).
2. For each employee it generates credentials — company email
   `firstname.lastname@globalcorp.com` and temp password `Wel@<EmployeeID>` — and creates the
   IT folder structure `Data\Onboarded\<ID>_<Name>\` with `Documents` and `Payroll` subfolders.
3. `OnboardEmployee.xaml` opens the local **HR Onboarding Portal** in Edge and fills the form
   via UI automation: types Name, ID, Email and Password, selects the Department from the
   dropdown, ticks the Laptop and Access Card checkboxes, and clicks **Submit Onboarding**.
4. The robot reads the portal's confirmation banner
   (`SUCCESS: Onboarding request submitted for <name> (<id>) - <dept> - <email> - equipment: …`)
   and verifies the submission was accepted.
5. `AppendChecklist.xaml` appends one onboarding row per employee to
   `Reports\OnboardingReport.xlsx` (credentials + portal confirmation + status).

---

## 🧭 Pipeline

```
Data\Employees.xlsx  (Employee Name | Employee ID | Department)
      │
      ▼  Main.xaml  (per employee)
├─ generate email + temp password
├─ create Data\Onboarded\<ID>_<Name>\{Documents, Payroll}
├─ OnboardEmployee.xaml
│     1. Open Browser (Edge) → portal\HRPortal.html
│     2. Type Into: name, ID, email, password
│     3. Select Item: department dropdown
│     4. Click: Laptop ✔  Access Card ✔  Submit
│     5. Get Text: portal confirmation banner
├─ AppendChecklist.xaml → Reports\OnboardingReport.xlsx (1 row / employee)
└─ log result
```

---

## 🧩 Components

| File / Folder | Role |
|---|---|
| `Main.xaml` | Orchestrator — reads employees, credentials, folders, loop, report |
| `OnboardEmployee.xaml` | UI automation — opens the portal in Edge and fills the form |
| `AppendChecklist.xaml` | Appends one onboarding row to the Excel report |
| `portal\HRPortal.html` | The local HR Onboarding Portal (target of the UI automation) |
| `Data\Employees.xlsx` | 📥 input — add rows here to onboard more employees |
| `Data\Onboarded\<ID>_<Name>\` | 📤 per-employee IT folders (Documents, Payroll) |
| `Reports\OnboardingReport.xlsx` | 📊 onboarding report (name, ID, dept, email, password, confirmation, status) |

---

## ▶️ How to run

**Option A — Studio (recommended for demos):**
1. Open `D:\EmployeeOnboardingDemo` in UiPath Studio.
2. Open `Main.xaml` and press **Run (F5)**.
3. **Watch Edge**: the portal opens and the robot fills and submits the form per employee.
4. Check `Reports\OnboardingReport.xlsx` and `Data\Onboarded\`.

**Option B — Command line (headless publish + run):**
```bat
:: 1. compile + publish (validates the project)
"C:\Users\robot\AppData\Local\Programs\UiPathPlatform\Studio\<version>\UiPath.Studio.CommandLine.exe" ^
  publish -p "D:\EmployeeOnboardingDemo\project.json" -g Custom -f "D:\EmployeeOnboardingDemo\.publish"

:: 2. run the package
"C:\Users\robot\AppData\Local\Programs\UiPathPlatform\Robot\<version>\UiRobot.exe" ^
  execute --file "D:\EmployeeOnboardingDemo\.publish\EmployeeOnboarding.1.0.4.nupkg"
```

**To onboard new employees:** add rows to `Data\Employees.xlsx`
(Department must be one of: Finance, IT, HR, Operations, Sales) and re-run.
Close Edge before re-running for the cleanest demo.

---

## 💡 Notes

- The robot **interacts with the real browser UI** (typing, clicking, selecting) — not APIs —
  which is the point of the demo: it showcases selectors, Type Into, Select Item, Click and
  Get Text on web controls.
- Form fields are located by stable `id` attributes (`empName`, `dept`, `btnSubmit`, …) —
  the most robust selector strategy.
- One-time machine setup already done: UiPath Browser Automation extension for Edge +
  Developer Mode + "Allow access to file URLs" (needed because the portal is a local file).
- Setup details & troubleshooting: see `readme.md`.
