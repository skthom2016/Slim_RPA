const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const { validateText, check, SCHEMA } = require('./validate-v.js');

const SCRIPT = path.join(__dirname, 'validate-v.js');
const FIXTURES = path.join(__dirname, 'test-fixtures');
const read = (...p) => fs.readFileSync(path.join(FIXTURES, ...p), 'utf8');
const run = (...args) => spawnSync(process.execPath, [SCRIPT, ...args], { encoding: 'utf8' });
const doc = (steps, rest = {}, flow = {}) => JSON.stringify({ vVersion: '0.1', process: { name: 'X' }, ...rest, flows: [{ id: 'Main', ...flow, steps }] });
const step = (id, rest) => ({ id, kind: 'action', intent: 'Does something.', trace: { file: 'Main.xaml', no: 2 }, ...rest });
const act = (id, action, args, rest) => step(id, { impl: { action, args, ...rest } });
const rules = (text) => { const r = validateText(text); return [...r.errors, ...r.warnings].map((f) => `${f.rule} ${f.id}`); };

// fixture: [rule, id of the step or entry, place, words of the message]
const ERRORS = {
  'duplicate-flow-id': ['duplicate-id', 'Main', 'flows[1].id', /flows\[0\]/],
  'duplicate-question-id': ['duplicate-id', 'q1', 'questions[1].id', /questions\[0\]/],
  'duplicate-entry-id': ['duplicate-id', 'claims', 'files[1].id', /files\[0\]/],
  'transition-unknown-target': ['unknown-target', 'st1', 'flows[0].states[0].transitions[0].to', /n9/],
  'transition-unknown-source': ['unknown-target', 'Main', 'flows[0].transitions[0].from', /st0/],
  'not-json': ['not-json', null, '', /comma or "\]"/],
  'version-missing': ['shape', null, 'vVersion', /missing/],
  'name-missing': ['shape', 'fixture', 'process.name', /missing/],
  'process-missing': ['shape', null, 'process', /missing/],
  'wrong-shape-field': ['shape', 's1', 'flows[0].steps[0].condition.op', /lessThan.*"smallerThan"/],
  'wrong-shape-value': ['shape', 's1', 'flows[0].steps[0].impl.args.message', /"ref".*"expr"/],
  'wrong-shape-list': ['shape', 's1', 'flows[0].steps[0].then', /must be a list/],
  'duplicate-step-id': ['duplicate-id', 's1', 'flows[0].steps[1].branches[0].steps[0].id', /flows\[0\]\.steps\[0\]/],
  'call-unknown-flow': ['unknown-flow', 's1', 'flows[0].steps[0].flow', /SendMial/],
  'question-unknown-entry': ['unknown-entry', 'q1', 'questions[0].about[0]', /s9/],
  'question-unknown-source': ['unknown-source', 'q1', 'questions[0].found[0].source', /pdd/],
  'proposed-unknown-place': ['unknown-entry', 'q1', 'questions[0].proposed.after', /s9/],
  'agreed-unknown-question': ['unknown-question', 's1', 'flows[0].steps[0].agreed.questions[0]', /q7/],
  'credential-value': ['fixed-secret', 'Portal-Login', 'credentials[0].password', /credential/],
  'sensitive-variable': ['fixed-secret', 'pass', 'flows[0].variables[0].default', /sensitive/],
  'sensitive-assigned': ['fixed-secret', 's1', 'flows[0].steps[0].impl.args.value', /sensitive/],
  'sensitive-call-argument': ['fixed-secret', 's1', 'flows[0].steps[0].args.in_Password', /sensitive/],
  'sensitive-typed-text': ['fixed-secret', 's1', 'flows[0].steps[0].impl.args.text', /sensitive/],
};
const WARNINGS = {
  'question-unknown-question': ['unknown-question', 'q1', 'questions[0].dependsOn[0]', /q7/],
  'rule-unknown-step': ['unknown-step', 'r1', 'rules[0].steps[1]', /s9/],
  'exception-unknown-step': ['unknown-step', 'e1', 'exceptions[0].steps[0]', /s9/],
  'observation-unknown-entry': ['unknown-entry', null, 'observations[0].about[1]', /s9/],
  'trace-unknown-source': ['unknown-source', 's1', 'flows[0].steps[0].trace[1].source', /sdd/],
  'answered-without-answer': ['answer-incomplete', 'q1', 'questions[0]', /no "answer"/],
  'answered-unconfirmed': ['answer-incomplete', 'q1', 'questions[0]', /no "confirmedBy"/],
  'dropped-without-reason': ['no-reason', 'q1', 'questions[0]', /reason/],
  'step-without-intent': ['no-intent', 's1', 'flows[0].steps[0]', /intent/],
  'step-without-trace': ['no-trace', 's1', 'flows[0].steps[0]', /trace/],
  'undeclared-ref': ['undeclared-ref', 's3', 'flows[0].steps[1].impl.args.message', /row\.Amount/],
  'undeclared-column': ['undeclared-ref', 's2', 'flows[0].steps[0].steps[0].impl.args.message', /Amuont/],
  'undeclared-file': ['undeclared-file', 's1', 'flows[0].steps[0].impl.args.file', /claims/],
  'undeclared-application': ['undeclared-application', 's1', 'flows[0].steps[0].impl.target.app', /portal/],
  'undeclared-connection': ['undeclared-connection', 's1', 'flows[0].steps[0].impl.args.connection', /mail/],
  'unknown-action': ['unknown-action', 's1', 'flows[0].steps[0].impl.action', /excel\.readRange/],
  'proposed-action': ['unknown-action', 's1', 'flows[0].steps[0].impl.action', /proposed/],
  'open-question': ['open-question', 'q1', 'questions[0]', /blocks/],
  'sensitive-logged': ['sensitive-logged', 's1', 'flows[0].steps[0].impl.args.message', /log/],
  'sensitive-stored': ['sensitive-stored', 's1', 'flows[0].steps[0].impl.args.value', /stor/],
  'sensitive-built': ['sensitive-built', 's1', 'flows[0].steps[0].impl.args.value', /sensitive/],
};
for (const [folder, level, table] of [['errors', 'errors', ERRORS], ['warnings', 'warnings', WARNINGS]]) {
  for (const [name, [rule, id, place, words]] of Object.entries(table)) {
    test(`${folder}/${name}`, () => {
      const result = validateText(read(folder, `${name}.v.json`));
      const other = level === 'errors' ? 'warnings' : 'errors';
      assert.deepEqual(result[level].map((f) => [f.rule, f.id, f.place]), [[rule, id, place]]);
      assert.deepEqual(result[other], []);
      const [found] = result[level];
      assert.match(found.message, words);
      assert.ok(found.line > 0);
      assert.doesNotMatch(JSON.stringify(result), /made-up-secret/);
    });
  }
  test(`every file in ${folder} is tested`, () => {
    assert.deepEqual(fs.readdirSync(path.join(FIXTURES, folder)).sort(), Object.keys(table).map((n) => `${n}.v.json`).sort());
  });
}

test('the two required fields are enough', () => assert.deepEqual(rules(read('minimum.v.json')), []));
test('every kind of step, scope and value passes without a finding', () => assert.deepEqual(rules(read('everything.v.json')), []));

test('the schema uses no keyword the checker does not know', () => {
  const known = new Set(['$schema', '$ref', '$defs', 'title', 'description', 'type', 'enum', 'pattern', 'required', 'properties', 'additionalProperties', 'items', 'anyOf', 'not']);
  const visit = (s) => {
    for (const k of Object.keys(s)) assert.ok(known.has(k), k);
    if (s.$ref) assert.ok(SCHEMA.$defs[s.$ref.replace('#/$defs/', '')], s.$ref);
    for (const v of [s.items, s.additionalProperties, s.not, ...(s.anyOf || []), ...Object.values(s.properties || {}), ...Object.values(s.$defs || {})]) if (v) visit(v);
  };
  visit(SCHEMA);
  assert.throws(() => check({ minLength: 1 }, 'x'), /minLength/);
});

test('findings are made in every place that holds steps', () => {
  const bad = (id) => step(id, { intent: undefined });
  const flows = [{ id: 'Main', steps: [
    step('a', { kind: 'if', then: [bad('1')], elseIf: [{ steps: [bad('2')] }], else: [bad('3')] }),
    step('b', { kind: 'switch', cases: [{ steps: [bad('4')] }], default: [bad('5')] }),
    step('c', { kind: 'parallel', branches: [[bad('6')], { steps: [bad('7')] }] }),
    step('d', { kind: 'try', steps: [bad('8')], catch: [{ steps: [bad('9')] }], finally: [bad('10')], agreed: { questions: [], finally: [bad('11')] } })] },
  { id: 'Chart', nodes: [{ ...bad('12'), transitions: [{ steps: [bad('13')] }] }] },
  { id: 'Machine', states: [{ id: 'x', intent: 'X', trace: {}, entry: [bad('14')], exit: [bad('15')], transitions: [{ steps: [bad('16')] }], states: [bad('17')] }], transitions: [{ steps: [bad('18')] }] }];
  const questions = [{ id: 'q', status: 'dropped', reason: 'Settled.', proposed: { ...bad('19'), kind: 'sequence', steps: [bad('20')] } }];
  const r = validateText(JSON.stringify({ vVersion: '0.1', process: { name: 'X' }, questions, flows }));
  assert.deepEqual(r.errors, []);
  assert.deepEqual(r.warnings.map((f) => +f.id).sort((a, b) => a - b), Array.from({ length: 20 }, (_, i) => i + 1));
});

test('an origin is checked in every section, but not inside the block of a source tool', () => {
  const trace = { source: 'gone' };
  const r = rules(JSON.stringify({ vVersion: '0.1', process: { name: 'X', trace }, sources: [], run: { trace }, files: [{ id: 'f', trace: [trace] }],
    flows: [{ id: 'Main', trace, variables: [{ name: 'v', trace }], steps: [step('s1', { kind: 'if', elseIf: [{ id: 'e', trace }], uipath: { trace } })] }] }));
  assert.deepEqual(r, ['X', null, 'f', 'Main', 'v', 'e'].map((id) => `unknown-source ${id}`));
});

test('a transition may lead to a state inside another state, and a rule may name an agreed or proposed step', () => {
  const state = (id, rest) => ({ id, intent: 'A state.', trace: {}, ...rest });
  assert.deepEqual(rules(JSON.stringify({ vVersion: '0.1', process: { name: 'X' }, rules: [{ id: 'r', steps: ['new', 'p'] }],
    questions: [{ id: 'q', status: 'dropped', reason: 'Settled.', proposed: step('p') }],
    flows: [{ id: 'M', states: [state('a', { transitions: [{ to: 'c' }] }), state('b', { states: [state('c', { transitions: [{ to: 'a' }] })], agreed: { steps: [step('new')] } })] }] })), []);
});

test('a name of another flow is not in scope, a setting and an input of the bot are', () => {
  const r = rules(JSON.stringify({ vVersion: '0.1', process: { name: 'X' }, inputs: [{ name: 'a' }], settings: [{ name: 'b' }], flows: [
    { id: 'One', variables: [{ name: 'c' }], steps: [act('s1', 'run.log', { message: { ref: 'a' } }), act('s2', 'run.log', { message: { ref: 'b' } })] },
    { id: 'Two', steps: [act('s3', 'run.log', { message: { ref: 'c' } })] }] }));
  assert.deepEqual(r, ['undeclared-ref s3']);
});

test('letter case of a name matters unless the source is Visual Basic', () => {
  const make = (language) => rules(doc([act('s1', 'run.log', { message: { ref: 'AMOUNT' } })], { process: { name: 'X', source: { language } } }, { variables: [{ name: 'amount' }] }));
  assert.deepEqual(make('vbnet'), []);
  assert.deepEqual(make('csharp'), ['undeclared-ref s1']);
});

test('a sensitive name inside a text, a member name or another key is not a leak', () => {
  const flow = { variables: [{ name: 'pass', sensitive: true }, { name: 'd', type: 'dictionary', sensitive: true, keys: ['Id', { name: 'Pin', sensitive: true }] }] };
  const log = (text, language = 'vbnet') => rules(doc([act('s1', 'run.log', { message: { expr: { language, text } } })], {}, flow));
  assert.deepEqual(log('"The pass is set"'), []);
  assert.deepEqual(log('test.pass'), []);
  assert.deepEqual(log('p.Replace("\\","/") + "pass"'), []);
  assert.deepEqual(log('"x" + d("Id")'), []);
  assert.deepEqual(log('"x" + d("Pin")'), ['sensitive-logged s1']);
  assert.deepEqual(log('String.Join(",", d.Values)'), ['sensitive-logged s1']);
  assert.deepEqual(log('$"code {pass}"', 'csharp'), ['sensitive-logged s1']);
});

test('a whole row with a sensitive column is stored', () => {
  const flow = { variables: [{ name: 't', type: 'table', columns: ['Id', { name: 'Pin', sensitive: true }] }] };
  assert.deepEqual(rules(doc([act('s1', 'excel.appendRange', { table: { ref: 't' } })], {}, flow)), ['sensitive-stored s1']);
  assert.deepEqual(rules(doc([act('s1', 'excel.writeCell', { value: { ref: 't.Id' } })], {}, flow)), []);
});

test('an expression that is only a text counts as a fixed value, an empty text does not', () => {
  const make = (value) => rules(doc([act('s1', 'var.set', { value }, { result: 'pass' })], {}, { variables: [{ name: 'pass', sensitive: true }] }));
  assert.deepEqual(make({ expr: { language: 'vbnet', text: '"abc"' } }), ['fixed-secret s1']);
  assert.deepEqual(make(''), []);
  assert.deepEqual(make({ expr: { language: 'vbnet', text: 'String.Empty' } }), []);
  assert.deepEqual(make({ ref: 'pass' }), []);
});

test('an expression that only passes a sensitive value on is not reported as making it', () => {
  const flow = { variables: [{ name: 'pass', sensitive: true }, { name: 'd', type: 'dictionary', sensitive: true }] };
  assert.deepEqual(rules(doc([act('s1', 'var.set', { value: { expr: { language: 'vbnet', text: 'New Dictionary From { {"Pin", pass} }' } } }, { result: 'd' })], {}, flow)), []);
});

test('what was agreed is checked like a step', () => {
  const q = { questions: [{ id: 'q1', status: 'answered', answer: 'Yes', confirmedBy: 'process owner' }] };
  const s = (agreed) => rules(doc([act('s1', 'email.send', {}, {}), act('s2', 'email.send', {}, {})].map((x, i) => (i ? { ...x, agreed: { questions: ['q1'], ...agreed } } : x)), q));
  assert.deepEqual(s({ impl: { args: { connection: 'mail', to: { ref: 'nobody' } } } }), ['undeclared-ref s2', 'undeclared-connection s2']);
  assert.deepEqual(s({ kind: 'call', flow: 'Gone' }), ['unknown-flow s2']);
  assert.deepEqual(s({ then: [step('s1')] }), ['duplicate-id s1']);
});

test('broken shapes in every section are reported without a crash', () => {
  for (const key of Object.keys(SCHEMA.properties)) for (const wrong of [7, [7], [[]], null, { a: 1 }]) {
    const r = validateText(JSON.stringify({ vVersion: '0.1', process: { name: 'X' }, [key]: wrong }));
    const objects = ['process', 'scope', 'run', 'framework', 'logging'];
    if (!(objects.includes(key) && key !== 'process' && wrong && wrong.a)) assert.ok(r.errors.length, `${key} ${JSON.stringify(wrong)}`);
  }
  for (const key of Object.keys(SCHEMA.$defs.step.properties)) for (const wrong of [[7], null, { ref: 7 }]) validateText(doc([{ id: 's1', [key]: wrong }]));
  for (const text of ['7', 'null', '[]', '"x"', '']) assert.ok(validateText(text).errors.length, text);
});

test('command line: exit codes and --json', () => {
  assert.equal(run(path.join(FIXTURES, 'minimum.v.json')).status, 0);
  const warned = run(path.join(FIXTURES, 'warnings', 'open-question.v.json'));
  assert.equal(warned.status, 0);
  assert.match(warned.stdout, /0 errors, 1 warning/);
  const failed = run(path.join(FIXTURES, 'errors', 'call-unknown-flow.v.json'), '--json');
  assert.equal(failed.status, 1);
  assert.equal(JSON.parse(failed.stdout).errors[0].id, 's1');
  assert.equal(run(path.join(FIXTURES, 'errors', 'not-json.v.json')).status, 1);
  for (const args of [[], ['a', 'b'], ['--what', 'a'], [path.join(FIXTURES, 'absent.v.json')], [FIXTURES]]) {
    const r = run(...args);
    assert.equal(r.status, 2, args.join(' '));
    assert.ok(r.stderr.trim());
    assert.doesNotMatch(r.stderr, /\n\s+at /);
  }
  const deep = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'v-')), 'deep.v.json');
  fs.writeFileSync(deep, '['.repeat(200000) + ']'.repeat(200000));
  assert.equal(run(deep).status, 2);
  fs.rmSync(path.dirname(deep), { recursive: true });
});

// The hand-written documents live in the repository of the plugin, not in an installed plugin.
const DEMO = path.resolve(__dirname, '../../../../../tracto/demo/uipath-to-v');
const written = fs.existsSync(DEMO) ? fs.readdirSync(DEMO, { withFileTypes: true }).filter((d) => d.isDirectory())
  .flatMap((d) => fs.readdirSync(path.join(DEMO, d.name)).filter((f) => f.endsWith('.v.json')).map((f) => path.join(DEMO, d.name, f))) : [];
test('hand-written documents pass without errors', { skip: written.length ? false : `no documents in ${DEMO}` }, async (t) => {
  for (const file of written) await t.test(path.basename(file), () => assert.deepEqual(validateText(fs.readFileSync(file, 'utf8')).errors, []));
});

test('a credential is named by its id; any other text beside a sensitive result is reported', () => {
  const at = (id) => rules(doc([act('s1', 'credential.get', { credential: id }, { result: 'pass' })], { credentials: [{ id: 'erp', name: 'ERP_Login', kind: 'login' }] }, { variables: [{ name: 'pass', type: 'text', sensitive: true }] }));
  assert.deepEqual(at('erp'), []);
  assert.deepEqual(at('ERP_Login'), []);
  assert.ok(at('not-declared').some((r) => r.startsWith('fixed-secret')));
  const plain = rules(doc([act('s1', 'credential.get', { credential: 'nowhere' })], {}));
  assert.deepEqual(plain, ['undeclared-credential s1']);
});

test('triggers by mail and file, and the trigger of a transition, are accepted', () => {
  const flow = { type: 'stateMachine', states: [{ ...step('a'), kind: undefined, initial: true, transitions: [{ to: 'b', trigger: [step('t1', { impl: { action: 'run.delay', args: { ms: 5 } } })] }] }, { ...step('b'), kind: undefined, final: true }] };
  assert.deepEqual(rules(doc([], { triggers: [{ kind: 'mail' }, { kind: 'file' }] }, flow)), []);
  assert.ok(rules(doc([], {}, { ...flow, states: [{ id: 'a', transitions: [{ to: 'a', trigger: 5 }] }] })).some((r) => r.startsWith('shape')));
});

test('a flow, a setting, a rule or a trigger may have an agreed change; its questions must exist', () => {
  const q = { id: 'q1', question: 'Which?', status: 'answered', answer: 'x', confirmedBy: 'process owner' };
  const good = { questions: [q], settings: [{ name: 'Limit', value: 5000, agreed: { questions: ['q1'], value: 2500 } }] };
  const around = { agreed: { questions: ['q1'], steps: [step('r', { kind: 'retry', count: 3, steps: [step('s1')] })] } };
  assert.deepEqual(rules(doc([step('s1')], good, around)), []);
  const bad = rules(doc([step('s1')], { questions: [q], triggers: [{ id: 't', kind: 'manual', agreed: { questions: ['q9'], kind: 'schedule' } }] }, { agreed: { questions: ['q8'], steps: [] } }));
  assert.deepEqual(bad.map((r) => r.split(' ')[0]), ['unknown-question', 'unknown-question']);
});

test('the optional fields for location, limits and manual work are checked for shape', () => {
  const check = (rest) => {
    const file = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'v-')), 'x.v.json');
    fs.writeFileSync(file, JSON.stringify({ vVersion: '0.1', process: { name: 'X' }, ...rest }));
    return spawnSync(process.execPath, [path.join(__dirname, 'validate-v.js'), file], { encoding: 'utf8' }).status;
  };
  assert.equal(check({ files: [{ id: 'f', location: 'library', table: 'T' }], run: { maxItems: 5, onItemError: 'stop' } }), 0);
  assert.equal(check({ files: [{ id: 'f', location: 'cloud' }] }), 1);
  assert.equal(check({ run: { onItemError: 'maybe' } }), 1);
});
