#!/usr/bin/env node
// Checks a V document, version 0.1. Needs only Node.
// Usage: node validate-v.js <file.v.json> [--json]
// Exit code 0 = no errors (warnings allowed), 1 = errors, 2 = bad usage or a file that cannot be read.
//
// The shapes of all fields and the list of known actions are in ../schema/v.schema.json only.
// This file reads the schema and adds the checks that compare one part of a document with another.
// No message repeats a value that is marked sensitive or stands in a credential.

const fs = require('fs');
const path = require('path');

const SCHEMA = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'schema', 'v.schema.json'), 'utf8'));
const KNOWN_ACTIONS = new Set(SCHEMA.$defs.knownActions.enum);

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const list = (v) => (Array.isArray(v) ? v : []);
const objects = (v) => list(v).map((x, i) => [x, i]).filter(([x]) => isObject(x));
const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);

// ---- reading JSON with line numbers ----------------------------------------

// Walks the text once. Returns the line of every entry, or throws { message, line, column }.
function readLines(text) {
  const lines = new Map();
  let i = 0, line = 1, lineStart = 0;
  const fail = (message) => { throw Object.assign(new SyntaxError(message), { line, column: i - lineStart + 1 }); };
  const space = () => { for (; i < text.length && ' \t\r\n'.includes(text[i]); i++) if (text[i] === '\n') { line++; lineStart = i + 1; } };
  const STRING = /"(?:[^"\\\u0000-\u001f]|\\(?:["\\/bfnrt]|u[0-9a-fA-F]{4}))*"/y;
  const PLAIN = /(?:true|false|null|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?)(?![\w.])/y;
  const take = (re) => { re.lastIndex = i; const m = re.exec(text); if (m) i += m[0].length; return m && m[0]; };
  const value = (at) => {
    space();
    lines.set(JSON.stringify(at), line);
    const open = text[i];
    if (open === '{' || open === '[') {
      const close = open === '{' ? '}' : ']';
      i++; space();
      if (text[i] === close) { i++; return; }
      for (let n = 0; ; n++) {
        let key = n;
        space();
        if (open === '{') {
          const quoted = take(STRING);
          if (quoted === null) fail('A field name in double quotes is expected here.');
          key = JSON.parse(quoted); space();
          if (text[i] !== ':') fail(`A colon is expected after the field name "${key}".`);
          i++;
        }
        value([...at, key]); space();
        if (text[i] === close) { i++; return; }
        if (text[i] !== ',') fail(`A comma or "${close}" is expected here.`);
        i++;
      }
    }
    if (open === '"') { if (take(STRING) === null) fail('This text has no closing quote, or holds a line break or a backslash that is not written as \\\\.'); return; }
    if (take(PLAIN) === null) fail(i >= text.length ? 'The file ends too early.' : 'A value is expected here: a text in double quotes, a number, true, false, null, a list or an object.');
  };
  value([]); space();
  if (i < text.length) fail('There is more text after the end of the document.');
  return lines;
}

const placeOf = (at) => at.map((k) => (typeof k === 'number' ? `[${k}]` : /^\w+$/.test(k) ? `.${k}` : `[${JSON.stringify(k)}]`)).join('').replace(/^\./, '');

// ---- shapes ----------------------------------------------------------------

const TYPE_WORDS = { string: 'a text', number: 'a number', integer: 'a whole number', boolean: 'true or false', array: 'a list', object: 'an object', null: 'null' };
const typeOf = (v) => (v === null ? 'null' : Array.isArray(v) ? 'array' : typeof v);
const fits = (v, type) => (type === 'integer' ? Number.isInteger(v) : typeOf(v) === type);
const KEYWORDS = new Set(['$schema', '$ref', '$defs', 'title', 'description', 'type', 'enum', 'pattern', 'required', 'properties', 'additionalProperties', 'items', 'anyOf', 'not']);
const resolveSchema = (s) => { let r = s; while (r.$ref) r = SCHEMA.$defs[r.$ref.slice('#/$defs/'.length)]; return r; };

// The part of JSON Schema that v.schema.json uses. Returns [{ at, message }].
function check(reference, value, at = []) {
  const schema = resolveSchema(reference);
  for (const k of Object.keys(schema)) if (!KEYWORDS.has(k)) throw new Error(`The schema uses "${k}", which this checker does not know.`);
  const wrong = (message) => [{ at, message }];
  if (schema.type) {
    const types = [].concat(schema.type);
    if (!types.some((t) => fits(value, t))) return wrong(`must be ${schema.description || types.map((t) => TYPE_WORDS[t]).join(' or ')}, not ${TYPE_WORDS[typeOf(value)]}`);
  }
  if (schema.enum && !schema.enum.includes(value)) {
    const given = typeof value === 'string' ? `"${value}"` : TYPE_WORDS[typeOf(value)];
    return wrong(`must be ${schema.enum.length > 1 ? 'one of ' : ''}${schema.enum.join(', ')}, not ${given}`);
  }
  if (schema.pattern && typeof value === 'string' && !new RegExp(schema.pattern).test(value)) return wrong(schema.description ? `must be ${schema.description}, not "${value}"` : 'must not be empty');
  const found = [];
  if (isObject(value)) {
    for (const k of schema.required || []) if (!has(value, k)) found.push({ at: [...at, k], message: 'is missing' });
    for (const [k, v] of Object.entries(value)) {
      const known = schema.properties && has(schema.properties, k) ? schema.properties[k] : schema.additionalProperties;
      if (known) found.push(...check(known, v, [...at, k]));
    }
  }
  if (schema.items && Array.isArray(value)) value.forEach((v, i) => found.push(...check(schema.items, v, [...at, i])));
  if (schema.not && !check(schema.not, value, at).length) return wrong(`must be ${schema.description || 'something else'}`);
  if (schema.anyOf) {
    const results = schema.anyOf.map((s) => check(s, value, at));
    if (!results.some((r) => !r.length)) {
      // Report the one form that was meant, when that can be told; else say which forms there are.
      const meant = results.filter((r) => !r.some((f) => f.at.length === at.length || (f.message === 'is missing' && f.at.length === at.length + 1)));
      if (meant.length === 1) found.push(...meant[0]);
      else return [...found, ...wrong(`must be ${schema.description}`)];
    }
  }
  return found;
}

// ---- walking the flows -----------------------------------------------------

const STEP_LISTS = ['steps', 'then', 'else', 'default', 'finally', 'entry', 'exit', 'nodes', 'states', 'trigger'];
const ENTRY_LISTS = ['elseIf', 'catch', 'cases', 'branches', 'transitions'];

// Calls visit(node, at, scope, role, base) for every step, node and state ("step"), every branch,
// case, catch and transition ("entry"), and every agreed change ("agreed", base = its step).
function walkContent(owner, at, scope, visit) {
  for (const key of STEP_LISTS) for (const [s, i] of objects(owner[key])) walkStep(s, [...at, key, i], scope, visit);
  for (const key of ENTRY_LISTS) {
    list(owner[key]).forEach((entry, i) => {
      const here = [...at, key, i];
      if (Array.isArray(entry)) { walkContent({ steps: entry }, here, scope, (n, a, ...rest) => visit(n, a.filter((k, j) => j !== here.length), ...rest)); return; }
      if (!isObject(entry)) return;
      const inside = key === 'catch' ? { ...scope, items: [...scope.items, { name: typeof entry.variable === 'string' ? entry.variable : 'exception' }] } : scope;
      visit(entry, here, inside, 'entry');
      walkContent(entry, here, inside, visit);
      if (isObject(entry.agreed)) walkAgreed(entry, here, inside, visit);
    });
  }
}

function walkStep(step, at, scope, visit) {
  visit(step, at, scope, 'step');
  walkContent(step, at, insideOf(step, scope), visit);
  if (isObject(step.agreed)) walkAgreed(step, at, scope, visit);
}

function walkAgreed(base, at, scope, visit) {
  const here = [...at, 'agreed'];
  visit(base.agreed, here, scope, 'agreed', base);
  walkContent(base.agreed, here, insideOf({ ...base, ...base.agreed }, scope), visit);
}

const insideOf = (step, scope) => (step.kind === 'forEach' && typeof step.item === 'string'
  ? { ...scope, items: [...scope.items, { name: step.item, source: step.in, outer: scope }] } : scope);

// ---- names and sensitive values --------------------------------------------

// Everything the checks and the summary need to know about names: scopes, references, secrets.
function buildModel(doc) {
  const flows = objects(doc.flows);
  const anyCase = /^(vb|visual ?basic)/i.test(doc.process?.source?.language || '');
  const norm = (s) => (anyCase ? s.toLowerCase() : s);
  const same = (a, b) => norm(a) === norm(b);
  const named = (...lists) => lists.flatMap((l) => objects(l).map(([d]) => d)).filter((d) => typeof d.name === 'string');
  const botNames = named(doc.inputs, doc.outputs, doc.settings);
  const scopes = flows.map(([f]) => ({ items: [], names: named(f.inputs, f.outputs, f.variables) }));
  const addResults = (node, names) => {
    for (const name of [node.impl?.result, ...(isObject(node.results) ? Object.values(node.results) : [])]) {
      if (typeof name === 'string' && name && !names.some((d) => same(d.name, name))) names.push({ name });
    }
  };
  const proposals = objects(doc.questions).filter(([q]) => isObject(q.proposed)).map(([q, i]) => ({ question: q, step: q.proposed, at: ['questions', i, 'proposed'] }));

  const eachInFlows = (visit) => flows.forEach(([f, i], n) => {
    walkContent(f, ['flows', i], scopes[n], visit);
    if (isObject(f.agreed)) walkAgreed(f, ['flows', i], scopes[n], visit);
  });
  eachInFlows((node, at, scope) => addResults(node, scope.names));

  const byId = new Map();
  eachInFlows((node, at, scope, role) => { if (role !== 'agreed' && typeof node.id === 'string' && !byId.has(node.id)) byId.set(node.id, { node, at, scope }); });
  // A proposed step sees what is in scope at its place, and the results of its own steps.
  for (const p of proposals) {
    const near = [p.step.after, ...[].concat(p.step.around || []), ...list(p.question.about)].map((id) => byId.get(id)).find(Boolean);
    const base = near ? near.scope : { items: [], names: scopes.flatMap((s) => s.names) };
    p.scope = { ...base, names: [...base.names] };
    walkStep(p.step, p.at, p.scope, (node) => addResults(node, p.scope.names));
  }
  const walk = (visit) => {
    eachInFlows(visit);
    for (const p of proposals) walkStep(p.step, p.at, p.scope, visit);
  };

  const visible = (scope) => [...[...scope.items].reverse(), ...scope.names, ...botNames];
  const fieldsOf = (d) => {
    if (d.source) {
      const from = typeof d.source?.ref === 'string' ? find(d.source.ref, d.outer) : null;
      return from && !from.rest ? fieldsOf(from.declaration) : [];
    }
    return [...list(d.columns), ...list(d.keys)].map((f) => (isObject(f) ? f : { name: f })).filter((f) => typeof f.name === 'string');
  };
  // The declaration a reference points at. Names may hold dots and spaces: the longest one wins.
  function find(ref, scope) {
    let best = null;
    for (const d of visible(scope)) {
      if (same(d.name, ref)) return { declaration: d, rest: '' };
      if (norm(ref).startsWith(`${norm(d.name)}.`) && (!best || d.name.length > best.declaration.name.length)) best = { declaration: d, rest: ref.slice(d.name.length + 1) };
    }
    return best;
  }
  const field = (d, name) => fieldsOf(d).find((f) => same(f.name, name));
  // What is wrong with a reference, or null.
  const refProblem = (ref, scope) => {
    const found = find(ref, scope);
    if (!found) return `"${ref}" is not declared: no input, output, variable, result or loop item of this flow, and no input or setting of the bot, has this name`;
    const fields = fieldsOf(found.declaration);
    if (!found.rest || !fields.length || field(found.declaration, found.rest) || /^(Rows|Columns|Count|Keys|Values)\b/i.test(found.rest)) return null;
    if (fields.some((f) => norm(found.rest).startsWith(`${norm(f.name)}.`))) return null;
    return `"${ref}" is not declared: "${found.declaration.name}" has no column or key "${found.rest}" (it has ${fields.map((f) => f.name).join(', ')})`;
  };

  const hidden = (d) => d.sensitive === true || fieldsOf(d).some((f) => f.sensitive === true);
  const isMarked = (d, rest) => (rest ? (field(d, rest) || d).sensitive === true : hidden(d));
  // True when the value is, or shows, something marked sensitive.
  function isSensitive(value, scope) {
    if (Array.isArray(value)) return value.some((v) => isSensitive(v, scope));
    if (!isObject(value)) return false;
    if (value.sensitive === true) return true;
    if (typeof value.ref === 'string') { const f = find(value.ref, scope); return Boolean(f) && isMarked(f.declaration, f.rest); }
    if (isObject(value.expr)) return typeof value.expr.text === 'string' && showsSensitive(value.expr.text, value.expr.language || '', scope);
    return Object.values(value).some((v) => isSensitive(v, scope));
  }
  function showsSensitive(text, language, scope) {
    const seen = new Set();
    return visible(scope).some((d) => {
      if (seen.has(norm(d.name))) return false; // hidden by an inner name
      seen.add(norm(d.name));
      return hidden(d) && mentions(text, language, d.name, anyCase).some((key) => isMarked(d, key));
    });
  }
  // The declaration that a step fills, when it is itself marked sensitive.
  const fillsSensitive = (result, scope) => {
    const f = typeof result === 'string' ? find(result, scope) : null;
    return Boolean(f) && (f.rest ? isMarked(f.declaration, f.rest) : f.declaration.sensitive === true);
  };
  const flowById = (id) => flows.map(([f]) => f).find((f) => f.id === id);
  // Is this argument of a call an input marked sensitive in the flow that is called?
  const isSensitiveInput = (flow, name) => named(flowById(flow)?.inputs).some((d) => same(d.name, name) && d.sensitive === true);
  return { doc, flows, byId, proposals, walk, scopes, botScope: { items: [], names: [] }, find, refProblem, isSensitive, fillsSensitive, isSensitiveInput, flowById };
}

const TEXTS = { vb: /"(?:[^"]|"")*"/g, cs: /[$@]*"(?:[^"\\]|\\.)*"/g };
// Where an expression uses a name: one entry per use, the key it reads ("d("Pin")" gives Pin) or ''.
function mentions(text, language, name, anyCase) {
  const kind = /^(vb|visual ?basic)/i.test(language) ? 'vb' : /^(cs|c#)/i.test(language) ? 'cs' : null;
  const literals = [];
  const hide = (t) => t.replace(TEXTS[kind], (m) => {
    if (/^[$@]*\$/.test(m)) return `(${[...m.matchAll(/\{([^{}]*)\}/g)].map((x) => x[1]).join(')(')})`;
    literals.push(m.replace(/^[@]?"|"$/g, ''));
    return `\u0001${literals.length - 1}\u0002`;
  });
  // In an unknown language a text may hold names, so nothing is left out.
  const code = kind ? hide(kind === 'vb' ? text.replace(/\$"((?:[^"]|"")*)"/g, (m, t) => `(${[...t.matchAll(/\{([^{}]*)\}/g)].map((x) => x[1]).join(')(')})`) : text) : text;
  const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const uses = [];
  for (const m of code.matchAll(new RegExp(`(?<![\\w.])${escaped}(?!\\w)`, anyCase ? 'gi' : 'g'))) {
    const after = code.slice(m.index + m[0].length);
    if (/^\.(Count|ContainsKey|Length|Rows\.Count|Columns)\b/i.test(after)) continue;
    const key = after.match(/^(?:\.Item)?[([]\s*(?:\u0001(\d+)\u0002|"([^"]*)")\s*[)\]]/);
    uses.push(key ? key[2] ?? literals[+key[1]] : '');
  }
  return uses;
}

// The fixed value inside a value: a constant, or an expression that is nothing but a text.
function fixedPart(value) {
  if (value === null || value === undefined || value === '') return undefined;
  if (Array.isArray(value)) return value.map(fixedPart).find((v) => v !== undefined);
  if (!isObject(value)) return value;
  if (typeof value.ref === 'string') return undefined;
  if (isObject(value.expr)) return /^\s*[$@]*"((?:[^"{}]|"")+)"\s*$/.exec(value.expr.text || '')?.[1];
  return Object.entries(value).filter(([k]) => k !== 'sensitive').map(([, v]) => fixedPart(v)).find((v) => v !== undefined);
}

// Arguments that say where or how, never the content that is typed, sent or stored.
const PLACE_ARGS = new Set(['file', 'app', 'connection', 'path', 'sheet', 'range', 'cell', 'headers', 'url', 'browser', 'clear', 'checked', 'level', 'method', 'html', 'saveAsDraft', 'process', 'workingDirectory', 'sensitive']);
const STORES = new Set(['excel.writeRange', 'excel.appendRange', 'excel.writeCell', 'file.write', 'db.query', 'queue.add']);
const SECRET_FIELD = /^(value|values|default|password|passphrase|pwd|secret|token|key|pin|(api|access|private|client)[-_ ]?(key|token|secret))$/i;

// What a step may write in "credential": the id or the name of an entry.
const credentialNames = (doc) => new Set(objects(doc.credentials).flatMap(([c]) => [c.id, c.name]).filter((x) => typeof x === 'string'));

// Every secret written into the document as a fixed value: [{ at, value, message }].
function fixedSecrets(model) {
  const { doc } = model;
  const credentials = credentialNames(doc);
  const found = [];
  const add = (at, value, message) => { const fixed = fixedPart(value); if (fixed !== undefined) found.push({ at, value: fixed, message }); };
  const inCredential = (node, at) => {
    if (at[at.length - 1] === 'trace') return;
    for (const [k, v] of Object.entries(node)) {
      if (SECRET_FIELD.test(k)) add([...at, k], v, 'is a value written into a credential; a V document holds only the name, kind and purpose of a credential. Remove the value, and change it if it is real');
      else if (v !== null && typeof v === 'object') inCredential(v, [...at, k]);
    }
  };
  for (const [c, i] of objects(doc.credentials)) inCredential(c, ['credentials', i]);
  const declared = (owner, at) => {
    for (const key of ['inputs', 'outputs', 'variables', 'settings']) for (const [d, i] of objects(owner[key])) {
      if (d.sensitive !== true) continue;
      const message = 'is a fixed value, but the entry is marked sensitive. Leave the value out, and say in "note" where it comes from';
      for (const k of ['default', 'value']) if (has(d, k)) add([...at, key, i, k], d[k], message);
      for (const [v, j] of objects(d.values)) add([...at, key, i, 'values', j, 'value'], v.value, message);
    }
  };
  declared(doc, []);
  for (const [f, i] of model.flows) declared(f, ['flows', i]);
  const message = 'is a fixed value, but it is marked sensitive. Take it from a credential or a variable with { "ref": ... } and leave the value out';
  model.walk((node, at, scope, role, base = {}) => {
    const impl = isObject(node.impl) ? node.impl : {};
    if (isObject(impl.args)) {
      const marked = [node, base, impl, impl.args, impl.target, base.impl, base.impl?.target].some((x) => isObject(x) && x.sensitive === true)
        || model.fillsSensitive(impl.result ?? base.impl?.result, scope);
      for (const [k, v] of Object.entries(impl.args)) {
        if (k === 'credential' && credentials.has(v)) continue;
        if ((marked && !PLACE_ARGS.has(k)) || (isObject(v) && v.sensitive === true)) add([...at, 'impl', 'args', k], v, message);
      }
    }
    if (isObject(node.args)) {
      for (const [k, v] of Object.entries(node.args)) {
        if (node.args.sensitive === true || (isObject(v) && v.sensitive === true) || model.isSensitiveInput(node.flow ?? base.flow, k)) add([...at, 'args', k], v, message);
      }
    }
  });
  return found;
}

// ---- the checks ------------------------------------------------------------

const ENTRY_WORDS = { sources: 'source', questions: 'question', rules: 'rule', exceptions: 'exception', requirements: 'requirement', triggers: 'trigger', inputs: 'input', outputs: 'output',
  settings: 'setting', credentials: 'credential', connections: 'connection', queues: 'queue', applications: 'application', files: 'file', dependencies: 'dependency', flows: 'flow', variables: 'variable',
  nodes: 'node', states: 'state', transitions: 'transition', cases: 'case', branches: 'branch', steps: 'step', then: 'step', else: 'step', elseIf: 'step', default: 'step', finally: 'step', entry: 'step', exit: 'step' };

// The nearest entry with an id or a name around a place, for the start of a message.
function ownerOf(doc, at) {
  let id = null, entry = 'the document', node = doc;
  for (let i = 0; i < at.length && node !== null && typeof node === 'object'; i++) {
    node = has(node, at[i]) ? node[at[i]] : undefined;
    if (!isObject(node)) continue;
    const name = [node.id, node.name, node.title].find((n) => typeof n === 'string' && n);
    const word = typeof at[i] === 'number' ? ENTRY_WORDS[typeof at[i - 1] === 'number' ? 'steps' : at[i - 1]] : { process: 'process', proposed: 'step' }[at[i]];
    if (!word || (at[i] === 'proposed' && ['after', 'around'].includes(at[i + 1]))) continue;
    if (name) { id = name; entry = `${word} ${name}`; } else if (word === 'step' && at[i - 1] !== 'elseIf') { entry = `a step without an id${id ? ` (in ${id})` : ''}`; id = null; }
  }
  return { id, entry };
}

function validate(doc, lines = new Map()) {
  const errors = [], warnings = [];
  const add = (to) => (rule, at, message) => {
    let line, up = at;
    while ((line = lines.get(JSON.stringify(up))) === undefined && up.length) up = up.slice(0, -1);
    to.push({ rule, ...ownerOf(doc, at), place: placeOf(at), line: line ?? null, message });
  };
  const error = add(errors), warn = add(warnings);
  for (const f of check(SCHEMA, doc)) error('shape', f.at, `${f.at.length ? `"${f.at[f.at.length - 1]}"` : 'The document'} ${f.message}.`.replace(/^"(\d+)"/, 'This entry'));
  if (!isObject(doc)) return { errors, warnings };

  const model = buildModel(doc);
  const ids = (section) => new Set(objects(doc[section]).map(([e]) => e.id).filter((x) => typeof x === 'string'));
  const sources = ids('sources'), questions = ids('questions'), files = ids('files'), applications = ids('applications'), connections = ids('connections');

  // Step ids. An agreed change may repeat the ids of the steps it replaces, and the proposal of a
  // settled question those of the steps that were added for it.
  const seen = new Map();
  const settled = new Set(model.proposals.filter((p) => ['answered', 'dropped'].includes(p.question.status)).map((p) => p.at[1]));
  model.walk((node, at, scope, role) => {
    if (role === 'agreed' || typeof node.id !== 'string') return;
    if (at[0] === 'questions' && settled.has(at[1])) return;
    const agreedAt = at.lastIndexOf('agreed');
    const owner = agreedAt < 0 ? null : JSON.stringify(at.slice(0, agreedAt));
    const uses = seen.get(node.id) || [];
    const other = uses.find((u) => (owner === null || u.at.length <= agreedAt || JSON.stringify(u.at.slice(0, agreedAt)) !== owner || u.owner === owner)
      && (u.owner === null || at.length <= u.agreedAt || JSON.stringify(at.slice(0, u.agreedAt)) !== u.owner || u.owner === owner));
    if (other) error('duplicate-id', [...at, 'id'], `The id "${node.id}" is already used at ${placeOf(other.at)}. Give each step its own id.`);
    seen.set(node.id, [...uses, { at, owner, agreedAt }]);
  });

  for (const [section, value] of Object.entries(doc)) {
    const first = new Map();
    for (const [e, i] of objects(value)) {
      if (typeof e.id !== 'string') continue;
      if (first.has(e.id)) error('duplicate-id', [section, i, 'id'], `The id "${e.id}" is already used at ${section}[${first.get(e.id)}]. Give each entry of "${section}" its own id.`);
      else first.set(e.id, i);
    }
  }

  // Names that a question may be about: every id or name in the document.
  const entries = new Set(seen.keys());
  const collect = (value) => {
    for (const [e] of objects(value)) {
      for (const k of ['id', 'name']) if (typeof e[k] === 'string') entries.add(e[k]);
      for (const k of ['inputs', 'outputs', 'variables']) collect(e[k]);
    }
  };
  for (const value of Object.values(doc)) collect(value);
  const stepIds = new Set();
  model.walk((node) => { if (typeof node.id === 'string') { entries.add(node.id); stepIds.add(node.id); } });

  const listed = (names, section, key, rule, what) => {
    for (const [e, i] of objects(doc[section])) list(e[key]).forEach((id, n) => { if (typeof id === 'string' && !names.has(id)) warn(rule, [section, i, key, n], `"${id}" is not the ${what} of this document.`); });
  };
  listed(stepIds, 'rules', 'steps', 'unknown-step', 'id of a step');
  listed(stepIds, 'exceptions', 'steps', 'unknown-step', 'id of a step');
  listed(entries, 'observations', 'about', 'unknown-entry', 'id or name of a step or other entry');
  listed(questions, 'questions', 'dependsOn', 'unknown-question', 'id of a question');
  // Agreed changes of entries outside the flows; those inside are checked with their steps.
  for (const section of Object.keys(doc)) if (section !== 'flows' && section !== 'questions') for (const [e, i] of objects(doc[section])) {
    list(e.agreed?.questions).forEach((id, n) => { if (typeof id === 'string' && !questions.has(id)) error('unknown-question', [section, i, 'agreed', 'questions', n], `The agreed change names question "${id}", but the document has no question with this id.`); });
  }

  // Origins, in any entry of any section. The block of a source tool is not looked into.
  const tools = new Set(['uipath', doc.process?.source?.tool]);
  const origins = (value, at) => {
    if (value === null || typeof value !== 'object') return;
    for (const [k, v] of Object.entries(value)) {
      const here = [...at, Array.isArray(value) ? +k : k];
      if (k !== 'trace') { if (!tools.has(k)) origins(v, here); continue; }
      const one = (t, place) => { if (isObject(t) && typeof t.source === 'string' && !sources.has(t.source)) warn('unknown-source', [...place, 'source'], `The origin names source "${t.source}", but "sources" has no entry with this id.`); };
      if (Array.isArray(v)) v.forEach((t, i) => one(t, [...here, i])); else one(v, here);
    }
  };
  origins(doc, []);

  // Where the transitions of each flow may lead: its nodes and states, also those inside a state.
  const targets = new Map();
  const isIn = (at, ...keys) => keys.includes(at[at.length - 2]);
  model.walk((node, at) => { if (at[0] === 'flows' && isIn(at, 'nodes', 'states') && typeof node.id === 'string') targets.set(at[1], (targets.get(at[1]) || new Set()).add(node.id)); });
  model.walk((node, at) => {
    if (at[0] !== 'flows' || !isIn(at, 'transitions')) return;
    for (const k of ['from', 'to']) if (typeof node[k] === 'string' && !targets.get(at[1])?.has(node[k])) error('unknown-target', [...at, k], `The transition goes ${k} "${node[k]}", but this flow has no node or state with this id.`);
  });

  objects(doc.questions).forEach(([q, i]) => {
    const at = ['questions', i];
    const known = (names, id, where, rule, what) => { if (typeof id === 'string' && !names.has(id)) error(rule, where, `The question names "${id}", but the document has no ${what} with this ${rule === 'unknown-entry' ? 'id or name' : 'id'}.`); };
    list(q.about).forEach((id, n) => known(entries, id, [...at, 'about', n], 'unknown-entry', 'step or other entry'));
    objects(q.found).forEach(([f, n]) => known(sources, f.source, [...at, 'found', n, 'source'], 'unknown-source', 'source'));
    if (isObject(q.proposed)) {
      const steps = new Set(model.byId.keys());
      known(steps, q.proposed.after, [...at, 'proposed', 'after'], 'unknown-entry', 'step');
      if (Array.isArray(q.proposed.around)) q.proposed.around.forEach((id, n) => known(steps, id, [...at, 'proposed', 'around', n], 'unknown-entry', 'step'));
      else known(steps, q.proposed.around, [...at, 'proposed', 'around'], 'unknown-entry', 'step');
    }
    if (q.status === 'open' || (q.status === undefined && q.answer === undefined)) {
      warn('open-question', at, `Open question${q.blocks === true ? ', and it blocks the new bot' : ''}: ${typeof q.question === 'string' ? q.question : '(no text)'}`);
    }
    const missing = q.status === 'answered' ? ['answer', 'confirmedBy'].filter((k) => q[k] === undefined || q[k] === '') : [];
    if (missing.length) warn('answer-incomplete', at, `The question is marked answered, but has no ${missing.map((k) => `"${k}"`).join(' and no ')}. Add ${missing.length > 1 ? 'them' : 'it'}, or set the status back to open.`);
    if (q.status === 'dropped' && !q.reason) warn('no-reason', at, 'The question is dropped without a "reason". Say which source or answer settled it.');
  });

  for (const s of fixedSecrets(model)) error('fixed-secret', s.at, `"${s.at[s.at.length - 1]}" ${s.message}.`);

  // References in the sections outside the flows.
  const refs = (value, at, scope) => {
    if (Array.isArray(value)) value.forEach((v, i) => refs(v, [...at, i], scope));
    else if (isObject(value)) {
      if (typeof value.ref === 'string') { const p = model.refProblem(value.ref, scope); if (p) warn('undeclared-ref', at, `${p}.`); } else if (!value.expr) for (const [k, v] of Object.entries(value)) refs(v, [...at, k], scope);
    }
  };
  const declarations = (owner, at, scope) => {
    for (const key of ['inputs', 'outputs', 'variables', 'settings']) for (const [d, i] of objects(owner[key])) {
      const here = [...at, key, i];
      refs(d.default, [...here, 'default'], scope);
      if (key === 'settings') { refs(d.value, [...here, 'value'], scope); objects(d.values).forEach(([v, n]) => refs(v.value, [...here, 'values', n, 'value'], scope)); }
      if (d.sensitive === true && builds(d.default, scope)) warn('sensitive-built', [...here, 'default'], BUILT);
    }
  };
  // An expression that only passes a sensitive value on does not say how the value is made.
  const passesOn = (value, scope) => model.isSensitive({ expr: value.expr }, scope);
  const builds = (value, scope) => isObject(value) && isObject(value.expr) && fixedPart(value) === undefined && !/^\s*(""|String\.Empty|Nothing|null)?\s*$/i.test(value.expr.text ?? 'words') && !passesOn(value, scope);
  const BUILT = 'This expression makes a value marked sensitive, so anyone who reads the document can work the value out. Check whether the new bot should make it another way.';
  declarations(doc, [], model.botScope);
  model.flows.forEach(([f, i], n) => declarations(f, ['flows', i], model.scopes[n]));
  for (const key of ['files', 'applications']) for (const [e, i] of objects(doc[key])) for (const k of ['path', 'url']) refs(e[k], [key, i, k], model.botScope);

  list(doc.logging?.fields).forEach((name, i) => {
    const marked = typeof name === 'string' && [...model.scopes.flatMap((s) => s.names), ...list(doc.files).filter(isObject)]
      .some((d) => (d.name === name && d.sensitive === true) || [...list(d.columns), ...list(d.keys)].some((c) => isObject(c) && c.name === name && c.sensitive === true));
    if (marked) warn('sensitive-logged', ['logging', 'fields', i], `The log field "${name}" is marked sensitive, but it is written to the log.`);
  });

  model.walk((node, at, scope, role, base = {}) => {
    const impl = isObject(node.impl) ? node.impl : {};
    const args = isObject(impl.args) ? impl.args : {};
    const action = impl.action ?? base.impl?.action;
    if (role === 'step') {
      if (!node.intent) warn('no-intent', at, 'The step has no "intent". Say in plain words what it does; an exporter falls back on it.');
      if (!node.trace && node.agreed?.add !== true) warn('no-trace', at, 'The step has no "trace". Name the file and activity number, or the document and section, it comes from.');
    }
    if (role === 'agreed') list(node.questions).forEach((id, n) => { if (typeof id === 'string' && !questions.has(id)) error('unknown-question', [...at, 'questions', n], `The agreed change names question "${id}", but the document has no question with this id.`); });
    if (typeof node.flow === 'string' && !model.flowById(node.flow)) error('unknown-flow', [...at, 'flow'], `The step calls flow "${node.flow}", but the document has no flow with this id${model.flows.length ? ` (it has ${model.flows.map(([f]) => f.id).filter(Boolean).join(', ')})` : ''}.`);

    for (const [value, ...where] of [[args, 'impl', 'args'], [node.args, 'args'], [node.condition, 'condition'], [node.until, 'until'], [node.on, 'on'], [node.in, 'in'], [node.value, 'value'], [node.message, 'message'],
      ...['count', 'waitMs', 'timeoutMs', 'delayBeforeMs', 'delayAfterMs', 'continueOnError', 'flow'].map((k) => [node[k], k])]) refs(value, [...at, ...where], scope);
    const declared = (names, id, where, section) => { if (typeof id === 'string' && !names.has(id)) warn(`undeclared-${section.slice(0, -1)}`, [...at, 'impl', ...where], `"${id}" is not the id of an entry in "${section}".`); };
    declared(files, args.file, ['args', 'file'], 'files');
    declared(applications, args.app, ['args', 'app'], 'applications');
    declared(applications, impl.target?.app, ['target', 'app'], 'applications');
    declared(connections, args.connection, ['args', 'connection'], 'connections');
    if (typeof args.credential === 'string' && !credentialNames(doc).has(args.credential)) warn('undeclared-credential', [...at, 'impl', 'args', 'credential'], 'This is not the id or name of an entry in "credentials".');
    if (typeof impl.action === 'string' && !KNOWN_ACTIONS.has(impl.action)) {
      warn('unknown-action', [...at, 'impl', 'action'], impl.proposed === true ? `"${impl.action}" is a proposed new action. An exporter does not know it yet and rebuilds the step from its intent.`
        : `"${impl.action}" is not in the list of actions${nearest(impl.action)}. Correct it, or add "proposed": true when it is a new action.`);
    }

    const place = [...at, 'impl', 'args'];
    let shown = false;
    for (const [k, v] of Object.entries(args)) {
      if (PLACE_ARGS.has(k) || !model.isSensitive(v, scope)) continue;
      if (action === 'run.log') { warn('sensitive-logged', [...place, k], 'A value marked sensitive is written to the log.'); shown = true; }
      if (STORES.has(action)) { warn('sensitive-stored', [...place, k], 'A value marked sensitive is stored in readable form. Check whether it has to be kept.'); shown = true; }
    }
    if (node.message !== undefined && model.isSensitive(node.message, scope)) warn('sensitive-logged', [...at, 'message'], 'A value marked sensitive is part of an error message, and error messages are logged.');
    if (shown) return;
    const fills = model.fillsSensitive(impl.result ?? base.impl?.result, scope);
    for (const [k, v] of Object.entries(args)) if (((fills && !PLACE_ARGS.has(k)) || v?.sensitive === true) && builds(v, scope)) warn('sensitive-built', [...place, k], BUILT);
    if (isObject(node.args)) for (const [k, v] of Object.entries(node.args)) if ((model.isSensitiveInput(node.flow ?? base.flow, k) || v?.sensitive === true) && builds(v, scope)) warn('sensitive-built', [...at, 'args', k], BUILT);
  });
  const byLine = (a, b) => (a.line ?? 0) - (b.line ?? 0);
  return { errors: errors.sort(byLine), warnings: warnings.sort(byLine) };
}

// ", did you mean ..." for a mistyped action.
function nearest(action) {
  const distance = (a, b) => {
    let row = Array.from({ length: b.length + 1 }, (_, i) => i);
    for (let i = 1; i <= a.length; i++) row = row.reduce((next, up, j) => { next.push(j ? Math.min(up + 1, next[j - 1] + 1, row[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1)) : i); return next; }, []);
    return row[b.length];
  };
  const [best] = [...KNOWN_ACTIONS].map((k) => [distance(action.toLowerCase(), k.toLowerCase()), k]).sort((a, b) => a[0] - b[0]);
  return best[0] <= 3 ? `, did you mean "${best[1]}"` : '';
}

function validateText(input) {
  const text = input.replace(/^\ufeff/, '');
  let lines;
  try { lines = readLines(text); } catch (e) {
    if (!(e instanceof SyntaxError)) throw e;
    return { errors: [{ rule: 'not-json', id: null, entry: 'the document', place: '', line: e.line, message: `The file is not valid JSON, column ${e.column}: ${e.message}` }], warnings: [] };
  }
  return validate(JSON.parse(text), lines);
}

// ---- command line ----------------------------------------------------------

class InputError extends Error {}

function readDocument(file) {
  try { return fs.readFileSync(file, 'utf8'); } catch (e) { throw new InputError(`${file} cannot be read: ${e.code === 'ENOENT' ? 'there is no such file' : e.code === 'EISDIR' ? 'it is a folder' : e.message}`); }
}

const formatFinding = (level, f) => `${level.padEnd(7)} ${f.entry}: ${f.message}\n        at ${f.place || 'the document'}${f.line ? `, line ${f.line}` : ''}`;

// Runs a command line and turns an input that cannot be used into exit code 2.
function runCommand(main) {
  try { process.exitCode = main(process.argv.slice(2)); } catch (e) {
    const tooDeep = e instanceof RangeError;
    if (!(e instanceof InputError) && !e.code && !tooDeep) throw e;
    process.stderr.write(`${tooDeep ? 'The document is nested too deeply to be read.' : e.message}\n`);
    process.exitCode = 2;
  }
}

function main(argv) {
  const usage = 'Usage: node validate-v.js <file.v.json> [--json]';
  const unknown = argv.find((a) => a.startsWith('--') && a !== '--json');
  if (unknown) throw new InputError(`Unknown option ${unknown}\n${usage}`);
  const inputs = argv.filter((a) => a !== '--json');
  if (inputs.length !== 1) throw new InputError(usage);
  const result = validateText(readDocument(inputs[0]));
  const { errors, warnings } = result;
  if (argv.includes('--json')) process.stdout.write(`${JSON.stringify({ ok: !errors.length, ...result }, null, 2)}\n`);
  else {
    const count = (n, word) => `${n} ${word}${n === 1 ? '' : 's'}`;
    process.stdout.write([...errors.map((f) => formatFinding('ERROR', f)), ...warnings.map((f) => formatFinding('WARNING', f)), `${inputs[0]}: ${count(errors.length, 'error')}, ${count(warnings.length, 'warning')}`, ''].join('\n'));
  }
  return errors.length ? 1 : 0;
}

if (require.main === module) runCommand(main);

module.exports = { validate, validateText, check, SCHEMA, buildModel, fixedSecrets, fixedPart, readDocument, runCommand, formatFinding, InputError, isObject, list, objects };
