/* vmworks 控制台前端 */
'use strict';

const state = {
  user: null,
  meta: {},
  view: 'overview',
  nodes: [],
  vms: [],
  events: [],
  overview: null,
  filters: { node: '', vm: '', vmNode: '' },
  timer: null,
};

const $ = (sel, root) => (root || document).querySelector(sel);

function esc(s) {
  if (s === null || s === undefined) return '';
  return String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function fmtAgo(ts) {
  if (!ts) return '—';
  const d = Math.floor(Date.now() / 1000) - ts;
  if (d < 5) return LANG === 'zh' ? '刚刚' : 'just now';
  if (d < 60) return d + 's';
  if (d < 3600) return Math.floor(d / 60) + 'm';
  if (d < 86400) return Math.floor(d / 3600) + 'h';
  return Math.floor(d / 86400) + 'd';
}

function fmtDate(ts) {
  if (!ts) return '—';
  const d = new Date(ts * 1000);
  const p = (n) => String(n).padStart(2, '0');
  return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds());
}

function fmtMem(mb) {
  if (!mb) return '—';
  return (mb / 1024).toFixed(mb >= 10240 ? 0 : 1) + ' GB';
}

function fmtGB(gb) {
  if (!gb && gb !== 0) return '—';
  return gb + ' GB';
}

async function api(path, opts) {
  const init = Object.assign({ credentials: 'same-origin', headers: {} }, opts || {});
  if (init.body && typeof init.body !== 'string') {
    init.body = JSON.stringify(init.body);
    init.headers['Content-Type'] = 'application/json';
  }
  const res = await fetch(path, init);
  let data = {};
  try {
    data = await res.json();
  } catch (e) {
    data = {};
  }
  if (res.status === 401 && path !== '/api/login') {
    state.user = null;
    renderLogin(t('login.failed'));
    throw new Error('unauthorized');
  }
  if (!res.ok) throw new Error(data.error || res.statusText || t('err.request'));
  return data;
}

function toast(msg, isErr) {
  const root = $('#toast-root') || document.body;
  const el = document.createElement('div');
  el.className = 'toast' + (isErr ? ' err' : '');
  el.textContent = msg;
  root.appendChild(el);
  setTimeout(() => el.remove(), isErr ? 4200 : 2200);
}

function copyText(text) {
  const done = () => toast(t('action.copied'));
  if (navigator.clipboard && window.isSecureContext) {
    navigator.clipboard.writeText(text).then(done, () => fallbackCopy(text, done));
  } else {
    fallbackCopy(text, done);
  }
}

function fallbackCopy(text, done) {
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  try {
    document.execCommand('copy');
    done();
  } catch (e) {
    toast(text);
  }
  ta.remove();
}

/* ---------------- 登录 ---------------- */

function renderLogin(message) {
  stopAutoRefresh();
  const root = $('#root');
  root.innerHTML = `
    <div class="login-wrap">
      <form class="login-card" id="login-form">
        <div class="login-logo"><span class="dot"></span><h1>vmworks</h1></div>
        <p class="login-sub">${esc(t('login.subtitle'))}</p>
        <div class="field">
          <label>${esc(t('login.username'))}</label>
          <input type="text" name="username" autocomplete="username" value="admin" />
        </div>
        <div class="field">
          <label>${esc(t('login.password'))}</label>
          <input type="password" name="password" autocomplete="current-password" />
        </div>
        <button class="btn btn-primary" style="width:100%;justify-content:center;margin-top:6px" type="submit">
          ${esc(t('login.submit'))}
        </button>
        <p class="small" style="color:var(--red);min-height:18px;margin:10px 0 0">${esc(message || '')}</p>
      </form>
    </div>`;

  $('#login-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const form = e.target;
    const btn = form.querySelector('button[type=submit]');
    btn.disabled = true;
    try {
      const data = await api('/api/login', {
        method: 'POST',
        body: { username: form.username.value.trim(), password: form.password.value },
      });
      state.user = data.user;
      await boot(true);
    } catch (err) {
      const tip = form.querySelector('p');
      if (tip) tip.textContent = err.message || t('login.failed');
      btn.disabled = false;
    }
  });
  const inp = $('#login-form input[name=password]');
  if (inp) inp.focus();
}

/* ---------------- 应用框架 ---------------- */

const NAV = ['overview', 'nodes', 'vms', 'events', 'settings'];

function navHTML() {
  return NAV.map(
    (v) => `<div class="nav-item ${state.view === v ? 'active' : ''}" data-act="nav" data-view="${v}">${esc(t('nav.' + v))}</div>`
  ).join('');
}

function renderShell() {
  const root = $('#root');
  root.innerHTML = `
    <header class="topbar">
      <div class="brand"><span class="dot"></span>vmworks <span class="sub">${esc(t('brand.sub'))}</span></div>
      <nav class="nav" id="nav">${navHTML()}</nav>
      <div class="topbar-right">
        <div class="lang-switch">
          <button data-act="lang" data-lang="zh" class="${LANG === 'zh' ? 'active' : ''}">中文</button>
          <button data-act="lang" data-lang="en" class="${LANG === 'en' ? 'active' : ''}">EN</button>
        </div>
        <span class="small mute">${esc((state.user && state.user.username) || '')}</span>
        <button class="btn btn-ghost btn-sm" data-act="logout">${esc(t('action.logout'))}</button>
      </div>
    </header>
    <main id="view" class="view"></main>
    <div id="modal-root"></div>
    <div id="toast-root"></div>`;
}

function setView(view) {
  state.view = view;
  if (location.hash !== '#/' + view) history.replaceState(null, '', '#/' + view);
  const nav = $('#nav');
  if (nav) nav.innerHTML = navHTML();
  render();
}

async function boot(force) {
  try {
    const me = await api('/api/me');
    state.user = me.user;
    state.meta = me;
  } catch (e) {
    return;
  }
  const view = (location.hash || '#/overview').replace('#/', '') || 'overview';
  state.view = NAV.indexOf(view) >= 0 ? view : 'overview';
  if (force) {
    location.hash = '#/' + state.view;
  }
  renderShell();
  await render();
  startAutoRefresh();
}

async function render() {
  const view = $('#view');
  if (!view) return;
  view.innerHTML = `<div class="empty">${esc(t('action.loading'))}</div>`;
  try {
    if (state.view === 'overview') await viewOverview(view);
    else if (state.view === 'nodes') await viewNodes(view);
    else if (state.view === 'vms') await viewVMs(view);
    else if (state.view === 'events') await viewEvents(view);
    else if (state.view === 'settings') viewSettings(view);
  } catch (e) {
    view.innerHTML = `<div class="empty">${esc(e.message || t('err.request'))}</div>`;
  }
}

function startAutoRefresh() {
  stopAutoRefresh();
  state.timer = setInterval(() => {
    if (document.hidden) return;
    if ($('#modal-root .modal-mask')) return;
    if (['overview', 'nodes', 'vms'].indexOf(state.view) < 0) return;
    render();
  }, 15000);
}

function stopAutoRefresh() {
  if (state.timer) clearInterval(state.timer);
  state.timer = null;
}

/* ---------------- 弹窗 ---------------- */

function closeModal() {
  const root = $('#modal-root');
  if (root) root.innerHTML = '';
}

function openModal(opts) {
  const root = $('#modal-root');
  root.innerHTML = `
    <div class="modal-mask">
      <div class="modal ${opts.wide ? 'wide' : ''}">
        <div class="modal-head">
          <span>${esc(opts.title || '')}</span>
          <div class="spacer"></div>
          <button class="close-x" data-act="close-modal">&times;</button>
        </div>
        <div class="modal-body">${opts.body || ''}</div>
        ${opts.footer ? `<div class="modal-foot">${opts.footer}</div>` : ''}
      </div>
    </div>`;
  return root;
}

/* ---------------- 总览 ---------------- */

async function viewOverview(el) {
  const data = await api('/api/overview');
  state.overview = data;
  const s = data.stats || {};
  const events = data.events || [];
  el.innerHTML = `
    <div class="page-head">
      <div><h2>${esc(t('nav.overview'))}</h2><p>${esc(t('brand.sub'))} · v${esc(data.version || '')}</p></div>
      <div class="spacer"></div>
      <button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
    </div>
    <div class="stats">
      <div class="stat"><div class="label">${esc(t('overview.nodes_total'))}</div><div class="value">${s.nodes_total || 0}</div></div>
      <div class="stat"><div class="label">${esc(t('overview.nodes_online'))}</div><div class="value">${s.nodes_online || 0}
        <small>/ ${s.nodes_total || 0}</small></div></div>
      <div class="stat"><div class="label">${esc(t('overview.vms_total'))}</div><div class="value">${s.vms_total || 0}</div></div>
      <div class="stat"><div class="label">${esc(t('overview.vms_running'))}</div><div class="value">${s.vms_running || 0}</div></div>
    </div>
    <div class="card" style="margin-bottom:16px">
      <div class="card-head">${esc(t('overview.quickstart'))}<div class="spacer"></div>
        <button class="btn btn-primary btn-sm" data-act="add-node">+ ${esc(t('nodes.add'))}</button></div>
      <div class="card-body hint">${esc(t('overview.quickstart_desc'))}</div>
    </div>
    <div class="card">
      <div class="card-head">${esc(t('overview.recent'))}</div>
      <div class="table-wrap">
        ${
          events.length
            ? `<table class="table"><thead><tr><th>${esc(t('events.time'))}</th><th>${esc(t('events.kind'))}</th><th>${esc(t('events.message'))}</th></tr></thead><tbody>
              ${events
                .map(
                  (e) => `<tr><td class="mono small">${esc(fmtDate(e.ts))}</td><td class="small">${esc(e.kind)}</td><td>${esc(e.message)}</td></tr>`
                )
                .join('')}
            </tbody></table>`
            : `<div class="empty">${esc(t('overview.no_events'))}</div>`
        }
      </div>
    </div>`;
}

/* ---------------- 节点 ---------------- */

function nodeStatusBadge(n) {
  if (n.online) return `<span class="badge badge-online">${esc(t('status.online'))}</span>`;
  if (n.status === 'pending') return `<span class="badge badge-pending">${esc(t('status.pending'))}</span>`;
  return `<span class="badge badge-offline">${esc(t('status.offline'))}</span>`;
}

async function viewNodes(el) {
  const data = await api('/api/nodes');
  state.nodes = data.nodes || [];
  const q = state.filters.node.toLowerCase();
  const nodes = state.nodes.filter((n) => !q || (n.name + ' ' + n.hostname + ' ' + n.address).toLowerCase().indexOf(q) >= 0);
  el.innerHTML = `
    <div class="page-head">
      <div><h2>${esc(t('nodes.title'))}</h2><p>${esc(t('nodes.desc'))}</p></div>
      <div class="spacer"></div>
      <input class="search" id="node-search" placeholder="${esc(t('action.search'))}" value="${esc(state.filters.node)}" />
      <button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
      <button class="btn btn-primary btn-sm" data-act="add-node">+ ${esc(t('nodes.add'))}</button>
    </div>
    <div class="card">
      <div class="table-wrap">
        ${
          nodes.length
            ? `<table class="table">
          <thead><tr>
            <th>${esc(t('nodes.name'))}</th><th>${esc(t('nodes.status'))}</th><th>${esc(t('nodes.host'))}</th>
            <th>${esc(t('nodes.address'))}</th><th>${esc(t('nodes.cpu'))}</th><th>${esc(t('nodes.memory'))}</th>
            <th>${esc(t('nodes.disk'))}</th><th>${esc(t('nodes.vms'))}</th><th>${esc(t('nodes.last_seen'))}</th>
            <th>${esc(t('nodes.actions'))}</th>
          </tr></thead><tbody>
          ${nodes
            .map(
              (n) => `<tr>
              <td><strong>${esc(n.name)}</strong>${n.mode === 'listen' ? ` <span class="small mute">(${esc(t('nodes.mode_listen'))})</span>` : ''}</td>
              <td>${nodeStatusBadge(n)}</td>
              <td class="mono small">${esc(n.hostname || '—')}</td>
              <td class="mono small">${esc(n.address || '—')}</td>
              <td class="small">${n.cpu || '—'}</td>
              <td class="small">${fmtMem(n.mem_mb)}</td>
              <td class="small">${fmtGB(n.disk_free_gb)}</td>
              <td class="small">${n.vm_count || 0}${n.vms_running ? ` <span class="mute">(${n.vms_running} ${esc(t('state.running'))})</span>` : ''}</td>
              <td class="small mute">${esc(n.last_seen ? fmtAgo(n.last_seen) : '—')}</td>
              <td class="actions">
                <button class="btn btn-sm" data-act="node-terminal" data-id="${n.id}" ${n.online ? '' : 'disabled'}>${esc(t('nodes.terminal'))}</button>
                <button class="btn btn-sm" data-act="node-exec" data-id="${n.id}" ${n.online ? '' : 'disabled'}>${esc(t('nodes.exec'))}</button>
                <button class="btn btn-sm" data-act="node-detail" data-id="${n.id}">${esc(t('nodes.detail'))}</button>
                <button class="btn btn-sm btn-danger" data-act="node-delete" data-id="${n.id}" data-name="${esc(n.name)}">${esc(t('action.delete'))}</button>
              </td>
            </tr>`
            )
            .join('')}
          </tbody></table>`
            : `<div class="empty">${esc(t('nodes.empty'))}</div>`
        }
      </div>
    </div>`;

  const search = $('#node-search');
  if (search) {
    search.addEventListener('input', () => {
      state.filters.node = search.value;
      viewNodes(el);
    });
  }
}

async function openAddNode() {
  openModal({
    title: t('nodes.add'),
    body: `
      <div class="field">
        <label>${esc(t('add.name'))}</label>
        <input type="text" id="new-node-name" placeholder="${esc(t('add.name_ph'))}" />
      </div>
      <div class="field">
        <label>${esc(t('add.mode'))}</label>
        <select id="new-node-mode">
          <option value="dial">${esc(t('nodes.mode_dial'))}</option>
          <option value="listen">${esc(t('nodes.mode_listen'))}</option>
        </select>
      </div>
      <div class="field hidden" id="listen-wrap">
        <label>${esc(t('nodes.listen_addr'))}</label>
        <input type="text" id="new-node-listen" placeholder="10.0.0.10:9000" />
      </div>
      <div id="add-result"></div>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="create-node">${esc(t('add.title'))}</button>`,
  });
  const mode = $('#new-node-mode');
  mode.addEventListener('change', () => {
    $('#listen-wrap').classList.toggle('hidden', mode.value !== 'listen');
  });
  $('#new-node-name').focus();
}

async function createNode() {
  const name = $('#new-node-name').value.trim();
  const mode = $('#new-node-mode').value;
  const listen = $('#new-node-listen') ? $('#new-node-listen').value.trim() : '';
  try {
    const data = await api('/api/nodes', { method: 'POST', body: { name, mode, listen_addr: listen } });
    const cmd = data.install_command;
    const agentCmd = `vmworks-agent --server ${location.origin} --token ${data.token}`;
    $('#add-result').innerHTML = `
      <div class="mt16">
        <div class="hint" style="margin-bottom:8px">${esc(t('add.tip'))}</div>
        <div class="copy-row">
          <pre class="code">${esc(cmd)}</pre>
          <button class="btn btn-sm" data-act="copy" data-copy="${esc(cmd)}">${esc(t('action.copy'))}</button>
        </div>
        ${
          mode === 'listen'
            ? `<div class="hint mt16" style="margin-bottom:8px">${esc(t('add.listen_tip'))}</div>
               <div class="copy-row"><pre class="code">${esc(agentCmd + ' --listen-addr ' + (listen || '0.0.0.0:9000'))}</pre>
               <button class="btn btn-sm" data-act="copy" data-copy="${esc(agentCmd + ' --listen-addr ' + (listen || '0.0.0.0:9000'))}">${esc(t('action.copy'))}</button></div>`
            : ''
        }
        <div class="row mt16">
          <span class="small mute">${esc(t('add.download'))}:</span>
          <a class="btn btn-sm" href="/dl/vmworks-agent-linux-amd64">linux/amd64</a>
          <a class="btn btn-sm" href="/dl/vmworks-agent-linux-arm64">linux/arm64</a>
        </div>
        <p class="small mute mt8">${esc(t('add.once'))}</p>
      </div>`;
    const foot = $('.modal-foot');
    if (foot) foot.innerHTML = `<button class="btn" data-act="close-modal">${esc(t('action.close'))}</button>
      <button class="btn btn-primary" data-act="goto-nodes">${esc(t('add.done'))}</button>`;
  } catch (e) {
    toast(e.message, true);
  }
}

async function openNodeDetail(id) {
  try {
    const data = await api('/api/nodes/' + id);
    const n = data.node;
    const vms = data.vms || [];
    const events = data.events || [];
    openModal({
      wide: true,
      title: n.name,
      body: `
        <div class="row" style="margin-bottom:14px">${nodeStatusBadge({ online: data.online, status: n.status })}
          <span class="small mute">${esc(n.id)}</span></div>
        <div class="kv" style="margin-bottom:18px">
          <div class="k">${esc(t('nodes.host'))}</div><div class="v mono">${esc(n.hostname || '—')}</div>
          <div class="k">${esc(t('nodes.address'))}</div><div class="v mono">${esc(n.address || '—')}</div>
          <div class="k">OS</div><div class="v">${esc([n.os, n.arch, n.kernel].filter(Boolean).join(' / ') || '—')}</div>
          <div class="k">${esc(t('nodes.cpu'))}</div><div class="v">${n.cpu || '—'}</div>
          <div class="k">${esc(t('nodes.memory'))}</div><div class="v">${fmtMem(n.mem_mb)}</div>
          <div class="k">${esc(t('nodes.disk'))}</div><div class="v">${fmtGB(n.disk_free_gb)} / ${fmtGB(n.disk_gb)}</div>
          <div class="k">Agent</div><div class="v">${esc(n.agent_version || '—')}</div>
          <div class="k">libvirt</div><div class="v">${n.libvirt ? (n.hypervisor || 'yes') : 'no'}</div>
          <div class="k">${esc(t('nodes.listen_addr'))}</div><div class="v mono">${esc(n.listen_addr || '—')}</div>
        </div>
        <div class="card-head" style="border-top:1px solid var(--border);padding-left:0">${esc(t('vms.title'))} (${vms.length})</div>
        <div class="table-wrap" style="margin-bottom:16px">
          ${
            vms.length
              ? `<table class="table"><thead><tr><th>${esc(t('vms.name'))}</th><th>${esc(t('vms.state'))}</th>
                 <th>${esc(t('vms.vcpus'))}</th><th>${esc(t('vms.memory'))}</th><th>${esc(t('vms.ip'))}</th></tr></thead><tbody>
                 ${vms
                   .map(
                     (v) => `<tr><td>${esc(v.name)}</td><td>${vmStateBadge(v.state)}</td><td>${v.vcpus || '—'}</td>
                     <td class="small">${fmtMem(v.memory_mb)}</td><td class="mono small">${esc(v.ip || '—')}</td></tr>`
                   )
                   .join('')}
                 </tbody></table>`
              : `<div class="empty">${esc(t('vms.empty'))}</div>`
          }
        </div>
        <div class="card-head" style="border-top:1px solid var(--border);padding-left:0">
          ${esc(t('prep.title'))}
          <div class="spacer"></div>
          <button class="btn btn-sm" data-act="node-prepare" data-id="${n.id}" data-apply="0" ${data.online ? '' : 'disabled'}>${esc(t('prep.check'))}</button>
          <button class="btn btn-sm btn-primary" data-act="node-prepare" data-id="${n.id}" data-apply="1" ${data.online ? '' : 'disabled'}>${esc(t('prep.apply'))}</button>
        </div>
        <div id="prep-result" class="mt8" style="margin-bottom:16px"></div>
        <div class="card-head" style="border-top:1px solid var(--border);padding-left:0">${esc(t('events.title'))}</div>
        <div class="table-wrap">
          ${
            events.length
              ? `<table class="table"><tbody>${events
                  .slice(0, 20)
                  .map((e) => `<tr><td class="small mono nowrap">${esc(fmtDate(e.ts))}</td><td class="small">${esc(e.message)}</td></tr>`)
                  .join('')}</tbody></table>`
              : `<div class="empty">${esc(t('events.empty'))}</div>`
          }
        </div>`,
      footer: `
        <button class="btn" data-act="node-inventory" data-id="${n.id}" ${data.online ? '' : 'disabled'}>${esc(t('nodes.inventory'))}</button>
        <button class="btn" data-act="node-terminal" data-id="${n.id}" ${data.online ? '' : 'disabled'}>${esc(t('nodes.terminal'))}</button>
        <button class="btn" data-act="node-exec" data-id="${n.id}" ${data.online ? '' : 'disabled'}>${esc(t('nodes.exec'))}</button>
        <button class="btn btn-primary" data-act="close-modal">${esc(t('action.close'))}</button>`,
    });
  } catch (e) {
    toast(e.message, true);
  }
}

function openNodeExec(id) {
  openModal({
    title: t('nodes.exec'),
    body: `
      <div class="field">
        <label>${esc(t('nodes.exec'))}</label>
        <textarea id="exec-cmd" placeholder="virsh list --all"></textarea>
      </div>
      <pre class="code hidden" id="exec-out" style="max-height:320px;overflow:auto"></pre>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.close'))}</button>
      <button class="btn btn-primary" data-act="run-exec" data-id="${id}">${esc(t('nodes.exec'))}</button>`,
  });
  $('#exec-cmd').focus();
}

async function runNodeExec(id) {
  const cmd = $('#exec-cmd').value.trim();
  if (!cmd) return;
  const out = $('#exec-out');
  out.classList.remove('hidden');
  out.textContent = '...';
  try {
    const res = await api('/api/nodes/' + id + '/exec', { method: 'POST', body: { command: cmd, timeout_sec: 60 } });
    out.textContent = (res.stdout || '') + (res.stderr ? '\n[stderr]\n' + res.stderr : '') + `\n\n[exit ${res.exit_code}] ${res.duration_ms}ms`;
  } catch (e) {
    out.textContent = e.message;
  }
}

/* ---------------- 宿主机环境检查 / 一键配置 ---------------- */

const PREP_BADGE = {
  ok: ['badge-running', 'prep.st_ok'],
  warn: ['badge-paused', 'prep.st_warn'],
  fail: ['badge-error', 'prep.st_fail'],
  skip: ['badge-offline', 'prep.st_skip'],
};

function prepBadge(st) {
  const b = PREP_BADGE[st] || PREP_BADGE.skip;
  return `<span class="badge ${b[0]}">${esc(t(b[1]))}</span>`;
}

async function runPrepare(id, apply) {
  const box = $('#prep-result');
  if (!box) return;
  if (apply && !window.confirm(t('prep.confirm'))) return;
  box.innerHTML = `<div class="small mute">${esc(apply ? t('prep.applying') : t('prep.checking'))}</div>`;
  try {
    const res = await api('/api/nodes/' + id + '/prepare', { method: 'POST', body: { apply: !!apply } });
    box.innerHTML = renderPrepReport(res.report || {});
    if (apply) toast(t('prep.done'));
  } catch (e) {
    box.innerHTML = `<div class="small" style="color:var(--red)">${esc(e.message)}</div>`;
  }
}

function renderPrepReport(rep) {
  if (rep.supported === false) {
    return `<div class="small mute">${esc(rep.message || t('prep.unsupported'))}</div>`;
  }
  const s = rep.summary || {};
  const gpus = rep.gpus || [];
  const items = rep.items || [];
  const applied = rep.applied || [];
  const gpuTable = gpus.length
    ? `<div class="table-wrap" style="margin-bottom:12px">
         <table class="table"><thead><tr>
           <th>${esc(t('prep.gpu_addr'))}</th><th>${esc(t('prep.gpu_name'))}</th><th>VID:PID</th>
           <th>${esc(t('prep.gpu_driver'))}</th><th>${esc(t('prep.gpu_group'))}</th>
         </tr></thead><tbody>
           ${gpus
             .map(
               (g) => `<tr><td class="mono small nowrap">${esc(g.address || '—')}</td><td class="small">${esc(g.name || '—')}</td>
                 <td class="mono small nowrap">${esc(g.vid_pid || '—')}</td>
                 <td class="small nowrap">${esc(g.driver || '—')}</td>
                 <td class="mono small nowrap">${esc(g.iommu_group || '—')}</td></tr>`
             )
             .join('')}
         </tbody></table></div>`
    : '';
  const itemRows = items
    .map(
      (it) => `<tr>
        <td class="small">${esc(it.title)}</td>
        <td class="nowrap">${prepBadge(it.status)}${
        it.fixable ? ` <span class="small mute">${esc(t('prep.auto'))}</span>` : ''
      }</td>
        <td class="small">${esc(it.detail || '')}${
        it.hint && it.status !== 'ok' && it.status !== 'skip'
          ? `<div class="mute">→ ${esc(it.hint)}</div>`
          : ''
      }</td></tr>`
    )
    .join('');
  return `
    <div class="row" style="flex-wrap:wrap;gap:10px;margin-bottom:10px">
      <span class="small">${prepBadge('ok')} ${s.ok || 0}</span>
      <span class="small">${prepBadge('warn')} ${s.warn || 0}</span>
      <span class="small">${prepBadge('fail')} ${s.fail || 0}</span>
      <span class="small">${prepBadge('skip')} ${s.skip || 0}</span>
      <div class="spacer"></div>
      <span class="small mute">${esc([rep.os, rep.kernel].filter(Boolean).join(' / '))}</span>
    </div>
    <div class="kv" style="margin-bottom:12px">
      <div class="k">CPU</div><div class="v small">${esc([rep.cpu_model, rep.cpu_vendor].filter(Boolean).join(' · ') || '—')}</div>
      <div class="k">${esc(t('prep.virt'))}</div><div class="v small">${rep.virtualization ? 'yes' : 'no'}</div>
      <div class="k">IOMMU</div><div class="v small">${rep.iommu_enabled ? 'on' : 'off'}</div>
      <div class="k">${esc(t('prep.kernel_args'))}</div><div class="v mono small">${esc(rep.kernel_args || '—')}</div>
    </div>
    ${gpuTable}
    <div class="table-wrap" style="max-height:300px;overflow:auto">
      <table class="table"><thead><tr>
        <th>${esc(t('prep.item'))}</th><th>${esc(t('prep.status'))}</th><th>${esc(t('prep.detail'))}</th>
      </tr></thead><tbody>${itemRows || `<tr><td colspan="3" class="small mute">${esc(t('prep.empty'))}</td></tr>`}</tbody></table>
    </div>
    ${
      applied.length
        ? `<div class="small" style="margin-top:10px"><strong>${esc(t('prep.applied'))}</strong>
             <ul style="margin:6px 0 0 18px">${applied.map((a) => `<li>${esc(a)}</li>`).join('')}</ul></div>`
        : ''
    }
    ${
      rep.needs_reboot
        ? `<div class="small" style="margin-top:10px;color:var(--amber)">${esc(t('prep.reboot_hint'))}</div>`
        : ''
    }`;
}

/* ---------------- 虚拟机 ---------------- */

function vmStateBadge(s) {
  const st = String(s || '').toLowerCase();
  if (st === 'running') return `<span class="badge badge-running">${esc(t('state.running'))}</span>`;
  if (st === 'shut off' || st === 'stopped' || st === 'shutdown') return `<span class="badge badge-stopped">${esc(t('state.stopped'))}</span>`;
  if (st.indexOf('paus') === 0) return `<span class="badge badge-paused">${esc(t('state.paused'))}</span>`;
  if (st === 'crashed') return `<span class="badge badge-error">${esc(t('state.crashed'))}</span>`;
  return `<span class="badge badge-offline">${esc(s || t('state.other'))}</span>`;
}

async function viewVMs(el) {
  const data = await api('/api/vms');
  state.vms = data.vms || [];
  const q = state.filters.vm.toLowerCase();
  const nodeFilter = state.filters.vmNode;
  const nodeOpts = [{ id: '', name: t('action.all') }].concat(
    Array.from(new Set(state.vms.map((v) => v.node_id))).map((id) => {
      const found = state.vms.find((v) => v.node_id === id);
      return { id, name: (found && found.node_name) || id };
    })
  );
  const vms = state.vms.filter(
    (v) => (!q || (v.name + ' ' + (v.ip || '')).toLowerCase().indexOf(q) >= 0) && (!nodeFilter || v.node_id === nodeFilter)
  );

  el.innerHTML = `
    <div class="page-head">
      <div><h2>${esc(t('vms.title'))}</h2><p>${esc(t('vms.desc'))}</p></div>
      <div class="spacer"></div>
      <input class="search" id="vm-search" placeholder="${esc(t('action.search'))}" value="${esc(state.filters.vm)}" />
      <select id="vm-node-filter" class="search">
        ${nodeOpts.map((n) => `<option value="${esc(n.id)}" ${n.id === nodeFilter ? 'selected' : ''}>${esc(n.name)}</option>`).join('')}
      </select>
      <button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
    </div>
    <div class="card">
      <div class="table-wrap">
        ${
          vms.length
            ? `<table class="table">
          <thead><tr><th>${esc(t('vms.name'))}</th><th>${esc(t('vms.state'))}</th><th>${esc(t('vms.node'))}</th>
            <th>${esc(t('vms.vcpus'))}</th><th>${esc(t('vms.memory'))}</th><th>${esc(t('vms.ip'))}</th>
            <th>${esc(t('vms.actions'))}</th></tr></thead><tbody>
          ${vms
            .map((v) => {
              const running = String(v.state || '').toLowerCase() === 'running';
              return `<tr>
                <td><strong>${esc(v.name)}</strong>${v.os ? ` <span class="small mute">${esc(v.os)}</span>` : ''}</td>
                <td>${vmStateBadge(v.state)}</td>
                <td class="small"><span class="mono">${esc(v.node_name || '')}</span>
                  ${v.node_online ? '' : `<span class="small mute">(${esc(t('status.offline'))})</span>`}</td>
                <td class="small">${v.vcpus || '—'}</td>
                <td class="small">${fmtMem(v.memory_mb)}</td>
                <td class="mono small">${esc(v.ip || '—')}</td>
                <td class="actions">
                  <button class="btn btn-sm" data-act="vm-connect" data-id="${v.id}">${esc(t('vms.connect'))}</button>
                  <button class="btn btn-sm" data-act="vm-terminal" data-id="${v.id}" ${v.ip ? '' : 'disabled'}>${esc(t('vms.terminal'))}</button>
                  ${
                    running
                      ? `<button class="btn btn-sm" data-act="vm-action" data-id="${v.id}" data-vm-action="shutdown">${esc(t('vms.shutdown'))}</button>`
                      : `<button class="btn btn-sm" data-act="vm-action" data-id="${v.id}" data-vm-action="start">${esc(t('vms.start'))}</button>`
                  }
                  <button class="btn btn-sm" data-act="vm-actions" data-id="${v.id}" data-name="${esc(v.name)}">&hellip;</button>
                </td></tr>`;
            })
            .join('')}
          </tbody></table>`
            : `<div class="empty">${esc(t('vms.empty'))}</div>`
        }
      </div>
    </div>`;

  const search = $('#vm-search');
  search.addEventListener('input', () => {
    state.filters.vm = search.value;
    viewVMs(el);
  });
  $('#vm-node-filter').addEventListener('change', (e) => {
    state.filters.vmNode = e.target.value;
    viewVMs(el);
  });
}

async function vmAction(id, action) {
  try {
    const res = await api('/api/vms/' + id + '/action', { method: 'POST', body: { action } });
    if (res.exit_code !== 0) toast((res.output || '').trim() || 'exit ' + res.exit_code, true);
    else toast(t('vms.action_ok'));
    setTimeout(render, 900);
  } catch (e) {
    toast(e.message, true);
  }
}

function openVMActions(id, name) {
  openModal({
    title: name,
    body: `
      <div class="row">
        <button class="btn" data-act="vm-action" data-id="${id}" data-vm-action="start">${esc(t('vms.start'))}</button>
        <button class="btn" data-act="vm-action" data-id="${id}" data-vm-action="shutdown">${esc(t('vms.shutdown'))}</button>
        <button class="btn" data-act="vm-action" data-id="${id}" data-vm-action="reboot">${esc(t('vms.reboot'))}</button>
        <button class="btn btn-danger" data-act="vm-action" data-id="${id}" data-vm-action="destroy">${esc(t('vms.forceoff'))}</button>
      </div>
      <p class="small mute mt16">${esc(t('vms.force_confirm', { name }))}</p>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.close'))}</button>`,
  });
}

async function openVMConnection(id) {
  try {
    const data = await api('/api/vms/' + id + '/connection');
    const vm = data.vm;
    const protos = data.protocols || [];
    const cards = protos
      .map((p) => {
        const val = p.enabled ? (p.uri || p.command || '') : t('conn.not_configured');
        return `<div class="proto">
          <div class="proto-head"><span class="proto-name">${esc(p.name)}</span>
            ${p.enabled ? '<span class="badge badge-online">OK</span>' : `<span class="badge badge-offline">${esc(t('conn.not_configured'))}</span>`}
          </div>
          <div class="val">${esc(val)}</div>
          <div class="row tight">
            ${p.enabled ? `<button class="btn btn-sm" data-act="copy" data-copy="${esc(p.uri || p.command || '')}">${esc(t('action.copy'))}</button>` : ''}
            ${p.name === 'ssh' && p.enabled ? `<button class="btn btn-sm" data-act="vm-terminal" data-id="${vm.id}">${esc(t('conn.web_terminal'))}</button>` : ''}
            ${p.name === 'rdp' && p.enabled ? `<a class="btn btn-sm" href="/api/vms/${vm.id}/remote.rdp">${esc(t('conn.rdp_file'))}</a>` : ''}
          </div>
          ${p.command && p.enabled ? `<div class="muted small mt8 mono">${esc(p.command)}</div>` : ''}
          ${p.note ? `<div class="muted small mt8">${esc(p.note)}</div>` : ''}
        </div>`;
      })
      .join('');

    openModal({
      wide: true,
      title: vm.name + ' · ' + t('conn.title'),
      body: `
        <div class="row small mute" style="margin-bottom:12px">
          <span>${esc(t('vms.node'))}: <span class="mono">${esc(data.node.name || '')}</span></span>
          <span>${esc(t('vms.state'))}: </span>${vmStateBadge(vm.state)}
          <span class="mono">${esc(vm.uuid || '')}</span>
        </div>
        <div class="proto-grid">${cards}</div>
        <div class="hint mt16">${esc(t('conn.tunnel_hint'))} <code>${esc(data.tunnel_ws)}?proto=vnc</code></div>
        <details class="mt16">
          <summary class="small dim" style="cursor:pointer">${esc(t('conn.settings'))}</summary>
          <div class="grid-2 mt16">
            <div class="field"><label>${esc(t('conn.field_ip'))}</label><input type="text" id="vm-ip" value="${esc(vm.ip || '')}" placeholder="192.168.122.10" /></div>
            <div class="field"><label>${esc(t('conn.field_os'))}</label><input type="text" id="vm-os" value="${esc(vm.os || '')}" placeholder="ubuntu 22.04" /></div>
            <div class="field"><label>${esc(t('conn.field_ssh_user'))}</label><input type="text" id="vm-ssh-user" value="${esc(vm.ssh_user || '')}" placeholder="root" /></div>
            <div class="field"><label>${esc(t('conn.field_ssh_port'))}</label><input type="number" id="vm-ssh-port" value="${vm.ssh_port || ''}" placeholder="22" /></div>
            <div class="field"><label>${esc(t('conn.field_rdp_port'))}</label><input type="number" id="vm-rdp-port" value="${vm.rdp_port || ''}" placeholder="3389" /></div>
            <div class="field"><label>${esc(t('conn.field_spice_port'))}</label><input type="number" id="vm-spice-port" value="${vm.spice_port || ''}" placeholder="5930" /></div>
            <div class="field"><label>${esc(t('conn.field_rustdesk'))}</label><input type="text" id="vm-rustdesk" value="${esc(vm.rustdesk_id || '')}" /></div>
            <div class="field"><label>${esc(t('conn.field_notes'))}</label><input type="text" id="vm-notes" value="${esc(vm.notes || '')}" /></div>
          </div>
          <button class="btn btn-primary btn-sm" data-act="vm-save-settings" data-id="${vm.id}">${esc(t('action.save'))}</button>
        </details>`,
      footer: `<button class="btn" data-act="close-modal">${esc(t('action.close'))}</button>`,
    });
  } catch (e) {
    toast(e.message, true);
  }
}

async function saveVMSettings(id) {
  const num = (v) => {
    const n = parseInt(v, 10);
    return isNaN(n) ? 0 : n;
  };
  try {
    await api('/api/vms/' + id, {
      method: 'PATCH',
      body: {
        ip: $('#vm-ip').value.trim(),
        os: $('#vm-os').value.trim(),
        ssh_user: $('#vm-ssh-user').value.trim(),
        ssh_port: num($('#vm-ssh-port').value),
        rdp_port: num($('#vm-rdp-port').value),
        spice_port: num($('#vm-spice-port').value),
        rustdesk_id: $('#vm-rustdesk').value.trim(),
        notes: $('#vm-notes').value.trim(),
      },
    });
    toast(t('conn.saved'));
    closeModal();
    render();
  } catch (e) {
    toast(e.message, true);
  }
}

/* ---------------- 终端 ---------------- */

function terminalSession(opts) {
  const overlay = document.createElement('div');
  overlay.className = 'term-overlay';
  overlay.innerHTML = `
    <div class="term-window">
      <div class="term-head">
        <div class="term-dots"><i></i><i></i><i></i></div>
        <span>${esc(opts.title || '')}</span>
        <div class="spacer"></div>
        <span class="term-status small mute">${esc(t('term.connecting'))}</span>
        <button class="btn btn-sm" data-term-close>${esc(t('term.close'))}</button>
      </div>
      <div class="term-body-wrap" style="flex:1;display:flex;overflow:hidden"></div>
    </div>`;
  document.body.appendChild(overlay);
  const bodyWrap = overlay.querySelector('.term-body-wrap');
  const statusEl = overlay.querySelector('.term-status');

  const proto = location.protocol === 'https:' ? 'wss://' : 'ws://';
  const url = proto + location.host + opts.path;
  let ws = null;
  let closed = false;
  const params = opts.query || {};
  const qs = Object.keys(params)
    .map((k) => k + '=' + encodeURIComponent(params[k]))
    .join('&');

  const term = new window.Term(bodyWrap, {
    onData: (data) => {
      if (ws && ws.readyState === 1) ws.send(new TextEncoder().encode(data));
    },
    onResize: (cols, rows) => {
      if (ws && ws.readyState === 1) ws.send(JSON.stringify({ type: 'resize', cols, rows }));
    },
  });

  const cleanup = () => {
    if (closed) return;
    closed = true;
    try {
      if (ws && ws.readyState === 1) {
        ws.send(JSON.stringify({ type: 'close' }));
        ws.close();
      }
    } catch (e) {}
    setTimeout(() => {
      term.dispose();
      overlay.remove();
    }, 30);
  };

  overlay.querySelector('[data-term-close]').addEventListener('click', cleanup);
  overlay.addEventListener('mousedown', (e) => {
    if (e.target === overlay) cleanup();
  });
  const onKey = (e) => {
    if (e.key === 'Escape' && e.ctrlKey) cleanup();
  };
  document.addEventListener('keydown', onKey);
  overlay.addEventListener('remove', () => document.removeEventListener('keydown', onKey));

  ws = new WebSocket(url + (qs ? '?' + qs : ''));
  ws.binaryType = 'arraybuffer';
  ws.onopen = () => {
    if (opts.init) ws.send(JSON.stringify(Object.assign({ type: 'init' }, opts.init)));
    setTimeout(() => term.fit(), 30);
    term.focus();
  };
  ws.onmessage = (ev) => {
    if (typeof ev.data === 'string') {
      let msg = null;
      try {
        msg = JSON.parse(ev.data);
      } catch (e) {}
      if (!msg) return;
      if (msg.type === 'ready') {
        statusEl.textContent = t('term.connected');
      } else if (msg.type === 'error') {
        statusEl.textContent = msg.message || 'error';
        term.write('\r\n\x1b[31m' + (msg.message || 'error') + '\x1b[0m\r\n');
      } else if (msg.type === 'exit') {
        statusEl.textContent = t('term.exited');
        term.write('\r\n\x1b[33m' + t('term.exited') + '\x1b[0m\r\n');
      }
      return;
    }
    term.write(ev.data);
  };
  ws.onclose = () => {
    statusEl.textContent = t('term.exited');
  };
  ws.onerror = () => {
    statusEl.textContent = 'websocket error';
  };
  return { close: cleanup };
}

function openVMSSH(vmId, vmName) {
  openModal({
    title: t('conn.ssh_login') + ' · ' + (vmName || ''),
    body: `
      <div class="field"><label>${esc(t('conn.username'))}</label><input type="text" id="ssh-user" placeholder="root" value="" /></div>
      <div class="field"><label>${esc(t('conn.password'))}</label><input type="password" id="ssh-pass" /></div>
      <div class="field"><label>${esc(t('conn.private_key'))}</label><textarea id="ssh-key" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"></textarea></div>
      <p class="hint">SSH 流量经节点代理转发，无需服务端直连虚拟机网络。</p>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="ssh-connect" data-id="${vmId}">${esc(t('conn.connect'))}</button>`,
  });
}

function startSSH(id) {
  const username = $('#ssh-user').value.trim();
  const password = $('#ssh-pass').value;
  const key = $('#ssh-key').value;
  if (!username || (!password && !key.trim())) {
    toast(t('conn.username') + ' / ' + t('conn.password'), true);
    return;
  }
  closeModal();
  terminalSession({
    title: 'ssh · ' + username,
    path: '/api/vms/' + id + '/terminal',
    init: { username, password, private_key: key, cols: 100, rows: 30 },
  });
}

/* ---------------- 事件 ---------------- */

async function viewEvents(el) {
  const data = await api('/api/events?limit=200');
  const events = data.events || [];
  el.innerHTML = `
    <div class="page-head">
      <div><h2>${esc(t('events.title'))}</h2><p>${esc(t('events.desc'))}</p></div>
      <div class="spacer"></div>
      <button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
    </div>
    <div class="card">
      <div class="table-wrap">
        ${
          events.length
            ? `<table class="table"><thead><tr><th>${esc(t('events.time'))}</th><th>${esc(t('events.level'))}</th>
              <th>${esc(t('events.kind'))}</th><th>${esc(t('events.message'))}</th></tr></thead><tbody>
              ${events
                .map(
                  (e) => `<tr><td class="mono small nowrap">${esc(fmtDate(e.ts))}</td>
                  <td>${e.level === 'warn' ? '<span class="badge badge-paused">warn</span>' : '<span class="badge badge-offline">info</span>'}</td>
                  <td class="small mono">${esc(e.kind)}</td><td class="small">${esc(e.message)}</td></tr>`
                )
                .join('')}
              </tbody></table>`
            : `<div class="empty">${esc(t('events.empty'))}</div>`
        }
      </div>
    </div>`;
}

/* ---------------- 设置 ---------------- */

function viewSettings(el) {
  const meta = state.meta || {};
  el.innerHTML = `
    <div class="page-head"><div><h2>${esc(t('settings.title'))}</h2></div></div>
    <div class="card" style="margin-bottom:16px">
      <div class="card-head">${esc(t('settings.password'))}</div>
      <div class="card-body">
        <div class="grid-2">
          <div class="field"><label>${esc(t('settings.old_password'))}</label><input type="password" id="old-pass" /></div>
          <div class="field"><label>${esc(t('settings.new_password'))}</label><input type="password" id="new-pass" /></div>
        </div>
        <button class="btn btn-primary btn-sm" data-act="change-password">${esc(t('action.save'))}</button>
      </div>
    </div>
    <div class="card">
      <div class="card-head">${esc(t('settings.mcp'))}</div>
      <div class="card-body">
        <div class="kv">
          <div class="k">${esc(t('settings.mcp'))}</div>
          <div class="v">${meta.mcp_enabled ? esc(t('settings.mcp_on')) : esc(t('settings.mcp_off'))}</div>
          <div class="k">${esc(t('settings.version'))}</div><div class="v mono">${esc(meta.version || '')}</div>
          <div class="k">${esc(t('settings.data_dir'))}</div><div class="v mono">${esc(meta.data_dir || '—')}</div>
          <div class="k">${esc(t('settings.language'))}</div>
          <div class="v">${LANG === 'zh' ? '中文' : 'English'}</div>
        </div>
      </div>
    </div>`;
}

async function changePassword() {
  const oldP = $('#old-pass').value;
  const newP = $('#new-pass').value;
  if (newP.length < 8) {
    toast(t('settings.new_password'), true);
    return;
  }
  try {
    await api('/api/password', { method: 'POST', body: { old_password: oldP, new_password: newP } });
    toast(t('settings.password_ok'));
    $('#old-pass').value = '';
    $('#new-pass').value = '';
  } catch (e) {
    toast(e.message, true);
  }
}

/* ---------------- 交互绑定 ---------------- */

document.addEventListener('click', async (ev) => {
  const target = ev.target.closest('[data-act]');
  if (!target) return;
  const act = target.dataset.act;
  const id = target.dataset.id;
  const vm = state.vms.find((v) => v.id === id);

  switch (act) {
    case 'nav':
      setView(target.dataset.view);
      break;
    case 'lang':
      setLang(target.dataset.lang);
      renderShell();
      render();
      break;
    case 'logout':
      try {
        await api('/api/logout', { method: 'POST' });
      } catch (e) {}
      state.user = null;
      renderLogin();
      break;
    case 'refresh':
      render();
      break;
    case 'close-modal':
      closeModal();
      break;
    case 'copy':
      copyText(target.dataset.copy || '');
      break;
    case 'add-node':
      openAddNode();
      break;
    case 'create-node':
      createNode();
      break;
    case 'goto-nodes':
      closeModal();
      setView('nodes');
      break;
    case 'node-detail':
      openNodeDetail(id);
      break;
    case 'node-terminal':
      if (document.querySelector('.term-overlay')) return;
      const node = state.nodes.find((n) => n.id === id);
      terminalSession({
        title: (node ? node.name : id) + ' · shell',
        path: '/api/nodes/' + id + '/terminal',
        query: { cols: 100, rows: 30 },
      });
      break;
    case 'node-exec':
      openNodeExec(id);
      break;
    case 'run-exec':
      runNodeExec(id);
      break;
    case 'node-inventory':
      try {
        await api('/api/nodes/' + id + '/inventory', { method: 'POST' });
        toast(t('nodes.inventory'));
      } catch (e) {
        toast(e.message, true);
      }
      break;
    case 'node-prepare':
      runPrepare(id, target.dataset.apply === '1');
      break;
    case 'node-delete': {
      const name = target.dataset.name || '';
      if (!window.confirm(t('nodes.delete_confirm', { name }))) return;
      try {
        await api('/api/nodes/' + id, { method: 'DELETE' });
        render();
      } catch (e) {
        toast(e.message, true);
      }
      break;
    }
    case 'vm-connect':
      openVMConnection(id);
      break;
    case 'vm-terminal':
      openVMSSH(id, vm ? vm.name : '');
      break;
    case 'ssh-connect':
      startSSH(id);
      break;
    case 'vm-action':
      vmAction(id, target.dataset.vmAction);
      break;
    case 'vm-actions':
      openVMActions(id, target.dataset.name || '');
      break;
    case 'vm-save-settings':
      saveVMSettings(id);
      break;
    case 'change-password':
      changePassword();
      break;
    default:
      break;
  }
});

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && $('#modal-root .modal-mask') && !document.querySelector('.term-overlay')) {
    closeModal();
  }
});

window.addEventListener('hashchange', () => {
  const view = (location.hash || '#/overview').replace('#/', '');
  if (NAV.indexOf(view) >= 0 && view !== state.view) {
    state.view = view;
    if ($('#nav')) {
      $('#nav').innerHTML = navHTML();
      render();
    }
  }
});

document.addEventListener('DOMContentLoaded', () => {
  setLang(LANG);
  boot(false);
});
