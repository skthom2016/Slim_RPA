#!/usr/bin/env node
// Signs in, pushes a solution made by build-solution.js, runs its flows and reads the results.
// Needs Node 18+ on Windows and the Power Platform CLI (pac). Run it without arguments for the commands.
//
// Exit code 0 = done, 1 = refused, failed or not as expected, 2 = bad usage, 3 = nothing to read yet.
//
// What it keeps to:
// - only the environment recorded by "prepare" and confirmed with "confirm"; its organisation id is
//   compared again before every push, run and reading;
// - only the flows of solution.json; what was in the environment before is listed by "prepare" and compared
//   after every push;
// - nothing is deleted or published, no password is asked for or stored, account names are masked.
//
// The state is in <bot>-solution/power-platform.json.

const fs = require('fs');
const os = require('os');
const path = require('path');
const zlib = require('zlib');
const crypto = require('crypto');
const { spawnSync } = require('child_process');

const USAGE = `node power-platform.js <command>

  tools                                      what is installed, and how to install what is missing
  signin --environment <url> [--new]         sign in with the browser; a valid sign-in is used again
  prepare <folder> --environment <url>       show the environment, list what is in it, look for clashes
          [--type <type>]                    the type, as the developer states it, when it cannot be read
          [--production-approved]            only when the developer said that production may be used
  confirm <folder> --environment-id <id>     record that the developer confirmed this environment
  push    <folder> [--settings-file <file>]  pack, check, import, read back, compare with the list
  status  <folder>                           own flows, and whether everything else is unchanged
  run     <folder> <key> [--input Name=value ...] [--wait <seconds>]
  result  <folder> <key> [--since <time>] [--wait <seconds>]
  manual  <folder>                           flows the developer creates when an import cannot create them
  adopt   <folder> <key>                     take over such a flow

<folder> is the <bot>-solution folder, <key> the key of a flow in solution.json, <time> like 2027-01-31T09:00:00Z.
The developer finds the environment URL in make.powerautomate.com under Settings > Session details > Instance url.

Removing: there is no command for it. The developer opens the solution in make.powerautomate.com, deletes the
flows in it (Delete > Delete from this environment), and then the solution. Deleting only the solution, there or with
"pac solution delete", leaves the flows in the environment.`;

const GUID = '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}';
const isGuid = (s) => new RegExp(`^${GUID}$`).test(String(s));
const isEnvironmentId = (s) => new RegExp(`^(Default-)?${GUID}$`, 'i').test(String(s));
const same = (a, b) => String(a).toLowerCase() === String(b).toLowerCase();
const list = (v) => (Array.isArray(v) ? v : []);
const CATEGORY = { cloud: 5, desktop: 6 };
const TYPES = ['Developer', 'Sandbox', 'Trial', 'SubscriptionBasedTrial', 'Teams', 'Default', 'Production'];

class Stop extends Error {
  constructor(message, code = 1) { super(message); this.code = code; }
}
class SignIn extends Stop {}

// --- text -------------------------------------------------------------------------------------------

const mask = (text) => String(text).replace(/([A-Za-z0-9._%+'-]+)@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)/g,
  (_, name, domain) => `${name.slice(0, name.length > 3 ? 2 : 1)}***@${domain}`);

const shorten = (value, max = 200) => {
  const s = typeof value === 'string' ? value : JSON.stringify(value) ?? '';
  return s.length > max ? `${s.slice(0, max)}... (${s.length} characters)` : s;
};

const xmlEscape = (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const xmlUnescape = (s) => s.replace(/&(#x?[0-9a-f]+|amp|lt|gt|quot|apos);/gi, (all, e) => (
  e[0] === '#' ? String.fromCodePoint(/^#x/i.test(e) ? parseInt(e.slice(2), 16) : Number(e.slice(1)))
    : { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'" }[e.toLowerCase()]));

// pac writes in the code page of the console. One byte stays one character, because tables are cut by position.
function decode(buffer) {
  try { return new TextDecoder('utf-8', { fatal: true }).decode(buffer); } catch { return Buffer.from(buffer).toString('latin1'); }
}

// --- the programs -----------------------------------------------------------------------------------

// The pac command is a .cmd file, which Git Bash and Node do not start. The launcher behind it starts the
// newest version but always ends with exit code 0, so the program of that version is started directly.
function findPac(env = process.env) {
  const home = path.join(env.LOCALAPPDATA || '', 'Microsoft', 'PowerAppsCLI');
  const versions = fs.existsSync(home)
    ? fs.readdirSync(home).map((d) => /^Microsoft\.PowerApps\.CLI\.(\d+(?:\.\d+)*)$/i.exec(d)).filter(Boolean)
      .sort((a, b) => b[1].localeCompare(a[1], 'en', { numeric: true })) : [];
  const candidates = versions.map((m) => path.join(home, m[0], 'tools', 'pac.exe'));
  candidates.push(path.join(home, 'pac.launcher.exe'), path.join(env.USERPROFILE || '', '.dotnet', 'tools', 'pac.exe'));
  for (const dir of String(env.PATH || env.Path || '').split(path.delimiter)) if (path.isAbsolute(dir)) candidates.push(path.join(dir, 'pac.exe'));
  return candidates.find((c) => path.isAbsolute(c) && fs.existsSync(c)) || null;
}

const powershell = (script, env = {}) => spawnSync(
  path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe'),
  ['-NoProfile', '-NonInteractive', '-Command', script],
  { windowsHide: true, timeout: 60000, env: { ...process.env, ...env } });

const PROBE = `$ErrorActionPreference='SilentlyContinue'
$a=Get-AppxPackage Microsoft.PowerAutomateDesktop | Select-Object -First 1
$store=$false; if($a){ $store=(Test-Path "$($a.InstallLocation)\\dotnet\\PAD.Console.Host.exe") -or (Test-Path "$($a.InstallLocation)\\PAD.Console.Host.exe") }
$m=Get-Item "\${env:ProgramFiles(x86)}\\Power Automate Desktop\\dotnet\\PAD.Console.Host.exe","\${env:ProgramFiles(x86)}\\Power Automate Desktop\\PAD.Console.Host.exe" | Select-Object -First 1
$w=Get-ItemProperty 'HKLM:\\SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion'
@{ store=$store; storeVersion="$($a.Version)"; msi=[bool]$m; msiVersion="$($m.VersionInfo.FileVersion)"; edition="$($w.EditionID)"; build="$($w.CurrentBuild)" } | ConvertTo-Json -Compress`;

const realDeps = () => {
  const exe = findPac();
  return {
    pacPath: exe,
    pac(args, { timeout = 180000 } = {}) {
      if (!exe) throw new Stop('The Power Platform CLI (pac) is not installed. Run the command "tools".');
      const r = spawnSync(exe, args, { windowsHide: true, timeout, maxBuffer: 64 * 1024 * 1024 });
      if (r.error) throw new Stop(`pac ${args.slice(0, 2).join(' ')} could not be run to its end: ${r.error.message}`);
      return { code: r.status, text: decode(r.stdout) + decode(r.stderr) };
    },
    probe() {
      const r = powershell(PROBE);
      try { return JSON.parse(decode(r.stdout)); } catch { return null; }
    },
    // The address goes through an environment variable, so nothing in it is read as a command.
    open(url) {
      const r = powershell('Start-Process -FilePath $env:PP_RUN_URL -ErrorAction Stop', { PP_RUN_URL: url });
      if (r.status !== 0) throw new Stop(`Power Automate Desktop could not be started: ${mask(decode(r.stderr || Buffer.alloc(0))).trim().slice(0, 400)}`);
    },
    logRoot: path.join(process.env.LOCALAPPDATA || '', 'Microsoft', 'Power Automate Desktop', 'Console', 'Scripts'),
    now: () => new Date(),
    sleep: (ms) => new Promise((done) => { setTimeout(done, ms); }),
    print: (line) => console.log(line),
  };
};

// --- pac ----------------------------------------------------------------------------------------------

const SIGN_IN_ERROR = /AADSTS\d+|no (auth )?profiles?\b[^\n]*found|auth create|MsalUiRequired|interaction.?required|invalid_grant|token[^\n]*expired|expired[^\n]*token|\b401\b[^\n]*unauthori[sz]ed|unauthori[sz]ed[^\n]*\b401\b|not authenticated/i;

// Runs pac and stops at an error. "Error:" in the text counts too, because the launcher hides the exit code.
function pac(deps, args, options) {
  const { code, text } = deps.pac(args, options);
  if (code === 0 && !/^\s*Error:/im.test(text)) return text;
  if (SIGN_IN_ERROR.test(text)) {
    throw new SignIn(`The sign-in is missing or has expired. Run "signin --environment <url>"; the developer signs in in the browser.\n${mask(text).trim()}`);
  }
  throw new Stop(`pac ${args.slice(0, 2).join(' ')} failed (exit code ${code}):\n${mask(text).trim()}`);
}

// Reads the table that "pac env fetch" prints. The order of the columns changes from call to call; every
// column starts where its name starts. A line without a value in the key column belongs to the row above it.
function parseTable(text, attributes, key) {
  const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/);
  const known = new Set(attributes.map((a) => a.toLowerCase()));
  const at = lines.findIndex((l) => {
    const names = l.trim().toLowerCase().split(/\s+/);
    return names.includes(key.toLowerCase()) && names.filter((n) => known.has(n)).length >= Math.min(2, known.size)
      && names.every((n) => /^[a-z_][\w.]*$/.test(n));
  });
  if (at < 0) {
    // Only the lines about the connection, or a line that says so: no rows. Anything else is not understood.
    const rest = lines.filter((l) => l.trim() && !/^\s*Connected (as|to)\b/i.test(l) && !/\bno\b.*\b(records?|results?|rows?|data)\b|\b0 (records?|results?|rows?)\b/i.test(l));
    if (rest.length) throw new Stop(`The answer of "pac env fetch" was not understood:\n${mask(rest.join('\n')).slice(0, 1000)}`);
    return [];
  }
  const columns = [...lines[at].matchAll(/\S+/g)].map((m) => ({ name: m[0].toLowerCase(), from: m.index }));
  const rows = [];
  for (const line of lines.slice(at + 1)) {
    if (!line.trim()) continue;
    const row = {};
    columns.forEach((c, i) => { row[c.name] = line.slice(c.from, columns[i + 1]?.from).trim(); });
    if (/id$/i.test(key) ? isGuid(row[key.toLowerCase()]) : row[key.toLowerCase()]) rows.push(row);
    else if (rows.length) rows[rows.length - 1].more = `${rows[rows.length - 1].more || ''}\n${line.trim()}`;
    else throw new Stop(`A row of "pac env fetch" was not understood:\n${mask(line).slice(0, 500)}`);
  }
  return rows;
}

const condition = (attribute, operator, value) => `<condition attribute="${attribute}" operator="${operator}"${Array.isArray(value)
  ? `>${value.map((v) => `<value>${xmlEscape(v)}</value>`).join('')}</condition>` : ` value="${xmlEscape(value)}"/>`}`;

function fetchText(deps, url, xml) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'power-platform-'));
  try {
    const file = path.join(dir, 'query.xml');
    fs.writeFileSync(file, xml);
    return pac(deps, ['env', 'fetch', '--environment', url, '--xmlFile', file]);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

function fetchRows(deps, url, entity, attributes, key, conditions = '', { order = '' } = {}) {
  // No top="...": pac adds paging to each query, and the server refuses the two together.
  const xml = `<fetch><entity name="${entity}">${attributes.map((a) => `<attribute name="${a}"/>`).join('')}`
    + `${conditions ? `<filter>${conditions}</filter>` : ''}${order}</entity></fetch>`;
  const rows = parseTable(fetchText(deps, url, xml), attributes, key);
  if (rows.length >= 5000) throw new Stop(`The environment has more rows of "${entity}" than one answer holds, so it cannot be compared.`);
  return rows;
}

const FLOW_COLUMNS = ['workflowid', 'name', 'category', 'statecode', 'modifiedon', 'versionnumber'];
const flowOf = (r) => ({ id: r.workflowid.toLowerCase(), name: r.name || '', category: r.category || '', state: r.statecode || '', modified: r.modifiedon || '', version: r.versionnumber || '' });
const readFlows = (deps, url, more = '') => fetchRows(deps, url, 'workflow', FLOW_COLUMNS, 'workflowid',
  condition('category', 'in', [5, 6]) + condition('type', 'eq', 1) + more).map(flowOf);
const readFlowsById = (deps, url, ids) => (ids.length ? readFlows(deps, url, condition('workflowid', 'in', ids)) : []);
const readSolutions = (deps, url, more = '') => fetchRows(deps, url, 'solution', ['solutionid', 'uniquename', 'version', 'ismanaged'], 'solutionid',
  condition('isvisible', 'eq', 1) + more).map((r) => ({ id: r.solutionid.toLowerCase(), name: r.uniquename || '', version: r.version || '', managed: r.ismanaged || '' }));

// Who and where: the lines "Label: value" of "pac env who".
function who(deps, url) {
  const text = pac(deps, ['env', 'who', '--environment', url]);
  const get = (label) => {
    const m = new RegExp(`^[ \\t]*${label}[ \\t]*:[ \\t]*(\\S.*?)[ \\t]*$`, 'im').exec(text);
    return m ? m[1] : '';
  };
  const guid = (s) => (new RegExp(`(Default-)?${GUID}`, 'i').exec(s) || [''])[0].toLowerCase();
  const found = {
    name: get('(?:org(?:anization)? |environment )?(?:friendly|display) name') || (/^Connected to\W+(.+?)\s*$/im.exec(text) || [])[1] || '',
    organisationId: guid(get('org(?:anization)? ?id')),
    environmentId: guid(get('environment ?id')),
    url: get('(?:org(?:anization)?|environment|instance) ?url'),
    type: get('(?:environment )?type'),
    account: get('(?:user )?e-?mail') || (/^Connected as\s+(\S+)/im.exec(text) || [])[1] || '',
  };
  if (!found.organisationId) throw new Stop(`"pac env who" did not show the organisation id:\n${mask(text).trim().slice(0, 1500)}`);
  if (/^https:/i.test(found.url) && !same(new URL(found.url).host, new URL(url).host)) {
    throw new Stop(`pac answered for ${found.url}, not for ${url}.`);
  }
  return found;
}

// The type and id from the administration list, narrowed to this one environment.
function readType(deps, found) {
  if (TYPES.some((t) => same(t, found.type)) && found.environmentId) return found;
  let text;
  try { text = pac(deps, ['admin', 'list', '--environment', found.environmentId || found.organisationId]); } catch (e) {
    if (e instanceof SignIn) throw e;
    return found;
  }
  const row = text.split(/\r?\n/).find((l) => l.toLowerCase().includes(found.organisationId)
    || (found.environmentId && l.toLowerCase().includes(found.environmentId)));
  if (!row) return found;
  const first = new RegExp(`(Default-)?${GUID}`, 'i').exec(row);
  const word = row.slice(first.index + first[0].length).split(/\s+/).find((t) => TYPES.some((x) => same(x, t)));
  return {
    ...found,
    type: found.type || word || '',
    environmentId: found.environmentId || (same(first[0], found.organisationId) ? '' : first[0].toLowerCase()),
  };
}

function checkUrl(value) {
  let u;
  try { u = new URL(value); } catch { u = null; }
  if (!u || u.protocol !== 'https:' || u.username || u.port || u.search || u.hash || u.pathname !== '/'
    || !/^[a-z0-9-]+(\.api)?\.crm[0-9]*\.(dynamics\.com|dynamics\.cn|microsoftdynamics\.us|appsplatform\.us)$/i.test(u.hostname)) {
    throw new Stop('--environment needs the full address of the environment, like https://org12345678.crm.dynamics.com/', 2);
  }
  return u.href;
}

// --- the working folder ------------------------------------------------------------------------------

const readJson = (file) => JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, ''));

// Written beside the file and then renamed, so that a stopped command leaves no half file.
function writeJson(file, value) {
  fs.writeFileSync(`${file}.tmp`, `${JSON.stringify(value, null, 2)}\n`);
  fs.renameSync(`${file}.tmp`, file);
}

function openFolder(folder) {
  const dir = path.resolve(folder);
  let solution;
  try { solution = readJson(path.join(dir, 'solution.json')); } catch (e) { throw new Stop(`${path.join(dir, 'solution.json')} cannot be read: ${e.message}`, 2); }
  const wrong = [];
  if (!/^[A-Za-z_]\w*$/.test(solution.uniqueName || '')) wrong.push('uniqueName');
  if (!/^\d+(\.\d+){1,3}$/.test(solution.version || '')) wrong.push('version');
  if (!Array.isArray(solution.flows) || !solution.flows.length) wrong.push('flows');
  const keys = new Set();
  const ids = new Set();
  for (const f of list(solution.flows)) {
    if (!/^[\w.-]+$/.test(f.key || '') || keys.has(f.key)) wrong.push(`key "${f.key}"`);
    if (!CATEGORY[f.type]) wrong.push(`type of ${f.key}`);
    if (typeof f.name !== 'string' || !f.name.trim()) wrong.push(`name of ${f.key}`);
    if (f.id !== undefined && (!isGuid(f.id) || ids.has(f.id.toLowerCase()))) wrong.push(`id of ${f.key}`);
    keys.add(f.key);
    if (f.id) ids.add(String(f.id).toLowerCase());
  }
  if (wrong.length) throw new Stop(`solution.json is not right: ${wrong.join(', ')}`);
  const stateFile = path.join(dir, 'power-platform.json');
  const state = fs.existsSync(stateFile) ? readJson(stateFile) : null;
  return { dir, solution, state, save: (s) => writeJson(stateFile, s) };
}

const ownIds = (solution) => solution.flows.filter((f) => f.id).map((f) => f.id.toLowerCase());
const flowByKey = (solution, key) => {
  const flow = solution.flows.find((f) => f.key === key);
  if (!flow) throw new Stop(`"${key}" is not a flow of this solution. Its flows: ${solution.flows.map((f) => f.key).join(', ')}`, 2);
  return flow;
};

// The checks before everything that touches the environment.
function guard(deps, work, { confirmed = true } = {}) {
  const { state } = work;
  if (!state?.environment) throw new Stop('No environment is recorded for this solution. Run "prepare" first.');
  if (confirmed && !(state.confirmed && same(state.confirmed.environmentId, state.environment.id)
    && same(state.confirmed.organisationId, state.environment.organisationId))) {
    throw new Stop(`The developer has not confirmed the environment. Show its name and id, ask, and then run "confirm --environment-id ${state.environment.id}".`);
  }
  const url = checkUrl(state.environment.url);
  const found = who(deps, url);
  if (!same(found.organisationId, state.environment.organisationId)) {
    throw new Stop(`Wrong organisation: ${found.organisationId} answered, ${state.environment.organisationId} was recorded. Nothing was done.`);
  }
  return url;
}

// Differences between a list from before and what is there now. Own flows and the own solution are left out.
function compare(before, now, own) {
  const changes = [];
  const flows = new Map(now.flows.map((f) => [f.id, f]));
  for (const f of before.flows) {
    if (own.flows.includes(f.id)) continue;
    const n = flows.get(f.id);
    if (!n) { changes.push(`flow "${f.name}" (${f.id}) is gone`); continue; }
    for (const field of ['name', 'category', 'state', 'modified', 'version']) {
      if (f[field] !== n[field]) changes.push(`flow "${f.name}" (${f.id}): ${field} was "${f[field]}", is "${n[field]}"`);
    }
  }
  const solutions = new Map(now.solutions.map((s) => [s.name.toLowerCase(), s]));
  for (const s of before.solutions) {
    if (own.solution && same(s.name, own.solution)) continue;
    const n = solutions.get(s.name.toLowerCase());
    if (!n) { changes.push(`solution "${s.name}" is gone`); continue; }
    for (const field of ['id', 'version', 'managed']) {
      if (s[field] !== n[field]) changes.push(`solution "${s.name}": ${field} was "${s[field]}", is "${n[field]}"`);
    }
  }
  return changes;
}

const readAll = (deps, url) => ({ flows: readFlows(deps, url), solutions: readSolutions(deps, url) });

// What of this solution is in the environment already and was not put there by this conversion.
function clashes(solution, now, own) {
  const found = [];
  if (!own.solution && now.solutions.some((s) => same(s.name, solution.uniqueName))) {
    found.push(`A solution with the unique name "${solution.uniqueName}" exists there and was not made by this conversion. It is left alone; choose another uniqueName in solution.json.`);
  }
  for (const f of now.flows) {
    if (ownIds(solution).includes(f.id) && !own.flows.includes(f.id)) {
      found.push(`The flow "${f.name}" there has the id ${f.id} of this solution and was not made by this conversion. It is left alone.`);
    }
  }
  return found;
}

// --- zip ----------------------------------------------------------------------------------------------

function readZip(buffer) {
  let end = buffer.length - 22;
  while (end >= 0 && buffer.readUInt32LE(end) !== 0x06054b50) end--;
  if (end < 0) throw new Stop('The packed file is not a zip.');
  const files = new Map();
  let at = buffer.readUInt32LE(end + 16);
  for (let n = buffer.readUInt16LE(end + 10); n > 0; n--) {
    if (buffer.readUInt32LE(at) !== 0x02014b50) throw new Stop('The packed zip cannot be read.');
    const method = buffer.readUInt16LE(at + 10);
    const size = buffer.readUInt32LE(at + 20);
    const nameLength = buffer.readUInt16LE(at + 28);
    const local = buffer.readUInt32LE(at + 42);
    const name = buffer.toString('utf8', at + 46, at + 46 + nameLength).replace(/\\/g, '/');
    const from = local + 30 + buffer.readUInt16LE(local + 26) + buffer.readUInt16LE(local + 28);
    const data = buffer.subarray(from, from + size);
    if (![0, 8].includes(method)) throw new Stop(`"${name}" in the packed zip has an unknown compression.`);
    if (files.has(name)) throw new Stop(`"${name}" is in the packed zip twice.`);
    files.set(name, method === 8 ? zlib.inflateRawSync(data) : data);
    at += 46 + nameLength + buffer.readUInt16LE(at + 30) + buffer.readUInt16LE(at + 32);
  }
  return files;
}

// Checks that the zip holds this solution and nothing else. Gives back the names of its connection
// references and environment variables, which have to be new in the environment as well.
function checkZip(buffer, solution) {
  const files = readZip(buffer);
  const text = (name) => (files.get(name) || Buffer.alloc(0)).toString('utf8').replace(/<!--[\s\S]*?-->/g, '');
  const wrong = [];
  const own = new Set(ownIds(solution));
  const manifest = text('solution.xml');
  const custom = text('customizations.xml');
  const tag = (name) => xmlUnescape((new RegExp(`<${name}>([^<]*)</${name}>`).exec(manifest) || [])[1] || '').trim();
  if (tag('UniqueName') !== solution.uniqueName) wrong.push(`the solution is "${tag('UniqueName')}", not "${solution.uniqueName}"`);
  if (tag('Version') !== solution.version) wrong.push(`the version is ${tag('Version')}, not ${solution.version}; build it again`);
  if (tag('Managed') !== '0') wrong.push('it is not an unmanaged solution');

  const flows = [...custom.matchAll(/<Workflow\b[^>]*?\bWorkflowId\s*=\s*["']\{?([^"'{}]+)\}?["']/gi)].map((m) => m[1].toLowerCase());
  if ([...custom.matchAll(/<Workflow\b/gi)].length !== flows.length) wrong.push('a flow has no id');
  for (const id of flows) if (!own.has(id)) wrong.push(`flow ${id} is not in solution.json`);
  for (const f of solution.flows) if (!f.id || !flows.includes(f.id.toLowerCase())) wrong.push(`flow "${f.key}" is missing; build the solution again`);

  const prefix = `${solution.publisher?.prefix || ''}_`.toLowerCase();
  const names = { connectionReferences: [], environmentVariables: [] };
  for (const m of custom.matchAll(/\bconnectionreferencelogicalname\s*=\s*["']([^"']+)["']/gi)) names.connectionReferences.push(xmlUnescape(m[1]));
  for (const [name, data] of files) {
    if (/^(solution\.xml|customizations\.xml|\[Content_Types\]\.xml)$/i.test(name) || name.endsWith('/')) continue;
    const [top, second] = name.split('/');
    if (/^workflows$/i.test(top)) {
      const id = new RegExp(`(${GUID})[^/]*$`).exec(name);
      if (!id || !own.has(id[1].toLowerCase())) wrong.push(`the file ${name} belongs to no flow of solution.json`);
    } else if (/^desktopflowbinaries$/i.test(top)) {
      if (!name.endsWith('/desktopflowbinary.xml')) {
        if (!files.has(`${top}/${second}/desktopflowbinary.xml`)) wrong.push(`the file ${name} belongs to no flow`);
        continue;
      }
      const id = (/<workflowid>\s*\{?([^<{}]+?)\}?\s*<\/workflowid>/i.exec(data.toString('utf8')) || [])[1];
      if (!id || !own.has(id.toLowerCase())) wrong.push(`the file ${name} belongs to no flow of solution.json`);
    } else if (/^environmentvariabledefinitions$/i.test(top)) {
      if (!names.environmentVariables.includes(second)) names.environmentVariables.push(second);
    } else wrong.push(`the file ${name} is not expected`);
  }
  for (const name of [...names.connectionReferences, ...names.environmentVariables]) {
    if (prefix === '_' || !name.toLowerCase().startsWith(prefix)) wrong.push(`"${name}" does not start with the prefix of the publisher`);
  }

  for (const [root] of manifest.matchAll(/<RootComponent\b[^>]*>/gi)) {
    const attribute = (n) => (new RegExp(`\\b${n}\\s*=\\s*["']\\{?([^"'{}]*)\\}?["']`, 'i').exec(root) || [])[1] || '';
    const known = attribute('type') === '29' ? own.has(attribute('id').toLowerCase())
      : [...names.connectionReferences, ...names.environmentVariables].some((n) => same(n, attribute('schemaName')));
    if (!known) wrong.push(`the component ${root} is not in solution.json`);
  }
  const other = /<(Entities|Roles|FieldSecurityProfiles|Templates|EntityMaps|EntityRelationships|OrganizationSettings|optionsets|WebResources|CustomControls|SolutionPluginAssemblies|SdkMessageProcessingSteps|EntityDataProviders)\b[^>/]*>\s*<(?!\/)/i.exec(custom);
  if (other) wrong.push(`it changes "${other[1]}" of the environment`);
  if (wrong.length) throw new Stop(`The packed zip was not imported:\n- ${wrong.join('\n- ')}`);
  return names;
}

// --- the script of a desktop flow ----------------------------------------------------------------------

// The statements of one subflow with the comment that names their V steps. "line" counts comments, as the
// designer does; "action" does not.
function statements(script, subflow) {
  const found = [];
  let name = 'main';
  let link = '';
  let line = 0;
  let action = 0;
  let inError = false;
  let open = null;
  for (const raw of script.split(/\r?\n/)) {
    const text = open === null ? raw.trim() : `${open}\n${raw}`;
    if ((text.match(/'''/g) || []).length % 2) { open = text; continue; } // a text over several lines
    open = null;
    if (!text || /^(@|IMPORT\b)/.test(text)) continue;
    const start = /^FUNCTION\s+'?([^\s']+)/i.exec(text);
    if (start || /^END FUNCTION\b/i.test(text)) { name = start ? start[1] : 'main'; link = ''; line = 0; action = 0; continue; }
    if (inError) { if (/^END\b/i.test(text)) inError = false; continue; }
    if (/^ON ERROR\b/i.test(text)) { inError = true; continue; } // a setting of the action above it
    line++;
    if (text.startsWith('#')) { link = text.replace(/^#+\s*/, ''); continue; }
    action++;
    if (same(name, subflow)) found.push({ line, action, text, link });
  }
  return found;
}

// The statement in the script that a line of Actions.log is about: { link, text }, or several candidates.
function locate(script, entry) {
  const all = statements(script, entry.functionName || 'main');
  const isIt = (s) => {
    if (entry.systemModuleName === 'Variables' && entry.systemActionName === 'Assign') return /^SET\b/i.test(s.text);
    const name = `${entry.systemModuleName}.${entry.systemActionName}`.toLowerCase();
    const at = s.text.toLowerCase().indexOf(name);
    return at >= 0 && !/[\w.]/.test(s.text[at - 1] || ' ') && !/\w/.test(s.text[at + name.length] || ' ');
  };
  const byNumber = all.filter((s) => (s.line === entry.index || s.action === entry.index) && isIt(s));
  return byNumber.length ? byNumber : all.filter(isIt);
}

// --- commands -----------------------------------------------------------------------------------------

const commands = {
  tools(deps) {
    const say = deps.print;
    let ok = true;
    if (deps.pacPath) {
      const version = (/^Version:\s*([\d.]+)/m.exec(deps.pac(['help']).text) || [])[1] || 'unknown';
      say(`Power Platform CLI (pac): ${version}`);
    } else {
      ok = false;
      say('Power Platform CLI (pac): MISSING. The developer installs it with\n  winget install Microsoft.PowerAppsCLI\n  or the installer from https://aka.ms/PowerAppsCLI , and opens a new terminal.');
    }
    const p = deps.probe();
    if (!p) { say('Power Automate Desktop and the Windows edition could not be read.'); return 1; }
    if (p.store || p.msi) say(`Power Automate Desktop: ${p.msi ? p.msiVersion : p.storeVersion} (${p.msi ? 'installer' : 'Microsoft Store'})`);
    else {
      say(`Power Automate Desktop: MISSING${p.storeVersion ? ' (only the placeholder of Windows is there; it installs the program when it is opened)' : ''}. Needed for desktop flows only.\n`
        + '  The developer installs "Power Automate" from the Microsoft Store, or follows https://learn.microsoft.com/en-us/power-automate/desktop-flows/install ,\n  then opens it and signs in.');
    }
    const home = /^Core/i.test(p.edition);
    say(`Windows: ${p.edition || 'unknown edition'}, build ${p.build || 'unknown'}${home ? '. This is a Home edition: a cloud flow cannot start a desktop flow on this PC; desktop flows are started by hand or by their run address.' : ''}`);
    return ok ? 0 : 1;
  },

  signin(deps, _, o) {
    const url = checkUrl(o.environment);
    const show = () => {
      const w = who(deps, url);
      deps.print(`Signed in as ${mask(w.account || 'an account pac does not name')}. Environment: ${mask(w.name) || 'no name'}, organisation id ${w.organisationId}.`);
      return 0;
    };
    if (!o.new) {
      try { return show(); } catch (e) {
        if (!(e instanceof SignIn)) throw new Stop(`${e.message}\nThe sign-in on this PC does not open this environment. If another account has to be used, run "signin" with --new.`, e.code);
      }
    }
    deps.print('The sign-in page opens in the default browser. The developer signs in there; this command waits up to 10 minutes.');
    const name = `v-export-${new URL(url).hostname.split('.')[0]}`.slice(0, 30);
    pac(deps, ['auth', 'create', '--name', name, '--environment', url], { timeout: 600000 });
    return show();
  },

  prepare(deps, folder, o) {
    const work = openFolder(folder);
    const { solution } = work;
    const url = checkUrl(o.environment);
    const found = readType(deps, who(deps, url));
    if (!found.environmentId) throw new Stop('pac did not show the environment id, so the environment cannot be confirmed.');
    const stated = o.type && TYPES.find((t) => same(t, o.type));
    if (o.type && !stated) throw new Stop(`--type is one of ${TYPES.join(', ')}`, 2);
    if (found.type && stated && !same(found.type, stated)) throw new Stop(`The environment is of type ${found.type}, not ${stated}.`);
    const type = found.type || stated || '';
    deps.print(`Environment: ${mask(found.name) || 'no name'}\n  address          ${url}\n  environment id   ${found.environmentId}\n  organisation id  ${found.organisationId}\n  type             ${type || 'not shown by pac'}\n  signed in as     ${mask(found.account)}`);
    if (!type) throw new Stop('The type of the environment could not be read. Ask the developer for it (Power Platform admin center > Environments) and run "prepare" again with --type.');
    if (!TYPES.some((t) => same(t, type) && t !== 'Production') && !o['production-approved']) {
      throw new Stop(`An environment of type ${type} is not used for tests. Ask for a developer or sandbox environment. Only if the developer says that this one may be used, add --production-approved.`);
    }
    if (same(type, 'Default')) deps.print('Note: this is the default environment, which everyone in the organisation shares.');

    const all = [work.state, ...list(work.state?.previous)].filter((s) => s?.environment);
    const old = all.find((s) => same(s.environment.organisationId, found.organisationId));
    const own = old?.own || { solution: null, flows: [], components: [] };
    const now = readAll(deps, url);
    const problems = clashes(solution, now, own);
    if (problems.length) throw new Stop(problems.join('\n'));

    const names = new Set(solution.flows.map((f) => f.name.trim().toLowerCase()));
    for (const f of now.flows) {
      if (names.has(f.name.toLowerCase()) && !own.flows.includes(f.id)) {
        deps.print(`Note: a flow named "${f.name}" (${f.id}, ${f.state}) is there already. It is not touched. Offer the developer another name, so that the two are not mixed up.`);
      }
    }
    const at = deps.now().toISOString();
    work.save({
      environment: { url, id: found.environmentId, organisationId: found.organisationId, type },
      startedAt: old?.startedAt || at,
      preparedAt: at,
      confirmed: old?.confirmed || null,
      baseline: { flows: now.flows.filter((f) => !own.flows.includes(f.id)), solutions: now.solutions.filter((s) => !own.solution || !same(s.name, own.solution)) },
      own,
      pushes: list(old?.pushes),
      runs: old?.runs || {},
      previous: all.filter((s) => s !== old).map(({ previous, baseline, ...s }) => s),
    });
    deps.print(`Listed: ${now.flows.length} flows and ${now.solutions.length} solutions that are there now.`);
    if (!old?.confirmed) deps.print(`Next: show the developer the name and the id, ask whether this is the right environment, then run "confirm --environment-id ${found.environmentId}".`);
    return 0;
  },

  confirm(deps, folder, o) {
    const work = openFolder(folder);
    const env = work.state?.environment;
    if (!env) throw new Stop('No environment is recorded. Run "prepare" first.');
    if (!isEnvironmentId(o['environment-id'])) throw new Stop('--environment-id needs the id that "prepare" showed.', 2);
    if (!same(o['environment-id'], env.id)) throw new Stop(`${o['environment-id']} is not the prepared environment (${env.id}). Nothing was confirmed.`);
    work.save({ ...work.state, confirmed: { environmentId: env.id, organisationId: env.organisationId, at: deps.now().toISOString() } });
    deps.print(`Confirmed: ${env.id} (${env.url})`);
    return 0;
  },

  push(deps, folder, o) {
    const work = openFolder(folder);
    const { dir, solution } = work;
    const settings = o['settings-file'] && path.resolve(o['settings-file']);
    if (settings && !fs.existsSync(settings)) throw new Stop(`${settings} is not there.`, 2);
    const src = path.join(dir, 'src');
    if (!fs.existsSync(path.join(src, 'Other', 'Solution.xml'))) throw new Stop('There is no built solution in src/. Run build-solution.js first.');
    const url = guard(deps, work);
    const { own } = work.state;

    const zip = path.join(dir, 'out', `${solution.uniqueName}_${solution.version}.zip`);
    fs.mkdirSync(path.dirname(zip), { recursive: true });
    fs.rmSync(zip, { force: true });
    pac(deps, ['solution', 'pack', '--zipfile', zip, '--folder', src, '--packagetype', 'Unmanaged']);
    if (!fs.existsSync(zip)) throw new Stop('pac made no zip.');
    const names = checkZip(fs.readFileSync(zip), solution);

    const before = readAll(deps, url);
    const problems = clashes(solution, before, own);
    const there = [
      ...(names.connectionReferences.length ? fetchRows(deps, url, 'connectionreference', ['connectionreferenceid', 'connectionreferencelogicalname'], 'connectionreferenceid',
        condition('connectionreferencelogicalname', 'in', names.connectionReferences)).map((r) => r.connectionreferencelogicalname) : []),
      ...(names.environmentVariables.length ? fetchRows(deps, url, 'environmentvariabledefinition', ['environmentvariabledefinitionid', 'schemaname'], 'environmentvariabledefinitionid',
        condition('schemaname', 'in', names.environmentVariables)).map((r) => r.schemaname) : []),
    ];
    for (const n of there) if (!own.components.some((c) => same(c, n))) problems.push(`"${n}" exists there and was not made by this conversion. It is left alone; choose another key or prefix in solution.json.`);
    const changed = compare(work.state.baseline, before, own);
    if (changed.length) {
      problems.push(`Something changed since "prepare" listed the environment:\n  ${changed.join('\n  ')}\n  Tell the developer. If the change is someone's own work, run "prepare" again for a new list; the confirmation stays.`);
    }
    if (problems.length) throw new Stop(`Nothing was imported.\n${problems.join('\n')}`);

    // Recorded before the import: an import that breaks off may still have made something.
    const add = (a, b) => [...new Set([...a, ...b])];
    const state = {
      ...work.state,
      own: { solution: solution.uniqueName, flows: add(own.flows, ownIds(solution)), components: add(own.components, [...names.connectionReferences, ...names.environmentVariables]) },
      pushes: [...work.state.pushes, { version: solution.version, at: deps.now().toISOString(), result: 'started' }],
    };
    work.save(state);
    let failure = null;
    try {
      pac(deps, ['solution', 'import', '--path', zip, '--environment', url, '--force-overwrite', ...(settings ? ['--settings-file', settings] : [])], { timeout: 1800000 });
    } catch (e) { failure = e; }

    const now = readAll(deps, url);
    const missing = solution.flows.filter((f) => !now.flows.some((n) => same(n.id, f.id)));
    const after = compare(before, now, state.own);
    const good = !failure && !missing.length && !after.length;
    state.pushes[state.pushes.length - 1].result = good ? 'ok' : 'failed';
    work.save(state);

    if (failure) deps.print(`The import failed.\n${failure.message}`);
    else deps.print(`Imported ${solution.uniqueName} ${solution.version}. The file: ${zip}`);
    printOwn(deps, solution, now.flows);
    if (after.length) deps.print(`STOP: something that was there before is not the same after the import. Tell the developer and push nothing more:\n  ${after.join('\n  ')}`);
    else deps.print(`Unchanged: the ${before.flows.filter((f) => !state.own.flows.includes(f.id)).length} other flows and the other solutions.`);
    return good ? 0 : 1;
  },

  status(deps, folder) {
    const work = openFolder(folder);
    const url = guard(deps, work, { confirmed: false });
    const now = readAll(deps, url);
    const missing = printOwn(deps, work.solution, now.flows);
    const changes = compare(work.state.baseline, now, work.state.own);
    if (changes.length) deps.print(`Changed since "prepare" (by this conversion or by someone else; ask the developer):\n  ${changes.join('\n  ')}`);
    else deps.print('Everything that was there before is unchanged.');
    deps.print('To remove the solution later, see "Removing" in the help of this script; the developer does it.');
    return changes.length || missing ? 1 : 0;
  },

  async run(deps, folder, o, key) {
    const work = openFolder(folder);
    const flow = flowByKey(work.solution, key);
    const wait = seconds(o.wait, 90);
    let inputs = {};
    if (flow.type === 'desktop') inputs = readInputs(flow, o.input);
    else if (list(o.input).length) throw new Stop('--input is for desktop flows. The developer fills in the inputs of a cloud flow in the portal.', 2);
    const url = guard(deps, work);
    if (!flow.id || !work.state.own.flows.includes(flow.id.toLowerCase())) throw new Stop(`The flow "${key}" was not pushed by this conversion. Run "push" first.`);
    const [there] = readFlowsById(deps, url, [flow.id]);
    if (!there) throw new Stop(`The flow "${key}" is not in the environment. Run "push" first.`);
    const { environment } = work.state;

    if (flow.type === 'cloud') {
      const [solution] = readSolutions(deps, url, condition('uniquename', 'eq', work.solution.uniqueName));
      const base = `https://make.powerautomate.com/environments/${environment.id}`;
      const triggers = Object.entries(readJson(path.join(work.dir, flow.file)).triggers || {});
      const kinds = triggers.map(([, t]) => `${t.type} ${t.kind || ''}`.trim());
      if (!isOn(there)) deps.print(`The flow "${flow.name}" is turned off. The developer sets its connections and turns it on in the portal.`);
      if (kinds.some((k) => /^Recurrence/i.test(k))) {
        deps.print(`"${flow.name}" has a schedule. It runs by itself when an import turns it on, and then at its times. No start is needed.`);
      } else if (kinds.some((k) => /^Request/i.test(k))) {
        deps.print(`"${flow.name}" is started by hand or by another flow. The developer opens it in the portal, presses Run and fills in the inputs. A child flow is started by its parent.`);
      } else {
        deps.print(`"${flow.name}" starts when its event happens (${kinds.join(', ') || 'no trigger found'}). Make that event with test data only, or let the developer use Test in the portal.`);
      }
      deps.print(`Address of the solution: ${base}${solution ? `/solutions/${solution.id}` : '/solutions'}\nAddress of the flow:     ${base}${solution ? `/solutions/${solution.id}` : ''}/flows/${flow.id.toLowerCase()}\n  If the second address does not open, open the solution and choose "${flow.name}".`);
      deps.print(`Then run "result" with the key ${key}. A finished run can be read after about 5 minutes.`);
      return 0;
    }

    if (!isOn(there)) throw new Stop(`The desktop flow "${flow.name}" is not turned on (${there.state}).`);
    const runId = crypto.randomUUID();
    const asked = list(flow.inputs).filter((i) => !(i.name in inputs)).map((i) => i.name);
    const query = [`environmentId=${environment.id}`, `workflowId=${flow.id.toLowerCase()}`, `runId=${runId}`];
    if (Object.keys(inputs).length) query.push(`inputArguments=${encodeURIComponent(JSON.stringify(inputs))}`);
    const address = `ms-powerautomate:/console/flow/run?${query.join('&')}`;
    if (address.length > 2000) throw new Stop('The inputs are too long for a run address. Put long values into a file and give the flow its path.');
    deps.print(`Starting "${flow.name}". The developer has to confirm the dialog of Power Automate Desktop, and should not use mouse and keyboard while the flow works on the screen.`);
    if (asked.length) deps.print(`The dialog asks for: ${asked.join(', ')}`);
    work.save({ ...work.state, runs: { ...work.state.runs, [key]: { runId, at: deps.now().toISOString() } } });
    deps.open(address);
    const runFolder = path.join(deps.logRoot, flow.id.toLowerCase(), 'Runs', runId);
    if (!await until(deps, wait, 2, () => fs.existsSync(path.join(runFolder, 'RunDefinition.json')))) {
      deps.print(`The run did not start within ${wait} seconds. Possible reasons: the dialog was not confirmed; another desktop flow is running (then the call does nothing); Power Automate Desktop is not signed in, or with another account.\nIf the dialog is still open, it can be confirmed now; then run "result".`);
      return 3;
    }
    deps.print(`The run has started. Read it with "result" and the key ${key}.`);
    return 0;
  },

  async result(deps, folder, o, key) {
    const work = openFolder(folder);
    const flow = flowByKey(work.solution, key);
    const wait = seconds(o.wait, 0);
    const since = o.since === undefined ? null : new Date(o.since);
    if (since && Number.isNaN(since.getTime())) throw new Stop('--since needs a time like 2027-01-31T09:00:00Z', 2);
    if (!flow.id || !list(work.state?.own?.flows).includes(flow.id.toLowerCase())) throw new Stop(`The flow "${key}" was not pushed by this conversion.`);
    return flow.type === 'desktop' ? desktopResult(deps, work, flow, since, wait) : cloudResult(deps, work, flow, since, wait);
  },

  manual(deps, folder) {
    const { solution, state } = openFolder(folder);
    const flows = solution.flows.filter((f) => !list(state?.own?.flows).includes(String(f.id).toLowerCase()));
    if (!flows.length) { deps.print('Every flow of this solution is in the environment. Nothing has to be created by hand.'); return 0; }
    const p = solution.publisher || {};
    deps.print(`In https://make.powerautomate.com , with the confirmed environment selected at the top right:
1. Solutions > open "${solution.displayName || solution.uniqueName}". If it is not there: New solution, display name "${solution.displayName || solution.uniqueName}", name "${solution.uniqueName}",
   publisher "${p.displayName || p.uniqueName}" (if it is not in the list: New publisher, name "${p.uniqueName}", prefix "${p.prefix}", choice value prefix ${p.optionValuePrefix}).
2. In this solution, create these flows with exactly these names:`);
    for (const f of flows) {
      if (f.type === 'desktop') {
        deps.print(`   - "${f.name}": New > Automation > Desktop flow. Power Fx: OFF. In the designer add one action "Set variable" (any value), Save,
     and then Publish. A flow that is saved but not published cannot be found from outside.`);
      } else {
        deps.print(`   - "${f.name}": New > Automation > Cloud flow > Instant, trigger "Manually trigger a flow". Add one action "Compose" with any text. Save.`);
      }
    }
    deps.print(`3. Write "continue". Then "adopt" is run for: ${flows.map((f) => f.key).join(', ')}`);
    return 0;
  },

  adopt(deps, folder, o, key) {
    const work = openFolder(folder);
    const { dir, solution, state } = work;
    const flow = flowByKey(solution, key);
    const url = guard(deps, work);
    if (flow.id && state.own.flows.includes(flow.id.toLowerCase())) {
      if (readFlowsById(deps, url, [flow.id]).length) throw new Stop(`The flow "${key}" is in the environment already with the id ${flow.id}.`);
    }
    // The server compares name and time: the printed table has no exact time.
    const found = readFlows(deps, url, condition('name', 'eq', flow.name) + condition('category', 'eq', CATEGORY[flow.type]) + condition('createdon', 'ge', state.startedAt))
      .filter((f) => !state.own.flows.includes(f.id));
    if (!found.length) {
      throw new Stop(`No ${flow.type} flow named "${flow.name}" that was created after ${state.startedAt} was found. Check the exact name and the environment${flow.type === 'desktop' ? ', and that the flow was published, not only saved' : ''}.`);
    }
    if (found.length > 1) throw new Stop(`There are ${found.length} new flows named "${flow.name}". The developer deletes or renames the others; nothing was taken over.`);
    const { id } = found[0];
    if (solution.flows.some((f) => f !== flow && same(f.id, id))) throw new Stop(`The flow ${id} already belongs to another key.`);
    const own = { ...state.own, flows: [...state.own.flows, id] };
    if (!own.solution && !state.baseline.solutions.some((s) => same(s.name, solution.uniqueName))
      && readSolutions(deps, url, condition('uniquename', 'eq', solution.uniqueName)).length) own.solution = solution.uniqueName;
    flow.id = id;
    writeJson(path.join(dir, 'solution.json'), solution);
    work.save({ ...state, own, baseline: { ...state.baseline, flows: state.baseline.flows.filter((f) => f.id !== id) } });
    deps.print(`"${flow.name}" (${id}) now belongs to this solution as "${key}". Run build-solution.js, then "push" to fill it.`);
    return 0;
  },
};

const isOn = (flow) => /^activated$/i.test(flow.state);

function printOwn(deps, solution, flows) {
  let missing = 0;
  for (const f of solution.flows) {
    const n = flows.find((x) => same(x.id, f.id));
    if (!n) missing++;
    deps.print(`  ${f.key} (${f.type}) "${f.name}" ${f.id || 'no id'}: ${n ? n.state : 'NOT in the environment'}`);
    if (n && !isOn(n)) deps.print('    It is turned off. Usually a connection is missing: the developer sets it in the solution and turns the flow on.');
  }
  return missing;
}

function seconds(value, normal) {
  if (value === undefined) return normal;
  const n = Number(value);
  if (!Number.isFinite(n) || n < 0) throw new Stop('--wait needs a number of seconds', 2);
  return n;
}

async function until(deps, wait, step, test) {
  for (let passed = 0; ; passed += step) {
    const found = test();
    if (found || passed >= wait) return found;
    await deps.sleep(step * 1000);
  }
}

function readInputs(flow, given) {
  const inputs = {};
  for (const pair of list(given)) {
    const cut = pair.indexOf('=');
    const name = cut < 0 ? pair : pair.slice(0, cut);
    const value = pair.slice(cut + 1);
    const input = list(flow.inputs).find((i) => i.name === name);
    if (cut < 1 || !input) throw new Stop(`--input needs Name=value with one of: ${list(flow.inputs).map((i) => i.name).join(', ') || 'this flow has no inputs'}`, 2);
    if (input.sensitive) throw new Stop(`"${name}" is sensitive and is not given here. Leave it out: the dialog of Power Automate Desktop asks the developer for it.`);
    if (input.type === 'number') {
      if (!value.trim() || !Number.isFinite(Number(value))) throw new Stop(`"${name}" needs a number`, 2);
      inputs[name] = Number(value);
    } else if (input.type === 'boolean') {
      if (!/^(true|false)$/.test(value)) throw new Stop(`"${name}" needs true or false`, 2);
      inputs[name] = value === 'true';
    } else inputs[name] = value;
  }
  return inputs;
}

// Power Automate Desktop may still be writing the file.
function tryJson(file) { try { return readJson(file); } catch { return null; } }

function desktopResult(deps, work, flow, since, wait) {
  const runs = path.join(deps.logRoot, flow.id.toLowerCase(), 'Runs');
  const started = (dir) => {
    const t = tryJson(path.join(dir, 'RunDefinition.json'))?.startTime;
    return t ? new Date(t).getTime() : fs.statSync(dir).mtimeMs;
  };
  const last = work.state.runs?.[flow.key];
  const pick = () => {
    if (last && !since) { const d = path.join(runs, last.runId); return fs.existsSync(d) ? d : null; }
    if (!fs.existsSync(runs)) return null;
    return fs.readdirSync(runs, { withFileTypes: true }).filter((d) => d.isDirectory() && isGuid(d.name)).map((d) => path.join(runs, d.name))
      .map((dir) => ({ dir, at: started(dir) })).filter((d) => !since || d.at >= since.getTime()).sort((a, b) => b.at - a.at)[0]?.dir || null;
  };
  const finished = () => {
    const dir = pick();
    const run = dir && tryJson(path.join(dir, 'RunDefinition.json'));
    return run && /^(succeeded|failed|cancell?ed|aborted|timed ?out|stopped|skipped)$/i.test(run.status || '') ? { dir, run } : null;
  };
  return until(deps, wait, 2, finished).then((found) => {
    if (!found) {
      const dir = pick();
      deps.print(dir ? `The run is not finished. Its folder: ${dir}` : 'No run was found in the log folder of Power Automate Desktop.');
      return 3;
    }
    printDesktopRun(deps, work, flow, found.dir, found.run);
    return /^succeeded$/i.test(found.run.status) ? 0 : 1;
  });
}

function printDesktopRun(deps, work, flow, dir, run) {
  const log = path.join(dir, 'Actions.log');
  const entries = fs.existsSync(log) ? fs.readFileSync(log, 'utf8').replace(/^\uFEFF/, '').split(/\r?\n/).flatMap((l) => {
    try { return l.trim() ? [JSON.parse(l)] : []; } catch { return []; }
  }) : [];
  const scriptFile = path.join(work.dir, flow.file || '');
  const script = flow.file && fs.existsSync(scriptFile) ? fs.readFileSync(scriptFile, 'utf8').replace(/^\uFEFF/, '') : '';

  const secret = new Set([...list(flow.sensitiveVariables), ...[...list(flow.inputs), ...list(flow.outputs)].filter((v) => v.sensitive).map((v) => v.name),
    ...list(run.sensitiveOutputNames)].map((n) => String(n).toLowerCase()));
  const isSecret = (name) => secret.has(String(name).toLowerCase());
  const values = new Set(); // what the sensitive variables held, to take it out of messages too
  const keep = (v) => { const s = typeof v === 'string' ? v : JSON.stringify(v); if (s && s.length > 2 && s !== '<Blank>') values.add(s); };
  for (const [name, value] of Object.entries(run.outputs || {})) if (isSecret(name)) keep(value);
  for (const e of entries) for (const v of [...Object.values(e.inputs || {}), ...Object.values(e.outputs || {})]) if (isSecret(v?.variableName)) keep(v.value);
  const clean = (text, max) => {
    let s = typeof text === 'string' ? text : JSON.stringify(text) ?? '';
    for (const v of [...values].sort((a, b) => b.length - a.length)) s = s.split(v).join('***');
    return shorten(mask(s), max);
  };

  deps.print(`Run ${path.basename(dir)} of "${flow.name}": ${run.status}\n  started ${run.startTime || '?'}, ended ${run.endTime || '?'}, ${entries.length} actions in the log`);
  for (const [name, value] of Object.entries(run.outputs || {})) deps.print(`  output ${name} = ${isSecret(name) ? '*** (sensitive)' : clean(value)}`);

  const failed = entries.filter((e) => /^failed$/i.test(e.status || ''));
  const show = (e) => {
    const at = script ? locate(script, e) : [];
    const links = [...new Set(at.map((s) => s.link || 'no comment above it'))];
    deps.print(`  action ${e.index} in subflow "${e.functionName}": ${e.name} (${e.systemModuleName}.${e.systemActionName})`);
    if (links.length) deps.print(`    V steps${links.length > 1 ? ' (one of these; the log does not say which)' : ''}: ${links.map((l) => clean(l)).join(' | ')}`);
    const words = (s) => new Set(s.toLowerCase().match(/\w+/g) || []);
    const hide = secret.size && (!at.length || at.some((s) => [...words(s.text)].some(isSecret)));
    for (const v of Object.values(e.inputs || {})) {
      const text = String(v?.value ?? '');
      deps.print(`    ${v?.localizedName || 'input'}: ${isSecret(v?.variableName) || (hide && text) ? '*** (may hold a sensitive value)' : clean(text)}`);
    }
    if (e.error) printError(e.error);
  };
  const printError = (error) => {
    deps.print(`    code: ${error.code || 'none'}`);
    // The first lines are the message; after them comes the stack of the program.
    const message = String(error.message || '').split(/\r?\n\s*\r?\n/)[0];
    deps.print(`    message: ${clean(message, 1500)}`);
  };
  if (/^succeeded$/i.test(run.status)) {
    if (failed.length) deps.print(`  ${failed.length} actions failed and the flow went on:`);
    failed.slice(-5).forEach(show);
    deps.print('  "Succeeded" only says that no error stopped the flow. Compare the outputs, files and data with what V says.');
  } else {
    if (failed.length) show(failed[failed.length - 1]);
    else if (run.error) { deps.print(`  failed action: ${run.failedActionName || 'not named'}`); printError(run.error); }
    if (failed.some((e) => list(e.contextData).some((c) => c.type === 'Screenshot'))) deps.print('  The folder also holds a picture of the whole screen at the error. It may show private things; do not copy it elsewhere.');
  }
  deps.print(`  logs: ${dir}`);
}

function findAction(actions, name) {
  const plain = (s) => String(s).toLowerCase().replace(/[\s_]+/g, '_');
  for (const [key, a] of Object.entries(actions || {})) {
    if (plain(key) === plain(name)) return a;
    const inside = [a.actions, a.else?.actions, a.default?.actions, ...Object.values(a.cases || {}).map((c) => c.actions)];
    for (const i of inside) { const found = i && findAction(i, name); if (found) return found; }
  }
  return null;
}

async function cloudResult(deps, work, flow, since, wait) {
  const url = guard(deps, work);
  const pushed = work.state.pushes[work.state.pushes.length - 1]?.at;
  const from = since ? since.toISOString() : pushed;
  const id = flow.id.toLowerCase();
  const read = () => fetchRows(deps, url, 'flowrun', ['flowrunid', 'name', 'status', 'starttime', 'endtime', 'errorcode', 'triggertype'], 'flowrunid',
    condition('workflowid', 'eq', id) + (from ? condition('starttime', 'ge', from) : ''), { order: '<order attribute="starttime" descending="true"/>' }).slice(0, 5);
  let rows = [];
  await until(deps, wait, 20, () => { rows = read(); return rows.length && !/^(running|waiting)$/i.test(rows[0].status); });
  if (!rows.length) {
    deps.print(`No run of "${flow.name}" since ${from || 'the start'} is in the table yet. A run appears there about 5 minutes after its end; look again with --wait 300, or let the developer look at the run history.`);
    return 3;
  }
  for (const r of rows) deps.print(`${r.starttime}  ${r.status}  ended ${r.endtime || '-'}  ${r.triggertype || ''}  ${r.errorcode || ''}`.trimEnd());
  const [newest] = rows;
  if (/^(running|waiting)$/i.test(newest.status)) { deps.print('The newest run is not finished.'); return 3; }
  if (/^succeeded$/i.test(newest.status)) {
    deps.print('"Succeeded" only says that no error stopped the flow. Compare mails, files and data with what V says.');
    return 0;
  }
  // The message may have several lines, so it is read alone and not cut out of a table.
  const text = fetchText(deps, url, `<fetch><entity name="flowrun"><attribute name="errormessage"/><filter>${condition('workflowid', 'eq', id)}${condition('flowrunid', 'eq', newest.flowrunid)}</filter></entity></fetch>`);
  const lines = text.split(/\r?\n/);
  const head = lines.findIndex((l) => /^\s*(\w+\s+)*errormessage\b/i.test(l));
  const message = head < 0 ? '' : lines.slice(head + 1).join('\n').replace(new RegExp(GUID, 'gi'), (g) => (same(g, newest.flowrunid) ? '' : g)).trim();
  deps.print(`The newest run: ${newest.status}\n  code: ${newest.errorcode || 'none'}\n  message: ${shorten(mask(message || 'none'), 1500)}`);
  const file = path.join(work.dir, flow.file || '');
  const action = newest.errorcode && flow.file && fs.existsSync(file) ? findAction(readJson(file).actions, newest.errorcode) : null;
  if (action) deps.print(`  V steps: ${action.description || 'no description'}`);
  else deps.print('  The table names no action. The failed action is in the run history of the portal, or the flow reports it itself: a scope whose failed action goes to Terminate.');
  return 1;
}

// --- command line -------------------------------------------------------------------------------------

const OPTIONS = {
  tools: {}, signin: { environment: 'must', new: 'flag' },
  prepare: { environment: 'must', type: 'value', 'production-approved': 'flag' }, confirm: { 'environment-id': 'must' },
  push: { 'settings-file': 'value' }, status: {}, run: { input: 'many', wait: 'value' }, result: { since: 'value', wait: 'value' }, manual: {}, adopt: {},
};
const POSITIONS = { tools: 0, signin: 0, run: 2, result: 2, adopt: 2 };

function parse(argv) {
  const [command, ...rest] = argv;
  if (!Object.hasOwn(OPTIONS, command ?? '')) throw new Stop(USAGE, 2);
  const allowed = OPTIONS[command];
  const options = {};
  const positions = [];
  for (let i = 0; i < rest.length; i++) {
    if (!rest[i].startsWith('--')) { positions.push(rest[i]); continue; }
    const name = rest[i].slice(2);
    if (!Object.hasOwn(allowed, name)) throw new Stop(`"${command}" has no option ${rest[i]}\n\n${USAGE}`, 2);
    if (allowed[name] === 'flag') { options[name] = true; continue; }
    if (++i >= rest.length) throw new Stop(`--${name} needs a value`, 2);
    if (allowed[name] === 'many') (options[name] ||= []).push(rest[i]); else options[name] = rest[i];
  }
  for (const [name, kind] of Object.entries(allowed)) if (kind === 'must' && options[name] === undefined) throw new Stop(`"${command}" needs --${name}\n\n${USAGE}`, 2);
  if (positions.length !== (POSITIONS[command] ?? 1)) throw new Stop(USAGE, 2);
  return { command, options, positions };
}

async function main(argv, deps) {
  try {
    const { command, options, positions } = parse(argv);
    const safe = { ...deps, print: (line) => deps.print(mask(line)) };
    return await commands[command](safe, positions[0], options, positions[1]);
  } catch (e) {
    if (!(e instanceof Stop)) throw e;
    deps.print(e.code === 2 ? e.message : `STOP: ${e.message}`);
    return e.code;
  }
}

module.exports = { main, mask, parseTable, readZip, checkZip, statements, locate, findPac, decode };

if (require.main === module) {
  main(process.argv.slice(2), realDeps()).then((code) => { process.exitCode = code; }, (e) => {
    console.error(mask(e.stack || e));
    process.exitCode = 1;
  });
}
