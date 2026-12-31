// Compares what a run left behind with expected.<set>.json. Nothing is sent or changed.
// node check.js <sample|edges> <folder that holds Reports> <mail folder> [second] [--redirect <test mailbox>]
// The mail folder holds one .eml file or one .json file { "to": ["..."], "subject": "...", "body": "..." } per message.
'use strict';
const fs = require('fs'), os = require('os'), path = require('path'), zlib = require('zlib');
const BENCH = path.join(__dirname, '../../v-to-neelirpa/bench');
const { compare } = require(path.join(BENCH, 'compare.js'));
const { message } = require(path.join(BENCH, 'mail-catcher.js'));

const entities = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: ' ' };
const decode = s => s.replace(/&(#x[0-9a-f]+|#\d+|\w+);/gi, (all, e) =>
  e[0] === '#' ? String.fromCodePoint(/^#x/i.test(e) ? parseInt(e.slice(2), 16) : Number(e.slice(1))) : entities[e.toLowerCase()] ?? all);

// The files of a zip as { name: text }.
function unzip(file) {
  const b = fs.readFileSync(file), out = {};
  let end = b.length - 22;
  while (end >= 0 && b.readUInt32LE(end) !== 0x06054b50) end--;
  if (end < 0) throw new Error(`${file} is not an .xlsx file`);
  for (let i = 0, p = b.readUInt32LE(end + 16); i < b.readUInt16LE(end + 10); i++) {
    const size = b.readUInt32LE(p + 20), n = b.readUInt16LE(p + 28), at = b.readUInt32LE(p + 42);
    const start = at + 30 + b.readUInt16LE(at + 26) + b.readUInt16LE(at + 28), raw = b.subarray(start, start + size);
    out[b.toString('utf8', p + 46, p + 46 + n)] = (b.readUInt16LE(p + 10) ? zlib.inflateRawSync(raw) : raw).toString('utf8');
    p += 46 + n + b.readUInt16LE(p + 30) + b.readUInt16LE(p + 32);
  }
  return out;
}

const attr = (tag, name) => decode((new RegExp(`(?:^|\\s)${name}="([^"]*)"`).exec(tag) || [])[1] || '');
const texts = xml => [...xml.replace(/<rPh[\s\S]*?<\/rPh>/g, '').matchAll(/<t(?:\s[^>]*)?>([\s\S]*?)<\/t>/g)].map(m => decode(m[1])).join('');

// The rows below the header as objects. A number cell is marked, because the report must hold text only.
function readRows(file, sheet) {
  const z = unzip(file);
  const tag = [...z['xl/workbook.xml'].matchAll(/<sheet\s([^>]*)>/g)].map(m => m[1]).find(t => attr(t, 'name') === sheet);
  if (!tag) throw new Error(`${file} has no sheet ${sheet}`);
  const rel = [...z['xl/_rels/workbook.xml.rels'].matchAll(/<Relationship\s([^>]*)>/g)].map(m => m[1]).find(t => attr(t, 'Id') === attr(tag, 'r:id'));
  const target = attr(rel, 'Target'), xml = z[target[0] === '/' ? target.slice(1) : `xl/${target}`];
  const shared = [...(z['xl/sharedStrings.xml'] || '').matchAll(/<si>([\s\S]*?)<\/si>/g)].map(m => texts(m[1]));
  const rows = [...xml.matchAll(/<row[^>]*?(?:\/>|>([\s\S]*?)<\/row>)/g)].map(r => Object.fromEntries(
    [...(r[1] || '').matchAll(/<c\s([^>]*?)(?:\/>|>([\s\S]*?)<\/c>)/g)].map(([, t, body = '']) => {
      const v = (/<v[^>]*>([\s\S]*?)<\/v>/.exec(body) || [])[1], kind = attr(t, 't');
      const value = kind === 's' ? shared[Number(v)] : kind === 'inlineStr' ? texts(body) : v === undefined ? '' : kind === 'str' ? decode(v) : `${v} (${!kind || kind === 'n' ? 'number' : kind} cell)`;
      return [attr(t, 'r').replace(/\d+/, ''), value];
    })));
  const head = Object.entries(rows.shift() || {});
  return rows.map(r => Object.fromEntries(head.map(([col, name]) => [name, r[col] ?? '']))).filter(r => Object.values(r).some(v => v !== ''));
}

// The connectors send HTML, in which several spaces are shown as one.
const oneSpace = s => s.replace(/\s+/g, ' ').trim();
const plain = s => oneSpace(decode(/<[a-z!\/][^>]*>/i.test(s) ? s.replace(/<(style|head)[\s\S]*?<\/\1>/gi, '').replace(/<br\s*\/?>|<\/(p|div)>/gi, ' ').replace(/<[^>]+>/g, '') : s));

function readMails(folder, redirect) {
  const [box, domain] = (redirect || '').toLowerCase().split('@');
  const original = a => {   // test+manager.a@domain was meant for manager.a@example.com
    const [local, d] = a.toLowerCase().split('@');
    return redirect && d === domain && local.startsWith(box + '+') ? `${local.slice(box.length + 1)}@example.com` : a;
  };
  return fs.readdirSync(folder).sort().filter(f => /\.(json|eml)$/i.test(f)).map(f => {
    const file = path.join(folder, f);
    let m;
    if (/\.eml$/i.test(f)) {
      const p = message('', [], fs.readFileSync(file, 'latin1'));
      m = { to: p.headerTo.match(/[^\s<>",;]+@[^\s<>",;]+/g) || [], subject: p.subject, body: p.body };
    } else m = JSON.parse(fs.readFileSync(file, 'utf8'));
    return { to: m.to.map(original), subject: m.subject, body: plain(m.body) };
  });
}

async function main(args) {
  const r = args.indexOf('--redirect'), redirect = r < 0 ? '' : args.splice(r, 2)[1];
  const [set, work, mailFolder, which] = args;
  if (!['sample', 'edges'].includes(set) || !work || !mailFolder || (which && which !== 'second') || (r >= 0 && !/^[^@+]+@[^@]+$/.test(redirect || ''))) {
    console.error('Usage: node check.js <sample|edges> <folder that holds Reports> <mail folder> [second] [--redirect <test mailbox>]');
    process.exitCode = 2; return;
  }
  for (const f of [path.join(work, 'Reports/ExpenseReport.xlsx'), mailFolder]) if (!fs.existsSync(f)) throw new Error(`Not found: ${f}`);
  const expected = JSON.parse(fs.readFileSync(path.join(__dirname, `expected.${set}.json`), 'utf8'));
  for (const e of [...expected.mails, ...expected.secondRun.mails]) e.bodyContains = e.bodyContains.map(oneSpace);
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'mails-'));
  try {
    readMails(mailFolder, redirect).forEach((m, i) => fs.writeFileSync(path.join(temp, `${String(i).padStart(4, '0')}.json`), JSON.stringify(m)));
    const { problems, rows, mails } = await compare({ expected, second: which === 'second', source: path.join(__dirname, 'data', set), work,
      mailFolder: temp, report: { file: 'Reports/ExpenseReport.xlsx', sheet: 'Sheet1' }, readRows });
    console.log(problems.length ? problems.join('\n') : 'Same as expected.');
    console.log(`${rows} report rows added, ${mails} mails, ${problems.length} differences`);
    process.exitCode = problems.length ? 1 : 0;
  } finally { fs.rmSync(temp, { recursive: true, force: true }); }
}

main(process.argv.slice(2)).catch(e => { console.error(e.message); process.exitCode = 2; });
