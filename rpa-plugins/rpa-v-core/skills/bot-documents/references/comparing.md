# Comparing documents with the bot

Created: 2026-12-31 | Last updated: 2026-12-31

The examples use an invented bot that posts supplier invoices.

## 1. Match

A document step and a bot step are seldom one to one. "Enter the invoice" may be twelve actions.

1. Take the to-be steps of the documents. Use as-is steps only where there is no to-be part.
2. Group the steps of V into business steps, using `intent`, flows and rules.
3. Set aside what documents seldom mention: log lines, setting variables, building paths, waits,
   framework flows. These are not differences.

Match by the strongest evidence there is:

| Order | Evidence |
|---|---|
| 1 | The same named object: file, column, field label, transaction, mail subject |
| 2 | The same value: a limit, a status, a folder |
| 3 | The same application and act |
| 4 | The same position between two matched steps |
| 5 | Similar wording only: a proposal to check, not a match |

- A name is not proof. A step called "Check posting" may check nothing. What the step does decides.
- Before calling a step missing, look in every flow, in the settings and in the out-of-scope list.
- Another order counts only when it changes the result: a mail sent before saving does.
- Compare a mail text by meaning and receiver, not word by word.

## 2. Check both ways

- **Document to bot:** every in-scope step, rule, exception, input, output, account and schedule has a
  place in the bot, or it is on the list.
- **Bot to document:** every business step, condition, fixed value, application, file, column and mail
  has a place in a document, or it is on the list. What the bot does and no document mentions stays in
  V and is asked for confirmation.
- **Matched pairs:** compare the details with section 3.
- **Document against itself and the others:** text, tables, figures, comments, tracked changes,
  history. The same rule may stand in four places with two values.

## 3. What to check on each matched pair

| Check | Example of a difference | Blocks |
|---|---|---|
| Value or limit | PDD: approval above 5,000. Bot: above 10,000 | Yes |
| Boundary: which side gets the exact value | PDD: "from 5,000". Bot: exactly 5,000 goes without approval | Yes |
| Any other value | See section 4 | If a likely value goes wrong unnoticed |
| Step only in the document | PDD: check the tax number. Bot: no check | Yes |
| Step only in the bot | The bot skips invoices already posted; the PDD does not say so | No |
| System or account | PDD: mail from a shared mailbox. Bot: another account | Yes |
| Receiver | PDD: the department head. Bot: the buyer | Yes |
| Order | PDD: save, then mail. Bot: mail, then save | If a failure in between matters |
| A check that is described and not made | The bot reads the posting message and does nothing with it | Yes |
| Handling of an exception | PDD: report it, go on with the next. Bot: the run stops | Yes |
| Second run | Is an item handled twice? Is a mail sent again? | Yes, if it repeats something that cannot be undone |
| Repeating and waiting | PDD: a reminder after 5 days. Bot: nothing | Yes |
| Where a text or value comes from | PDD: the approver's own words. Bot: a fixed sentence | Yes. No when only the bot's own files disagree, such as a column that is read and not used |
| Columns and formats | PDD: `Vendor No`. File: `Supplier` | No, if the bot works with the file |
| How it runs | Runbook: in the background. Bot: needs the screen | Yes |
| Fixed or configurable | SDD: the limit is a setting. Bot: written in the flow | No |
| Version | The document is for 1.4, the bot is 1.2 | No, but ask it first |

A question blocks when the new bot cannot be built without the answer, or would do something wrong
without anyone noticing. This holds for a gap as well: money moved, a mail sent twice or an item lost
unnoticed blocks; a run that stops with an error message, a missing folder name or a schedule does
not, because it is seen or needed only to run.

## 4. Values outside the listed ones

Take every field, status, category, file type and decision that has listed values, on both sides.
Build a small table and fill every cell from what the sources *say*, not from what seems natural:

| Field | Listed | Another value | Empty | Misspelt, other case, extra spaces | Listed twice | Not found |
|---|---|---|---|---|---|---|
| Invoice type | Goods, Service | bot: treated as Goods; PDD: nothing | both: nothing | bot: treated as Goods; PDD: nothing | | |

- An `else`, a `default` or a fallback inside an expression is an answer of the bot. Is it in the
  documents, and does anyone notice when it is taken?
- A list in a document without "anything else" is a gap, even when the bot handles the case.
- For an amount or a date also check zero, negative, not a number, and the gap or overlap between two
  ranges.
- One question may cover all the unlisted values of one field.

## 5. Gaps

**With a bot**, what is left is mostly outside both: an account or connection without a name, a
setting or queue used and not defined, how the bot is started, what a failed item leads to, a missing
flow or file, the folder in production, the volume.

**With documents only**, go through this list:

| Gap | Example | Blocks |
|---|---|---|
| As-is only | No word on what the bot should do | Yes, ask the scope first |
| Person or bot | "The invoice is checked" | Yes |
| Vague rule | "Large invoices need approval" | Yes |
| Decision with one exit | "If approved, post it" | Yes |
| Unlisted values | Section 4 | If likely |
| Missing exception | The supplier does not exist | If likely |
| Input not described | "Read the invoice list": which file, sheet, columns | Yes |
| Which items to take, how a done item is marked | "Process the new invoices" | Yes |
| Where a value comes from | "Enter the cost centre" | Yes |
| Vague step | "Update the system" | Yes |
| How success is seen | "Save" | If the bot goes another way on failure |
| Address, path, account | "Open the portal" | No for building, but needed to run |
| Text of a mail | "Inform the supplier" | No |
| Exact field or button | Not named, no screenshot | Do not ask; it is found in the application |
| Schedule, volume | Not stated | No |

## 6. Not a difference

Wording, spelling, level of detail, technical steps documents do not hold, anything listed as out of
scope and absent from the bot, and as-is steps that the to-be part replaces. When unsure whether
something is a real difference, make it a question that does not block.
