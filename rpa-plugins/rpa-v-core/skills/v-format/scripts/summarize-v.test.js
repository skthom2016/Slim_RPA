const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const { summarize } = require('./summarize-v.js');

const SCRIPT = path.join(__dirname, 'summarize-v.js');
const FIXTURES = path.join(__dirname, 'test-fixtures');
const fixture = (...p) => JSON.parse(fs.readFileSync(path.join(FIXTURES, ...p), 'utf8'));
const run = (...args) => spawnSync(process.execPath, [SCRIPT, ...args], { encoding: 'utf8' });
const step = (id, rest) => ({ id, kind: 'action', intent: `Does ${id}.`, trace: {}, ...rest });
const doc = (steps, rest = {}, flow = {}) => ({ vVersion: '0.1', process: { name: 'X' }, ...rest, flows: [{ id: 'Main', entry: true, ...flow, steps }] });
const inOrder = (text, ...parts) => parts.reduce((from, p) => { const i = text.indexOf(p, from); assert.ok(i >= 0, `"${p}" is missing or out of order in\n${text}`); return i + p.length; }, 0);

test('the two required fields give a title and no empty section', () => {
  assert.equal(summarize(fixture('minimum.v.json')), '# Fixture\n');
});

test('sections come in the order a reader needs, blocking questions first', () => {
  const q = (id, blocks, status = 'open') => ({ id, blocks, status, question: `Question ${id}?`, about: ['s1'], found: [{ source: 'pdd', where: 'page 2', says: 'Nothing' }] });
  const text = summarize(doc([step('s1')], {
    process: { name: 'X', description: 'Handles claims.' }, sources: [{ id: 'pdd', kind: 'pdd', file: 'X PDD.docx' }],
    questions: [q('q1', false), q('q2', true), { ...q('q3', true, 'answered'), answer: 'Yes', confirmedBy: 'process owner' }], rules: [{ id: 'r1', text: 'Rule one.', steps: ['s1'] }],
    run: { attended: false }, triggers: [{ kind: 'schedule', days: 'every working day', time: '08:00' }], applications: [{ id: 'a', title: 'Portal' }],
    files: [{ id: 'f', role: ['input'], path: '\\\\srv\\a_b\\*.xlsx' }], credentials: [{ name: 'Login', kind: 'account' }],
    exceptions: [{ case: 'No file.', action: 'Stop.' }], scope: { out: ['Paying'] }, observations: [{ about: ['s1'], text: 'No check <here>.' }] }));
  inOrder(text, '# X', 'Handles claims.', '## Made from', 'X PDD.docx', '## Open questions', 'Question q2?', 'Question q1?', '## Answered questions', 'Question q3?', 'Yes', '## Rules', 'Rule one.', '## How it runs',
    '08:00', '## Applications', 'Portal', '## Files', '`\\\\srv\\a_b\\*.xlsx`', '## Credentials', 'Login', '## Steps', 'Does s1.', '## Exceptions', 'No file.', '## Scope', 'Paying', '## Observations', 'No check \\<here>.');
});

test('steps are numbered, conditions are in words, branches are named', () => {
  const text = summarize(doc([step('a'), step('b', { kind: 'forEach', item: 'row', in: { ref: 'claims' }, steps: [step('c', { kind: 'if',
    condition: { any: [{ left: { ref: 'row.Amount' }, op: 'lessOrEqual', right: 1000 }, { all: [{ what: 'file', op: 'notExists', left: { expr: { text: 'p+1', intent: 'The receipt.' } } }, { left: { ref: 'ok' }, op: 'equals', right: true }] }] },
    then: [step('d')], elseIf: [{ condition: { intent: 'The claim is urgent' }, steps: [step('e')] }], else: [step('f')] })] })]));
  inOrder(text, '**1** Does a.', '**2** Does b.', 'For each `row` in `claims`', '**2.1** Does c.', 'If `row.Amount` is at most 1000, or (the file "The receipt" does not exist and `ok` is true)', '**2.1.1** Does d.',
    'Otherwise, if the claim is urgent', '**2.1.2** Does e.', 'Otherwise', '**2.1.3** Does f.');
});

test('today and agreed are marked, and so is what an open question is about', () => {
  const text = summarize(doc([
    step('a', { kind: 'if', condition: { left: { ref: 'n' }, op: 'lessOrEqual', right: 5 }, then: [], agreed: { questions: ['q1'], condition: { left: { ref: 'n' }, op: 'lessThan', right: 5 } } }),
    step('b', { agreed: { questions: ['q1'], add: true } }), step('c', { agreed: { questions: ['q1'], remove: true } }), step('d')],
  { questions: [{ id: 'q1', status: 'answered', question: 'How many?', answer: 'Less' }, { id: 'q2', status: 'open', question: 'And d?', about: ['d'] }] }));
  inOrder(text, 'And d?', 'step 4', 'Today: if `n` is at most 5', 'Agreed (q1): if `n` is less than 5', '**2** Does b. **Agreed (q1): new step', '**3** Does c. **Agreed (q1): left out', '**4** Does d. *(open question q2)*');
});

test('every kind of step and every flow is shown', () => {
  const text = summarize(fixture('everything.v.json'));
  for (const id of ['Chart', 'States']) assert.match(text, new RegExp(`### ${id}`));
  for (const words of ['When `data.Id` is "A"', 'Branch 2', 'In every case, at the end', 'If the system fails', 'Up to 3 attempts', 'Goes on to step 2 of Chart when', 'Runs the flow Chart']) assert.ok(text.includes(words), words);
  assert.doesNotMatch(text, /undefined|\[object|null/);
});

test('an open question without an id is named as such', () => {
  assert.match(summarize(doc([step('a')], { questions: [{ question: 'Why?', about: ['a'] }] })), /open question without an id/);
});

test('nothing sensitive is printed', () => {
  for (const f of ['credential-value', 'sensitive-variable', 'sensitive-assigned', 'sensitive-call-argument', 'sensitive-typed-text']) assert.doesNotMatch(summarize(fixture('errors', `${f}.v.json`)), /made-up-secret/, f);
  const text = summarize(doc([
    step('a', { intent: 'Sets the password to Wel@ and the id.', impl: { action: 'var.set', args: { value: { expr: { language: 'vbnet', text: '"Wel@" + id', intent: 'Wel@ and the id' } } }, result: 'pass' } }),
    step('b', { kind: 'if', condition: { left: { ref: 'pass' }, op: 'equals', right: 'hunter22' }, then: [] }),
    step('c', { kind: 'throw', message: { expr: { language: 'vbnet', text: 'pass' } } }),
    step('d', { agreed: { questions: [], impl: { args: { text: 'hunter33' } } }, impl: { action: 'ui.type', target: { sensitive: true } } })],
  { rules: [{ id: 'r', text: 'The password is Wel@ and the id.', sensitive: true }], settings: [{ name: 'pin', value: '4711', sensitive: true, values: [{ environment: 'test', value: '4712' }] }],
    observations: [{ text: 'The pin 4711 is weak.' }] }, { variables: [{ name: 'pass', sensitive: true }, { name: 'id' }] }));
  assert.doesNotMatch(text, /Wel@|hunter|471/);
  assert.match(text, /\[hidden\]/);
});

test('command line: --out, exit codes, the input is never overwritten', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'v-'));
  const input = path.join(dir, 'a.v.json'), out = path.join(dir, 'a.v.md');
  fs.copyFileSync(path.join(FIXTURES, 'everything.v.json'), input);
  assert.equal(run(input, '--out', out).status, 0);
  assert.equal(fs.readFileSync(out, 'utf8'), run(input).stdout);
  assert.equal(run(input, '--out', input).status, 2);
  assert.equal(run(path.join(FIXTURES, 'errors', 'wrong-shape-list.v.json')).status, 1);
  for (const args of [[], [input, '--out'], [input, '--x'], [path.join(dir, 'absent')]]) assert.equal(run(...args).status, 2);
  fs.rmSync(dir, { recursive: true });
});

const DEMO = path.resolve(__dirname, '../../../../../tracto/demo/uipath-to-v');
const written = fs.existsSync(DEMO) ? fs.readdirSync(DEMO, { withFileTypes: true }).filter((d) => d.isDirectory())
  .flatMap((d) => fs.readdirSync(path.join(DEMO, d.name)).filter((f) => f.endsWith('.v.json')).map((f) => path.join(DEMO, d.name, f))) : [];
test('hand-written documents are summarized without leaking the password rule', { skip: written.length ? false : `no documents in ${DEMO}` }, () => {
  for (const file of written) {
    const v = JSON.parse(fs.readFileSync(file, 'utf8')), text = summarize(v);
    assert.doesNotMatch(text, /Wel@|undefined|\[object/, file);
    for (const q of v.questions) assert.ok(text.includes(`**${q.id}**`), q.id);
    const count = (steps) => (Array.isArray(steps) ? steps : []).reduce((n, s) => n + 1 + ['steps', 'then', 'else', 'finally'].reduce((m, k) => m + count(s[k]), 0) + ['elseIf', 'catch'].reduce((m, k) => m + (s[k] || []).reduce((x, b) => x + count(b.steps), 0), 0), 0);
    assert.equal((text.match(/^ *- \*\*[\d.]+\*\* /gm) || []).length, v.flows.reduce((n, f) => n + count(f.steps), 0), file);
  }
});

test('agreed changes of a flow and of entries outside the steps are shown, sensitive ones without their value', () => {
  const text = summarize(doc([step('s1')], {
    triggers: [{ kind: 'mail' }, { kind: 'manual', agreed: { questions: ['q2'], kind: 'schedule', time: '08:00' } }],
    settings: [{ name: 'Limit', value: 5000, agreed: { questions: ['q1'], value: 2500 } }, { name: 'Code', sensitive: true, agreed: { questions: ['q1'], value: 'abc-xyz' } }],
  }, { agreed: { questions: ['q3'], steps: [step('r', { kind: 'retry', count: 3, intent: 'Try the whole flow again.', steps: [step('s1')] })] } }));
  inOrder(text, 'when a mail arrives', 'q3', 'Try the whole flow again.', '## Agreed changes outside the steps', 'q2', '08:00', 'Limit', 'q1', '2500');
  assert.ok(!text.includes('abc-xyz'));
});

test('a decision of a flowchart shows its ways out, not an empty branch', () => {
  const text = summarize(doc([], {}, { type: 'flowchart', nodes: [step('n1', { kind: 'if', condition: { left: { ref: 'ok' }, op: 'equals', right: true }, transitions: [{ to: 'n2', intent: 'It is fine.' }] }), step('n2')] }));
  assert.ok(!text.includes('nothing is done'), text);
  inOrder(text, 'Does n1.', 'It is fine', 'Does n2.');
});

test('expressions in applications, files and settings, and the note of a setting, are shown', () => {
  const expr = { expr: { language: 'vbnet', text: '"file:///" + FullPath + "/portal.html"', intent: 'The page in the bot folder' } };
  const text = summarize(doc([step('s1')], { applications: [{ id: 'a', title: 'Portal', url: expr, path: expr }], files: [{ id: 'f', path: expr }], settings: [{ name: 'Limit', value: expr, note: 'Read once.' }] }));
  inOrder(text, 'Portal', 'The page in the bot folder', '## Files', 'The page in the bot folder', '## Settings', 'The page in the bot folder', 'Read once');
  const bare = { expr: { language: 'vbnet', text: '"a" + b' } };
  assert.ok(summarize(doc([step('s1')], { applications: [{ id: 'a', url: bare, path: bare }], files: [{ id: 'f', path: bare }], settings: [{ name: 'L', value: bare }] })).includes('## Settings'));
});

test('how the bot runs, where files live and who does manual work are shown', () => {
  const text = summarize(doc([{ id: 's1', kind: 'manual', intent: 'Decides.', by: 'manager', options: ['Approve', 'Reject'] }], {
    run: { usualItems: 20, maxItems: 200, onItemError: 'continue', overlap: false, culture: 'en-IN', timeZone: 'Asia/Kolkata' },
    triggers: [{ id: 't', kind: 'schedule', every: '15 minutes', timeZone: 'Asia/Kolkata' }],
    files: [{ id: 'f', path: 'a.xlsx', location: 'library', table: 'Claims' }],
  }));
  for (const part of ['every 15 minutes', 'usually 20', 'at most 200', 'An item that fails does not end the run', 'Only one run at a time', 'en-IN', 'Asia/Kolkata', 'In a document library', 'Table Claims', 'done by manager: Approve, Reject']) assert.ok(text.includes(part), `"${part}" is missing in\n${text}`);
});
