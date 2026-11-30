# Demo configuration workbooks

Created: 2026-11-30 | Last updated: 2026-11-30

Generated from `demo-data/scenario.json` by `go run ./demo-data/cmd/gen`. Synthetic data only; no credentials.

| Workbook | Sheet | Columns |
|---|---|---|
| `bankmaster.xlsx` | `BankMaster` | `Entity`, `LegalEntity`, `BankAccountName`, `BankAccountNumber` |
| `entities.xlsx` | `Entities` | `Entity`, `Mailbox`, `MailFilter`, `SenderDomain`, `Layout`, `LegalEntity`, `OrgId` |
| `masterconfig.xlsx` | `Settings` | `Key`, `Value` |
| `customer_alias_<entity>.xlsx` | `Alias` | `CustomerName`, `Alias` |

`Settings` keys: `RunRoot` (blank, uses `SIS_DEMO_ROOT`), `ReportReceivers` (semicolon list; set your own address), `BankCheckRetryMinutes`, `BankCheckRetryLimit`, `MatchTolerance`.

Zulu Hospitality is missing from `customer_alias_DEMOAU.xlsx` on purpose.
