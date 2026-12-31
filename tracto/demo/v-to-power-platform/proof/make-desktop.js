// Writes one version of the two proof desktop flows: node make-desktop.js <version> <step>
// step 1: the developer's flow with another value and an output variable, and a second flow made from files only.
// step 2: the second flow reads a file that is missing. Step 1 again is the correction.
const fs = require('fs'), path = require('path'), crypto = require('crypto');
const [version, step] = [process.argv[2], Number(process.argv[3])];
if (!/^\d+\.\d+\.\d+\.\d+$/.test(version || '') || ![1, 2].includes(step)) { console.error('usage: node make-desktop.js 1.0.0.4 1|2'); process.exit(2); }
const src = path.join(__dirname, 'VDesignProof', 'src'), flows = path.join(src, 'Workflows'), bins = path.join(src, 'desktopflowbinaries');
const FIRST = '39b6c6aa-309b-47f1-8923-74d2b843eae3', SECOND = 'c1f0a7d4-5b1e-4c39-9d57-2e6a8b3f7c10';
const HEAD = ["@@ConnectionString: ''", "@@Type: 'Local'", "@@DesktopType: 'local'", "@@DisplayName: 'Local computer'",
  "IMPORT 'controlRepo.appmask' AS appmask", "IMPORT 'imageRepo.imgrepo' AS imgrepo", '@SENSITIVE: []'];
const OUT = "@OUTPUT ProofResult : { 'Description': '', 'FriendlyName': 'ProofResult', 'Type': 'String' }";
const outputs = { schema: { properties: { ProofResult: { default: '', description: '', format: null, title: 'ProofResult', type: 'string', value: null } }, type: 'object' } };
const FILE = "C:\\\\Users\\\\Public\\\\Documents\\\\vdesign-proof.txt";
const scripts = {
  [FIRST]: [...HEAD, OUT, 'SET Result TO 2', "SET ProofResult TO $'''changed from outside: %Result%'''"],
  [SECOND]: [...HEAD, OUT, 'SET Result TO 3',
    ...(step === 2 ? [`File.ReadTextFromFile.ReadText File: $'''${FILE}.missing''' Encoding: File.TextFileEncoding.UTF8 Content=> Text`] : []),
    `File.WriteText File: $'''${FILE}''' TextToWrite: $'''made from files: %Result%''' AppendNewLine: True IfFileExists: File.IfFileExists.Overwrite Encoding: File.FileEncoding.UTF8`,
    "SET ProofResult TO $'''made from files: %Result%'''"]
};
const find = id => fs.readdirSync(flows).find(f => f.toLowerCase().includes(id) && f.endsWith('.json'));
const xml = s => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
// A stable id made from the old one, so that the same files come out every time.
const newId = id => { const h = crypto.createHash('sha1').update(SECOND + id).digest('hex'); return `${h.slice(0, 8)}-${h.slice(8, 12)}-4${h.slice(13, 16)}-a${h.slice(17, 20)}-${h.slice(20, 32)}`; };

const owned = id => fs.readdirSync(bins).filter(b => fs.readFileSync(path.join(bins, b, 'desktopflowbinary.xml'), 'utf8').includes(id));
if (!find(SECOND)) {
  const name = `VDesignProofDesktop2-${SECOND.toUpperCase()}.json`, first = find(FIRST);
  let meta = fs.readFileSync(path.join(flows, first + '.data.xml'), 'utf8').replaceAll(first, name).replaceAll(FIRST, SECOND).replaceAll('VDesign Proof Desktop', 'VDesign Proof Desktop 2');
  for (const b of owned(FIRST)) {
    meta = meta.replaceAll(b, newId(b));
    fs.mkdirSync(path.join(bins, newId(b), 'data'), { recursive: true });
    const old = fs.readdirSync(path.join(bins, b, 'data'))[0], guid = old.match(/[0-9a-f-]{36}/)[0];
    fs.copyFileSync(path.join(bins, b, 'data', old), path.join(bins, newId(b), 'data', old.replace(guid, newId(guid))));
    fs.writeFileSync(path.join(bins, newId(b), 'desktopflowbinary.xml'), fs.readFileSync(path.join(bins, b, 'desktopflowbinary.xml'), 'utf8')
      .replaceAll(old, old.replace(guid, newId(guid))).replaceAll(b, newId(b)).replaceAll(FIRST, SECOND));
  }
  fs.copyFileSync(path.join(flows, first), path.join(flows, name));
  fs.writeFileSync(path.join(flows, name + '.data.xml'), meta);
}
for (const id of [FIRST, SECOND]) {
  const file = path.join(flows, find(id) + '.data.xml'), save = crypto.randomUUID();
  let s = fs.readFileSync(file, 'utf8');
  const set = (tag, value) => { const r = new RegExp(`<${tag}>[\\s\\S]*?</${tag}>`); if (!r.test(s)) throw new Error('no ' + tag); s = s.replace(r, () => `<${tag}>${value}</${tag}>`); };
  set('Definition', xml(JSON.stringify(scripts[id].join('\r\n') + '\r\n')));
  set('Outputs', xml(JSON.stringify(outputs)));
  s = s.replace(/"saveId":"[^"]*"/, `"saveId":"${save}"`);
  fs.writeFileSync(file, s);
  for (const b of owned(id)) {
    const data = path.join(bins, b, 'data', fs.readdirSync(path.join(bins, b, 'data'))[0]);
    const t = fs.readFileSync(data, 'utf8').replace(/"saveId":\s*"[^"]*"/, `"saveId":"${save}"`);
    fs.writeFileSync(data, t);
  }
}
const sol = path.join(src, 'Other', 'Solution.xml');
let s = fs.readFileSync(sol, 'utf8').replace(/<Version>[^<]*<\/Version>/, `<Version>${version}</Version>`);
for (const id of [FIRST, SECOND]) if (!s.includes(id)) s = s.replace('</RootComponents>', `  <RootComponent type="29" id="{${id}}" behavior="0" />\n    </RootComponents>`);
fs.writeFileSync(sol, s);
console.log('version', version, 'step', step);
