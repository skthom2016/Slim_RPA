#!/usr/bin/env node
// Checks a NeeliRPA script against its V document: no V step is missing and no script step is
// without a reason. Needs only Node 18+.
//
// Usage: node check-coverage.js <bot-id>.v.json <script.json> [more.json ...]
//          [--needs-redesign <id>[,<id>...]]
// Exit code 0 = complete, 1 = something is missing or wrong, 2 = bad usage or a file that cannot be read.
//
// Give every script of the solution in one call: their steps are counted together. A script is flat
// ("steps") or segmented ("segments").
//
// The link: the description of a script step starts with the ids of the V steps it builds, comma
// separated, then a colon ("main-2, main-3: log the start"), or it is "added: <text>" for a step
// that no V step asks for. "else", "endif" and "endwhile" are not asked for a link to a V step and never count as
// building a step.
//
// Each V step has to be one of:
//   built              a script step names it
//   needs redesign     given with --needs-redesign, the steps that cannot be built
//   covered by parent  inside a step given with --needs-redesign, or in a flow called only from such
//                      steps; an elseIf, case, catch, branch or transition that has an id and is not
//                      named is covered by the step that holds it
//   left out           removed by an agreed change, or inside such a step
// Naming the step that holds others does not cover the steps inside it: each of them is named too.
//
// What is checked is the agreed form: the fields under "agreed" replace those of today, so steps
// added by an agreed change are required and steps it removes or replaces must not be built.
// A step that stands only in "proposed" of a question is not part of the bot and must not be built.

const fs = require('fs');

const STEP_LISTS = ['steps', 'then', 'else', 'default', 'finally', 'entry', 'exit', 'nodes', 'states', 'trigger'];
const ENTRY_LISTS = ['elseIf', 'catch', 'cases', 'branches', 'transitions'];
const MARKERS = new Set(['else', 'endif', 'endwhile']);

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const list = (v) => (Array.isArray(v) ? v : []);
const lower = (v) => String(v).toLowerCase();

// The ids of all steps and entries below a node, as they are today and as agreed.
function idsIn(node, into = new Set()) {
  if (Array.isArray(node)) node.forEach((n) => idsIn(n, into));
  else if (isObject(node)) {
    for (const form of [node, node.agreed]) {
      if (!isObject(form)) continue;
      for (const key of [...STEP_LISTS, ...ENTRY_LISTS]) list(form[key]).forEach((n) => {
        if (isObject(n) && typeof n.id === 'string') into.add(n.id);
        idsIn(n, into);
      });
    }
  }
  return into;
}

// The steps of the bot in their agreed form.
function readBot(v) {
  const records = [];
  const calls = new Map();      // flow id -> records of the steps that call it
  const everCalled = new Set(); // flows called today or after the agreed changes

  const rawCalls = (value) => {
    if (Array.isArray(value)) value.forEach(rawCalls);
    else if (isObject(value)) {
      if (typeof value.flow === 'string') everCalled.add(lower(value.flow));
      Object.values(value).forEach(rawCalls);
    }
  };
  rawCalls(v.flows);

  const content = (node, parent, flow, at) => {
    for (const key of STEP_LISTS) list(node[key]).forEach((s, i) => visit(s, false, parent, flow, `${at}.${key}[${i}]`));
    for (const key of ENTRY_LISTS) list(node[key]).forEach((e, i) => {
      if (Array.isArray(e)) e.forEach((s, j) => visit(s, false, parent, flow, `${at}.${key}[${i}][${j}]`));
      else visit(e, true, parent, flow, `${at}.${key}[${i}]`);
    });
  };

  function visit(raw, isEntry, parent, flow, at) {
    if (!isObject(raw)) return;
    const node = isObject(raw.agreed) ? { ...raw, ...raw.agreed } : raw;
    const record = { id: typeof node.id === 'string' ? node.id : undefined, intent: node.intent, isEntry, parent, flow, at, removed: raw.agreed?.remove === true };
    records.push(record);
    if (typeof node.flow === 'string') {
      const name = lower(node.flow);
      calls.set(name, [...(calls.get(name) || []), record]);
    }
    content(node, record, flow, at);
  }

  list(v.flows).forEach((raw, i) => {
    if (!isObject(raw)) return;
    const node = isObject(raw.agreed) ? { ...raw, ...raw.agreed } : raw;
    const flow = { name: lower(raw.id ?? i), entry: raw.entry === true, removed: raw.agreed?.remove === true };
    content(node, null, flow, `flows[${i}]`);
  });

  return { records, calls, everCalled, allIds: idsIn(list(v.flows)), proposed: idsIn({ steps: list(v.questions).map((q) => q?.proposed) }) };
}

// Why a step need not be built: { left: true } after an agreed change, { redesign: true } when reported.
function reasonFor(bot, record, reported, seen = new Set()) {
  if (record.removed || record.flow.removed) return { left: true };
  if (record.id !== undefined && reported.has(record.id)) return { redesign: true, own: true };
  let above;
  if (record.parent) above = [record.parent];
  else if (!record.flow.entry && !seen.has(record.flow.name)) {
    seen.add(record.flow.name);
    above = bot.calls.get(record.flow.name);
    if (!above) return bot.everCalled.has(record.flow.name) ? { left: true } : {};
  }
  if (!above) return {};
  const reasons = above.map((r) => reasonFor(bot, r, reported, new Set(seen)));
  if (reasons.every((r) => r.left)) return { left: true };
  if (reasons.every((r) => r.left || r.redesign)) return { redesign: true };
  return {};
}

function scriptSteps(script, file) {
  const groups = Array.isArray(script?.segments)
    ? script.segments.map((s, i) => [`segment ${i + 1} "${s?.name ?? ''}"`, s?.steps])
    : [['', script?.steps]];
  if (groups.some(([, steps]) => !Array.isArray(steps))) throw new Error(`${file} is not a script: it needs "steps" or "segments" with "steps"`);
  return groups.flatMap(([segment, steps]) => steps.map((step, i) => ({
    step,
    place: [file, segment, `step ${step?.stepNumber ?? i + 1} (${step?.action})`].filter(Boolean).join(', '),
  })));
}

// The ids a description starts with; null for "added"; undefined when it has neither.
function linkOf(description) {
  const m = /^([^:]*):\s*\S/.exec(typeof description === 'string' ? description : '');
  if (!m) return undefined;
  if (m[1].trim() === 'added') return null;
  const ids = m[1].split(',').map((s) => s.trim());
  return ids.every((id) => id && !/\s/.test(id)) ? ids : undefined;
}

// scripts: a list of { file, script }. needsRedesign: ids of the V steps that cannot be built.
function check(v, scripts, needsRedesign = []) {
  const bot = readBot(v);
  const reported = new Set(needsRedesign);
  const errors = [];
  const named = new Map(); // id -> places of the script steps that name it
  const built = new Set();
  const counts = { scriptSteps: 0, added: 0, built: 0, needsRedesign: 0, coveredByParent: 0, leftOut: 0 };

  for (const { file, script } of scripts) {
    for (const { step, place } of scriptSteps(script, file)) {
      counts.scriptSteps++;
      const marker = MARKERS.has(step?.action);
      if (marker && !step.description) continue;
      const ids = linkOf(step?.description);
      if (ids === null) counts.added++;
      else if (ids === undefined) errors.push(`${place}: the description names no V step. Start it with "<id>[, <id>]: " or "added: ".`);
      else for (const id of ids) {
        named.set(id, [...(named.get(id) || []), place]);
        if (!marker) built.add(id);
      }
    }
  }

  const known = new Set();
  for (const record of bot.records) if (record.id !== undefined) known.add(record.id);
  const removed = new Set(bot.records.filter((r) => r.id !== undefined && reasonFor(bot, r, new Set()).left).map((r) => r.id));

  for (const [id, places] of named) {
    let why;
    if (removed.has(id) || (!known.has(id) && bot.allIds.has(id))) why = 'is left out by an agreed change';
    else if (known.has(id)) continue;
    else if (bot.proposed.has(id)) why = 'is only proposed in a question and is not part of the bot';
    else why = 'is not a step of the V document';
    for (const place of places) errors.push(`${place}: "${id}" ${why}.`);
  }
  for (const id of reported) {
    if (!known.has(id) || removed.has(id)) errors.push(`--needs-redesign: "${id}" is not a step of the bot in its agreed form.`);
    else if (built.has(id)) errors.push(`--needs-redesign: "${id}" is also built by ${named.get(id)[0]}.`);
  }

  for (const id of bot.allIds) if (!known.has(id)) counts.leftOut++;
  for (const record of bot.records) {
    const reason = reasonFor(bot, record, reported);
    const label = `${record.id ?? record.at}${record.intent ? ` (${record.intent})` : ''}`;
    if (reason.left) { if (record.id !== undefined || !record.isEntry) counts.leftOut++; }
    else if (record.id !== undefined && built.has(record.id)) counts.built++;
    else if (reason.own) counts.needsRedesign++;
    else if (record.isEntry) { if (record.id !== undefined) counts.coveredByParent++; }
    else if (reason.redesign) counts.coveredByParent++;
    else if (record.id === undefined) errors.push(`V step ${label}: it has no id, so no script step can name it. Give it an id in the V document.`);
    else errors.push(`V step ${label}: not built and not reported.`);
  }
  return { errors, counts };
}

function read(file) {
  try { return JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '')); }
  catch (e) { throw new Error(`${file} cannot be read as JSON: ${e.message}`); }
}

function main(argv) {
  const files = [];
  const redesign = [];
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--needs-redesign' && argv[i + 1] && !argv[i + 1].startsWith('--')) redesign.push(...argv[++i].split(',').map((s) => s.trim()).filter(Boolean));
    else if (argv[i].startsWith('--')) throw new Error(`Unknown option or missing value: ${argv[i]}`);
    else files.push(argv[i]);
  }
  if (files.length < 2) throw new Error('Usage: node check-coverage.js <bot-id>.v.json <script.json> [more.json ...] [--needs-redesign id,id]');
  const v = read(files[0]);
  if (!Array.isArray(v?.flows)) throw new Error(`${files[0]} is not a V document with "flows"`);
  const { errors, counts: c } = check(v, files.slice(1).map((file) => ({ file, script: read(file) })), redesign);
  for (const e of errors) console.log(`ERROR  ${e}`);
  console.log(`V steps: ${c.built} built, ${c.needsRedesign} need redesign, ${c.coveredByParent} covered by parent, ${c.leftOut} left out by agreed changes.`);
  console.log(`Script steps: ${c.scriptSteps}, ${c.added} marked added. ${errors.length} error(s).`);
  return errors.length ? 1 : 0;
}

module.exports = { check };

if (require.main === module) {
  try { process.exitCode = main(process.argv.slice(2)); }
  catch (e) { console.error(e.message); process.exitCode = 2; }
}
