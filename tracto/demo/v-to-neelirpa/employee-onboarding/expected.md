# EmployeeOnboarding: expected results

Created: 2026-12-31 | Last updated: 2026-12-31

What a correct run of version 1.0.3 produces, worked out from `employee-onboarding.v.json`, the portal page
and the data in `data/sample` and `data/edges`. It is the behaviour of today, weaknesses included. Step ids are
those of V.

`expected.sample.json` and `expected.edges.json` hold the same results for an automatic comparison.
`report` lists only the rows the run adds, in order; the rows of the workbook in `data/` stay above them
unchanged. `secondRun` lists only what a second run adds. `{"matches": "<regex>"}` stands for a value that
is compared with a pattern.

`folders` lists the folders the run creates. `form` lists what stands in the form when Submit Onboarding is
clicked. The page empties the form after a successful submission, so the entries have to be read before or
during the submission.

## Conditions of the comparison

- **Values that vary by run:** none. The report has no date.
- **Temporary password:** not random. Rule: `Wel@` followed directly by the employee id without surrounding
  spaces; with an empty id it is `Wel@` alone. V marks it as sensitive: it belongs in the form and the report,
  and in no log.
- **Company email:** the name in small letters, every single space a dot, then `@globalcorp.com`. Accents,
  apostrophes and hyphens stay.
- **Folder name:** `<id>_<name>`, every single space in the name an underscore; letter case and accents stay.
- **Report cells:** every value is written as text. New rows stand directly below the last used row. The
  shipped report records the range `A1:G2` although it has three rows; a row must not overwrite row 3.
- **Order:** employees in sheet order. For each: three folders, form, report row.
- **Mails:** none.
- **Edge** is closed at the start. The page is opened and closed once per submission.

## Data set `sample`

One employee, onboarded. There is no folder `Data/Onboarded` at the start. The report already holds two rows for the
same employee, which does not matter: only the folder counts.

**Report rows added**, as row 4

| No. | Employee Name | Employee ID | Department | Company Email | Temp Password | Portal Confirmation | Status |
|---|---|---|---|---|---|---|---|
| 1 | Rahul Verma | EMP1002 | IT | `rahul.verma@globalcorp.com` | `Wel@EMP1002` | `SUCCESS: Onboarding request submitted for Rahul Verma (EMP1002) - IT - rahul.verma@globalcorp.com - equipment: Laptop, Access Card.` | Onboarded |

**Form entries**

| No. | Employee Full Name | Employee ID | Department | Company Email | Temporary Password | Laptop | Access Card |
|---|---|---|---|---|---|---|---|
| 1 | Rahul Verma | EMP1002 | IT | `rahul.verma@globalcorp.com` | `Wel@EMP1002` | ticked | ticked |

**Folders created**, each with the subfolders `Documents` and `Payroll`

- `Data/Onboarded/EMP1002_Rahul_Verma`

**Files created, items skipped:** none.

**Second run on the same data:** the employee is skipped because the folder exists. Nothing is added and the
portal is not opened.

## Data set `edges`

Ten rows: 2 skipped, 8 onboarded. `EMP3001_Nina_Sample` exists at the start and holds one file, `earlier-run.txt`.

| Row | Employee | Case | Result |
|---|---|---|---|
| 2 | EMP3001 Nina Sample | Folder exists already | Skipped. The folder stays as it is; `Documents` and `Payroll` are not added |
| 3 | EMP3002 Omar Example | None | Onboarded |
| 4 | EMP3002 Omar Example | The same employee again | Skipped: the folder was created for row 3 |
| 5 | EMP3003 Shea O'Sample-Test | Apostrophe and hyphen | Onboarded, both signs also in the address and the folder |
| 6 | EMP3004 Zoë Müstermann | Letters with accents | Onboarded, accents also in the address and the folder |
| 7 | EMP3005 Anna Specimen | Spaces around all values, two spaces inside the name | Onboarded; two dots in the address, two underscores in the folder |
| 8 | EMP3006 Omar Example | Same name as EMP3002, another id | Onboarded with the same address as EMP3002 |
| 9 | EMP3007, name empty | Portal refuses the form | Folder `EMP3007_`, the `ERROR` message in the report, status still `Onboarded` |
| 10 | Ravi Placeholder, id empty | Portal accepts it | Folder `_Ravi_Placeholder`, password without an id |
| 11 | EMP3001 Grace Specimen | Id of another employee | Onboarded: the folder name differs |

**Report rows added**, below the one that is there

| No. | Employee Name | Employee ID | Department | Company Email | Temp Password | Portal Confirmation | Status |
|---|---|---|---|---|---|---|---|
| 1 | Omar Example | EMP3002 | Finance | `omar.example@globalcorp.com` | `Wel@EMP3002` | `SUCCESS: Onboarding request submitted for Omar Example (EMP3002) - Finance - omar.example@globalcorp.com - equipment: Laptop, Access Card.` | Onboarded |
| 2 | Shea O'Sample-Test | EMP3003 | HR | `shea.o'sample-test@globalcorp.com` | `Wel@EMP3003` | `SUCCESS: Onboarding request submitted for Shea O'Sample-Test (EMP3003) - HR - shea.o'sample-test@globalcorp.com - equipment: Laptop, Access Card.` | Onboarded |
| 3 | Zoë Müstermann | EMP3004 | Operations | `zoë.müstermann@globalcorp.com` | `Wel@EMP3004` | `SUCCESS: Onboarding request submitted for Zoë Müstermann (EMP3004) - Operations - zoë.müstermann@globalcorp.com - equipment: Laptop, Access Card.` | Onboarded |
| 4 | `Anna  Specimen` | EMP3005 | Sales | `anna..specimen@globalcorp.com` | `Wel@EMP3005` | `^SUCCESS: Onboarding request submitted for Anna {1,2}Specimen \(EMP3005\) - Sales - anna\.\.specimen@globalcorp\.com - equipment: Laptop, Access Card\.$` | Onboarded |
| 5 | Omar Example | EMP3006 | IT | `omar.example@globalcorp.com` | `Wel@EMP3006` | `SUCCESS: Onboarding request submitted for Omar Example (EMP3006) - IT - omar.example@globalcorp.com - equipment: Laptop, Access Card.` | Onboarded |
| 6 | (empty) | EMP3007 | IT | `@globalcorp.com` | `Wel@EMP3007` | ERROR: Please fill Employee Name, Department and Company Email. | Onboarded |
| 7 | Ravi Placeholder | (empty) | Finance | `ravi.placeholder@globalcorp.com` | `Wel@` | `SUCCESS: Onboarding request submitted for Ravi Placeholder () - Finance - ravi.placeholder@globalcorp.com - equipment: Laptop, Access Card.` | Onboarded |
| 8 | Grace Specimen | EMP3001 | HR | `grace.specimen@globalcorp.com` | `Wel@EMP3001` | `SUCCESS: Onboarding request submitted for Grace Specimen (EMP3001) - HR - grace.specimen@globalcorp.com - equipment: Laptop, Access Card.` | Onboarded |

In row 4 the name in Portal Confirmation may have one or two spaces. The page sets the text with two; it is shown with
one, and V does not say which of the two is read. The column Employee Name has two.

**Form entries**

| No. | Employee Full Name | Employee ID | Department | Company Email | Temporary Password | Laptop | Access Card |
|---|---|---|---|---|---|---|---|
| 1 | Omar Example | EMP3002 | Finance | `omar.example@globalcorp.com` | `Wel@EMP3002` | ticked | ticked |
| 2 | Shea O'Sample-Test | EMP3003 | HR | `shea.o'sample-test@globalcorp.com` | `Wel@EMP3003` | ticked | ticked |
| 3 | Zoë Müstermann | EMP3004 | Operations | `zoë.müstermann@globalcorp.com` | `Wel@EMP3004` | ticked | ticked |
| 4 | `Anna  Specimen` | EMP3005 | Sales | `anna..specimen@globalcorp.com` | `Wel@EMP3005` | ticked | ticked |
| 5 | Omar Example | EMP3006 | IT | `omar.example@globalcorp.com` | `Wel@EMP3006` | ticked | ticked |
| 6 | (empty) | EMP3007 | IT | `@globalcorp.com` | `Wel@EMP3007` | ticked | ticked |
| 7 | Ravi Placeholder | (empty) | Finance | `ravi.placeholder@globalcorp.com` | `Wel@` | ticked | ticked |
| 8 | Grace Specimen | EMP3001 | HR | `grace.specimen@globalcorp.com` | `Wel@EMP3001` | ticked | ticked |

**Folders created**, each with the subfolders `Documents` and `Payroll`

- `Data/Onboarded/EMP3002_Omar_Example`
- `Data/Onboarded/EMP3003_Shea_O'Sample-Test`
- `Data/Onboarded/EMP3004_Zoë_Müstermann`
- `Data/Onboarded/EMP3005_Anna__Specimen`
- `Data/Onboarded/EMP3006_Omar_Example`
- `Data/Onboarded/EMP3007_`
- `Data/Onboarded/_Ravi_Placeholder`
- `Data/Onboarded/EMP3001_Grace_Specimen`

**Files created:** none.

**Second run on the same data:** all ten rows are skipped. Nothing is added and the portal is not opened.

## Cases that are not in the data

**The result is defined, but the run ends with an error**

| Case | Result according to V |
|---|---|
| Department that the portal does not offer | The run stops at `onboard-5`, after the folders were created. No form, no report row; later employees are not handled, and the next run skips this one |

**The result is not defined by V**

| Case | Why |
|---|---|
| Department empty, or in other letter case | V says it is not known how the selection behaves. This includes a blank row |
| A character in the name or id that Windows does not allow in a folder name, or a slash, or a dot at the end | V has no rule for it |
| Id or name that differs from an existing folder in letter case only | The check asks the file system; V has no rule of its own |
| Report missing, or without a header row | V only says that it must exist |

## Weaknesses of today's behaviour

- The portal's answer is not checked: a refused form is reported as `Onboarded` (EMP3007).
- The folder is created first and is the only mark of being done. An employee whose run fails later is skipped from then on.
- An employee in the report without a folder is onboarded again (sample data).
- Two employees with the same name get the same address (EMP3002 and EMP3006).
- An empty name or id is not noticed; folders such as `EMP3007_` and `_Ravi_Placeholder` appear.
- Two spaces in a name give an address with two dots, which is not a valid address; an empty name gives none before the `@`.
- The password can be worked out from the id and stands in clear text in the report.
- Laptop and Access Card are ticked for everyone.
