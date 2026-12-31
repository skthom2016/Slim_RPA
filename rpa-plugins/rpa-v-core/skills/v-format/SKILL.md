---
name: v-format
description: Use when a V document (a file ending in .v.json, the common description of an RPA bot) has to be read, explained, checked, validated, corrected or summarised, or when another skill writes one. Holds the V 0.1 format, its schema, a validator and a generator for the readable summary. To make a V document from a UiPath package use the uipath-to-v skill; from a PDD or other documents, or to work answers into one, use the bot-documents skill.
---

# V documents

Created: 2026-12-31 | Last updated: 2026-12-31

A V document is one JSON file, `<bot-id>.v.json`, that says what a bot does and what it relies on,
in words and structure that belong to no RPA tool.

The format is in `references/v-format.md`. Read it before writing or changing a V document; do not
write fields from memory.

## Check and summarise

Both scripts need only Node. Run them after every change. When `node --version` is not found or shows a
version older than 18, stop and tell the user that the plugin needs Node: on Windows
`winget install OpenJS.NodeJS.LTS`, otherwise https://nodejs.org, then close and open Claude Code. Never
report a document as checked when the scripts did not run.

```bash
node "${CLAUDE_PLUGIN_ROOT}/skills/v-format/scripts/validate-v.js" <bot-id>.v.json
node "${CLAUDE_PLUGIN_ROOT}/skills/v-format/scripts/summarize-v.js" <bot-id>.v.json --out <bot-id>.v.md
```

- An **error** has to be corrected: the document is wrong or contradicts itself.
- A **warning** has to be read. Open questions and sensitive values stay as warnings in a correct
  document; an unknown name or a step without `intent` usually is a mistake.
- `<bot-id>.v.md` is generated. Change the JSON and generate it again; never edit the summary.

## Rules that hold for every V document

1. Every step has an `intent` in plain words and a `trace` to where it comes from.
2. Nothing is dropped silently. What cannot be expressed is an `opaque` step with its source text
   and the reason.
3. No password, key or token stands in V, only the name, the kind and the use of a credential. A
   value that must not be shown is marked `sensitive`.
4. A difference or a gap is a question. While it is open, V holds what the bot does today. A
   confirmed change is written as `agreed` next to today's behaviour.
5. Only `vVersion` and `process.name` are required. Leave out what the bot does not have; do not
   write empty sections.

## Explaining a document to a person

Give the purpose, the flow in a few sentences, the business rules, what the bot needs to run, and
then the open questions, those marked `blocks` first. Use the summary; do not read JSON aloud.
