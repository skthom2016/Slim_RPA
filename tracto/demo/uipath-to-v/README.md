# UiPath to V: sample bots

Created: 2026-12-31 | Last updated: 2026-12-31

Two UiPath packages used to build and test the conversion to a V document. The design is in
`docs/v-design/`.

| Folder | Bot | Package |
|---|---|---|
| `expense-approval/` | Routes expense claims by amount, sends mails, writes a report | `ExpenseApproval.1.0.10.nupkg` |
| `employee-onboarding/` | Creates folders and fills a web form for each new employee, writes a report | `EmployeeOnboarding.1.0.3.nupkg` |

Each folder holds:

- `source/`: the package's files. Names, email addresses, connection ids and user names are made up;
  older packages, compiled files, backup files and a screenshot are left out.
- `analysis.md`: everything the bot contains.
- The `.nupkg` file: the same files as one package, the input for testing the conversion.
