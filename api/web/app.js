'use strict';

// MoMail dashboard. Everything shown is built from DOM nodes and text, never
// from HTML strings: file names, node addresses and error texts come from
// remote systems and must never be interpreted as markup.

/* ======================================================================= */
/* Helpers                                                                  */
/* ======================================================================= */

const $ = (id) => document.getElementById(id);

function el(tag, attrs, ...children) {
    const e = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
        if (v === null || v === undefined || v === false) continue;
        if (k === 'class') e.className = v;
        else if (k === 'text') e.textContent = v;
        else if (k.startsWith('on') && typeof v === 'function') e.addEventListener(k.slice(2), v);
        else if (v === true) e.setAttribute(k, '');
        else e.setAttribute(k, String(v));
    }
    appendAll(e, children);
    return e;
}

function appendAll(parent, children) {
    for (const c of children.flat(Infinity)) {
        if (c === null || c === undefined || c === false) continue;
        parent.appendChild(c instanceof Node ? c : document.createTextNode(String(c)));
    }
}

function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
function setRows(tbody, rows, cols, emptyText) {
    clear(tbody);
    if (!rows.length) {
        tbody.appendChild(el('tr', {}, el('td', { class: 'empty', colspan: cols, text: emptyText })));
        return;
    }
    appendAll(tbody, rows);
}

function fmtBytes(bytes) {
    if (!bytes) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
    const v = bytes / Math.pow(1024, i);
    return (i === 0 ? v : v.toFixed(v < 10 ? 2 : 1)) + ' ' + units[i];
}

function fmtDuration(ms) {
    if (ms < 0 || !isFinite(ms)) return '–';
    const s = Math.floor(ms / 1000);
    if (s < 60) return s + 's';
    const m = Math.floor(s / 60);
    if (m < 60) return m + 'm ' + (s % 60) + 's';
    const h = Math.floor(m / 60);
    if (h < 48) return h + 'h ' + (m % 60) + 'm';
    return Math.floor(h / 24) + 'd ' + (h % 24) + 'h';
}

function fmtUptime(ms) {
    const s = Math.floor(ms / 1000);
    const d = Math.floor(s / 86400);
    const hh = String(Math.floor(s / 3600) % 24).padStart(2, '0');
    const mm = String(Math.floor(s / 60) % 60).padStart(2, '0');
    const ss = String(s % 60).padStart(2, '0');
    return (d > 0 ? d + (d === 1 ? ' day ' : ' days ') : '') + hh + ':' + mm + ':' + ss;
}

const isSet = (t) => t && !t.startsWith('0001-');

function fmtTime(iso) {
    if (!isSet(iso)) return '–';
    const d = new Date(iso);
    const today = new Date();
    if (d.toDateString() === today.toDateString()) return d.toLocaleTimeString();
    return d.toLocaleDateString() + ' ' + d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

function fmtRel(iso) {
    if (!isSet(iso)) return '–';
    const diff = new Date(iso) - Date.now();
    const abs = Math.abs(diff);
    const unit = abs < 90e3 ? [Math.round(abs / 1e3), 's'] : abs < 90 * 60e3 ? [Math.round(abs / 60e3), 'min'] :
        abs < 48 * 3600e3 ? [Math.round(abs / 3600e3), 'h'] : [Math.round(abs / 86400e3), 'days'];
    return diff >= 0 ? 'in ' + unit[0] + ' ' + unit[1] : unit[0] + ' ' + unit[1] + ' ago';
}

function badge(text, color, title) { return el('span', { class: 'badge badge-' + color, title: title, text: text }); }

// shortPath keeps the last two parts of a path; the full path goes in a tooltip.
function shortPath(p) {
    const parts = String(p).split(/[\\/]/).filter(Boolean);
    return parts.length > 2 ? '…/' + parts.slice(-2).join('/') : p;
}

function debounce(fn, ms) {
    let t;
    return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); };
}

/* ======================================================================= */
/* API, dialogs, toasts                                                     */
/* ======================================================================= */

class ApiError extends Error {
    constructor(msg, status) { super(msg); this.status = status; }
}

async function api(path, opts) {
    opts = opts || {};
    const init = { method: opts.method || 'GET', credentials: 'same-origin', headers: {} };
    if (opts.body !== undefined) {
        init.headers['Content-Type'] = 'application/json';
        init.body = JSON.stringify(opts.body);
    }
    const res = await fetch(path, init);
    let data = null;
    try { data = await res.json(); } catch (e) { /* not JSON */ }
    if (res.status === 401) {
        showLogin();
        throw new ApiError('Not signed in', 401);
    }
    if (!res.ok) throw new ApiError((data && data.message) || res.statusText || 'Request failed', res.status);
    return data;
}

function toast(message, kind) {
    const t = el('div', { class: 'toast ' + (kind || ''), role: kind === 'error' ? 'alert' : 'status', text: message });
    $('toasts').appendChild(t);
    setTimeout(() => t.remove(), kind === 'error' ? 8000 : 4000);
}

async function act(promise, okMessage) {
    try {
        const r = await promise;
        if (okMessage !== false) toast(okMessage || (r && r.message) || 'Done', 'ok');
        return r;
    } catch (e) {
        if (e.status !== 401) toast(e.message, 'error');
        return null;
    }
}

// dialog shows a modal and resolves with the value of the button pressed
// ('' when dismissed).
function dialog(title, body, buttons) {
    const dlg = $('dialog');
    $('dialog-title').textContent = title;
    const bodyEl = $('dialog-body');
    clear(bodyEl);
    appendAll(bodyEl, [body]);
    const btns = $('dialog-buttons');
    clear(btns);
    // Enter submits the main (last) button; Cancel is a plain button, so it
    // is never the form's default.
    for (const b of buttons) {
        if (b.value === '') {
            btns.appendChild(el('button', { class: 'btn ' + (b.cls || 'btn-secondary'), type: 'button', text: b.label, onclick: () => dlg.close('') }));
        } else {
            btns.appendChild(el('button', { class: 'btn ' + (b.cls || 'btn-secondary'), value: b.value, type: 'submit', text: b.label }));
        }
    }
    dlg.returnValue = '';
    return new Promise((resolve) => {
        dlg.addEventListener('close', () => resolve(dlg.returnValue), { once: true });
        dlg.showModal();
        const first = bodyEl.querySelector('input, select');
        if (first) first.focus();
    });
}

async function confirmDialog(title, text, okLabel, danger) {
    const v = await dialog(title, el('p', { text: text }), [
        { label: 'Cancel', value: '' },
        { label: okLabel || 'OK', value: 'ok', cls: danger ? 'btn-danger' : 'btn-primary' },
    ]);
    return v === 'ok';
}

/* ======================================================================= */
/* State and navigation                                                     */
/* ======================================================================= */

let status = null;
let started = false;
let currentTab = 'overview';
const views = ['overview', 'sessions', 'links', 'files', 'stats', 'log'];

function showTab(name) {
    if (!views.includes(name)) name = 'overview';
    currentTab = name;
    for (const v of views) $('view-' + v).hidden = v !== name;
    for (const a of document.querySelectorAll('#tabs a')) a.classList.toggle('active', a.dataset.tab === name);
    if (name === 'sessions') loadSessions();
    if (name === 'links') loadLinks();
    if (name === 'files') loadFiles();
    if (name === 'stats') loadStats();
    if (name === 'log') scrollLogToEnd();
}

function setConn(text, color) {
    const c = $('connection-status');
    c.textContent = text;
    c.className = 'badge badge-' + color;
}

/* ======================================================================= */
/* Login                                                                    */
/* ======================================================================= */

function showLogin() {
    $('view-login').hidden = false;
    $('tabs').hidden = true;
    $('health-banner').hidden = true;
    for (const v of views) $('view-' + v).hidden = true;
    setConn('Signed out', 'gray');
    $('login-token').focus();
}

$('login-form').addEventListener('submit', async (ev) => {
    ev.preventDefault();
    $('login-error').hidden = true;
    try {
        await api('/api/login', { method: 'POST', body: { token: $('login-token').value } });
        $('login-token').value = '';
        $('view-login').hidden = true;
        $('tabs').hidden = false;
        start();
    } catch (e) {
        $('login-error').textContent = e.status === 401 ? 'Wrong token.' : e.message;
        $('login-error').hidden = false;
    }
});

$('btn-logout').addEventListener('click', async () => {
    await act(api('/api/logout', { method: 'POST' }), false);
    location.reload();
});

/* ======================================================================= */
/* Live status (WebSocket push, polling fallback)                           */
/* ======================================================================= */

let eventsWs = null;
let pollTimer = null;

function wsUrl(path) {
    return (location.protocol === 'https:' ? 'wss:' : 'ws:') + '//' + location.host + path;
}

function connectEvents() {
    eventsWs = new WebSocket(wsUrl('/api/events'));
    eventsWs.onopen = () => {
        setConn('Live', 'green');
        if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
    };
    eventsWs.onmessage = (ev) => {
        const msg = JSON.parse(ev.data);
        if (msg.type === 'status') onStatus(msg.data);
    };
    eventsWs.onclose = () => {
        if (!pollTimer) {
            pollTimer = setInterval(pollStatus, 5000);
            pollStatus();
        }
        setTimeout(connectEvents, 5000);
    };
}

async function pollStatus() {
    try {
        onStatus(await api('/api/status'));
        setConn('Connected (polling)', 'yellow');
    } catch (e) {
        if (e.status !== 401) setConn('Disconnected', 'red');
    }
}

function onStatus(s) {
    const prev = status;
    status = s;
    renderSystem();
    renderQueue();
    renderActive();
    renderRecent();
    renderJobs();
    // Keep other open views fresh when sessions end or the queue changes.
    const key = (st) => st ? JSON.stringify([st.recent_sessions && st.recent_sessions[0] && st.recent_sessions[0].id, st.outbound_queue]) : '';
    if (key(prev) !== key(s)) {
        if (currentTab === 'sessions' && sessionsOffset === 0) loadSessions();
        if (currentTab === 'links') loadLinks();
    }
}

/* ======================================================================= */
/* Overview                                                                 */
/* ======================================================================= */

function renderSystem() {
    if (!status) return;
    $('sys-addr').textContent = status.address || '';
    $('sys-addr2').textContent = status.address || '–';
    $('sys-ver').textContent = status.version || '–';
    const mute = $('btn-mute');
    mute.textContent = status.muted ? 'Unmute mailer' : 'Mute mailer';
    mute.className = 'btn ' + (status.muted ? 'btn-danger' : 'btn-secondary');
    tickClocks();
}

// Clocks run locally between status updates.
function tickClocks() {
    if (!status) return;
    if (isSet(status.started_at)) $('sys-uptime').textContent = fmtUptime(Date.now() - new Date(status.started_at));
    const scan = $('sys-scan');
    if (status.muted) scan.textContent = 'Paused (mailer muted)';
    else if (status.next_scan_at && isSet(status.next_scan_at)) {
        const left = new Date(status.next_scan_at) - Date.now();
        scan.textContent = left > 0 ? 'in ' + Math.ceil(left / 1000) + 's' : 'now';
    } else scan.textContent = '–';
    for (const cell of document.querySelectorAll('[data-since]')) {
        cell.textContent = fmtDuration(Date.now() - new Date(cell.dataset.since));
    }
}
setInterval(tickClocks, 1000);

$('btn-mute').addEventListener('click', () => {
    act(api('/api/control', { method: 'POST', body: { action: status && status.muted ? 'unmute' : 'mute' } }));
});
$('btn-scan').addEventListener('click', () => act(api('/api/control', { method: 'POST', body: { action: 'force_scan' } })));
$('btn-reload').addEventListener('click', async () => {
    if (await confirmDialog('Reload configuration', 'Reload config.yaml now? Running sessions are not interrupted, but the scheduler and API restart.', 'Reload')) {
        act(api('/api/control', { method: 'POST', body: { action: 'reload_config' } }));
    }
});

// --- Outbound queue --------------------------------------------------------

const expandedQueue = new Set();
const queueFiles = new Map(); // address -> list of files, or an Error
let lastQueueKey = '';

function nodeResult(stat) {
    if (!stat) return el('span', { class: 'muted', text: '–' });
    if (stat.failed_in_a_row > 0) {
        return el('span', {},
            badge(stat.failed_in_a_row === 1 ? 'Failed' : 'Failed ' + stat.failed_in_a_row + '×', 'red'),
            el('span', { class: 'detail bad', text: (stat.last_error || '') + ' · ' + fmtRel(stat.last_failure) }));
    }
    if (stat.last_success) {
        return el('span', {}, badge('OK', 'green'),
            el('span', { class: 'detail', text: fmtRel(stat.last_success) + (stat.last_secure ? ' · secure' : '') }));
    }
    return el('span', { class: 'muted', text: '–' });
}

function queueStatusCell(q) {
    if (q.is_suspended) {
        const until = q.suspended_until && isSet(q.suspended_until) ? 'until ' + new Date(q.suspended_until).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '';
        return el('span', {},
            el('button', { class: 'badge badge-red', type: 'button', title: 'Change status', onclick: () => editStatus(q) }, 'Suspended'),
            el('span', { class: 'detail', text: [until, q.suspend_reason].filter(Boolean).join(' · ') }));
    }
    if (q.is_busy) return el('button', { class: 'badge badge-yellow', type: 'button', title: 'Change status', onclick: () => editStatus(q) }, 'Busy');
    return el('button', { class: 'badge badge-green', type: 'button', title: 'Change status', onclick: () => editStatus(q) }, 'Ready');
}

function renderQueue() {
    const queue = (status && status.outbound_queue) || [];
    const nodes = (status && status.nodes) || {};
    const active = new Set(Object.values((status && status.sessions) || {}).map((s) => s.remote));
    const key = JSON.stringify([queue, nodes, [...active], [...expandedQueue], queueFiles.size, Math.floor(Date.now() / 30000)]);
    if (key === lastQueueKey) return;
    lastQueueKey = key;

    queue.sort((a, b) => a.address.localeCompare(b.address, undefined, { numeric: true }));
    const rows = [];
    for (const q of queue) {
        const isActive = active.has(q.address);
        rows.push(el('tr', {},
            el('td', {}, el('button', { class: 'linklike', type: 'button', title: 'Nodelist information', onclick: () => showNodeInfo(q.address), text: q.address })),
            el('td', {}, el('button', { class: 'btn btn-secondary btn-small', type: 'button', title: 'Change flavor', onclick: () => editFlavor(q), text: q.flavor })),
            el('td', { class: 'num', text: q.files }),
            el('td', { class: 'num', text: fmtBytes(q.netmail_size) }),
            el('td', { class: 'num', text: fmtBytes(q.echomail_size) }),
            el('td', {}, isActive ? badge('In session', 'blue') : queueStatusCell(q)),
            el('td', {}, nodeResult(nodes[q.address])),
            el('td', {}, el('div', { class: 'actions' },
                el('button', {
                    class: 'btn btn-primary btn-small', type: 'button', text: 'Call now',
                    disabled: q.is_suspended || q.is_busy || isActive || (status && status.muted),
                    title: q.is_suspended ? 'Resume the node first' : status && status.muted ? 'The mailer is muted' : 'Call this node now',
                    onclick: () => callNow(q.address),
                }),
                el('button', { class: 'btn btn-secondary btn-small', type: 'button', 'aria-expanded': String(expandedQueue.has(q.address)), text: expandedQueue.has(q.address) ? 'Hide files' : 'Files', onclick: () => toggleFiles(q.address) }),
                el('button', { class: 'btn btn-danger btn-small', type: 'button', text: 'Delete', onclick: () => deletePoll(q.address) }),
            )),
        ));
        if (expandedQueue.has(q.address)) rows.push(el('tr', { class: 'sub' }, el('td', { colspan: 8 }, queueFilesTable(q.address))));
    }
    setRows(document.querySelector('#queue-table tbody'), rows, 8, 'Queue empty');
}

function queueFilesTable(addr) {
    const files = queueFiles.get(addr);
    if (!files) return el('span', { class: 'muted', text: 'Loading…' });
    if (files instanceof Error) return el('span', { class: 'error-text', text: files.message });
    if (!files.length) return el('span', { class: 'muted', text: 'Nothing queued (poll only).' });
    const afterText = { delete: 'deleted after sending', truncate: 'truncated after sending', keep: 'kept' };
    return el('table', {},
        el('thead', {}, el('tr', {}, el('th', { text: 'File' }), el('th', { text: 'Kind' }), el('th', { text: 'Flavor' }), el('th', { class: 'num', text: 'Size' }), el('th', { text: 'After sending' }), el('th', { text: 'Listed in' }))),
        el('tbody', {}, files.map((f) => el('tr', {},
            el('td', {}, el('span', { class: 'filename', title: f.path, text: f.name }), f.missing ? el('span', { class: 'detail bad', text: 'missing: will be dropped' }) : null),
            el('td', { text: f.kind }),
            el('td', { text: f.flavor }),
            el('td', { class: 'num', text: f.missing ? '–' : fmtBytes(f.size) }),
            el('td', { text: afterText[f.after] || f.after }),
            el('td', {}, el('span', { class: 'filename', text: f.source })),
        ))));
}

async function toggleFiles(addr) {
    if (expandedQueue.has(addr)) {
        expandedQueue.delete(addr);
        queueFiles.delete(addr);
        renderQueue();
        return;
    }
    expandedQueue.add(addr);
    renderQueue();
    try {
        queueFiles.set(addr, await api('/api/queue/' + addr + '/files'));
    } catch (e) {
        queueFiles.set(addr, e);
    }
    renderQueue();
}

function callNow(addr) {
    act(api('/api/control', { method: 'POST', body: { action: 'call_now', address: addr } }));
}

async function deletePoll(addr) {
    const box = el('input', { type: 'checkbox', id: 'del-files' });
    const body = el('div', {},
        el('p', {}, 'Delete the poll and flow files for ', el('strong', { text: addr }), '?'),
        el('label', { class: 'check', for: 'del-files' }, box, 'Also delete the queued mail'),
        el('p', { class: 'muted small', text: 'This deletes the netmail packets and the files the flow files mark to be deleted (^) or truncated (#) after sending. Files listed without a mark are only sent, never deleted.' }));
    const v = await dialog('Delete poll', body, [{ label: 'Cancel', value: '' }, { label: 'Delete', value: 'ok', cls: 'btn-danger' }]);
    if (v !== 'ok') return;
    act(api('/api/queue/' + addr + (box.checked ? '?delete_files=true' : ''), { method: 'DELETE' }));
}

async function editFlavor(q) {
    const sel = el('select', { id: 'flavor-select' }, ['Crash', 'Direct', 'Normal', 'Hold'].map((f) => el('option', { value: f, selected: f === q.flavor, text: f })));
    const body = el('div', { class: 'form-group' }, el('label', { for: 'flavor-select', text: 'Flavor for ' + q.address }), sel,
        el('p', { class: 'muted small', text: 'Changes the flow files (.clo/.dlo/.flo/.hlo). Netmail packets keep their flavor.' }));
    if (await dialog('Change flavor', body, [{ label: 'Cancel', value: '' }, { label: 'Save', value: 'ok', cls: 'btn-primary' }]) === 'ok') {
        act(api('/api/queue/' + q.address, { method: 'PATCH', body: { flavor: sel.value } }));
    }
}

async function editStatus(q) {
    const sel = el('select', { id: 'status-select' },
        el('option', { value: 'false', selected: !q.is_suspended, text: 'Ready' }),
        el('option', { value: 'true', selected: q.is_suspended, text: 'Suspended' }));
    const body = el('div', { class: 'form-group' }, el('label', { for: 'status-select', text: 'Status of ' + q.address }), sel,
        q.is_suspended && q.suspend_reason ? el('p', { class: 'muted small', text: 'Suspended because: ' + q.suspend_reason }) : null);
    if (await dialog('Change status', body, [{ label: 'Cancel', value: '' }, { label: 'Save', value: 'ok', cls: 'btn-primary' }]) === 'ok') {
        act(api('/api/queue/' + q.address, { method: 'PATCH', body: { suspended: sel.value === 'true' } }));
    }
}

$('btn-add-poll').addEventListener('click', async () => {
    const addr = el('input', { type: 'text', id: 'poll-address', placeholder: 'e.g. 2:5020/828', autocomplete: 'off' });
    const flavor = el('select', { id: 'poll-flavor' }, ['crash', 'direct', 'normal', 'hold'].map((f) => el('option', { value: f, text: f[0].toUpperCase() + f.slice(1) })));
    const susp = el('input', { type: 'checkbox', id: 'poll-susp' });
    const body = el('div', {},
        el('div', { class: 'form-group' }, el('label', { for: 'poll-address', text: 'Node address' }), addr),
        el('div', { class: 'form-group' }, el('label', { for: 'poll-flavor', text: 'Flavor' }), flavor),
        el('label', { class: 'check', for: 'poll-susp' }, susp, 'Suspend immediately'));
    if (await dialog('Add poll', body, [{ label: 'Cancel', value: '' }, { label: 'Add', value: 'ok', cls: 'btn-primary' }]) !== 'ok') return;
    if (!addr.value.trim()) { toast('Please enter a node address.', 'error'); return; }
    act(api('/api/control', { method: 'POST', body: { action: 'queue_poll', address: addr.value.trim(), flavor: flavor.value, suspended: susp.checked } }));
});

async function showNodeInfo(addr) {
    let n;
    try { n = await api('/api/nodelist/' + addr); } catch (e) { if (e.status !== 401) toast(e.message, 'error'); return; }
    const row = (k, v) => [el('dt', { text: k }), el('dd', { text: v || '–' })];
    const body = el('dl', { class: 'facts' },
        row('Address', n.address), row('System', n.name), row('Sysop', n.sysop), row('Location', n.location),
        row('Flags', (n.flags || []).join(', ')), row('DNS root', n.dns_root), row('Resolved', n.dns));
    dialog('Node ' + addr, body, [{ label: 'Close', value: '', cls: 'btn-primary' }]);
}

// --- Jobs --------------------------------------------------------------------

// Jobs run from this page: name -> when Run was pressed. When such a job's
// run (started after that) ends, a toast says how.
const jobsAsked = new Map();
let lastJobsKey = '';

function jobSummary(run) {
    const s = run.summary;
    if (!s) return '';
    const parts = [];
    if (s.packets) parts.push(s.packets + (s.packets === 1 ? ' packet' : ' packets'));
    parts.push(s.stored + ' stored');
    if (s.exported) parts.push(s.exported + ' sent');
    if (s.bad) parts.push(s.bad + ' bad');
    if (s.dupes) parts.push(s.dupes + (s.dupes === 1 ? ' dupe' : ' dupes'));
    return parts.join(', ');
}

function jobLastCell(name, run) {
    if (!run) return el('span', { class: 'muted', text: 'Not run yet' });
    const when = fmtTime(run.started) + (run.reason ? ' · ' + run.reason : '');
    const outputBtn = run.output ? el('button', { class: 'linklike detail', type: 'button', text: 'Output', onclick: () => showJobOutput(name, run) }) : null;
    if (run.ok) {
        const sum = jobSummary(run);
        return el('span', {}, badge('Done', 'green'), el('span', { class: 'detail', text: when + (sum ? ' · ' + sum : '') }), outputBtn);
    }
    const problem = run.error || (run.exit_code ? 'exit status ' + run.exit_code : 'failed');
    return el('span', {}, badge('Failed', 'red'), el('span', { class: 'detail bad', text: problem }), el('span', { class: 'detail', text: when }), outputBtn);
}

function showJobOutput(name, run) {
    dialog(name + ': output of the run at ' + fmtTime(run.started),
        el('pre', { class: 'job-output', text: run.output }),
        [{ label: 'Close', value: '', cls: 'btn-primary' }]);
}

function renderJobs() {
    const jobs = (status && status.jobs) || {};
    const names = Object.keys(jobs).sort((a, b) => a === 'toss' ? -1 : b === 'toss' ? 1 : a.localeCompare(b));
    $('jobs-card').hidden = names.length === 0;

    // Tell about runs asked for here that have now ended.
    for (const [name, asked] of jobsAsked) {
        const j = jobs[name];
        if (!j) { jobsAsked.delete(name); continue; }
        const last = j.last;
        if (!j.running && !j.pending && last && isSet(last.finished) && new Date(last.started) >= asked) {
            jobsAsked.delete(name);
            if (last.ok) toast(name + ': done' + (jobSummary(last) ? ' (' + jobSummary(last) + ')' : ''), 'ok');
            else toast(name + ' failed: ' + (last.error || 'exit ' + last.exit_code), 'error');
        }
    }

    const key = JSON.stringify([jobs, status && status.muted]);
    if (key === lastJobsKey) return;
    lastJobsKey = key;
    const rows = names.map((name) => {
        const j = jobs[name];
        let state;
        if (j.running) {
            state = el('span', {}, badge('Running', 'blue'),
                el('span', { class: 'detail', 'data-since': j.running.started, text: fmtDuration(Date.now() - new Date(j.running.started)) }),
                j.pending ? el('span', { class: 'detail', text: 'and once more after' }) : null);
        } else if (j.pending) {
            state = badge('Queued', 'yellow');
        } else {
            state = el('span', { class: 'muted', text: 'Idle' });
        }
        return el('tr', {},
            el('td', {}, el('strong', { text: name }), j.after_session ? el('span', { class: 'detail', text: 'also after sessions' }) : null),
            el('td', {}, el('span', { class: 'filename', text: j.command || '–' })),
            el('td', {}, state),
            el('td', {}, jobLastCell(name, j.last)),
            el('td', {}, el('div', { class: 'actions' },
                el('button', {
                    class: 'btn btn-primary btn-small', type: 'button', text: j.running ? 'Run again' : 'Run',
                    title: j.running ? 'Run it once more when this run ends' : 'Run this job now',
                    onclick: () => runJob(name),
                }))),
        );
    });
    setRows(document.querySelector('#jobs-table tbody'), rows, 5, 'No jobs');
}

async function runJob(name) {
    const asked = new Date(Date.now() - 1000); // the server's clock may lag a little
    const r = await act(api('/api/control', { method: 'POST', body: { action: 'run', job: name } }));
    if (r) jobsAsked.set(name, asked);
}

// --- Sessions on the overview ---------------------------------------------

function resultCell(s) {
    let b;
    if (s.state === 'Busy') b = badge('Busy', 'yellow');
    else if (s.state === 'Error' || s.error) b = badge('Failed', 'red');
    else b = badge('OK', 'green');
    return el('td', {}, b, s.error ? el('span', { class: 'detail bad', text: s.error }) : null);
}

function dirBadge(d) { return badge(d, d === 'IN' ? 'blue' : 'gray'); }

function trafficCells(s) {
    return [
        el('td', { class: 'num', text: s.files_received ? s.files_received + ' · ' + fmtBytes(s.bytes_received) : '–' }),
        el('td', { class: 'num', text: s.files_sent ? s.files_sent + ' · ' + fmtBytes(s.bytes_sent) : '–' }),
    ];
}

function renderActive() {
    const list = Object.values((status && status.sessions) || {}).sort((a, b) => a.started_at.localeCompare(b.started_at));
    const rows = list.map((s) => {
        const elapsed = (Date.now() - new Date(s.started_at)) / 1000;
        const bytes = (s.bytes_received || 0) + (s.bytes_sent || 0);
        const rate = elapsed > 1 ? bytes / elapsed : 0;
        let progress = el('span', { class: 'muted', text: '–' });
        if (s.file_size > 0) {
            const pct = Math.min(100, Math.round(s.file_pos / s.file_size * 100));
            const bar = el('span', {});
            bar.style.width = pct + '%';
            const eta = rate > 0 ? ' · ' + fmtDuration((s.file_size - s.file_pos) / rate * 1000) + ' left' : '';
            progress = el('span', {}, el('span', { class: 'progress', role: 'progressbar', 'aria-valuenow': pct, 'aria-valuemin': 0, 'aria-valuemax': 100 }, bar),
                ' ' + pct + '%', el('span', { class: 'detail', text: fmtBytes(s.file_pos) + ' of ' + fmtBytes(s.file_size) + eta }));
        }
        return el('tr', {},
            el('td', {}, fmtTime(s.started_at), el('span', { class: 'detail', 'data-since': s.started_at, text: fmtDuration(elapsed * 1000) })),
            el('td', {}, dirBadge(s.direction)),
            el('td', { text: s.remote }),
            el('td', {}, badge(s.state, 'blue'), s.secure || s.tls ? el('span', { class: 'detail', text: [s.secure ? 'secure' : '', s.tls || ''].filter(Boolean).join(' · ') }) : null),
            el('td', {}, el('span', { class: 'filename', text: s.current_file || '–' })),
            el('td', {}, progress),
            trafficCells(s),
            el('td', { class: 'num', text: rate ? fmtBytes(rate) + '/s' : '–' }),
        );
    });
    setRows(document.querySelector('#active-table tbody'), rows, 9, 'No sessions running');
}

function sessionRow(s, withSecurity) {
    const dur = isSet(s.end_time) ? fmtDuration(new Date(s.end_time) - new Date(s.started_at)) : '–';
    return el('tr', {},
        el('td', { class: 'nowrap', text: fmtTime(s.started_at) }),
        el('td', { class: 'nowrap', text: dur }),
        el('td', {}, dirBadge(s.direction)),
        el('td', { text: s.remote }),
        resultCell(s),
        withSecurity ? el('td', {}, s.secure ? badge('Secure', 'green') : (s.state === 'Finished' && !s.imported ? badge('Unprotected', 'gray') : el('span', { class: 'muted', title: s.imported ? 'Imported from the session log, which does not record this' : null, text: '–' })),
            s.tls ? el('span', { class: 'detail', title: 'BinkP over TLS', text: s.tls }) : null) : null,
        trafficCells(s),
    );
}

let lastRecentKey = '';
function renderRecent() {
    const list = (status && status.recent_sessions) || [];
    const key = list.length ? list[0].id + list.length : '';
    if (key === lastRecentKey) return;
    lastRecentKey = key;
    setRows(document.querySelector('#recent-table tbody'), list.map((s) => sessionRow(s, false)), 7, 'No sessions yet');
}

/* ======================================================================= */
/* Sessions tab                                                             */
/* ======================================================================= */

const PAGE = 50;
let sessionsOffset = 0;

async function loadSessions() {
    const q = new URLSearchParams({ offset: sessionsOffset, limit: PAGE });
    const remote = $('sessions-remote').value.trim();
    if (remote) q.set('remote', remote);
    if ($('sessions-failed').checked) q.set('failed', 'true');
    let data;
    try { data = await api('/api/sessions?' + q); } catch (e) { return; }
    setRows(document.querySelector('#sessions-table tbody'), data.sessions.map((s) => sessionRow(s, true)), 8,
        remote || $('sessions-failed').checked ? 'No sessions match' : 'No sessions recorded yet');
    const from = data.total ? sessionsOffset + 1 : 0;
    $('sessions-page').textContent = from + '–' + Math.min(sessionsOffset + PAGE, data.total) + ' of ' + data.total;
    $('sessions-prev').disabled = sessionsOffset === 0;
    $('sessions-next').disabled = sessionsOffset + PAGE >= data.total;
}

$('sessions-remote').addEventListener('input', debounce(() => { sessionsOffset = 0; loadSessions(); }, 300));
$('sessions-failed').addEventListener('change', () => { sessionsOffset = 0; loadSessions(); });
$('sessions-filter').addEventListener('submit', (e) => e.preventDefault());
$('sessions-prev').addEventListener('click', () => { sessionsOffset = Math.max(0, sessionsOffset - PAGE); loadSessions(); });
$('sessions-next').addEventListener('click', () => { sessionsOffset += PAGE; loadSessions(); });

/* ======================================================================= */
/* Links tab                                                                */
/* ======================================================================= */

async function loadLinks() {
    let links;
    try { links = await api('/api/links'); } catch (e) { return; }
    const rows = links.map((l) => {
        const st = l.stats || {};
        const q = l.queue;
        let queueCell = el('span', { class: 'muted', text: 'Nothing queued' });
        if (q) {
            queueCell = el('span', {}, q.flavor + ' · ' + q.files + ' file(s)',
                q.is_suspended ? el('span', { class: 'detail bad', text: 'suspended' + (q.suspended_until ? ' until ' + new Date(q.suspended_until).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '') }) : null);
        }
        return el('tr', {},
            el('td', {}, el('button', { class: 'linklike', type: 'button', onclick: () => showNodeInfo(l.address), text: l.address })),
            el('td', {}, l.host ? el('span', { class: 'filename nowrap', text: l.host }) : el('span', { class: 'muted', text: 'nodelist / DNS' })),
            el('td', {}, l.has_password ? badge('Yes', 'green') : badge('No', 'gray')),
            tlsCell(l.tls || {}),
            el('td', {}, st.last_success ? [fmtRel(st.last_success), st.last_secure ? el('span', { class: 'detail', text: 'secure' }) : null] : el('span', { class: 'muted', text: 'never' })),
            el('td', {}, st.last_failure ? [fmtRel(st.last_failure), el('span', { class: 'detail bad', text: (st.failed_in_a_row > 1 ? st.failed_in_a_row + '× in a row: ' : '') + (st.last_error || '') })] : el('span', { class: 'muted', text: '–' })),
            el('td', {}, l.active ? badge('In session', 'blue') : queueCell),
            el('td', {}, el('div', { class: 'actions' },
                el('button', {
                    class: 'btn btn-primary btn-small', type: 'button', text: 'Call now',
                    disabled: l.active || (q && q.is_suspended) || (status && status.muted),
                    title: q ? 'Call now' : 'Creates a crash poll and calls now',
                    onclick: () => callNow(l.address),
                }),
                l.tls && (l.tls.announced || l.tls.pin) ? el('button', {
                    class: 'btn btn-ghost btn-small', type: 'button', text: 'Forget TLS',
                    title: 'Forget the TLS port this link announced and its pinned certificate',
                    onclick: () => forgetTLS(l),
                }) : null)),
        );
    });
    setRows(document.querySelector('#links-table tbody'), rows, 8, 'No links in config.yaml');
}

// tlsCell shows how momail calls a link: over TLS (where, and the pinned
// certificate) or plain.
function tlsCell(t) {
    const when = (label, at) => at ? label + ' ' + new Date(at).toLocaleString() : '';
    const detail = [];
    if (t.port) detail.push('port ' + t.port);
    if (t.pin) detail.push('pin ' + t.pin.slice(0, 16) + '…');
    else if (t.port && t.mode !== 'verified') detail.push('pinned on the next call');
    const title = [t.mode === 'auto' && t.announced ? 'Announced TLS on port ' + t.announced : '',
        when('Learned', t.learned_at), t.pin ? 'Certificate SHA-256 ' + t.pin : '', when('Pinned', t.pinned_at)].filter(Boolean).join('\n');
    let main;
    if (t.mode === 'off') main = el('span', { class: 'muted', text: 'off' });
    else if (t.port) main = badge(t.mode === 'verified' ? 'Verified' : t.mode === 'auto' ? 'Learned' : 'Pinned', 'green');
    else main = el('span', { class: 'muted', text: 'plain' });
    return el('td', { title: title || null }, main,
        detail.length ? el('span', { class: 'detail filename', text: detail.join(' · ') }) : null,
        t.error ? el('span', { class: 'detail bad', text: t.error }) : null);
}

async function forgetTLS(l) {
    const auto = l.tls.mode === 'auto';
    const text = 'Forget the TLS port ' + l.address + ' announced and the certificate pinned for it? ' +
        (auto ? 'momail calls it plain until it announces TLS again, then pins the certificate it has then.'
            : 'The next call over TLS pins the certificate it has then.') +
        ' Do this when the link has a new certificate or no longer answers TLS.';
    if (!await confirmDialog('Forget TLS', text, 'Forget', true)) return;
    await act(api('/api/control', { method: 'POST', body: { action: 'forget_tls', address: l.address } }));
    loadLinks();
}

/* ======================================================================= */
/* Health banner and files tab                                              */
/* ======================================================================= */

let health = null;
// Banners closed on this page, by check and level: they stay closed until
// the page is reloaded, unless the check gets worse (a warning becomes a
// problem) or clears and comes back.
const healthClosed = new Set();

async function loadHealth() {
    try { health = await api('/api/health'); } catch (e) { return; }
    renderHealth();
    if (currentTab === 'files') renderFiles();
}

function renderHealth() {
    const banner = $('health-banner');
    clear(banner);
    const issues = health.checks.filter((c) => c.level !== 'ok');
    const showing = new Set(issues.map((c) => c.id + ':' + c.level));
    for (const k of healthClosed) if (!showing.has(k)) healthClosed.delete(k);
    const open = issues.filter((c) => !healthClosed.has(c.id + ':' + c.level));
    for (const c of open) {
        banner.appendChild(el('div', { class: 'health-item ' + c.level, role: c.level === 'error' ? 'alert' : null },
            el('span', { class: 'icon', 'aria-hidden': 'true', text: c.level === 'error' ? '✖' : '⚠' }),
            el('div', { class: 'health-text' }, el('strong', { text: (c.level === 'error' ? 'Problem: ' : 'Warning: ') + c.title }), c.detail),
            el('button', {
                class: 'health-close', type: 'button', text: '×', title: 'Close (until the page is reloaded)', 'aria-label': 'Close',
                onclick: () => { healthClosed.add(c.id + ':' + c.level); renderHealth(); },
            })));
    }
    banner.hidden = open.length === 0;
}

function renderFiles() {
    if (!health) return;
    const inbound = $('inbound-list');
    clear(inbound);
    inbound.appendChild(el('div', { class: 'stat-list' }, (health.inbound || []).map((d) => el('div', { class: 'row' },
        el('div', { class: 'row-head' },
            el('strong', { text: d.name === 'secure' ? 'Secure inbound' : 'Insecure inbound' }),
            el('span', { class: 'num', text: d.files + ' file(s) · ' + fmtBytes(d.bytes) })),
        d.oldest ? el('span', { class: 'detail' + (Date.now() - new Date(d.oldest) > 3600e3 ? ' bad' : ''), text: 'Oldest file arrived ' + fmtRel(d.oldest) }) : null,
        el('span', { class: 'detail filename', title: d.path, text: shortPath(d.path) })))));
    if (!(health.inbound || []).length) inbound.appendChild(el('p', { class: 'muted', text: 'No inbound directories configured.' }));

    const disks = $('disk-list');
    clear(disks);
    disks.appendChild(el('div', { class: 'stat-list' }, (health.disks || []).map((d) => {
        const pct = Math.round(d.free / d.total * 100);
        return el('div', { class: 'row' },
            el('div', { class: 'row-head' }, el('strong', { text: fmtBytes(d.free) + ' free' }), el('span', { class: 'num', text: pct + '% of ' + fmtBytes(d.total) })),
            el('span', { class: 'detail', title: d.dirs.join('\n'), text: 'Holds: ' + d.dirs.map(shortPath).join(', ') }));
    })));

    const nl = $('nodelist-list');
    clear(nl);
    const lists = health.nodelists || [];
    if (!lists.length) nl.appendChild(el('p', { class: 'muted', text: 'No nodelist loaded.' }));
    nl.appendChild(el('div', { class: 'stat-list' }, lists.map((n) => el('div', { class: 'row' },
        el('div', { class: 'row-head' }, el('strong', { class: 'filename', title: n.path, text: shortPath(n.path) }), el('span', { class: 'num', text: 'from ' + new Date(n.modified).toLocaleDateString() })),
        el('span', { class: 'detail', text: n.nodes + ' nodes' })))));
}

async function loadPartials() {
    let data;
    try { data = await api('/api/partials'); } catch (e) { return; }
    $('partials-note').textContent = data.timeout_hours >= 0
        ? 'Interrupted transfers kept for resume. Removed when not written to for ' + data.timeout_hours + ' hours (stale_partial_timeout).'
        : 'Interrupted transfers kept for resume. Automatic removal is off (stale_partial_timeout is negative).';
    const rows = data.partials.map((p) => {
        let progress = fmtBytes(p.have);
        if (p.size > 0) {
            const pct = Math.min(100, Math.round(p.have / p.size * 100));
            const bar = el('span', {});
            bar.style.width = pct + '%';
            progress = el('span', {}, el('span', { class: 'progress' }, bar), ' ' + pct + '%', el('span', { class: 'detail', text: fmtBytes(p.have) + ' of ' + fmtBytes(p.size) }));
        }
        return el('tr', {},
            el('td', {}, p.legacy ? el('span', { class: 'muted', text: 'unknown (old layout)' }) : (p.node || 'unknown'),
                p.legacy ? null : el('span', { class: 'detail', text: p.secure ? 'secure session' : 'unprotected session' })),
            el('td', {}, el('span', { class: 'filename', text: p.name })),
            el('td', {}, progress),
            el('td', { text: fmtRel(p.modified) }),
            el('td', { text: p.expires ? fmtRel(p.expires) : 'never' }),
            el('td', {}, p.in_use ? badge('Receiving', 'blue') : el('button', { class: 'btn btn-danger btn-small', type: 'button', text: 'Delete', onclick: () => deletePartial(p) })),
        );
    });
    setRows(document.querySelector('#partials-table tbody'), rows, 6, 'No partial transfers');
}

async function deletePartial(p) {
    if (await confirmDialog('Delete partial file', 'Delete the partial copy of ' + p.name + (p.node ? ' from ' + p.node : '') + '? The sender will have to send it from the start.', 'Delete', true)) {
        await act(api('/api/partials?id=' + encodeURIComponent(p.id), { method: 'DELETE' }));
        loadPartials();
    }
}

function loadFiles() { loadHealth(); loadPartials(); }

/* ======================================================================= */
/* Traffic tab (charts)                                                     */
/* ======================================================================= */

let statsDays = 30;
let statsData = null;

async function loadStats() {
    try { statsData = (await api('/api/stats?days=' + statsDays)).days; } catch (e) { return; }
    renderStats();
}

for (const b of document.querySelectorAll('#stats-range button')) {
    b.addEventListener('click', () => {
        statsDays = Number(b.dataset.days);
        for (const o of document.querySelectorAll('#stats-range button')) o.classList.toggle('active', o === b);
        loadStats();
    });
}
$('stats-table-toggle').addEventListener('change', renderStats);

function renderStats() {
    if (!statsData) return;
    const sum = (k) => statsData.reduce((a, d) => a + d[k], 0);
    const tiles = $('stats-totals');
    clear(tiles);
    const tile = (label, value) => el('div', { class: 'tile' }, el('div', { class: 'label', text: label }), el('div', { class: 'value', text: value }));
    appendAll(tiles, [
        tile('Received', fmtBytes(sum('bytes_in'))),
        tile('Sent', fmtBytes(sum('bytes_out'))),
        tile('Sessions', String(sum('sessions'))),
        tile('Failed', String(sum('failed'))),
    ]);

    const asTable = $('stats-table-toggle').checked;
    $('stats-charts').hidden = asTable;
    $('stats-table').hidden = !asTable;
    if (asTable) {
        const wrap = $('stats-table');
        clear(wrap);
        wrap.appendChild(el('table', {},
            el('thead', {}, el('tr', {}, ['Date', 'Received', 'Sent', 'Files in', 'Files out', 'Sessions', 'Failed'].map((h, i) => el('th', { class: i ? 'num' : null, text: h })))),
            el('tbody', {}, statsData.slice().reverse().map((d) => el('tr', {},
                el('td', { text: d.date }), el('td', { class: 'num', text: fmtBytes(d.bytes_in) }), el('td', { class: 'num', text: fmtBytes(d.bytes_out) }),
                el('td', { class: 'num', text: d.files_in }), el('td', { class: 'num', text: d.files_out }),
                el('td', { class: 'num', text: d.sessions }), el('td', { class: 'num', text: d.failed }))))));
        return;
    }
    barChart($('chart-bytes'), {
        title: 'Bytes per day',
        series: [{ key: 'bytes_in', label: 'Received', cls: 's1' }, { key: 'bytes_out', label: 'Sent', cls: 's2' }],
        stacked: false, format: fmtBytes, bytes: true,
    });
    barChart($('chart-sessions'), {
        title: 'Sessions per day',
        series: [{ key: 'ok', label: 'Succeeded', cls: 's3' }, { key: 'failed', label: 'Failed', cls: 's-bad' }],
        stacked: true, format: (v) => String(Math.round(v)),
        map: (d) => ({ ok: d.sessions - d.failed, failed: d.failed }),
    });
}

const SVG = 'http://www.w3.org/2000/svg';
function svg(tag, attrs) {
    const e = document.createElementNS(SVG, tag);
    for (const [k, v] of Object.entries(attrs || {})) e.setAttribute(k, v);
    return e;
}

// niceScale picks a round tick step (1, 2 or 5 times a power of ten; with
// `bytes`, round in KB/MB/GB) and the number of steps (at most 5) to cover v.
function niceScale(v, bytes) {
    if (v <= 0) return { step: 1, n: 4 };
    let unit = 1;
    if (bytes) while (unit * 1024 <= v / 5) unit *= 1024;
    const raw = v / 5 / unit;
    const p = Math.pow(10, Math.floor(Math.log10(raw)));
    for (const m of [1, 2, 5, 10]) {
        let step = m * p * unit;
        if (!bytes && step < 1) step = 1;
        if (v / step <= 5) return { step, n: Math.max(1, Math.ceil(v / step - 1e-9)) };
    }
    return { step: 10 * p * unit, n: 1 };
}

// A bar with 4px rounded top corners, flat on the baseline.
function topRoundedBar(x, y, w, h, r) {
    r = Math.max(0, Math.min(r, w / 2, h));
    return 'M' + x + ',' + (y + h) + 'V' + (y + r) + 'Q' + x + ',' + y + ' ' + (x + r) + ',' + y +
        'H' + (x + w - r) + 'Q' + (x + w) + ',' + y + ' ' + (x + w) + ',' + (y + r) + 'V' + (y + h) + 'Z';
}

function barChart(fig, opts) {
    clear(fig);
    const rows = statsData.map((d) => Object.assign({ date: d.date }, opts.map ? opts.map(d) : d));
    fig.appendChild(el('figcaption', { text: opts.title }));
    fig.appendChild(el('div', { class: 'legend' }, opts.series.map((s) => el('span', {}, el('i', { class: 'swatch ' + s.cls, 'aria-hidden': 'true' }), s.label))));

    const W = 960, H = 240, ml = 64, mr = 8, mt = 10, mb = 26;
    const pw = W - ml - mr, ph = H - mt - mb;
    const totals = rows.map((r) => opts.stacked ? opts.series.reduce((a, s) => a + r[s.key], 0) : Math.max(...opts.series.map((s) => r[s.key])));
    const scale = niceScale(Math.max(...totals), opts.bytes);
    const max = scale.step * scale.n;
    const yOf = (v) => mt + ph - v / max * ph;
    const root = svg('svg', { viewBox: '0 0 ' + W + ' ' + H, role: 'img', 'aria-label': opts.title + ' for the last ' + rows.length + ' days. Use "Show as table" for the values.' });

    for (let i = 0; i <= scale.n; i++) {
        const v = scale.step * i, y = yOf(v);
        if (i > 0) root.appendChild(svg('line', { class: 'grid-line', x1: ml, x2: W - mr, y1: y, y2: y }));
        const t = svg('text', { class: 'tick', x: ml - 8, y: y + 4, 'text-anchor': 'end' });
        t.textContent = opts.format(v);
        root.appendChild(t);
    }

    const band = pw / rows.length;
    const groupW = Math.max(2, Math.min(band * 0.72, 44));
    const every = Math.ceil(rows.length / 10);
    const tip = el('div', { class: 'tooltip', hidden: true });
    fig.appendChild(tip);

    rows.forEach((r, i) => {
        const x0 = ml + i * band + (band - groupW) / 2;
        if (opts.stacked) {
            let base = 0;
            const segs = opts.series.filter((s) => r[s.key] > 0);
            segs.forEach((s, j) => {
                const y1 = yOf(base + r[s.key]), y0 = yOf(base);
                const top = j === segs.length - 1;
                root.appendChild(svg('path', { class: 'bar ' + s.cls, d: top ? topRoundedBar(x0, y1, groupW, y0 - y1, 4) : 'M' + x0 + ',' + y0 + 'V' + y1 + 'H' + (x0 + groupW) + 'V' + y0 + 'Z' }));
                base += r[s.key];
            });
        } else {
            const n = opts.series.length, bw = (groupW - 2 * (n - 1)) / n;
            opts.series.forEach((s, j) => {
                const v = r[s.key];
                if (v <= 0) return;
                const y = yOf(v);
                root.appendChild(svg('path', { class: 'bar ' + s.cls, d: topRoundedBar(x0 + j * (bw + 2), y, bw, mt + ph - y, 4) }));
            });
        }
        if (i % every === 0 || i === rows.length - 1) {
            const t = svg('text', { class: 'tick', x: ml + i * band + band / 2, y: H - 8, 'text-anchor': 'middle' });
            t.textContent = r.date.slice(5).replace('-', '.');
            root.appendChild(t);
        }
        // Hover target: the whole day column, larger than the bars.
        const hit = svg('rect', { class: 'hit', x: ml + i * band, y: mt, width: band, height: ph });
        hit.addEventListener('mouseenter', () => {
            clear(tip);
            tip.appendChild(el('div', {}, el('strong', { text: new Date(r.date + 'T00:00:00').toLocaleDateString() })));
            for (const s of opts.series) {
                tip.appendChild(el('div', { class: 't-row' }, el('span', {}, el('i', { class: 'swatch ' + s.cls }), ' ' + s.label), el('span', { text: opts.format(r[s.key]) })));
            }
            tip.hidden = false;
            const box = fig.getBoundingClientRect(), svgBox = root.getBoundingClientRect();
            const scale = svgBox.width / W;
            let left = (ml + (i + 1) * band) * scale + 8;
            if (left + tip.offsetWidth > box.width) left = (ml + i * band) * scale - tip.offsetWidth - 8;
            tip.style.left = Math.max(0, left) + 'px';
            tip.style.top = (svgBox.top - box.top + mt * scale) + 'px';
        });
        hit.addEventListener('mouseleave', () => { tip.hidden = true; });
        root.appendChild(hit);
    });
    root.appendChild(svg('line', { class: 'baseline', x1: ml, x2: W - mr, y1: mt + ph, y2: mt + ph }));
    fig.appendChild(root);
}

/* ======================================================================= */
/* Live log                                                                 */
/* ======================================================================= */

const MAX_LOG = 2000;
const logLines = [];
const pendingLog = [];
let logPaused = false;
const ANSI = { '1': 'c-bold', '2': 'c-faint', '31': 'c-red', '32': 'c-green', '33': 'c-yellow', '34': 'c-blue', '35': 'c-magenta', '36': 'c-cyan' };

// parseLogLine turns a line with ANSI colour codes into text segments and a
// level: 0 debug, 1 info, 2 warning, 3 error (taken from the colour the
// mailer logs it in; without colours, from the words in it).
function parseLogLine(raw) {
    const segs = [];
    let cls = [];
    let level = null;
    const re = /\x1b\[([0-9;]*)m/g;
    let last = 0, m;
    while ((m = re.exec(raw)) !== null) {
        if (m.index > last) segs.push({ text: raw.slice(last, m.index), cls: cls.join(' ') });
        for (const code of m[1].split(';')) {
            if (code === '0' || code === '') cls = [];
            else if (ANSI[code]) cls.push(ANSI[code]);
            if (level === null) {
                if (code === '31') level = 3;
                else if (code === '33') level = 2;
                else if (code === '34') level = 0;
                else if (['32', '35', '36', '2'].includes(code)) level = 1;
            }
        }
        last = re.lastIndex;
    }
    if (last < raw.length) segs.push({ text: raw.slice(last), cls: cls.join(' ') });
    const text = segs.map((s) => s.text).join('');
    if (level === null) level = /\b(error|failed|fatal)\b/i.test(text) ? 3 : /\bwarn/i.test(text) ? 2 : 1;
    return { segs, text, lower: text.toLowerCase(), level };
}

function logMatches(line) {
    const min = Number($('log-level').value);
    const q = $('log-search').value.trim().toLowerCase();
    return line.level >= min && (!q || line.lower.includes(q));
}

function logNode(line) {
    const div = el('div', {});
    const q = $('log-search').value.trim().toLowerCase();
    for (const s of line.segs) {
        const span = el('span', { class: s.cls || null });
        if (!q) span.textContent = s.text;
        else {
            const lower = s.text.toLowerCase();
            let i = 0, j;
            while ((j = lower.indexOf(q, i)) !== -1) {
                appendAll(span, [s.text.slice(i, j), el('mark', { text: s.text.slice(j, j + q.length) })]);
                i = j + q.length;
            }
            appendAll(span, [s.text.slice(i)]);
        }
        div.appendChild(span);
    }
    return div;
}

function nearBottom() {
    const v = $('log-view');
    return v.scrollHeight - v.clientHeight <= v.scrollTop + 8;
}
function scrollLogToEnd() { const v = $('log-view'); v.scrollTop = v.scrollHeight; }

function renderLog() {
    const view = $('log-view');
    clear(view);
    const shown = logLines.filter(logMatches);
    appendAll(view, shown.map(logNode));
    updateLogNote();
    scrollLogToEnd();
}

function addLogLine(raw) {
    const line = parseLogLine(raw.replace(/\s+$/, ''));
    if (logPaused) {
        pendingLog.push(line);
        $('log-note').textContent = 'Paused · ' + pendingLog.length + ' new line(s)';
        return;
    }
    logLines.push(line);
    const view = $('log-view');
    let trimmed = false;
    while (logLines.length > MAX_LOG) { logLines.shift(); trimmed = true; }
    if (trimmed && view.firstChild && view.childNodes.length > MAX_LOG) view.removeChild(view.firstChild);
    if (logMatches(line)) {
        const stick = nearBottom();
        view.appendChild(logNode(line));
        if (stick) scrollLogToEnd();
    }
    updateLogNote();
}

function updateLogNote() {
    const filtered = $('log-search').value || $('log-level').value !== '0';
    const shown = filtered ? $('log-view').childElementCount : logLines.length;
    $('log-note').textContent = shown + ' of ' + logLines.length + ' lines shown' + (logPaused ? ' · paused, ' + pendingLog.length + ' new' : '');
}

function connectLog() {
    const ws = new WebSocket(wsUrl('/api/logstream'));
    ws.onopen = () => {
        // The server replays its recent lines on connect: start fresh.
        logLines.length = 0;
        pendingLog.length = 0;
        renderLog();
    };
    ws.onmessage = (ev) => addLogLine(ev.data);
    ws.onclose = () => {
        const v = $('log-view');
        v.appendChild(el('div', { class: 'marker', text: '--- log stream disconnected, reconnecting… ---' }));
        setTimeout(connectLog, 3000);
    };
}

$('log-level').addEventListener('change', renderLog);
$('log-search').addEventListener('input', debounce(renderLog, 200));
$('log-clear').addEventListener('click', () => { logLines.length = 0; pendingLog.length = 0; renderLog(); });
$('log-pause').addEventListener('click', () => {
    logPaused = !logPaused;
    $('log-pause').textContent = logPaused ? 'Resume' : 'Pause';
    if (!logPaused) {
        logLines.push(...pendingLog.splice(0));
        while (logLines.length > MAX_LOG) logLines.shift();
    }
    renderLog();
});
$('log-download').addEventListener('click', () => {
    const shown = logLines.filter(logMatches).map((l) => l.text).join('\n') + '\n';
    const a = el('a', { href: URL.createObjectURL(new Blob([shown], { type: 'text/plain' })), download: 'momail-log-' + new Date().toISOString().slice(0, 16).replace(/[:T]/g, '-') + '.txt' });
    document.body.appendChild(a);
    a.click();
    setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
});

/* ======================================================================= */
/* Theme                                                                    */
/* ======================================================================= */

$('btn-theme').addEventListener('click', () => {
    const current = document.documentElement.getAttribute('data-theme') ||
        (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
    const next = current === 'dark' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', next);
    try { localStorage.setItem('momail-theme', next); } catch (e) { /* ignore */ }
});

/* ======================================================================= */
/* Start                                                                    */
/* ======================================================================= */

function start() {
    if (started) return;
    started = true;
    showTab(location.hash.slice(1));
    connectEvents();
    connectLog();
    loadHealth();
    setInterval(loadHealth, 30000);
    setInterval(() => {
        if (currentTab === 'files') loadPartials();
        if (currentTab === 'links') loadLinks();
    }, 15000);
}

window.addEventListener('hashchange', () => { if (started) showTab(location.hash.slice(1)); });

(async function init() {
    try {
        const auth = await api('/api/login');
        $('btn-logout').hidden = !auth.auth_required;
        const first = await api('/api/status');
        start();
        onStatus(first); // show data at once, before the live stream connects
        setConn('Connecting…', 'yellow');
    } catch (e) {
        if (e.status !== 401) setConn('Disconnected', 'red');
        if (e.status !== 401) setTimeout(init, 5000);
    }
})();
