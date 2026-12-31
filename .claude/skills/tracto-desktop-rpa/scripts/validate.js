#!/usr/bin/env node
// Validates a Tracto Designer-format script offline. No services and no packages needed.
// Two shapes are accepted:
//   flat:      { id, name, version, targetRuntime, steps }
//   segmented: { id, name, version, params?, segments: [ { name?, runtime, steps } ] }
// Desktop and terminal steps get the full action checks. Browser steps get structural and
// variable-reference checks only; this skill does not own their action table.
// Usage: node validate.js <script.json> [more.json ...]
// Exit code 0 = no errors (warnings allowed), 1 = errors, 2 = bad usage.

const fs = require('fs');
const path = require('path');

const ACTIONS = JSON.parse(fs.readFileSync(path.join(__dirname, 'actions.json'), 'utf8'));
const BUILTINS = new Set(['now.iso', 'now.local', 'now.date', 'now.time', 'now.stamp']);
const BOOL_PARAMS = new Set(['rightClick', 'attachIfRunning', 'overwrite']);
const INT_PARAMS = new Set(['ms', 'timeoutMs', 'delta', 'maxChars', 'waitMs']);
// Block markers of a desktop segment: handled by the engine, not by an action handler.
const MARKERS = ['if', 'elseif', 'else', 'endif', 'while', 'endwhile', 'break', 'continue', 'finally'];
// The options of a while, besides its condition, and the names a loop sets for its steps.
const LOOP_KEYS = ['maxIterations', 'timeoutMinutes', 'onError'];
const LOOP_NAMES = new Set(['loop.index', 'loop.failed', 'loop.error']);
const DEFAULT_MAX_ITERATIONS = 100000;
const CONDITION_OPS = ['equals', 'notEquals', 'contains', 'startsWith', 'endsWith', 'isEmpty', 'notEmpty', 'gt', 'gte', 'lt', 'lte'];
const RUNTIMES = ['desktop', 'browser', 'terminal'];
const SEGMENT_FIELDS = ['name', 'runtime', 'mode', 'profile', 'when', 'steps'];
// A segment's "when" is checked by the Orchestrator just before it would queue the segment;
// the segment is skipped when it does not hold. It reads ${param.name} values only: the job's
// params and the outputs of earlier segments (not this segment's own, which do not exist yet).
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

const BROWSER_MODES = ['headed', 'headless'];
const PROFILE_NAME = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;
// 'condition' is accepted and ignored by every runtime. The Designer writes it on every
// step it exports, so rejecting it would fail every file that came out of the Designer.
const STEP_FIELDS = ['stepNumber', 'action', 'description', 'parameters', 'condition'];
const SHEET_FIELDS = {
  '/batch': ['header', 'startRow', 'endRow', 'rows', 'scanned', 'count', 'endOfData', 'nextStartRow', 'text'],
  '/update': ['rows', 'cells'],
  '/apply': ['updated', 'rows', 'text'],
  '/cell': ['row', 'column', 'value', 'found'],
  '/process/start': ['batchId', 'state', 'total'],
};

function checkHostDrift(report) {
  // Compare the action list with the handlers in the repo, when the script is run inside it.
  let dir = __dirname;
  for (let i = 0; i < 8; i++, dir = path.dirname(dir)) {
    const handlers = path.join(dir, 'tracto', 'desktop-runtime', 'src', 'Tracto.Desktop.Actions', 'Handlers');
    if (!fs.existsSync(handlers)) continue;
    const live = new Set();
    for (const f of fs.readdirSync(handlers).filter((n) => n.endsWith('.cs'))) {
      const m = /ActionName\s*=>\s*"([^"]+)"/.exec(fs.readFileSync(path.join(handlers, f), 'utf8'));
      if (m) live.add(m[1]);
    }
    live.delete('action'); // recorder fallback, not for hand-written scripts
    for (const a of live) if (!ACTIONS[a]) report.warn(`Host has action "${a}" that this validator does not know. Update scripts/actions.json and references/actions.md.`);
    for (const a of Object.keys(ACTIONS)) if (!live.has(a)) report.warn(`Validator lists "${a}" but no handler with that name exists in the repo.`);
    return;
  }
}

function validate(file) {
  const errors = [];
  const warnings = [];
  const report = { error: (m) => errors.push(m), warn: (m) => warnings.push(m) };

  let text;
  try { text = fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, ''); }
  catch (e) { return { errors: [`cannot read file: ${e.message}`], warnings }; }

  let doc;
  try { doc = JSON.parse(text); }
  catch (e) { return { errors: [`not valid JSON: ${e.message}`], warnings }; }
  if (doc === null || typeof doc !== 'object' || Array.isArray(doc)) return { errors: ['the file must contain one JSON object'], warnings };

  if (doc.script && doc.schemaVersion !== undefined)
    report.error('This is the runtime envelope ({"schemaVersion","script"}). Write the flat Designer format; the Designer wraps it on publish.');
  else if (doc.payload !== undefined)
    report.error('This is an upload body ({"schemaVersion","payload"}). Write the flat Designer format.');

  const segmented = doc.segments !== undefined;
  const top = segmented ? ['id', 'name', 'version', 'params', 'loops', 'segments'] : ['id', 'name', 'version', 'targetRuntime', 'steps'];
  const required = segmented ? ['id', 'name', 'version', 'segments'] : ['id', 'name', 'version', 'targetRuntime', 'steps'];
  for (const k of required) if (doc[k] === undefined) report.error(`missing top-level field "${k}"`);
  for (const k of Object.keys(doc)) {
    if (top.includes(k)) continue;
    if (segmented && (k === 'targetRuntime' || k === 'steps'))
      report.error(`"${k}" is not allowed in a segmented script: each segment declares its own "runtime" and "steps"`);
    else report.error(`unknown top-level field "${k}" (allowed: ${top.join(', ')})`);
  }

  if (typeof doc.id === 'string' && !/^[a-z0-9][a-z0-9-]*[a-z0-9]$/.test(doc.id))
    report.error(`id "${doc.id}" must be lowercase letters, digits and hyphens, not starting or ending with a hyphen`);
  if (typeof doc.version === 'string' && !/^\d+\.\d+\.\d+$/.test(doc.version))
    report.error(`version "${doc.version}" must look like 1.0.0`);

  if (segmented) validateSegmented(doc, report);
  else validateFlat(doc, report);

  checkHostDrift(report);
  return { errors, warnings };
}

// ── flat script ─────────────────────────────────────────────────────────────────────────────
function validateFlat(doc, report) {
  const rt = doc.targetRuntime;
  if (rt !== undefined && !RUNTIMES.includes(rt))
    report.error(`targetRuntime must be one of ${RUNTIMES.join(', ')}, got "${rt}"`);
  if (!Array.isArray(doc.steps) || doc.steps.length === 0) {
    report.error('"steps" must be a non-empty array');
    return;
  }
  const runtime = RUNTIMES.includes(rt) ? rt : 'desktop';
  if (runtime === 'browser')
    report.warn(`targetRuntime "browser": this skill documents desktop and terminal actions, so browser steps are checked for structure and variable references only.`);
  const ctx = { report, runtime, segmented: false, declared: new Set(), produced: new Map(), local: new Map(), warnedParams: new Set(), label: () => '' };
  checkSteps(doc.steps, ctx);
}

// ── segmented script ────────────────────────────────────────────────────────────────────────
// "mode" overrides the browser host's own headed/headless setting for one segment, and
// "profile" names a browser profile folder on the worker so sites stay signed in. Both mean
// nothing to a desktop or terminal segment. How long the browser stays open after the run is
// always the browser host's own PAUSE_AFTER_RUN_MS setting — not a script field.
function checkBrowserSettings(seg, runtime, where, report) {
  for (const k of ['mode', 'profile']) {
    if (seg[k] !== undefined && runtime !== 'browser')
      report.error(`${where}: "${k}" applies to a browser segment only.`);
  }
  if (seg.profile !== undefined && runtime === 'browser') {
    if (typeof seg.profile !== 'string' || !PROFILE_NAME.test(seg.profile.trim()))
      report.error(`${where}: "profile" must be 1 to 64 characters of letters, digits, dash, underscore or dot.`);
    else
      report.warn(`${where}: "profile" reuses the signed-in browser folder "${seg.profile.trim()}" on the worker. ` +
                  `Sign it in once with: dotnet run -- --login ${seg.profile.trim()}`);
  }
  if (seg.mode !== undefined && runtime === 'browser') {
    if (typeof seg.mode !== 'string' || !BROWSER_MODES.includes(seg.mode.trim().toLowerCase()))
      report.error(`${where}: "mode" must be ${BROWSER_MODES.map(m => `"${m}"`).join(' or ')}.`);
    else if (seg.mode !== seg.mode.trim().toLowerCase())
      report.warn(`${where}: write the mode in lower case ("${seg.mode.trim().toLowerCase()}").`);
  }
}

function validateSegmented(doc, report) {
  const declared = new Set();
  if (doc.params !== undefined) {
    if (doc.params === null || typeof doc.params !== 'object' || Array.isArray(doc.params)) report.error('"params" must be an object of name: value pairs');
    else for (const [k, v] of Object.entries(doc.params)) {
      declared.add(k);
      if (k.trim() === '') report.error('a parameter name is empty (the Designer rejects the script, VAL-025)');
      if (v !== null && !['string', 'number', 'boolean'].includes(typeof v))
        report.error(`params.${k} must be a string, number, boolean or null, got ${Array.isArray(v) ? 'array' : typeof v}`);
    }
  }
  if (!Array.isArray(doc.segments) || doc.segments.length === 0) {
    report.error('"segments" must be a non-empty array');
    return;
  }

  const produced = new Map(); // storeAs name -> { runtime, action, fields, sheetRoute, segment }
  const warnedParams = new Set();
  const inLoop = checkLoops(doc, report);
  doc.segments.forEach((seg, i) => {
    const n = i + 1;
    const name = seg && typeof seg === 'object' && typeof seg.name === 'string' && seg.name ? ` "${seg.name}"` : '';
    const where = `segment ${n}${name}`;
    if (seg === null || typeof seg !== 'object' || Array.isArray(seg)) { report.error(`${where}: must be an object with "runtime" and "steps"`); return; }
    for (const k of Object.keys(seg)) if (!SEGMENT_FIELDS.includes(k)) report.error(`${where}: unknown field "${k}" (allowed: ${SEGMENT_FIELDS.join(', ')})`);
    if (seg.name !== undefined && typeof seg.name !== 'string') report.error(`${where}: "name" must be a string`);
    if (typeof seg.runtime !== 'string' || !RUNTIMES.includes(seg.runtime.trim().toLowerCase())) {
      report.error(`${where}: "runtime" must be one of ${RUNTIMES.join(', ')}`);
      return;
    }
    const runtime = seg.runtime.trim().toLowerCase();
    if (seg.runtime !== runtime) report.warn(`${where}: write the runtime in lower case ("${runtime}").`);
    checkBrowserSettings(seg, runtime, where, report);
    const whenCtx = { report, runtime: 'desktop', segmented: true, declared, produced, warnedParams, local: new Map() };
    checkWhen(seg.when, where, report, (ref, w) => checkParamRef(ref, ref.slice(6), w, whenCtx));
    if (!Array.isArray(seg.steps) || seg.steps.length === 0) { report.error(`${where}: "steps" must be a non-empty array`); return; }

    const ctx = {
      report, runtime, segmented: true, declared, produced, warnedParams,
      local: new Map(), label: () => `${where}, `, segmentNumber: n, inSegmentLoop: inLoop.has(n),
    };
    checkSteps(seg.steps, ctx);
    for (const [k, v] of ctx.local) {
      if (produced.has(k)) report.warn(`${where}: storeAs "${k}" was already produced by segment ${produced.get(k).segment}; the later value is the one later segments see.`);
      produced.set(k, { ...v, segment: n });
    }
  });
}

// ── steps ───────────────────────────────────────────────────────────────────────────────────
// ── terminal steps ──────────────────────────────────────────────────────────────────────────
// A terminal segment runs shell.run steps on the terminal worker: a command in PowerShell
// (default), pwsh, cmd or wsl, or a command registered on the worker (commandRef).
const TERMINAL_PARAMS = ['shell', 'command', 'commandRef', 'args', 'env', 'workingDir', 'timeoutMs', 'okExitCodes', 'storeAs'];
const TERMINAL_SHELLS = ['powershell', 'pwsh', 'cmd', 'wsl'];
const TERMINAL_SHELL_TEXT = ['command', 'args', 'env'];
const TERMINAL_OUTPUTS = ['value', 'exitCode', 'stdout', 'stderr', 'firstLine', 'lineCount'];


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

function checkTerminalStep(step, where, ctx, defineStore) {
  {
    const cmd = String((step.parameters || {}).command || '');
    if (/\bStart-Sleep\b|(^|[\s;&|])(sleep\s+\d|timeout\s+\/t)/i.test(cmd) && !/\b(until|while|for)\b/i.test(cmd))
      ctx.report.warn(`${where} (shell.run): the command sleeps a fixed time. Wait by checking instead: a loop with a limit (PowerShell do { ... } until (...)), or a check loop of steps; see references/loops-and-conditions.md, "Waiting: check, never sleep".`);
  }
  const { report } = ctx;
  const w = `${where} (${step.action})`;
  if (step.action === 'http.get' || step.action === 'http.post') {
    if (step.parameters && typeof step.parameters === 'object')
      for (const [k, v] of Object.entries(step.parameters))
        if (typeof v === 'string' && /\$\{secret:/i.test(v))
          report.error(`${w}: "${k}": a worker secret (\${secret:...}) cannot be used in an http step; use a group variable (\${env:...}).`);
    checkDesktopStep(step, where, ctx); return;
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

function checkSteps(steps, ctx) {
  const { report } = ctx;
  checkBlocks(steps, ctx);
  ctx.loopDepth = 0;
  // Which branch of which block each step is in, so a storeAs reused in another branch of the
  // same block (only one of them runs) is not reported as overwritten.
  const path = []; let blockId = 0;
  ctx.branchOf = ctx.branchOf || new Map();
  steps.forEach((step, i) => {
    const where = `${ctx.label()}step ${i + 1}`;
    const act = step && typeof step.action === 'string' ? step.action.toLowerCase() : '';
    if (act === 'elseif' || act === 'else') { if (path.length) path[path.length - 1] = [path[path.length - 1][0], path[path.length - 1][1] + 1]; }
    else if (act === 'endif') path.pop();
    ctx.path = path.map(p => p.slice());
    if (act === 'while') ctx.loopDepth = (ctx.loopDepth || 0) + 1;
    else if (act === 'endwhile') ctx.loopDepth = Math.max(0, (ctx.loopDepth || 0) - 1);
    if (act === 'if') path.push([++blockId, 0]);
    if (act === 'delay' && !ctx.loopDepth) ctx.report.warn(`${where} (delay): a fixed delay waits the same time on every system. Wait by checking instead: window.wait, a wait on the element, or a check loop (while, a probe, break, a 500 ms delay between checks, endwhile); see references/loops-and-conditions.md, \"Waiting: check, never sleep\". Keep it only where nothing can be checked, and say why in its description.`);
    if (step === null || typeof step !== 'object' || Array.isArray(step)) { report.error(`${where}: must be an object`); return; }
    if (step.stepNumber !== i + 1) report.error(`${where}: stepNumber is ${JSON.stringify(step.stepNumber)}, expected ${i + 1} (1-based, in order, no gaps${ctx.segmented ? ', restarting at 1 in every segment' : ''})`);
    for (const k of Object.keys(step)) if (!STEP_FIELDS.includes(k)) report.error(`${where}: unknown field "${k}"`);
    if (typeof step.description !== 'string' || step.description.trim() === '')
      report.error(`${where}: "description" is required on every step, also on else, endif, finally and endwhile (the Designer rejects the script, VAL-011)`);
    if (typeof step.action !== 'string' || step.action === '') { report.error(`${where}: "action" is required`); return; }
    if (MARKERS.includes(step.action.toLowerCase())) checkMarker(step, where, ctx);
    else if (ctx.runtime === 'desktop') checkDesktopStep(step, where, ctx);
    else if (ctx.runtime === 'terminal') checkTerminalStep(step, where, ctx, (name) => defineStoreAs(name, step, null, where, ctx));
    else checkGenericStep(step, where, ctx);
  });
}

function checkGenericStep(step, where, ctx) {
  const { report } = ctx;
  const p = step.parameters;
  if (p === undefined) return;
  if (p === null || typeof p !== 'object' || Array.isArray(p)) { report.error(`${where} (${step.action}): "parameters" must be an object`); return; }
  for (const [k, v] of Object.entries(p)) {
    if (typeof v !== 'string') report.error(`${where} (${step.action}): parameter "${k}" must be a string, got ${typeof v}. Write "${v}" in quotes.`);
    else checkRefs(v, where, ctx);
  }
  if (step.action === 'http.post' && typeof p.body === 'string' && (!p.contentType || /json/i.test(p.contentType))) {
    const problem = jsonBodyProblem(p.body);
    if (problem) report.error(`${where}: "body" is not valid JSON once its values are put in (${problem}).`);
  }
  if (p.storeAs !== undefined) defineStoreAs(p.storeAs, step, null, where, ctx);
}

function checkDesktopStep(step, where, ctx) {
  const { report } = ctx;
  const spec = ACTIONS[step.action];
  if (!spec) { report.error(`${where}: unknown action "${step.action}". Known: ${Object.keys(ACTIONS).join(', ')}`); return; }
  if (!step.parameters || typeof step.parameters !== 'object') { report.error(`${where} (${step.action}): "parameters" object is required`); return; }

  const p = step.parameters;
  for (const [k, v] of Object.entries(p)) {
    if (typeof v !== 'string') report.error(`${where} (${step.action}): parameter "${k}" must be a string, got ${typeof v}. Write "${v}" in quotes.`);
  }
  for (const r of spec.required) if (p[r] === undefined || p[r] === '') report.error(`${where} (${step.action}): required parameter "${r}" is missing`);
  for (const k of Object.keys(p)) {
    if (k !== 'storeAs' && !spec.required.includes(k) && !spec.optional.includes(k))
      report.warn(`${where} (${step.action}): parameter "${k}" is not used by this action and is ignored`);
  }
  for (const [k, v] of Object.entries(p)) {
    if (typeof v !== 'string' || v.includes('${')) continue;
    if (BOOL_PARAMS.has(k) && !/^(true|false)$/i.test(v)) report.error(`${where}: "${k}" must be "true" or "false"`);
    if (INT_PARAMS.has(k) && !/^-?\d+$/.test(v)) report.error(`${where}: "${k}" must be a whole number in a string, got "${v}"`);
    if (k === 'coordinates' && !/^\d+,\d+$/.test(v)) report.error(`${where}: "coordinates" must be "x,y", got "${v}"`);
    if (k === 'offset' && !/^-?\d+,-?\d+$/.test(v)) report.error(`${where}: "offset" must be "x,y", got "${v}"`);
  }
  if (step.action === 'delay' && /^\d+$/.test(p.ms || '') && Number(p.ms) > 30000) report.error(`${where}: a desktop delay cannot be longer than 30000 ms (the Designer rejects the script, VAL-040)`);
  // Backslashes lost when the file was written through a shell (C:\data\new.txt becomes "C:data" + newline + "ew.txt").
  for (const [k, v] of Object.entries(p)) {
    if (typeof v !== 'string') continue;
    if (/(^|[\s"'])[A-Za-z]:(?![\\/\s]|$)[^\s]/.test(v) && !/^[a-z][a-z0-9+.-]*:\/\//i.test(v))
      report.error(`${where}: "${k}" has a drive letter without a path separator ("${v.slice(0, 60)}"). Backslashes were probably lost when the file was written. Write the JSON with a file-writing tool, not a shell heredoc, and double each backslash.`);
    if (['filePath', 'path', 'executable', 'args', 'url', 'window', 'windowTitle'].includes(k) && /[\n\r\t]/.test(v))
      report.error(`${where}: "${k}" contains a line break or tab. A "\\n" or "\\t" inside a Windows path was probably written by mistake (use \\\\ for each backslash).`);
  }
  if (step.action === 'app.launch' && p.executable === 'notepad') report.warn(`${where}: prefer "notepad.exe"`);
  if (step.action === 'app.launch' && typeof p.executable === 'string' && !p.executable.includes('${')) {
    const exe = p.executable.toLowerCase().replace(/^.*[\\/]/, '');
    if (/^(cmd|powershell|pwsh|robocopy|xcopy|python|node|wsl)(\.exe)?$/.test(exe))
      report.warn(`${where}: app.launch of a console program (${exe}) does the work but then fails the step, because it waits for a window. Run it from the Run dialog instead (recipe: run a shell command).`);
    if (/\.(pdf|docx?|xlsx?|pptx?|txt|csv)$/.test(exe))
      report.warn(`${where}: app.launch with a document path depends on a default app and usually fails. Open the file with an explicit program from the Run dialog.`);
    if (/^(msedge|chrome|firefox)(\.exe)?$/.test(exe))
      report.warn(`${where}: app.launch of a browser that may already be running fails the step even though the window opens. Use the Run dialog.`);
  }
  if (step.action === 'app.launch' && typeof p.args === 'string' && p.args.includes('"'))
    report.warn(`${where}: args are split on spaces, so a quoted value with spaces is broken apart. Keep paths free of spaces.`);
  if (step.action === 'type' && typeof p.value === 'string' && /\{(ENTER|TAB|ESC|F\d+)\}/i.test(p.value))
    report.warn(`${where}: type sends braces as plain text. Use a key step for Enter, Tab and Escape.`);
  if (step.action === 'key' && /^alt\+f4$/i.test(p.key || '') && !p.window)
    report.warn(`${where}: Alt+F4 without "window" closes whatever window is active.`);
  if ((step.action === 'type' || step.action === 'key') && typeof p.window === 'string' && /^notepad$/i.test(p.window.trim()))
    report.warn(`${where}: window "Notepad" matches any Notepad window or tab; use a more specific title when others may be open.`);
  if (step.action === 'file.read' && typeof p.path === 'string' && !p.path.includes('${') && !/^([A-Za-z]:[\\/]|%[A-Za-z_]+%|\\\\)/.test(p.path))
    report.warn(`${where}: file.read needs a full path (or %VARIABLE%\\...); "${p.path.slice(0, 60)}" is relative to the Host's working directory.`);

  // variable references
  for (const v of Object.values(p)) if (typeof v === 'string') checkRefs(v, where, ctx);

  // http.post / http.get checks, including the sheet service
  if ((step.action === 'http.post' || step.action === 'http.get') && typeof p.url === 'string' && !p.url.includes('${')) {
    if (!/^https?:\/\//i.test(p.url)) report.error(`${where}: url must start with http:// or https://`);
  }
  let sheetRoute = null;
  if (step.action === 'http.post' && typeof p.url === 'string') {
    const m = /^https?:\/\/(?:localhost|127\.0\.0\.1):5090(\/[a-z]*(?:\/[a-z]+)?)/i.exec(p.url);
    if (m) sheetRoute = m[1];
  }
  if (step.action === 'http.post' && p.body && !p.body.includes('${')) {
    let body;
    try { body = JSON.parse(p.body); }
    catch (e) { if (!p.contentType || /json/i.test(p.contentType)) report.error(`${where}: "body" is not valid JSON (${e.message}). Inner quotes must be escaped as \\" and backslashes in paths doubled or written as /.`); }
    if (body && sheetRoute) checkSheetBody(sheetRoute, body, where, report);
  } else if (step.action === 'http.post' && p.body && (!p.contentType || /json/i.test(p.contentType))) {
    const problem = jsonBodyProblem(p.body);
    if (problem) report.error(`${where}: "body" is not valid JSON once its values are put in (${problem}). A \${...} inside a JSON string is escaped when the value goes in; one outside a string goes in as written.`);
  }
  if (sheetRoute && !SHEET_FIELDS[sheetRoute]) report.error(`${where}: sheet-service has no route "${sheetRoute}". Use /batch, /cell, /update, /apply or /process/start.`);

  if (p.storeAs !== undefined) defineStoreAs(p.storeAs, step, sheetRoute, where, ctx);
}

function defineStoreAs(name, step, sheetRoute, where, ctx) {
  const { report } = ctx;
  if (typeof name !== 'string' || !/^[A-Za-z][A-Za-z0-9_]*$/.test(name)) { if (name !== '') report.error(`${where}: storeAs "${name}" must be letters, digits and underscores`); return; }
  const exclusive = (a, b) => (a || []).some(([id, br]) => (b || []).some(([id2, br2]) => id === id2 && br !== br2));
  const before = ctx.branchOf.get(name);
  ctx.branchOf.set(name, ctx.path);
  if (ctx.local.has(name) && !exclusive(before, ctx.path)) report.warn(`${where}: storeAs "${name}" was already used by an earlier step and its outputs are overwritten`);
  ctx.local.set(name, {
    runtime: ctx.runtime, action: step.action,
    fields: sheetRoute ? SHEET_FIELDS[sheetRoute] : null, sheetRoute,
  });
}

// ── variable references ─────────────────────────────────────────────────────────────────────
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
function checkRefs(value, where, ctx) {
  value = checkNamedRefs(value, where, ctx, ref => checkRef(ref, where, ctx));
  for (const m of value.matchAll(/\$\{([^}]+)\}/g)) checkRef(m[1], where, ctx);
}

function checkRef(ref, where, ctx) {
  const { report } = ctx;
  if (BUILTINS.has(ref)) return;
  if (LOOP_NAMES.has(ref)) {
    if (!ctx.loopDepth) report.warn(`${where}: "\${${ref}}" is set only inside a while ... endwhile loop.`);
    return;
  }
  const desktop = ctx.runtime === 'desktop';

  if (ref.startsWith('param.')) { checkParamRef(ref, ref.slice(6), where, ctx); return; }

  if (!desktop) {
    // Browser and terminal steps: secrets and earlier storeAs names are valid; anything else is only a warning.
    if (/^secret:/i.test(ref)) {
      if (!/^secret:[A-Za-z0-9_]+$/i.test(ref)) report.warn(`${where}: "\${${ref}}" is not a valid secret reference; use \${secret:NAME} with letters, digits and underscores.`);
      return;
    }
    const base = ref.split('.')[0];
    if (!ctx.local.has(base)) report.warn(`${where}: "\${${ref}}" is used but no earlier step in this segment has storeAs "${base}".`);
    return;
  }

  const [ns, ...rest] = ref.split('.');
  const field = rest.join('.');
  const src = ctx.local.get(ns);
  if (!src) {
    if (ctx.produced.has(ns))
      report.error(`${where}: "\${${ref}}" was stored by segment ${ctx.produced.get(ns).segment}. Values from an earlier segment arrive as params: write "\${param.${ref}}".`);
    else
      report.error(`${where}: "\${${ref}}" is used but no earlier step has storeAs "${ns}". The text would be sent literally.`);
    return;
  }
  checkField(src, ns, field, ref, where, report);
}

function checkParamRef(ref, name, where, ctx) {
  const { report } = ctx;
  if (name === '') { report.warn(`${where}: "\${${ref}}" names no parameter.`); return; }
  if (ctx.declared.has(name)) return;
  if (LOOP_NAMES.has(name)) {
    if (!ctx.inSegmentLoop) report.warn(`${where}: "\${${ref}}" is set only in the segments of a segment loop ("loops").`);
    return;
  }
  const [base, ...rest] = name.split('.');
  const field = rest.join('.');
  const src = ctx.produced.get(base);
  if (src) {
    if (src.runtime === 'desktop') checkField(src, base, field, ref, where, report, true);
    return; // a browser step exposes its storeAs value as "name" and "name.value"; other fields are not listed here
  }
  if (ctx.warnedParams.has(name)) return;
  ctx.warnedParams.add(name);
  if (ctx.segmented)
    report.warn(`${where}: "\${${ref}}" is not declared in "params" and no earlier segment has storeAs "${base}". It must be supplied in the "params" of POST /jobs.`);
  else
    report.warn(`${where}: "\${${ref}}" is read from the job parameters. A flat script cannot declare them, so supply "${name}" in the "params" of POST /jobs.`);
}

function checkField(src, ns, field, ref, where, report, asParam) {
  const s = ACTIONS[src.action];
  const shown = asParam ? `\${param.${ns}.<field>}` : `\${${ns}.<field>}`;
  if (!field) { report.warn(`${where}: "\${${ref}}" has no field; use ${shown}`); return; }
  if (!s.outputs.includes(field) && !(src.fields && src.fields.includes(field)) && !s.flattensJson)
    report.warn(`${where}: step with storeAs "${ns}" (${src.action}) has no output "${field}". Outputs: ${s.outputs.join(', ') || 'none'}`);
  else if (s.flattensJson && !s.outputs.includes(field) && src.fields && !src.fields.includes(field))
    report.error(`${where}: "\${${ref}}" is not returned by ${src.sheetRoute}. Available: ${src.fields.join(', ')}`);
}

function checkSheetBody(route, b, where, report) {
  const src = b.source;
  if (!src || typeof src !== 'object') { report.error(`${where}: sheet-service body needs "source": {"path", "sheet"}`); return; }
  if (!src.path) report.error(`${where}: source.path is required`);
  if (!src.sheet) report.error(`${where}: source.sheet (worksheet tab name) is required`);
  if (typeof src.path === 'string' && /^[A-Za-z]:\\/.test(src.path)) report.warn(`${where}: use forward slashes in source.path (C:/data/book.xlsx)`);
  for (const k of ['startRow', 'endRow', 'limit', 'headerRow']) {
    if (b[k] !== undefined && !Number.isInteger(b[k])) report.error(`${where}: "${k}" must be a number, not a string`);
  }
  if (b.startRow !== undefined && b.startRow < 2 && b.headerRow === undefined) report.warn(`${where}: startRow ${b.startRow} is the header row; data starts at row 2`);
  if (b.pending) {
    if (!b.pending.column) report.error(`${where}: pending.column is required`);
    if (!Array.isArray(b.pending.doneValues)) report.error(`${where}: pending.doneValues must be an array`);
  }
  if (route === '/apply') {
    if (!Number.isInteger(b.limit) || b.limit < 1) report.error(`${where}: /apply needs "limit" of at least 1`);
    if (!b.set || typeof b.set !== 'object' || Object.keys(b.set).length === 0) report.error(`${where}: /apply needs a non-empty "set" object`);
    else for (const [k, val] of Object.entries(b.set)) if (typeof val !== 'string') report.error(`${where}: set.${k} must be a string, got ${typeof val}`);
  }
  if (route === '/process/start') {
    const c = b.child;
    if (!c || typeof c !== 'object' || !c.artifactId || !c.version) report.error(`${where}: /process/start needs "child": {"artifactId", "version"}, the published script to run for each row`);
    for (const k of ['params', 'outputs']) {
      if (!b[k] || typeof b[k] !== 'object' || Object.keys(b[k]).length === 0) report.error(`${where}: /process/start needs a non-empty "${k}" object`);
      else for (const [name, col] of Object.entries(b[k])) if (typeof col !== 'string' || !col) report.error(`${where}: ${k}.${name} must be a column name`);
    }
    if (b.timeoutSeconds !== undefined && (!Number.isInteger(b.timeoutSeconds) || b.timeoutSeconds < 1)) report.error(`${where}: timeoutSeconds must be a whole number of at least 1`);
  }
  if (route === '/cell') {
    if (!Number.isInteger(b.row) || b.row < 1) report.error(`${where}: /cell needs "row" as a number of at least 1 (the sheet row, header is row 1)`);
    if (typeof b.column !== 'string' || !b.column) report.error(`${where}: /cell needs "column", a header name`);
  }
  if (route === '/update' && !b.rows && !b.updates) report.error(`${where}: /update needs "rows" (or "updates")`);
  if (route === '/update' && Array.isArray(b.rows))
    b.rows.forEach((r, i) => { if (!Number.isInteger(r.row) || !r.values) report.error(`${where}: rows[${i}] needs {"row": <number>, "values": {...}}`); });
}

const files = process.argv.slice(2);
if (files.length === 0) { console.error('usage: node validate.js <script.json> [...]'); process.exit(2); }
let failed = false;
for (const f of files) {
  const { errors, warnings } = validate(f);
  console.log(`${f}: ${errors.length} error(s), ${warnings.length} warning(s)`);
  errors.forEach((e) => console.log(`  ERROR  ${e}`));
  warnings.forEach((w) => console.log(`  warn   ${w}`));
  if (errors.length) failed = true;
}
process.exit(failed ? 1 : 0);
