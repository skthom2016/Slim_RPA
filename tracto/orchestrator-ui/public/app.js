'use strict';

// ── API ───────────────────────────────────────────────────────────────────────
async function api(path, opts = {}) {
    const res = await fetch('/api' + path, {
        headers: { 'Content-Type': 'application/json', ...opts.headers },
        ...opts,
    });
    const body = await res.json().catch(() => ({}));
    // The session ended (or was never there): back to the sign-in page.
    if (res.status === 401 && !opts.keepOnUnauthorized) { window.location.href = '/login.html'; }
    if (!res.ok) throw Object.assign(new Error(body.message || res.statusText), { status: res.status, body });
    return body;
}

// ── Toast ─────────────────────────────────────────────────────────────────────
function toast(msg, isError = false) {
    const area = document.getElementById('toast-area');
    const el   = document.createElement('div');
    el.className = 'toast' + (isError ? ' toast-error' : '');
    el.textContent = msg;
    area.appendChild(el);
    setTimeout(() => el.remove(), 4000);
}

// ── Formatters ────────────────────────────────────────────────────────────────
function shortId(id) {
    return id ? id.substring(0, 8) + '…' : '—';
}

function fmtDate(iso) {
    if (!iso) return '—';
    try {
        const d = new Date(iso);
        return d.toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'medium' });
    } catch { return iso; }
}

function badge(state) {
    const cls = {
        QUEUED: 'b-QUEUED', RUNNING: 'b-RUNNING', SUCCEEDED: 'b-SUCCEEDED',
        FAILED: 'b-FAILED', CANCELLED: 'b-CANCELLED', TIMEDOUT: 'b-TIMEDOUT',
        UNKNOWN: 'b-UNKNOWN', CREATED: 'b-CREATED', LEASED: 'b-LEASED',
        AVAILABLE: 'b-AVAILABLE', OFFLINE: 'b-OFFLINE', SKIPPED: 'b-SKIPPED',
        ENDED: 'b-SUCCEEDED', PENDING: 'b-CREATED',
    }[state] || 'b-default';
    return `<span class="badge ${cls}">${state}</span>`;
}

// ── Connection status ─────────────────────────────────────────────────────────
async function checkConn() {
    const el    = document.getElementById('conn-status');
    const label = document.getElementById('conn-label');
    try {
        await api('/health');
        el.className    = 'conn-status ok';
        label.textContent = 'Connected';
    } catch {
        el.className    = 'conn-status err';
        label.textContent = 'Disconnected';
    }
}

// ── Overview tab ──────────────────────────────────────────────────────────────
async function loadOverview() {
    let jobs = { jobs: [], count: 0 }, workers = [], artifacts = { artifacts: [], count: 0 };

    await Promise.allSettled([
        api('/jobs?limit=200').then(d => { jobs = d; }),
        api('/workers').then(d => { workers = d || []; }),
        api('/artifacts').then(d => { artifacts = d; }),
    ]);

    const counts = {};
    let needsAtt = 0;
    for (const j of jobs.jobs || []) {
        counts[j.state] = (counts[j.state] || 0) + 1;
        if (j.needsAttention) needsAtt++;
    }

    const online = workers.filter(w => w.isOnline).length;

    const cards = [
        { label: 'Queued',          value: counts.QUEUED    || 0, cls: 'c-queued',    tab: 'jobs',      filter: 'Queued'    },
        { label: 'Running',         value: counts.RUNNING   || 0, cls: 'c-running',   tab: 'jobs',      filter: 'Running'   },
        { label: 'Succeeded',       value: counts.SUCCEEDED || 0, cls: 'c-succeeded', tab: 'jobs',      filter: 'Succeeded' },
        { label: 'Failed',          value: counts.FAILED    || 0, cls: 'c-failed',    tab: 'jobs',      filter: 'Failed'    },
        { label: 'Needs Attention', value: needsAtt,               cls: 'c-needs-att', tab: 'jobs',      filter: ''          },
        { label: 'Total Jobs',      value: jobs.count        || 0, cls: 'c-total',     tab: 'jobs',      filter: ''          },
        { label: 'Workers Online',  value: online,                 cls: 'c-workers',   tab: 'workers',   filter: ''          },
        { label: 'Artifacts',       value: artifacts.count   || 0, cls: 'c-artifacts', tab: 'artifacts', filter: ''          },
    ];

    document.getElementById('stat-grid').innerHTML = cards.map(c => `
        <div class="stat-card ${c.cls}" data-goto-tab="${c.tab}" data-goto-filter="${c.filter}" role="button" tabindex="0">
            <div class="stat-value">${c.value}</div>
            <div class="stat-label">${c.label}</div>
        </div>
    `).join('');

    document.querySelectorAll('[data-goto-tab]').forEach(el => {
        el.addEventListener('click', () => switchTab(el.dataset.gotoTab, el.dataset.gotoFilter));
    });
}

// ── Jobs tab ──────────────────────────────────────────────────────────────────
async function loadJobs() {
    const state = document.getElementById('jobs-state-filter').value;
    const limit = parseInt(document.getElementById('jobs-limit').value, 10) || 50;

    let url = `/jobs?limit=${limit}`;
    if (state) url += `&state=${encodeURIComponent(state)}`;

    let data;
    try { data = await api(url); }
    catch (e) { toast('Failed to load jobs: ' + e.message, true); return; }

    const tbody = document.getElementById('jobs-body');

    if (!data.jobs || data.jobs.length === 0) {
        tbody.innerHTML = `<tr class="empty-row"><td colspan="9">No jobs found</td></tr>`;
        return;
    }

    tbody.innerHTML = data.jobs.map(j => {
        const canCancel = j.state === 'QUEUED' || j.state === 'RUNNING';
        const attFlag   = j.needsAttention ? `<span class="badge b-FAILED" title="Needs attention">⚠ Yes</span>` : '—';
        return `
        <tr>
            <td>
                <button class="link-id" onclick="openLogs('${j.runId}')" title="${j.runId}">
                    ${shortId(j.runId)}
                </button>
            </td>
            <td>${esc(j.scriptArtifactId)}</td>
            <td><code>${esc(j.scriptVersion)}</code></td>
            <td>${badge(j.state)}</td>
            <td>${j.workerId ? esc(j.workerId) : '—'}</td>
            <td>${esc(j.triggerType || '—')}</td>
            <td>${attFlag}</td>
            <td>${fmtDate(j.createdAt)}</td>
            <td style="white-space:nowrap">
                ${canCancel ? `<button class="btn btn-sm btn-danger" onclick="promptCancel('${j.runId}')">Cancel</button> ` : ''}
                <button class="btn btn-sm btn-secondary" onclick="openLogs('${j.runId}')">Logs</button>
            </td>
        </tr>`;
    }).join('');
}

// ── Artifacts tab ─────────────────────────────────────────────────────────────
async function loadArtifacts() {
    const incDel = document.getElementById('artifacts-show-deleted').checked;
    let url = '/artifacts' + (incDel ? '?includeDeleted=true' : '');

    let data;
    try { data = await api(url); }
    catch (e) { toast('Failed to load artifacts: ' + e.message, true); return; }

    const tbody = document.getElementById('artifacts-body');

    if (!data.artifacts || data.artifacts.length === 0) {
        tbody.innerHTML = `<tr class="empty-row"><td colspan="7">No artifacts uploaded yet</td></tr>`;
        return;
    }

    tbody.innerHTML = data.artifacts.map(a => {
        const delBadge = a.isDeleted
            ? `<span class="badge b-CANCELLED">Deleted</span>`
            : `<span class="badge b-SUCCEEDED">Active</span>`;
        const canRun = !a.isDeleted;
        // "latest" is the tag that scripts asking for "latest" follow. It marks one version of a script.
        const latestBadge = a.isLatest
            ? ` <span class="badge b-LATEST" title="Scripts that ask for &quot;latest&quot; run this version">latest</span>`
            : '';
        const makeLatest = (canRun && !a.isLatest)
            ? `<button class="btn btn-sm btn-secondary" title="Make this the version that &quot;latest&quot; means"
                       onclick="makeLatest('${esc(a.artifactId)}','${esc(a.version)}')">Make latest</button>`
            : '';
        // The name is what a person chose; the id is how the orchestrator addresses it. Artifacts
        // published before the name was stored have none, and show the id on its own.
        const nameCell = a.name
            ? `<div class="artifact-name">${esc(a.name)}</div>
               <div class="artifact-id">${esc(a.artifactId)}</div>`
            : `<div class="artifact-name artifact-name-missing">${esc(a.artifactId)}</div>`;
        return `
        <tr>
            <td>${nameCell}</td>
            <td><code>${esc(a.version)}</code>${latestBadge}</td>
            <td>${esc(a.schemaVersion)}</td>
            <td><code title="${a.contentHash}">${a.contentHash.substring(0, 14)}…</code></td>
            <td>${fmtDate(a.storedAt)}</td>
            <td>${delBadge}</td>
            <td class="row-actions">${canRun
                ? `<button class="btn btn-sm btn-primary" onclick="promptRun('${esc(a.artifactId)}','${esc(a.version)}')">▶ Run</button>
                   ${makeLatest}
                   <button class="btn btn-sm btn-outline-danger" title="Delete this script version"
                           onclick="promptDelete('${esc(a.artifactId)}','${esc(a.version)}','${esc(a.name || a.artifactId)}')">Delete</button>`
                : '—'}</td>
        </tr>`;
    }).join('');
}

// ── Make a version the "latest" ───────────────────────────────────────────────
// Moves the tag. Scripts that ask for "latest" use this version from the next run on; runs already
// started keep the version they began with. Moving it back is the same action on the older version.
async function makeLatest(artifactId, version) {
    if (!window.confirm(`Make version ${version} of "${artifactId}" the latest?\n\n` +
        `Scripts that ask for "latest" will run it from now on.`)) return;
    try {
        await api(`/artifacts/${encodeURIComponent(artifactId)}/aliases/latest`, {
            method: 'PUT',
            body: JSON.stringify({ version, updatedBy: 'console' }),
        });
        toast(`"latest" of ${artifactId} is now ${version}`);
        loadArtifacts();
    } catch (e) {
        toast('Could not move latest: ' + e.message, true);
    }
}

// ── Delete artifact modal ─────────────────────────────────────────────────────
// Deleting is not undoable from this console, so it always goes through the modal.
let _delArtifactId = null, _delVersion = null;

function promptDelete(artifactId, version, label) {
    _delArtifactId = artifactId;
    _delVersion    = version;
    document.getElementById('delete-artifact-label').textContent =
        `Delete "${label}" version ${version}?`;
    document.getElementById('delete-overlay').classList.add('visible');
}

document.getElementById('delete-dismiss').addEventListener('click', () => {
    document.getElementById('delete-overlay').classList.remove('visible');
});

document.getElementById('delete-overlay').addEventListener('click', e => {
    if (e.target === e.currentTarget)
        document.getElementById('delete-overlay').classList.remove('visible');
});

document.getElementById('delete-confirm').addEventListener('click', async () => {
    document.getElementById('delete-overlay').classList.remove('visible');
    try {
        await api(`/artifacts/${encodeURIComponent(_delArtifactId)}/versions/${encodeURIComponent(_delVersion)}`,
            { method: 'DELETE' });
        toast(`Deleted ${_delArtifactId} ${_delVersion}`);
        loadArtifacts();
        loadOverview();
    } catch (e) {
        toast('Delete failed: ' + e.message, true);
    }
});

// ── Workers tab ───────────────────────────────────────────────────────────────
async function loadWorkers() {
    let workers;
    try { workers = await api('/workers'); }
    catch (e) { toast('Failed to load workers: ' + e.message, true); return; }

    const tbody = document.getElementById('workers-body');

    if (!workers || workers.length === 0) {
        tbody.innerHTML = `<tr class="empty-row"><td colspan="8">No workers registered</td></tr>`;
        return;
    }

    tbody.innerHTML = workers.map(w => {
        const onlineIcon = w.isOnline
            ? `<span class="online-dot" title="Online">●</span>`
            : `<span class="offline-dot" title="Offline">●</span>`;
        return `
        <tr>
            <td>${esc(w.workerId)}</td>
            <td>${esc(w.runtimeType)}</td>
            <td>${badge(w.state)}</td>
            <td>${onlineIcon}</td>
            <td>${sessionCell(w)}</td>
            <td>${fmtDate(w.lastHeartbeatAt)}</td>
            <td>${fmtDate(w.registeredAt)}</td>
            <td>
                ${w.runtimeType === 'desktop'
                    ? `<button class="btn btn-sm btn-secondary" onclick="openUnlock('${esc(w.workerId)}')">Unlock…</button>`
                    : ''}
                ${w.isOnline
                    ? `<button class="btn btn-sm btn-danger" onclick="markOffline('${esc(w.workerId)}')">Mark Offline</button>`
                    : ''}
            </td>
        </tr>`;
    }).join('');
}

// A desktop worker reports whether its machine session is usable. A locked screen cannot take
// keys, so desktop work waits for it. Browser and terminal workers do not depend on it.
function sessionCell(w) {
    const s = (w.sessionState || '').toLowerCase();
    if (!s) return '—';
    const label = { interactive: 'Unlocked', locked: 'Locked', disconnected: 'Disconnected',
                    noninteractive: 'No desktop' }[s] || s;
    const cls = s === 'interactive' ? 'b-AVAILABLE' : s === 'locked' ? 'b-FAILED' : 'b-UNKNOWN';
    const when = w.sessionReportedAt ? ` title="Reported ${esc(fmtDate(w.sessionReportedAt))}"` : '';
    return `<span class="badge ${cls}"${when}>${esc(label)}</span>`;
}

// ── Unlock machine ────────────────────────────────────────────────────────────
let unlockWorker = null;

async function openUnlock(workerId) {
    unlockWorker = workerId;
    document.getElementById('unlock-worker-label').textContent = workerId;
    try {
        const [s, hist] = await Promise.all([
            api(`/admin/unlock/workers/${encodeURIComponent(workerId)}`),
            api(`/admin/unlock/requests?workerId=${encodeURIComponent(workerId)}`),
        ]);
        fillUnlock(s, hist);
    } catch (e) {
        toast('Could not load the unlock settings: ' + e.message, true);
        return;
    }
    document.getElementById('unlock-overlay').classList.add('visible');
}

function fillUnlock(s, hist) {
    document.getElementById('unlock-enabled').checked = !!s.enabled;
    document.getElementById('unlock-username').value  = s.username || '';
    document.getElementById('unlock-secret').value    = s.secret || '';
    document.getElementById('unlock-wait').value      = s.waitSeconds;
    document.getElementById('unlock-max').value       = s.maxFailures;
    document.getElementById('unlock-settle').value    = s.settleSeconds;
    const st = document.getElementById('unlock-status');
    st.textContent = s.blocked
        ? `Unlocking is stopped after ${s.failures} failed attempts. Check the account and password, then reset.`
        : `Failed unlocks so far: ${s.failures} of ${s.maxFailures}.`;
    document.getElementById('unlock-reset').style.display = (s.blocked || s.failures > 0) ? '' : 'none';
    document.getElementById('unlock-history').innerHTML = (hist || []).slice(0, 8).map(r =>
        `<div>${esc(fmtDate(r.createdAt))} — ${esc(r.state)}${r.error ? ' — ' + esc(r.error) : ''}</div>`).join('')
        || '<div>No unlock requests yet.</div>';
}

function closeUnlock() { document.getElementById('unlock-overlay').classList.remove('visible'); }
document.getElementById('unlock-dismiss').addEventListener('click', closeUnlock);
document.getElementById('unlock-overlay').addEventListener('click', e => {
    if (e.target === document.getElementById('unlock-overlay')) closeUnlock();
});

document.getElementById('unlock-save').addEventListener('click', async () => {
    try {
        const s = await api(`/admin/unlock/workers/${encodeURIComponent(unlockWorker)}`, {
            method: 'PUT',
            body: JSON.stringify({
                enabled:     document.getElementById('unlock-enabled').checked,
                username:    document.getElementById('unlock-username').value,
                secret:      document.getElementById('unlock-secret').value,
                waitSeconds: parseInt(document.getElementById('unlock-wait').value, 10) || 0,
                maxFailures: parseInt(document.getElementById('unlock-max').value, 10) || 0,
                // 0 is a real value (no wait), so only a blank box is left out
                settleSeconds: Number.isNaN(parseInt(document.getElementById('unlock-settle').value, 10))
                    ? undefined : parseInt(document.getElementById('unlock-settle').value, 10),
            }),
        });
        toast('Unlock settings saved');
        fillUnlock(s, []);
        closeUnlock();
    } catch (e) {
        toast(e.status === 403 ? 'This needs the permission "Unlock machines"' : 'Error: ' + e.message, true);
    }
});

document.getElementById('unlock-reset').addEventListener('click', async () => {
    try {
        await api(`/admin/unlock/workers/${encodeURIComponent(unlockWorker)}/reset`, { method: 'POST', body: '{}' });
        toast('Failures reset');
        openUnlock(unlockWorker);
    } catch (e) {
        toast(e.status === 403 ? 'This needs the permission "Unlock machines"' : 'Error: ' + e.message, true);
    }
});

async function markOffline(workerId) {
    if (!confirm(`Mark "${workerId}" as offline?`)) return;
    try {
        await api(`/workers/${encodeURIComponent(workerId)}/offline`, { method: 'POST', body: '{}' });
        toast(`Worker ${workerId} marked offline`);
        loadWorkers();
    } catch (e) {
        toast('Error: ' + e.message, true);
    }
}

// ── Logs tab ──────────────────────────────────────────────────────────────────
function tlDotClass(eventType) {
    const t = eventType.toUpperCase();
    if (t.includes('SUCCEED') || t.includes('COMPLET') || t.includes('REGIST')) return 'tl-green';
    if (t.includes('FAIL') || t.includes('ERROR') || t.includes('TIMED'))        return 'tl-red';
    if (t.includes('CANCEL'))                                                     return 'tl-orange';
    if (t.includes('RUNNING') || t.includes('START') || t.includes('ACCEPT'))    return 'tl-blue';
    return 'tl-gray';
}

// What the desktop and browser runtimes and the services reported while the run was going: what
// each step did (info), and what went wrong (warnings, errors). The warnings and errors say why a
// run failed; the timeline below only says that it did.
function renderRunLogs(logs) {
    if (!logs || logs.length === 0) {
        const level = document.getElementById('logs-level-filter').value;
        return `<div class="notice notice-info">
            ${level
                ? 'Nothing at this level was recorded for this run. Choose "Everything" to see all of it.'
                : 'Nothing was recorded for this run. Runs made before step logging was added have no entries.'}
        </div>`;
    }

    return `<div class="log-list">` + logs.map(l => {
        const cls     = l.level === 'Error' ? 'log-error' : l.level === 'Info' ? 'log-info' : 'log-warn';
        const where   = [l.runtime, l.workerId].filter(Boolean).map(esc).join(' · ');
        const segment = l.segmentRunId ? ` · segment ${esc(shortId(l.segmentRunId))}` : '';
        return `
        <div class="log-row ${cls}">
            <div class="log-meta">
                <span class="log-level">${esc(l.level)}</span>
                <span class="log-time">${fmtDate(l.occurredAt)}</span>
                ${l.stepId ? `<span class="log-step">${esc(l.stepId)}</span>` : ''}
            </div>
            <div class="log-message">${esc(l.message)}</div>
            <div class="log-where">${where}${segment}</div>
        </div>`;
    }).join('') + `</div>`;
}

// A run with segment loops: the segments outside the loops once, then each loop as a table with
// one row per pass. A segment that did not run in a pass (skipped after a failure, or left out
// because the loop ended) shows a dash. A state opens that segment run's logs.
function renderLoopRun(job) {
    const segs = job.segments || [];
    const runs = job.segmentRuns || [];
    const inLoop = i => job.loops.find(l => i + 1 >= l.from && i + 1 <= l.to);
    const stateLink = r => `<a href="#" class="seg-state" title="Open this segment run's logs"
        onclick="openLogs('${esc(r.runId)}');return false">${badge(esc(r.state))}</a>`;

    const outside = segs.filter(s => !inLoop(s.index));
    let html = '';
    if (outside.length) {
        html += `<h3 class="logs-heading">Segments outside the loops</h3>
        <table><thead><tr><th>#</th><th>Segment</th><th>Runtime</th><th>State</th></tr></thead><tbody>` +
            outside.map(s => {
                const r = runs.find(x => x.index === s.index && x.pass === 0);
                return `<tr><td>${s.index + 1}</td><td>${esc(s.name)}</td><td>${esc(s.runtime)}</td>
                    <td>${r ? stateLink(r) : badge(esc(s.state))}</td></tr>`;
            }).join('') + `</tbody></table>`;
    }

    for (const loop of job.loops) {
        const loopSegs = segs.filter(s => s.index + 1 >= loop.from && s.index + 1 <= loop.to);
        const passes = new Map();
        for (const p of (loop.passList || [])) passes.set(p.pass, { pass: p.pass, item: p.item, error: p.error });
        for (const r of runs) {
            if (r.pass > 0 && r.index + 1 >= loop.from && r.index + 1 <= loop.to && !passes.has(r.pass))
                passes.set(r.pass, { pass: r.pass });
        }
        const rows = [...passes.values()].sort((a, b) => a.pass - b.pass);
        const shown = rows.slice(-50);
        html += `<h3 class="logs-heading">Loop "${esc(loop.name)}": segments ${loop.from} to ${loop.to}</h3>
        <div class="loop-summary">${badge(esc(loop.state))} ${loop.passes} pass${loop.passes === 1 ? '' : 'es'},
            ${loop.failedPasses} failed${rows.length > shown.length ? ` · showing the last ${shown.length}` : ''}</div>
        <table class="loop-table"><thead><tr><th>Pass</th>${loop.item ? '<th>Item</th>' : ''}` +
            loopSegs.map(s => `<th title="${esc(s.runtime)}">${s.index + 1}. ${esc(s.name)}</th>`).join('') +
            `<th>Why it failed</th></tr></thead><tbody>` +
            shown.map(p => `<tr class="${p.error ? 'loop-pass-failed' : ''}"><td>${p.pass}</td>` +
                (loop.item ? `<td>${p.item ? esc(p.item)
                    : (loop.state === 'ENDED' && p === rows[rows.length - 1] && !p.error
                        ? '<span class="loop-none">nothing left: the loop ended</span>' : '')}</td>` : '') +
                loopSegs.map(s => {
                    const r = runs.find(x => x.index === s.index && x.pass === p.pass);
                    return `<td>${r ? stateLink(r) : '<span class="loop-none">–</span>'}</td>`;
                }).join('') +
                `<td class="loop-error">${esc(p.error || '')}</td></tr>`).join('') +
            `</tbody></table>`;
    }
    return html;
}

// A segmented run's segments in order, with SKIPPED for those whose condition did not hold.
function renderSegments(segments, job) {
    if (job && Array.isArray(job.loops) && job.loops.length) return renderLoopRun(job);
    if (!Array.isArray(segments) || segments.length === 0) return '';
    return `<h3 class="logs-heading">Segments</h3>
        <table><thead><tr><th>#</th><th>Segment</th><th>Runtime</th><th>State</th></tr></thead><tbody>` +
        segments.map(s => `<tr><td>${s.index + 1}</td><td>${esc(s.name)}</td><td>${esc(s.runtime)}</td><td>${badge(esc(s.state))}</td></tr>`).join('') +
        `</tbody></table>`;
}

// A segmented run's events come from its segment runs; each is labelled with its segment.
function renderTimeline(events, runId, job) {
    const segOf = {};
    (job && Array.isArray(job.segments) ? job.segments : []).forEach(s => {
        if (s.runId) segOf[s.runId] = `Segment ${s.index + 1}${s.name ? ' (' + s.name + ')' : ''}`;
    });
    if (!events || events.length === 0) {
        return `<div class="notice notice-warning">
            No lifecycle events for this run. The job may still be queued (no worker has picked
            it up yet), or the Run ID is wrong.
        </div>`;
    }

    return `<div class="timeline">` +
        events.map((ev, i) => {
            const dotCls = tlDotClass(ev.eventType);
            const isLast = i === events.length - 1;
            const from   = ev.runId && ev.runId !== runId
                ? ' · ' + esc(segOf[ev.runId] || 'Segment run ' + shortId(ev.runId)) : '';
            return `
            <div class="timeline-item">
                ${!isLast ? '<div class="tl-track"></div>' : ''}
                <div class="tl-dot ${dotCls}"></div>
                <div class="tl-body">
                    <div class="tl-event">${esc(ev.eventType)}</div>
                    <div class="tl-time">${fmtDate(ev.occurredAt)}${ev.workerId ? ' · Worker: ' + esc(ev.workerId) : ''}${from}</div>
                    ${ev.metadata ? `<pre class="tl-meta">${esc(ev.metadata)}</pre>` : ''}
                </div>
            </div>`;
        }).join('') + `</div>`;
}

async function loadLogs(runId) {
    runId = (runId || document.getElementById('logs-run-id').value).trim();
    if (!runId) { toast('Paste a Run ID first', true); return; }

    document.getElementById('logs-run-id').value = runId;
    const level     = document.getElementById('logs-level-filter').value;
    const container = document.getElementById('logs-content');
    container.innerHTML = `<div class="notice notice-info">Loading…</div>`;

    // Both are fetched together: a run that failed has a reason in one and a shape in the other.
    const [logs, events, job] = await Promise.all([
        api(`/admin/logs/${encodeURIComponent(runId)}` + (level ? `?level=${encodeURIComponent(level)}` : ''))
            .catch(e => ({ error: e.message })),
        api(`/admin/telemetry/${encodeURIComponent(runId)}`).catch(e => ({ error: e.message })),
        api(`/jobs/${encodeURIComponent(runId)}`).catch(() => null),
    ]);

    if (logs.error && events.error) {
        container.innerHTML = `<div class="notice notice-error">Error: ${esc(logs.error)}</div>`;
        return;
    }

    const logSection = logs.error
        ? `<div class="notice notice-error">Could not load run logs: ${esc(logs.error)}</div>`
        : renderRunLogs(logs.logs);

    container.innerHTML = `
        ${renderSegments(job && job.segments, job)}
        <h3 class="logs-heading">What the runtimes reported</h3>
        ${logSection}
        <h3 class="logs-heading">Run lifecycle</h3>
        ${events.error
            ? `<div class="notice notice-error">Could not load the timeline: ${esc(events.error)}</div>`
            : renderTimeline(events, runId, job)}`;
}

function openLogs(runId) {
    switchTab('logs');
    loadLogs(runId);
}

// ── Cancel modal ──────────────────────────────────────────────────────────────
let _cancelRunId = null;

function promptCancel(runId) {
    _cancelRunId = runId;
    document.getElementById('cancel-run-id-label').textContent = 'Run ID: ' + runId;
    document.getElementById('cancel-requested-by').value = '';
    document.getElementById('cancel-overlay').classList.add('visible');
    setTimeout(() => document.getElementById('cancel-requested-by').focus(), 50);
}

document.getElementById('cancel-dismiss').addEventListener('click', () => {
    document.getElementById('cancel-overlay').classList.remove('visible');
});

document.getElementById('cancel-confirm').addEventListener('click', async () => {
    const by = document.getElementById('cancel-requested-by').value.trim();
    if (!by) { toast('Please enter your name or reason', true); return; }

    document.getElementById('cancel-overlay').classList.remove('visible');

    try {
        await api(`/jobs/${encodeURIComponent(_cancelRunId)}/cancel`, {
            method: 'POST',
            body: JSON.stringify({ requestedBy: by }),
        });
        toast('Job cancelled');
        loadJobs();
        loadOverview();
    } catch (e) {
        toast('Cancel failed: ' + e.message, true);
    }
});

// Close modal on overlay click
document.getElementById('cancel-overlay').addEventListener('click', e => {
    if (e.target === e.currentTarget)
        document.getElementById('cancel-overlay').classList.remove('visible');
});

// ── Run modal ─────────────────────────────────────────────────────────────
let _runArtifactId = null, _runVersion = null;

function promptRun(artifactId, version) {
    _runArtifactId = artifactId;
    _runVersion    = version;
    document.getElementById('run-artifact-label').textContent =
        `Artifact: ${artifactId}  ·  Version: ${version}`;
    document.getElementById('run-trigger-type').value = 'Manual';
    updateRunButton();
    document.getElementById('run-overlay').classList.add('visible');
}

// "Scheduled" does not start a job: it opens the New Schedule form for this script and version.
function updateRunButton() {
    const scheduled = document.getElementById('run-trigger-type').value === 'Scheduled';
    document.getElementById('run-confirm').textContent = scheduled ? 'Set schedule…' : '▶ Submit Job';
}
document.getElementById('run-trigger-type').addEventListener('change', updateRunButton);

document.getElementById('run-dismiss').addEventListener('click', () => {
    document.getElementById('run-overlay').classList.remove('visible');
});

document.getElementById('run-overlay').addEventListener('click', e => {
    if (e.target === e.currentTarget)
        document.getElementById('run-overlay').classList.remove('visible');
});

document.getElementById('run-confirm').addEventListener('click', async () => {
    const triggerType = document.getElementById('run-trigger-type').value;
    document.getElementById('run-overlay').classList.remove('visible');
    if (triggerType === 'Scheduled') {
        switchTab('schedules');
        openScheduleModal(null, { artifactId: _runArtifactId, version: _runVersion });
        return;
    }
    try {
        const result = await api('/jobs', {
            method: 'POST',
            body: JSON.stringify({
                schemaVersion:    '1',
                scriptArtifactId: _runArtifactId,
                scriptVersion:    _runVersion,
                triggerType,
            }),
        });
        toast(`Job queued — Run ID: ${result.runId || '?'}`);
        // Show every state, not just Queued: a job that a worker picks up straight away is
        // Running before the list first draws, and filtering to Queued hides it.
        switchTab('jobs', '');
    } catch (e) {
        toast('Failed to submit job: ' + e.message, true);
    }
});

// ── Schedules tab ─────────────────────────────────────────────────────────────
// Upcoming: every schedule, the one that fires soonest first. The server does the sorting; a
// schedule that is switched off has no next run and comes last. Completed: the runs schedules
// started that have finished, most recently finished first.
let _schedules    = [];     // the upcoming list as last loaded, for the edit form
let _artifactList = [];     // published scripts, for the form
let _schedEditing = null;   // the schedule being edited, or null when creating one

function relTime(iso) {
    if (!iso) return '';
    const secs = Math.round((new Date(iso).getTime() - Date.now()) / 1000);
    if (secs <= 0)  return 'due now';
    if (secs < 90)  return 'in ' + secs + ' s';
    const mins = Math.round(secs / 60);
    if (mins < 90)  return 'in ' + mins + ' min';
    const hrs = Math.floor(mins / 60), rest = mins % 60;
    if (hrs < 48)   return 'in ' + hrs + ' h' + (rest ? ' ' + rest + ' min' : '');
    return 'in ' + Math.round(hrs / 24) + ' days';
}

// ── Schedule timetables in plain words ────────────────────────────────────────
// The form offers Once, Every few minutes, Hourly, Daily, Weekly, Monthly, Yearly and Advanced.
// Every choice but Once and Advanced is turned into a five-field cron expression (all the
// orchestrator stores), and a stored expression is read back into the choices when it is one the
// form writes. Anything else stays as it is, under Advanced.
const SCHED_DAY_NAMES   = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const SCHED_MONTH_NAMES = ['January', 'February', 'March', 'April', 'May', 'June', 'July',
                           'August', 'September', 'October', 'November', 'December'];
const SCHED_MONTH_DAYS  = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
const SCHED_EVERY_MIN   = [1, 2, 5, 10, 15, 20, 30];
const SCHED_EVERY_HOUR  = [1, 2, 3, 4, 6, 8, 12];

function pad2(n) { return String(n).padStart(2, '0'); }
function ordinal(n) {
    const s = ['th', 'st', 'nd', 'rd'], v = n % 100;
    return n + (s[(v - 20) % 10] || s[v] || s[0]);
}
function joinWords(list) {
    return list.length < 2 ? list.join('') : list.slice(0, -1).join(', ') + ' and ' + list[list.length - 1];
}

// A builder is { kind, every, minute, hour, weekdays, days, day, month }; fields a kind does not
// use are ignored. Returns the cron expression, or throws a message for the form.
function buildCron(b) {
    const okTime = Number.isInteger(b.hour) && b.hour >= 0 && b.hour <= 23 &&
                   Number.isInteger(b.minute) && b.minute >= 0 && b.minute <= 59;
    switch (b.kind) {
    case 'minutes':
        return b.every === 1 ? '* * * * *' : `*/${b.every} * * * *`;
    case 'hourly':
        if (!(Number.isInteger(b.minute) && b.minute >= 0 && b.minute <= 59)) throw 'The minute must be a whole number from 0 to 59.';
        return `${b.minute} ${b.every === 1 ? '*' : '*/' + b.every} * * *`;
    case 'daily':
        if (!okTime) throw 'Choose the time to run.';
        return `${b.minute} ${b.hour} * * ${b.weekdays ? '1-5' : '*'}`;
    case 'weekly':
        if (!okTime) throw 'Choose the time to run.';
        if (!b.days.length) throw 'Tick at least one day.';
        return `${b.minute} ${b.hour} * * ${[...b.days].sort((x, y) => x - y).join(',')}`;
    case 'monthly':
        if (!okTime) throw 'Choose the time to run.';
        return `${b.minute} ${b.hour} ${b.day} * *`;
    case 'yearly':
        if (!okTime) throw 'Choose the time to run.';
        if (b.day > SCHED_MONTH_DAYS[b.month - 1])
            throw `${SCHED_MONTH_NAMES[b.month - 1]} has no ${ordinal(b.day)}.`;
        return `${b.minute} ${b.hour} ${b.day} ${b.month} *`;
    }
    throw 'Choose how often the schedule runs.';
}

// The builder for a cron expression the form writes, or null for any other expression.
function cronToBuilder(expr) {
    const f = String(expr || '').split(' ');
    if (f.length !== 5) return null;
    const [mi, h, dom, mon, dow] = f;
    const num = s => /^\d+$/.test(s), step = s => /^\*\/\d+$/.test(s);
    let b = null;
    if (h === '*' && dom === '*' && mon === '*' && dow === '*') {
        if (mi === '*')          b = { kind: 'minutes', every: 1 };
        else if (step(mi))       b = { kind: 'minutes', every: +mi.slice(2) };
        else if (num(mi))        b = { kind: 'hourly', every: 1, minute: +mi };
    } else if (num(mi) && step(h) && dom === '*' && mon === '*' && dow === '*') {
        b = { kind: 'hourly', every: +h.slice(2), minute: +mi };
    } else if (num(mi) && num(h) && dom === '*' && mon === '*') {
        if (dow === '*')        b = { kind: 'daily', minute: +mi, hour: +h, weekdays: false };
        else if (dow === '1-5') b = { kind: 'daily', minute: +mi, hour: +h, weekdays: true };
        else if (/^[0-6](,[0-6])*$/.test(dow))
            b = { kind: 'weekly', minute: +mi, hour: +h, days: dow.split(',').map(Number) };
    } else if (num(mi) && num(h) && num(dom) && dow === '*') {
        if (mon === '*')        b = { kind: 'monthly', minute: +mi, hour: +h, day: +dom };
        else if (num(mon))      b = { kind: 'yearly',  minute: +mi, hour: +h, day: +dom, month: +mon };
    }
    if (!b) return null;
    if (b.kind === 'minutes' && !SCHED_EVERY_MIN.includes(b.every))  return null;
    if (b.kind === 'hourly'  && !SCHED_EVERY_HOUR.includes(b.every)) return null;
    if ('day' in b && (b.day < 1 || b.day > 31))       return null;
    if ('month' in b && (b.month < 1 || b.month > 12)) return null;
    try { return buildCron(b) === expr ? b : null; } catch { return null; }
}

// One line in plain words for a builder.
function describeBuilder(b) {
    const at = () => ` at ${pad2(b.hour)}:${pad2(b.minute)}`;
    switch (b.kind) {
    case 'minutes': return b.every === 1 ? 'Every minute' : `Every ${b.every} minutes`;
    case 'hourly': {
        const past = b.minute === 0 ? 'on the hour' : `at ${b.minute} minute${b.minute === 1 ? '' : 's'} past the hour`;
        return (b.every === 1 ? 'Every hour, ' : `Every ${b.every} hours, `) + past;
    }
    case 'daily':  return (b.weekdays ? 'Monday to Friday' : 'Every day') + at();
    case 'weekly': {
        const order = [1, 2, 3, 4, 5, 6, 0].filter(d => b.days.includes(d));
        return 'Every ' + joinWords(order.map(d => SCHED_DAY_NAMES[d])) + at();
    }
    case 'monthly': return `On the ${ordinal(b.day)} of every month` + at();
    case 'yearly':  return `Every year on ${b.day} ${SCHED_MONTH_NAMES[b.month - 1]}` + at();
    }
    return '';
}

function describeOnce(at) {
    const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(at || '');
    if (!m) return 'Once';
    return `Once, on ${+m[3]} ${SCHED_MONTH_NAMES[+m[2] - 1].slice(0, 3)} ${m[1]} at ${m[4]}:${m[5]}`;
}

// What a schedule's timetable looks like in a list, in plain words. An expression the form does
// not write is shown as it is.
function scheduleWhen(s) {
    if (s.runOnceAt) return describeOnce(s.runOnceAt);
    const b = cronToBuilder(s.cronExpression);
    return b ? describeBuilder(b) : 'Cron: ' + s.cronExpression;
}

// ── Next run times, for the preview under the form ────────────────────────────
// Times are wall-clock times in the schedule's time zone, the way the orchestrator reads them.
const SCHED_CRON_NAMES = {
    month: ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'],
    dow:   ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'],
};
const SCHED_DESCRIPTORS = {
    '@yearly': '0 0 1 1 *', '@annually': '0 0 1 1 *', '@monthly': '0 0 1 * *',
    '@weekly': '0 0 * * 0', '@daily': '0 0 * * *', '@midnight': '0 0 * * *', '@hourly': '0 * * * *',
};

function cronField(text, lo, hi, names, nameBase) {
    const set = new Set();
    let star = false;
    const val = s => {
        const i = names ? names.indexOf(s.toLowerCase()) : -1;
        if (i >= 0) return i + nameBase;
        if (!/^\d+$/.test(s)) throw new Error('bad');
        return +s;
    };
    for (const part of text.split(',')) {
        const [rng, stepText] = part.split('/');
        const step = stepText === undefined ? 1 : +stepText;
        if (!(Number.isInteger(step) && step >= 1)) throw new Error('bad');
        let a, b;
        if (rng === '*' || rng === '?') { a = lo; b = hi; if (step === 1) star = true; }
        else {
            const [x, y] = rng.split('-');
            a = val(x);
            b = y === undefined ? (stepText === undefined ? a : hi) : val(y);
        }
        if (a < lo || b > hi || a > b) throw new Error('bad');
        for (let i = a; i <= b; i += step) set.add(i);
    }
    return { set, star };
}

// The next `count` run times of a cron expression, as Date objects whose UTC fields hold the
// wall-clock time in `zone`. Returns null when the expression or the zone cannot be read here.
function nextCronRuns(expr, zone, count) {
    let text = String(expr || '').trim();
    text = SCHED_DESCRIPTORS[text.toLowerCase()] || text;
    const f = text.split(/\s+/);
    if (f.length !== 5) return null;
    let mi, h, dom, mon, dow;
    try {
        mi  = cronField(f[0], 0, 59);
        h   = cronField(f[1], 0, 23);
        dom = cronField(f[2], 1, 31);
        mon = cronField(f[3], 1, 12, SCHED_CRON_NAMES.month, 1);
        dow = cronField(f[4], 0, 6,  SCHED_CRON_NAMES.dow, 0);
    } catch { return null; }
    const now = wallNow(zone);
    if (!now) return null;
    const hours = [...h.set].sort((a, b) => a - b), mins = [...mi.set].sort((a, b) => a - b);
    const out = [];
    const day = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()));
    for (let i = 0; i < 366 * 5 && out.length < count; i++, day.setUTCDate(day.getUTCDate() + 1)) {
        if (!mon.set.has(day.getUTCMonth() + 1)) continue;
        const d1 = dom.set.has(day.getUTCDate()), d2 = dow.set.has(day.getUTCDay());
        if (!((dom.star || dow.star) ? d1 && d2 : d1 || d2)) continue;
        for (const hh of hours) {
            for (const mm of mins) {
                const t = new Date(day.getTime() + (hh * 60 + mm) * 60000);
                if (t > now) { out.push(t); if (out.length >= count) return out; }
            }
        }
    }
    return out;
}

// The current wall-clock time in a time zone, in the UTC fields of a Date; null for an unknown zone.
function wallNow(zone) {
    try {
        const parts = {};
        new Intl.DateTimeFormat('en-US', {
            timeZone: zone || 'UTC', hourCycle: 'h23', year: 'numeric', month: 'numeric',
            day: 'numeric', hour: 'numeric', minute: 'numeric',
        }).formatToParts(new Date()).forEach(p => { parts[p.type] = p.value; });
        return new Date(Date.UTC(+parts.year, +parts.month - 1, +parts.day, +parts.hour, +parts.minute));
    } catch { return null; }
}

function fmtWall(t) {
    return `${SCHED_DAY_NAMES[t.getUTCDay()].slice(0, 3)} ${t.getUTCDate()} ` +
           `${SCHED_MONTH_NAMES[t.getUTCMonth()].slice(0, 3)} ${t.getUTCFullYear()}, ` +
           `${pad2(t.getUTCHours())}:${pad2(t.getUTCMinutes())}`;
}

async function loadSchedules() {
    const view = document.getElementById('sched-view').value;
    document.getElementById('sched-upcoming-wrap').style.display  = view === 'upcoming'  ? '' : 'none';
    document.getElementById('sched-completed-wrap').style.display = view === 'completed' ? '' : 'none';
    document.getElementById('sched-limit-wrap').style.display     = view === 'completed' ? '' : 'none';
    if (view === 'completed') { await loadCompletedSchedules(); return; }

    let items;
    try { items = await api('/admin/schedules?view=upcoming'); }
    catch (e) { toast('Failed to load schedules: ' + e.message, true); return; }
    _schedules = items;

    const tbody = document.getElementById('sched-upcoming-body');
    document.getElementById('sched-count').textContent =
        items.length ? `${items.length} schedule${items.length === 1 ? '' : 's'}, soonest first` : '';
    if (items.length === 0) {
        tbody.innerHTML = `<tr class="empty-row"><td colspan="8">No schedules yet. Use “New schedule” to create one.</td></tr>`;
        return;
    }

    tbody.innerHTML = items.map(s => {
        const status = (s.enabled
            ? `<span class="badge b-AVAILABLE">SCHEDULED</span>`
            : `<span class="badge b-OFFLINE">DISABLED</span>`)
            + (s.activeRunState ? ` ${badge(s.activeRunState)}` : '');
        const next = s.enabled && s.nextRunAt
            ? `<div class="sched-when" title="${esc(s.nextRunAt)} (UTC)">${esc(s.nextRunLocal || fmtDate(s.nextRunAt))}</div>
               <div class="sched-sub">${esc(relTime(s.nextRunAt))}</div>`
            : '—';
        const last = s.lastFireAt
            ? `<div>${fmtDate(s.lastFireAt)}</div>
               <div class="sched-sub" title="${esc(s.lastError || '')}">${s.lastStatus ? badge(String(s.lastStatus).toUpperCase()) : ''}
                 ${s.lastRunId ? `<button class="link-id" onclick="openLogs('${esc(s.lastRunId)}')" title="${esc(s.lastRunId)}">${shortId(s.lastRunId)}</button>` : ''}</div>`
            : '—';
        return `
        <tr>
            <td>${next}</td>
            <td>${esc(s.artifactId)}</td>
            <td><code>${esc(s.version)}</code></td>
            <td class="sched-desc" title="${esc(s.cronExpression || s.runOnceAt || '')}">${esc(scheduleWhen(s))}</td>
            <td>${esc(s.timeZone)}</td>
            <td style="white-space:nowrap">${status}</td>
            <td>${last}</td>
            <td class="row-actions">
                <button class="btn btn-sm btn-secondary" onclick="openScheduleModal('${esc(s.scheduleId)}')">Edit</button>
                <button class="btn btn-sm btn-outline-danger" title="Delete this schedule"
                        onclick="promptDeleteSchedule('${esc(s.scheduleId)}')">Delete</button>
            </td>
        </tr>`;
    }).join('');
}

async function loadCompletedSchedules() {
    const limit = parseInt(document.getElementById('sched-limit').value, 10) || 50;
    let data;
    try { data = await api('/admin/schedules/completed?limit=' + Math.min(Math.max(limit, 1), 200)); }
    catch (e) { toast('Failed to load completed runs: ' + e.message, true); return; }

    const tbody = document.getElementById('sched-completed-body');
    document.getElementById('sched-count').textContent =
        data.total ? `Showing ${data.items.length} of ${data.total}, most recently finished first` : '';
    if (!data.items || data.items.length === 0) {
        tbody.innerHTML = `<tr class="empty-row"><td colspan="7">No scheduled run has finished yet</td></tr>`;
        return;
    }
    tbody.innerHTML = data.items.map(r => {
        const sched = r.scheduleExists
            ? `<span title="${esc(r.cronExpression || r.runOnceAt || '')}">${esc(scheduleWhen(r))}</span> <span class="sched-sub">${esc(r.timeZone)}</span>`
            : `<span class="sched-sub">schedule deleted</span>`;
        return `
        <tr>
            <td>${fmtDate(r.scheduledFor || r.queuedAt)}</td>
            <td>${fmtDate(r.finishedAt)}</td>
            <td>${esc(r.artifactId)}</td>
            <td><code>${esc(r.version)}</code></td>
            <td>${sched}</td>
            <td>${badge(r.state)}</td>
            <td><button class="link-id" onclick="openLogs('${esc(r.runId)}')" title="${esc(r.runId)}">${shortId(r.runId)}</button></td>
        </tr>`;
    }).join('');
}

// ── Schedule form (create and edit) ───────────────────────────────────────────
async function ensureArtifacts() {
    const data = await api('/artifacts');
    _artifactList = (data.artifacts || []).filter(a => !a.isDeleted);
}

function fillZones() {
    const list = document.getElementById('sched-zones');
    if (list.children.length) return;
    let zones;
    try { zones = Intl.supportedValuesOf('timeZone'); }
    catch { zones = ['Asia/Kolkata', 'Asia/Singapore', 'Europe/London', 'America/New_York', 'America/Los_Angeles', 'Australia/Sydney']; }
    if (!zones.includes('UTC')) zones.unshift('UTC');
    list.innerHTML = zones.map(z => `<option value="${esc(z)}"></option>`).join('');
}

function fillVersionOptions(artifactId, selected) {
    const sel = document.getElementById('sched-version');
    const versions = _artifactList.filter(a => a.artifactId === artifactId).map(a => a.version);
    if (selected && !versions.includes(selected)) versions.unshift(selected);
    sel.innerHTML = versions.map(v => `<option value="${esc(v)}">${esc(v)}</option>`).join('');
    sel.value = selected || versions[0] || '';
}

// preset ({artifactId, version}) chooses the script and version of a new schedule, when the form
// is opened from a script's Run button with the trigger type Scheduled.
async function openScheduleModal(scheduleId, preset) {
    try { await ensureArtifacts(); }
    catch (e) { toast('Failed to load scripts: ' + e.message, true); return; }
    fillZones();

    const s = scheduleId ? _schedules.find(x => x.scheduleId === scheduleId) : null;
    _schedEditing = s || null;
    const artSel = document.getElementById('sched-artifact');

    if (s) {
        document.getElementById('sched-modal-title').textContent = 'Edit Schedule';
        document.getElementById('sched-modal-sub').textContent   = s.scheduleId;
        const label = (_artifactList.find(a => a.artifactId === s.artifactId) || {}).name || s.artifactId;
        artSel.innerHTML = `<option value="${esc(s.artifactId)}">${esc(label)}</option>`;
        artSel.disabled  = true;               // a schedule's script cannot be changed, only its version
        fillVersionOptions(s.artifactId, s.version);
        setScheduleBuilder(s.runOnceAt ? null : cronToBuilder(s.cronExpression));
        if (s.runOnceAt) document.getElementById('sched-kind').value = 'once';
        else if (!cronToBuilder(s.cronExpression)) document.getElementById('sched-kind').value = 'cron';
        document.getElementById('sched-once').value    = s.runOnceAt || '';
        document.getElementById('sched-cron').value    = s.cronExpression || '';
        document.getElementById('sched-zone').value    = s.timeZone;
        document.getElementById('sched-overlap').value = s.overlapPolicy;
        document.getElementById('sched-grace').value   = s.graceSeconds;
        document.getElementById('sched-enabled').checked = s.enabled;
        document.getElementById('sched-params').value  =
            Object.keys(s.params || {}).length ? JSON.stringify(s.params, null, 2) : '';
    } else {
        document.getElementById('sched-modal-title').textContent = 'New Schedule';
        document.getElementById('sched-modal-sub').textContent   = 'Runs a published script on a timetable.';
        const ids = [...new Set(_artifactList.map(a => a.artifactId))];
        artSel.innerHTML = ids.map(id => {
            const a = _artifactList.find(x => x.artifactId === id);
            return `<option value="${esc(id)}">${esc(a.name || id)}</option>`;
        }).join('');
        artSel.disabled = false;
        if (preset && ids.includes(preset.artifactId)) artSel.value = preset.artifactId;
        fillVersionOptions(artSel.value, preset && artSel.value === preset.artifactId ? preset.version : null);
        setScheduleBuilder(null);
        document.getElementById('sched-once').value    = '';
        document.getElementById('sched-cron').value    = '';
        document.getElementById('sched-zone').value    = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
        document.getElementById('sched-overlap').value = 'skip';
        document.getElementById('sched-grace').value   = 900;
        document.getElementById('sched-enabled').checked = true;
        document.getElementById('sched-params').value  = '';
    }
    document.getElementById('sched-error').textContent = '';
    _schedPrevKind = document.getElementById('sched-kind').value;
    showScheduleKind();
    document.getElementById('sched-overlay').classList.add('visible');
    document.getElementById('sched-kind').focus();
}

let _schedPrevKind = null;   // the choice before the last change, to fill Advanced from it

function fillScheduleSelects() {
    const day = document.getElementById('sched-day');
    if (day.children.length) return;
    day.innerHTML = Array.from({ length: 31 }, (_, i) =>
        `<option value="${i + 1}">${ordinal(i + 1)}</option>`).join('');
    document.getElementById('sched-month').innerHTML = SCHED_MONTH_NAMES.map((m, i) =>
        `<option value="${i + 1}">${m}</option>`).join('');
}

// Puts a builder's values in the form; null sets the defaults (Daily at 09:00).
function setScheduleBuilder(b) {
    fillScheduleSelects();
    const d = { kind: 'daily', every: 1, minute: 0, hour: 9, weekdays: false, days: [1], day: 1, month: 1, ...(b || {}) };
    document.getElementById('sched-kind').value = d.kind;
    document.getElementById('sched-min-every').value  = String(d.kind === 'minutes' ? d.every : 15);
    document.getElementById('sched-hour-every').value = String(d.kind === 'hourly' ? d.every : 1);
    document.getElementById('sched-hour-minute').value = d.minute;
    document.getElementById('sched-daily-days').value = d.weekdays ? 'weekdays' : 'all';
    document.querySelectorAll('#sched-week-days input').forEach(c => { c.checked = d.days.includes(+c.value); });
    document.getElementById('sched-day').value   = String(d.day);
    document.getElementById('sched-month').value = String(d.month);
    document.getElementById('sched-time').value  = `${pad2(d.hour)}:${pad2(d.minute)}`;
}

// The builder the form shows now (for every kind but Once and Advanced).
function readScheduleBuilder(kind) {
    const time = /^(\d{1,2}):(\d{2})/.exec(document.getElementById('sched-time').value);
    const b = {
        kind,
        hour:   time ? +time[1] : NaN,
        minute: time ? +time[2] : NaN,
        day:    +document.getElementById('sched-day').value,
        month:  +document.getElementById('sched-month').value,
        weekdays: document.getElementById('sched-daily-days').value === 'weekdays',
        days: [...document.querySelectorAll('#sched-week-days input:checked')].map(c => +c.value),
    };
    if (kind === 'minutes') b.every = +document.getElementById('sched-min-every').value;
    if (kind === 'hourly') {
        b.every  = +document.getElementById('sched-hour-every').value;
        const m  = document.getElementById('sched-hour-minute').value.trim();
        b.minute = /^\d+$/.test(m) ? +m : NaN;
    }
    return b;
}

// The cron expression the form stands for, or throws a message. Not called for Once.
function scheduleCronFromForm() {
    const kind = document.getElementById('sched-kind').value;
    if (kind === 'cron') {
        const expr = document.getElementById('sched-cron').value.trim();
        if (!expr) throw 'Enter a cron expression.';
        return expr;
    }
    return buildCron(readScheduleBuilder(kind));
}

const SCHED_ROWS = {
    once:    ['once'],
    minutes: ['min'],
    hourly:  ['hour'],
    daily:   ['daily', 'time'],
    weekly:  ['week', 'time'],
    monthly: ['day', 'time'],
    yearly:  ['month', 'day', 'time'],
    cron:    ['cron'],
};

function showScheduleKind() {
    const kind = document.getElementById('sched-kind').value;
    // Switching to Advanced starts from the expression of the choices made so far.
    if (kind === 'cron' && _schedPrevKind && !['cron', 'once'].includes(_schedPrevKind)) {
        try { document.getElementById('sched-cron').value = buildCron(readScheduleBuilder(_schedPrevKind)); } catch { /* keep */ }
    }
    _schedPrevKind = kind;
    const shown = SCHED_ROWS[kind] || [];
    ['once', 'min', 'hour', 'daily', 'week', 'month', 'day', 'time', 'cron'].forEach(r => {
        document.getElementById(`sched-${r}-row`).style.display = shown.includes(r) ? '' : 'none';
    });
    updateSchedulePreview();
}

// The summary line and the next run times under the form.
function updateSchedulePreview() {
    const kind    = document.getElementById('sched-kind').value;
    const zone    = document.getElementById('sched-zone').value.trim() || 'UTC';
    const summary = document.getElementById('sched-summary');
    const preview = document.getElementById('sched-preview');
    const dayHint = document.getElementById('sched-day-hint');

    const day = +document.getElementById('sched-day').value, month = +document.getElementById('sched-month').value;
    dayHint.textContent =
        kind === 'monthly' && day > 28 ? `Months without a ${ordinal(day)} are skipped.` :
        kind === 'yearly' && month === 2 && day === 29 ? 'Runs only in leap years.' : '';

    if (kind === 'once') {
        const at = document.getElementById('sched-once').value;
        summary.textContent = at ? describeOnce(at) + ` (${zone}), then switches itself off` : 'Choose the date and time to run.';
        preview.textContent = '';
        return;
    }
    let expr;
    try { expr = scheduleCronFromForm(); }
    catch (msg) { summary.textContent = String(msg); preview.textContent = ''; return; }

    const b = kind === 'cron' ? cronToBuilder(expr) : readScheduleBuilder(kind);
    summary.textContent = (b ? describeBuilder(b) : 'Cron: ' + expr) + ` (${zone})`;
    const runs = nextCronRuns(expr, zone, 5);
    preview.textContent =
        runs === null ? (kind === 'cron' ? 'The next run times cannot be shown for this expression; the orchestrator checks it on save.' : '') :
        runs.length   ? 'Next runs: ' + runs.map(fmtWall).join('  ·  ') :
                        'This timetable has no run in the next five years.';
}

function closeScheduleModal() {
    document.getElementById('sched-overlay').classList.remove('visible');
    _schedEditing = null;
}

function sameParams(a, b) {
    const ka = Object.keys(a || {}).sort(), kb = Object.keys(b || {}).sort();
    return ka.length === kb.length && ka.every((k, i) => k === kb[i] && a[k] === b[k]);
}

async function saveSchedule() {
    const err = document.getElementById('sched-error');
    err.textContent = '';

    let params = {};
    const raw = document.getElementById('sched-params').value.trim();
    if (raw) {
        try { params = JSON.parse(raw); }
        catch { err.textContent = 'Parameters must be valid JSON, for example {"sheetName": "Sheet1"}.'; return; }
        if (params === null || typeof params !== 'object' || Array.isArray(params) ||
            Object.values(params).some(v => typeof v !== 'string')) {
            err.textContent = 'Parameters must be a JSON object whose values are all text, for example {"sheetName": "Sheet1"}.';
            return;
        }
    }

    const once = document.getElementById('sched-kind').value === 'once';
    let cronExpression = '';
    if (!once) {
        try { cronExpression = scheduleCronFromForm(); }
        catch (msg) { err.textContent = String(msg); return; }
    }
    const form = {
        cronExpression,
        runOnceAt:      once ? document.getElementById('sched-once').value.slice(0, 16) : '',
        timeZone:       document.getElementById('sched-zone').value.trim(),
        version:        document.getElementById('sched-version').value,
        overlapPolicy:  document.getElementById('sched-overlap').value,
        graceSeconds:   parseInt(document.getElementById('sched-grace').value, 10),
        enabled:        document.getElementById('sched-enabled').checked,
        params,
    };
    if (once && !form.runOnceAt)      { err.textContent = 'Choose the date and time to run.'; return; }
    if (!form.timeZone)       { err.textContent = 'Enter a time zone, for example Asia/Kolkata.'; return; }
    if (Number.isNaN(form.graceSeconds)) { err.textContent = 'Grace must be a number of seconds.'; return; }

    try {
        if (_schedEditing) {
            // Send only what changed: changing the expression or the time zone restarts the next
            // run from now, which editing a parameter should not do.
            const cur = _schedEditing, patch = {};
            if (once) {
                if (form.runOnceAt !== (cur.runOnceAt || '')) patch.runOnceAt = form.runOnceAt;
            } else if (form.cronExpression !== cur.cronExpression) {
                patch.cronExpression = form.cronExpression;
            }
            if (form.timeZone       !== cur.timeZone)       patch.timeZone       = form.timeZone;
            if (form.version        !== cur.version)        patch.version        = form.version;
            if (form.overlapPolicy  !== cur.overlapPolicy)  patch.overlapPolicy  = form.overlapPolicy;
            if (form.graceSeconds   !== cur.graceSeconds)   patch.graceSeconds   = form.graceSeconds;
            if (form.enabled        !== cur.enabled)        patch.enabled        = form.enabled;
            if (!sameParams(form.params, cur.params))       patch.params         = form.params;
            if (Object.keys(patch).length === 0) { closeScheduleModal(); toast('No changes to save'); return; }
            await api('/admin/schedules/' + encodeURIComponent(cur.scheduleId),
                      { method: 'PATCH', body: JSON.stringify(patch) });
        } else {
            const body = { ...form, artifactId: document.getElementById('sched-artifact').value };
            if (once) delete body.cronExpression; else delete body.runOnceAt;
            await api('/admin/schedules', {
                method: 'POST',
                body: JSON.stringify(body),
            });
        }
    } catch (e) {
        err.textContent = e.message;            // the server's own words: a bad cron, an unknown zone
        return;
    }
    closeScheduleModal();
    toast('Schedule saved');
    loadSchedules();
}

// ── Delete schedule ───────────────────────────────────────────────────────────
let _delScheduleId = null;

function promptDeleteSchedule(scheduleId) {
    const s = _schedules.find(x => x.scheduleId === scheduleId);
    _delScheduleId = scheduleId;
    document.getElementById('sched-delete-label').textContent = s
        ? `${s.artifactId} ${s.version}, ${scheduleWhen(s)} (${s.timeZone})`
        : scheduleId;
    document.getElementById('sched-delete-overlay').classList.add('visible');
}

function closeDeleteSchedule() {
    document.getElementById('sched-delete-overlay').classList.remove('visible');
    _delScheduleId = null;
}

async function confirmDeleteSchedule() {
    if (!_delScheduleId) return;
    const id = _delScheduleId;
    try { await api('/admin/schedules/' + encodeURIComponent(id), { method: 'DELETE' }); }
    catch (e) { toast('Delete failed: ' + e.message, true); return; }
    closeDeleteSchedule();
    toast('Schedule deleted');
    loadSchedules();
}

// ── Tab switching ─────────────────────────────────────────────────────────────
const TAB_TITLES = {
    overview: 'Overview', jobs: 'Jobs', schedules: 'Schedules', artifacts: 'Artifacts', workers: 'Workers', logs: 'Logs',
    secrets: 'Secrets', groups: 'Groups', users: 'Users', password: 'Change password'
};
let currentTab = 'overview';

function switchTab(tab, stateFilter) {
    currentTab = tab;

    document.querySelectorAll('.nav-link').forEach(l =>
        l.classList.toggle('active', l.dataset.tab === tab));
    document.querySelectorAll('.tab-pane').forEach(p =>
        p.classList.toggle('active', p.id === 'tab-' + tab));

    document.getElementById('page-title').textContent = TAB_TITLES[tab] || tab;

    if (stateFilter !== undefined) {
        const sel = document.getElementById('jobs-state-filter');
        if (sel) sel.value = stateFilter;
    }

    refreshTab(tab);
}

function refreshTab(tab) {
    switch (tab) {
        case 'overview':  loadOverview();  break;
        case 'jobs':      loadJobs();      break;
        case 'schedules': loadSchedules(); break;
        case 'artifacts': loadArtifacts(); break;
        case 'workers':   loadWorkers();   break;
        case 'secrets':   loadSecretsPage(); break;
        case 'groups':    loadGroupsPage();  break;
        case 'users':     loadUsers();     break;
    }
}

// ── XSS helper ────────────────────────────────────────────────────────────────
function esc(s) {
    if (s == null) return '';
    return String(s)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
}

// ── Auto-refresh ──────────────────────────────────────────────────────────────
setInterval(() => {
    checkConn();
    // These pages hold form input or a password the user asked to see: not redrawn on a timer.
    if (!['logs', 'secrets', 'groups', 'users', 'password'].includes(currentTab)) refreshTab(currentTab);
}, 5000);

// ── Wire up buttons ───────────────────────────────────────────────────────────
document.querySelectorAll('.nav-link').forEach(link => {
    link.addEventListener('click', e => { e.preventDefault(); switchTab(link.dataset.tab); });
});

document.getElementById('btn-refresh').addEventListener('click',           () => { checkConn(); refreshTab(currentTab); });
document.getElementById('btn-jobs-refresh').addEventListener('click',      loadJobs);
document.getElementById('btn-artifacts-refresh').addEventListener('click', loadArtifacts);
document.getElementById('btn-workers-refresh').addEventListener('click',   loadWorkers);
document.getElementById('btn-logs-load').addEventListener('click',         () => loadLogs());
document.getElementById('btn-logs-clear').addEventListener('click',        () => {
    document.getElementById('logs-run-id').value = '';
    document.getElementById('logs-content').innerHTML = '';
});

document.getElementById('sched-view').addEventListener('change', loadSchedules);
document.getElementById('sched-limit').addEventListener('change', loadSchedules);
document.getElementById('btn-sched-refresh').addEventListener('click', loadSchedules);
document.getElementById('btn-sched-new').addEventListener('click', () => openScheduleModal(null));
document.getElementById('sched-save').addEventListener('click', saveSchedule);
document.getElementById('sched-kind').addEventListener('change', showScheduleKind);
['sched-once', 'sched-min-every', 'sched-hour-every', 'sched-hour-minute', 'sched-daily-days',
 'sched-month', 'sched-day', 'sched-time', 'sched-cron', 'sched-zone'].forEach(id => {
    const el = document.getElementById(id);
    el.addEventListener('input', updateSchedulePreview);
    el.addEventListener('change', updateSchedulePreview);
});
document.getElementById('sched-week-days').addEventListener('change', updateSchedulePreview);
document.getElementById('sched-dismiss').addEventListener('click', closeScheduleModal);
document.getElementById('sched-overlay').addEventListener('click', e => {
    if (e.target === document.getElementById('sched-overlay')) closeScheduleModal();
});
document.getElementById('sched-artifact').addEventListener('change', e => fillVersionOptions(e.target.value, null));
document.getElementById('sched-delete-dismiss').addEventListener('click', closeDeleteSchedule);
document.getElementById('sched-delete-confirm').addEventListener('click', confirmDeleteSchedule);
document.getElementById('sched-delete-overlay').addEventListener('click', e => {
    if (e.target === document.getElementById('sched-delete-overlay')) closeDeleteSchedule();
});

document.getElementById('jobs-state-filter').addEventListener('change', loadJobs);
document.getElementById('artifacts-show-deleted').addEventListener('change', loadArtifacts);

document.getElementById('logs-run-id').addEventListener('keydown', e => {
    if (e.key === 'Enter') loadLogs();
});

document.getElementById('logs-level-filter').addEventListener('change', () => {
    if (document.getElementById('logs-run-id').value.trim()) loadLogs();
});

// ── Boot ──────────────────────────────────────────────────────────────────────
checkConn();
loadOverview();
