// Run: node --test read-uipath.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const zlib = require('node:zlib');
const { spawnSync } = require('node:child_process');

const SCRIPT = path.join(__dirname, 'read-uipath.js');
const SHAPES = path.join(__dirname, 'test-fixtures', 'shapes');
const SAMPLES = path.join(__dirname, '..', '..', '..', '..', '..', 'tracto', 'demo', 'uipath-to-v');
const EXPENSE = path.join(SAMPLES, 'expense-approval');
const ONBOARD = path.join(SAMPLES, 'employee-onboarding');
const EXPENSE_PKG = path.join(EXPENSE, 'ExpenseApproval.1.0.10.nupkg');
const ONBOARD_PKG = path.join(ONBOARD, 'EmployeeOnboarding.1.0.3.nupkg');

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'read-uipath-'));
test.after(() => fs.rmSync(tmp, { recursive: true, force: true }));

function run(...args) {
  const r = spawnSync(process.execPath, [SCRIPT, ...args], { encoding: 'utf8', maxBuffer: 1 << 28 });
  return { code: r.status, err: r.stderr, out: r.stdout, json: r.stdout ? JSON.parse(r.stdout) : null };
}
function read(input, code = 0) {
  const r = run(input);
  assert.strictEqual(r.code, code, r.err);
  return r.json;
}
const flat = (a) => (a ? [a, ...a.children.flatMap(flat)] : []);
const wf = (doc, file) => doc.workflows.find((w) => w.file === file);
const list = (doc, file) => flat(wf(doc, file).root).sort((a, b) => a.no - b.no);
const byName = (doc, file, name) => list(doc, file).find((a) => a.displayName === name);

// entries: [name, text or Buffer, { size: declared size }]
function zip(file, entries) {
  const parts = [], central = [];
  let at = 0;
  for (const [name, content, opt = {}] of entries) {
    const data = Buffer.from(content), packed = zlib.deflateRawSync(data), n = Buffer.from(name);
    const h = Buffer.alloc(30);
    h.writeUInt32LE(0x04034b50, 0); h.writeUInt16LE(20, 4); h.writeUInt16LE(8, 8);
    h.writeUInt32LE(zlib.crc32(data), 14); h.writeUInt32LE(packed.length, 18); h.writeUInt32LE(opt.size ?? data.length, 22); h.writeUInt16LE(n.length, 26);
    const c = Buffer.alloc(46);
    c.writeUInt32LE(0x02014b50, 0); c.writeUInt16LE(8, 10);
    c.writeUInt32LE(zlib.crc32(data), 16); c.writeUInt32LE(packed.length, 20); c.writeUInt32LE(opt.size ?? data.length, 24); c.writeUInt16LE(n.length, 28); c.writeUInt32LE(at, 42);
    parts.push(h, n, packed); central.push(c, n);
    at += 30 + n.length + packed.length;
  }
  const dir = Buffer.concat(central), end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(entries.length, 8); end.writeUInt16LE(entries.length, 10); end.writeUInt32LE(dir.length, 12); end.writeUInt32LE(at, 16);
  const p = path.join(tmp, file);
  fs.writeFileSync(p, Buffer.concat([...parts, dir, end]));
  return p;
}
const NS = 'xmlns="http://schemas.microsoft.com/netfx/2009/xaml/activities" xmlns:x="http://schemas.microsoft.com/winfx/2006/xaml" xmlns:ui="http://schemas.uipath.com/workflow/activities"';
const SMALL = `<Activity ${NS}><Sequence DisplayName="S" /></Activity>`;
const project = (name) => JSON.stringify({ name, main: 'Main.xaml', dependencies: {} });

// ---- the two real samples --------------------------------------------------

function expenseList() {
  const files = { M: 'Main.xaml', S: 'SendMail.xaml', A: 'AppendReport.xaml' };
  const text = fs.readFileSync(path.join(EXPENSE, 'analysis.md'), 'utf8');
  return [...text.matchAll(/^\s*([MSA])(\d+) (\w+): (.+?)(?: \[(Then|Else) branch\]| \[(loop body)\])?\r?$/gm)]
    .map((m) => ({ file: files[m[1]], no: +m[2], type: m[3], displayName: m[4], branch: m[5] || (m[6] ? 'Body' : null) }));
}
function onboardingList() {
  const out = [];
  let file;
  for (const line of fs.readFileSync(path.join(ONBOARD, 'analysis.md'), 'utf8').split(/\r?\n/)) {
    const h = line.match(/^## Workflow: (.+)$/);
    if (h) file = h[1];
    const m = line.match(/^\| (\d+) \| (root|\d+)(?:, (\w+))? \| `(?:ui:)?(\w+)` \| .+? \| (.+) \| `(\w+)` \|$/);
    if (m) out.push({ file, no: +m[1], parent: m[2] === 'root' ? null : +m[2], branch: m[3] || (m[2] === '6' && file === 'Main.xaml' ? 'Body' : null), type: m[4], displayName: m[5], idRef: m[6] });
  }
  return out;
}
const pick = (rows, keys) => rows.map((r) => Object.fromEntries(keys.map((k) => [k, r[k] ?? null])));
function listed(doc) {
  const out = [];
  const visit = (file, a, parent) => { out.push({ file, parent, ...a }); a.children.forEach((c) => visit(file, c, a.no)); };
  doc.workflows.forEach((w) => visit(w.file, w.root, null));
  return out;
}
const sorted = (rows) => rows.sort((a, b) => a.file.localeCompare(b.file) || a.no - b.no);

test('ExpenseApproval: 63 activities, equal to the analysis', () => {
  const doc = read(EXPENSE_PKG), want = expenseList(), keys = ['file', 'no', 'type', 'displayName', 'branch'];
  assert.strictEqual(want.length, 63);
  assert.strictEqual(doc.activityCount, 63);
  assert.deepStrictEqual(pick(sorted(listed(doc)), keys), pick(sorted(want), keys));
  assert.deepStrictEqual(doc.warnings, []);
  assert.strictEqual(wf(doc, 'Main.xaml').variables.length, 18);
  assert.ok(wf(doc, 'Main.xaml').variables.every((v) => v.scope === 1));
  assert.deepStrictEqual(wf(doc, 'SendMail.xaml').arguments.map((a) => [a.name, a.direction, a.type]), [['in_To', 'In', 'x:String'], ['in_Subject', 'In', 'x:String'], ['in_Body', 'In', 'x:String']]);
  const main = list(doc, 'Main.xaml');
  assert.deepStrictEqual(main[3].properties.Range, { kind: 'text', text: '', type: 'x:String', direction: 'In' });
  assert.deepStrictEqual(main[3].properties.Password, { kind: 'null' });
  assert.deepStrictEqual(main[23].properties.Condition, { kind: 'expression', text: 'amount <= 1000', language: 'vbnet' });
  assert.strictEqual(main[34].properties.Arguments.items[0].key, 'in_To');
  assert.strictEqual(list(doc, 'SendMail.xaml')[1].package, 'UiPath.GSuite.Activities');
  assert.strictEqual(main[3].package, 'UiPath.Excel.Activities');
  assert.deepStrictEqual(doc.invokes.map((i) => [i.no, i.target, i.status]), [[35, 'SendMail.xaml', 'found'], [50, 'SendMail.xaml', 'found'], [52, 'AppendReport.xaml', 'found']]);
});

test('EmployeeOnboarding: 44 activities, equal to the analysis', () => {
  const doc = read(ONBOARD_PKG), want = onboardingList(), keys = ['file', 'no', 'parent', 'branch', 'type', 'displayName', 'idRef'];
  assert.strictEqual(want.length, 44);
  assert.strictEqual(doc.activityCount, 44);
  assert.deepStrictEqual(pick(sorted(listed(doc)), keys), pick(sorted(want), keys));
  assert.deepStrictEqual(doc.warnings, []);
  const on = wf(doc, 'OnboardEmployee.xaml');
  assert.strictEqual(on.arguments[0].annotation, 'Employee full name.');
  assert.match(on.root.annotation, /^Opens the local HR/);
  assert.strictEqual(on.root.children[1].properties.Target.properties.Selector.text, "<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='empName' tag='INPUT' />");
  assert.strictEqual(doc.package.id, 'EmployeeOnboarding');
  assert.deepStrictEqual(doc.dependencies.find((d) => /UIAutomation/.test(d.name)), { name: 'UiPath.UIAutomation.Activities.Runtime', version: '24.10.7', written: '[24.10.7]', exact: true });
  assert.ok(doc.settings.some((s) => s.profile === 'Release' && s.values['UiPath.System.Activities.LogMessage.Level'] === 'Info'));
  assert.strictEqual(doc.entryPoints.entryPoints[0].filePath, 'Main.xaml');
});

test('a project folder gives the same workflows as its package', () => {
  assert.deepStrictEqual(read(path.join(EXPENSE, 'source')).workflows, read(EXPENSE_PKG).workflows);
  assert.deepStrictEqual(read(path.join(ONBOARD, 'source', 'content')).workflows, read(ONBOARD_PKG).workflows);
});

// ---- hand-made shapes ------------------------------------------------------

test('prefixes, entities, CDATA, C#, child-element values, argument defaults', () => {
  const doc = read(SHAPES), w = wf(doc, 'Main.xaml'), a = list(doc, 'Main.xaml');
  assert.strictEqual(w.root.displayName, 'Main \u2014 "A"');
  assert.strictEqual(w.root.idRef, 'Sequence_9');
  assert.strictEqual(w.root.annotation, 'Note as an element');
  assert.deepStrictEqual(a.map((x) => x.type), ['Sequence', 'Assign', 'LogMessage', 'InvokeWorkflowFile', 'InvokeWorkflowFile', 'InvokeWorkflowFile', 'CommentOut', 'Sequence', 'Delay']);
  assert.deepStrictEqual(a[1].properties.Value, { kind: 'expression', text: 'a < b && c ? "x" : "y"', language: 'csharp', type: 'x:String', direction: 'In' });
  assert.deepStrictEqual(a[2].properties, { Level: { kind: 'null' }, Message: { kind: 'expression', text: 'text', language: 'csharp' } });
  assert.deepStrictEqual(a.map((x) => !!x.disabled), [false, false, false, false, false, false, false, true, true]);
  assert.deepStrictEqual(w.arguments.map((x) => [x.name, x.direction, x.type, x.default?.text, x.annotation]), [['in_Limit', 'In', 'x:Int32', '5', 'Highest & last'], ['io_State', 'InOut', 'x:String', 'start', undefined], ['out_Text', 'Out', 'x:String', undefined, undefined]]);
  assert.deepStrictEqual(w.variables.map((v) => [v.name, v.scope, v.default.kind, v.default.text]), [['text', 1, 'text', 'a[1]'], ['count', 1, 'text', '3']]);
  assert.deepStrictEqual(doc.codedFiles, ['Coded.cs']);
});

test('invoked workflows: found, missing and computed', () => {
  const doc = read(SHAPES);
  assert.deepStrictEqual(doc.invokes.map((i) => i.status), ['found', 'missing', 'expression']);
  assert.ok(doc.warnings.some((w) => /Sub\/Gone\.xaml/.test(w)));
  assert.ok(doc.warnings.some((w) => /folder \+ name/.test(w)));
});

test('flowchart nodes and links', () => {
  const doc = read(SHAPES), chart = wf(doc, 'Flow.xaml').root;
  assert.deepStrictEqual(chart.children.map((c) => [c.no, c.kind, c.displayName]), [[2, 'activity', 'First'], [3, 'node', 'Enough?'], [4, 'node', 'Which'], [5, 'activity', 'Other'], [6, 'activity', 'Kind A']]);
  const f = chart.flowchart;
  assert.strictEqual(f.start, '__ReferenceID0');
  const n = Object.fromEntries(f.nodes.map((x) => [x.id.slice(-1), x]));
  assert.strictEqual(f.nodes.length, 5);
  assert.deepStrictEqual([n[0].action, n[0].next], [2, '__ReferenceID1']);
  assert.deepStrictEqual([n[1].no, n[1].true, n[1].false], [3, '__ReferenceID2', '__ReferenceID0']);
  assert.deepStrictEqual([n[2].default, n[2].cases], ['__ReferenceID3', [{ key: 'A', to: '__ReferenceID4' }, { key: 'B', to: '__ReferenceID0' }]]);
  assert.strictEqual(chart.children[1].properties.Condition.text, 'n > 3');
});

test('a very long flowchart, nested the way Studio writes it', () => {
  const n = 1500;
  let xml = '';
  for (let i = 0; i < n; i++) xml += `<FlowStep x:Name="r${i}"><Assign DisplayName="a${i}" />` + (i < n - 1 ? '<FlowStep.Next>' : '');
  for (let i = n - 1; i >= 0; i--) xml += (i < n - 1 ? '</FlowStep.Next>' : '') + '</FlowStep>';
  const doc = read(zip('long.zip', [['project.json', project('Long')], ['Main.xaml', `<Activity ${NS}><Flowchart>${xml}</Flowchart></Activity>`]]));
  assert.strictEqual(doc.activityCount, n + 1);
  assert.strictEqual(doc.workflows[0].root.flowchart.nodes[n - 2].next, `r${n - 1}`);
});

test('state machine states and transitions', () => {
  const doc = read(SHAPES), w = wf(doc, 'States.xaml'), m = w.root.stateMachine, id = (name) => byName(doc, 'States.xaml', name).no;
  assert.strictEqual(m.initial, '__ReferenceID0');
  assert.deepStrictEqual(m.states.map((s) => [s.id, s.no, s.displayName, s.final]), [['__ReferenceID0', id('Init'), 'Init', false], ['__ReferenceID1', id('End'), 'End', true]]);
  assert.deepStrictEqual([m.states[0].entry, m.states[0].exit], [id('Enter init'), id('Leave init')]);
  assert.deepStrictEqual(m.transitions.map((t) => [t.no, t.from, t.to, t.trigger, t.action, t.condition?.text]), [[id('Ready'), '__ReferenceID0', '__ReferenceID1', id('Wait'), id('On ready'), 'ok'], [id('Again'), '__ReferenceID0', '__ReferenceID0', undefined, undefined, undefined]]);
  assert.deepStrictEqual(w.variables.map((v) => [v.name, v.scope]), [['left', id('End')]]);
  assert.deepStrictEqual(list(doc, 'States.xaml').map((a) => a.no), [1, 2, 3, 4, 5, 6, 7, 8, 9]);
});

test('Try Catch and Switch branches, empty ones included', () => {
  const doc = read(SHAPES), a = (n) => byName(doc, 'Blocks.xaml', n);
  assert.strictEqual(a('Work').branch, 'Try');
  assert.strictEqual(a('Clean up').branch, 'Finally');
  assert.deepStrictEqual([a('Pass on').branch, a('Pass on').exceptionType], ['Catch', 'ui:BusinessRuleException']);
  assert.deepStrictEqual(a('Guard').branches.filter((b) => b.name === 'Catch').map((b) => [b.exceptionType, b.activities.length, b.items?.[0].name]), [['ui:BusinessRuleException', 1, 'ex'], ['s:Exception', 0, undefined]]);
  assert.strictEqual(a('Any').branch, 'Default');
  assert.deepStrictEqual([a('Case A'), a('Case B')].map((x) => [x.branch, x.branchKey]), [['Case', 'A'], ['Case', 'B']]);
  assert.deepStrictEqual(a('Route').branches.map((b) => [b.name, b.key, b.activities.length]), [['Default', undefined, 1], ['Case', 'A', 1], ['Case', 'B', 1], ['Case', 'C', 0]]);
  assert.strictEqual(list(doc, 'Blocks.xaml').length, 9);
});

test('unknown activities are listed; doubtful elements are named in a warning', () => {
  const doc = read(SHAPES), a = list(doc, 'Unknown.xaml');
  assert.deepStrictEqual(a.map((x) => x.type), ['Sequence', 'Stamp', 'Scope', 'Ring', 'Named', 'Sequence', 'Plain']);
  assert.strictEqual(a[1].package, 'Acme.Activities');
  assert.deepStrictEqual(a.map((x) => !!x.unsure), [false, false, false, false, true, false, false]);
  const o = a[2].properties.Options;
  assert.deepStrictEqual([o.kind, o.type, o.properties.Speed.kind], ['object', 'ScopeOptions', 'expression']);
  assert.deepStrictEqual(o.properties.Names.items, [{ kind: 'text', text: '[one]', type: 'x:String' }]);
  assert.deepStrictEqual([a[5].branch, a[5].path], ['Then', 'Parts/Part/Then']);
  assert.strictEqual(a[2].properties.Parts.properties.Condition.text, 'a');
  assert.ok(doc.warnings.some((w) => /Named/.test(w)));
  assert.ok(doc.warnings.some((w) => /ScopeOptions/.test(w)));
});

test('modern UI shapes: targets are settings, engines and bodies are activities', () => {
  const uix = 'xmlns:uix="http://schemas.uipath.com/workflow/activities/uix" xmlns:sap2010="http://schemas.microsoft.com/netfx/2010/xaml/activities/presentation"';
  const id = (n) => `sap2010:WorkflowViewState.IdRef="${n}"`;
  const doc = read(zip('modern.zip', [['P/project.json', project('Modern')], ['P/Main.xaml', `<Activity ${NS} ${uix}><uix:NApplicationCard DisplayName="Use" ${id('NApplicationCard_1')}>
    <uix:NApplicationCard.Body><ActivityAction x:TypeArguments="x:Object"><ActivityAction.Argument><DelegateInArgument x:TypeArguments="x:Object" Name="WSSessionData" /></ActivityAction.Argument>
      <Sequence DisplayName="Do" ${id('Sequence_1')}><uix:NClick DisplayName="Click OK" ${id('NClick_1')}><uix:NClick.Target><uix:TargetAnchorable FullSelectorArgument="&lt;wnd /&gt;" /></uix:NClick.Target></uix:NClick></Sequence></ActivityAction></uix:NApplicationCard.Body>
    <uix:NApplicationCard.OCREngine><ActivityFunc x:TypeArguments="x:Object, x:Object"><uix:SomeOCR ${id('SomeOCR_1')} /></ActivityFunc></uix:NApplicationCard.OCREngine>
    <uix:NApplicationCard.TargetApp><uix:TargetApp Selector="&lt;wnd app='a.exe' /&gt;" /></uix:NApplicationCard.TargetApp></uix:NApplicationCard></Activity>`]]));
  assert.strictEqual(doc.projectRoot, 'P/');
  assert.deepStrictEqual(list(doc, 'Main.xaml').map((a) => [a.no, a.type, a.branch]), [[1, 'NApplicationCard', undefined], [2, 'Sequence', 'Body'], [3, 'NClick', undefined], [4, 'SomeOCR', 'OCREngine']]);
  assert.strictEqual(list(doc, 'Main.xaml')[2].properties.Target.properties.FullSelectorArgument.text, '<wnd />');
  assert.deepStrictEqual(doc.warnings, []);
});

test('an activity in an unexpected place is still listed, and --check asks for it', () => {
  const odd = `<Activity x:Class="Main" ${NS} xmlns:this="clr-namespace:"><x:Members><x:Property Name="a" Type="InArgument(x:String)" /></x:Members><this:Main.a><InArgument x:TypeArguments="x:String"><ui:GetRobotAsset DisplayName="Odd" /></InArgument></this:Main.a><Sequence DisplayName="S" /></Activity>`;
  const p = zip('odd.zip', [['project.json', project('Odd')], ['Main.xaml', odd]]), doc = read(p);
  assert.deepStrictEqual([doc.activityCount, doc.workflows[0].extraRoots[0].displayName], [2, 'Odd']);
  assert.deepStrictEqual(check({ flows: [{ trace: { file: 'Main.xaml', no: 2 } }] }, p).json.untraced.map((u) => u.no), [1]);
});

// ---- packages --------------------------------------------------------------

test('compiled files only: a clear message and exit code 2', () => {
  const r = run(zip('Lib.1.0.0.nupkg', [['Lib.nuspec', '<package><metadata><id>Lib</id></metadata></package>'], ['lib/net6.0/Lib.dll', 'MZ']]));
  assert.strictEqual(r.code, 2);
  assert.match(r.err, /only compiled files/);
  assert.strictEqual(r.out, '');
});

test('path traversal entries are not read and are reported', () => {
  const doc = read(zip('evil.zip', [['project.json', project('Evil')], ['Main.xaml', SMALL], ['../../out.xaml', SMALL], ['C:\\x.xaml', SMALL], ['%2e%2e/enc.xaml', SMALL], ['/abs.xaml', SMALL]]));
  assert.deepStrictEqual(doc.workflows.map((w) => w.file), ['%2e%2e/enc.xaml', 'Main.xaml']);
  assert.strictEqual(doc.ignored.filter((i) => /unsafe path/.test(i.reason)).length, 3);
  assert.ok(!fs.existsSync(path.join(tmp, '..', 'out.xaml')));
  const pkg = read(zip('evil.nupkg', [['E.nuspec', '<package/>'], ['content/project.json', project('E')], ['content/Main.xaml', SMALL], ['%2e%2e/enc.xaml', SMALL]]));
  assert.strictEqual(pkg.ignored.filter((i) => /unsafe path/.test(i.reason)).length, 1);
});

test('zip bomb: refused at the size limit, also when the declared size lies', () => {
  const big = Buffer.alloc(70 * 1024 * 1024, 32);
  for (const opt of [{}, { size: 100 }]) {
    const r = run(zip('bomb.zip', [['project.json', project('B')], ['Main.xaml', big, opt]]));
    assert.strictEqual(r.code, 2);
    assert.match(r.err, /too large|larger than/);
  }
});

test('nested package in .publish is ignored; names are decoded; UTF-16 and BOM are read', () => {
  const doc = read(zip('Two.nupkg', [
    ['Two.nuspec', '\ufeff<?xml version="1.0"?><package><metadata><id>Two</id><version>2.0.0</version></metadata></package>'],
    ['content/project.json', '\ufeff' + project('Two')], ['content/Main.xaml', '\ufeff' + SMALL],
    ['content/My%20Sub/A%20B.xaml', Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from(SMALL, 'utf16le')])],
    ['content/.publish/Two.1.0.0.nupkg', 'old'], ['content/.publish/x/Main.xaml', SMALL], ['lib/net6.0/Two.dll', 'MZ']]));
  assert.deepStrictEqual(doc.workflows.map((w) => w.file), ['Main.xaml', 'My Sub/A B.xaml']);
  assert.strictEqual(doc.activityCount, 2);
  assert.strictEqual(doc.ignored.find((i) => i.file === 'content/.publish/').files, 2);
});

test('legacy package with workflows under lib/', () => {
  const doc = read(zip('Old.nupkg', [['Old.nuspec', '<package/>'], ['lib/net45/project.json', project('Old')], ['lib/net45/Main.xaml', SMALL], ['lib/net45/Sub/X.xaml', SMALL], ['lib/net45/Old.dll', 'MZ']]));
  assert.strictEqual(doc.projectRoot, 'lib/net45/');
  assert.deepStrictEqual(doc.workflows.map((w) => w.file), ['Main.xaml', 'Sub/X.xaml']);
});

test('corrupt input: not a zip, cut short, bad checksum, bad workflow, a project that is not there', () => {
  const p = path.join(tmp, 'bad.nupkg');
  fs.writeFileSync(p, 'not a zip');
  assert.strictEqual(run(p).code, 2);
  const whole = fs.readFileSync(EXPENSE_PKG);
  fs.writeFileSync(p, whole.subarray(0, whole.length / 2));
  assert.strictEqual(run(p).code, 2);
  assert.strictEqual(run(path.join(tmp, 'none.nupkg')).code, 2);
  const z = zip('crc.zip', [['project.json', project('C')], ['Main.xaml', SMALL]]);
  const b = fs.readFileSync(z);
  b.writeUInt32LE(1, b.indexOf(Buffer.from([0x50, 0x4b, 1, 2]), b.indexOf(Buffer.from([0x50, 0x4b, 1, 2])) + 4) + 16);
  fs.writeFileSync(z, b);
  assert.strictEqual(run(z).code, 2);
  for (const bad of ['<Activity><Sequence></Activity>', '<Activity', '', `<!DOCTYPE a [<!ENTITY b "c">]>${SMALL}`]) {
    const doc = read(zip('badwf.zip', [['project.json', project('W')], ['Main.xaml', SMALL], ['Bad.xaml', bad]]), 1);
    assert.ok(wf(doc, 'Bad.xaml').error, bad);
    assert.strictEqual(wf(doc, 'Main.xaml').activityCount, 1);
  }
});

test('the input is left as it was and --out into a project folder is refused', () => {
  const dir = path.join(tmp, 'proj');
  fs.cpSync(SHAPES, dir, { recursive: true });
  const before = fs.readdirSync(dir).sort();
  read(dir);
  assert.strictEqual(run(dir, '--out', path.join(dir, 'x.json')).code, 2);
  assert.deepStrictEqual(fs.readdirSync(dir).sort(), before);
  const out = path.join(tmp, 'x.json');
  assert.strictEqual(run(dir, '--out', out).code, 0);
  assert.strictEqual(JSON.parse(fs.readFileSync(out, 'utf8')).project.name, 'Shapes');
});

// ---- --check ---------------------------------------------------------------

function vDocument(pkg) {
  const doc = read(pkg);
  const step = (file) => (a) => ({ id: `${file}-${a.no}`, kind: 'action', trace: { file, no: a.no }, steps: a.children.map(step(file)) });
  return { vVersion: '0.1', process: { name: 'T' }, flows: doc.workflows.map((w) => ({ id: w.file, trace: { file: w.file, no: 1 }, steps: w.root.children.map(step(w.file)) })) };
}
function check(v, pkg = EXPENSE_PKG) {
  const p = path.join(tmp, 't.v.json');
  fs.writeFileSync(p, JSON.stringify(v));
  return run('--check', p, pkg);
}

test('--check accepts a complete document, with covers, lists and document traces', () => {
  const v = vDocument(EXPENSE_PKG), main = v.flows.find((f) => f.id === 'Main.xaml');
  assert.strictEqual(check(v).code, 0, check(v).out);
  main.trace.covers = [2];
  main.steps[0].trace = { source: 'pdd', section: '4.2' };
  main.steps[1].trace = [{ source: 'pdd', page: 3 }, { source: 'pkg', file: 'Main.xaml', no: 3 }];
  v.rules = [{ id: 'r1', trace: { file: 'Main.xaml', no: 24 } }];
  const r = check(v);
  assert.strictEqual(r.code, 0, r.out);
});

test('--check finds a removed step, a number that does not exist and one used twice', () => {
  const v = vDocument(EXPENSE_PKG), main = v.flows.find((f) => f.id === 'Main.xaml');
  main.steps.splice(1, 1);
  let r = check(v);
  assert.strictEqual(r.code, 1);
  assert.deepStrictEqual(r.json.untraced, [{ file: 'Main.xaml', no: 3, type: 'LogMessage', displayName: 'Log Message - start' }]);
  assert.deepStrictEqual([r.json.unknown, r.json.usedTwice], [[], []]);
  main.steps.push({ id: 'a', trace: { file: 'Main.xaml', no: 99 } }, { id: 'b', trace: { file: 'Main.xaml', no: 3, covers: [2] } });
  r = check(v);
  assert.strictEqual(r.code, 1);
  assert.deepStrictEqual(r.json.untraced, []);
  assert.deepStrictEqual(r.json.unknown.map((u) => [u.file, u.no]), [['Main.xaml', 99]]);
  assert.deepStrictEqual(r.json.usedTwice.map((u) => [u.file, u.no, u.at.length]), [['Main.xaml', 2, 2]]);
});

test('usage errors give exit code 2', () => {
  assert.strictEqual(run().code, 2);
  assert.strictEqual(run('--check', 'x.json').code, 2);
  assert.strictEqual(run('--nope', EXPENSE_PKG).code, 2);
});

test('--extract writes documents, data and sources into a new folder, and nothing else', () => {
  const p = zip('extract.nupkg', [
    ['T.nuspec', '<package/>'], ['content/project.json', project('T')], ['content/Main.xaml', SMALL],
    ['content/readme.md', 'hello'], ['content/Coded.cs', 'class A {}'], ['content/Data/In%20put.xlsx', 'cells'], ['content/tool.exe', 'MZ'], ['content/run.ps1', 'x'],
    ['../out.md', 'no'], ['content/a.txt:hidden.txt', 'no'], ['content/CON.txt', 'no'], ['content/readme.MD', 'other'],
    ['content/.project/design.json', '{}'], ['content/.publish/old.json', '{}'],
  ]);
  const to = path.join(tmp, 'extracted');
  const r = run('--extract', to, p);
  assert.strictEqual(r.code, 0, r.err);
  assert.deepStrictEqual(r.json.extracted.map((f) => f.file).sort(), ['content/Coded.cs', 'content/Data/In put.xlsx', 'content/Main.xaml', 'content/project.json', 'content/readme.md']);
  assert.strictEqual(fs.readFileSync(path.join(to, 'content', 'readme.md'), 'utf8'), 'hello');
  assert.strictEqual(fs.readFileSync(path.join(to, 'content', 'Data', 'In put.xlsx'), 'utf8'), 'cells');
  assert.ok(!fs.existsSync(path.join(tmp, 'out.md')));
  assert.deepStrictEqual(r.json.notExtracted.map((f) => f.file).sort(), ['../out.md', 'T.nuspec', 'content/.project/design.json', 'content/.publish/old.json', 'content/CON.txt', 'content/a.txt:hidden.txt', 'content/readme.MD', 'content/run.ps1', 'content/tool.exe']);
});

test('--extract refuses a folder that holds files, the input itself and --check beside it', () => {
  const full = path.join(tmp, 'full');
  fs.mkdirSync(full); fs.writeFileSync(path.join(full, 'mine.txt'), 'keep');
  assert.strictEqual(run('--extract', full, EXPENSE_PKG).code, 2);
  assert.deepStrictEqual(fs.readdirSync(full), ['mine.txt']);
  assert.strictEqual(run('--extract', path.join(full, 'sub'), full).code, 2);
  assert.strictEqual(run('--extract', path.join(tmp, 'x'), '--check', 'a.json', EXPENSE_PKG).code, 2);
});
