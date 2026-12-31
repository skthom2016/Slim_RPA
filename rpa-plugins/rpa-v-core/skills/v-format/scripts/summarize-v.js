#!/usr/bin/env node
// Writes the readable summary of a V document, as Markdown. Needs only Node.
// Usage: node summarize-v.js <file.v.json> [--out file.v.md]
// Without --out the summary goes to stdout.
// Exit code 0 = done, 1 = the document has fields with a wrong shape (they are listed on stderr),
// 2 = bad usage or a file that cannot be read.
//
// A value marked sensitive is never printed. Where the text of a secret is known, it is also
// replaced by [hidden] in every other sentence of the document.

const fs = require('fs');
const path = require('path');
const { validateText, buildModel, fixedSecrets, fixedPart, readDocument, runCommand, formatFinding, InputError, isObject, list, objects } = require('./validate-v.js');

const OPERATORS = { equals: 'is', notEquals: 'is not', contains: 'contains', notContains: 'does not contain', startsWith: 'starts with', endsWith: 'ends with', greaterThan: 'is more than',
  greaterOrEqual: 'is at least', lessThan: 'is less than', lessOrEqual: 'is at most', isEmpty: 'is empty', isNotEmpty: 'is not empty', exists: 'exists', notExists: 'does not exist' };
const HIDDEN = '[hidden]';

// Every text that must not be printed: fixed secrets, what a sensitive value is compared with, and
// the fixed texts from which an expression makes a sensitive value.
function secretTexts(model) {
  const texts = new Set(), names = new Set();
  const addFixed = (value) => {
    if (Array.isArray(value)) value.forEach(addFixed);
    else if (isObject(value)) {
      if (isObject(value.expr)) addFixed(fixedPart(value)); else if (typeof value.ref !== 'string') Object.values(value).forEach(addFixed);
    } else if (typeof value === 'string' || typeof value === 'number') texts.add(String(value));
  };
  const addExpression = (value) => {
    if (!isObject(value) || !isObject(value.expr) || typeof value.expr.text !== 'string') return;
    for (const m of value.expr.text.matchAll(/"([^"]*)"/g)) if (!names.has(m[1])) for (const part of m[1].split(/\{[^}]*\}/)) texts.add(part);
  };
  const addNames = (owner) => {
    for (const key of ['inputs', 'outputs', 'variables', 'settings', 'files']) for (const [d] of objects(owner[key])) {
      for (const f of [d, ...list(d.columns), ...list(d.keys)]) names.add(typeof f === 'string' ? f : f?.name);
    }
  };
  [model.doc, ...model.flows.map(([f]) => f)].forEach(addNames);
  const at = (where) => where.reduce((node, k) => node?.[k], model.doc);
  for (const s of fixedSecrets(model)) addFixed(at(s.at));
  for (const owner of [model.doc, ...model.flows.map(([f]) => f)]) for (const key of ['inputs', 'outputs', 'variables']) for (const [d] of objects(owner[key])) if (d.sensitive === true) addExpression(d.default);
  const compare = (condition, scope) => {
    if (!isObject(condition)) return;
    for (const c of [...list(condition.all), ...list(condition.any)]) compare(c, scope);
    if (model.isSensitive(condition.left, scope)) addFixed(condition.right);
    if (model.isSensitive(condition.right, scope)) addFixed(condition.left);
  };
  model.walk((node, where, scope, role, base = {}) => {
    compare(node.condition, scope); compare(node.until, scope);
    if (model.isSensitive(node.on, scope)) for (const [c] of objects(node.cases)) addFixed(c.value);
    const fills = model.fillsSensitive(node.impl?.result ?? base.impl?.result, scope);
    for (const [args, marked] of [[node.impl?.args, () => fills], [node.args, (k) => model.isSensitiveInput(node.flow ?? base.flow, k)]]) {
      if (isObject(args)) for (const [k, v] of Object.entries(args)) if (marked(k) || v?.sensitive === true) addExpression(v);
    }
  });
  return [...texts].filter((t) => t.trim().length >= 3 && /[\p{L}\p{N}]/u.test(t)).sort((a, b) => b.length - a.length);
}

function summarize(doc) {
  const model = buildModel(doc);
  const scopeOf = new Map();
  model.walk((node, at, scope) => scopeOf.set(node, scope));

  const secrets = secretTexts(model).map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/^(?=[\p{L}\p{N}])/u, '(?<![\\p{L}\\p{N}])').replace(/(?<=[\p{L}\p{N}])$/u, '(?![\\p{L}\\p{N}])'));
  const secretPattern = secrets.length ? new RegExp(secrets.join('|'), 'gu') : null;
  const safe = (t) => { const s = String(t).replace(/\s+/g, ' ').trim(); return secretPattern ? s.replace(secretPattern, HIDDEN) : s; };
  const esc = (t) => safe(t).replace(/[\\*<`]/g, '\\$&');
  const code = (t) => { const s = safe(t); return s.includes('`') ? `\`\` ${s} \`\`` : `\`${s}\``; };
  const noDot = (t) => t.replace(/\.$/, '');
  const small = (t) => (/^\p{Lu}(\p{Ll}| )/u.test(t) ? t[0].toLowerCase() + t.slice(1) : t);
  const sentence = (t) => (/[.!?:]$/.test(t) ? t : `${t}.`);
  const join = (parts, by = ', ') => parts.filter((p) => p !== undefined && p !== null && p !== '').join(by);
  const texts = (v) => [].concat(v ?? []).map(esc).join(', ');

  // ---- values and conditions in words ----

  const valueWords = (value, scope = model.botScope) => {
    if (value === undefined) return '';
    if (Array.isArray(value)) return value.map((v) => valueWords(v, scope)).join(', ');
    if (!isObject(value)) return typeof value === 'string' ? (value === '' ? 'empty' : `"${esc(value)}"`) : value === null ? 'nothing' : esc(value);
    if (typeof value.ref === 'string') return code(value.ref);
    if (model.isSensitive(value, scope)) return HIDDEN;
    if (isObject(value.expr)) return value.expr.intent ? `"${noDot(esc(value.expr.intent))}"` : code(value.expr.text);
    return Object.entries(value).map(([k, v]) => `${esc(k)}: ${valueWords(v, scope)}`).join(', ');
  };
  const conditionWords = (c, scope, inner = false) => {
    if (!isObject(c)) return 'a condition that is not given';
    for (const [key, word] of [['all', ' and '], ['any', ', or ']]) {
      if (Array.isArray(c[key])) { const t = c[key].map((x) => conditionWords(x, scope, true)).join(word); return inner && c[key].length > 1 ? `(${t})` : t; }
    }
    if (c.op) {
      const hide = model.isSensitive(c.left, scope) || model.isSensitive(c.right, scope);
      const side = (v) => (hide && fixedPart(v) !== undefined ? HIDDEN : valueWords(v, scope));
      return join([c.what && `the ${c.what}`, side(c.left), OPERATORS[c.op], ['isEmpty', 'isNotEmpty', 'exists', 'notExists'].includes(c.op) ? '' : side(c.right)], ' ');
    }
    if (c.intent) return small(noDot(esc(c.intent)));
    if (!isObject(c.expr)) return 'a condition that is not given';
    if (c.expr.intent) return small(noDot(esc(c.expr.intent)));
    return model.isSensitive({ expr: c.expr }, scope) ? HIDDEN : code(c.expr.text);
  };

  // ---- the flows as an outline ----

  const openAbout = new Map();
  for (const [q] of objects(doc.questions)) if (isOpen(q)) for (const id of list(q.about)) openAbout.set(id, [...(openAbout.get(id) || []), q.id || 'without an id']);
  const by = (agreed) => `Agreed${list(agreed.questions).length ? ` (${agreed.questions.map(esc).join(', ')})` : ''}`;
  const ACTION_WORDS = { sequence: 'A group of steps', if: 'A decision', switch: 'A choice by value', forEach: 'Goes through a list', while: 'Repeats', break: 'Leaves the loop', continue: 'Goes on with the next item',
    parallel: 'Branches that run together', try: 'Steps with error handling', retry: 'Steps that are repeated until they succeed', manual: 'Work done by a person', throw: 'Raises an error', code: 'Runs code', opaque: 'A step that could not be converted' };
  const stepWords = (s) => {
    if (s.intent) return sentence(esc(s.intent));
    if (s.kind === 'call' && typeof s.flow === 'string') return `Runs the flow ${esc(s.flow)}.`;
    if (s.impl?.action) return sentence(join([code(s.impl.action), esc(s.impl.target?.label || s.impl.target?.describe || '')], ' '));
    return `${ACTION_WORDS[s.kind] || esc(s.name || s.id || 'A step that is not described')}.`;
  };

  const numbers = new Map(); // step id -> its number in words
  const outline = (flow, title) => {
    const lines = [];
    const line = (depth, text) => lines.push(`${'  '.repeat(depth)}- ${text}`);
    // numbering: { prefix, next } gives each step its number; null for steps of an agreed change.
    const steps = (value, depth, numbering) => { for (const [s] of objects(value)) step(s, depth, numbering); };
    const branch = (words, value, depth, numbering) => {
      line(depth, `${words}:`);
      if (objects(value).length) steps(value, depth + 1, numbering); else line(depth + 1, 'nothing is done');
    };
    // "If ..." with what was agreed instead, when that differs.
    const decision = (node, first, scope) => {
      const today = `if ${conditionWords(node.condition, scope)}`;
      if (!isObject(node.agreed?.condition)) return first ? `${first}, ${today}` : `I${today.slice(1)}`;
      return `${first ? `${first}, today` : 'Today'}: ${today}. ${by(node.agreed)}: if ${conditionWords(node.agreed.condition, scope)}`;
    };
    const transitions = (node, depth, numbering, scope) => {
      for (const [t] of objects(node.transitions)) {
        const target = t.to === undefined ? 'a step that is not named' : numbers.get(t.to) || code(t.to);
        line(depth, `Goes ${t.from === undefined ? '' : `from ${numbers.get(t.from) || code(t.from)} `}on to ${target}${t.condition ? ` when ${conditionWords(t.condition, scope)}` : ''}${t.intent ? ` (${noDot(esc(t.intent))})` : ''}`);
        steps(t.steps, depth + 1, numbering);
      }
    };
    // The parts inside a step, in the order in which they run.
    const content = (s, depth, numbering, scope) => {
      if (s.entry && Array.isArray(s.entry) && s.entry.length) branch('On entering', s.entry, depth, numbering);
      if (s.then !== undefined || (s.kind === 'if' && s.condition && !list(s.transitions).length)) {
        branch(decision(s, '', scope), s.then, depth, numbering);
        for (const [e] of objects(s.elseIf)) branch(decision(e, 'Otherwise', scope), e.steps, depth, numbering);
      }
      if (list(s.else).length) branch('Otherwise', s.else, depth, numbering);
      const cases = objects(s.cases);
      const hideCases = model.isSensitive(s.on, scope);
      for (const [c] of cases) branch(`When ${valueWords(s.on, scope) || 'the value'} is ${hideCases ? HIDDEN : valueWords(c.value, scope) || esc(c.intent || 'not given')}`, c.steps, depth, numbering);
      if (list(s.default).length) branch('In all other cases', s.default, depth, numbering);
      list(s.branches).forEach((b, i) => branch(`Branch ${i + 1}${b?.intent ? `, ${small(noDot(esc(b.intent)))}` : ''}`, Array.isArray(b) ? b : b?.steps, depth, numbering));
      if (Array.isArray(s.steps)) {
        const loop = s.kind === 'forEach' ? `For each ${s.item ? code(s.item) : 'item'} in ${valueWords(s.in, scope) || 'a list that is not given'}`
          : s.kind === 'while' ? `As long as ${conditionWords(s.condition, scope)}${s.checkAfter ? ' (checked after each pass)' : ''}`
            : s.kind === 'retry' ? join([s.count === undefined ? 'Several attempts' : `Up to ${valueWords(s.count, scope)} attempts`, s.waitMs !== undefined && `waiting ${valueWords(s.waitMs, scope)} ms in between`, s.until && `until ${conditionWords(s.until, scope)}`].filter(Boolean)) : null;
        if (loop) branch(loop, s.steps, depth, numbering); else steps(s.steps, depth, numbering);
      }
      for (const [c] of objects(s.catch)) {
        const words = c.errorKind === 'business' ? 'If a business rule is broken' : c.errorKind === 'system' ? 'If the system fails' : 'If an error occurs';
        branch(`${words}${c.intent ? ` (${noDot(esc(c.intent))})` : ''}`, c.steps, depth, numbering);
      }
      if (list(s.finally).length) branch('In every case, at the end', s.finally, depth, numbering);
      steps(s.nodes, depth, numbering); steps(s.states, depth, numbering);
      if (list(s.exit).length) branch('On leaving', s.exit, depth, numbering);
      transitions(s, depth, numbering, scope);
    };
    const changes = (s, depth, scope) => {
      const a = s.agreed, inside = scopeOf.get(a) || scope;
      const { questions, add, remove, condition, intent, impl, ...rest } = a;
      if (add || remove) return;
      const args = isObject(impl?.args) ? Object.entries(impl.args).map(([k, v]) => {
        const marked = [s, a, impl, impl.args, impl.target, s.impl, s.impl?.target].some((x) => x?.sensitive === true) || model.fillsSensitive(impl.result ?? s.impl?.result, inside);
        return `${esc(k)}: ${marked && typeof v?.ref !== 'string' ? HIDDEN : valueWords(v, inside)}`;
      }) : [];
      const parts = [intent && noDot(esc(intent)), condition && !s.then && `the condition is: ${conditionWords(condition, inside)}`, impl?.action && `the action is ${code(impl.action)}`, ...args,
        rest.flow !== undefined && `the flow is ${valueWords(rest.flow, inside)}`, rest.message !== undefined && `the message is ${valueWords(rest.message, inside)}`,
        rest.count !== undefined && `${valueWords(rest.count, inside)} attempts`, rest.timeoutMs !== undefined && `waits up to ${valueWords(rest.timeoutMs, inside)} ms`].filter(Boolean);
      const { then, ...others } = rest;
      const blocks = Object.values(rest).some((v) => Array.isArray(v) && objects(v).length);
      if (!parts.length && !blocks) { if (!condition) line(depth, `${by(a)}: changed, see the V document`); return; }
      line(depth, `${by(a)}: ${parts.join('; ') || 'these steps instead'}`);
      if (blocks) content(then === undefined ? others : { ...others, then, condition: condition || s.condition }, depth + 1, null, inside);
    };
    const step = (s, depth, numbering) => {
      const scope = scopeOf.get(s) || model.botScope;
      const number = numbering && `${numbering.prefix}${++numbering.next}`;
      if (number && typeof s.id === 'string') numbers.set(s.id, `step ${number}${title ? ` of ${title}` : ''}`);
      const marks = [];
      if (s.kind === 'manual') marks.push(`(done by ${s.by ? esc(s.by) : 'a person'}${list(s.options).length ? `: ${s.options.map(esc).join(', ')}` : ''})`);
      if (s.kind === 'opaque') marks.push(`(not converted${s.reason ? `: ${noDot(esc(s.reason))}` : ''})`);
      if (s.agreed?.add) marks.push(`**${by(s.agreed)}: new step, not in the bot today.**`);
      if (s.agreed?.remove) marks.push(`**${by(s.agreed)}: left out of the new bot.**`);
      const open = [s.id, ...objects(s.elseIf).map(([e]) => e.id)].flatMap((id) => (typeof id === 'string' && openAbout.get(id)) || []);
      if (open.length) marks.push(`*(open question ${[...new Set(open)].map(esc).join(', ')})*`);
      line(depth, join([number && `**${number}**`, stepWords(s), ...marks], ' '));
      if (s.kind === 'call' && s.intent && typeof s.flow === 'string') line(depth + 1, `Runs the flow ${esc(s.flow)}`);
      if (s.kind === 'throw') line(depth + 1, `Stops with ${s.errorKind ? `a ${s.errorKind} error` : 'an error'}${s.message === undefined ? '' : `: ${valueWords(s.message, scope)}`}`);
      const inner = numbering && { prefix: `${number}.`, next: 0 };
      for (const [e] of objects(s.elseIf)) if (number && typeof e.id === 'string') numbers.set(e.id, `step ${number}${title ? ` of ${title}` : ''}`);
      content(s, depth + 1, inner, scope);
      if (isObject(s.agreed)) changes(s, depth + 1, scope);
    };
    content({ ...flow, entry: undefined }, 0, { prefix: '', next: 0 }, scopeOf.get(flow) || model.botScope);
    if (isObject(flow.agreed)) changes(flow, 0, scopeOf.get(flow) || model.botScope);
    return lines;
  };

  const flows = [...model.flows.map(([f]) => f)].sort((a, b) => (b.entry === true) - (a.entry === true));
  const outlineAll = () => flows.map((f, i) => ({ flow: f, lines: outline(f, i === 0 ? '' : esc(f.id || `flow ${i + 1}`)) }));
  outlineAll(); // numbers every step, so that a step can name a later one
  const outlines = outlineAll();

  // An id in words: the number of a step, or what kind of entry it is.
  const entryNames = new Map();
  for (const [section, word] of [['rules', 'rule'], ['exceptions', 'exception'], ['files', 'file'], ['applications', 'application'], ['connections', 'connection'], ['settings', 'setting'], ['credentials', 'credential'],
    ['queues', 'queue'], ['flows', 'flow'], ['triggers', 'start'], ['inputs', 'input'], ['outputs', 'output']]) {
    for (const [e] of objects(doc[section])) for (const id of [e.id, e.name]) if (typeof id === 'string' && !entryNames.has(id)) entryNames.set(id, `${word} ${esc(section === 'applications' ? e.title || id : id)}`);
  }
  const idWords = (id) => numbers.get(id) || entryNames.get(id) || esc(id);
  const idList = (ids) => [...new Set(list(ids).map(idWords))].join(', ');
  const about = (ids) => (list(ids).length ? ` (${idList(ids)})` : '');

  // ---- the sections ----

  const out = [`# ${esc(doc.process?.name || 'V document')}`];
  const section = (title, lines) => { const kept = lines.filter(Boolean); if (kept.length) out.push('', `## ${title}`, '', ...kept); };
  const detail = (...parts) => parts.filter(Boolean).join('. ');

  if (doc.process?.description) out.push('', esc(doc.process.description));
  const sourceNames = new Map(objects(doc.sources).map(([s]) => [s.id, esc(s.file || s.id || s.kind)]));
  const from = doc.process?.source;
  section('Made from', objects(doc.sources).length ? objects(doc.sources).map(([s]) => `- ${join([esc(s.file || s.id || 'a source'), s.kind && `(${esc(s.kind)}${s.version ? `, version ${esc(s.version)}` : ''}${s.date ? `, ${esc(s.date)}` : ''}${s.status ? `, ${s.status}` : ''})`], ' ')}${s.notRead ? `. Not read: ${texts(s.notRead)}` : ''}`)
    : [from && `- ${join([from.package && esc(from.package), from.tool && `(${esc(from.tool)}${from.toolVersion ? ` ${esc(from.toolVersion)}` : ''})`], ' ')}`]);

  const questionLines = (q) => {
    const lines = [`- **${esc(q.id || 'question')}** ${q.group ? `*${esc(q.group)}:* ` : ''}${esc(q.question || 'No text')}${about(q.about)}`];
    for (const [f] of objects(q.found)) lines.push(`  - ${join([sourceNames.get(f.source) || esc(f.source || 'Found'), f.where && esc(f.where)])}: ${esc(f.says || 'nothing')}`);
    if (isObject(q.proposed)) {
      const place = q.proposed.after ? ` after ${idWords(q.proposed.after)}` : q.proposed.around ? ` around ${idList([].concat(q.proposed.around))}` : '';
      const when = q.proposed.condition ? ` If ${conditionWords(q.proposed.condition, scopeOf.get(q.proposed))}.` : '';
      lines.push(`  - Would add${place}: ${stepWords(q.proposed)}${when}`);
    }
    if (list(q.dependsOn).length) lines.push(`  - Depends on ${q.dependsOn.map(esc).join(', ')}`);
    if (list(q.asked).length) lines.push(`  - Already asked: ${texts(q.asked)}`);
    if (q.answer !== undefined) lines.push(`  - **Answer:** ${esc(q.answer)}${q.confirmedBy ? ` (confirmed by ${esc(q.confirmedBy)})` : ''}`);
    if (q.reason) lines.push(`  - ${q.status === 'dropped' ? 'No longer needed' : 'Reason'}: ${esc(q.reason)}`);
    return lines;
  };
  const questions = objects(doc.questions).map(([q]) => q);
  const blocking = questions.filter((q) => isOpen(q) && q.blocks === true), other = questions.filter((q) => isOpen(q) && q.blocks !== true);
  section('Open questions', [...(blocking.length ? ['The new bot cannot be built correctly without these answers:', ' ', ...blocking.flatMap(questionLines)] : []),
    ...(other.length ? [...(blocking.length ? [' ', 'Further questions:', ' '] : []), ...other.flatMap(questionLines)] : [])]);
  section('Answered questions', questions.filter((q) => !isOpen(q)).flatMap(questionLines));

  section('Rules', objects(doc.rules).map(([r]) => `- ${r.id ? `**${esc(r.id)}** ` : ''}${r.sensitive === true ? 'A rule marked sensitive; its text is not shown here.' : esc(r.text || 'No text')}${about(r.steps)}`));

  const run = isObject(doc.run) ? doc.run : {};
  const TRIGGERS = { schedule: 'on a schedule', queue: 'when an item arrives in a queue', manual: 'by a person', api: 'by another program', mail: 'when a mail arrives', file: 'when a file arrives' };
  section('How it runs', [
    ...objects(doc.triggers).map(([t]) => `- Started ${join([TRIGGERS[t.kind], t.days && texts(t.days), t.time && `at ${esc(t.time)}`, t.every && `every ${esc(t.every)}`, t.timeZone && `time zone ${esc(t.timeZone)}`, t.queue && `queue ${esc(t.queue)}`])}${t.note ? `. ${esc(t.note)}` : ''}`),
    run.volume !== undefined && `- Volume: ${esc(run.volume)}`, run.deadline && `- To be finished: ${esc(run.deadline)}`,
    run.attended !== undefined && `- ${run.attended ? 'Runs with a person at the computer' : 'Runs without a person at the computer'}`,
    run.needsDesktop !== undefined && `- ${run.needsDesktop ? 'Needs a signed-in, unlocked desktop' : 'Needs no desktop'}`,
    run.background !== undefined && `- ${run.background ? 'Declared as a background process' : 'Not declared as a background process'}`, run.longRunning === true && '- Can pause and go on later',
    (run.usualItems !== undefined || run.maxItems !== undefined) && `- Items in a run: ${join([run.usualItems !== undefined && `usually ${esc(run.usualItems)}`, run.maxItems !== undefined && `at most ${esc(run.maxItems)}`])}`,
    run.onItemError && `- ${run.onItemError === 'stop' ? 'The first item that fails ends the run' : 'An item that fails does not end the run'}`,
    run.overlap !== undefined && `- ${run.overlap ? 'Runs may overlap' : 'Only one run at a time'}`,
    run.culture && `- Numbers and dates: ${esc(run.culture)}`, run.timeZone && `- Time zone: ${esc(run.timeZone)}`,
    ...['inputs', 'outputs'].flatMap((key) => objects(doc[key]).map(([d]) => `- ${key === 'inputs' ? 'Input' : 'Output'} ${code(d.name || '?')}${d.note ? `: ${esc(d.note)}` : ''}`)),
    ...objects(doc.requirements).map(([r]) => `- Needs: ${esc(r.text || r.kind || '')}`)]);

  section('Applications', [...objects(doc.applications).map(([a]) => `- ${detail(join([esc(a.title || a.id || 'Application'), a.kind && `(${esc(a.kind)})`], ' '), a.url !== undefined && valueWords(a.url), a.path !== undefined && (typeof a.path === 'string' ? code(a.path) : valueWords(a.path)))}`),
    ...objects(doc.connections).map(([c]) => `- ${detail(`Connection ${esc(c.id || '')}${c.connector ? ` (${esc(c.connector)})` : ''}`, c.usedFor && noDot(esc(c.usedFor)), c.from && esc(c.from))}`)]);
  section('Files', objects(doc.files).map(([f]) => {
    const columns = list(f.columns).map((c) => (typeof c === 'string' ? esc(c) : `${esc(c?.name || '')}${c?.sensitive === true ? ' (sensitive)' : ''}`));
    return `- ${detail(join([`**${esc(f.id || 'file')}**`, f.path !== undefined && (typeof f.path === 'string' ? code(f.path) : valueWords(f.path)), list(f.role).length && `(${f.role.join(', ')})`].filter(Boolean), ' '), f.location && { pc: 'On the computer of the bot', share: 'On a network share', library: 'In a document library' }[f.location], f.sheet && `Sheet ${esc(f.sheet)}`, f.table && `Table ${esc(f.table)}`, columns.length && `Columns: ${columns.join(', ')}`)}`;
  }));
  section('Settings', objects(doc.settings).map(([s]) => {
    const show = (v) => (s.sensitive === true ? HIDDEN : valueWords(v));
    const values = [s.value !== undefined && show(s.value), ...objects(s.values).map(([v]) => `${esc(v.environment || 'other')}: ${v.value === undefined ? esc(v.from || 'not given') : show(v.value)}`)].filter(Boolean);
    return `- ${detail(`${code(s.name || s.id || '?')}${values.length ? ` = ${values.join('; ')}` : ''}`, s.usedFor && noDot(esc(s.usedFor)), s.from && `From ${esc(s.from)}`, s.note && noDot(esc(s.note)))}`;
  }));
  section('Credentials', objects(doc.credentials).map(([c]) => `- ${detail(`**${esc(c.name || c.id || 'A credential without a name')}**${c.kind ? ` (${esc(c.kind)})` : ''}`, c.usedFor && noDot(esc(c.usedFor)), c.from && noDot(esc(c.from)), c.note && noDot(esc(c.note)))}`));

  if (outlines.length) {
    out.push('', '## Steps');
    for (const { flow, lines } of outlines) {
      if (outlines.length > 1) out.push('', `### ${esc(flow.id || 'Flow')}${flow.entry ? ' (the bot starts here)' : ''}`);
      out.push('', ...(lines.length ? lines : ['No steps.']));
    }
  }

  const agreedEntries = Object.entries(doc).filter(([key, list_]) => Array.isArray(list_) && !['flows', 'questions'].includes(key)).flatMap(([key, entries]) => objects(entries).filter(([e]) => isObject(e.agreed)).map(([e]) => {
    const hide = e.sensitive === true || e.agreed.sensitive === true;
    const fields = Object.entries(e.agreed).filter(([k]) => !['questions', 'add', 'remove', 'trace'].includes(k)).map(([k, v]) => `${esc(k)}: ${hide ? HIDDEN : typeof v === 'string' ? esc(v) : Array.isArray(v) && v.every((x) => typeof x === 'string') ? texts(v) : valueWords(v)}`);
    const what = e.agreed.add === true ? 'new' : e.agreed.remove === true ? 'left out of the new bot' : '';
    return `- ${esc(key)}, ${esc(e.name || e.id || e.case || e.kind || 'entry')}: ${by(e.agreed)}: ${[what, ...fields].filter(Boolean).join(', ')}`;
  }));
  section('Agreed changes outside the steps', agreedEntries);
  section('Exceptions', objects(doc.exceptions).map(([e]) => `- ${e.kind ? `*${e.kind === 'business' ? 'Business' : 'System'}:* ` : ''}${sentence(esc(e.case || 'Not described'))} ${e.action ? esc(e.action) : 'What is done is not described.'}${about(e.steps)}`));
  const scope = isObject(doc.scope) ? doc.scope : {};
  section('Scope', [['in', 'Done by the bot'], ['out', 'Not done by the bot'], ['manual', 'Done by a person']].flatMap(([k, words]) => (list(scope[k]).length ? [`- ${words}:`, ...scope[k].map((t) => `  - ${esc(t)}`)] : [])));
  section('Observations', objects(doc.observations).map(([o]) => `- ${esc(o.text || 'No text')}${o.inferred === true ? ' *(inferred)*' : ''}${about(o.about)}`));
  return `${out.map((l) => l.trimEnd()).join('\n')}\n`;
}

function isOpen(q) { return q.status === 'open' || (q.status === undefined && q.answer === undefined); }

function main(argv) {
  const usage = 'Usage: node summarize-v.js <file.v.json> [--out file.v.md]';
  const inputs = [];
  let out;
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--out') { out = argv[++i]; if (out === undefined) throw new InputError(usage); } else if (argv[i].startsWith('--')) throw new InputError(`Unknown option ${argv[i]}\n${usage}`);
    else inputs.push(argv[i]);
  }
  if (inputs.length !== 1) throw new InputError(usage);
  if (out && path.resolve(out) === path.resolve(inputs[0])) throw new InputError('--out must not be the V document itself.');
  const text = readDocument(inputs[0]);
  const broken = validateText(text).errors.filter((e) => e.rule === 'not-json' || e.rule === 'shape');
  if (broken.length) {
    process.stderr.write(`${broken.map((e) => formatFinding('ERROR', e)).join('\n')}\nNo summary is written until these are corrected.\n`);
    return 1;
  }
  const summary = summarize(JSON.parse(text.replace(/^\ufeff/, '')));
  if (out) fs.writeFileSync(out, summary); else process.stdout.write(summary);
  return 0;
}

if (require.main === module) runCommand(main);

module.exports = { summarize };
