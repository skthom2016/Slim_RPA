const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const { build, buildFiles, validateSolution, expressionsIn, callsOf, readJson, MARKER } = require('./build-solution');

const SPECIAL = 'Größe "x" & <tag> \'q\' 日本語 😀';
const SAVE = '11111111-2222-4333-8444-555555555555';
const ID = '903ADA61-877a-4104-a81f-b91a7889d746';

const base = () => ({
  uniqueName: 'Sample', displayName: SPECIAL, version: '1.0.0.1',
  publisher: { uniqueName: 'VExport', displayName: 'V & Export', prefix: 'vexp', optionValuePrefix: 72100 },
  flows: [
    { key: 'main', type: 'cloud', name: 'Main & "flow"', file: 'flows/main.cloud.json', description: 'one\ntwo <&"' },
    { key: 'desk', type: 'desktop', name: 'Büro', file: 'flows/desk.robin', elements: 'flows/desk.elements.json',
      inputs: [
        { name: 'Folder', type: 'text', description: 'It\'s "here"\nor there', default: "C:\\a 'b'" },
        { name: 'Limit', type: 'number', default: '2.50' },
        { name: 'Dry', type: 'boolean', default: false, optional: false },
        { name: 'Pass', type: 'text', sensitive: true },
        { name: 'Count', type: 'number' },
      ],
      outputs: [{ name: 'Result', type: 'text' }, { name: 'Ok', type: 'boolean', sensitive: true }],
      sensitiveVariables: ['Temp', 'Pass'] },
    { key: 'desk2', type: 'desktop', name: '日本語', file: 'flows/desk2.robin' },
    { key: 'child', type: 'cloud', name: 'Child', file: 'flows/child.cloud.json' },
  ],
  connectionReferences: [
    { key: 'sharepoint', connector: 'shared_sharepointonline', displayName: SPECIAL },
    { key: 'unused', connector: 'shared_office365' },
  ],
  environmentVariables: [
    { key: 'Site', type: 'text', displayName: "Bob's & site", description: SPECIAL, default: 'https://example.com/?a=1&b="x"' },
    { key: 'Count', type: 'number', default: '3' },
    { key: 'Rate', type: 'number', default: 0.5 },
    { key: 'Any', type: 'number' },
    { key: 'Flag', type: 'boolean', default: 'true' },
    { key: 'Json', type: 'json', default: { a: ['<&"'] } },
    { key: 'Rows', type: 'json', default: '[1]' },
    { key: 'Login', type: 'secret' },
  ],
});
const trigger = { Recurrence: { type: 'Recurrence', recurrence: { frequency: 'Day', interval: 1 } } };
const cloud = () => ({
  triggers: trigger,
  actions: {
    Get: { type: 'OpenApiConnection', runAfter: {}, inputs: { host: { connectionName: 'sharepoint', operationId: 'GetItems' }, parameters: {
      dataset: "@parameters('Site')",
      mixed: "a parameters('Site') @{concat('}parameters(''Site'')', string(parameters('Count')))} @{parameters('Rate')} @@{parameters('Any')}",
      rest: "@if(parameters('Flag'), parameters('Json'), if(true, parameters('Any'), parameters('Rows')))",
    } } },
    Child: { type: 'Workflow', runAfter: { Get: ['Succeeded'] }, inputs: { host: { workflowReferenceName: '{{flow:child}}' }, body: { name: '{{env:Login}}', text: `${SPECIAL}\nnext\ttab \\` } } },
  },
});
const ROBIN = `# a-1: ${SPECIAL}\nSET Result TO $'''first\n%Folder% & <b>'''\nExternal.RunFlow FlowId: '{{flow:desk2}}'\nSET Name TO $'''{{env:Site}}'''\n\n`;

function folder(t, solution = base(), files = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'build-solution-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  fs.mkdirSync(path.join(dir, 'flows'));
  const all = {
    'solution.json': solution, 'flows/main.cloud.json': cloud(), 'flows/child.cloud.json': { triggers: trigger, actions: {} },
    'flows/desk.robin': ROBIN, 'flows/desk2.robin': 'SET A TO 1',
    'flows/desk.elements.json': { Screens: [{ Name: 'W', Controls: [] }] }, ...files,
  };
  for (const [name, value] of Object.entries(all)) fs.writeFileSync(path.join(dir, name), typeof value === 'string' ? value : JSON.stringify(value));
  return dir;
}
function readAll(dir) {
  const walk = (d) => fs.readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)]));
  return Object.fromEntries(walk(dir).map((f) => [path.relative(dir, f).replace(/\\/g, '/'), fs.readFileSync(f, 'utf8')]));
}
const unxml = (s) => s.replace(/&#x([0-9A-F]+);/g, (_, n) => String.fromCharCode(parseInt(n, 16))).replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&amp;/g, '&');
const element = (text, tag) => JSON.parse(unxml(new RegExp(`<${tag}>([\\s\\S]*?)</${tag}>`).exec(text)[1]));
const find = (files, pattern) => { const [name] = Object.keys(files).filter((f) => pattern.test(f)); assert.ok(name, `${pattern} is missing`); return files[name]; };

test('ids are created once and written back; the version is kept', (t) => {
  const dir = folder(t);
  const first = build(dir, { version: '1.0.0.2' });
  assert.ok(first.created);
  const kept = readJson(path.join(dir, 'solution.json'));
  assert.strictEqual(kept.version, '1.0.0.2');
  assert.strictEqual(new Set(kept.flows.map((f) => f.id)).size, 4);
  const text = fs.readFileSync(path.join(dir, 'solution.json'), 'utf8');
  assert.strictEqual(build(dir).created, false);
  assert.strictEqual(fs.readFileSync(path.join(dir, 'solution.json'), 'utf8'), text);
});

test('the same input gives the same files except for the save id', (t) => {
  const dir = folder(t);
  build(dir, { newSaveId: () => SAVE });
  const one = readAll(path.join(dir, 'src'));
  build(dir, { newSaveId: () => SAVE });
  assert.deepStrictEqual(readAll(path.join(dir, 'src')), one);
  build(dir);
  const two = readAll(path.join(dir, 'src'));
  assert.deepStrictEqual(Object.keys(two), Object.keys(one));
  for (const [name, text] of Object.entries(two)) {
    const saveId = /"saveId":"([^"]*)"/.exec(text)?.[1];
    assert.strictEqual(saveId ? text.replaceAll(saveId, SAVE) : text, one[name]);
  }
});

test('cloud flow: connections, parameters, flow ids and texts', (t) => {
  const dir = folder(t);
  const { solution } = build(dir);
  const files = readAll(path.join(dir, 'src'));
  const { properties: p } = JSON.parse(find(files, /^Workflows\/Mainflow-.*json$/));
  assert.deepStrictEqual(p.connectionReferences, { sharepoint: { runtimeSource: 'embedded', connection: { connectionReferenceLogicalName: 'vexp_Sample_sharepoint' }, api: { name: 'shared_sharepointonline' } } });
  const get = p.definition.actions.Get.inputs;
  assert.strictEqual(get.host.apiId, '/providers/Microsoft.PowerApps/apis/shared_sharepointonline');
  assert.strictEqual(get.authentication, "@parameters('$authentication')");
  assert.strictEqual(get.parameters.dataset, "@parameters('Bob''s & site (vexp_Sample_Site)')");
  assert.strictEqual(get.parameters.mixed, "a parameters('Site') @{concat('}parameters(''Site'')', string(parameters('Count (vexp_Sample_Count)')))} @{parameters('Rate (vexp_Sample_Rate)')} @@{parameters('Any')}");
  const parameters = Object.fromEntries(Object.entries(p.definition.parameters).map(([k, v]) => [k, [v.type, v.defaultValue, v.metadata?.schemaName]]));
  assert.deepStrictEqual(parameters, {
    $connections: ['Object', {}, undefined], $authentication: ['SecureObject', {}, undefined],
    "Bob's & site (vexp_Sample_Site)": ['String', 'https://example.com/?a=1&b="x"', 'vexp_Sample_Site'],
    'Count (vexp_Sample_Count)': ['Int', 3, 'vexp_Sample_Count'], 'Rate (vexp_Sample_Rate)': ['Float', 0.5, 'vexp_Sample_Rate'],
    'Any (vexp_Sample_Any)': ['Float', undefined, 'vexp_Sample_Any'], 'Flag (vexp_Sample_Flag)': ['Bool', true, 'vexp_Sample_Flag'],
    'Json (vexp_Sample_Json)': ['Object', { a: ['<&"'] }, 'vexp_Sample_Json'], 'Rows (vexp_Sample_Rows)': ['Array', [1], 'vexp_Sample_Rows'],
  });
  const child = p.definition.actions.Child.inputs;
  assert.strictEqual(child.host.workflowReferenceName, solution.flows[3].id);
  assert.strictEqual(child.body.name, 'vexp_Sample_Login');
  assert.strictEqual(child.body.text, `${SPECIAL}\nnext\ttab \\`);
});

test('environment variables and connection references', (t) => {
  const dir = folder(t);
  build(dir);
  const files = readAll(path.join(dir, 'src'));
  const variable = (key) => files[`environmentvariabledefinitions/vexp_Sample_${key}/environmentvariabledefinition.xml`];
  const value = (key) => unxml(/<defaultvalue>([\s\S]*)<\/defaultvalue>/.exec(variable(key))?.[1] ?? 'none');
  assert.match(variable('Site'), /<type>100000000</);
  assert.strictEqual(value('Site'), 'https://example.com/?a=1&b="x"');
  assert.match(variable('Count'), /<type>100000001</);
  assert.match(variable('Flag'), /<type>100000002</);
  assert.strictEqual(value('Flag'), 'yes');
  assert.match(variable('Json'), /<type>100000003</);
  assert.strictEqual(value('Json'), '{"a":["<&\\""]}');
  assert.match(variable('Login'), /<type>100000005</);
  assert.strictEqual(value('Login'), 'none');
  assert.strictEqual(unxml(/<description default="([^"]*)"/.exec(variable('Site'))[1]), SPECIAL);
  assert.match(files['Other/Customizations.xml'], /connectionreferencelogicalname="vexp_Sample_unused"/);
});

test('desktop flow: header, schemas, dependencies and binaries belong together', (t) => {
  const dir = folder(t);
  const { solution } = build(dir, { newSaveId: () => SAVE });
  const files = readAll(path.join(dir, 'src'));
  const desk = find(files, /^Workflows\/Bro-.*data\.xml$/);
  assert.strictEqual(element(desk, 'Definition'), [
    "@@ConnectionString: ''", "@@Type: 'Local'", "@@DesktopType: 'local'", "@@DisplayName: 'Local computer'",
    "IMPORT 'controlRepo.appmask' AS appmask", "IMPORT 'imageRepo.imgrepo' AS imgrepo", '@SENSITIVE: [Pass, Ok, Temp]',
    "@INPUT Folder : { 'Description': '''It\\'s \\\"here\\\"", "or there''', 'FriendlyName': 'Folder', 'Type': 'String', 'IsOptional': True, 'DefaultValue': 'C:\\\\a \\'b\\'' }",
    "@INPUT Limit : { 'Description': '', 'FriendlyName': 'Limit', 'Type': 'Numeric', 'IsOptional': True, 'DefaultValue': 2.5 }",
    "@INPUT Dry : { 'Description': '', 'FriendlyName': 'Dry', 'Type': 'Bool', 'IsOptional': False, 'DefaultValue': False }",
    "@INPUT Pass : { 'Description': '', 'FriendlyName': 'Pass', 'Type': 'String', 'IsOptional': False, 'DefaultValue': '' }",
    "@INPUT Count : { 'Description': '', 'FriendlyName': 'Count', 'Type': 'Numeric', 'IsOptional': False }",
    "@OUTPUT Result : { 'Description': '', 'FriendlyName': 'Result', 'Type': 'String' }",
    "@OUTPUT Ok : { 'Description': '', 'FriendlyName': 'Ok', 'Type': 'Bool' }",
    `# a-1: ${SPECIAL}`, "SET Result TO $'''first", "%Folder% & <b>'''", `External.RunFlow FlowId: '${solution.flows[2].id}'`, "SET Name TO $'''vexp_Sample_Site'''", '',
  ].join('\r\n'));
  const inputs = element(desk, 'Inputs').schema;
  assert.deepStrictEqual(inputs.required, ['Dry', 'Pass', 'Count']);
  assert.deepStrictEqual(Object.values(inputs.properties).map((v) => [v.type, v.format, v.value, v.isOptional]), [
    ['string', null, "C:\\a 'b'", true], ['number', null, '2.5', true], ['boolean', null, 'False', false], ['string', 'password', null, false], ['number', null, null, false]]);
  assert.deepStrictEqual(Object.values(element(desk, 'Outputs').schema.properties).map((v) => [v.title, v.type, v.format]), [['Result', 'string', null], ['Ok', 'boolean', 'password']]);
  const metadata = element(desk, 'Metadata');
  assert.strictEqual(metadata.disableScreenshotCaptureOnError, true);
  assert.strictEqual(metadata.saveId, SAVE);
  const dependencies = element(desk, 'Dependencies');
  assert.deepStrictEqual(dependencies.childFlows, [solution.flows[2].id]);
  assert.deepStrictEqual(dependencies.environmentVariableSchemaNames, ['vexp_Sample_Site']);
  assert.strictEqual(dependencies.requiredBinaries.length, 4);
  for (const id of dependencies.requiredBinaries) {
    const xml = files[`desktopflowbinaries/${id}/desktopflowbinary.xml`];
    assert.ok(xml.includes(`<workflowid>${solution.flows[1].id}<`));
    const data = JSON.parse(files[`desktopflowbinaries/${id}/data/${/<data [^>]*>([^<]*)</.exec(xml)[1]}`]);
    assert.strictEqual(data.saveId, SAVE);
    if (xml.includes('ControlRepository')) assert.strictEqual(data.Screens[0].Name, 'W');
  }
  const plain = find(files, /^Workflows\/Flow-.*data\.xml$/);
  assert.deepStrictEqual(element(plain, 'Inputs'), { schema: null });
  assert.deepStrictEqual(element(plain, 'Outputs'), { schema: { properties: {}, type: 'object' } });
});

test('ids agree in file names, metadata and solution; names are escaped', (t) => {
  const solution = base();
  solution.flows = [{ ...solution.flows[0], id: ID }];
  const dir = folder(t, solution);
  fs.writeFileSync(path.join(dir, 'flows/main.cloud.json'), JSON.stringify({ triggers: trigger, actions: {} }));
  build(dir);
  const files = readAll(path.join(dir, 'src'));
  const name = `Workflows/Mainflow-${ID.toUpperCase()}.json`;
  assert.ok(files[name]);
  assert.ok(files[`${name}.data.xml`].includes(`WorkflowId="{${ID.toLowerCase()}}" Name="Main &amp; &quot;flow&quot;" Description="one&#xA;two &lt;&amp;&quot;"`));
  assert.ok(files[`${name}.data.xml`].includes(`<JsonFileName>/${name}</JsonFileName>`));
  assert.ok(files['Other/Solution.xml'].includes(`<RootComponent type="29" id="{${ID.toLowerCase()}}" behavior="0" />`));
  assert.ok(!Object.keys(files).some((f) => f.startsWith('desktopflowbinaries')));
});

test('src/ that was not made here is not replaced, and an error writes nothing', (t) => {
  const dir = folder(t);
  fs.mkdirSync(path.join(dir, 'src'));
  build(dir); // an empty folder is fine
  fs.writeFileSync(path.join(dir, 'src', 'old.txt'), 'x');
  build(dir);
  assert.ok(!fs.existsSync(path.join(dir, 'src', 'old.txt')));
  fs.rmSync(path.join(dir, 'src', MARKER));
  assert.throws(() => build(dir), /was not made by this script/);
  assert.ok(fs.existsSync(path.join(dir, 'src', 'Other')));

  const other = folder(t, undefined, { 'flows/desk.robin': '' });
  const before = fs.readFileSync(path.join(other, 'solution.json'), 'utf8');
  assert.throws(() => build(other), /the script is empty/);
  assert.strictEqual(fs.readFileSync(path.join(other, 'solution.json'), 'utf8'), before);
  assert.ok(!fs.existsSync(path.join(other, 'src')));
  fs.writeFileSync(path.join(other, 'src'), 'x');
  fs.writeFileSync(path.join(other, 'flows/desk.robin'), ROBIN);
  assert.throws(() => build(other), /is not a folder/);
});

test('wrong flow files are named', (t) => {
  const withMain = (change) => { const c = cloud(); change(c); return folder(t, undefined, { 'flows/main.cloud.json': c }); };
  const cases = [
    [withMain((c) => { delete c.triggers; }), /needs "triggers" and "actions"/],
    [withMain((c) => { c.parameters = {}; }), /not parameters/],
    [withMain((c) => { c.actions.Get.inputs.host.connectionName = 'x'; }), /actions\.Get: "connectionName" "x" is no key/],
    [withMain((c) => { c.actions.Get.inputs.host.apiId = '/x/shared_other'; }), /"apiId" is/],
    [withMain((c) => { c.actions.Get.inputs.parameters.dataset = "@parameters('Nope')"; }), /parameters\('Nope'\) names no/],
    [withMain((c) => { c.actions.Get.inputs.parameters.dataset = "@parameters('Login')"; }), /secret "Login" cannot be read/],
    [withMain((c) => { c.actions.Child.inputs.host.workflowReferenceName = '{{flow:x}}'; }), /names no flow/],
    [withMain((c) => { c.actions.Child.inputs.body = '{{env:x}}'; }), /names no environment variable/],
    [folder(t, undefined, { 'flows/desk.robin': "External.RunFlow FlowId: '{{flow:main}}'" }), /is a cloud flow/],
    [folder(t, undefined, { 'flows/desk.elements.json': '[]' }), /needs a list "Screens"/],
    [folder(t, undefined, { 'flows/main.cloud.json': '{' }), /cannot be read as JSON/],
  ];
  for (const [dir, message] of cases) assert.throws(() => build(dir), message);
});

test('solution.json is checked with the place of each mistake', (t) => {
  const dir = folder(t);
  assert.deepStrictEqual(validateSolution(base(), dir), []);
  assert.deepStrictEqual(validateSolution([], dir), ['solution.json: it has to be an object']);
  const vault = '/subscriptions/1/resourceGroups/g/providers/Microsoft.KeyVault/vaults/v/secrets/s';
  const fine = base(); fine.environmentVariables[7].default = vault;
  assert.deepStrictEqual(validateSolution(fine, dir), []);
  const cases = [
    [(s) => { s.extra = 1; }, /, extra: unknown field/],
    [(s) => { s.uniqueName = 'a b'; }, /uniqueName: needs letters/],
    [(s) => { s.uniqueName = 'a'.repeat(66); }, /uniqueName: is longer than 65/],
    [(s) => { s.displayName = ''; }, /displayName: a text is needed/],
    [(s) => { s.displayName = 'a\nb'; }, /displayName: has to be one line/],
    [(s) => { s.displayName = 'a\u0001'; }, /displayName: has a character/],
    [(s) => { s.flows[0].description = '\uD800'; }, /flows\[0\]\.description: has a character/],
    [(s) => { s.description = 5; }, /description: has to be a text/],
    [(s) => { s.version = '1.0'; }, /version: needs four numbers/],
    [(s) => { delete s.publisher; }, /publisher: is needed/],
    [(s) => { s.publisher.x = 1; }, /publisher\.x: unknown field/],
    [(s) => { s.publisher.uniqueName = '1'; }, /publisher\.uniqueName: needs letters/],
    [(s) => { s.publisher.prefix = 'mscrmx'; }, /publisher\.prefix: needs 2 to 8/],
    [(s) => { s.publisher.optionValuePrefix = 1; }, /optionValuePrefix: needs a whole number/],
    [(s) => { s.flows = {}; }, /flows: has to be a list/],
    [(s) => { s.flows = []; }, /flows: at least one flow/],
    [(s) => { s.flows[0] = 1; }, /flows\[0\]: has to be an object/],
    [(s) => { s.flows[0].type = 'x'; }, /flows\[0\]\.type: has to be "cloud" or "desktop"/],
    [(s) => { s.flows[0].inputs = []; }, /flows\[0\]\.inputs: unknown field/],
    [(s) => { s.flows[0].key = 'a b'; }, /flows\[0\]\.key: needs/],
    [(s) => { s.flows[1].key = 'MAIN'; }, /the key "MAIN" is used twice/],
    [(s) => { s.flows[1].name = s.flows[0].name; }, /flows\[1\]\.name: the name .* is used twice/],
    [(s) => { s.flows[0].id = 'x'; }, /flows\[0\]\.id: is not an id/],
    [(s) => { s.flows[0].file = 'flows/none.json'; }, /does not exist/],
    [(s) => { s.flows[0].file = '../x.json'; }, /outside the solution folder/],
    [(s) => { s.flows[0].file = 'src/x.json'; }, /inside src/],
    [(s) => { delete s.flows[0].file; }, /a file name is needed/],
    [(s) => { s.flows[1].inputs = {}; }, /flows\[1\]\.inputs: has to be a list/],
    [(s) => { s.flows[1].inputs[0] = 1; }, /inputs\[0\]: has to be an object/],
    [(s) => { s.flows[1].inputs[0].name = 'a b'; }, /inputs\[0\]\.name: needs letters/],
    [(s) => { s.flows[1].outputs[0].name = 'folder'; }, /outputs\[0\]\.name: the name "folder" is used twice/],
    [(s) => { s.flows[1].inputs[0].name = 'Input'; }, /inputs\[0\]\.name: "Input" is a word of the script language/],
    [(s) => { s.flows[1].inputs[0].type = 'date'; }, /inputs\[0\]\.type: has to be one of/],
    [(s) => { s.flows[1].inputs[0].default = 1; }, /inputs\[0\]\.default: is not a text/],
    [(s) => { s.flows[1].inputs[1].default = 'x'; }, /inputs\[1\]\.default: is not a number/],
    [(s) => { s.flows[1].inputs[2].default = 'x'; }, /inputs\[2\]\.default: is not true or false/],
    [(s) => { s.flows[1].inputs[3].default = 'abc'; }, /a sensitive input has no default/],
    [(s) => { s.flows[1].inputs[0].sensitive = 'yes'; }, /sensitive: has to be true or false/],
    [(s) => { s.flows[1].sensitiveVariables = 'x'; }, /sensitiveVariables: has to be a list/],
    [(s) => { s.flows[1].sensitiveVariables = ['a b']; }, /sensitiveVariables\[0\]: is not the name/],
    [(s) => { s.connectionReferences[0].key = 'a-b'; }, /connectionReferences\[0\]\.key: needs/],
    [(s) => { s.connectionReferences[1].key = 'SharePoint'; }, /the key "SharePoint" is used twice/],
    [(s) => { s.connectionReferences[0].connector = 'sharepoint'; }, /connector: needs the technical name/],
    [(s) => { s.environmentVariables[0].key = 'x'.repeat(95); }, /environmentVariables\[0\]\.key: is too long/],
    [(s) => { s.environmentVariables[0].type = 'x'; }, /environmentVariables\[0\]\.type: has to be one of/],
    [(s) => { s.environmentVariables[5].default = '{'; }, /default: is not valid JSON/],
    [(s) => { s.environmentVariables[5].default = '5'; }, /default: is not a JSON object/],
    [(s) => { s.environmentVariables[5].default = 5; }, /default: is not a JSON object/],
    [(s) => { s.environmentVariables[7].default = 'hunter2'; }, /default: is not a reference to Azure Key Vault/],
  ];
  for (const [change, message] of cases) {
    const solution = base();
    change(solution);
    const errors = validateSolution(solution, dir);
    assert.ok(errors.some((e) => message.test(e)), `${message} not in ${JSON.stringify(errors)}`);
    assert.ok(!errors.join().includes('hunter2'));
  }
});

test('expressions are found in texts', () => {
  const found = (s) => expressionsIn(s).map((e) => e.text);
  assert.deepStrictEqual(found("@body('a')"), ["body('a')"]);
  assert.deepStrictEqual(found("x @{a('}')} y @{b}"), ["a('}')", 'b']);
  assert.deepStrictEqual(found('@@{a} me@@example.com @@x'), []);
  assert.strictEqual(expressionsIn('@{a')[0].open, true);
  assert.deepStrictEqual(callsOf("concat(body('it''s')?['x'], variables(name), a.b('c'))").map((c) => [c.name, c.value]), [['concat', undefined], ['body', "it's"], ['variables', undefined]]);
});

test('command line: exit codes and messages', (t) => {
  const run = (...args) => spawnSync(process.execPath, [path.join(__dirname, 'build-solution.js'), ...args], { encoding: 'utf8' });
  const dir = folder(t);
  const good = run(dir, '--version', '1.2.3.4');
  assert.strictEqual(good.status, 0, good.stderr);
  assert.match(good.stdout, /Sample 1\.2\.3\.4: 2 cloud flow\(s\), 2 desktop flow\(s\)/);
  assert.match(good.stdout, /a value is needed at the import: Any \(vexp_Sample_Any\), Login \(vexp_Sample_Login\)/);
  const bad = run(dir, '--version', '1');
  assert.strictEqual(bad.status, 1);
  assert.match(bad.stderr, /ERROR {2}solution\.json, version/);
  assert.strictEqual(run().status, 2);
  assert.strictEqual(run(dir, '--nope').status, 2);
  assert.strictEqual(run(path.join(dir, 'none')).status, 2);
});

test('buildFiles needs no src/ folder', (t) => {
  const solution = base();
  solution.flows = [{ ...solution.flows[2], id: ID }];
  assert.ok(Object.keys(buildFiles(solution, folder(t))).length > 5);
});
