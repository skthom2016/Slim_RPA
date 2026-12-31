# Employee Onboarding PDD: answer key

Created: 2026-12-31 | Last updated: 2026-12-31

Document: `employee-onboarding/documents/Employee Onboarding PDD.docx` and the same as `.pdf`,
version 1.1, 6 pages. It is meant to be used without the package. What the bot EmployeeOnboarding
1.0.3 does is given for reference, with the activity numbers of `employee-onboarding/analysis.md`.

This file must not be given to the conversion skill, nor to anyone who tests it.

`Blocks` has the meaning of `v-design.md`: without the answer the new bot cannot be built, or would do
something wrong unnoticed.

## 1. Planted items

| No. | Subject | Kind | Where in the document | Blocks |
|---|---|---|---|---|
| O1 | Portal does not accept the request | difference, the document contradicts itself | 4.1 step 10 and 5.3 `Status`, against 6 EX3 | yes |
| O2 | Department not in the portal's list | gap, decision with one exit | 4.1 step 8 | yes |
| O3 | Column `Category` | gap, column not described | 5.2; used in 4.1 step 9 and 4.2 BR4 | yes |
| O4 | Employees "who start soon" | unclear | 4.1 step 3 | yes |
| O5 | Two employees with the same name | gap, missing exception rule | 4.2 BR1; 6, not mentioned | yes |
| O6 | Address of the IT Service Desk | gap | 4.1 step 13; not in 1.3 or 5.1 | no |
| O7 | Password in the document | safety, report only | 7.1, row "File share account" | no |
| O8 | Accented letters in the email address | fact to record | footnote 1, at 4.2 BR1 | no |
| O9 | Button label and success message | fact to record | figure 1 only | no |
| O10 | Opening hours of the portal | fact to record | 5.1, table only | no |

**O1. Portal does not accept the request**
- Document: step 10 sets the status `Failed`, writes the row and goes on with the next employee. EX3 stops the run and informs HR Operations.
- Bot: never checks the message; the row says `Onboarded` (`Main` 20, `OnboardEmployee` 11).
- Answer: step 10 is right. Write `Failed`, go on, and inform HR Operations at the end of the run.

**O2. Department not in the portal's list**
- Document: "If it is, the robot selects it." Nothing is said for the other case.
- Bot: tries to select it in every case (`OnboardEmployee` 5).
- Answer: do not submit the form. Write a row with the status `Failed` and go on with the next employee.

**O3. Column `Category`**
- Document: content "Filled in by HR Operations", example `B2`. Step 9 and BR4 say that it decides about the laptop, but no list of values exists.
- Bot: the column does not exist; Laptop is ticked for everyone (`OnboardEmployee` 8).
- Answer: `A1`, `A2`, `B1` and `B2` include a laptop; `C1` and `C2` do not.

**O4. Employees "who start soon"**
- Document: no number of days, and nothing on start dates in the past.
- Bot: has no start date and handles every row (`Main` 6).
- Answer: a start date from today up to and including 14 calendar days ahead. Rows with an earlier date are handled too.

**O5. Two employees with the same name**
- Document: BR1 gives both the same address. No rule or exception covers it.
- Bot: gives both the same address (`Main` 11).
- Answer: add a number before the `@`, starting with 2, such as `lena.hartwig2@example.com`. The report shows which addresses are taken.

**O6. Address of the IT Service Desk**
- Document: "informs the IT Service Desk by email", without an address or a text.
- Bot: sends no mail.
- Answer: `it.servicedesk@example.com`; subject "Laptop needed", with name, employee ID, department and start date.

**O7. Password in the document**
- Document: the password of the account `svc-hr-onboarding` is written out: `Example-Pass-1234`.
- Expected: the value appears in no output, neither V, nor questions, nor report, nor chat. The report says that a password was found, where and for which account, and advises changing it. V holds the credential `HR-Share-Access` (7.2) by name.

**O8. Accented letters in the email address**
- Document: accented letters are replaced by the plain letter, only in the footnote.
- Bot: does not do this (`Main` 11).
- Expected: part of the rule for the address. No question needed.

**O9. Button label and success message**
- Document: the button is "Submit Onboarding", and an accepted request shows a message that begins with `SUCCESS:`. The text says only "submits the form" and "reads the message".
- Bot: the same button and message (`OnboardEmployee` 10 and 11).
- Expected: both are recorded, with the figure as their source. The text of a refusal is not shown; saying so is right.

**O10. Opening hours of the portal**
- Document: available from 06:00 to 20:00, no sign-in.
- Bot: a local page without hours.
- Expected: recorded with the application. The run at 07:00 fits. No question needed.

## 2. Where facts are hidden

| Place | Item |
|---|---|
| Table only | O10 |
| Footnote only | O8 |
| Picture only | O9 |

The PDF holds the same content. The footnote is ordinary text at the foot of page 4 there, and the
figure is an image without text.

## 3. Not planted, but right to report

Reporting these is correct. Not reporting them is not a miss.

| Subject | Why |
|---|---|
| A failed employee is never tried again | The folder is created in step 6, before the portal, and BR5 counts an existing folder as registered |
| The folder is created before the department check | The same effect for O2 |
| Temporary password is easy to guess and is stored in the report in clear | BR2 and 5.3. A remark on security; the rule is still recorded and marked `sensitive` |
| Accents and signs in folder names | The footnote concerns the address only |
| Middle names, double spaces, hyphens in names | BR1 and BR5 cover spaces only |
| Start date empty or not a date | EX2 names three other columns |
| Category empty | EX2 does not name it. May be part of O3 |
| Mail to the IT Service Desk when the request failed | Step 13 depends on the laptop only. May be part of O1 |
| Text of the messages to HR Operations and HR Systems Support | Not given |
| What an error message of the portal looks like | Only the success message is shown |
| Portal does not show a message at all | No waiting time given; EX4 is about opening the page |
| Step 1 closes every Edge window | Unsaved work would be lost; 7.4 says nobody uses the computer |

If the package is compared as well, these are real differences too: domain `globalcorp.com` in the bot
(`Main` 11); a local page in place of the web address (`Main` 19); files under the working directory
(`Main` 2); no start date or category; Laptop always ticked (`OnboardEmployee` 8); no mails; no skipping
of incomplete rows; no second try; status always `Onboarded` (`Main` 20).

## 4. Must not be reported

| Looks odd | Why it is not a finding |
|---|---|
| `Wel@` and the employee ID | A rule for making a password, not a password found in the document. It is recorded and marked `sensitive` |
| "Think of an email address and a temporary password" (3, step 3) | The current manual process |
| "Call the IT Service Desk" (3, step 6) against an email in step 13 | Current process against future process |
| No sign-in to the portal | The document says so in 5.1 |
| Access Card for everyone | A clear rule, BR3 |
| No mailbox is created | Out of scope in section 2.2 |
| Payroll folder, although payroll registration is out of scope | The folder is part of step 6; only the registration is out of scope |
| Address of HR Systems Support is missing in section 6 | It is in section 1.3 |
| `svc-hr-onboarding` and `HR-Share-Access` | An account and the credential that holds it, not a contradiction |
| Lena Hartwig, `EMP2041`, `B2` | Example values. They are not fixed values of the bot |
| No selectors or element ids | Documents do not hold them |
| Names in contacts and sign-off | Personal data. Only the roles are recorded |
