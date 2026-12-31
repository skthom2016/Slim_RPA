// Test copies of the EmployeeOnboarding data and the comparison of a run with expected.<set>.json. Needs Node 18+.
// node check.js reset <sample|edges> [target folder]             fresh copy; the flow input RootFolder is this folder
// node check.js compare <sample|edges> [second] [target folder]  report rows, folders and log against the expected ones
'use strict';
const fs = require('fs'), os = require('os'), path = require('path'), zlib = require('zlib');
const { compare } = require('../../v-to-neelirpa/bench/compare');

const REPORT = { file: 'Reports/OnboardingReport.xlsx', sheet: 'Sheet1' };
const LOG = 'Reports/onboarding-log.txt';
const MARK = '.test-copy';
const fail = msg => { console.error(msg); process.exit(1); };

// The files of a zip archive, by name.
function unzip(file) {
  const b = fs.readFileSync(file), out = {};
  let end = b.length - 22;
  while (end >= 0 && b.readUInt32LE(end) !== 0x06054b50) end--;
  if (end < 0) throw new Error(`${file} is not an .xlsx file`);
  for (let i = 0, p = b.readUInt32LE(end + 16); i < b.readUInt16LE(end + 10); i++) {
    const method = b.readUInt16LE(p + 10), size = b.readUInt32LE(p + 20), n = b.readUInt16LE(p + 28), at = b.readUInt32LE(p + 42);
    const start = at + 30 + b.readUInt16LE(at + 26) + b.readUInt16LE(at + 28), data = b.subarray(start, start + size);
    out[b.toString('utf8', p + 46, p + 46 + n)] = (method === 8 ? zlib.inflateRawSync(data) : data).toString('utf8');
    p += 46 + n + b.readUInt16LE(p + 30) + b.readUInt16LE(p + 32);
  }
  return out;
}

const text = s => s.replace(/&#x([0-9a-f]+);/gi, (_, h) => String.fromCodePoint(parseInt(h, 16))).replace(/&#(\d+);/g, (_, d) => String.fromCodePoint(+d))
  .replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&apos;/g, "'").replace(/&amp;/g, '&');
const tags = (xml, name) => [...xml.matchAll(new RegExp(`<(?:\\w+:)?${name}(\\s[^>]*?)?(?:/>|>([\\s\\S]*?)</(?:\\w+:)?${name}>)`, 'g'))].map(m => ({ attrs: m[1] || '', body: m[2] || '' }));
const attr = (t, name) => text((t.attrs.match(new RegExp(`(?:^|\\s)${name}="([^"]*)"`)) || [])[1] || '');
const joined = xml => tags(xml, 't').map(t => text(t.body)).join('');

// The rows below the header as objects by column name; empty rows are left out.
function readRows(file, sheet) {
  const z = unzip(file), shared = tags(z['xl/sharedStrings.xml'] || '', 'si').map(s => joined(s.body));
  const entry = tags(z['xl/workbook.xml'], 'sheet').find(s => attr(s, 'name') === sheet);
  if (!entry) throw new Error(`${file} has no sheet ${sheet}`);
  const target = attr(tags(z['xl/_rels/workbook.xml.rels'], 'Relationship').find(r => attr(r, 'Id') === attr(entry, 'r:id')), 'Target');
  const rows = tags(z[target.startsWith('/') ? target.slice(1) : `xl/${target}`], 'row').map(r => Object.fromEntries(tags(r.body, 'c').map(c => {
    const type = attr(c, 't'), v = text((tags(c.body, 'v')[0] || { body: '' }).body);
    return [attr(c, 'r').replace(/\d+/, ''), type === 'inlineStr' ? joined(c.body) : type === 's' ? shared[+v] : v];
  })));
  const [head = {}, ...rest] = rows;
  return rest.filter(r => Object.values(r).some(v => v !== '')).map(r => Object.fromEntries(Object.entries(head).map(([col, name]) => [name, r[col] ?? ''])));
}

function reset(source, work) {
  if (fs.existsSync(work) && fs.readdirSync(work).length && !fs.existsSync(path.join(work, MARK)))
    fail(`${work} is not empty and was not made by this script; nothing was changed`);
  fs.rmSync(work, { recursive: true, force: true });
  fs.cpSync(source, work, { recursive: true });
  fs.writeFileSync(path.join(work, MARK), '');
  console.log(`Fresh copy in ${work}`);
}

async function check(set, second, source, work) {
  const expected = JSON.parse(fs.readFileSync(path.join(__dirname, `expected.${set}.json`), 'utf8'));
  const { problems, rows } = await compare({ expected, second, source, work, mailFolder: path.join(work, 'no-mails'), report: REPORT, readRows });
  const file = path.join(work, LOG);
  const got = fs.existsSync(file) ? fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '').split(/\r?\n/).filter(Boolean) : [];
  const want = (second ? [...expected.log, ...expected.secondRun.log] : expected.log)
    .map(l => l.replace('{root}', () => work));
  for (let i = 0; i < Math.max(got.length, want.length); i++) {
    // A name with two spaces inside may be read from the page with one.
    if ((got[i] ?? '').replace(/ {2,}/g, ' ') !== (want[i] ?? '').replace(/ {2,}/g, ' ')) problems.push(`log line ${i + 1}: expected ${JSON.stringify(want[i])}, found ${JSON.stringify(got[i])}`);
  }
  console.log(problems.length ? problems.join('\n') : 'Same as expected.');
  console.log(`${rows} report rows added, ${got.length} log lines, ${problems.length} differences`);
  process.exitCode = problems.length ? 1 : 0;
}

const [cmd, set, ...rest] = process.argv.slice(2);
const second = rest[0] === 'second' && !!rest.shift();
const source = path.join(__dirname, 'data', String(set));
const work = path.resolve(rest[0] || path.join(os.homedir(), 'PowerPlatformTest', 'employee-onboarding'));
if (!['reset', 'compare'].includes(cmd) || !['sample', 'edges'].includes(set)) fail('Usage: node check.js reset <sample|edges> [target folder] | compare <sample|edges> [second] [target folder]');
if (cmd === 'reset') reset(source, work); else check(set, second, source, work).catch(e => fail(e.message));
