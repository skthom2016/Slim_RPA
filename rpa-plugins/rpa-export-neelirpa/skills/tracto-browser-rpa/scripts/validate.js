#!/usr/bin/env node
/**
 * Offline validator for Tracto browser scripts.
 *
 *   node validate.js <file>.json
 *
 * Checks a flat browser script, or a segmented file where browser segments are checked in
 * full and desktop segments for structure and variable references only (the desktop skill's
 * validator is the one that checks those properly).
 *
 * Every rule here mirrors TractoRuntime.Browser.Host/StepTranslator.cs, which rejects a bad
 * script before a browser is opened.
 */
const fs = require('fs');
const path = require('path');

const META = JSON.parse(fs.readFileSync(path.join(__dirname, 'actions.json'), 'utf8'));
const ACTIONS = META.actions;
const BUILTINS = new Set(['now.iso', 'now.local', 'now.date', 'now.time', 'now.stamp']);
const RUNTIMES = ['desktop', 'browser', 'terminal'];
const SEGMENT_FIELDS = ['name', 'runtime', 'mode', 'profile', 'when', 'steps'];
// A segment's "when" is checked by the Orchestrator just before it would queue the segment;
// the segment is skipped when it does not hold. It reads ${param.name} values only: the job's
// params and the outputs of earlier segments (not this segment's own, which do not exist yet).
const MARKERS = ['if', 'elseif', 'else', 'endif', 'while', 'endwhile', 'break', 'continue', 'finally'];
// The options of a while, besides its condition, and the names a loop sets for its steps.
const LOOP_KEYS = ['maxIterations', 'timeoutMinutes', 'onError'];
const LOOP_NAMES = new Set(['loop.index', 'loop.failed', 'loop.error']);
const DEFAULT_MAX_ITERATIONS = 100000;
const CONDITION_OPS = ['equals', 'notEquals', 'contains', 'startsWith', 'endsWith', 'isEmpty', 'notEmpty', 'gt', 'gte', 'lt', 'lte'];
function checkWhen(when, where, report, refCheck) {
  if (when === undefined) return;
  const w = `${where}: "when"`;
  if (when === null || typeof when !== 'object' || Array.isArray(when)) { report.error(`${w} must be an object with left, op and right`); return; }
  checkConditionSet(when, w, report, (value, part) => {
    for (const m of value.matchAll(/\$\{([^}]+)\}/g)) {
      const ref = m[1].trim();
      if (!ref.startsWith('param.')) report.error(`${w}.${part} reads "${m[0]}"; a segment condition reads \${param.<name>} only (a value that is not set fails the run)`);
      else if (refCheck) refCheck(ref, `${w}.${part}`);
    }
  });
}

// ── segment loops ──────────────────────────────────────────────────────────────────────────
// "loops" at the top of a segmented script repeats segments from..to until breakWhen holds. A
// segment is named by its number counted from 1 or by its name. The Orchestrator refuses a script whose loops break these rules when it is
// published. Returns the numbers of the segments inside a loop.
const LOOP_FIELDS = ['name', 'from', 'to', 'breakWhen', 'checkAfter', 'finallyFrom', 'onError', 'maxIterations', 'timeoutMinutes', 'item'];
// A segment named by number (1, "1") or by name; NaN when it is neither.
function segmentRef(v, names, where, field, report) {
  const n = wholeNumber(v);
  if (!Number.isNaN(n) || typeof v !== 'string') return n;
  const hits = [];
  names.forEach((name, i) => { if (String(name || '').trim().toLowerCase() === v.trim().toLowerCase()) hits.push(i + 1); });
  if (hits.length === 1) return hits[0];
  report.error(`${where}: "${field}" names ${hits.length ? 'two segments' : 'no segment'} called "${v}"${hits.length ? '; use the segment number' : ''}`);
  return -1;
}
function wholeNumber(v) {
  if (typeof v === 'number') return Number.isInteger(v) ? v : NaN;
  if (typeof v === 'string' && /^\s*-?\d+\s*$/.test(v)) return parseInt(v, 10);
  return NaN;
}
function checkLoops(doc, report) {
  const inLoop = new Set();
  if (doc.loops === undefined) return inLoop;
  if (!Array.isArray(doc.loops)) { report.error('"loops" must be a list'); return inLoop; }
  const count = Array.isArray(doc.segments) ? doc.segments.length : 0;
  const names = Array.isArray(doc.segments) ? doc.segments.map(s => (s && typeof s === 'object' ? s.name : '')) : [];
  const ranges = [];
  doc.loops.forEach((l, i) => {
    let where = `loop ${i + 1}`;
    if (l === null || typeof l !== 'object' || Array.isArray(l)) { report.error(`${where} must be an object`); return; }
    for (const k of Object.keys(l)) if (!LOOP_FIELDS.includes(k)) report.error(`${where}: unknown field "${k}" (${LOOP_FIELDS.join(', ')})`);
    if (typeof l.name !== 'string' || !l.name.trim()) report.error(`${where}: "name" is required`);
    else where = `loop ${i + 1} "${l.name}"`;
    const from = segmentRef(l.from, names, where, 'from', report), to = segmentRef(l.to, names, where, 'to', report);
    if (from === -1 || to === -1) return;
    if (Number.isNaN(from) || Number.isNaN(to)) { report.error(`${where}: "from" and "to" are required (a segment number counted from 1, or a segment name)`); return; }
    if (from < 1 || to > count || from > to) { report.error(`${where}: from ${from} and to ${to} must lie in 1..${count} with from <= to`); return; }
    for (let n = from; n <= to; n++) inLoop.add(n);
    ranges.push({ from, to, where });
    if (l.breakWhen === undefined) report.error(`${where}: "breakWhen" is required; a loop needs a way out`);
    else if (l.breakWhen === null || typeof l.breakWhen !== 'object' || Array.isArray(l.breakWhen)) report.error(`${where}: "breakWhen" must be an object with left, op and right`);
    else checkConditionSet(l.breakWhen, `${where}: "breakWhen"`, report, (value, part) => {
      for (const m of value.matchAll(/\$\{([^}]+)\}/g))
        if (!m[1].trim().startsWith('param.')) report.error(`${where}: "breakWhen".${part} reads "${m[0]}"; it reads \${param.<name>} only`);
    });
    if (l.checkAfter !== undefined) {
      const n = segmentRef(l.checkAfter, names, where, 'checkAfter', report);
      if (n !== -1 && (Number.isNaN(n) || n < from || n > to)) report.error(`${where}: "checkAfter" must be a segment of the loop (${from}..${to})`);
    }
    if (l.finallyFrom !== undefined) {
      const n = segmentRef(l.finallyFrom, names, where, 'finallyFrom', report);
      if (n !== -1 && (Number.isNaN(n) || n <= from || n > to)) report.error(`${where}: "finallyFrom" must be a segment of the loop after its first (${from + 1}..${to})`);
    }
    if (l.onError !== undefined && !['continue', 'stop'].includes(l.onError)) report.error(`${where}: "onError" must be "continue" (the default) or "stop"`);
    if (l.maxIterations !== undefined) {
      const n = wholeNumber(l.maxIterations);
      if (Number.isNaN(n) || n < 1 || n > 10000000) report.error(`${where}: "maxIterations" must be a whole number from 1 to 10000000 (default 100000)`);
    }
    if (l.timeoutMinutes !== undefined && !(Number(l.timeoutMinutes) > 0)) report.error(`${where}: "timeoutMinutes" must be a number above 0`);
    if (l.item !== undefined) {
      if (typeof l.item !== 'string') report.error(`${where}: "item" must be text such as "\${param.next.Id}"`);
      else for (const m of l.item.matchAll(/\$\{([^}]+)\}/g))
        if (!m[1].trim().startsWith('param.')) report.error(`${where}: "item" reads "${m[0]}"; it reads \${param.<name>} only`);
    }
  });
  ranges.sort((a, b) => a.from - b.from);
  for (let i = 1; i < ranges.length; i++)
    if (ranges[i].from <= ranges[i - 1].to) report.error(`${ranges[i - 1].where} and ${ranges[i].where} overlap; loops may not overlap or nest`);
  return inLoop;
}

function checkBlocks(steps, ctx) {
  // Every runtime pairs if / elseif / else / endif and while / finally / endwhile before the first
  // step and refuses the run when they do not match. Blocks nest but may not overlap, and a loop
  // needs a way out: a condition on its while or a break inside it.
  const open = [];
  const hasCond = s => !!(s && s.parameters && typeof s.parameters === 'object' &&
    ((typeof s.parameters.left === 'string' && s.parameters.left.trim()) || (typeof s.parameters.op === 'string' && s.parameters.op.trim())));
  steps.forEach((step, i) => {
    const a = step && typeof step.action === 'string' ? step.action.toLowerCase() : '';
    const where = `${ctx.label()}step ${i + 1}`;
    const top = open[open.length - 1];
    const loop = [...open].reverse().find(o => o.loop);
    if (a === 'if') open.push({ at: i + 1, elseAt: 0 });
    else if (a === 'elseif' || a === 'else' || a === 'endif') {
      if (!top) { ctx.report.error(`${where}: '${a}' has no 'if' before it`); return; }
      if (top.loop) {
        ctx.report.error(a === 'endif'
          ? `${where}: 'endif' comes before the 'endwhile' of the loop at step ${top.at}`
          : `${where}: '${a}' is inside the loop of step ${top.at} but its 'if' is outside it`);
        return;
      }
      if (a === 'elseif' && top.elseAt) ctx.report.error(`${where}: 'elseif' comes after the 'else' at step ${top.elseAt}; it must come before it`);
      else if (a === 'else' && top.elseAt) ctx.report.error(`${where}: a second 'else' for the 'if' at step ${top.at}`);
      else if (a === 'else') top.elseAt = i + 1;
      if (a === 'endif') open.pop();
    } else if (a === 'while') open.push({ at: i + 1, loop: true, cond: hasCond(step), hasBreak: false, finallyAt: 0 });
    else if (a === 'break' || a === 'continue') {
      if (!loop) ctx.report.error(`${where}: '${a}' is not inside a loop`);
      else if (a === 'break') loop.hasBreak = true;
    } else if (a === 'finally') {
      if (!top || !top.loop) ctx.report.error(top
        ? `${where}: 'finally' is inside the 'if' at step ${top.at}; it must be directly inside its loop`
        : `${where}: 'finally' is not inside a loop`);
      else if (top.finallyAt) ctx.report.error(`${where}: a second 'finally' for the loop at step ${top.at}`);
      else top.finallyAt = i + 1;
    } else if (a === 'endwhile') {
      if (!top) { ctx.report.error(`${where}: 'endwhile' has no 'while' before it`); return; }
      if (!top.loop) { ctx.report.error(`${where}: 'endwhile' comes before the 'endif' of the 'if' at step ${top.at}`); return; }
      if (!top.cond && !top.hasBreak)
        ctx.report.error(`${ctx.label()}step ${top.at}: the loop has no way out; give its 'while' a condition or put a 'break' inside it`);
      open.pop();
    }
  });
  for (const o of open) ctx.report.error(`${ctx.label()}step ${o.at}: '${o.loop ? 'while' : 'if'}' has no '${o.loop ? 'endwhile' : 'endif'}'`);
}

// Conditions of an if / elseif step or a segment's "when": left, op, right, then left2/op2/right2
// ... up to 9, combined by match (all, the default, or any); ignoreCase applies to all of them.
const MAX_CONDITIONS = 9;
const conditionNames = n => n === 1 ? ['left', 'op', 'right'] : [`left${n}`, `op${n}`, `right${n}`];
const CONDITION_KEYS = ['match', 'ignoreCase', ...Array.from({ length: MAX_CONDITIONS }, (_, i) => conditionNames(i + 1)).flat()];

function checkConditionSet(p, w, report, refCheck) {
  for (const k of Object.keys(p)) if (!CONDITION_KEYS.includes(k)) report.error(`${w}: unknown field "${k}" (left, op, right, left2 ... right9, match, ignoreCase)`);
  for (const [k, v] of Object.entries(p)) if (typeof v !== 'string') report.error(`${w}: "${k}" must be a string`);
  if (p.match !== undefined && !['all', 'any'].includes(p.match)) report.error(`${w}: "match" must be "all" or "any"`);
  if (p.ignoreCase !== undefined && !/^(true|false)$/.test(p.ignoreCase)) report.error(`${w}: "ignoreCase" must be "true" or "false"`);
  for (let n = 1; n <= MAX_CONDITIONS; n++) {
    const [l, o, r] = conditionNames(n);
    if (n > 1 && p[l] === undefined && p[o] === undefined && p[r] === undefined) continue;
    const op = typeof p[o] === 'string' ? p[o].trim() : '';
    if (!op) report.error(`${w}: "${o}" is required (${CONDITION_OPS.join(', ')})`);
    else if (!CONDITION_OPS.includes(op)) report.error(`${w}: "${o}" is "${op}"; it must be one of ${CONDITION_OPS.join(', ')}`);
    if (typeof p[l] !== 'string' || !p[l].trim()) report.error(`${w}: "${l}" is required`);
    if (op && !['isEmpty', 'notEmpty'].includes(op) && (typeof p[r] !== 'string' || p[r] === '')) report.error(`${w}: "${r}" is required for ${op}`);
    for (const k of [l, r]) {
      if (typeof p[k] !== 'string') continue;
      if (/\$\{(env|secret):/i.test(p[k])) report.error(`${w}: "${k}" reads a variable or secret; a condition may not`);
      else refCheck(p[k], k);
      if (['gt', 'gte', 'lt', 'lte'].includes(op) && !p[k].includes('${') && !/^\s*-?\d+(\.\d+)?\s*$/.test(p[k]))
        report.error(`${w}: "${k}" is "${p[k]}", which is not a number`);
    }
  }
}

function checkMarker(step, where, ctx) {
  const { report } = ctx;
  const a = step.action.toLowerCase();
  if (a !== step.action) report.error(`${where}: write '${a}' in lower case`);
  const p = step.parameters || {};
  if (typeof p !== 'object' || Array.isArray(p)) { report.error(`${where} (${a}): "parameters" must be an object`); return; }
  if (['else', 'endif', 'endwhile', 'finally'].includes(a)) {
    for (const k of Object.keys(p)) report.warn(`${where} (${a}): "${k}" is not used by ${a} and is ignored`);
    return;
  }
  const cond = { ...p };
  if (a === 'while') {
    for (const k of LOOP_KEYS) delete cond[k];
    if (p.maxIterations !== undefined && !/^[1-9][0-9]*$/.test(String(p.maxIterations).trim()))
      report.error(`${where} (while): "maxIterations" must be a whole number above 0 (default ${DEFAULT_MAX_ITERATIONS})`);
    if (p.timeoutMinutes !== undefined && !/^\s*\d+(\.\d+)?\s*$/.test(String(p.timeoutMinutes)) || Number(p.timeoutMinutes) === 0)
      report.error(`${where} (while): "timeoutMinutes" must be a number above 0`);
    if (p.onError !== undefined && !['continue', 'stop'].includes(p.onError))
      report.error(`${where} (while): "onError" must be "continue" (the default) or "stop"`);
  }
  // A while, break or continue holds a condition only when it gives one.
  if (a !== 'if' && a !== 'elseif' && Object.keys(cond).length === 0) return;
  checkConditionSet(cond, `${where} (${a})`, report, v => checkRefs(v, where, ctx));
}


const STEP_FIELDS = ['stepNumber', 'action', 'description', 'parameters', 'condition'];
const BROWSER_MODES = ['headed', 'headless'];
const PROFILE_NAME = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;
const SECRET_REF = /\$\{secret:([A-Za-z0-9_]*)\}/gi;

// short name -> spec, including every alias the host accepts
const BY_NAME = new Map();
for (const [name, spec] of Object.entries(ACTIONS)) {
  BY_NAME.set(name.toLowerCase(), { name, spec });
  BY_NAME.set(spec.canonical.toLowerCase(), { name, spec });
  for (const a of spec.aliases) BY_NAME.set(a.toLowerCase(), { name, spec });
}

function lookup(action) {
  return typeof action === 'string' ? BY_NAME.get(action.trim().toLowerCase()) : undefined;
}

class Report {
  constructor(file) { this.file = file; this.errors = []; this.warnings = []; }
  error(m) { this.errors.push(m); }
  warn(m) { this.warnings.push(m); }
  print() {
    console.log(`${this.file}: ${this.errors.length} error(s), ${this.warnings.length} warning(s)`);
    for (const e of this.errors) console.log(`  ERROR  ${e}`);
    for (const w of this.warnings) console.log(`  warn   ${w}`);
    return this.errors.length === 0;
  }
}

function validate(file) {
  const report = new Report(file);
  let raw;
  try { raw = fs.readFileSync(file, 'utf8'); }
  catch (e) { report.error(`cannot read file: ${e.message}`); return report; }

  let doc;
  try { doc = JSON.parse(raw); }
  catch (e) { report.error(`not valid JSON: ${e.message}`); return report; }

  if (doc === null || typeof doc !== 'object' || Array.isArray(doc)) {
    report.error('the file must contain a JSON object'); return report;
  }
  if (doc.schemaVersion !== undefined || doc.payload !== undefined || doc.script !== undefined) {
    report.error('this is a publishing envelope, not a script. Write the script itself; publishing adds the envelope.');
    return report;
  }

  for (const f of ['id', 'name', 'version']) {
    if (typeof doc[f] !== 'string' || doc[f] === '') report.error(`"${f}" is required`);
  }
  if (typeof doc.id === 'string' && !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(doc.id))
    report.error(`"id" must be lowercase letters, digits and hyphens: got "${doc.id}"`);
  if (typeof doc.version === 'string' && !/^\d+\.\d+\.\d+$/.test(doc.version))
    report.error(`"version" must look like 1.0.0: got "${doc.version}"`);

  if (doc.params !== undefined) {
    if (doc.params === null || typeof doc.params !== 'object' || Array.isArray(doc.params)) {
      report.error('"params" must be an object of name/value pairs');
    } else {
      for (const [k, v] of Object.entries(doc.params)) {
        if (k.trim() === '') report.error('a parameter name is empty (the Designer rejects the script, VAL-025)');
        if (typeof v !== 'string') report.error(`param "${k}" must be a string, got ${typeof v}`);
      }
    }
  }

  const segmented = doc.segments !== undefined;
  if (segmented && doc.steps !== undefined)
    report.error('a file has either "segments" or "steps", never both');
  if (!segmented && doc.steps === undefined)
    report.error('a file needs "segments" (one per runtime stage) or "steps" (a single browser script)');

  if (segmented) validateSegmented(doc, report);
  else validateFlat(doc, report);

  return report;
}

function validateFlat(doc, report) {
  for (const k of Object.keys(doc)) {
    if (!['id', 'name', 'version', 'targetRuntime', 'params', 'steps'].includes(k))
      report.error(`unknown top-level field "${k}"`);
  }
  const runtime = String(doc.targetRuntime || '').toLowerCase();
  if (!runtime) report.error('"targetRuntime" is required in a flat script (use "browser")');
  else if (!RUNTIMES.includes(runtime)) report.error(`"targetRuntime" must be one of ${RUNTIMES.join(', ')}`);
  else if (runtime === 'desktop')
    report.warn(`targetRuntime "desktop": this skill checks browser and terminal steps. Use the desktop skill for a desktop script.`);

  if (!Array.isArray(doc.steps) || doc.steps.length === 0) {
    report.error('"steps" must be a non-empty array'); return;
  }
  const ctx = { report, runtime, segmented: false, produced: new Map(), label: () => '', params: doc.params || {} };
  checkSteps(doc.steps, ctx);
}

function validateSegmented(doc, report) {
  for (const k of Object.keys(doc)) {
    if (!['id', 'name', 'version', 'params', 'loops', 'segments'].includes(k))
      report.error(`unknown top-level field "${k}" (a segmented file has no targetRuntime and no steps)`);
  }
  if (!Array.isArray(doc.segments) || doc.segments.length === 0) {
    report.error('"segments" must be a non-empty array'); return;
  }

  const produced = new Map();           // storeAs -> {segment}
  const inLoop = checkLoops(doc, report);
  doc.segments.forEach((seg, i) => {
    const where = `segment ${i + 1}${seg && seg.name ? ` "${seg.name}"` : ''}`;
    if (seg === null || typeof seg !== 'object' || Array.isArray(seg)) {
      report.error(`${where}: must be an object`); return;
    }
    for (const k of Object.keys(seg)) {
      if (!SEGMENT_FIELDS.includes(k))
        report.error(`${where}: unknown field "${k}" (allowed: ${SEGMENT_FIELDS.join(', ')})`);
    }
    checkWhen(seg.when, where, report);
    const runtime = String(seg.runtime || '').toLowerCase();
    if (!runtime) report.error(`${where}: "runtime" is required`);
    else if (!RUNTIMES.includes(runtime)) report.error(`${where}: runtime must be one of ${RUNTIMES.join(', ')}`);
    else if (seg.runtime !== runtime) report.warn(`${where}: write the runtime in lower case ("${runtime}")`);

    checkBrowserSettings(seg, runtime, where, report);

    if (!Array.isArray(seg.steps) || seg.steps.length === 0) {
      report.error(`${where}: "steps" must be a non-empty array`); return;
    }
    const ctx = {
      report, runtime, segmented: true, produced,
      segmentIndex: i + 1, label: () => `${where}, `, params: doc.params || {},
      inSegmentLoop: inLoop.has(i + 1),
    };
    checkSteps(seg.steps, ctx);
  });
}

function checkBrowserSettings(seg, runtime, where, report) {
  if (seg.mode !== undefined) {
    if (runtime !== 'browser') report.error(`${where}: "mode" applies to a browser segment only`);
    else if (typeof seg.mode !== 'string' || !BROWSER_MODES.includes(seg.mode.trim().toLowerCase()))
      report.error(`${where}: "mode" must be "headed" or "headless"`);
    else if (seg.mode !== seg.mode.trim().toLowerCase())
      report.warn(`${where}: write the mode in lower case ("${seg.mode.trim().toLowerCase()}")`);
  }
  if (seg.profile !== undefined) {
    if (runtime !== 'browser') report.error(`${where}: "profile" applies to a browser segment only`);
    else if (typeof seg.profile !== 'string' || !PROFILE_NAME.test(seg.profile.trim()))
      report.error(`${where}: "profile" must be letters, digits, dot, dash or underscore`);
    else
      report.warn(`${where}: "profile" uses the signed-in browser folder "${seg.profile.trim()}" on the worker. ` +
        `Sign it in once with: dotnet run -- --login ${seg.profile.trim()} <url>. Only one run at a time may use it.`);
  }
}

// ── terminal steps ──────────────────────────────────────────────────────────────────────────
// A terminal segment runs shell.run steps on the terminal worker: a command in PowerShell
// (default), pwsh, cmd or wsl, or a command registered on the worker (commandRef).
const TERMINAL_PARAMS = ['shell', 'command', 'commandRef', 'args', 'env', 'workingDir', 'timeoutMs', 'okExitCodes', 'storeAs'];
const TERMINAL_SHELLS = ['powershell', 'pwsh', 'cmd', 'wsl'];
const TERMINAL_SHELL_TEXT = ['command', 'args', 'env'];
const TERMINAL_OUTPUTS = ['value', 'exitCode', 'stdout', 'stderr', 'firstLine', 'lineCount'];

function checkTerminalStep(step, where, ctx, defineStore) {
  const { report } = ctx;
  const w = `${where} (${step.action})`;
  if (step.action === 'http.get' || step.action === 'http.post') {
    if (step.parameters && typeof step.parameters === 'object')
      for (const [k, v] of Object.entries(step.parameters))
        if (typeof v === 'string' && /\$\{secret:/i.test(v))
          report.error(`${w}: "${k}": a worker secret (\${secret:...}) cannot be used in an http step; use a group variable (\${env:...}).`);
    checkBrowserStep(step, where, ctx); return;
  }
  if (step.action !== 'shell.run') {
    report.error(`${where}: unknown terminal action "${step.action}". A terminal step uses "shell.run", "http.get" or "http.post".`); return;
  }
  const p = step.parameters;
  if (p === null || typeof p !== 'object' || Array.isArray(p)) { report.error(`${w}: "parameters" object is required`); return; }
  for (const [k, v] of Object.entries(p)) {
    if (!TERMINAL_PARAMS.includes(k)) report.error(`${w}: unknown parameter "${k}" (allowed: ${TERMINAL_PARAMS.join(', ')})`);
    if (typeof v !== 'string') { report.error(`${w}: parameter "${k}" must be a string, got ${typeof v}. Write "${v}" in quotes.`); continue; }
    if (!TERMINAL_SHELL_TEXT.includes(k) && /\$\{secret:/i.test(v))
      report.error(`${w}: "${k}": a secret can only be used in command, args or env.`);
    if (!TERMINAL_SHELL_TEXT.includes(k) && /\$\{env:/i.test(v))
      report.warn(`${w}: "${k}" reads a variable as plain text; the run is refused if that variable is a secret.`);
    checkRefs(v, where, ctx);
  }
  const has = (k) => typeof p[k] === 'string' && p[k].trim() !== '';
  const shell = has('shell') ? p.shell.trim().toLowerCase() : 'powershell';
  if (!TERMINAL_SHELLS.includes(shell)) report.error(`${w}: "shell" must be one of ${TERMINAL_SHELLS.join(', ')}.`);
  if (has('command') === has('commandRef')) report.error(`${w}: give either "command" or "commandRef".`);
  if (has('commandRef') && shell === 'wsl') report.error(`${w}: a registered command (commandRef) does not run in wsl.`);
  const fixed = (k) => has(k) && !p[k].includes('${');
  if (fixed('timeoutMs') && !/^[1-9][0-9]*$/.test(p.timeoutMs.trim())) report.error(`${w}: "timeoutMs" must be a whole number of milliseconds above 0.`);
  if (fixed('okExitCodes') && !/^\s*-?\d+(\s*,\s*-?\d+)*\s*$/.test(p.okExitCodes)) report.error(`${w}: "okExitCodes" must be whole numbers separated by commas, for example "0,1".`);
  if (has('storeAs') && !/^[A-Za-z_][A-Za-z0-9_]*$/.test(p.storeAs.trim())) report.error(`${w}: "storeAs" must be letters, digits and underscores.`);
  if (has('command') && shell === 'cmd' && /\$\{(env|secret):/i.test(p.command) && p.command.includes('!'))
    report.warn(`${w}: a cmd command that reads a variable runs with delayed expansion, so "!" in it marks a variable.`);
  if (has('storeAs')) defineStore(p.storeAs.trim());
}

function checkSteps(steps, ctx) {
  const { report } = ctx;
  checkBlocks(steps, ctx);
  ctx.loopDepth = 0;
  steps.forEach((step, i) => {
    const where = `${ctx.label()}step ${i + 1}`;
    if (step === null || typeof step !== 'object' || Array.isArray(step)) {
      report.error(`${where}: must be an object`); return;
    }
    if (step.stepNumber !== i + 1)
      report.error(`${where}: stepNumber is ${JSON.stringify(step.stepNumber)}, expected ${i + 1}` +
        (ctx.segmented ? ' (restarting at 1 in every segment)' : ''));
    for (const k of Object.keys(step))
      if (!STEP_FIELDS.includes(k)) report.error(`${where}: unknown field "${k}"`);
    if (typeof step.description !== 'string' || step.description.trim() === '')
      report.error(`${where}: "description" is required on every step, also on else, endif, finally and endwhile (the Designer rejects the script, VAL-011)`);
    if (typeof step.action !== 'string' || step.action === '') {
      report.error(`${where}: "action" is required`); return;
    }
    const act = step.action.toLowerCase();
    if (act === 'while') ctx.loopDepth = (ctx.loopDepth || 0) + 1;
    if (MARKERS.includes(act)) checkMarker(step, where, ctx);
    if (act === 'delay' && !ctx.loopDepth) report.warn(`${where} (delay): a fixed delay waits the same time on every system. Wait by checking instead: window.wait, a wait on the element, or a check loop (while, a probe, break, a 500 ms delay between checks, endwhile); see references/loops-and-conditions.md, \"Waiting: check, never sleep\". Keep it only where nothing can be checked, and say why in its description.`);
    if (act === 'endwhile') ctx.loopDepth = Math.max(0, (ctx.loopDepth || 0) - 1);
    if (MARKERS.includes(act)) return;
    if (ctx.runtime === 'browser') checkBrowserStep(step, where, ctx);
    else if (ctx.runtime === 'terminal') checkTerminalStep(step, where, ctx, (name) => defineStoreAs(name, TERMINAL_OUTPUTS, where, ctx));
    else checkOtherRuntimeStep(step, where, ctx);
  });
}

/** A segment of another runtime: structure and variable references only. */
function checkOtherRuntimeStep(step, where, ctx) {
  const p = step.parameters;
  if (p === undefined) return;
  if (p === null || typeof p !== 'object' || Array.isArray(p)) {
    ctx.report.error(`${where} (${step.action}): "parameters" must be an object`); return;
  }
  for (const [k, v] of Object.entries(p)) {
    if (typeof v !== 'string') ctx.report.error(`${where} (${step.action}): parameter "${k}" must be a string`);
    else checkRefs(v, where, ctx);
  }
  if (p.storeAs) defineStoreAs(p.storeAs, null, where, ctx);
}


// A JSON body with its ${...} references stood in for: inside a JSON string a reference becomes
// text, outside one a number, which is how the runtimes put the real values in (escaped inside a
// string). Returns the parse error, or null when the body is valid JSON.
function jsonBodyProblem(body) {
  let out = '', inString = false, escaped = false;
  for (let i = 0; i < body.length; i++) {
    const c = body[i];
    if (c === '$' && body[i + 1] === '{') {
      const end = body.indexOf('}', i + 2);
      if (end > 0) { out += inString ? 'x' : '0'; i = end; escaped = false; continue; }
    }
    out += c;
    if (escaped) { escaped = false; continue; }
    if (c === '\\' && inString) { escaped = true; continue; }
    if (c === '"') inString = !inString;
  }
  try { JSON.parse(out); return null; } catch (e) { return e.message; }
}

function checkBrowserStep(step, where, ctx) {
  const { report } = ctx;
  const found = lookup(step.action);
  if (!found) {
    report.error(`${where}: unknown action "${step.action}". Known: ${Object.keys(ACTIONS).join(', ')}`);
    return;
  }
  const { name, spec } = found;
  if (step.action.toLowerCase().startsWith('desktop.'))
    report.error(`${where}: "${step.action}" is a desktop action; a browser segment cannot contain one`);

  const p = step.parameters;
  if (p === undefined || p === null || typeof p !== 'object' || Array.isArray(p)) {
    if (spec.required.length || spec.element === 'required')
      report.error(`${where} (${name}): "parameters" object is required`);
    return;
  }
  for (const [k, v] of Object.entries(p)) {
    if (typeof v !== 'string') report.error(`${where} (${name}): parameter "${k}" must be a string, got ${typeof v}. Write "${v}" in quotes.`);
    else checkRefs(v, where, ctx);
  }

  for (const r of spec.required)
    if (!p[r]) report.error(`${where} (${name}): required parameter "${r}" is missing`);

  const known = new Set([...spec.required, ...spec.optional, ...META.selectors, 'storeAs']);
  for (const k of Object.keys(p))
    if (!known.has(k)) report.warn(`${where} (${name}): parameter "${k}" is not used by ${name} and is ignored`);

  checkSelector(name, spec, p, where, report);

  if (name === 'navigate' && p.url && !p.url.includes('${') && !/^[a-z][a-z0-9+.-]*:\/\//i.test(p.url))
    report.error(`${where}: "url" must be absolute (https://...), got "${p.url}"`);

  // The runtime reads "ms", "timeoutMs", "limit" and "maxSizeBytes" while it validates the script, which happens
  // before any ${...} is substituted. A variable in one of them is therefore never a number by
  // the time it is read, and the run is rejected. They have to be literal.
  for (const key of ['ms', 'timeoutMs', 'limit', 'maxSizeBytes']) {
    if (p[key] && p[key].includes('${'))
      report.error(`${where}: "${key}" cannot be a variable — it is read before `
        + `\${...} is substituted. Write the number in the step, got "${p[key]}"`);
  }

  if (name === 'delay' && p.ms && !p.ms.includes('${')) {
    if (!/^\d+$/.test(p.ms)) report.error(`${where}: "ms" must be a whole number in a string, got "${p.ms}"`);
    else if (Number(p.ms) > META.maxDelayMs) report.warn(`${where}: a browser delay is capped at ${META.maxDelayMs} ms`);
  }
  if (p.waitMs !== undefined && !String(p.waitMs).includes('${') && (!/^\d+$/.test(p.waitMs) || Number(p.waitMs) > 300000))
    report.error(`${where} (${step.action}): "waitMs" must be a whole number from 0 to 300000.`);
  if (p.timeoutMs && !p.timeoutMs.includes('${') && !/^[1-9]\d*$/.test(p.timeoutMs))
    report.error(`${where}: "timeoutMs" must be a positive whole number in a string, got "${p.timeoutMs}"`);
  if (p.limit && !p.limit.includes('${') && !/^\d+$/.test(p.limit))
    report.error(`${where}: "limit" must be a non-negative whole number in a string, got "${p.limit}"`);

  if (p.maxSizeBytes && !p.maxSizeBytes.includes('${') && !/^\d+$/.test(p.maxSizeBytes))
    report.error(`${where}: "maxSizeBytes" must be a non-negative whole number in a string, got "${p.maxSizeBytes}"`);
  if (p.stampName && !p.stampName.includes('${') && !/^(true|false)$/i.test(p.stampName))
    report.error(`${where}: "stampName" must be "true" or "false", got "${p.stampName}"`);
  if (name === 'download' && !META.elementSelectors.some(s => p[s]))
    report.warn(`${where}: download without an element only waits for a download already under way and can `
      + `miss one the previous click started. Give it the link, button or menu item that starts the file.`);
  if (name === 'upload' && p.path &&!p.path.includes('${') && !/^[a-z]:[\\/]|^\\\\/i.test(p.path))
    report.error(`${where}: "path" must be a full path (C:\\...), got "${p.path}"`);

  if (name === 'assert') checkAssert(p, where, report);

  if (name === 'http.get' || name === 'http.post') {
    if (p.url && !p.url.includes('${') && !/^https?:\/\//i.test(p.url))
      report.error(`${where}: url must start with http:// or https://`);
    if (name === 'http.post' && p.body && (!p.contentType || /json/i.test(p.contentType))) {
      const problem = jsonBodyProblem(p.body);
      if (problem) report.error(`${where}: "body" is not valid JSON (${problem}). Inner quotes are written \\" ; a \${...} inside a JSON string is escaped when the value goes in.`);
    }
  }

  if (p.storeAs) {
    if (!spec.outputs.length)
      report.warn(`${where} (${name}): "${name}" produces no value, so storeAs publishes nothing`);
    defineStoreAs(p.storeAs, spec.outputs, where, ctx);
  }

  for (const [k, v] of Object.entries(p)) {
    if (typeof v !== 'string') continue;
    SECRET_REF.lastIndex = 0;
    let m;
    while ((m = SECRET_REF.exec(v)) !== null) {
      if (!m[1]) report.error(`${where}: "\${secret:}" needs a name, for example "\${secret:MY_PASSWORD}"`);
      else report.warn(`${where}: "${k}" reads secret "${m[1]}". Set TRACTO_SECRET_${m[1].toUpperCase()} on the machine ` +
        `that runs the browser worker. The run is refused before a browser opens if it is missing.`);
    }
  }

  // A password typed in as text. The giveaway is the field it is going into, not the
  // parameter name: the value always arrives as "value", on a field labelled Password.
  const SECRETISH = /password|passwd|pwd|passcode|otp|secret|api[_-]?key|token/i;
  const fieldNames = [p.label, p.placeholder, p.name, p.testId, p.text, p.css, p.xpath]
    .filter(v => typeof v === 'string');
  const looksLikeSecretField = fieldNames.some(v => SECRETISH.test(v));
  for (const k of ['value', 'key']) {
    const v = p[k];
    if (typeof v !== 'string' || v.trim() === '') continue;
    if (v.includes('${secret:') || v.includes('${env:') || v.includes('${param.')) continue;
    if (looksLikeSecretField || SECRETISH.test(k))
      report.error(`${where}: "${k}" puts a literal value into what looks like a secret field ` +
        `(${fieldNames.filter(f => SECRETISH.test(f)).join(', ') || k}). A script is stored and readable: ` +
        `use "\${env:NAME}" (a variable of an Orchestrator group, backed by a secret), "\${secret:NAME}" with ` +
        `TRACTO_SECRET_NAME set on the worker, or sign the browser profile in once.`);
  }
}

function checkSelector(name, spec, p, where, report) {
  const named = META.elementSelectors.filter(s => p[s]);
  const needs = spec.element === 'required'
    || (spec.element === 'kind' && p.kind && !META.assertKindsWithoutElement.includes(String(p.kind).toLowerCase()));

  if (p.name && !p.role)
    report.error(`${where} (${name}): "name" only applies together with "role". Add a role, or name the element another way.`);

  if (needs && named.length === 0)
    report.error(`${where} (${name}): needs a target. Give one of ${META.elementSelectors.join(', ')} (role may add name).`);
  if (named.length > 1)
    report.warn(`${where} (${name}): the element is named ${named.length} ways (${named.join(', ')}); ` +
      `the first that matches exactly one element wins, in the order ${META.elementSelectors.join(' > ')}.`);
  if (spec.element === 'no' && named.length)
    report.warn(`${where} (${name}): ${name} does not act on an element, so ${named.join(', ')} is ignored`);
}

function checkAssert(p, where, report) {
  const kind = String(p.kind || '').toLowerCase();
  if (p.kind && !META.assertKinds.map(k => k.toLowerCase()).includes(kind))
    report.error(`${where}: unknown assert kind "${p.kind}". Known: ${META.assertKinds.join(', ')}`);
  if (META.assertKindsNeedingExpected.includes(kind) && !p.expected)
    report.error(`${where}: assert kind "${p.kind}" needs "expected"`);
}

function defineStoreAs(storeAs, outputs, where, ctx) {
  if (typeof storeAs !== 'string' || storeAs === '') {
    ctx.report.error(`${where}: "storeAs" must be a non-empty name`); return;
  }
  const prev = ctx.produced.get(storeAs);
  if (prev && prev.segment !== ctx.segmentIndex)
    ctx.report.warn(`${where}: storeAs "${storeAs}" was already published by segment ${prev.segment}; later segments see the later value`);
  ctx.produced.set(storeAs, { segment: ctx.segmentIndex, outputs: outputs || [] });
}

// ── environment variable references ─────────────────────────────────────────────────────────
// ${env:NAME}: a variable of a group kept in the Orchestrator (a plain value, or a secret).
// NAME is written out, or built from job parameters only, so that the Orchestrator can check
// what a run is entitled to before it starts. ${credential:...} and ${setting:...} no longer exist.
const NAMED_REF = /\$\{(env|credential|setting):((?:[^${}]|\$\{[^}]*\})*)\}/gi;
const NAME_RULE = /^[A-Za-z_][A-Za-z0-9_]{0,99}$/;
// A variable's full name is GP<group number>_<name>: the number is shown on the group page and
// makes the name unique across all groups. The prefix is always written out, never built.
const FULL_NAME_RULE = /^GP[0-9]+_[A-Za-z_][A-Za-z0-9_]{0,99}$/;

/** Checks each ${env:NAME} reference and returns the text without them. */
function checkNamedRefs(value, where, ctx, checkPart) {
  return value.replace(NAMED_REF, (whole, kind, inner) => {
    kind = kind.toLowerCase();
    if (kind !== 'env') {
      ctx.report.error(`${where}: "${whole}" is no longer supported. Keep the value as a secret or a plain ` +
        `variable in an Orchestrator group and read it as \${env:GP<group number>_NAME}.`);
      return '';
    }
    let fromElsewhere = false;
    const plain = inner.replace(/\$\{([^}]*)\}/g, (part, ref) => {
      ref = ref.trim();
      if (/^param\.[^.]+/.test(ref)) { if (checkPart) checkPart(ref); } else fromElsewhere = true;
      return 'X';
    });
    if (fromElsewhere)
      ctx.report.error(`${where}: "${whole}" builds its name from something other than a job parameter. ` +
        `Write the name out, or use \${param.NAME}.`);
    else if (!/^GP[0-9]+_/.test(inner))
      ctx.report.error(`${where}: "${whole}": a variable name starts with GP<group number>_ written out, for ` +
        `example \${env:GP100_SITE_USERNAME}. The number is on the group page.`);
    else if (!FULL_NAME_RULE.test(plain))
      ctx.report.error(`${where}: "${whole}": after GP<number>_ a variable name uses letters, digits and "_", ` +
        `does not start with a digit and is at most 100 characters.`);
    return '';
  });
}
/** Every ${...} reference must be a builtin, a param, a secret, an env variable, or something published earlier. */
function checkRefs(value, where, ctx) {
  value = checkNamedRefs(value, where, ctx, ref => checkRefs('${' + ref + '}', where, ctx));
  const re = /\$\{([^}]*)\}/g;
  let m;
  while ((m = re.exec(value)) !== null) {
    const ref = m[1].trim();
    if (!ref) { ctx.report.error(`${where}: empty "\${}" reference`); continue; }
    if (/^secret:/i.test(ref)) continue;
    if (BUILTINS.has(ref)) continue;
    if (LOOP_NAMES.has(ref)) {
      if (!ctx.loopDepth) ctx.report.warn(`${where}: "\${${ref}}" is set only inside a while ... endwhile loop.`);
      continue;
    }

    if (ref.startsWith('param.') && LOOP_NAMES.has(ref.slice('param.'.length))) {
      if (!ctx.inSegmentLoop) ctx.report.warn(`${where}: "\${${ref}}" is set only in the segments of a segment loop ("loops").`);
      continue;
    }
    if (ref.startsWith('param.')) {
      const rest = ref.slice('param.'.length);
      const root = rest.split('.')[0];
      if (Object.prototype.hasOwnProperty.call(ctx.params, root)) continue;
      const prev = ctx.produced.get(root);
      if (prev && (!ctx.segmented || prev.segment < ctx.segmentIndex)) continue;
      if (prev && ctx.segmented && prev.segment === ctx.segmentIndex) {
        ctx.report.error(`${where}: "\${${ref}}" is published in this same segment, so it is read without the param prefix: "\${${rest}}"`);
        continue;
      }
      ctx.report.warn(`${where}: "\${${ref}}" is not in params and nothing before it publishes "${root}". ` +
        `A job may still supply it; an unresolved reference is left in the text as written.`);
      continue;
    }

    const root = ref.split('.')[0];
    const prev = ctx.produced.get(root);
    if (!prev) {
      ctx.report.error(`${where}: "\${${ref}}" is not defined. Publish it earlier with storeAs, or use \${param.${ref}} if it comes from an earlier segment.`);
      continue;
    }
    if (ctx.segmented && prev.segment !== ctx.segmentIndex)
      ctx.report.error(`${where}: "\${${ref}}" comes from segment ${prev.segment}, so it is read as "\${param.${ref}}"`);
  }
}

const file = process.argv[2];
if (!file) {
  console.error('usage: node validate.js <script.json>');
  process.exit(2);
}
process.exit(validate(file).print() ? 0 : 1);
