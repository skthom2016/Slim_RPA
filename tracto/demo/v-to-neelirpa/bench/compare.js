// Compares what a run left behind with <bot>/expected.<set>.json: report rows, mails and folders.
// What a web form received is seen only through the report column that holds the form's reply.
'use strict';
const fs = require('fs'), path = require('path');

const same = v => JSON.stringify(v);
// Order does not count: every expected item has to be matched by exactly one actual item.
function match(kind, expected, actual, fits, problems) {
  const left = [...actual];
  for (const e of expected) {
    const i = left.findIndex(a => fits(e, a));
    if (i < 0) problems.push(`${kind} missing: ${same(e)}`);
    else left.splice(i, 1);
  }
  for (const a of left) problems.push(`${kind} not expected: ${same(a)}`);
}

// An expected value is a text, or {"matches": "<regular expression>"}.
const valueFits = (v, got) => v && v.matches !== undefined ? new RegExp(v.matches).test(got) : got === String(v);
const rowFits = (e, a) => Object.entries(e).every(([k, v]) => valueFits(v, String(a[k] ?? '')));
const mailFits = (e, a) => a.to.join(', ') === e.to && a.subject === e.subject && (e.bodyContains || []).every(t => a.body.includes(t));

function dirs(root, rel = '') {
  if (!fs.existsSync(path.join(root, rel))) return [];
  return fs.readdirSync(path.join(root, rel), { withFileTypes: true }).filter(d => d.isDirectory())
    .flatMap(d => { const p = rel ? `${rel}/${d.name}` : d.name; return [p, ...dirs(root, p)]; });
}

// readRows(file, sheet) returns the data rows of a workbook as objects.
async function compare({ expected, second, source, work, mailFolder, report, readRows }) {
  const want = k => second ? [...expected[k], ...expected.secondRun[k]] : expected[k];
  const problems = [];
  const before = await readRows(path.join(source, report.file), report.sheet);
  const after = await readRows(path.join(work, report.file), report.sheet);
  for (let i = 0; i < before.length; i++)
    if (same(before[i]) !== same(after[i])) problems.push(`report row that existed was changed: ${same(before[i])}`);
  match('report row', want('report'), after.slice(before.length), rowFits, problems);

  const mails = fs.existsSync(mailFolder) ? fs.readdirSync(mailFolder).sort().map(f => JSON.parse(fs.readFileSync(path.join(mailFolder, f), 'utf8'))) : [];
  match('mail', want('mails'), mails, mailFits, problems);

  const had = new Set(dirs(source));
  // A new folder that only holds an expected one is part of creating it.
  const parent = d => !want('folders').includes(d) && want('folders').some(f => f.startsWith(d + '/'));
  match('folder', want('folders'), dirs(work).filter(d => !had.has(d) && !parent(d)), (e, a) => e === a, problems);
  return { problems, rows: after.length - before.length, mails: mails.length };
}

module.exports = { compare };
