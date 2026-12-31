// Test bench for NeeliRPA scripts: own ports, own database schemas, copies of the data, no real mail.
// Usage and safety rules: README.md in this folder. Needs Node 18+, Go, .NET and the PostgreSQL container.
'use strict';
const fs = require('fs'), os = require('os'), path = require('path'), net = require('net'), crypto = require('crypto');
const { spawn, spawnSync } = require('child_process');

const TRACTO = path.resolve(__dirname, '..', '..', '..');
const DEMO = path.resolve(__dirname, '..');
const HOME = path.join(os.tmpdir(), 'neelirpa-bench');
const WORK = path.join(HOME, 'work'), MAILS = path.join(HOME, 'mails'), LOGS = path.join(HOME, 'logs');
const STATE = path.join(HOME, 'state.json');
const PORTS = { orchestrator: 5099, sheets: 5191, smtp: 2525 };
const SCHEMAS = ['vbench_orchestrator', 'vbench_sheets'];
const ORCH = `http://127.0.0.1:${PORTS.orchestrator}`;
const CONTAINER = 'tracto-postgres';

const sleep = ms => new Promise(r => setTimeout(r, ms));
const fail = msg => { console.error(msg); process.exit(1); };
const portOpen = port => new Promise(res => {
  const s = net.connect(port, '127.0.0.1');
  s.once('connect', () => { s.destroy(); res(true); });
  s.once('error', () => res(false));
});
const readState = () => fs.existsSync(STATE) ? JSON.parse(fs.readFileSync(STATE, 'utf8')) : null;

async function api(method, url, body) {
  const r = await fetch(ORCH + url, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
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
    { name: 'terminal', cmd: 'dotnet', args: ['run', '--project', 'terminal-runtime/src/Tracto.TerminalRuntime.Host'], cwd: TRACTO, env: worker('terminal'), after: true },
    { name: 'browser', cmd: 'dotnet', args: ['run', '--project', 'browser-runtime/src/TractoRuntime.Browser.Host'], cwd: TRACTO,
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
  for (const s of all.filter(s => s.after)) running.push(launch(s));
  save();
  console.log(`Bench started: ${running.map(r => r.name).join(', ')}\nOrchestrator ${ORCH}, sheet-service http://127.0.0.1:${PORTS.sheets}, mail catcher 127.0.0.1:${PORTS.smtp}\nWork folder ${WORK}`);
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

async function status() {
  const st = readState();
  for (const [name, port] of Object.entries(PORTS)) console.log(`${name} ${port}: ${await portOpen(port) ? 'open' : 'closed'}`);
  console.log(st ? `started: ${st.running.map(r => `${r.name} (${r.pid})`).join(', ')}` : 'not started by this bench');
}

const [cmd, ...args] = process.argv.slice(2);
const commands = { start, stop, status, reset, run, mails };
if (!commands[cmd]) fail('Usage: node bench.js start [--desktop] | stop | status | reset <bot> [sample|edges] | run <script.json> [name=value ...] | mails');
Promise.resolve(commands[cmd](args)).catch(e => fail(e.message));
