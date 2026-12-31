#!/usr/bin/env node
// Finds mistakes in the working folder of a bot before it is pushed. Needs only Node 18+.
//
// Usage: node check-solution.js <bot-id>.v.json <bot>-solution [--needs-redesign <id>[,<id>...]] [--waiting <id>[,<id>...]]
// Exit code 0 = no errors (warnings are possible), 1 = errors, 2 = bad usage or a file that cannot be read.
//
// Checked:
//   solution.json     fields, names, ids, files, defaults, no secret value
//   every V step      built in a flow, given with --needs-redesign, or left out by an agreed change
//   cloud flows       names, runAfter, expressions, variables, connections, one trigger, an error report
//   desktop flows     blocks, subflows, labels, variables, inputs and outputs, UI elements, no header lines
//   all files         passwords, keys, tokens, mail addresses, paths of a user
//
// The link between flow and V: the description of an action or trigger of a cloud flow, and a comment
// line above the actions of a desktop flow, starts with the ids of the V steps, comma separated, then a
// colon ("main-2, main-3: log the start"), or with "added:" for what no V step asks for. In a desktop
// flow it holds until the next such comment.
//
// Each V step has to be one of:
//   built              an action names it
//   needs redesign     given with --needs-redesign, the steps that cannot be built
//   covered by parent  inside a step given with --needs-redesign, or in a flow called only from such
//                      steps; an elseIf, case, catch, branch or transition that has an id and is not
//                      named is covered by the step that holds it
//   left out           removed by an agreed change, or inside such a step
// Naming the step that holds others does not cover the steps inside it: each of them is named too.
// The agreed form counts: the fields under "agreed" replace those of today. A step that stands only in
// "proposed" of a question is not part of the bot and must not be built.

const fs = require('fs');
const path = require('path');
const { RESERVED, validateSolution, buildFiles, expressionsIn, tokensOf, callsOf, readJson, readText, MARKER, TOKEN, CONNECTION_ACTION } = require('./build-solution');

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const list = (v) => (Array.isArray(v) ? v : []);
const lower = (v) => String(v).toLowerCase();

// ---------------------------------------------------------------------------------------------
// Coverage of the V document

const STEP_LISTS = ['steps', 'then', 'else', 'default', 'finally', 'entry', 'exit', 'nodes', 'states', 'trigger'];
const ENTRY_LISTS = ['elseIf', 'catch', 'cases', 'branches', 'transitions'];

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

// The ids a description starts with; null for "added"; undefined when it has neither.
function linkOf(description) {
  const m = /^([^:]*):\s*\S/.exec(typeof description === 'string' ? description : '');
  if (!m) return undefined;
  if (m[1].trim() === 'added') return null;
  const ids = m[1].split(',').map((s) => s.trim());
  return ids.every((id) => id && !/\s/.test(id)) ? ids : undefined;
}

// links: [{ place, ids }], one per action or comment that names V steps; ids is null for "added".
function checkCoverage(v, links, needsRedesign, waiting, error) {
  const bot = readBot(v);
  const reported = new Set([...needsRedesign, ...waiting]);
  const unanswered = new Set(waiting);
  const named = new Map(); // id -> places that name it
  const counts = { added: 0, built: 0, needsRedesign: 0, waiting: 0, coveredByParent: 0, leftOut: 0 };
  for (const { place, ids } of links) {
    if (ids === null) counts.added++;
    else for (const id of ids) named.set(id, [...(named.get(id) || []), place]);
  }

  const known = new Set(bot.records.map((r) => r.id).filter((id) => id !== undefined));
  const removed = new Set(bot.records.filter((r) => r.id !== undefined && reasonFor(bot, r, new Set()).left).map((r) => r.id));
  for (const [id, places] of named) {
    let why;
    if (removed.has(id) || (!known.has(id) && bot.allIds.has(id))) why = 'is left out by an agreed change';
    else if (known.has(id)) continue;
    else if (bot.proposed.has(id)) why = 'is only proposed in a question and is not part of the bot';
    else why = 'is not a step of the V document';
    for (const place of places) error(place, `"${id}" ${why}`);
  }
  for (const id of reported) {
    const option = unanswered.has(id) ? '--waiting' : '--needs-redesign';
    if (unanswered.has(id) && needsRedesign.includes(id)) error(option, `"${id}" is also given with --needs-redesign`);
    if (!known.has(id) || removed.has(id)) error(option, `"${id}" is not a step of the bot in its agreed form`);
    else if (named.has(id)) error(option, `"${id}" is also built, see ${named.get(id)[0]}`);
  }

  for (const id of bot.allIds) if (!known.has(id)) counts.leftOut++;
  for (const record of bot.records) {
    const reason = reasonFor(bot, record, reported);
    const label = `V step ${record.id ?? record.at}${record.intent ? ` (${record.intent})` : ''}`;
    if (reason.left) { if (record.id !== undefined || !record.isEntry) counts.leftOut++; }
    else if (record.id !== undefined && named.has(record.id)) counts.built++;
    else if (reason.own) counts[unanswered.has(record.id) ? 'waiting' : 'needsRedesign']++;
    else if (record.isEntry) { if (record.id !== undefined) counts.coveredByParent++; }
    else if (reason.redesign) counts.coveredByParent++;
    else if (record.id === undefined) error(label, 'it has no id, so no action can name it. Give it an id in the V document');
    else error(label, 'not built and not reported');
  }
  return counts;
}

// ---------------------------------------------------------------------------------------------
// Cloud flow

const STATES = ['Succeeded', 'Failed', 'Skipped', 'TimedOut'];
const LOOPS = ['foreach', 'until'];
const HOLDS_ACTIONS = ['scope', 'foreach', 'until', 'if', 'switch'];
const VARIABLE_ACTIONS = ['setvariable', 'appendtostringvariable', 'appendtoarrayvariable', 'incrementvariable', 'decrementvariable'];
const VARIABLE_VALUES = ['boolean', 'integer', 'float', 'string', 'object', 'array'];
const TRIGGER_TYPES = ['recurrence', 'request', 'openapiconnection', 'openapiconnectionwebhook', 'openapiconnectionnotification', 'http', 'httpwebhook', 'slidingwindow', 'apiconnection', 'apiconnectionwebhook'];
const ACTION_TYPES = [...HOLDS_ACTIONS, ...VARIABLE_ACTIONS, 'initializevariable', 'compose', 'expression', 'query', 'select', 'join', 'table', 'parsejson', 'http', 'httpwebhook', 'response', 'terminate', 'wait', 'workflow', 'openapiconnection', 'openapiconnectionwebhook', 'openapiconnectionnotification', 'apiconnection', 'apiconnectionwebhook', 'changeset'];
const NAMES_ACTION = ['body', 'outputs', 'actions', 'result', 'actionbody', 'actionoutputs', 'formdatavalue', 'formdatamultivalues', 'multipartbody'];
const FUNCTIONS = new Set(`${NAMES_ACTION.join(' ')} action add adddays addhours addminutes addproperty addseconds addtotime and api array base64 base64tobinary
base64tostring binary bool chunk coalesce concat contains convertfromutc converttimezone converttoutc createarray createguid datauri datauritobinary
datauritostring datedifference dayofmonth dayofweek dayofyear decimal decodebase64 decodedatauri decodeuricomponent div empty encodeuricomponent
endswith equals first float formatdatetime formatnumber getfuturetime getpasttime greater greaterorequals guid if indexof int intersection isfloat isint item
items iterationindexes join json last lastindexof length less lessorequals listcallbackurl max min mod mul not nthindexof null or parameters parsedatetime
parsetemplate rand range removeproperty replace reverse setproperty skip slice sort split startofday startofhour startofmonth startswith string sub substring subtractfromtime take
ticks tolower toupper trigger triggerbody triggerformdatamultivalues triggerformdatavalue triggermultipartbody triggeroutputs trim union uricomponent
uricomponenttobinary uricomponenttostring urihost uripath uripathandquery uriport uriquery urischeme utcnow variables workflow xml xpath`.split(/\s+/));

// Names used twice in one object of a JSON text: [{ key, at }]. JSON.parse keeps only the last one.
function repeatedNames(text) {
  const found = [];
  const stack = [];
  const pattern = /"(?:[^"\\]|\\.)*"|[{}[\],:]/g;
  let m;
  while ((m = pattern.exec(text))) {
    const top = stack[stack.length - 1];
    if (m[0] === '{') stack.push({ names: new Set(), object: true, expectName: true });
    else if (m[0] === '[') stack.push({ index: 0 });
    else if (m[0] === '}' || m[0] === ']') stack.pop();
    else if (m[0] === ',') { if (top?.object) top.expectName = true; else if (top) top.index++; }
    else if (m[0] !== ':' && top?.object && top.expectName) {
      const name = JSON.parse(m[0]);
      top.expectName = false;
      if (top.names.has(name)) found.push({ key: name, at: stack.slice(0, -1).map((s) => (s.object ? s.name : `[${s.index}]`)).join('.').replace(/\.\[/g, '[') });
      top.names.add(name);
      top.name = name;
    }
  }
  return found;
}

// All texts below a value, with the place: [{ text, at }]. Names of fields count as texts.
function textsIn(value, at, into = []) {
  if (typeof value === 'string') into.push({ text: value, at });
  else if (Array.isArray(value)) value.forEach((v, i) => textsIn(v, `${at}[${i}]`, into));
  else if (isObject(value)) for (const [k, v] of Object.entries(value)) {
    if (k.includes('@')) into.push({ text: k, at });
    textsIn(v, at ? `${at}.${k}` : k, into);
  }
  return into;
}

function readActions(content) {
  const nodes = [];
  const enter = (actions, parent, at, depth) => {
    if (!isObject(actions)) return [];
    const siblings = new Map();
    for (const [name, action] of Object.entries(actions)) {
      const node = { name, action: isObject(action) ? action : {}, valid: isObject(action), type: lower(isObject(action) ? action.type ?? '' : ''), parent, siblings, at: `${at}.${name}`, depth, children: [] };
      siblings.set(lower(name), node);
      nodes.push(node);
      const inner = (value, where) => node.children.push(...enter(value, node, `${node.at}.${where}`, depth + 1));
      inner(node.action.actions, 'actions');
      inner(node.action.else?.actions, 'else.actions');
      inner(node.action.default?.actions, 'default.actions');
      if (isObject(node.action.cases)) for (const [k, c] of Object.entries(node.action.cases)) inner(c?.actions, `cases.${k}.actions`);
    }
    return [...siblings.values()];
  };
  const top = enter(content.actions, null, 'actions', 1);
  return { nodes, top };
}

const within = (node) => node.children.flatMap((c) => [c, ...within(c)]);
const runsAfter = (node) => (isObject(node.action.runAfter) ? Object.keys(node.action.runAfter) : []).map((n) => node.siblings.get(lower(n))).filter(Boolean);

function checkExpression(expression, report) {
  const tokens = tokensOf(expression.text);
  if (expression.open) return report('an "@{" is not closed with "}"');
  if (!tokens.length) return report('the expression is empty');
  if (expression.text.length > 8192) return report('the expression is longer than 8192 characters');
  if (tokens.some((t) => t.open)) return report("a text in the expression is not closed with '");
  if (tokens.some((t) => t.type === 'sign' && t.value === '"')) return report('texts in an expression stand in single quotes, not in double quotes');
  const pairs = { ')': '(', ']': '[', '}': '{' };
  const open = [];
  for (const t of tokens.filter((x) => x.type === 'sign')) {
    if ('([{'.includes(t.value)) open.push(t.value);
    else if (pairs[t.value] && open.pop() !== pairs[t.value]) return report(`the brackets in "${expression.text}" do not match`);
  }
  if (open.length) return report(`the brackets in "${expression.text}" do not match`);
  return undefined;
}

function checkCloudFlow({ flow, content, solution, contents, error, warn, links, used }) {
  const { nodes, top } = readActions(content);
  const file = flow.file;
  const err = (at, text) => error(`${file}, ${at}`, text);
  const triggers = Object.entries(isObject(content.triggers) ? content.triggers : {});

  if (triggers.length !== 1) err('triggers', triggers.length ? `a cloud flow has one trigger, here are ${triggers.length}` : 'a trigger is missing');
  if (!top.length) err('actions', 'the flow has no actions');

  const link = (description, at) => {
    const ids = linkOf(description);
    if (ids === undefined) err(at, description ? 'the description names no V step. Start it with "<id>[, <id>]: " or "added: "' : 'the description is missing. Start it with "<id>[, <id>]: " or "added: "');
    else links.push({ place: `${file}, ${at}`, ids });
    if (String(description ?? '').length > 256) err(at, 'the description is longer than 256 characters');
  };

  const byName = new Map();
  for (const node of nodes) {
    if (byName.has(lower(node.name))) err(node.at, `the name "${node.name}" is used twice in the flow, also at ${byName.get(lower(node.name)).at}`);
    else byName.set(lower(node.name), node);
  }

  // What has certainly been passed before an action: its runAfter chain, that of what holds it, and all inside them.
  const memory = new Map();
  const before = (node, busy = new Set()) => {
    if (memory.has(node)) return memory.get(node);
    const result = new Set(node.parent ? before(node.parent) : []);
    if (busy.has(node)) return result;
    busy.add(node);
    for (const previous of runsAfter(node)) {
      result.add(previous);
      within(previous).forEach((n) => result.add(n));
      before(previous, busy).forEach((n) => result.add(n));
    }
    busy.delete(node);
    if (!busy.size) memory.set(node, result);
    return result;
  };
  const holders = (node) => (node.parent ? [node.parent, ...holders(node.parent)] : []);

  const variables = new Map();
  for (const node of nodes.filter((n) => n.type === 'initializevariable')) {
    const given = list(node.action.inputs?.variables);
    if (!given.length) err(node.at, 'it initialises no variable');
    if (node.parent) err(node.at, 'a variable can only be initialised at the top level of the flow, not inside a scope, condition or loop');
    for (const variable of given) {
      if (typeof variable?.name !== 'string') { err(node.at, 'the variable has no name'); continue; }
      if (variables.has(lower(variable.name))) err(node.at, `the variable "${variable.name}" is initialised twice`);
      variables.set(lower(variable.name), node);
      if (!VARIABLE_VALUES.includes(lower(variable.type))) err(node.at, `the variable "${variable.name}" needs a type: ${VARIABLE_VALUES.join(', ')}`);
    }
  }
  if (variables.size > 250) err('actions', `a cloud flow holds at most 250 variables, here are ${variables.size}`);
  const variable = (name, node, at) => {
    const start = variables.get(lower(name));
    if (!start) err(at, `the variable "${name}" is not initialised in the flow`);
    else if (node && start !== node && !before(node).has(start)) err(at, `the variable "${name}" is used before "${start.name}" initialises it. "runAfter" does not lead back to it`);
  };

  const secretActions = nodes.filter((n) => /RetrieveEnvironmentVariableSecretValue/i.test(JSON.stringify(n.action.inputs ?? '')));
  const secured = (node, side) => list(node.action.runtimeConfiguration?.secureData?.properties).map(lower).includes(side);
  for (const node of secretActions) if (!secured(node, 'outputs')) err(node.at, 'it reads a secret, so its outputs have to be hidden: runtimeConfiguration.secureData.properties with "outputs"');

  // node is null for the trigger.
  const texts = (own, node, at) => {
    for (const { text, at: where } of textsIn(own, at)) {
      for (const [whole, kind, key] of text.matchAll(TOKEN)) {
        const known = kind === 'flow' ? solution.flows : list(solution.environmentVariables);
        const target = known.find((e) => lower(e.key) === lower(key));
        if (!target) err(where, `${whole} names no ${kind === 'flow' ? 'flow' : 'environment variable'} of solution.json`);
        else used.add(`${kind}:${lower(key)}`);
      }
      for (const expression of expressionsIn(text)) {
        checkExpression(expression, (message) => err(where, message));
        for (const call of callsOf(expression.text)) {
          if (!FUNCTIONS.has(call.name)) warn(`${file}, ${where}`, `the function "${call.written}" is not known in cloud flows`);
          if (call.value === undefined) continue;
          if (call.name === 'parameters' && !call.value.startsWith('$')) {
            const known = list(solution.environmentVariables).find((v) => lower(v.key) === lower(call.value));
            if (!known) err(where, `parameters('${call.value}') names no environment variable of solution.json`);
            else if (known.type === 'secret') err(where, `the secret "${known.key}" cannot be read with parameters(). Use the Dataverse action PerformUnboundAction with RetrieveEnvironmentVariableSecretValue`);
            used.add(`env:${lower(call.value)}`);
          } else if (call.name === 'variables') variable(call.value, node, where);
          else if (call.name === 'items' || call.name === 'iterationindexes') {
            const type = call.name === 'items' ? 'foreach' : 'until';
            const target = byName.get(lower(call.value));
            if (!target || target.type !== type) err(where, `${call.written}('${call.value}') names no ${type === 'foreach' ? 'Foreach' : 'Until'} loop of the flow`);
            else if (!node || (!holders(node).includes(target) && !(type === 'until' && node === target))) err(where, `${call.written}('${call.value}') is used outside that loop`);
          } else if (NAMES_ACTION.includes(call.name)) {
            const target = byName.get(lower(call.value));
            if (!target) err(where, `${call.written}('${call.value}') names no action of the flow`);
            else if (!node) err(where, `the trigger cannot use the action "${target.name}"`);
            else {
              if (call.name === 'result' && !HOLDS_ACTIONS.includes(target.type)) err(where, `result('${call.value}') needs a scope, condition or loop`);
              if (!before(node).has(target) && !(node.type === 'until' && within(node).includes(target))) err(where, `${call.written}('${call.value}') is used, but "${target.name}" does not run before "${node.name}". "runAfter" does not lead back to it`);
              if (secretActions.includes(target) && call.name !== 'result' && !secured(node, 'inputs')) err(node.at, `it uses the secret of "${target.name}", so its inputs have to be hidden: runtimeConfiguration.secureData.properties with "inputs"`);
            }
          }
        }
      }
    }
  };

  const connection = (part, at) => {
    if (!CONNECTION_ACTION.test(part.type ?? '')) return;
    const host = part.inputs?.host;
    const reference = list(solution.connectionReferences).find((r) => r.key === host?.connectionName);
    if (!reference) return void err(at, `"connectionName" ${JSON.stringify(host?.connectionName)} is no key of "connectionReferences" in solution.json`);
    used.add(`connection:${reference.key}`);
    if (typeof host.operationId !== 'string' || !host.operationId) err(at, '"operationId" is missing');
    if (lower(host.apiId) !== lower(`/providers/Microsoft.PowerApps/apis/${reference.connector}`)) err(at, `"apiId" has to be /providers/Microsoft.PowerApps/apis/${reference.connector}, as the connection reference "${reference.key}" says`);
  };
  const target = (value, type, at, field) => {
    const m = /^\{\{flow:([^{}]*)\}\}$/.exec(value ?? '');
    if (!m) return void err(at, `"${field}" has to be {{flow:<key>}} with a flow of solution.json, never the id of another flow`);
    const called = solution.flows.find((f) => lower(f.key) === lower(m[1]));
    if (called && called.type !== type) err(at, `"${field}" names the ${called.type} flow "${called.key}", but a ${type} flow is needed`);
    return called?.type === type ? called : undefined;
  };

  for (const [name, trigger] of triggers) {
    const at = `triggers.${name}`;
    if (!isObject(trigger)) { err(at, 'has to be an object'); continue; }
    if (!TRIGGER_TYPES.includes(lower(trigger.type))) warn(`${file}, ${at}`, `the type "${trigger.type}" is not a known trigger`);
    link(trigger.description, at);
    connection(trigger, at);
    const { description, metadata, ...own } = trigger;
    texts(own, null, at);
  }

  if (nodes.length > 500) err('actions', `a cloud flow holds at most 500 actions, here are ${nodes.length}`);
  for (const node of nodes) {
    const { action, at, type } = node;
    if (!node.valid) { err(at, 'has to be an object'); continue; }
    if (node.name.length > 80) err(at, 'the name is longer than 80 characters');
    if (/[<>%&\\?/#*]/.test(node.name)) err(at, 'the name has a character that is not allowed: < > % & \\ ? / # *');
    if (node.depth > 9 && node === [...node.siblings.values()][0]) err(at, 'actions are nested deeper than 8 levels');
    if (!type) err(at, '"type" is missing');
    else if (!ACTION_TYPES.includes(type)) warn(`${file}, ${at}`, `the type "${action.type}" is not a known action`);
    link(action.description, at);
    connection(action, at);

    if (action.runAfter === undefined) { if ([...node.siblings.values()].some((n) => n !== node && !runsAfter(n).length)) warn(`${file}, ${at}`, '"runAfter" is missing, so it starts at once, beside the others. Write {} when that is meant'); }
    else if (!isObject(action.runAfter)) err(at, '"runAfter" has to be an object');
    else for (const [name, states] of Object.entries(action.runAfter)) {
      const previous = node.siblings.get(lower(name));
      if (previous === node) err(at, '"runAfter" names the action itself');
      else if (!previous) err(at, byName.has(lower(name)) ? `"runAfter" names "${name}", which is not in the same scope` : `"runAfter" names "${name}", which does not exist`);
      if (!Array.isArray(states) || !states.length) err(at, `"runAfter" gives no state for "${name}"`);
      else for (const state of states) if (!STATES.some((s) => lower(s) === lower(state))) err(at, `"runAfter" has the state "${state}"; possible are ${STATES.join(', ')}`);
    }

    if (type === 'foreach' && action.foreach === undefined) err(at, 'the loop has no "foreach", the list it goes through');
    if (['until', 'if', 'switch'].includes(type) && action.expression === undefined) err(at, '"expression" is missing');
    if (type === 'switch' && !isObject(action.cases)) err(at, '"cases" is missing');
    if (type === 'switch' && Object.keys(action.cases ?? {}).length > 25) err(at, 'a switch has at most 25 cases');
    if (['terminate', 'response'].includes(type) && holders(node).some((h) => LOOPS.includes(h.type))) err(at, `${action.type} is not possible inside a loop`);
    if (type === 'workflow') {
      const called = target(action.inputs?.host?.workflowReferenceName, 'cloud', at, 'workflowReferenceName');
      const child = called && contents.get(called.key);
      if (child) {
        if (!Object.values(child.triggers || {}).some((t) => lower(t?.type) === 'request')) err(at, `the called flow "${called.key}" needs a trigger of type Request`);
        if (!readActions(child).nodes.some((n) => n.type === 'response')) err(at, `the called flow "${called.key}" has no Response action, so the caller gets no answer`);
      }
    }
    if (CONNECTION_ACTION.test(action.type ?? '') && lower(action.inputs?.host?.apiId ?? '').endsWith('/shared_uiflow')) target(action.inputs?.parameters?.uiFlowId, 'desktop', at, 'uiFlowId');
    if (VARIABLE_ACTIONS.includes(type)) {
      const name = action.inputs?.name;
      if (typeof name !== 'string') err(at, 'it names no variable');
      else {
        variable(name, node, at);
        const own = textsIn(action.inputs.value, '').some(({ text }) => expressionsIn(text).some((e) => callsOf(e.text).some((c) => c.name === 'variables' && lower(c.value ?? '') === lower(name))));
        if (own) err(at, `the new value of "${name}" uses "${name}" itself, which is refused. Put the value into a Compose action first`);
      }
    }

    const { description, metadata, runAfter, actions, else: otherwise, default: fallback, cases, ...own } = action;
    texts(own, node, at);
    if (isObject(cases)) for (const [k, c] of Object.entries(cases)) texts(c?.case, node, `${at}.cases.${k}.case`);
  }

  // A circle of runAfter: such actions never start.
  for (const node of nodes) {
    const passed = new Set();
    let next = runsAfter(node);
    while (next.length && !passed.has(node)) next = next.flatMap((n) => (passed.has(n) ? [] : (passed.add(n), runsAfter(n))));
    if (passed.has(node) && !runsAfter(node).includes(node)) err(node.at, 'its "runAfter" leads back to itself, so it never starts');
  }

  // The error report: something runs after a failure, and there or behind it the run ends as failed with a message.
  const reports = nodes.some((node) => {
    if (node.type !== 'terminate' || lower(node.action.inputs?.runStatus) !== 'failed' || !node.action.inputs?.runError?.message) return false;
    return [node, ...holders(node), ...before(node)].some((n) => Object.values(isObject(n.action.runAfter) ? n.action.runAfter : {}).some((states) => list(states).some((s) => lower(s) === 'failed')));
  });
  if (top.length && !reports) err('actions', 'there is no error report: after "Failed", read the failed action with result() and end with Terminate, runStatus "Failed" and a runError with its message. Without it the run history only says "An action failed"');
}

// ---------------------------------------------------------------------------------------------
// Desktop flow

const unescapeRobin = (text) => text.replace(/\\([\s\S])/g, '$1');

// The statements of a script: [{ line, raw, code, texts }]. In "code" each text is replaced by ''.
// Texts are [{ value, open }]; "open" is true for $'''...''', where %name% is a variable.
function robinStatements(script, error) {
  const source = script.replace(/\r\n?/g, '\n');
  const statements = [];
  let i = 0;
  let line = 1;
  const skipTo = (end) => { for (; i < end; i++) if (source[i] === '\n') line++; };
  while (i < source.length) {
    const blank = /^\s*/.exec(source.slice(i))[0];
    skipTo(i + blank.length);
    if (i >= source.length) break;
    const start = i;
    const first = line;
    const endOfLine = () => { const e = source.indexOf('\n', i); return e < 0 ? source.length : e; };
    if (source.startsWith('/#', i)) {
      const end = source.indexOf('#/', i + 2);
      if (end < 0) { error(first, 'the comment "/#" is not closed with "#/"'); break; }
      skipTo(end + 2);
      continue;
    }
    if (source[i] === '#' || source.startsWith('**', i)) {
      const raw = source.slice(i, endOfLine()).trim();
      statements.push({ line: first, raw, code: raw, texts: [], comment: raw[0] === '#' });
      skipTo(endOfLine());
      continue;
    }
    let code = '';
    const texts = [];
    let failed = false;
    while (i < source.length && source[i] !== '\n') {
      if (source[i] !== "'") { code += source[i++]; continue; }
      const quote = source.startsWith("'''", i) ? "'''" : "'";
      const variables = source[i - 1] === '$';
      let end = i + quote.length;
      while (end < source.length && !source.startsWith(quote, end) && !(quote === "'" && source[end] === '\n')) end += source[end] === '\\' ? 2 : 1;
      if (!source.startsWith(quote, end)) { error(line, `a text that starts with ${quote} is not closed`); failed = true; break; }
      const inner = source.slice(i + quote.length, end);
      texts.push({ value: unescapeRobin(inner), variables, line, badEscape: /\\[^\\'"]/.test(inner.replace(/\\\\/g, '')) });
      code += "''";
      skipTo(end + quote.length);
    }
    if (failed) { if (texts.length === 0 && source.startsWith("'''", i)) break; skipTo(endOfLine()); }
    statements.push({ line: first, raw: source.slice(start, i).trim(), code: code.trim(), texts, failed });
  }
  return statements;
}

// The names of variables in an expression, without properties, functions, parameters and enumerations.
// "strict": there are no enumerations, so a name before a point is always a variable.
function variablesIn(code, known, strict = false) {
  const names = [];
  const pattern = /[A-Za-z_]\w*/g;
  let m;
  while ((m = pattern.exec(code))) {
    const ahead = code.slice(pattern.lastIndex);
    const previous = code[m.index - 1];
    if (previous === '.' || previous === '@' || /\d/.test(previous ?? '')) continue;
    if (/^\s*(\(|=>|:(?!:))/.test(ahead)) continue;
    if (!strict && ahead[0] === '.' && /^\.[A-Za-z_]/.test(ahead) && !known.has(lower(m[0]))) continue;
    if (!RESERVED.has(lower(m[0]))) names.push(m[0]);
  }
  return names;
}

function percentExpressions(text) {
  return [...text.replace(/%%/g, '').matchAll(/%([^%]+)%/g)].map((m) => m[1].replace(/'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"/g, "''"));
}

function checkDesktopFlow({ flow, script, elements, solution, error, warn, links, used }) {
  const err = (line, text) => error(`${flow.file}:${line}`, text);
  const statements = robinStatements(script, err);
  const actions = statements.filter((s) => !s.comment && !s.code.startsWith('**') && !s.code.startsWith('@@'));
  const inputs = list(flow.inputs);
  const outputs = list(flow.outputs);

  const subflows = new Map();
  for (const s of actions) {
    const m = /^FUNCTION\s+(?:''|([A-Za-z_]\w*))(.*)$/i.exec(s.code);
    if (!m) continue;
    const name = m[1] ?? s.texts[0]?.value ?? '';
    if (subflows.has(lower(name))) err(s.line, `the subflow "${name}" is defined twice`);
    subflows.set(lower(name), { name, line: s.line, called: false });
    if (!/^\s+GLOBAL$/i.test(m[2])) err(s.line, 'a subflow starts with FUNCTION <name> GLOBAL');
  }

  // Variables that get a value somewhere.
  const given = new Set(inputs.map((v) => lower(v.name)));
  const assigned = new Set();
  for (const s of actions) {
    const own = /^(?:DISABLE\s+)?(?:SET\s+([A-Za-z_]\w*)|LOOP\s+FOREACH\s+([A-Za-z_]\w*)|LOOP\s+(?!FOREACH\b|WHILE\b|FROM\b)([A-Za-z_]\w*)\s+FROM)/i.exec(s.code);
    if (own) assigned.add(lower(own[1] ?? own[2] ?? own[3]));
    for (const m of s.code.matchAll(/=>\s*([A-Za-z_]\w*)/g)) assigned.add(lower(m[1]));
  }
  for (const s of actions) for (const m of s.code.matchAll(/(?:^SET\s+|=>\s*|\bFOREACH\s+)([A-Za-z_]\w*)/gi)) if (RESERVED.has(lower(m[1]))) err(s.line, `"${m[1]}" is a word of the script language and cannot be the name of a variable`);
  const known = new Set([...given, ...assigned]);
  const read = new Set();
  for (const s of actions) {
    if (/^(CALL|GOTO|LABEL|FUNCTION|BLOCK|ON|NEXT|THROW)\b/i.test(s.code) || /^(END|EXIT\s+(LOOP|FUNCTION))\b/i.test(s.code)) continue;
    const code = s.code.replace(/^SET\s+[A-Za-z_]\w*/i, '').replace(/=>\s*[A-Za-z_]\w*/g, '=> ').replace(/\b(appmask|imgrepo)\b(\s*\[[^\]]*\])*/g, '');
    const names = [...variablesIn(code, known), ...s.texts.filter((t) => t.variables).flatMap((t) => percentExpressions(t.value)).flatMap((e) => variablesIn(e, known, true))];
    for (const name of new Set(names)) {
      read.add(lower(name));
      if (!known.has(lower(name))) err(s.line, `the variable "${name}" gets a value nowhere and is no input`);
    }
  }
  for (const v of outputs) if (!assigned.has(lower(v.name))) error('solution.json', `flow "${flow.key}": the output "${v.name}" gets no value in ${flow.file}`);
  for (const v of inputs) if (!read.has(lower(v.name))) warn('solution.json', `flow "${flow.key}": the input "${v.name}" is not used in ${flow.file}`);
  for (const name of list(flow.sensitiveVariables)) if (!known.has(lower(name))) warn('solution.json', `flow "${flow.key}": the sensitive variable "${name}" is not in ${flow.file}`);
  const sensitive = new Set([...list(flow.sensitiveVariables), ...[...inputs, ...outputs].filter((v) => v.sensitive).map((v) => v.name)].map(lower));
  for (const name of known) if (secretName(name) === 'error' && !sensitive.has(name)) warn(flow.file, `the variable "${name}" looks like a password, but it is not sensitive. Add it to "sensitiveVariables" in solution.json`);

  // UI elements
  const screens = new Map();
  for (const screen of list(elements?.Screens)) {
    if (screens.has(screen?.Name)) error(flow.elements, `the screen "${screen?.Name}" stands there twice`);
    const names = list(screen?.Controls).map((c) => c?.Name);
    names.forEach((n, i) => { if (names.indexOf(n) !== i) error(flow.elements, `the element "${n}" stands twice in "${screen?.Name}"`); });
    screens.set(screen?.Name, { names, used: false, usedNames: new Set() });
  }
  for (const s of actions) {
    if (/\bimgrepo\b/.test(s.code)) err(s.line, 'images (imgrepo) are not supported: solution.json has no place for them');
    for (const m of s.code.includes('appmask') ? s.raw.matchAll(/\bappmask\s*((?:\[\s*'(?:\\[\s\S]|[^'\\])*'\s*\])+)/g) : []) {
      const [screen, element] = [...m[1].matchAll(/'((?:\\[\s\S]|[^'\\])*)'/g)].map((n) => unescapeRobin(n[1]));
      const found = screens.get(screen);
      if (!found) err(s.line, `the UI element screen "${screen}" is not in ${flow.elements ?? '"elements", which solution.json does not name'}`);
      else {
        found.used = true;
        if (element === undefined) continue;
        if (!found.names.includes(element)) err(s.line, `the UI element "${element}" is not in the screen "${screen}" of ${flow.elements}`);
        found.usedNames.add(element);
      }
    }
  }
  for (const [name, screen] of screens) {
    if (!screen.used) warn(flow.elements, `the screen "${name}" is not used in ${flow.file}`);
    else for (const n of screen.names) if (!screen.usedNames.has(n)) warn(flow.elements, `the element "${n}" of "${name}" is not used in ${flow.file}`);
  }

  // Statements, blocks and links
  const stack = [];
  const labels = new Map();
  const jumps = [];
  let area = '';
  let previous;
  let repeat;     // the last ON ERROR REPEAT
  let comment;  // the comment with V ids that holds now: { line, ids, used }
  let asked = false; // the missing comment has been reported
  const closeComment = () => {
    if (!comment) return;
    if (comment.used) links.push({ place: `${flow.file}:${comment.line}`, ids: comment.ids });
    else err(comment.line, 'no action follows this comment, so it builds nothing');
    comment = undefined;
  };
  const inside = (kind) => stack.some((b) => b.kind === kind);
  const parts = { IF: 'IF', LOOP: 'LOOP', SWITCH: 'SWITCH', BLOCK: 'BLOCK', FUNCTION: 'FUNCTION', ON: 'ON ERROR', REGION: '**REGION' };
  const open = (kind, s) => stack.push({ kind, line: s.line });
  const close = (kind, s, word) => {
    const top = stack[stack.length - 1];
    if (!top || (kind ? top.kind !== kind : ['FUNCTION', 'REGION'].includes(top.kind))) return void err(s.line, top ? `${word} does not fit: ${parts[top.kind]} of line ${top.line} is still open` : `${word} closes nothing`);
    stack.pop();
  };

  for (const s of statements) {
    if (s.comment) {
      const text = s.raw.replace(/^#\s*/, '');
      const ids = linkOf(text);
      if (ids !== undefined) { closeComment(); comment = { line: s.line, ids, used: false }; asked = false; }
      continue;
    }
    if (/^@@(ConnectionString|Type|DesktopType|DisplayName):/i.test(s.code) || /^(IMPORT\s|@SENSITIVE\b|@INPUT\s|@OUTPUT\s)/i.test(s.code)) {
      err(s.line, 'header lines (@@..., IMPORT, @SENSITIVE, @INPUT, @OUTPUT) are written by the build script. Inputs and outputs stand in solution.json');
      continue;
    }
    if (s.code.startsWith('@@')) continue;
    if (/^\*\*REGION\b/i.test(s.code)) { open('REGION', s); continue; }
    if (/^\*\*ENDREGION\b/i.test(s.code)) { close('REGION', s, '**ENDREGION'); continue; }
    if (s.failed) { previous = s; if (comment) comment.used = true; continue; }

    let code = s.code;
    if (/^DISABLE\s/i.test(code)) { warn(`${flow.file}:${s.line}`, 'the action is disabled, so it does nothing and builds no step'); continue; }
    const word = /^[A-Za-z_]\w*/.exec(code)?.[0].toUpperCase();
    const is = (pattern) => pattern.test(code);
    let builds = true;   // it does something, so it needs a link

    if (word === 'FUNCTION') {
      if (stack.length) err(s.line, `a subflow starts here, but ${parts[stack[stack.length - 1].kind]} of line ${stack[stack.length - 1].line} is still open`);
      stack.length = 0;
      open('FUNCTION', s);
      area = subflowArea(s);
      builds = false;
    } else if (is(/^END\s+FUNCTION$/i)) {
      while (stack.length && stack[stack.length - 1].kind !== 'FUNCTION') { const b = stack.pop(); err(b.line, `${parts[b.kind]} is not closed with END`); }
      close('FUNCTION', s, 'END FUNCTION');
      area = '';
      builds = false;
    } else if (is(/^END$/i)) { close(undefined, s, 'END'); builds = false; }
    else if (word === 'IF') { if (!is(/\bTHEN$/i)) err(s.line, 'IF has to end with THEN'); open('IF', s); }
    else if (word === 'ELSE') {
      const top = stack[stack.length - 1];
      if (top?.kind !== 'IF') err(s.line, 'ELSE stands outside an IF');
      else if (top.otherwise) err(s.line, 'ELSE follows an ELSE of the same IF');
      else if (is(/^ELSE$/i)) top.otherwise = true;
      else if (!is(/^ELSE\s+IF\b.*\bTHEN$/i)) err(s.line, 'ELSE IF has to end with THEN');
      builds = false;
    } else if (word === 'LOOP') {
      if (!is(/^LOOP\s+(FOREACH\s+[A-Za-z_]\w*\s+IN\s+\S|WHILE\s*\(|([A-Za-z_]\w*\s+)?FROM\s+.+\s+TO\s+.+\s+STEP\s+\S)/i)) err(s.line, 'LOOP needs FOREACH <item> IN <list>, WHILE (<condition>) or [<index>] FROM <a> TO <b> STEP <c>');
      open('LOOP', s);
    } else if (word === 'SWITCH') open('SWITCH', s);
    else if (word === 'CASE' || word === 'DEFAULT') { if (stack[stack.length - 1]?.kind !== 'SWITCH') err(s.line, `${word} stands outside a SWITCH`); builds = false; }
    else if (word === 'BLOCK') open('BLOCK', s);
    else if (is(/^ON\s+BLOCK\s+ERROR\b/i)) { if (stack[stack.length - 1]?.kind !== 'BLOCK') err(s.line, 'ON BLOCK ERROR stands outside a BLOCK'); open('ON', s); builds = false; }
    else if (is(/^ON\s+ERROR\b/i)) {
      // Named parts and the general one after them ("ON ERROR FileNotFoundError ... ON ERROR ... END") share one END.
      const next = stack[stack.length - 1]?.named;
      if (!next && !previous?.canFail) err(s.line, 'ON ERROR has to follow an action');
      // "ON ERROR REPEAT ..." directly before another ON ERROR shares its END.
      if (/^ON\s+ERROR\s+REPEAT\b/i.test(code)) repeat = s;
      if (next || (previous === repeat && repeat !== s)) stack.pop();
      open('ON', s);
      stack[stack.length - 1].named = /^ON\s+ERROR\s+(?!REPEAT\b)\w/i.test(code);
      builds = false;
    } else if (word === 'CALL') {
      const name = /^CALL\s+([A-Za-z_]\w*)$/i.exec(code)?.[1] ?? (is(/^CALL\s+''$/i) ? s.texts[0].value : undefined);
      const called = name && subflows.get(lower(name));
      if (!called) err(s.line, `the subflow "${name ?? code.slice(5)}" does not exist`);
      else called.called = true;
    } else if (word === 'LABEL' || word === 'GOTO') {
      const name = /^\w+\s+([A-Za-z_]\w*)$/.exec(code)?.[1] ?? s.texts[0]?.value;
      const key = `${area}/${lower(name ?? '')}`;
      if (!name) err(s.line, `${word} needs a name`);
      else if (word === 'GOTO') jumps.push({ key, name, line: s.line });
      else if (labels.has(key)) err(s.line, `the label "${name}" stands twice in the same subflow`);
      else labels.set(key, true);
      builds = word === 'GOTO';
    } else if (is(/^(NEXT|EXIT)\s+LOOP$/i)) { if (!inside('LOOP')) err(s.line, `${code.toUpperCase()} stands outside a LOOP`); }
    else if (is(/^EXIT\s+FUNCTION$/i)) { if (!inside('FUNCTION')) err(s.line, 'EXIT FUNCTION stands outside a subflow'); }
    else if (word === 'SET') { if (!is(/^SET\s+[A-Za-z_]\w*(\s*\[.*?\]|\.\w+)*\s+TO\s+\S/i)) err(s.line, 'SET needs the form SET <variable> TO <value>'); }
    else if (is(/^(EXIT(\s+Code:.*)?|WAIT\s+\S.*|ERROR\s*=>\s*\w+.*|THROW\s+ERROR)$/i)) { /* complete in one line */ }
    else if (!is(/^[A-Za-z]\w*(\.[A-Za-z]\w*)+(\s|$)/)) err(s.line, `"${code.slice(0, 40)}" is no known statement`);
    else {
      if (is(/^External\.InvokeCloudConnector\b/i)) err(s.line, 'a cloud connector inside a desktop flow is not supported by the build script. Use a cloud flow for it');
      if (is(/^External\.RunFlow\b/i)) checkRunFlow(s);
    }

    const pairs = [['(', ')'], ['[', ']'], ['{', '}']].find(([a, b]) => code.split(a).length !== code.split(b).length);
    if (pairs) err(s.line, `the brackets ${pairs.join(' ')} do not match`);
    for (const m of s.raw.matchAll(TOKEN)) {
      const place = m[1] === 'flow' ? solution.flows : list(solution.environmentVariables);
      if (!place.some((e) => lower(e.key) === lower(m[2]))) err(s.line, `${m[0]} names no ${m[1] === 'flow' ? 'flow' : 'environment variable'} of solution.json`);
      else used.add(`${m[1]}:${lower(m[2])}`);
    }
    if (/[%"]/.test(code)) err(s.line, code.includes('"') ? 'texts stand in $\'\'\'...\'\'\', not in double quotes' : '% stands only inside a text. Outside, write the name of the variable alone');
    for (const text of s.texts) {
      if (text.badEscape) err(text.line, 'in a text, \\ is written \\\\ and \' is written \\\'. A single \\ is not accepted');
      if (text.variables && (text.value.replace(/%%/g, '').match(/%/g) || []).length % 2) err(text.line, 'a % in a text has no partner. A percent sign itself is written %%');
    }
    if (builds && comment) comment.used = true;
    else if (builds && !asked) { err(s.line, 'no comment above names the V step. Write "# <id>[, <id>]: text" or "# added: text"'); asked = true; }
    // A condition that is itself an action can fail too: IF (File.IfFile.Exists ...) THEN
    s.canFail = /^[A-Za-z]\w*\./.test(code) || ['WAIT', 'SET', 'CALL'].includes(word) || (['IF', 'LOOP'].includes(word) && /\(\s*[A-Za-z]\w*\.[A-Za-z]/.test(code)) || s === repeat;
    previous = s;
  }
  closeComment();
  for (const b of stack) err(b.line, b.kind === 'FUNCTION' ? 'the subflow is not closed with END FUNCTION' : b.kind === 'REGION' ? '**REGION is not closed with **ENDREGION' : `${parts[b.kind]} is not closed with END`);
  for (const j of jumps) if (!labels.has(j.key)) err(j.line, `the label "${j.name}" is not in the same subflow`);
  for (const f of subflows.values()) if (!f.called) warn(`${flow.file}:${f.line}`, `the subflow "${f.name}" is never called`);
  if (!actions.length) error(flow.file, 'the script has no actions');

  function subflowArea(s) {
    return lower(/^FUNCTION\s+([A-Za-z_]\w*)/i.exec(s.code)?.[1] ?? s.texts[0]?.value ?? '');
  }

  function checkRunFlow(s) {
    const id = /^External\.RunFlow\s+FlowId:\s*''/i.test(s.code) ? s.texts[0].value : '';
    const key = /^\{\{flow:([^{}]*)\}\}$/.exec(id)?.[1];
    if (key === undefined) return err(s.line, "FlowId has to be '{{flow:<key>}}' with a flow of solution.json, never the id of another flow");
    const called = solution.flows.find((f) => lower(f.key) === lower(key));
    if (!called) return undefined;
    if (called.type !== 'desktop') return err(s.line, `"${called.key}" is a cloud flow; a desktop flow can only call a desktop flow`);
    const passed = [...s.code.matchAll(/@([A-Za-z_]\w*)\s*:/g)].map((m) => lower(m[1]));
    const taken = [...s.code.matchAll(/@([A-Za-z_]\w*)\s*=>/g)].map((m) => lower(m[1]));
    const names = (values) => list(values).map((v) => lower(v.name));
    for (const n of passed) if (!names(called.inputs).includes(n)) err(s.line, `the flow "${called.key}" has no input "${n}"`);
    for (const n of taken) if (!names(called.outputs).includes(n)) err(s.line, `the flow "${called.key}" has no output "${n}"`);
    for (const v of list(called.inputs)) if (!passed.includes(lower(v.name)) && !(v.optional ?? (v.default !== undefined && v.default !== ''))) err(s.line, `the input "${v.name}" of the flow "${called.key}" is not given`);
    return undefined;
  }
}

// ---------------------------------------------------------------------------------------------
// Passwords, keys, tokens and personal data

const CERTAIN = [
  [/-----BEGIN [A-Z ]*PRIVATE KEY-----/, 'a private key'],
  [/\b(AKIA|ASIA)[0-9A-Z]{16}\b/, 'an access key of AWS'],
  [/\bgh[pousr]_[A-Za-z0-9]{30,}\b|\bgithub_pat_[A-Za-z0-9_]{40,}\b/, 'a GitHub token'],
  [/\bxox[abprs]-[A-Za-z0-9-]{10,}/, 'a Slack token'],
  [/\bsk-[A-Za-z0-9_-]{20,}/, 'an API key'],
  [/\bAIza[0-9A-Za-z_-]{35}/, 'a Google API key'],
  [/\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+/, 'a signed token (JWT)'],
  [/\b(AccountKey|SharedAccessKey)=[A-Za-z0-9+/]{20,}/i, 'a storage or service key'],
  [/[?&]sig=[A-Za-z0-9%_-]{20,}/, 'an address with a signature (sig=), which works like a password'],
  [/\b(password|pwd)\s*=\s*(?![%@{<*'"]|\s)[^;'"\s]{3,};/i, 'a connection string with a password'],
  [/\bBearer\s+(?![@%{<])[A-Za-z0-9._~+/-]{20,}/, 'a bearer token'],
  [/\b[a-z][a-z0-9+.-]*:\/\/[^\s/:@'"]+:(?![%@{<])[^\s/:@'"]+@[^\s/'"]+/i, 'an address with a password in it'],
];
const FREE_MAIL = /(^|\.)(gmail|googlemail|outlook|hotmail|live|yahoo|ymail|icloud|aol|gmx|proton|protonmail|web|zoho|yandex|onmicrosoft)\.[a-z.]+$/i;
const MADE_UP = /(^|\.)(example\.(com|org|net|edu)|contoso\.[a-z.]+|fabrikam\.[a-z.]+|northwindtraders\.com|adventure-works\.com|tailspintoys\.com)$|\.(example|test|invalid|localhost|local)$/i;

// "error" for the name of a password or key, "warning" for a name that may be one, else undefined.
function secretName(name) {
  const plain = String(name).replace(/[^A-Za-z0-9]/g, '');
  if (/(password|passwort|passwd|pwd|passphrase|clientsecret|apikey|accesskey|secretkey|privatekey|accountkey|sharedkey)$/i.test(plain)) return 'error';
  if (/(secret|token|credential|pincode)$/i.test(plain)) return 'warning';
  return undefined;
}

// Whether a value is written out, and not empty, an expression, a variable or a place holder.
function isLiteral(value) {
  if (typeof value === 'number') return true;
  if (typeof value !== 'string') return false;
  const rest = value.replace(/%[^%\s]+%/g, '').replace(/@\{[^}]*\}/g, '').replace(/\{\{[^{}]*\}\}/g, '').trim();
  return rest !== '' && !/^@(?!@)/.test(rest) && !/^<[^<>]*>$/.test(rest) && !/^[*.•x_-]+$/i.test(rest) && !/^(true|false|null|none)$/i.test(rest);
}

function scanText(text, place, error, warn) {
  for (const [pattern, what] of CERTAIN) if (pattern.test(text)) error(place, `holds ${what}`);
  for (const m of text.matchAll(/([A-Za-z_$][\w$-]*)["']?\s*\]?\s*(?::|=>?|\bTO\b)\s*\$?('''([\s\S]*?)'''|'([^'\n]*)'|"([^"\n]*)")/g)) {
    const kind = secretName(m[1]);
    const value = m[3] ?? m[4] ?? m[5];
    // '...&client_secret=', uriComponent(...): the quote closes the name, and what follows is a function, not a value.
    if (kind && isLiteral(value) && !/^\s*,\s*[A-Za-z]\w*\s*\(/.test(value)) (kind === 'error' ? error : warn)(place, `"${m[1]}" has a value written out. A password or key does not belong in a file`);
  }
  for (const m of text.matchAll(/([A-Za-z0-9._%+-]+)@((?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,})\b/g)) {
    // name@odata.bind and the like are fields of Dataverse.
    if (MADE_UP.test(m[2]) || /^odata\./i.test(m[2])) continue;
    const shown = `${m[1][0]}***@${m[2]}`;
    if (FREE_MAIL.test(m[2])) error(place, `holds the mail address ${shown}, which looks real. Use an environment variable or a made-up address`);
    else warn(place, `holds the mail address ${shown}. If it is a real one, use an environment variable or a made-up address`);
  }
  const user = /[A-Za-z]:\\+Users\\+(?!Public\b|Default\b|All Users\b|[%<@{])([^\\/'"<>|\s]+)/i.exec(text);
  if (user) warn(place, 'holds a path below the folder of a Windows user. Use an input or %USERPROFILE%');
  for (const m of text.matchAll(/(?<![A-Za-z0-9+/_=.-])[A-Za-z0-9+/_-]{40,}={0,2}(?![A-Za-z0-9+/_=.-])/g)) {
    if (/[a-z]/.test(m[0]) && /[A-Z]/.test(m[0]) && /\d/.test(m[0]) && (m[0].match(/\//g) || []).length < 3 && entropy(m[0]) > 4.3) { warn(place, 'holds a long random text that may be a key'); break; }
  }
}

function entropy(text) {
  const counts = {};
  for (const c of text) counts[c] = (counts[c] || 0) + 1;
  return -Object.values(counts).reduce((sum, n) => sum + (n / text.length) * Math.log2(n / text.length), 0);
}

function scanJson(value, file, error, warn, at = '') {
  const place = at ? `${file}, ${at}` : file;
  if (typeof value === 'string') return scanText(value, place, error, warn);
  if (Array.isArray(value)) return value.forEach((v, i) => scanJson(v, file, error, warn, `${at}[${i}]`));
  if (!isObject(value)) return undefined;
  const report = (name, where) => {
    const kind = secretName(name);
    if (kind) (kind === 'error' ? error : warn)(where, `"${name}" has a value written out. A password or key does not belong in a file`);
  };
  for (const [name, inner] of Object.entries(value)) {
    const where = at ? `${at}.${name}` : name;
    if (isLiteral(inner)) report(name, `${file}, ${where}`);
    scanText(name, place, error, warn);
    scanJson(inner, file, error, warn, where);
  }
  const named = [value.name, value.key].find((n) => typeof n === 'string');
  if (named && value.type !== 'secret') for (const field of ['value', 'default']) if (isLiteral(value[field])) report(named, `${place}.${field}`);
  return undefined;
}

function scanFolder(folder, error, warn) {
  const walk = (dir) => fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name);
    if (!e.isDirectory()) return e.isFile() ? [full] : [];
    // What the build script made holds nothing that the other files do not hold.
    if (dir === folder && e.name === 'src' && fs.existsSync(path.join(full, MARKER))) return [];
    return ['.git', 'node_modules'].includes(e.name) || full === path.join(folder, 'out') ? [] : walk(full);
  });
  for (const full of walk(folder)) {
    const name = path.relative(folder, full).replace(/\\/g, '/');
    if (fs.statSync(full).size > 20e6) { warn(name, 'is larger than 20 MB and was not searched for passwords'); continue; }
    const text = readText(full);
    if (text.includes('\u0000')) { warn(name, 'is not a text file and was not searched for passwords'); continue; }
    if (name.endsWith('.json')) {
      try { scanJson(JSON.parse(text), name, error, warn); continue; } catch { /* searched as text */ }
    }
    if (name.endsWith('.robin')) {
      for (const s of robinStatements(text, () => {})) {
        scanText(s.raw, `${name}:${s.line}`, error, warn);
        for (const t of s.texts) scanText(t.value, `${name}:${t.line}`, error, warn);
      }
      // Comments in several lines are not statements.
      for (const m of text.replace(/\r\n?/g, '\n').matchAll(/\/#[\s\S]*?#\//g)) scanText(m[0], name, error, warn);
      continue;
    }
    text.split(/\r\n?|\n/).forEach((l, i) => scanText(l, `${name}:${i + 1}`, error, warn));
  }
}

// ---------------------------------------------------------------------------------------------

// Returns { errors, warnings, counts }; each error and warning is a text that names file and place.
function checkSolution(v, folder, needsRedesign = [], waiting = []) {
  const errors = new Set();
  const warnings = new Set();
  const infos = new Set();
  const error = (place, text) => errors.add(`${place}: ${text}.`);
  const warn = (place, text) => warnings.add(`${place}: ${text}.`);
  const done = (counts) => ({ errors: [...errors], warnings: [...warnings], infos: [...infos], counts });

  scanFolder(folder, error, warn);
  let solution;
  try { solution = readJson(path.join(folder, 'solution.json')); }
  catch (e) { error('solution.json', e.message); return done(); }
  const wrong = validateSolution(solution, folder);
  wrong.forEach((e) => errors.add(`${e}.`));
  if (!isObject(solution) || !Array.isArray(solution.flows)) return done();
  solution = { ...solution, flows: solution.flows.filter((f) => isObject(f) && typeof f.key === 'string') };

  const describe = (value, place) => { if (!value.description) warn('solution.json', `${place} has no description`); };
  const contents = new Map();
  const read = (file, reader) => {
    const full = path.resolve(folder, String(file));
    if (!fs.existsSync(full) || !fs.statSync(full).isFile()) return undefined; // reported by validateSolution
    try { return reader(full); } catch (e) { error(file, e.message.replace(`${full} `, '')); return undefined; }
  };
  for (const flow of solution.flows.filter((f) => f.type === 'cloud')) {
    const content = read(flow.file, (full) => {
      const text = readText(full);
      const parsed = JSON.parse(text);
      for (const { key, at } of repeatedNames(text)) error(`${flow.file}${at ? `, ${at}` : ''}`, `the name "${key}" stands twice in the same object; only the last one would be used`);
      return parsed;
    });
    if (content === undefined) continue;
    if (!isObject(content) || !isObject(content.triggers) || !isObject(content.actions)) { error(flow.file, 'it needs "triggers" and "actions"'); continue; }
    contents.set(flow.key, content);
  }

  const links = [];
  const used = new Set();
  for (const flow of solution.flows) {
    describe(flow, `flow "${flow.key}"`);
    if (flow.type === 'cloud' && contents.has(flow.key)) checkCloudFlow({ flow, content: contents.get(flow.key), solution, contents, error, warn, links, used });
    if (flow.type !== 'desktop') continue;
    for (const kind of ['inputs', 'outputs']) list(flow[kind]).filter(isObject).forEach((value) => {
      describe(value, `flow "${flow.key}": the ${kind.slice(0, -1)} "${value.name}"`);
      if (secretName(value.name) === 'error' && !value.sensitive) warn('solution.json', `flow "${flow.key}": "${value.name}" looks like a password, but it is not "sensitive"`);
    });
    const script = read(flow.file, readText);
    const elements = flow.elements === undefined ? undefined : read(flow.elements, (full) => JSON.parse(readText(full)));
    if (elements !== undefined && !Array.isArray(elements?.Screens)) error(flow.elements, 'it needs a list "Screens"');
    const clean = { ...flow, inputs: list(flow.inputs).filter(isObject), outputs: list(flow.outputs).filter(isObject) };
    if (script !== undefined) checkDesktopFlow({ flow: clean, script, elements, solution, error, warn, links, used });
  }
  for (const reference of list(solution.connectionReferences).filter(isObject)) if (!used.has(`connection:${reference.key}`)) warn('solution.json', `the connection reference "${reference.key}" is not used in a flow`);
  for (const variable of list(solution.environmentVariables).filter(isObject)) {
    describe(variable, `environment variable "${variable.key}"`);
    if (variable.default === undefined || variable.default === '') infos.add(`solution.json: the environment variable "${variable.key}" has no value; set it before a run.`);
    if (!used.has(`env:${lower(variable.key)}`)) warn('solution.json', `the environment variable "${variable.key}" is not used in a flow`);
    if (secretName(variable.key) === 'error' && variable.type !== 'secret') warn('solution.json', `the environment variable "${variable.key}" looks like a password, but its type is not "secret"`);
  }

  const counts = checkCoverage(v, links, needsRedesign, waiting, error);
  if (!errors.size) {
    // What only the build script notices.
    const id = '00000000-0000-4000-8000-000000000000';
    try { buildFiles({ ...solution, flows: solution.flows.map((f) => ({ id, ...f })) }, folder); }
    catch (e) { error('build', e.message); }
  }
  return done(counts);
}

function main(argv) {
  const files = [];
  const redesign = [];
  const waiting = [];
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--needs-redesign' && argv[i + 1] && !argv[i + 1].startsWith('--')) redesign.push(...argv[++i].split(',').map((s) => s.trim()).filter(Boolean));
    else if (argv[i] === '--waiting' && argv[i + 1] && !argv[i + 1].startsWith('--')) waiting.push(...argv[++i].split(',').map((s) => s.trim()).filter(Boolean));
    else if (argv[i].startsWith('--')) throw new Error(`Unknown option or missing value: ${argv[i]}`);
    else files.push(argv[i]);
  }
  if (files.length !== 2) throw new Error('Usage: node check-solution.js <bot-id>.v.json <bot>-solution [--needs-redesign id,id] [--waiting id,id]');
  const v = readJson(files[0]);
  if (!Array.isArray(v?.flows)) throw new Error(`${files[0]} is not a V document with "flows"`);
  if (!fs.existsSync(path.join(files[1], 'solution.json'))) throw new Error(`${path.join(files[1], 'solution.json')} does not exist`);
  const { errors, warnings, infos, counts: c } = checkSolution(v, path.resolve(files[1]), redesign, waiting);
  for (const e of errors) console.log(`ERROR  ${e}`);
  for (const w of warnings) console.log(`WARN   ${w}`);
  for (const i of infos) console.log(`INFO   ${i}`);
  if (c) console.log(`V steps: ${c.built} built, ${c.needsRedesign} need redesign, ${c.waiting} waiting for an answer, ${c.coveredByParent} covered by parent, ${c.leftOut} left out by agreed changes. ${c.added} part(s) marked added.`);
  console.log(`${errors.length} error(s), ${warnings.length} warning(s).`);
  return errors.length ? 1 : 0;
}

module.exports = { checkSolution, robinStatements };

if (require.main === module) {
  try { process.exitCode = main(process.argv.slice(2)); }
  catch (e) { console.error(e.message); process.exitCode = 2; }
}
