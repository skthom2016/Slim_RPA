'use strict';
// Every action, step kind, flow type, operator, section, trigger kind and file role of V has an entry in references/.
// Run: node --test reference-coverage.test.js

const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const REFS = path.join(__dirname, '..', 'references');
const V_FORMAT = process.env.V_FORMAT_DIR ||
  path.join(__dirname, '..', '..', '..', '..', 'rpa-v-core', 'skills', 'v-format');
const OWN = ['components.md', 'document.md', 'steps.md', 'actions.md', 'formulas.md'];

const schema = JSON.parse(fs.readFileSync(path.join(V_FORMAT, 'schema', 'v.schema.json'), 'utf8'));
const formatText = fs.readFileSync(path.join(V_FORMAT, 'references', 'v-format.md'), 'utf8');
const refs = Object.fromEntries(OWN.map(f => [f, fs.readFileSync(path.join(REFS, f), 'utf8')]));

// Tables of a page as { heading, header: [], rows: [[]], line }. An escaped \| does not end a cell.
function tables(text) {
  const out = [];
  let heading = '', current = null, inCode = false;
  text.split(/\r?\n/).forEach((line, i) => {
    if (/^```/.test(line)) inCode = !inCode;
    if (inCode) return;
    if (/^#+ /.test(line)) heading = line.replace(/^#+ /, '');
    if (!line.startsWith('|')) { current = null; return; }
    const cells = line.trim().replace(/^\|/, '').replace(/(?<!\\)\|$/, '').split(/(?<!\\)\|/).map(c => c.trim());
    if (!current) { current = { heading, header: cells, rows: [], line: i + 1 }; out.push(current); return; }
    if (cells.every(c => /^:?-+:?$/.test(c))) return;
    current.rows.push(cells);
  });
  return out;
}

const table = (text, first) => tables(text).filter(t => t.header[0] === first);
const codes = cell => [...cell.matchAll(/`([^`]+)`/g)].map(m => m[1]);
// The names in the first column of all tables whose first column has this title.
const entries = (text, first) => table(text, first).flatMap(t => t.rows.flatMap(r => codes(r[0])));
const missing = (wanted, found) => wanted.filter(w => !found.includes(w));

const props = schema.properties;
const lists = {
  actions: schema.$defs.knownActions.enum,
  kinds: schema.$defs.step.properties.kind.enum,
  operators: schema.$defs.condition.properties.op.enum,
  sections: Object.keys(props),
  triggers: props.triggers.items.properties.kind.enum,
};

function complete(names, found, what) {
  assert.ok(names && names.length, `no ${what} read from the schema`);
  assert.deepStrictEqual(missing(names, found), [], `${what} without an entry`);
}

test('every action has one row in actions.md, and no row names an unknown action', () => {
  const found = entries(refs['actions.md'], 'Action');
  complete(lists.actions, found, 'actions');
  assert.deepStrictEqual(missing(found, lists.actions), [], 'rows for actions that V does not have');
  assert.strictEqual(new Set(found).size, found.length, 'an action has two rows');
});

test('the action list of v-format.md is covered too', () => {
  const part = formatText.split(/^### Actions$/m)[1].split(/^\| Action \|/m)[0];
  const names = part.split(/\r?\n/).filter(l => /^\| `/.test(l))
    .flatMap(l => codes(l.split('|').slice(2).join('|'))).filter(n => n.includes('.'));
  complete(names, entries(refs['actions.md'], 'Action'), 'actions of v-format.md');
});

test('actions.md has the rule for names that are not in the list', () => {
  assert.match(refs['actions.md'], /^## Actions not in this list$/m);
  assert.match(refs['actions.md'], /`proposed`/);
});

test('every step kind and condition operator is in steps.md', () => {
  complete(lists.kinds, entries(refs['steps.md'], 'Kind'), 'step kinds');
  complete(lists.operators, entries(refs['steps.md'], 'Operator'), 'operators');
});

test('every "what" of a condition is named in steps.md', () => {
  const part = refs['steps.md'].split(/^## Conditions$/m)[1];
  complete(schema.$defs.condition.properties.what.enum, codes(part), 'values of "what"');
});

test('every section and trigger kind is in document.md', () => {
  complete(lists.sections, entries(refs['document.md'], 'Section'), 'sections');
  const part = refs['document.md'].split(/^## Triggers$/m)[1].split(/^## /m)[0];
  complete(lists.triggers, codes(part), 'trigger kinds');
});

test('every file role is in document.md and every flow type in steps.md', () => {
  const roles = props.files.items.properties.role.items.enum;
  const files = refs['document.md'].split(/^## Files$/m)[1].split(/^## /m)[0];
  assert.deepStrictEqual(roles.filter(r => !files.includes(`\`role\` \`${r}\``)), [], 'file roles without an entry');
  const types = props.flows.items.properties.type.enum;
  const names = { flowchart: /flowchart/i, stateMachine: /state machine/i, code: /`type` `code`/, sequence: /`sequence`/ };
  assert.deepStrictEqual(types.filter(t => !names[t] || !names[t].test(refs['steps.md'])), [], 'flow types without an entry');
});

for (const [file, first] of [['actions.md', 'Action'], ['steps.md', 'Kind'], ['steps.md', 'Operator'], ['document.md', 'Section']]) {
  test(`${file}: every row of the ${first} tables is filled and carries a mark`, () => {
    for (const t of table(refs[file], first)) {
      assert.strictEqual(t.header.at(-1), 'Mark', `${file}, "${t.heading}"`);
      for (const r of t.rows) {
        r.slice(0, -1).forEach((c, i) => assert.ok(c || t.header[i] === 'Traps', `${file}, ${r[0]}: empty cell under ${t.header[i]}`));
        assert.match(r.at(-1), /verified|not run/, `${file}, ${r[0]}: no mark`);
      }
    }
  });
}

test('every table row has as many cells as its header', () => {
  for (const f of OWN) for (const t of tables(refs[f])) for (const r of t.rows) {
    assert.strictEqual(r.length, t.header.length, `${f}, "${t.heading}": ${r[0]}`);
  }
});

test('every page has its dates and its links lead to a file', () => {
  for (const f of OWN) {
    assert.match(refs[f].split(/\r?\n/).slice(0, 4).join('\n'), /^Created: \d{4}-\d\d-\d\d \| Last updated: \d{4}-\d\d-\d\d$/m, f);
    for (const m of refs[f].matchAll(/\]\((?!https?:)([^)#]+)(?:#[^)]*)?\)/g)) {
      assert.ok(fs.existsSync(path.join(REFS, m[1])), `${f}: ${m[1]} does not exist`);
    }
  }
});

test('the check sees a missing entry', () => {
  for (const [file, first, name] of [['actions.md', 'Action', 'ui.click'], ['steps.md', 'Kind', 'retry'],
    ['steps.md', 'Operator', lists.operators[0]], ['document.md', 'Section', 'queues']]) {
    const cut = refs[file].split(/\r?\n/).filter(l => !l.startsWith(`| \`${name}\``)).join('\n');
    assert.ok(entries(refs[file], first).includes(name), `${name} is not there to begin with`);
    assert.ok(missing([name], entries(cut, first)).length === 1, `${name} was not missed`);
  }
});
