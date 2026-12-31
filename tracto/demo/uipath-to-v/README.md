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
- `documents/`: a sample PDD that differs from the bot in known places.
- `*.v.json`: V documents written by hand, the reference for testing the skill.

| V document | Made from |
|---|---|
| `expense-approval.v.json`, `employee-onboarding.v.json` | The package |
| `expense-approval-with-pdd.v.json` | The package and the PDD, all questions open |
| `expense-approval-with-pdd-answered.v.json` | The same, with some questions answered |
| `employee-onboarding-from-pdd.v.json` | The PDD only |

`expected/` holds what was changed or left out in the PDDs on purpose. It is never given to the skill.
