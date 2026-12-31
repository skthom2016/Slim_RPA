// Test bench for NeeliRPA scripts: own ports, own database schemas, copies of the data, no real mail.
// Usage and safety rules: README.md in this folder. Needs Node 18+, Go, .NET and the PostgreSQL container.
'use strict';
const fs = require('fs'), os = require('os'), path = require('path'), net = require('net'), crypto = require('crypto');
const { spawn, spawnSync } = require('child_process');
const { compare } = require('./compare');

const TRACTO = path.resolve(__dirname, '..', '..', '..');
const DEMO = path.resolve(__dirname, '..');
const HOME = path.join(os.tmpdir(), 'neelirpa-bench');
const WORK = path.join(HOME, 'work'), MAILS = path.join(HOME, 'mails'), LOGS = path.join(HOME, 'logs');
const STATE = path.join(HOME, 'state.json');
const PORTS = { orchestrator: 5099, sheets: 5191, integration: 5210, smtp: 2525, graph: 5291 };
const SCHEMAS = ['vbench_orchestrator', 'vbench_sheets', 'vbench_integration'];
const REPORTS = {
  'expense-approval': { file: 'Reports/ExpenseReport.xlsx', sheet: 'Sheet1' },
  'employee-onboarding': { file: 'Reports/OnboardingReport.xlsx', sheet: 'Sheet1' },
};
const ORCH = `http://127.0.0.1:${PORTS.orchestrator}`;
const CONTAINER = 'tracto-postgres';
// The workers run as `dotnet <dll>`: antivirus software can block a freshly built .exe.
const NO_EXE = '-p:UseAppHost=false';

const sleep = ms => new Promise(r => setTimeout(r, ms));
const fail = msg => { console.error(msg); process.exit(1); };
const portOpen = port => new Promise(res => {
  const s = net.connect(port, '127.0.0.1');
  s.once('connect', () => { s.destroy(); res(true); });
  s.once('error', () => res(false));
});
// The services that need PostgreSQL take its address from the Orchestrator's own settings.
function databaseUrl() {
  if (process.env.DATABASE_URL) return process.env.DATABASE_URL;
  const env = path.join(TRACTO, 'orchestrator-go', '.env');
  const m = fs.existsSync(env) && /^DATABASE_URL=(.*)$/m.exec(fs.readFileSync(env, 'utf8'));
  return m ? m[1].trim().replace(/^["']|["']$/g, '') : fail('DATABASE_URL is not set and orchestrator-go/.env has none.');
}

// Group 100 (the first of an empty database) holds made-up logins for the mail stand-ins.
// Its secrets are new at every start.
async function seedGroup() {
  const doc = fs.readFileSync(path.join(TRACTO, 'CLAUDE.md'), 'utf8');
  const first = /creates the\s+user `(\w+)` with the password `([^`]+)`/.exec(doc);
  if (!first) throw new Error('tracto/CLAUDE.md no longer names the first user of a new Orchestrator.');
  const { token } = await api('POST', '/auth/login', { username: first[1], password: first[2] });
  const call = (method, url, body) => api(method, url, body, token);
  const secrets = {
    'bench-mail-password': crypto.randomBytes(12).toString('hex'),
    'bench-graph-secret': crypto.randomBytes(12).toString('hex'),
    'bench-temp-password-prefix': 'Wel@',
  };
  for (const [name, value] of Object.entries(secrets)) await call('POST', '/admin/secrets', { name, value });
  await call('POST', '/admin/credential-groups', { name: 'bench', scripts: ['*'] });
  const plain = (name, value) => ({ name, value });
  await call('PUT', '/admin/credential-groups/bench/variables', { variables: [
    plain('MAIL_USER', 'robot@example.com'), { name: 'MAIL_PASSWORD', secret: 'bench-mail-password' },
    plain('MS_TENANT_ID', 'bench-tenant'), plain('MS_CLIENT_ID', 'bench-client'),
    { name: 'MS_CLIENT_SECRET', secret: 'bench-graph-secret' }, plain('MS_MAILBOX', 'robot@example.com'),
    { name: 'TEMP_PASSWORD_PREFIX', secret: 'bench-temp-password-prefix' },
  ] });
}

const readState = () => fs.existsSync(STATE) ? JSON.parse(fs.readFileSync(STATE, 'utf8')) : null;

async function api(method, url, body, token) {
  const headers = { 'Content-Type': 'application/json', ...(token && { Authorization: `Bearer ${token}` }) };
  const r = await fetch(ORCH + url, { method, headers, body: body && JSON.stringify(body) });
  const text = await r.text();
  if (!r.ok) throw new Error(`${method} ${url}: ${r.status} ${text}`);
  return text ? JSON.parse(text) : {};
}

function services(withDesktop) {
  const worker = id => ({ ORCHESTRATOR_URL: ORCH, WORKER_ID: `vbench-${id}` });
  const list = [
    { name: 'mail', cmd: process.execPath, args: [path.join(__dirname, 'mail-catcher.js'), String(PORTS.smtp), MAILS], cwd: HOME, port: PORTS.smtp },
    { name: 'orchestrator', cmd: 'go', args: ['run', '.'], cwd: path.join(TRACTO, 'orchestrator-go'), port: PORTS.orchestrator,
      env: { ORCHESTRATOR_PORT: String(PORTS.orchestrator), ORCHESTRATOR_SCHEMA: SCHEMAS[0], TRACTO_MODE: 'isolated',
        CREDENTIAL_MASTER_KEY: crypto.randomBytes(32).toString('base64') } },
    { name: 'sheets', cmd: 'go', args: ['run', '.'], cwd: path.join(TRACTO, 'sheet-service'), port: PORTS.sheets,
      // Empty on purpose: the bench reads local workbooks only and must not reach a cloud account.
      env: { SHEET_SERVICE_PORT: String(PORTS.sheets), SHEET_SERVICE_SCHEMA: SCHEMAS[1], SHEET_SERVICE_ORCHESTRATOR_URL: ORCH,
        TRACTO_SECRET_KEY: crypto.randomBytes(32).toString('base64'), GOOGLE_APPLICATION_CREDENTIALS: '', GOOGLE_ACCESS_TOKEN: '',
        MS_TENANT_ID: '', MS_CLIENT_ID: '', MS_ACCESS_TOKEN: '' } },
    { name: 'graph', cmd: process.execPath, args: [path.join(__dirname, 'fake-graph.js'), String(PORTS.graph), MAILS], cwd: HOME, port: PORTS.graph },
    { name: 'integration', cmd: 'go', args: ['run', '.'], cwd: path.join(TRACTO, 'integration-service'), port: PORTS.integration,
      env: { INTEGRATION_PORT: String(PORTS.integration), INTEGRATION_SCHEMA: SCHEMAS[2], SIS_DEMO_ROOT: WORK, DATABASE_URL: databaseUrl(),
        GRAPH_BASE_URL: `http://127.0.0.1:${PORTS.graph}/v1.0`, GRAPH_LOGIN_URL: `http://127.0.0.1:${PORTS.graph}` } },
    { name: 'terminal', cmd: 'dotnet', args: ['run', '--project', 'terminal-runtime/src/Tracto.TerminalRuntime.Host', NO_EXE], cwd: TRACTO, env: worker('terminal'), after: true },
    { name: 'browser', cmd: 'dotnet', args: ['run', '--project', 'browser-runtime/src/TractoRuntime.Browser.Host', NO_EXE], cwd: TRACTO,
      env: { ...worker('browser'), BROWSER_MODE: 'headless' }, after: true },
  ];
  if (withDesktop) list.push({ name: 'desktop', cmd: 'dotnet', cwd: TRACTO, env: worker('desktop'), after: true,
    args: ['run', '--project', 'desktop-runtime/src/Tracto.Desktop.Host', '--no-launch-profile', '-p:Platform=x64'] });
  return list;
}

function launch(s) {
  const out = fs.openSync(path.join(LOGS, `${s.name}.log`), 'w');
  const p = spawn(s.cmd, s.args, { cwd: s.cwd, env: { ...process.env, ...s.env }, detached: true, windowsHide: true, stdio: ['ignore', out, out] });
  p.on('error', e => fail(`${s.name} did not start: ${e.message}`));
  p.unref();
  return { name: s.name, pid: p.pid, startedAt: Date.now() };
}

const alive = pid => { try { process.kill(pid, 0); return true; } catch { return false; } };

async function start(args) {
  if (readState()) fail('The bench is running already, or was not stopped. Run "stop" first.');
  for (const [name, port] of Object.entries(PORTS)) if (await portOpen(port)) fail(`Port ${port} (${name}) is in use by another program. Nothing was started.`);
  for (const d of [WORK, MAILS, LOGS]) fs.mkdirSync(d, { recursive: true });
  const all = services(args.includes('--desktop')), running = [];
  const save = () => fs.writeFileSync(STATE, JSON.stringify({ running }, null, 1));
  for (const s of all.filter(s => !s.after)) running.push(launch(s));
  save();
  for (const s of all.filter(s => s.port)) {
    const until = Date.now() + 120000;
    while (!await portOpen(s.port)) {
      if (Date.now() > until) { stop(); fail(`${s.name} did not open port ${s.port}. See ${path.join(LOGS, s.name + '.log')}`); }
      await sleep(300);
    }
  }
  try { await seedGroup(); }
  catch (e) { stop(); fail(`The test group was not set up: ${e.message}`); }
  for (const s of all.filter(s => s.after)) running.push(launch(s));
  save();
  // An open port does not show that our own program opened it, so each one must still be running.
  await sleep(20000);
  const dead = running.filter(r => !alive(r.pid)).map(r => r.name);
  if (dead.length) { stop(); fail(`Stopped again: ${dead.join(', ')} ended right after starting. See the logs in ${LOGS}`); }
  console.log(`Bench started: ${running.map(r => r.name).join(', ')}\nOrchestrator ${ORCH}, sheet-service http://127.0.0.1:${PORTS.sheets}, integration-service http://127.0.0.1:${PORTS.integration}, mail catcher 127.0.0.1:${PORTS.smtp}\nWork folder ${WORK}`);
}

// Only the processes this bench started: a process id that was given to another program since then is left alone.
function stop() {
  const st = readState();
  if (!st) return console.log('The bench is not running.');
  for (const r of st.running) {
    const q = spawnSync('powershell', ['-NoProfile', '-Command', `$p = Get-Process -Id ${r.pid} -ErrorAction SilentlyContinue; if ($p) { ([DateTimeOffset]$p.StartTime).ToUnixTimeMilliseconds() }`], { encoding: 'utf8' });
    const started = Number(q.stdout.trim());
    if (started && Math.abs(started - r.startedAt) < 15000) spawnSync('taskkill', ['/PID', String(r.pid), '/T', '/F']);
    else console.log(`${r.name}: not running any more`);
  }
  const sql = SCHEMAS.map(s => `DROP SCHEMA IF EXISTS ${s} CASCADE;`).join(' ');
  const d = spawnSync('docker', ['exec', CONTAINER, 'psql', '-q', '-U', 'tracto', '-d', 'tracto', '-c', sql], { encoding: 'utf8' });
  if (d.status !== 0) console.log(`The schemas ${SCHEMAS.join(', ')} were not removed: ${d.stderr || d.error}`);
  fs.rmSync(STATE);
  console.log('Bench stopped. The work folder, mails and logs are kept in ' + HOME);
}

function reset([bot, set = 'sample']) {
  const from = path.join(DEMO, String(bot), 'data', set);
  if (!bot || !fs.existsSync(from)) fail(`No data set at ${from}`);
  const to = path.join(WORK, bot);
  fs.rmSync(to, { recursive: true, force: true });
  fs.cpSync(from, to, { recursive: true });
  fs.rmSync(MAILS, { recursive: true, force: true });
  fs.mkdirSync(MAILS, { recursive: true });
  console.log(`${bot}, data set ${set}: fresh copy in ${to}; mails cleared`);
}

async function run([file, ...pairs]) {
  if (!file) fail('Usage: run <script.json> [name=value ...]');
  const script = JSON.parse(fs.readFileSync(file, 'utf8'));
  const params = Object.fromEntries(pairs.map(p => [p.slice(0, p.indexOf('=')), p.slice(p.indexOf('=') + 1)]));
  // A published version never changes, so every run of a changed script gets a version of its own.
  const version = `0.0.${Math.floor(Date.now() / 1000)}`;
  const payload = Buffer.from(JSON.stringify({ schemaVersion: '1', script: { ...script, version } })).toString('base64');
  await api('PUT', `/artifacts/${script.id}/versions/${version}`, { schemaVersion: '1', payload });
  const { runId } = await api('POST', '/jobs', { schemaVersion: '1', scriptArtifactId: script.id, scriptVersion: version, triggerType: 'Manual', params });
  const t0 = Date.now();
  let job;
  do { await sleep(1000); job = await api('GET', `/jobs/${runId}`); }
  while (!['SUCCEEDED', 'FAILED', 'CANCELLED', 'TIMED_OUT'].includes(job.state) && Date.now() - t0 < 1800000);
  console.log(JSON.stringify({ runId, seconds: Math.round((Date.now() - t0) / 1000), ...job }, null, 1));
  process.exitCode = job.state === 'SUCCEEDED' ? 0 : 1;
}

function mails() {
  const all = fs.existsSync(MAILS) ? fs.readdirSync(MAILS).sort().map(f => JSON.parse(fs.readFileSync(path.join(MAILS, f), 'utf8'))) : [];
  console.log(JSON.stringify(all, null, 1));
}

async function check([bot, set = 'sample', which]) {
  if (!REPORTS[bot]) fail('Usage: compare <bot> [sample|edges] [second]');
  const readRows = async (file, sheet) => {
    const r = await fetch(`http://127.0.0.1:${PORTS.sheets}/batch`, { method: 'POST', body: JSON.stringify({ source: { path: file, sheet } }) });
    const reply = await r.json();
    if (!r.ok) throw new Error(`${file}: ${reply.error}`);
    return (reply.rows || []).map(row => row.values);
  };
  const { problems, rows, mails } = await compare({
    expected: JSON.parse(fs.readFileSync(path.join(DEMO, bot, `expected.${set}.json`), 'utf8')), second: which === 'second',
    source: path.join(DEMO, bot, 'data', set), work: path.join(WORK, bot), mailFolder: MAILS, report: REPORTS[bot], readRows,
  });
  console.log(problems.length ? problems.join('\n') : 'Same as expected.');
  console.log(`${rows} report rows added, ${mails} mails, ${problems.length} differences`);
  process.exitCode = problems.length ? 1 : 0;
}

async function status() {
  const st = readState();
  for (const [name, port] of Object.entries(PORTS)) console.log(`${name} ${port}: ${await portOpen(port) ? 'open' : 'closed'}`);
  console.log(st ? `started: ${st.running.map(r => `${r.name} (${r.pid}${alive(r.pid) ? '' : ', ENDED'})`).join(', ')}` : 'not started by this bench');
}

const [cmd, ...args] = process.argv.slice(2);
const commands = { start, stop, status, reset, run, mails, compare: check };
if (!commands[cmd]) fail('Usage: node bench.js start [--desktop] | stop | status | reset <bot> [sample|edges] | run <script.json> [name=value ...] | mails | compare <bot> [sample|edges] [second]');
Promise.resolve(commands[cmd](args)).catch(e => fail(e.message));
