# Asking the questions

Created: 2026-12-31 | Last updated: 2026-12-31

## 1. Order

1. **Which source counts:** versions, as-is or to-be, a missing document. One answer may settle many:
   a difference is settled only when the answer decides that very point, not because one source is
   newer in general.
2. **Scope:** steps on one side only; who does a step.
3. **Money, legal effect, anything that cannot be undone:** posting, paying, deleting, sending.
4. **Rules and boundaries** that send an item another way.
5. **Exceptions**, unlisted values, second runs.
6. **Systems, data, files.**
7. **What is needed only to run:** accounts, addresses, schedule.
8. **Texts, reasons, volume.**

Within a level, those with `blocks` first, then those that touch more steps. Keep `questions` in V in
this order when you first write it.

## 2. Rounds

- Before the first round say how many questions there are and how many block. Ask who is answering, as
  a role (developer, process owner).
- Ask at most four questions at a time, from one `group` where possible. Use the question tool of the
  session if there is one; otherwise ask in the chat with numbered answers.
- A question tool may limit the number of answers. "Don't know" always gets a place, and "something
  else" too unless the tool adds free text by itself. If more values were found than fit, put all of
  them in the text of the question.
- A question with `dependsOn` waits until the other one is settled.
- After each round apply the answers, save V, drop what was settled, and go on. Offer to stop.
- "Don't know": leave the question `open`, add the role to `asked`, and do not ask the same person
  again without a new source.
- If nobody can be asked in this session, ask nothing and write the question list.

## 3. Wording

- One question, one decision, in business words. No expressions, V fields or technical step names in
  the question itself; a step name may stand in the place where something was found. A name that is
  itself an expression ("If amount <= 1000") is put in words.
- Say what every source says, and where.
- Offer the found values in neutral order, without a recommendation. Not "Should it be 5,000 as in the
  signed PDD?"
- When document and bot differ, say what each answer leads to: the new bot stays as today, or changes.
- Ask a boundary with a concrete case: "An invoice of exactly 5,000: with or without approval?"
- For a gap, say that nothing was found and where you looked. Common ways to handle it may be offered
  if they are marked as coming from no document.
- The same difference in several places is one question that names all the places.

Do not ask:

- what one source answers clearly and no other contradicts, except whether something only the bot
  does should stay;
- how the target tool should do something;
- for a password, key or token. Ask for the name of the credential and which team keeps it;
- for the name of a person. Ask for the role.

## 4. Examples

The bot is invented and posts supplier invoices.

**A limit that differs** (`difference`, blocks)

> **Approval: from which amount does an invoice need approval?**
> - The PDD (version 1.2, section 4.2) says: above 5,000.
> - The bot (flow Process, step "Check amount") does: above 10,000.
>
> 1. Above 5,000. The new bot differs from today's
> 2. Above 10,000. The new bot does what today's bot does
> 3. Another amount
> 4. Don't know

**A step the bot does not have** (`difference`, blocks)

> **Posting: should the tax number of the supplier be checked before posting?**
> - The PDD (section 4.3, step 6) says: check it, and set the invoice aside if it is missing.
> - The bot has no such check. All flows were searched.
>
> 1. Yes, the new bot should check it
> 2. No, it is not needed
> 3. A person does this before the bot starts
> 4. Don't know

**Values outside the listed ones** (`gap`)

> **Posting: what should happen to an invoice whose type is empty, or neither Goods nor Service?**
> - The PDD (section 5.2) lists Goods and Service. It says nothing about any other entry.
> - The bot (flow Process, step "Choose account") posts every other entry as Goods, without a message.
>
> 1. Post it as Goods, as today
> 2. Set it aside and report it (a common way, from no document)
> 3. Something else
> 4. Don't know

**A rule that can be read in two ways** (`unclear`, blocks)

> **Reminders: an invoice goes to the approver on a Thursday. When is the reminder sent?**
> - The PDD (section 4.6) says: "after 5 days without a reply".
>
> 1. On Tuesday: 5 calendar days
> 2. On the next Thursday: 5 working days
> 3. Something else
> 4. Don't know

## 5. The question list

For whoever cannot answer now, and for the customer. Copy
[the template](../templates/question-list.md) to `<bot-id>.questions.md` in the user's folder and fill
it from the open questions in V.

- Set both dates under the title to the day on which the list is written. A later update changes the
  second one.
- "Needed before the new bot can be built" comes first: the questions with `blocks`. Then the others.
  Inside each part one heading per `group`, in the order in which the groups first come in V, with all
  questions of the group under it. Leave out a part that is empty.
- Each question keeps its id from V. Answers are matched by it.
- Write it for a reader who has seen neither V nor the bot. Places are the section of a document or
  the step of the bot in plain words. No file paths of this computer, no expressions, no names of
  people, no secrets.
- A question that depends on another says so: "Only if q3 is answered with yes." Once the other one
  is settled, take the sentence out, or the question itself when it no longer applies.
- Offer the possible answers from `options`, as in a round; without them, the values in `found`. Without any, leave only "Something else"
  and "Don't know". With documents only, an answer does not speak of staying as today. Leave the answer and the role empty.
- Do not send it. Tell the user where it is.
