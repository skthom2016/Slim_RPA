const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const zlib = require('zlib');
const { main, mask, parseTable, checkZip, statements, locate, decode } = require('./power-platform');

const URL_ = 'https://org0000test.crm.dynamics.com/';
const ORG = '11111111-1111-4111-8111-111111111111';
const ENV = '22222222-2222-4222-8222-222222222222';
const CLOUD = 'aaaaaaaa-0000-4000-8000-000000000001';
const DESK = 'aaaaaaaa-0000-4000-8000-000000000002';
const OTHER = 'bbbbbbbb-0000-4000-8000-000000000009';
const BINARY = 'cccccccc-0000-4000-8000-000000000003';

// --- a zip and a table, as pac would make them ---

function makeZip(files) {
  const parts = [];
  const directory = [];
  let at = 0;
  Object.entries(files).forEach(([name, text], i) => {
    const data = i % 2 ? Buffer.from(text) : zlib.deflateRawSync(Buffer.from(text));
    const head = Buffer.alloc(30);
    head.writeUInt32LE(0x04034b50, 0); head.writeUInt16LE(i % 2 ? 0 : 8, 8);
    head.writeUInt32LE(data.length, 18); head.writeUInt16LE(Buffer.byteLength(name), 26);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50, 0); entry.writeUInt16LE(i % 2 ? 0 : 8, 10);
    entry.writeUInt32LE(data.length, 20); entry.writeUInt16LE(Buffer.byteLength(name), 28); entry.writeUInt32LE(at, 42);
    parts.push(head, Buffer.from(name), data);
    directory.push(entry, Buffer.from(name));
    at += 30 + Buffer.byteLength(name) + data.length;
  });
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(Object.keys(files).length, 10); end.writeUInt32LE(at, 16);
  return Buffer.concat([...parts, ...directory, end]);
}

function table(rows, columns) {
  const head = 'Connected as some.person@example.com\r\nConnected to... Test Environment\r\n\r\n';
  if (!rows.length) return head;
  const width = (c) => Math.max(c.length, ...rows.map((r) => String(r[c] ?? '').length));
  const line = (get) => columns.map((c) => String(get(c) ?? '').padEnd(width(c))).join(' ').trimEnd();
  return `${head}${line((c) => c)}\r\n${rows.map((r) => line((c) => r[c])).join('\r\n')}\r\n\r\n`;
}

const solution = () => ({
  uniqueName: 'SomeBot', displayName: 'Some Bot', version: '1.0.0.1',
  publisher: { uniqueName: 'VExport', displayName: 'V Export', prefix: 'vexp', optionValuePrefix: 72100 },
  flows: [
    { key: 'main', type: 'cloud', name: 'Some Bot', id: CLOUD, file: 'flows/main.cloud.json' },
    { key: 'desk', type: 'desktop', name: 'Some Bot Desktop', id: DESK, file: 'flows/desk.robin',
      inputs: [{ name: 'Folder', type: 'text' }, { name: 'Count', type: 'number' }, { name: 'Pin', type: 'text', sensitive: true }],
      outputs: [{ name: 'Result', type: 'text' }, { name: 'Token', type: 'text', sensitive: true }], sensitiveVariables: ['Password'] },
  ],
});

function zipFiles(s, { flows = s.flows.map((f) => f.id), more = {}, references = [], binaryOf = DESK } = {}) {
  return {
    'solution.xml': `<ImportExportXml><SolutionManifest><UniqueName>${s.uniqueName}</UniqueName><Version>${s.version}</Version><Managed>0</Managed><RootComponents>${flows.map((id) => `<RootComponent type="29" id="{${id}}" behavior="0" />`).join('')}</RootComponents></SolutionManifest></ImportExportXml>`,
    'customizations.xml': `<ImportExportXml><Entities /><Workflows>${flows.map((id) => `<Workflow WorkflowId="{${id}}" Name="x"></Workflow>`).join('')}</Workflows>${references.map((r) => `<connectionreference connectionreferencelogicalname="${r}"/>`).join('')}</ImportExportXml>`,
    '[Content_Types].xml': '<Types/>',
    ...Object.fromEntries(flows.map((id) => [`Workflows/x-${id.toUpperCase()}.json`, '{}'])),
    [`desktopflowbinaries/${BINARY}/desktopflowbinary.xml`]: `<desktopflowbinary><process><workflowid>${binaryOf}</workflowid></process></desktopflowbinary>`,
    [`desktopflowbinaries/${BINARY}/data/a.json`]: '{}',
    ...more,
  };
}

// --- a made-up environment behind a fake pac ---

function world(t, change = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'pp-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const folder = path.join(root, 'some bot-solution');
  fs.mkdirSync(path.join(folder, 'flows'), { recursive: true });
  fs.mkdirSync(path.join(folder, 'src', 'Other'), { recursive: true });
  fs.writeFileSync(path.join(folder, 'src', 'Other', 'Solution.xml'), '<x/>');
  fs.writeFileSync(path.join(folder, 'solution.json'), JSON.stringify(change.solution || solution()));
  fs.writeFileSync(path.join(folder, 'flows', 'main.cloud.json'), JSON.stringify({
    triggers: { Start: { type: 'Recurrence' } },
    actions: { Main: { type: 'Scope', actions: { Get_rows: { type: 'OpenApiConnection', description: 'main-4: read the rows' } } } },
  }));
  const w = {
    folder, out: [], calls: [], opened: [], org: ORG, type: 'Developer', signedIn: true, importError: null,
    flows: [{ workflowid: OTHER, name: 'Flow of a colleague', category: 'Modern Flow', statecode: 'Activated', modifiedon: '6/30/2026 7:20 PM', versionnumber: '100' }],
    solutions: [{ solutionid: OTHER, uniquename: 'Default', version: '1.0', ismanaged: 'False' }],
    runs: [], references: [], zip: (s) => zipFiles(s), onImport() {}, ...change,
  };
  const pick = (rows, xml) => {
    const columns = [...xml.matchAll(/<attribute name="(\w+)"/g)].map((m) => m[1]).reverse();
    let r = rows;
    const ids = [...xml.matchAll(/attribute="(workflowid|uniquename|name|flowrunid)" operator="(?:in|eq)"(?: value="([^"]*)"|>(.*?)<\/condition>)/g)];
    if (!/entity name="flowrun"/.test(xml)) for (const [, a, one, many] of ids) {
      const wanted = one !== undefined ? [one] : [...many.matchAll(/<value>([^<]*)/g)].map((m) => m[1]);
      r = r.filter((x) => wanted.some((v) => v.toLowerCase() === String(x[a]).toLowerCase()));
    }
    if (/attribute="createdon"/.test(xml)) r = r.filter((x) => x.isNew);
    return table(r, columns);
  };
  w.deps = {
    pacPath: 'pac', print: (l) => w.out.push(l), now: () => new Date('2027-01-05T10:00:00Z'), sleep: async () => {},
    logRoot: path.join(root, 'logs'), probe: () => ({ store: true, storeVersion: '11.1', edition: 'Core', build: '1' }),
    open: (u) => { w.opened.push(u); w.onOpen?.(u); },
    pac(args) {
      w.calls.push(args.join(' '));
      const ok = (text) => ({ code: 0, text });
      const [a, b] = args;
      if (a === 'help') return ok('Microsoft PowerPlatform CLI\r\nVersion: 2.9.3+abc\r\n');
      if (a === 'auth') { w.signedIn = true; return ok(''); }
      if (!w.signedIn) return { code: 0, text: 'Error: AADSTS700082: The refresh token has expired due to inactivity. some.person@example.com' };
      assert.ok(a === 'solution' && b === 'pack' ? true : args.includes('--environment'), `no --environment: ${args}`);
      if (b === 'who') return ok(`Connected as some.person@example.com\r\nOrganization Information\r\n  Org ID:         ${w.org}\r\n  Friendly Name:  Test Environment\r\n  Org URL:        ${URL_}\r\n  User Email:     some.person@example.com\r\n  Environment ID: ${ENV}\r\n`);
      if (a === 'admin') return ok(`Active Environment Environment Id Environment Url Type Organization Id\r\n       Production test ${ENV} ${URL_} ${w.type} ${w.org}\r\n`);
      if (b === 'pack') {
        fs.writeFileSync(args[args.indexOf('--zipfile') + 1], makeZip(w.zip(JSON.parse(fs.readFileSync(path.join(folder, 'solution.json'), 'utf8')))));
        return ok('Packed Solution.');
      }
      if (b === 'import') {
        if (w.importError) return { code: 1, text: w.importError };
        const s = JSON.parse(fs.readFileSync(path.join(folder, 'solution.json'), 'utf8'));
        for (const f of s.flows) {
          w.flows = w.flows.filter((x) => x.workflowid !== f.id);
          w.flows.push({ workflowid: f.id, name: f.name, category: 'x', statecode: 'Activated', modifiedon: '1/5/2027', versionnumber: String(w.calls.length) });
        }
        if (!w.solutions.some((x) => x.uniquename === s.uniqueName)) w.solutions.push({ solutionid: CLOUD, uniquename: s.uniqueName, version: s.version, ismanaged: 'False' });
        w.onImport();
        return ok('Solution Imported successfully.');
      }
      if (b === 'fetch') {
        const xml = fs.readFileSync(args[args.indexOf('--xmlFile') + 1], 'utf8');
        assert.doesNotMatch(xml, /\btop=/, 'the server refuses top together with the paging pac adds');
        const entity = /entity name="(\w+)"/.exec(xml)[1];
        if (entity === 'flowrun' && /errormessage/.test(xml)) return ok(`Connected as x@example.com\r\nConnected to... T\r\n\r\nerrormessage flowrunid\r\nFirst line\r\nsecond line of some.person@example.com ${OTHER}\r\n`);
        return ok(pick({ workflow: w.flows, solution: w.solutions, flowrun: w.runs, connectionreference: w.references }[entity] || [], xml));
      }
      throw new Error(`unexpected pac ${args}`);
    },
  };
  w.run = async (...argv) => { w.out.length = 0; const code = await main(argv, w.deps); return { code, text: w.out.join('\n') }; };
  w.state = () => JSON.parse(fs.readFileSync(path.join(folder, 'power-platform.json'), 'utf8'));
  w.did = (what) => w.calls.some((c) => c.startsWith(what));
  w.ready = async () => {
    assert.strictEqual((await w.run('prepare', folder, '--environment', URL_)).code, 0, w.out.join('\n'));
    assert.strictEqual((await w.run('confirm', folder, '--environment-id', ENV)).code, 0, w.out.join('\n'));
  };
  w.pushed = async () => { await w.ready(); const r = await w.run('push', folder); assert.strictEqual(r.code, 0, r.text); };
  return w;
}

test('from prepare to a second push', async (t) => {
  const w = world(t);
  const p = await w.run('prepare', w.folder, '--environment', URL_);
  assert.strictEqual(p.code, 0, p.text);
  assert.match(p.text, new RegExp(`${ENV}[\\s\\S]*${ORG}[\\s\\S]*Developer`));
  assert.strictEqual((await w.run('confirm', w.folder, '--environment-id', ENV)).code, 0);
  const first = await w.run('push', w.folder);
  assert.strictEqual(first.code, 0, first.text);
  assert.match(first.text, /desk \(desktop\).*Activated[\s\S]*Unchanged: the 1 other flows/);
  assert.ok(fs.existsSync(path.join(w.folder, 'out', 'SomeBot_1.0.0.1.zip')));
  assert.strictEqual((await w.run('push', w.folder)).code, 0);
  assert.strictEqual((await w.run('status', w.folder)).code, 0);
  assert.strictEqual((await w.run('prepare', w.folder, '--environment', URL_)).code, 0, 'own solution is no clash');
  assert.strictEqual((await w.run('push', w.folder)).code, 0, 'the confirmation stays');
  assert.ok(!w.calls.some((c) => /publish|delete|env list|--password/.test(c)));
});

test('no account name is printed or stored', async (t) => {
  const w = world(t);
  await w.pushed();
  await w.run('signin', '--environment', URL_);
  assert.match(w.out.join('\n'), /so\*\*\*@example\.com/);
  w.importError = 'Error: some.person@example.com may not do this';
  const r = await w.run('push', w.folder);
  assert.strictEqual(r.code, 1);
  assert.match(r.text, /The import failed[\s\S]*may not do this/);
  assert.ok(!/some\.person/.test(r.text + fs.readFileSync(path.join(w.folder, 'power-platform.json'), 'utf8')));
  assert.strictEqual(mask('ab@x.com'), 'a***@x.com');
});

test('nothing is pushed or run before the developer confirmed', async (t) => {
  const w = world(t);
  assert.match((await w.run('push', w.folder)).text, /Run "prepare" first/);
  await w.run('prepare', w.folder, '--environment', URL_);
  for (const command of [['push', w.folder], ['run', w.folder, 'desk'], ['adopt', w.folder, 'desk']]) {
    const r = await w.run(...command);
    assert.strictEqual(r.code, 1);
    assert.match(r.text, /has not confirmed/);
  }
  const wrong = await w.run('confirm', w.folder, '--environment-id', OTHER);
  assert.match(wrong.text, /not the prepared environment/);
  assert.ok(!w.did('solution import'));
});

test('another organisation is refused', async (t) => {
  const w = world(t);
  await w.pushed();
  w.calls.length = 0;
  w.org = OTHER;
  for (const command of [['push', w.folder], ['run', w.folder, 'desk'], ['status', w.folder]]) assert.match((await w.run(...command)).text, /Wrong organisation/);
  assert.ok(!w.did('solution') && !w.opened.length);
});

test('a production environment and an unknown type are refused', async (t) => {
  const w = world(t, { type: 'Production' });
  assert.match((await w.run('prepare', w.folder, '--environment', URL_)).text, /type Production is not used/);
  assert.ok(!fs.existsSync(path.join(w.folder, 'power-platform.json')));
  assert.strictEqual((await w.run('prepare', w.folder, '--environment', URL_, '--type', 'Developer')).code, 1);
  assert.strictEqual((await w.run('prepare', w.folder, '--environment', URL_, '--production-approved')).code, 0);
  const u = world(t, { type: '-' });
  assert.match((await u.run('prepare', u.folder, '--environment', URL_)).text, /could not be read/);
  assert.strictEqual((await u.run('prepare', u.folder, '--environment', URL_, '--type', 'sandbox')).code, 0);
});

test('a solution or flow that is not ours is never overwritten', async (t) => {
  const s = world(t);
  s.solutions.push({ solutionid: CLOUD, uniquename: 'somebot', version: '1.0', ismanaged: 'False' });
  assert.match((await s.run('prepare', s.folder, '--environment', URL_)).text, /was not made by this conversion/);
  const f = world(t);
  f.flows.push({ workflowid: DESK, name: 'x', category: 'x', statecode: 'Draft', modifiedon: 'x', versionnumber: '1' });
  assert.match((await f.run('prepare', f.folder, '--environment', URL_)).text, /has the id/);
  const later = world(t);
  await later.ready();
  later.solutions.push({ solutionid: CLOUD, uniquename: 'SomeBot', version: '1.0', ismanaged: 'False' });
  assert.match((await later.run('push', later.folder)).text, /Nothing was imported[\s\S]*was not made by this conversion/);
  const ref = world(t, { zip: (x) => zipFiles(x, { references: ['vexp_somebot_mail'] }) });
  ref.references = [{ connectionreferenceid: OTHER, connectionreferencelogicalname: 'vexp_somebot_mail' }];
  await ref.ready();
  assert.match((await ref.run('push', ref.folder)).text, /"vexp_somebot_mail" exists there/);
  for (const w of [s, f, later, ref]) assert.ok(!w.did('solution import'));
});

test('a flow with the same name is reported and left alone', async (t) => {
  const w = world(t);
  w.flows[0].name = 'some bot';
  const r = await w.run('prepare', w.folder, '--environment', URL_);
  assert.strictEqual(r.code, 0);
  assert.match(r.text, /named "some bot".*is there already/);
});

test('a zip with anything foreign is refused', async (t) => {
  const s = solution();
  const cases = [
    [zipFiles(s, { flows: [CLOUD, DESK, OTHER] }), /flow bbbbbbbb.* is not in solution\.json/],
    [zipFiles(s, { flows: [CLOUD] }), /"desk" is missing/],
    [zipFiles(s, { binaryOf: OTHER }), /desktopflowbinary\.xml belongs to no flow/],
    [zipFiles(s, { more: { 'WebResources/a.js': 'x' } }), /WebResources\/a\.js is not expected/],
    [zipFiles(s, { references: ['other_mail'] }), /does not start with the prefix/],
    [zipFiles({ ...s, uniqueName: 'Another' }), /the solution is "Another"/],
    [zipFiles({ ...s, version: '1.0.0.9' }), /build it again/],
  ];
  const roles = zipFiles(s);
  roles['customizations.xml'] = roles['customizations.xml'].replace('<Entities />', '<Entities><Entity/></Entities>');
  cases.push([roles, /changes "Entities"/]);
  const root = zipFiles(s);
  root['solution.xml'] = root['solution.xml'].replace('</RootComponents>', '<RootComponent type="1" schemaName="account"/></RootComponents>');
  cases.push([root, /component .*account.* is not in/]);
  for (const [files, message] of cases) assert.throws(() => checkZip(makeZip(files), s), message);
  assert.deepStrictEqual(checkZip(makeZip(zipFiles(s, { references: ['vexp_a'] })), s).connectionReferences, ['vexp_a']);

  const w = world(t, { zip: (x) => zipFiles(x, { flows: [CLOUD, DESK, OTHER] }) });
  await w.ready();
  assert.strictEqual((await w.run('push', w.folder)).code, 1);
  assert.ok(!w.did('solution import'));
});

test('a change to what was there is found before and after an import', async (t) => {
  const w = world(t);
  await w.ready();
  w.onImport = () => { w.flows[0].statecode = 'Draft'; };
  const r = await w.run('push', w.folder);
  assert.strictEqual(r.code, 1);
  assert.match(r.text, /STOP: something that was there before[\s\S]*state was "Activated", is "Draft"/);
  w.calls.length = 0;
  const again = await w.run('push', w.folder);
  assert.match(again.text, /Something changed since "prepare"/);
  assert.ok(!w.did('solution import'));
  w.flows.shift();
  assert.match((await w.run('status', w.folder)).text, /colleague.* is gone/);
});

test('an expired sign-in is told, and signin opens it again', async (t) => {
  const w = world(t);
  await w.pushed();
  w.signedIn = false;
  const r = await w.run('push', w.folder);
  assert.strictEqual(r.code, 1);
  assert.match(r.text, /sign-in is missing or has expired/);
  assert.strictEqual((await w.run('signin', '--environment', URL_)).code, 0);
  assert.ok(w.did('auth create'));
  w.calls.length = 0;
  await w.run('signin', '--environment', URL_);
  assert.ok(!w.did('auth create'), 'a valid sign-in is used again');
});

test('tables are read in any order of columns, with empty values', () => {
  const columns = ['statecode', 'modifiedon', 'workflowid', 'name', 'extra'];
  const rows = [{ statecode: 'Draft', modifiedon: '6/30/2026 7:20 PM', workflowid: OTHER, name: 'A flow with  two spaces' }, { workflowid: DESK, name: 'B', extra: '1' }];
  const read = parseTable(table(rows, columns), columns, 'workflowid');
  assert.deepStrictEqual(read.map((r) => [r.statecode, r.workflowid, r.name, r.extra]), [['Draft', OTHER, 'A flow with  two spaces', ''], ['', DESK, 'B', '1']]);
  assert.deepStrictEqual(parseTable(table([], columns), columns, 'workflowid'), []);
  assert.throws(() => parseTable('Something else happened', columns, 'workflowid'), /not understood/);
  const bytes = Buffer.concat([Buffer.from('Gr'), Buffer.from([0x81]), Buffer.from('n')]);
  assert.strictEqual(decode(bytes).length, 4);
});

test('a desktop run is started by its address', async (t) => {
  const w = world(t);
  await w.pushed();
  w.onOpen = (u) => {
    const dir = path.join(w.deps.logRoot, DESK, 'Runs', /runId=([^&]+)/.exec(u)[1]);
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'RunDefinition.json'), '{"status":"Running"}');
  };
  const r = await w.run('run', w.folder, 'desk', '--input', 'Folder=C:\\a & b"; calc', '--input', 'Count=3');
  assert.strictEqual(r.code, 0, r.text);
  assert.match(r.text, /confirm the dialog[\s\S]*asks for: Pin/);
  const u = w.opened[0];
  assert.match(u, new RegExp(`^ms-powerautomate:/console/flow/run\\?environmentId=${ENV}&workflowId=${DESK}&runId=[0-9a-f-]{36}&inputArguments=[^"&; ]+$`));
  assert.deepStrictEqual(JSON.parse(decodeURIComponent(u.split('inputArguments=')[1])), { Folder: 'C:\\a & b"; calc', Count: 3 });
  assert.strictEqual((await w.run('result', w.folder, 'desk')).code, 3, 'still running');
  w.onOpen = null;
  assert.strictEqual((await w.run('run', w.folder, 'desk', '--wait', '4')).code, 3);
  assert.match((await w.run('run', w.folder, 'desk', '--input', 'Pin=1')).text, /sensitive/);
  assert.strictEqual((await w.run('run', w.folder, 'desk', '--input', 'Nope=1')).code, 2);
  assert.strictEqual((await w.run('run', w.folder, 'nope')).code, 2);
  assert.strictEqual(w.opened.length, 2);
});

const assign = (index, name, value, more = {}) => ({ name: 'Set variable', systemActionName: 'Assign', systemModuleName: 'Variables', functionName: 'main', index, status: 'Succeeded', inputs: { expression: { localizedName: 'Value', value, variableName: '' } }, outputs: { variable: { value, variableName: name } }, ...more });
const read = (index, status, more = {}) => ({ name: 'Read text from file', systemActionName: 'ReadTextFromFile', systemModuleName: 'File', functionName: 'main', index, status,
  inputs: { file: { localizedName: 'File path', value: 'C:\\data\\x.txt', variableName: '' } }, outputs: {},
  error: status === 'Failed' ? { code: 'File.FileNotFoundError', message: 'File x with s3cret-word not found \r\n \r\nMicrosoft.PowerPlatform.Stack\r\n   at System.IO' } : undefined, ...more });

test('the result of a desktop run names the failed action and its V steps', async (t) => {
  const w = world(t);
  await w.pushed();
  fs.writeFileSync(path.join(w.folder, 'flows', 'desk.robin'), ["# main-1: start", "SET Password TO $'''x'''", '# main-2, main-3: read the file',
    "File.ReadTextFromFile.ReadText File: $'''%Folder%''' Encoding: File.TextFileEncoding.UTF8 Content=> Text"].join('\r\n'));
  const dir = path.join(w.deps.logRoot, DESK, 'Runs', OTHER);
  fs.mkdirSync(dir, { recursive: true });
  const write = (run, entries) => {
    fs.writeFileSync(path.join(dir, 'RunDefinition.json'), JSON.stringify({ startTime: '2027-01-05T10:00:00Z', upn: 'some.person@example.com', ...run }));
    fs.writeFileSync(path.join(dir, 'Actions.log'), `${entries.map((e) => JSON.stringify(e)).join('\r\n')}\r\n`);
  };
  write({ status: 'Failed', outputs: {}, failedActionName: 'Read text from file' }, [assign(2, 'Password', 's3cret-word'), read(4, 'Failed')]);
  const bad = await w.run('result', w.folder, 'desk');
  assert.strictEqual(bad.code, 1);
  assert.match(bad.text, /action 4 in subflow "main"[\s\S]*main-2, main-3: read the file[\s\S]*C:\\data\\x\.txt[\s\S]*File\.FileNotFoundError[\s\S]*File x with \*\*\* not found/);
  assert.ok(!/s3cret-word|Stack|some\.person/.test(bad.text));

  write({ status: 'Succeeded', outputs: { Result: 'y'.repeat(500), Token: 'tok-123' } }, [read(4, 'Failed'), assign(5, 'Token', 'tok-123')]);
  const good = await w.run('result', w.folder, 'desk', '--since', '2027-01-05T09:00:00Z');
  assert.strictEqual(good.code, 0);
  assert.match(good.text, /output Result = y+\.\.\. \(500 characters\)[\s\S]*Token = \*\*\* \(sensitive\)[\s\S]*1 actions failed and the flow went on[\s\S]*Compare/);
  assert.ok(!good.text.includes('tok-123'));
  assert.strictEqual((await w.run('result', w.folder, 'desk', '--since', '2028-01-01T00:00:00Z')).code, 3);
});

test('actions are found in the script of a subflow', () => {
  const script = ['# main-1: a', 'SET A TO 1', 'ON ERROR', '    SET E TO 1', 'END', '# main-2: b', 'SET B TO 2', "SET C TO $'''two", "# no comment'''",
    'FUNCTION Clean GLOBAL', '# clean-1: c', "File.Delete Files: $'''x'''", 'END FUNCTION'].join('\n');
  assert.deepStrictEqual(statements(script, 'main').map((s) => [s.line, s.action, s.link]), [[2, 1, 'main-1: a'], [4, 2, 'main-2: b'], [5, 3, 'main-2: b']]);
  assert.deepStrictEqual(locate(script, assign(4, 'B', '2')).map((s) => s.link), ['main-2: b']);
  assert.deepStrictEqual(locate(script, { functionName: 'Clean', index: 9, systemModuleName: 'File', systemActionName: 'Delete' }).map((s) => s.link), ['clean-1: c']);
  assert.strictEqual(locate(script, assign(9, 'B', '2')).length, 3);
});

test('a cloud flow is explained, and its run is read with code, message and V steps', async (t) => {
  const w = world(t);
  await w.pushed();
  const how = await w.run('run', w.folder, 'main');
  assert.strictEqual(how.code, 0);
  assert.match(how.text, new RegExp(`has a schedule[\\s\\S]*environments/${ENV}/solutions/${CLOUD}/flows/${CLOUD}`));
  assert.strictEqual((await w.run('result', w.folder, 'main')).code, 3);
  w.runs = [{ flowrunid: OTHER, name: '0858', status: 'Failed', starttime: '1/5/2027 10:05 AM', endtime: '1/5/2027 10:06 AM', errorcode: 'Get rows', triggertype: 'Recurrence' }];
  const r = await w.run('result', w.folder, 'main');
  assert.strictEqual(r.code, 1);
  assert.match(r.text, /code: Get rows[\s\S]*First line\nsecond line of so\*\*\*@example\.com[\s\S]*main-4: read the rows/);
  w.runs[0].status = 'Succeeded';
  assert.strictEqual((await w.run('result', w.folder, 'main')).code, 0);
});

test('a flow the developer created is taken over', async (t) => {
  const w = world(t);
  await w.ready();
  const m = await w.run('manual', w.folder);
  assert.match(m.text, /"Some Bot Desktop": New > Automation > Desktop flow\. Power Fx: OFF[\s\S]*Publish/);
  assert.match((await w.run('adopt', w.folder, 'desk')).text, /No desktop flow named "Some Bot Desktop"[\s\S]*published/);
  const made = { workflowid: 'dddddddd-0000-4000-8000-000000000004', name: 'Some Bot Desktop', category: 'Desktop Flow', statecode: 'Activated', modifiedon: 'x', versionnumber: '5', isNew: true };
  w.flows.push(made, { ...made, workflowid: OTHER.replace('9', '8') });
  assert.match((await w.run('adopt', w.folder, 'desk')).text, /There are 2 new flows/);
  w.flows.pop();
  w.solutions.push({ solutionid: CLOUD, uniquename: 'SomeBot', version: '1.0.0.0', ismanaged: 'False' });
  const r = await w.run('adopt', w.folder, 'desk');
  assert.strictEqual(r.code, 0, r.text);
  assert.strictEqual(JSON.parse(fs.readFileSync(path.join(w.folder, 'solution.json'), 'utf8')).flows[1].id, made.workflowid);
  w.zip = (s) => zipFiles(s, { binaryOf: made.workflowid });
  const p = await w.run('push', w.folder);
  assert.strictEqual(p.code, 0, p.text);
  assert.match((await w.run('manual', w.folder)).text, /Nothing has to be created/);
});

test('bad usage', async (t) => {
  const w = world(t);
  for (const argv of [[], ['delete', w.folder], ['push'], ['push', w.folder, '--force'], ['prepare', w.folder], ['prepare', w.folder, '--environment', 'http://x.crm.dynamics.com/'],
    ['prepare', w.folder, '--environment', 'https://evil.example.com/'], ['result', w.folder, 'desk', '--since', 'soon']]) {
    assert.strictEqual((await w.run(...argv)).code, 2, argv.join(' '));
  }
  assert.ok(!w.calls.length);
});

test('tools tells what is missing', async (t) => {
  const w = world(t);
  assert.match((await w.run('tools')).text, /2\.9\.3[\s\S]*11\.1[\s\S]*Home edition/);
  w.deps.pacPath = null;
  w.deps.probe = () => ({ store: false, storeVersion: '1.0', edition: 'Professional', build: '1' });
  const r = await w.run('tools');
  assert.strictEqual(r.code, 1);
  assert.match(r.text, /MISSING[\s\S]*winget[\s\S]*only the placeholder/);
});
