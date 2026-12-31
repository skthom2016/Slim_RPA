const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const { check } = require('./check-coverage');

const act = (id, extra = {}) => ({ id, kind: 'action', intent: `do ${id}`, ...extra });
const bot = (steps, more = {}) => ({ vVersion: '0.1', process: { name: 'x' }, flows: [{ id: 'Main', entry: true, steps }], ...more });
const step = (description, action = 'shell.run') => ({ action, description });
const run = (v, steps, redesign) => check(v, [{ file: 's.json', script: { steps } }], redesign);

const loop = bot([act('a'), { id: 'b', kind: 'forEach', steps: [act('c')] }]);
const full = [step('a: one'), step('b: loop', 'while'), step('c: three'), { action: 'endwhile' }];

test('complete script passes', () => {
  const r = run(loop, full);
  assert.deepStrictEqual(r.errors, []);
  assert.strictEqual(r.counts.built, 3);
  assert.strictEqual(r.counts.leftOut, 0);
});

test('a removed step is found, also inside a named parent', () => {
  const r = run(loop, full.filter((s) => s.description !== 'c: three'));
  assert.strictEqual(r.errors.length, 1);
  assert.match(r.errors[0], /V step c .*not built/);
});

test('an unknown id, a description without a link and a step without a description are found', () => {
  const r = run(loop, [...full, step('z: more'), step('Log the end'), { action: 'shell.run' }]);
  assert.strictEqual(r.errors.length, 3);
  assert.match(r.errors.join('\n'), /"z" is not a step/);
});

test('added steps are accepted', () => {
  const r = run(loop, [...full, step('added: a guard')]);
  assert.deepStrictEqual(r.errors, []);
  assert.strictEqual(r.counts.added, 1);
});

test('else, endif and endwhile build nothing', () => {
  const r = run(bot([act('a')]), [step('a: otherwise', 'else')]);
  assert.match(r.errors[0], /V step a .*not built/);
});

test('steps of several segmented and flat scripts are counted together', () => {
  const r = check(loop, [
    { file: 'm.json', script: { segments: [{ name: 's', steps: full.slice(0, 2) }] } },
    { file: 'c.json', script: { steps: full.slice(2) } },
  ]);
  assert.deepStrictEqual(r.errors, []);
});

test('needs redesign covers the step, its content and the flows only it calls', () => {
  const v = bot([act('a'), { id: 'b', kind: 'if', then: [act('c'), { id: 'd', kind: 'call', flow: 'Sub' }] }]);
  v.flows.push({ id: 'Sub', steps: [act('s')] });
  const r = run(v, [step('a: one')], ['b']);
  assert.deepStrictEqual(r.errors, []);
  assert.strictEqual(r.counts.needsRedesign, 1);
  assert.strictEqual(r.counts.coveredByParent, 3);
});

test('a flow that is also called from a built step is still required', () => {
  const v = bot([{ id: 'a', kind: 'call', flow: 'Sub' }, { id: 'b', kind: 'call', flow: 'Sub' }]);
  v.flows.push({ id: 'Sub', steps: [act('s')] });
  assert.match(run(v, [step('a: one')], ['b']).errors[0], /V step s /);
});

test('needs redesign rejects an unknown id and a step that is built', () => {
  assert.strictEqual(run(loop, full, ['z', 'a']).errors.length, 2);
});

test('an agreed removal is accepted as left out and must not be built', () => {
  const v = bot([act('a'), { id: 'b', kind: 'sequence', steps: [act('c')], agreed: { questions: ['q1'], remove: true } }]);
  assert.deepStrictEqual(run(v, [step('a: one')]).errors, []);
  assert.match(run(v, [step('a: one'), step('c: old')]).errors[0], /left out by an agreed change/);
});

test('an added step is required', () => {
  const v = bot([act('a'), act('n', { agreed: { questions: ['q1'], add: true } })]);
  assert.match(run(v, [step('a: one')]).errors[0], /V step n /);
});

test('the agreed form of a step decides what is required', () => {
  const v = bot([{
    id: 'a', kind: 'if', then: [act('old'), act('kept')],
    agreed: { questions: ['q1'], then: [act('kept'), act('new')] },
  }]);
  assert.deepStrictEqual(run(v, [step('a: if'), step('kept, new: both')]).errors, []);
  assert.match(run(v, [step('a: if'), step('kept, old: both')]).errors.join('\n'), /"old" is left out[\s\S]*V step new /);
});

test('the agreed steps of a flow and a call they drop', () => {
  const v = bot([{ id: 'a', kind: 'call', flow: 'Sub' }]);
  v.flows.push({ id: 'Sub', steps: [act('s')] });
  v.flows[0].agreed = { questions: ['q1'], steps: [act('b')] };
  assert.deepStrictEqual(run(v, [step('b: instead')]).errors, []);
});

test('a proposed step is not required and must not be built', () => {
  const v = bot([act('a')], { questions: [{ id: 'q1', status: 'open', proposed: { id: 'p', after: 'a' } }] });
  assert.deepStrictEqual(run(v, [step('a: one')]).errors, []);
  assert.match(run(v, [step('a: one'), step('p: two')]).errors[0], /only proposed/);
});

test('an elseIf with an id is covered by its step, its own steps are not', () => {
  const v = bot([{ id: 'a', kind: 'if', then: [], elseIf: [{ id: 'e', steps: [act('c')] }] }]);
  const r = run(v, [step('a: if'), step('c: inside')]);
  assert.deepStrictEqual(r.errors, []);
  assert.strictEqual(r.counts.coveredByParent, 1);
  assert.match(run(v, [step('a: if')]).errors[0], /V step c /);
});

test('a V step without an id fails', () => {
  assert.match(run(bot([{ kind: 'action', intent: 'nameless' }]), []).errors[0], /has no id/);
});

test('command line: exit codes', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'coverage-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const write = (name, value) => { const f = path.join(dir, name); fs.writeFileSync(f, JSON.stringify(value)); return f; };
  const cli = (...args) => spawnSync(process.execPath, [path.join(__dirname, 'check-coverage.js'), ...args], { encoding: 'utf8' }).status;
  const v = write('x.v.json', loop);
  assert.strictEqual(cli(v, write('ok.json', { steps: full })), 0);
  assert.strictEqual(cli(v, write('part.json', { steps: full.slice(0, 1) })), 1);
  assert.strictEqual(cli(v, path.join(dir, 'part.json'), '--needs-redesign', 'b'), 0);
  assert.strictEqual(cli(v), 2);
  assert.strictEqual(cli(v, write('bad.json', {})), 2);
});
