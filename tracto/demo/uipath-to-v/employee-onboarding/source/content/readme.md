# 👔 EmployeeOnboarding — UI-Based Employee Onboarding (UiPath Demo)

UiPath UI-automation demo: reads new-employee details from Excel, generates company credentials,
creates IT folders, then **fills a local HR Onboarding Portal in Microsoft Edge live** — typing,
selecting, clicking — and saves every onboarding to an Excel report.

Full process details: see `ProcessOverview.md`.

## Prerequisites (one-time — already done on this machine)

| Requirement | How to verify |
|---|---|
| UiPath Studio 26.x (Windows target) | opens the project |
| **UiPath Browser Automation extension for Edge** | `edge://extensions` → card "UiPath Browser Automation" enabled |
| **Developer Mode** ON in Edge extensions page | toggle bottom-left of `edge://extensions` |
| **"Allow access to file URLs"** ON for the UiPath extension | extension Details page |
| Packages restored | Studio restores on first open: System.Activities 25.12.2, Excel.Activities 3.4.1, UIAutomation.Activities 24.10.7 |

## Run

1. Add/keep rows in `Data\Employees.xlsx` (Department ∈ Finance, IT, HR, Operations, Sales).
2. Close any open Edge windows — or just let the robot do it: `Main.xaml` kills `msedge` automatically at startup, because Open Browser hangs if it attaches to an already-running Edge.
3. Open `Main.xaml` in Studio → **Run (F5)**.
4. Watch Edge fill the portal; then check `Reports\OnboardingReport.xlsx` and `Data\Onboarded\`.

## Troubleshooting

| Symptom | Fix |
|---|---|
| *"Cannot communicate with the browser"* | UiPath Edge extension missing/disabled → install via Studio (Home → Tools → UiPath Extensions) and restart Edge |
| Extension card disabled / greyed | enable **Developer mode** in `edge://extensions`, then re-enable the extension |
| *"Failed to navigate to the specified URL"* on a local file | enable **"Allow access to file URLs"** in the extension's Details page |
| Equipment checkboxes show "none" for 2nd+ employees | ensure `portal\HRPortal.html` is the version containing `onbForm.reset()` (fixed in v1.0.4) |
| Employee skipped with warn *"No invoice PDFs found"*-style message | `Data\Employees.xlsx` has no data rows |

## Files

`Main.xaml` · `OnboardEmployee.xaml` · `AppendChecklist.xaml` · `portal\HRPortal.html` ·
`Data\Employees.xlsx` · `Reports\OnboardingReport.xlsx` · `ProcessOverview.md`

Educational/demo purposes — comply with UiPath component licenses when reusing.
