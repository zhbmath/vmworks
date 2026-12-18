/* vmworks 控制台前端 —— PVE 风格：左侧树 / 中间主区 / 底部任务日志 */
'use strict';

const state = {
  user: null,
  meta: {},
  nodes: [],
  vms: [],
  events: [],
  assets: [],
  overview: null,
  sel: { type: 'dc', id: '' },
  tab: 'summary',
  expanded: {},
  q: '',
  dock: 'tasks',
  dockOpen: true,
  timer: null,
  inited: false,
};

const $ = (sel, root) => (root || document).querySelector(sel);
const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));

const TABS = {
  dc: ['summary', 'nodes', 'vms', 'storage', 'network'],
  storage: ['storage'],
  network: ['network'],
  backup: ['backup'],
  node: ['summary', 'vms', 'storage', 'network', 'prepare', 'tasks'],
  vm: ['summary', 'hardware', 'storage', 'network', 'connections', 'tasks'],
  settings: ['general', 'security'],
};

const ICON = {
  dc: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="2" y="2.5" width="12" height="4" rx="1"/><rect x="2" y="9.5" width="12" height="4" rx="1"/><circle cx="4.6" cy="4.5" r=".7" fill="currentColor" stroke="none"/><circle cx="4.6" cy="11.5" r=".7" fill="currentColor" stroke="none"/></svg>',
  // 单个节点：塔式服务器 / 工作站（机箱 + 硬盘位 + 电源键）
  node: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="4.2" y="1.8" width="7.6" height="12.4" rx="1.3"/><path d="M6 4.3h4M6 6.3h4"/><circle cx="8" cy="11.2" r=".9"/></svg>',
  // 节点分组：机架上的多台服务器
  group: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="2.5" y="1.6" width="11" height="3.6" rx=".9"/><rect x="2.5" y="6.2" width="11" height="3.6" rx=".9"/><rect x="2.5" y="10.8" width="11" height="3.6" rx=".9"/><path d="M4.9 3.4h.01M4.9 8h.01M4.9 12.6h.01"/></svg>',
  vm: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="2" y="3" width="12" height="8.5" rx="1.2"/><path d="M6 13.5h4"/></svg>',
  gear: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><circle cx="8" cy="8" r="2.2"/><path d="M8 1.8v1.4M8 12.8v1.4M1.8 8h1.4M12.8 8h1.4M3.6 3.6l1 1M11.4 11.4l1 1M12.4 3.6l-1 1M4.6 11.4l-1 1"/></svg>',
  pool: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><ellipse cx="8" cy="4" rx="5" ry="2"/><path d="M3 4v8c0 1.1 2.2 2 5 2s5-.9 5-2V4M3 8c0 1.1 2.2 2 5 2s5-.9 5-2"/></svg>',
  net: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><circle cx="8" cy="8" r="2"/><circle cx="3" cy="3" r="1.4"/><circle cx="13" cy="3" r="1.4"/><circle cx="3" cy="13" r="1.4"/><circle cx="13" cy="13" r="1.4"/><path d="M4 4.2 6.4 6.4M11.6 6.4 12 4.2M6.4 9.6 4.2 11.8M9.6 9.6l2.2 2.2"/></svg>',
  backup: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M8 2.2v7.1M5.2 6.6 8 9.4l2.8-2.8"/><path d="M2.6 10.4v2.1c0 .6.5 1.1 1.1 1.1h8.6c.6 0 1.1-.5 1.1-1.1v-2.1"/></svg>',
  search: '<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><circle cx="7" cy="7" r="4.2"/><path d="M10.2 10.2 13.5 13.5"/></svg>',
  caret: '<svg width="9" height="9" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 3.5 11 8l-5 4.5"/></svg>',
};

/* ---------------- 基础工具 ---------------- */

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
  return (
    p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds())
  );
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

function toast(msg, isErr, ms) {
  const root = $('#toast-root') || document.body;
  const el = document.createElement('div');
  el.className = 'toast' + (isErr ? ' err' : '');
  el.textContent = msg;
  // 长提示（如 qga 安装指引）可由调用方指定停留时间，点击可提前关闭
  el.addEventListener('click', () => el.remove());
  root.appendChild(el);
  setTimeout(() => el.remove(), ms || (isErr ? 4200 : 2200));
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
      <form class="login-card" id="login-form" autocomplete="off">
        <div class="login-logo"><img class="brand-logo" src="/logo.png" alt="vmworks" /><h1>vmworks</h1></div>
        <p class="login-sub">${esc(t('login.subtitle'))}</p>
        <div class="field">
          <label>${esc(t('login.username'))}</label>
          <input type="text" name="username" autocomplete="username" value="admin" />
        </div>
        <div class="field">
          <label>${esc(t('login.password'))}</label>
          <input type="password" name="password" autocomplete="new-password" />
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

/* ---------------- 骨架 ---------------- */

function buildShell() {
  const u = state.user || {};
  const ver = (state.meta && state.meta.version) || '';
  $('#root').innerHTML = `
    <div class="app">
      <header class="topbar">
        <div class="brand"><img class="brand-logo" src="/logo.png" alt="vmworks" />vmworks ${ver ? `<span class="ver">${esc(ver)}</span>` : ''}</div>
        <div class="top-search">
          ${ICON.search}
          <input id="global-search" type="text" placeholder="${esc(t('ui.search_ph'))}" value="${esc(state.q)}" />
        </div>
        <div class="topbar-right">
          <div class="lang-switch">
            <button data-act="lang" data-lang="zh" class="${LANG === 'zh' ? 'active' : ''}">中文</button>
            <button data-act="lang" data-lang="en" class="${LANG === 'en' ? 'active' : ''}">EN</button>
          </div>
          <span class="user-chip"><span class="avatar">${esc(String(u.username || 'a').slice(0, 1).toUpperCase())}</span>${esc(u.username || '')}</span>
          <button class="btn btn-ghost btn-sm" data-act="sel-settings" title="${esc(t('tree.settings'))}">${ICON.gear}</button>
          <button class="btn btn-ghost btn-sm" data-act="logout">${esc(t('action.logout'))}</button>
        </div>
      </header>
      <div class="workspace">
        <aside class="sidebar">
          <div class="sidebar-head">${esc(t('tree.title'))}
            <button class="btn btn-ghost btn-sm" data-act="refresh" title="${esc(t('action.refresh'))}">⟳</button>
          </div>
          <div class="tree" id="tree"></div>
        </aside>
        <section class="maincol">
          <div class="tabbar" id="tabbar"></div>
          <div class="content" id="content"></div>
        </section>
      </div>
      <footer class="dock" id="dock"></footer>
      <div id="modal-root"></div>
      <div id="toast-root"></div>
    </div>`;

  const search = $('#global-search');
  if (search) {
    search.addEventListener('input', () => {
      state.q = search.value;
      renderTree();
    });
  }
}

/* ---------------- 数据加载 ---------------- */

async function loadAll() {
  const [nodes, vms, events, assets] = await Promise.all([
    api('/api/nodes'),
    api('/api/vms'),
    api('/api/events?limit=200'),
    api('/api/networks').catch(() => ({ nodes: [] })),
  ]);
  state.nodes = nodes.nodes || [];
  state.vms = vms.vms || [];
  state.events = events.events || [];
  state.assets = assets.nodes || [];
  if (!state.inited) {
    state.inited = true;
    // 首次进入时展开所有带虚拟机的节点
    state.nodes.forEach((n) => {
      if (state.vms.some((v) => v.node_id === n.id)) state.expanded[n.id] = true;
    });
  }
}

async function boot(force) {
  try {
    const me = await api('/api/me');
    state.user = me.user;
    state.meta = me;
  } catch (e) {
    return;
  }
  const route = parseHash();
  state.sel = route.sel;
  state.tab = route.tab;
  if (force && !location.hash) writeHash();
  buildShell();
  try {
    await loadAll();
  } catch (e) {
    $('#content').innerHTML = `<div class="empty">${esc(e.message || t('err.request'))}</div>`;
    return;
  }
  render();
  startAutoRefresh();
}

function parseHash() {
  const raw = (location.hash || '').replace(/^#\/?/, '');
  const p = raw.split('/').filter(Boolean);
  if (!p.length) return { sel: { type: 'dc', id: '' }, tab: 'summary' };
  if (p[0] === 'node' && p[1]) return { sel: { type: 'node', id: p[1] }, tab: p[2] || 'summary' };
  if (p[0] === 'vm' && p[1]) return { sel: { type: 'vm', id: p[1] }, tab: p[2] || 'summary' };
  if (p[0] === 'settings') return { sel: { type: 'settings', id: '' }, tab: p[1] || 'general' };
  if (p[0] === 'backup') return { sel: { type: 'backup', id: '' }, tab: 'backup' };
  // 存储 / 网络按层级区分：dc（全集群）| node（单节点）| vm（单虚机）
  if (p[0] === 'storage' || p[0] === 'network') {
    const scope = p[1] === 'node' || p[1] === 'vm' ? p[1] : 'dc';
    return { sel: { type: p[0], id: scope === 'dc' ? '' : p[2] || '', scope }, tab: p[0] };
  }
  return { sel: { type: 'dc', id: '' }, tab: p[1] || 'summary' };
}

function writeHash() {
  let h = '#/dc/' + state.tab;
  if (state.sel.type === 'node') h = '#/node/' + state.sel.id + '/' + state.tab;
  else if (state.sel.type === 'vm') h = '#/vm/' + state.sel.id + '/' + state.tab;
  else if (state.sel.type === 'settings') h = '#/settings/' + state.tab;
  else if (state.sel.type === 'backup') h = '#/backup';
  else if (state.sel.type === 'storage' || state.sel.type === 'network') {
    const scope = state.sel.scope || 'dc';
    h = '#/' + state.sel.type + '/' + scope + (scope === 'dc' ? '' : '/' + state.sel.id);
  }
  if (location.hash !== h) history.replaceState(null, '', h);
}

/* ---------------- 渲染入口 ---------------- */

function render() {
  renderTree();
  renderTabs();
  renderContent();
  renderDock();
}

function renderTree() {
  const el = $('#tree');
  if (!el) return;
  const q = state.q.trim().toLowerCase();
  const hit = (s) => !q || String(s || '').toLowerCase().indexOf(q) >= 0;

  const nodes = state.nodes.filter((n) => hit(n.name) || hit(n.hostname) || hit(n.address));
  const vmOf = (id) => state.vms.filter((v) => v.node_id === id && (hit(v.name) || hit(v.ip)));

  // 「节点」分组：与存储 / 网络平级，节点列表放在它下面（默认展开，搜索时强制展开）
  const groupOpen = !!q || state.expanded['nodes:group'] !== false;

  let html = `
    <div class="tree-item ${state.sel.type === 'dc' ? 'active' : ''}" data-act="sel-dc">
      ${ICON.dc}<span class="label">${esc(t('tree.dc'))}</span>
      <span class="mute small" style="margin-left:auto">${state.nodes.length}</span>
    </div>
    ${treeScopeRow('storage', 'dc', '', 22)}
    ${treeScopeRow('network', 'dc', '', 22)}
    ${treeBackupRow(22)}
    <div class="tree-item group" style="padding-left:22px" data-act="toggle-nodes">
      ${ICON.group}<span class="label">${esc(t('tree.nodes'))}</span>
      <span class="mute small" style="margin-left:auto">${state.nodes.length}</span>
      <span class="tree-caret tree-caret-end ${groupOpen ? 'open' : ''}">${ICON.caret}</span>
    </div>`;

  if (groupOpen) nodes.forEach((n) => {
    const vms = vmOf(n.id);
    const open = !!state.expanded[n.id];
    const active = state.sel.type === 'node' && state.sel.id === n.id;
    html += `
      <div class="tree-item node ${active ? 'active' : ''}" style="padding-left:40px" data-act="sel-node" data-id="${esc(n.id)}">
        ${ICON.node}<span class="label">${esc(n.name)}</span>
        ${String(n.hypervisor || '').toLowerCase() === 'pve' ? `<span class="badge badge-paused" style="height:14px;padding:0 5px;font-size:9px;margin-left:4px">PVE</span>` : ''}
        <span class="dot-state ${n.online ? 'on' : 'off'}"></span>
        <span class="tree-caret tree-caret-end ${open ? 'open' : ''}" data-act="toggle-node" data-id="${esc(n.id)}">${ICON.caret}</span>
      </div>`;
    if (open) {
      html += treeScopeRow('storage', 'node', n.id, 58) + treeScopeRow('network', 'node', n.id, 58);
      vms.forEach((v) => {
        const running = String(v.state || '').toLowerCase() === 'running';
        const vactive = state.sel.type === 'vm' && state.sel.id === v.id;
        html += `
          <div class="tree-item vm ${vactive ? 'active' : ''}" style="padding-left:58px" data-act="sel-vm" data-id="${esc(v.id)}">
            ${ICON.vm}<span class="label">${esc(v.name)}</span>
            ${v.template ? `<span class="badge badge-paused" style="height:14px;padding:0 5px;font-size:9px;margin-left:4px">${esc(t('vms.template'))}</span>` : ''}
            <span class="dot-state ${running ? 'run' : 'stop'}"></span>
          </div>`;
      });
      if (!vms.length) html += `<div class="tree-empty" style="padding:4px 12px 6px 58px">${esc(t('ui.no_vms'))}</div>`;
    }
  });

  if (!nodes.length) {
    html += `<div class="tree-empty" style="padding-left:40px">${esc(state.q ? t('ui.search_none') : t('tree.empty'))}</div>`;
  }

  html += `<div class="tree-item service ${state.sel.type === 'settings' ? 'active' : ''}" data-act="sel-settings">
      ${ICON.gear}<span class="label">${esc(t('tree.settings'))}</span>
    </div>`;

  el.innerHTML = html;
}

// treeScopeRow 渲染某一层级下的「存储 / 网络」子项（数据中心 / 节点两种范围）。
function treeScopeRow(type, scope, id, pad) {
  const sel = state.sel.type === type && (state.sel.scope || 'dc') === scope && String(state.sel.id || '') === String(id || '');
  const icon = type === 'storage' ? ICON.pool : ICON.net;
  const label = t(type === 'storage' ? 'tree.storage' : 'tree.network');
  return `<div class="tree-item tree-sub ${type} ${sel ? 'active' : ''}" style="padding-left:${pad}px"
      data-act="sel-${type}" data-scope="${scope}" data-id="${esc(id || '')}" title="${esc(label)}">
      ${icon}<span class="label">${esc(label)}</span>
      <span class="mute small" style="margin-left:auto">${scopeCount(type, scope, id)}</span>
    </div>`;
}

// treeBackupRow 渲染数据中心下的「备份」子项（与存储 / 网络平级）。
function treeBackupRow(pad) {
  const sel = state.sel.type === 'backup';
  const label = t('tree.backup');
  return `<div class="tree-item tree-sub backup ${sel ? 'active' : ''}" style="padding-left:${pad}px"
      data-act="sel-backup" title="${esc(label)}">
      ${ICON.backup}<span class="label">${esc(label)}</span>
      <span class="mute small" style="margin-left:auto">${state.vms.length}</span>
    </div>`;
}

// scopeCount 返回某层级下存储 / 网络的数量：dc=全部节点汇总，node=该节点，vm=该虚机磁盘 / 网卡。
// scopeCount 返回该层级下存储 / 网络的数量：dc=全部节点汇总，node=该节点。
function scopeCount(type, scope, id) {
  const groups = scope === 'node' ? state.assets.filter((a) => a.node_id === id) : state.assets;
  const kind = type === 'storage' ? 'pools' : 'bridges';
  return groups.reduce((n, a) => n + ((a[kind] || []).length), 0);
}

function tabsFor(type) {
  return TABS[type] || ['summary'];
}

function renderTabs() {
  const el = $('#tabbar');
  if (!el) return;
  const type = state.sel.type;
  let title = t('tree.dc');
  if (type === 'node') title = esc((state.nodes.find((n) => n.id === state.sel.id) || {}).name || '');
  if (type === 'vm') title = esc((state.vms.find((v) => v.id === state.sel.id) || {}).name || '');
  if (type === 'settings') title = esc(t('tree.settings'));
  if (type === 'storage' || type === 'network') title = scopeTitle(type);
  if (type === 'backup') title = scopeTitle('backup');

  const tabs = tabsFor(type)
    .map((k) => `<div class="tab ${state.tab === k ? 'active' : ''}" data-act="tab" data-tab="${k}">${esc(t('tab.' + k))}</div>`)
    .join('');

  el.innerHTML = `
    ${type !== 'settings' ? `<span class="obj-title">${title}</span>` : ''}
    ${tabs}
    <div class="toolbar">${toolbarHTML()}</div>`;
}

// scopeTitle 生成「层级 › 存储 / 网络」的标题，标明当前操作范围。
function scopeTitle(type) {
  const label = esc(t('tree.' + type));
  const scope = state.sel.scope || 'dc';
  if (scope === 'node') {
    const n = state.nodes.find((x) => x.id === state.sel.id) || {};
    return `${esc(n.name || state.sel.id)} › ${label}`;
  }
  if (scope === 'vm') {
    const v = state.vms.find((x) => x.id === state.sel.id) || {};
    return `${esc(v.name || state.sel.id)} › ${label}`;
  }
  return `${esc(t('tree.dc'))} › ${label}`;
}

function toolbarHTML() {
  const t2 = state.sel.type;
  const id = state.sel.id;
  if (t2 === 'dc') {
    return `<button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
      <button class="btn btn-sm" data-act="refresh-assets">${esc(t('assets.probe'))}</button>
      <button class="btn btn-primary btn-sm" data-act="create-vm">+ ${esc(t('vms.create'))}</button>
      <button class="btn btn-primary btn-sm" data-act="add-node">+ ${esc(t('nodes.add'))}</button>`;
  }
  if (t2 === 'storage' || t2 === 'network') {
    return `<button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
      <button class="btn btn-sm" data-act="refresh-assets">${esc(t('assets.probe'))}</button>`;
  }
  if (t2 === 'backup') {
    return `<button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>`;
  }
  if (t2 === 'node') {
    const n = state.nodes.find((x) => x.id === id) || {};
    const on = !!n.online;
    const pve = String(n.hypervisor || '').toLowerCase() === 'pve';
    return `<button class="btn btn-sm" data-act="node-terminal" data-id="${esc(id)}" ${on ? '' : 'disabled'}>${esc(t('nodes.terminal'))}</button>
      <button class="btn btn-sm" data-act="node-exec" data-id="${esc(id)}" ${on ? '' : 'disabled'}>${esc(t('nodes.exec'))}</button>
      <button class="btn btn-sm" data-act="node-inventory" data-id="${esc(id)}" ${on ? '' : 'disabled'}>${esc(t('nodes.inventory'))}</button>
      <button class="btn btn-sm" data-act="create-vm" data-id="${esc(id)}" ${on && !pve ? '' : 'disabled'} title="${pve ? esc(t('vms.create_pve_hint')) : ''}">+ ${esc(t('vms.create'))}</button>
      <button class="btn btn-sm btn-danger" data-act="node-delete" data-id="${esc(id)}" data-name="${esc(n.name || '')}">${esc(t('action.delete'))}</button>`;
  }
  if (t2 === 'vm') {
    const vm = state.vms.find((x) => x.id === id) || {};
    const running = String(vm.state || '').toLowerCase() === 'running';
    const online = vm.node_online !== false;
    const tpl = !!vm.template;
    return `<button class="btn btn-sm" data-act="vm-terminal" data-id="${esc(id)}" ${!tpl && (vm.ip || vm.ssh_host) ? '' : 'disabled'}>${esc(t('vms.terminal'))}</button>
      <button class="btn btn-sm" data-act="vm-connect" data-id="${esc(id)}" ${tpl ? 'disabled' : ''}>${esc(t('vms.connect'))}</button>
      <button class="btn btn-sm" data-act="vm-action" data-id="${esc(id)}" data-vm-action="${running ? 'shutdown' : 'start'}" ${online && !tpl ? '' : 'disabled'}>${esc(running ? t('vms.shutdown') : t('vms.start'))}</button>
      <button class="btn btn-sm" data-act="vm-action" data-id="${esc(id)}" data-vm-action="reboot" ${online && running && !tpl ? '' : 'disabled'}>${esc(t('vms.reboot'))}</button>
      <button class="btn btn-sm btn-danger" data-act="vm-action" data-id="${esc(id)}" data-vm-action="destroy" ${online && running && !tpl ? '' : 'disabled'}>${esc(t('vms.forceoff'))}</button>
      <button class="btn btn-sm btn-danger" data-act="vm-delete" data-id="${esc(id)}" data-name="${esc(vm.name || '')}" ${online && !tpl ? '' : 'disabled'}>${esc(t('vms.remove'))}</button>
      <button class="btn btn-sm" data-act="vm-actions" data-id="${esc(id)}" data-name="${esc(vm.name || '')}">&hellip;</button>`;
  }
  return '';
}

/* ---------------- 内容区 ---------------- */

async function renderContent() {
  const el = $('#content');
  if (!el) return;
  const type = state.sel.type;
  el.innerHTML = `<div class="empty">${esc(t('action.loading'))}</div>`;
  try {
    let html = '';
    if (type === 'dc') html = dcView();
    else if (type === 'node') html = await nodeView();
    else if (type === 'vm') html = await vmView();
    else if (type === 'storage') html = storageView(state.sel.scope || 'dc', state.sel.id);
    else if (type === 'network') html = networkView(state.sel.scope || 'dc', state.sel.id);
    else if (type === 'backup') html = backupView();
    else html = settingsView();
    el.innerHTML = html;
  } catch (e) {
    el.innerHTML = `<div class="empty">${esc(e.message || t('err.request'))}</div>`;
  }
}

/* ---------------- 数据中心 ---------------- */

function dcView() {
  if (state.tab === 'nodes') return dcNodes();
  if (state.tab === 'vms') return dcVMs();
  if (state.tab === 'storage') return storageView('dc', '');
  if (state.tab === 'network') return networkView('dc', '');
  const s = {
    nodes_total: state.nodes.length,
    nodes_online: state.nodes.filter((n) => n.online).length,
    vms_total: state.vms.length,
    vms_running: state.vms.filter((v) => String(v.state || '').toLowerCase() === 'running').length,
  };
  const recent = state.events.slice(0, 8);
  return `
    <div class="stat-row">
      <div class="stat"><div class="label">${esc(t('overview.nodes_total'))}</div><div class="value">${s.nodes_total}</div></div>
      <div class="stat"><div class="label">${esc(t('overview.nodes_online'))}</div><div class="value">${s.nodes_online}<small>/ ${s.nodes_total}</small></div></div>
      <div class="stat"><div class="label">${esc(t('overview.vms_total'))}</div><div class="value">${s.vms_total}</div></div>
      <div class="stat"><div class="label">${esc(t('overview.vms_running'))}</div><div class="value">${s.vms_running}</div></div>
    </div>
    <div class="pane">
      <div class="panel">
        <div class="panel-head">${esc(t('overview.quickstart'))}</div>
        <div class="panel-body">
          <p class="hint">${esc(t('overview.quickstart_desc'))}</p>
          <div class="row mt8">
            <button class="btn btn-primary btn-sm" data-act="add-node">+ ${esc(t('nodes.add'))}</button>
            <button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
          </div>
        </div>
      </div>
      <div class="panel">
        <div class="panel-head">${esc(t('ui.recent'))}</div>
        <div class="table-wrap">
          ${
            recent.length
              ? `<table class="table"><tbody>${recent
                  .map(
                    (e) => `<tr><td class="mono small nowrap mute" style="width:96px">${esc(fmtDate(e.ts))}</td>
                    <td class="small">${esc(e.message)}</td></tr>`
                  )
                  .join('')}</tbody></table>`
              : `<div class="empty">${esc(t('events.empty'))}</div>`
          }
        </div>
      </div>
    </div>`;
}

/* ---------------- 备份（数据中心层级） ---------------- */

// backupView 是「备份」模块：一键导出 SQLite 中保存的虚机连接信息，用于备份 / 迁移。
function backupView() {
  const rows = [
    ['SSH', 'ssh_host / ssh_port / ssh_user / ssh_password'],
    ['RDP', 'rdp_host / rdp_port / rdp_user / rdp_password'],
    ['VNC', 'vnc_host / vnc_port / vnc_user / vnc_password'],
    ['SPICE', 'spice_host / spice_port / spice_user / spice_password'],
    ['RustDesk', 'rustdesk_id / rustdesk_host / rustdesk_port / rustdesk_password'],
    [t('backup.other'), 'id / node_id / node_name / name / uuid / state / ip / os / disks / notes / updated_at'],
  ];
  return `
    <div class="pane">
      <div class="panel">
        <div class="panel-head">${esc(t('backup.export_title'))}<span class="mute small">${state.vms.length}</span></div>
        <div class="panel-body">
          <p class="hint">${esc(t('backup.export_desc'))}</p>
          <div class="row mt8">
            <a class="btn btn-primary btn-sm" href="/api/export/vm-connections" download>${esc(t('backup.export_btn'))}</a>
            <button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
          </div>
          <p class="hint mt8">${esc(t('backup.warn'))}</p>
        </div>
      </div>
      <div class="panel">
        <div class="panel-head">${esc(t('backup.contents'))}</div>
        <div class="table-wrap">
          <table class="table">
            <thead><tr><th>${esc(t('backup.protocol'))}</th><th>${esc(t('backup.fields'))}</th></tr></thead>
            <tbody>
              ${rows.map((r) => `<tr><td><strong>${esc(r[0])}</strong></td><td class="mono small">${esc(r[1])}</td></tr>`).join('')}
            </tbody>
          </table>
        </div>
      </div>
    </div>`;
}

function dcNodes() {
  return `
    <div class="panel">
      <div class="panel-head">${esc(t('nodes.title'))}<span class="mute small">${state.nodes.length}</span></div>
      <div class="table-wrap">
        ${
          state.nodes.length
            ? `<table class="table"><thead><tr>
                <th>${esc(t('nodes.name'))}</th><th>${esc(t('nodes.status'))}</th><th>${esc(t('nodes.platform'))}</th><th>${esc(t('nodes.host'))}</th>
                <th>${esc(t('nodes.address'))}</th><th>${esc(t('nodes.cpu'))}</th><th>${esc(t('nodes.memory'))}</th>
                <th>${esc(t('nodes.disk'))}</th><th>${esc(t('nodes.vms'))}</th><th>${esc(t('nodes.last_seen'))}</th>
              </tr></thead><tbody>
              ${state.nodes
                .map(
                  (n) => `<tr class="clickable" data-act="sel-node" data-id="${esc(n.id)}">
                  <td><strong>${esc(n.name)}</strong>${n.mode === 'listen' ? ` <span class="small mute">(${esc(t('nodes.mode_listen'))})</span>` : ''}</td>
                  <td>${nodeStatusBadge(n)}</td>
                  <td>${platformBadge(n.hypervisor)}</td>
                  <td class="mono small">${esc(n.hostname || '—')}</td>
                  <td class="mono small">${esc(n.address || '—')}</td>
                  <td class="small">${n.cpu || '—'}</td>
                  <td class="small">${fmtMem(n.mem_mb)}</td>
                  <td class="small">${fmtGB(n.disk_free_gb)}</td>
                  <td class="small">${n.vm_count || 0}${n.vms_running ? ` <span class="mute">(${n.vms_running} ${esc(t('state.running'))})</span>` : ''}</td>
                  <td class="small mute">${esc(n.last_seen ? fmtAgo(n.last_seen) : '—')}</td>
                </tr>`
                )
                .join('')}
              </tbody></table>`
            : `<div class="empty">${esc(t('nodes.empty'))}</div>`
        }
      </div>
    </div>`;
}

function dcVMs() {
  return `
    <div class="panel">
      <div class="panel-head">${esc(t('vms.title'))}<span class="mute small">${state.vms.length}</span></div>
      ${vmsTable(state.vms)}
    </div>`;
}

function vmsTable(list) {
  if (!list.length) return `<div class="empty">${esc(t('vms.empty'))}</div>`;
  return `<div class="table-wrap"><table class="table"><thead><tr>
      <th>${esc(t('vms.name'))}</th><th>${esc(t('vms.state'))}</th><th>${esc(t('vms.node'))}</th>
      <th>${esc(t('vms.vcpus'))}</th><th>${esc(t('vms.memory'))}</th><th>${esc(t('vms.ip'))}</th>
      <th style="width:210px">${esc(t('vms.actions'))}</th>
    </tr></thead><tbody>
    ${list
      .map((v) => {
        const running = String(v.state || '').toLowerCase() === 'running';
        return `<tr class="clickable" data-act="sel-vm" data-id="${esc(v.id)}">
          <td><strong>${esc(v.name)}</strong>${v.template ? ` <span class="badge badge-paused">${esc(t('vms.template'))}</span>` : ''}${v.ext_id ? ` <span class="small mute mono">#${esc(v.ext_id)}</span>` : ''}${v.os ? ` <span class="small mute">${esc(v.os)}</span>` : ''}</td>
          <td>${vmStateBadge(v.state)}</td>
          <td class="small"><span class="mono">${esc(v.node_name || '')}</span>
            ${v.node_online ? '' : `<span class="small mute">(${esc(t('status.offline'))})</span>`}</td>
          <td class="small">${v.vcpus || '—'}</td>
          <td class="small">${fmtMem(v.memory_mb)}</td>
          <td class="mono small">${esc(v.ip || '—')}</td>
          <td class="actions" data-stop="1">
            <button class="btn btn-sm" data-act="vm-connect" data-id="${esc(v.id)}" ${v.template ? 'disabled' : ''}>${esc(t('vms.connect'))}</button>
            <button class="btn btn-sm" data-act="vm-terminal" data-id="${esc(v.id)}" ${v.ip && !v.template ? '' : 'disabled'}>${esc(t('vms.terminal'))}</button>
            ${
              v.template
                ? `<button class="btn btn-sm" disabled title="${esc(t('vms.template_hint'))}">${esc(t('vms.template'))}</button>`
                : running
                ? `<button class="btn btn-sm" data-act="vm-action" data-id="${esc(v.id)}" data-vm-action="shutdown">${esc(t('vms.shutdown'))}</button>`
                : `<button class="btn btn-sm" data-act="vm-action" data-id="${esc(v.id)}" data-vm-action="start">${esc(t('vms.start'))}</button>`
            }
          </td></tr>`;
      })
      .join('')}
    </tbody></table></div>`;
}

/* ---------------- 数据中心 · 存储与网络 ---------------- */

const POOL_TYPE_LABEL = {
  dir: 'pool.type_dir',
  logical: 'pool.type_lvm',
  netfs: 'pool.type_nfs',
  fs: 'pool.type_fs',
  iscsi: 'pool.type_iscsi',
  disk: 'pool.type_disk',
};

function poolTypeBadge(kind) {
  const key = POOL_TYPE_LABEL[kind] || '';
  return `<span class="badge badge-offline">${esc(key ? t(key) : kind || '—')}</span>`;
}

function fmtCap(gb) {
  if (!gb) return '—';
  if (gb >= 1024) return (gb / 1024).toFixed(gb >= 10240 ? 0 : 1) + ' TB';
  return gb + ' GB';
}

// storageView 按层级展示存储：dc=全部节点汇总，node=单节点，vm=该虚机的磁盘。
function storageView(scope, id) {
  scope = scope || 'dc';
  if (scope === 'vm') return vmStorageView(id);
  const groups = scope === 'node' ? state.assets.filter((a) => a.node_id === id) : state.assets;
  if (!groups.length) return `<div class="empty">${esc(t('assets.empty'))}</div>`;
  const panels = groups
    .map((g) => {
      const pools = (g.pools || []).filter((p) => p.type !== 'std');
      let stds = (g.pools || []).filter((p) => p.type === 'std');
      // agent 版本较旧时不会上报标准目录，用占位行说明，避免看起来缺了 img / iso
      if (!stds.length && g.online) {
        stds = ['vms', 'iso', 'img'].map((n) => ({
          name: n,
          target: '/' + n,
          source: '/data/' + n,
          state: 'missing',
          note: t('std.agent_old'),
        }));
      }
      const node = state.nodes.find((n) => n.id === g.node_id) || {};
      const stdRows = stds
        .map((p) => {
          const used = p.capacity_gb ? Math.min(100, Math.round((p.alloc_gb / p.capacity_gb) * 100)) : 0;
          const ok = p.state === 'active';
          const key = g.node_id + ':' + p.target;
          const vols = p.volumes || [];
          return `<tr>
            <td class="mono"><strong>${esc(p.target || '/' + p.name)}</strong>${vols.length ? ` <span class="small mute">(${vols.length})</span>` : ''}</td>
            <td>${stdRoleBadge(p.name)}</td>
            <td class="mono small">${esc(p.source || '—')}</td>
            <td>${ok ? `<span class="badge badge-running">${esc(t('std.ready'))}</span>` : `<span class="badge badge-offline">${esc(p.state === 'missing' ? t('std.unknown') : t('std.not_ready'))}</span>`}</td>
            <td class="small nowrap">${fmtCap(p.capacity_gb)}</td>
            <td class="small nowrap">${fmtCap(p.alloc_gb)} <span class="mute">(${used}%)</span></td>
            <td class="small nowrap">${fmtCap(p.avail_gb)}</td>
            <td class="small">${esc(p.note || '—')}</td>
            <td><button class="btn btn-sm" data-act="toggle-pool" data-key="${esc(key)}">${esc(state.poolOpen && state.poolOpen[key] ? t('action.close') : t('pool.detail'))}</button></td>
          </tr>${renderVolumeRows(vols, 9, key)}`;
        })
        .join('');
      const diskLine =
        node.disk_gb || node.disk_free_gb
          ? `<p class="hint" style="margin:0 0 8px">${esc(t('std.host_disk'))}: ${esc(fmtCap(node.disk_gb))} · ${esc(t('pool.avail'))} ${esc(fmtCap(node.disk_free_gb))}</p>`
          : '';
      const rows = pools
        .map((p) => {
          const used = p.capacity_gb && p.alloc_gb ? Math.min(100, Math.round((p.alloc_gb / p.capacity_gb) * 100)) : 0;
          const key = g.node_id + ':' + p.name;
          const vols = p.volumes || [];
          return `<tr>
            <td><strong>${esc(p.name)}</strong>${p.managed ? '' : ` <span class="small mute">(${esc(t('pool.detected'))})</span>`}</td>
            <td>${poolTypeBadge(p.type)}</td>
            <td class="mono small">${esc(p.target || '—')}</td>
            <td class="mono small">${esc(p.source || '—')}</td>
            <td class="small">${esc(p.state || '—')}${p.autostart ? ` · ${esc(t('pool.autostart'))}` : ''}</td>
            <td class="small nowrap">${fmtCap(p.capacity_gb)}</td>
            <td class="small nowrap">${fmtCap(p.alloc_gb)} <span class="mute">(${used}%)</span></td>
            <td class="small nowrap">${fmtCap(p.avail_gb)}</td>
            <td class="small">${vols.length || '—'}</td>
            <td><button class="btn btn-sm" data-act="toggle-pool" data-key="${esc(key)}">${esc(state.poolOpen && state.poolOpen[key] ? t('action.close') : t('pool.detail'))}</button></td>
          </tr>${renderVolumeRows(vols, 10, key)}`;
        })
        .join('');
      return `<div class="panel" style="margin-bottom:12px">
        <div class="panel-head">${esc(g.node_name)}
          ${g.online ? '' : `<span class="badge badge-offline">${esc(t('status.offline'))}</span>`}
          ${g.agent_version ? `<span class="badge badge-online">agent ${esc(g.agent_version)}</span>` : ''}
          <div class="spacer"></div>
          <span class="small mute">${esc(t('assets.updated'))} ${esc(g.ts ? fmtAgo(g.ts) : '—')}</span>
        </div>
        ${assetsStaleHint(g)}
        ${diskLine}
        <div class="panel-head">${esc(t('std.title'))}<span class="mute small">${stds.length}</span></div>
        ${
          stds.length
            ? `<div class="table-wrap"><table class="table"><thead><tr>
                <th>${esc(t('std.dir'))}</th><th>${esc(t('std.role'))}</th><th>${esc(t('pool.source'))}</th>
                <th>${esc(t('pool.state'))}</th><th>${esc(t('pool.capacity'))}</th>
                <th>${esc(t('pool.used'))}</th><th>${esc(t('pool.avail'))}</th><th>${esc(t('std.note'))}</th>
              </tr></thead><tbody>${stdRows}</tbody></table></div>`
            : `<div class="empty">${esc(t('std.empty'))}</div>`
        }
        <div class="panel-head">${esc(t('pool.title'))}<span class="mute small">${pools.length}</span></div>
        ${
          pools.length
            ? `<div class="table-wrap"><table class="table"><thead><tr>
                <th>${esc(t('pool.name'))}</th><th>${esc(t('pool.type'))}</th><th>${esc(t('pool.target'))}</th>
                <th>${esc(t('pool.source'))}</th><th>${esc(t('pool.state'))}</th><th>${esc(t('pool.capacity'))}</th>
                <th>${esc(t('pool.used'))}</th><th>${esc(t('pool.avail'))}</th><th>${esc(t('pool.volumes'))}</th>
              </tr></thead><tbody>${rows}</tbody></table></div>`
            : `<div class="empty">${esc(t('pool.empty'))}</div>`
        }
      </div>`;
    })
    .join('');
  return `<p class="hint" style="margin:0 0 10px">${esc(t('pool.hint'))}</p>${panels}`;
}

// vmStorageView 展示单台虚机的磁盘，并把磁盘路径映射回所在节点的存储池卷。
function vmStorageView(vmId) {
  const vm = state.vms.find((v) => v.id === vmId);
  if (!vm) return `<div class="empty">${esc(t('vms.not_found'))}</div>`;
  const node = state.nodes.find((n) => n.id === vm.node_id) || {};
  const g = state.assets.find((a) => a.node_id === vm.node_id) || {};
  const vols = [];
  (g.pools || []).forEach((p) => {
    (p.volumes || []).forEach((v) => vols.push({ pool: p, vol: v }));
  });
  const base = (p) => String(p || '').split('/').filter(Boolean).pop() || '';
  const lookup = (path) =>
    vols.find((x) => x.vol.path === path) || vols.find((x) => base(x.vol.path) === base(path) && base(path) !== '');
  const disks = vm.disks || [];
  const rows = disks
    .map((path) => {
      const hit = lookup(path);
      const pool = hit ? hit.pool : null;
      const vol = hit ? hit.vol : null;
      const format = (vol && vol.format) || (/\.qcow2$/i.test(path) ? 'qcow2' : '—');
      return `<tr>
        <td class="mono small">${esc(path)}</td>
        <td class="small">${
          pool
            ? `<strong>${esc(pool.name)}</strong> <span class="mute small">${esc(pool.target || pool.source || '')}</span>`
            : '<span class="mute">—</span>'
        }</td>
        <td class="small">${esc(format)}</td>
        <td class="small nowrap">${vol ? (vol.size_bytes ? fmtBytes(vol.size_bytes) : fmtCap(vol.alloc_gb)) : '—'}</td>
        <td>${
          hit
            ? `<span class="badge badge-running">${esc(t('vmstore.mapped'))}</span>`
            : `<span class="badge badge-offline">${esc(t('vmstore.unreported'))}</span>`
        }</td>
      </tr>`;
    })
    .join('');
  return `<div class="panel" style="margin-bottom:12px">
    <div class="panel-head">${esc(vm.name || '')}
      <span class="badge badge-offline">${esc(t('vms.node'))} ${esc(node.name || vm.node_name || '—')}</span>
      ${node.online === false ? `<span class="badge badge-offline">${esc(t('status.offline'))}</span>` : ''}
      <div class="spacer"></div>
      <button class="btn btn-sm" data-act="sel-storage" data-scope="node" data-id="${esc(vm.node_id)}">${esc(t('vmstore.node_storage'))}</button>
    </div>
    <div class="panel-body"><p class="hint">${esc(t('vmstore.hint'))}</p></div>
    <div class="panel-head">${esc(t('vmstore.title'))}<span class="mute small">${disks.length}</span></div>
    ${
      disks.length
        ? `<div class="table-wrap"><table class="table"><thead><tr>
            <th>${esc(t('vms.disk_path'))}</th><th>${esc(t('vmstore.pool'))}</th>
            <th>${esc(t('pool.vol_format'))}</th><th>${esc(t('pool.vol_size'))}</th><th>${esc(t('pool.state'))}</th>
          </tr></thead><tbody>${rows}</tbody></table></div>`
        : `<div class="empty">${esc(t('vmstore.none'))}</div>`
    }
  </div>`;
}

// fmtBytes 把字节数格式化为人类可读大小。
function fmtBytes(n) {
  n = Number(n) || 0;
  if (n <= 0) return '—';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return (v >= 100 ? v.toFixed(0) : v.toFixed(1)) + ' ' + units[i];
}

// renderVolumeRows 渲染存储详情里的卷 / 文件列表（qcow2、iso 等）。
function renderVolumeRows(vols, span, key) {
  if (!state.poolOpen || !state.poolOpen[key]) return '';
  if (!vols.length) {
    return `<tr><td colspan="${span}"><div class="empty">${esc(t('pool.no_volumes'))}</div></td></tr>`;
  }
  const rows = vols
    .map(
      (v) => `<tr>
        <td class="mono small">${esc(v.name)}</td>
        <td class="mono small mute">${esc(v.path || '—')}</td>
        <td class="small">${esc(v.format || '—')}</td>
        <td class="small nowrap">${v.size_bytes ? fmtBytes(v.size_bytes) : fmtCap(v.alloc_gb)}</td>
      </tr>`
    )
    .join('');
  return `<tr><td colspan="${span}" style="background:rgba(255,255,255,.02)">
    <table class="table" style="margin:0">
      <thead><tr><th>${esc(t('pool.vol_name'))}</th><th>${esc(t('pool.vol_path'))}</th>
        <th>${esc(t('pool.vol_format'))}</th><th>${esc(t('pool.vol_size'))}</th></tr></thead>
      <tbody>${rows}</tbody>
    </table></td></tr>`;
}

// stdRoleBadge 渲染标准目录的用途标签。
function stdRoleBadge(name) {
  const map = { vms: 'std.role_vms', iso: 'std.role_iso', img: 'std.role_img' };
  return `<span class="badge badge-online">${esc(t(map[name] || 'std.role_other'))}</span>`;
}

// networkView 按层级展示网络：dc=全部节点，node=单节点，vm=该虚机的网卡。
function networkView(scope, id) {
  scope = scope || 'dc';
  if (scope === 'vm') return vmNetworkView(id);
  const groups = scope === 'node' ? state.assets.filter((a) => a.node_id === id) : state.assets;
  if (!groups.length) return `<div class="empty">${esc(t('assets.empty'))}</div>`;
  const panels = groups
    .map((g) => {
      const bridges = g.bridges || [];
      const ifaces = g.ifaces || [];
      const bridgeRows = bridges
        .map((b) => {
          const vms = b.vms || [];
          const ports = b.ports || [];
          const vmLinks = vms.length
            ? vms
                .map(
                  (name) =>
                    `<span class="badge badge-running" style="cursor:pointer" data-act="sel-vm-name" data-node="${esc(g.node_id)}" data-name="${esc(name)}">${esc(name)}</span>`
                )
                .join(' ')
            : `<span class="mute small">—</span>`;
          return `<tr>
            <td><strong>${esc(b.name)}</strong></td>
            <td><span class="badge badge-offline">${esc(b.type === 'bridge' ? t('net.kernel_bridge') : t('net.libvirt_net'))}</span></td>
            <td>${netPurposeBadge(b.purpose)}</td>
            <td class="mono small">${esc(b.device || '—')}</td>
            <td class="small">${esc(b.mode || '—')}</td>
            <td>${b.active ? `<span class="badge badge-running">${esc(t('net.active'))}</span>` : `<span class="badge badge-stopped">${esc(t('net.inactive'))}</span>`}
              ${b.autostart ? `<span class="badge badge-online">${esc(t('vms.autostart'))}</span>` : ''}</td>
            <td class="mono small">${esc((b.addresses || []).join(', ') || b.subnet || '—')}</td>
            <td class="small mono">${esc(b.dhcp || '—')}</td>
            <td class="mono small">${ports.length ? esc(ports.join(', ')) : '—'}</td>
            <td>${vmLinks}</td>
          </tr>`;
        })
        .join('');
      const ifaceRows = ifaces
        .map((it) => {
          const addrs = it.addrs || [];
          return `<tr>
            <td class="mono"><strong>${esc(it.name)}</strong></td>
            <td><span class="badge badge-offline">${esc(netKindLabel(it.kind))}</span></td>
            <td>${ifaceStateBadge(it.state)}</td>
            <td class="mono small">${esc(it.master || '—')}</td>
            <td class="mono small">${esc(it.mac || '—')}</td>
            <td class="small">${it.mtu || '—'}</td>
            <td class="mono small">${addrs.length ? addrs.map((a) => esc(a)).join('<br/>') : '—'}</td>
            <td>${
              it.vm
                ? `<span class="badge badge-running" style="cursor:pointer" data-act="sel-vm-name" data-node="${esc(g.node_id)}" data-name="${esc(it.vm)}">${esc(it.vm)}</span>`
                : '<span class="mute small">—</span>'
            }</td>
          </tr>`;
        })
        .join('');
      return `<div class="panel" style="margin-bottom:12px">
        <div class="panel-head">${esc(g.node_name)}
          ${g.online ? '' : `<span class="badge badge-offline">${esc(t('status.offline'))}</span>`}
          ${g.agent_version ? `<span class="badge badge-online">agent ${esc(g.agent_version)}</span>` : ''}
          <div class="spacer"></div>
          <span class="small mute">${esc(t('assets.updated'))} ${esc(g.ts ? fmtAgo(g.ts) : '—')}</span>
        </div>
        ${assetsStaleHint(g)}
        <div class="panel-head">${esc(t('net.bridges'))}<span class="mute small">${bridges.length}</span></div>
        ${
          bridges.length
            ? `<div class="table-wrap"><table class="table"><thead><tr>
                <th>${esc(t('net.name'))}</th><th>${esc(t('net.type'))}</th><th>${esc(t('net.purpose'))}</th><th>${esc(t('net.device'))}</th>
                <th>${esc(t('net.mode'))}</th><th>${esc(t('net.state'))}</th><th>${esc(t('net.address'))}</th>
                <th>DHCP</th><th>${esc(t('net.ports'))}</th><th>${esc(t('net.attached'))}</th>
              </tr></thead><tbody>${bridgeRows}</tbody></table></div>`
            : `<div class="empty">${esc(t('net.empty'))}</div>`
        }
        <div class="panel-head">${esc(t('net.ifaces'))}<span class="mute small">${ifaces.length}</span></div>
        ${
          ifaces.length
            ? `<div class="table-wrap"><table class="table"><thead><tr>
                <th>${esc(t('net.iface'))}</th><th>${esc(t('net.kind'))}</th><th>${esc(t('net.state'))}</th>
                <th>${esc(t('net.master'))}</th><th>MAC</th><th>MTU</th><th>${esc(t('net.addrs'))}</th><th>${esc(t('net.vm'))}</th>
              </tr></thead><tbody>${ifaceRows}</tbody></table></div>`
            : `<div class="empty">${esc(t('net.no_ifaces'))}</div>`
        }
      </div>`;
    })
    .join('');
  return `<p class="hint" style="margin:0 0 10px">${esc(t('net.hint'))}</p>${panels}`;
}

// vmNetworkView 展示单台虚机的网卡，以及宿主机侧对应的网桥与 vnet 接口。
function vmNetworkView(vmId) {
  const vm = state.vms.find((v) => v.id === vmId);
  if (!vm) return `<div class="empty">${esc(t('vms.not_found'))}</div>`;
  const node = state.nodes.find((n) => n.id === vm.node_id) || {};
  const g = state.assets.find((a) => a.node_id === vm.node_id) || {};
  const bridges = g.bridges || [];
  const ifaces = (g.ifaces || []).filter((it) => it.vm && it.vm === vm.name);
  // 优先用网卡明细里的网桥，老版本数据只有 networks 列表
  const nics =
    vm.nics && vm.nics.length
      ? vm.nics.map((n) => n.bridge).filter(Boolean)
      : vm.networks || [];
  const nicRows = nics
    .map((name) => {
      const b = bridges.find((x) => x.name === name || x.device === name);
      const linked = ifaces.filter((it) => it.master === (b ? b.device || b.name : name));
      return `<tr>
        <td class="mono"><strong>${esc(name)}</strong></td>
        <td>${
          b
            ? `<span class="badge badge-offline">${esc(b.type === 'bridge' ? t('net.kernel_bridge') : t('net.libvirt_net'))}</span>`
            : `<span class="badge badge-offline">${esc(t('vmnet.unreported'))}</span>`
        }</td>
        <td>${netPurposeBadge(b && b.purpose)}</td>
        <td class="mono small">${esc(b ? b.device || '—' : '—')}</td>
        <td class="small">${esc(b ? b.mode || '—' : '—')}</td>
        <td class="mono small">${esc(b ? (b.addresses || []).join(', ') || b.subnet || '—' : '—')}</td>
        <td>${b ? (b.active ? `<span class="badge badge-running">${esc(t('net.active'))}</span>` : `<span class="badge badge-stopped">${esc(t('net.inactive'))}</span>`) : '—'}</td>
        <td class="mono small">${linked.length ? esc(linked.map((it) => it.name).join(', ')) : '<span class="mute">—</span>'}</td>
      </tr>`;
    })
    .join('');
  const ifaceRows = ifaces
    .map(
      (it) => `<tr>
        <td class="mono"><strong>${esc(it.name)}</strong></td>
        <td><span class="badge badge-offline">${esc(netKindLabel(it.kind))}</span></td>
        <td>${ifaceStateBadge(it.state)}</td>
        <td class="mono small">${esc(it.master || '—')}</td>
        <td class="mono small">${esc(it.mac || '—')}</td>
        <td class="mono small">${esc((it.addrs || []).join(', ') || '—')}</td>
      </tr>`
    )
    .join('');
  return `<div class="panel" style="margin-bottom:12px">
    <div class="panel-head">${esc(vm.name || '')}
      <span class="badge badge-offline">${esc(t('vms.node'))} ${esc(node.name || vm.node_name || '—')}</span>
      ${node.online === false ? `<span class="badge badge-offline">${esc(t('status.offline'))}</span>` : ''}
      <div class="spacer"></div>
      <button class="btn btn-sm" data-act="sel-network" data-scope="node" data-id="${esc(vm.node_id)}">${esc(t('vmnet.node_network'))}</button>
    </div>
    <div class="panel-body"><p class="hint">${esc(t('vmnet.hint'))}</p></div>
    <div class="panel-head">${esc(t('vmnet.title'))}<span class="mute small">${nics.length}</span></div>
    ${
      nics.length
        ? `<div class="table-wrap"><table class="table"><thead><tr>
            <th>${esc(t('vmnet.adapter'))}</th><th>${esc(t('net.type'))}</th><th>${esc(t('net.purpose'))}</th><th>${esc(t('net.device'))}</th>
            <th>${esc(t('net.mode'))}</th><th>${esc(t('net.address'))}</th><th>${esc(t('net.state'))}</th>
            <th>${esc(t('vmnet.hostif'))}</th>
          </tr></thead><tbody>${nicRows}</tbody></table></div>`
        : `<div class="empty">${esc(t('vmnet.none'))}</div>`
    }
    <div class="panel-head">${esc(t('net.ifaces'))}<span class="mute small">${ifaces.length}</span></div>
    ${
      ifaces.length
        ? `<div class="table-wrap"><table class="table"><thead><tr>
            <th>${esc(t('net.iface'))}</th><th>${esc(t('net.kind'))}</th><th>${esc(t('net.state'))}</th>
            <th>${esc(t('net.master'))}</th><th>MAC</th><th>${esc(t('net.addrs'))}</th>
          </tr></thead><tbody>${ifaceRows}</tbody></table></div>`
        : `<div class="empty">${esc(t('net.no_ifaces'))}</div>`
    }
  </div>`;
}

// netPurposeBadge 渲染网络性质标签：管理（BMC）/ 存储 / 计算 / 业务。
function netPurposeBadge(purpose) {
  const map = {
    mgmt: ['net.purpose_mgmt', 'badge-paused'],
    storage: ['net.purpose_storage', 'badge-online'],
    compute: ['net.purpose_compute', 'badge-running'],
    business: ['net.purpose_business', 'badge-offline'],
  };
  const hit = map[purpose];
  if (!hit) return '<span class="mute small">—</span>';
  return `<span class="badge ${hit[1]}">${esc(t(hit[0]))}</span>`;
}

// netKindLabel 返回网络接口类型的中文 / 英文名称。
function netKindLabel(kind) {
  const map = {
    bridge: 'net.kind_bridge',
    physical: 'net.kind_physical',
    vlan: 'net.kind_vlan',
    vnet: 'net.kind_vnet',
    veth: 'net.kind_veth',
    tun: 'net.kind_tun',
    loopback: 'net.kind_loopback',
  };
  return t(map[kind] || 'net.kind_other');
}

// ifaceStateBadge 渲染接口状态：UP 绿色，其余异常状态（DOWN / NO-CARRIER / UNKNOWN 等）浅黄警告。
function ifaceStateBadge(state) {
  const s = String(state || '').toUpperCase().trim();
  if (!s) return `<span class="badge badge-offline">—</span>`;
  if (s === 'UP') return `<span class="badge badge-running">UP</span>`;
  return `<span class="badge badge-paused" title="${esc(t('net.state_warn_hint'))}">${esc(s)}</span>`;
}

// assetsStaleHint 节点在线却没有任何采集数据时，提示升级 agent。
function assetsStaleHint(g) {
  if (!g.online || g.ts) return '';
  return `<div class="panel-body"><p class="hint">${esc(t('assets.stale_hint'))}</p></div>`;
}

/* ---------------- 节点 ---------------- */

async function nodeView() {
  const id = state.sel.id;
  let data = null;
  try {
    data = await api('/api/nodes/' + id);
  } catch (e) {
    return `<div class="empty">${esc(e.message)}</div>`;
  }
  const n = data.node || {};
  const vms = data.vms || [];
  if (state.tab === 'vms') {
    return `<div class="panel"><div class="panel-head">${esc(t('vms.title'))}<span class="mute small">${vms.length}</span></div>${vmsTable(vms)}</div>`;
  }
  if (state.tab === 'prepare') {
    return `
      <div class="panel">
        <div class="panel-head">${esc(t('prep.title'))}
          <div class="spacer"></div>
          <button class="btn btn-sm" data-act="node-prepare" data-id="${esc(n.id)}" data-apply="0" ${data.online ? '' : 'disabled'}>${esc(t('prep.check'))}</button>
          <button class="btn btn-sm btn-primary" data-act="node-prepare" data-id="${esc(n.id)}" data-apply="1" ${data.online ? '' : 'disabled'}>${esc(t('prep.apply'))}</button>
        </div>
        <div class="panel-body">
          <p class="hint">${esc(t('prep.hint'))}</p>
          <div id="prep-result" class="mt8"></div>
        </div>
      </div>`;
  }
  if (state.tab === 'tasks') {
    const evs = (data.events || []).filter((e) => e.level !== 'info' || true);
    return `<div class="panel"><div class="panel-head">${esc(t('tab.tasks'))}</div>
      <div class="table-wrap">${
        evs.length
          ? `<table class="table"><tbody>${evs
              .slice(0, 60)
              .map(
                (e) => `<tr><td class="mono small mute nowrap" style="width:110px">${esc(fmtDate(e.ts))}</td>
                <td class="small">${esc(e.message)}</td></tr>`
              )
              .join('')}</tbody></table>`
          : `<div class="empty">${esc(t('events.empty'))}</div>`
      }</div></div>`;
  }

  if (state.tab === 'storage') return storageView('node', n.id || id);
  if (state.tab === 'network') return networkView('node', n.id || id);

  // 节点 agent 版本：优先节点记录，回落到该节点上报的清单信息
  const agentVer = n.agent_version || ((state.assets.find((a) => a.node_id === n.id) || {}).agent_version || '');
  const srvVer = (state.meta && state.meta.version) || '';
  const agentCell = agentVer
    ? `<span class="badge badge-running mono">${esc(agentVer)}</span>${
        srvVer && srvVer !== 'dev' && agentVer !== srvVer
          ? ` <span class="badge badge-paused">${esc(t('nodes.agent_stale'))}</span>`
          : ''
      }`
    : `<span class="mute">${esc(t('nodes.agent_unknown'))}</span>`;

  const kv = [
    [t('nodes.name'), esc(n.name)],
    [t('nodes.status'), nodeStatusBadge({ online: data.online, status: n.status })],
    [t('nodes.host'), `<span class="mono">${esc(n.hostname || '—')}</span>`],
    [t('nodes.address'), `<span class="mono">${esc(n.address || '—')}</span>`],
    ['OS', esc([n.os, n.arch, n.kernel].filter(Boolean).join(' / ')) || '—'],
    [t('nodes.cpu'), n.cpu || '—'],
    [t('nodes.memory'), fmtMem(n.mem_mb)],
    [t('nodes.disk'), `${fmtGB(n.disk_free_gb)} / ${fmtGB(n.disk_gb)}`],
    [t('nodes.agent_version'), agentCell],
    [t('nodes.platform'), platformBadge(n.hypervisor)],
    [t('nodes.listen_addr'), `<span class="mono">${esc(n.listen_addr || '—')}</span>`],
    [t('nodes.last_seen'), esc(n.last_seen ? fmtDate(n.last_seen) : '—')],
  ];

  return `
    <div class="pane">
      <div class="panel">
        <div class="panel-head">${esc(t('ui.overview'))}</div>
        <div class="proplist">
          ${kv.map(([k, v]) => `<div class="prop"><div class="k">${esc(k)}</div><div class="v">${v}</div></div>`).join('')}
        </div>
        <div class="panel-head">${esc(t('vms.title'))}<span class="mute small">${vms.length}</span></div>
        ${vmsTable(vms.slice(0, 8))}
      </div>
      <div class="panel">
        <div class="panel-head">${esc(t('ui.actions'))}</div>
        <div class="panel-body">
          <div class="row tight">
            <button class="btn btn-sm" data-act="node-terminal" data-id="${esc(n.id)}" ${data.online ? '' : 'disabled'}>${esc(t('nodes.terminal'))}</button>
            <button class="btn btn-sm" data-act="node-exec" data-id="${esc(n.id)}" ${data.online ? '' : 'disabled'}>${esc(t('nodes.exec'))}</button>
            <button class="btn btn-sm" data-act="node-inventory" data-id="${esc(n.id)}" ${data.online ? '' : 'disabled'}>${esc(t('nodes.inventory'))}</button>
            <button class="btn btn-sm" data-act="tab-jump" data-tab="prepare">${esc(t('prep.title'))}</button>
          </div>
          <p class="hint mt8">${esc(t('node.tips'))}</p>
        </div>
        <div class="panel-head">${esc(t('ui.notes'))}</div>
        <div class="panel-body">
          <div class="kv">
            <div class="k">ID</div><div class="v mono small">${esc(n.id)}</div>
            <div class="k">${esc(t('nodes.mode'))}</div><div class="v small">${esc(n.mode === 'listen' ? t('nodes.mode_listen') : t('nodes.mode_dial'))}</div>
          </div>
        </div>
      </div>
    </div>`;
}

/* ---------------- 虚拟机 ---------------- */

// hwDraft 是硬件页的本地草稿：增删的磁盘 / 网卡 / 直通设备先记在这里，点保存才下发。
let hwDraft = null;

function hwDraftOf(vm) {
  if (hwDraft && hwDraft.id === vm.id) return hwDraft;
  hwDraft = {
    id: vm.id,
    vcpus: vm.vcpus || 0,
    memory_mb: vm.memory_mb || 0,
    disks: (vm.disks || []).map((p) => ({ path: p, removed: false, deleteFiles: false })),
    addDisks: [],
    nics: (vm.nics || []).map((n) => ({
      mac: n.mac || '',
      model: n.model || 'virtio',
      bridge: n.bridge || '',
      type: n.type || 'bridge',
      target: n.target || '',
      removed: false,
    })),
    addNics: [],
    hostdevs: (vm.hostdevs || []).map((h) => ({ ...h, removed: false })),
    addHostdevs: [],
    nicDirty: false,
    hostdevDirty: false,
    dirty: false,
  };
  return hwDraft;
}

// hwNodeId 返回当前硬件页虚机所在节点 ID。
function hwNodeId() {
  const id = hwDraft ? hwDraft.id : state.sel.id;
  const vm = state.vms.find((v) => v.id === id) || {};
  return vm.node_id || '';
}

// hwResetDraft 丢弃本地草稿，重新从服务端数据渲染。
function hwResetDraft() {
  hwDraft = null;
  render();
}

// hwAddDisk 把「新增磁盘」表单内容记入草稿。
function hwAddDisk() {
  if (!hwDraft) return;
  const pathEl = document.getElementById('hw-add-disk-path');
  const sizeEl = document.getElementById('hw-add-disk-size');
  const path = pathEl ? pathEl.value.trim() : '';
  const size = sizeEl ? parseInt(sizeEl.value, 10) || 0 : 0;
  if (!path && size <= 0) {
    toast(t('hw.err_disk'), true);
    return;
  }
  hwDraft.addDisks.push({ path, size });
  hwDraft.dirty = true;
  render();
}

// hwAddNic 把选中的网桥 / 型号记入草稿，新增网卡不带 MAC。
function hwAddNic() {
  if (!hwDraft) return;
  const bridgeEl = document.getElementById('hw-add-nic-bridge');
  const modelEl = document.getElementById('hw-add-nic-model');
  const bridge = bridgeEl ? bridgeEl.value.trim() : '';
  if (!bridge) {
    toast(t('hw.err_nic'), true);
    return;
  }
  const b = nodeAssets(hwNodeId()).bridges.find(
    (x) => (x.type === 'bridge' ? x.device || x.name : x.name) === bridge
  );
  hwDraft.addNics.push({
    mac: '',
    model: modelEl ? modelEl.value : 'virtio',
    bridge,
    type: b && b.type === 'network' ? 'network' : 'bridge',
    target: '',
  });
  hwDraft.nicDirty = true;
  hwDraft.dirty = true;
  render();
}

// hwAddHostdev 把 PCI 地址 / vendor:device 记入草稿。
function hwAddHostdev() {
  if (!hwDraft) return;
  const el = document.getElementById('hw-add-hostdev');
  const addr = el ? el.value.trim() : '';
  if (!addr) {
    toast(t('hw.err_hostdev'), true);
    return;
  }
  if (hwDraft.hostdevs.concat(hwDraft.addHostdevs.map((a) => ({ address: a }))).some((h) => (h.address || '') === addr)) {
    toast(t('hw.err_hostdev_dup'), true);
    return;
  }
  hwDraft.addHostdevs.push(addr);
  hwDraft.hostdevDirty = true;
  hwDraft.dirty = true;
  render();
}

// hwRemoveDisk 弹出确认框，让用户选择「保留文件」还是「彻底删除」。
function hwRemoveDisk(idx) {
  if (!hwDraft) return;
  const row = hwDraft.disks[idx];
  if (!row) return;
  openModal({
    title: t('hw.disk_remove') + ' · ' + row.path,
    body: `<p class="hint">${esc(t('hw.disk_remove_hint'))}</p>
      <pre class="code" style="max-height:120px;overflow:auto">${esc(row.path)}</pre>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn" data-act="hw-disk-remove" data-idx="${idx}" data-files="0">${esc(t('hw.disk_remove_keep'))}</button>
      <button class="btn btn-danger" data-act="hw-disk-remove" data-idx="${idx}" data-files="1">${esc(t('hw.disk_remove_wipe'))}</button>`,
  });
}

async function saveVMHardware(id) {
  const d = hwDraft;
  if (!d) return;
  const val = (elId) => {
    const el = document.getElementById(elId);
    return el ? el.value.trim() : '';
  };
  const num = (elId) => parseInt(val(elId), 10) || 0;
  const vcpus = num('hw-vcpus');
  const memory = num('hw-mem');
  if (vcpus && (vcpus < 1 || vcpus > 256)) {
    toast(t('hw.err_vcpus'), true);
    return;
  }
  if (memory && memory < 128) {
    toast(t('hw.err_mem'), true);
    return;
  }
  // 现有磁盘按原顺序提交，已标记删除的留空，保证后端下标对齐
  const disks = d.disks.map((row, i) => (row.removed ? '' : val('hw-disk-' + i) || row.path));
  const removed = d.disks.filter((r) => r.removed);
  const pathChanged = disks.some((p, i) => p && p !== d.disks[i].path);
  const changed =
    d.dirty || pathChanged || removed.length > 0 || d.addDisks.length > 0 || vcpus !== d.vcpus || memory !== d.memory_mb;
  if (!changed) {
    toast(t('hw.no_change'));
    return;
  }
  const body = {
    vcpus: vcpus || d.vcpus,
    memory_mb: memory || d.memory_mb,
    disks,
    disks_add: d.addDisks.map((a) => ({ path: a.path || '', size_gb: a.size || 0 })),
    disks_remove: removed.map((r) => r.path),
    remove_disk_files: removed.filter((r) => r.deleteFiles).map((r) => r.path),
  };
  const storageEl = document.getElementById('hw-add-disk-storage');
  if (storageEl) body.storage = storageEl.value;
  if (d.hostdevDirty) {
    const isVend = (s) => /^[0-9a-fA-F]{4}:[0-9a-fA-F]{4}$/.test(s);
    body.hostdevs = d.hostdevs
      .filter((h) => !h.removed)
      .map((h) => ({ type: h.type || 'pci', address: h.address || '', vendor_id: h.vendor_id || '', device_id: h.device_id || '' }))
      .concat(
        d.addHostdevs.map((addr) =>
          isVend(addr)
            ? { type: 'pci', address: '', vendor_id: addr.split(':')[0], device_id: addr.split(':')[1] }
            : { type: 'pci', address: addr, vendor_id: '', device_id: '' }
        )
      );
  }
  if (d.nicDirty) {
    body.nics = d.nics
      .map((n, i) => ({ n, i }))
      .filter(({ n }) => !n.removed)
      .map(({ n, i }) => {
        const bridge = val('hw-nic-bridge-' + i) || n.bridge;
        const b = nodeAssets(hwNodeId()).bridges.find(
          (x) => (x.type === 'bridge' ? x.device || x.name : x.name) === bridge
        );
        return {
          mac: n.mac,
          model: val('hw-nic-model-' + i) || n.model,
          bridge,
          type: b ? (b.type === 'network' ? 'network' : 'bridge') : n.type,
        };
      })
      .concat(d.addNics.map((n) => ({ mac: '', model: n.model, bridge: n.bridge, type: n.type })));
  }
  try {
    const r = await api('/api/vms/' + id + '/hardware', { method: 'POST', body });
    if (r.exit_code !== 0) {
      toast((r.output || '').trim() || 'exit ' + r.exit_code, true);
      return;
    }
    hwDraft = null;
    toast((r.output || '').trim() || t('vms.hw_saved'));
    setTimeout(async () => {
      try {
        await loadAll();
      } catch (e) {}
      render();
    }, 1200);
  } catch (e) {
    toast(e.message, true);
  }
}

async function vmView() {
  const id = state.sel.id;
  let data = null;
  try {
    data = await api('/api/vms/' + id);
  } catch (e) {
    return `<div class="empty">${esc(e.message)}</div>`;
  }
  const vm = data.vm || {};
  const node = data.node || {};
  const protos = data.protocols || [];

  if (state.tab === 'storage') return vmStorageView(vm.id || id);
  if (state.tab === 'network') return vmNetworkView(vm.id || id);

  if (state.tab === 'hardware') {
    const d = hwDraftOf(vm);
    const tpl = !!vm.template;
    const running = String(vm.state || '').toLowerCase() === 'running';
    const canEdit = !tpl && !running;
    const isPVE = String(node.hypervisor || '').toLowerCase() === 'pve';
    // agent 还没上报网卡明细时，只能新增、不能按列表重建网卡
    const nicReported = !!(vm.nics && vm.nics.length);
    const dis = (v) => (canEdit ? '' : 'disabled');
    const bridges = nodeAssets(vm.node_id).bridges.filter((b) => b.active !== false);
    const bridgeList = bridges
      .map((b) => `<option value="${esc(b.type === 'bridge' ? b.device || b.name : b.name)}"></option>`)
      .join('');

    const diskRows = d.disks
      .map((row, i) => {
        if (row.removed) {
          return `<tr class="hw-removed"><td class="mute">${i + 1}</td>
            <td class="mono small"><s>${esc(row.path)}</s></td>
            <td>${row.deleteFiles ? `<span class="badge badge-error">${esc(t('hw.disk_pending_wipe'))}</span>` : `<span class="badge badge-paused">${esc(t('hw.disk_pending_remove'))}</span>`}</td>
            <td class="actions"><button class="btn btn-sm" data-act="hw-disk-undo" data-idx="${i}" ${dis()}>${esc(t('action.cancel'))}</button></td></tr>`;
        }
        return `<tr><td class="mute">${i + 1}</td>
          <td><input class="input input-sm mono hw-disk-path" id="hw-disk-${i}" value="${esc(row.path)}" ${dis()}></td>
          <td class="mute small">${esc(t('hw.disk_existing'))}</td>
          <td class="actions"><button class="btn btn-sm btn-danger" data-act="hw-disk-ask" data-idx="${i}" ${dis()}>${esc(t('hw.remove'))}</button></td></tr>`;
      })
      .join('');
    const addDiskRows = d.addDisks
      .map((a, i) => `<tr class="hw-new"><td class="mute">+</td>
        <td class="mono small">${a.path ? esc(a.path) : `<span class="mute">${esc(t('hw.disk_auto_path'))}</span>`}
          <span class="badge badge-running">${esc(t('hw.disk_pending_add'))}</span></td>
        <td class="mute small">${a.size ? esc(a.size + ' GB') : '—'}</td>
        <td class="actions"><button class="btn btn-sm" data-act="hw-disk-cancel" data-idx="${i}" ${dis()}>${esc(t('hw.remove'))}</button></td></tr>`)
      .join('');

    const nicRows = d.nics
      .map((n, i) => {
        if (n.removed) {
          return `<tr class="hw-removed"><td class="mono small"><s>${esc(n.mac || '—')}</s></td>
            <td class="small">${esc(n.model || 'virtio')}</td>
            <td class="mono small"><s>${esc(n.bridge || '—')}</s></td>
            <td><span class="badge badge-error">${esc(t('hw.disk_pending_remove'))}</span></td>
            <td class="actions"><button class="btn btn-sm" data-act="hw-nic-undo" data-idx="${i}" ${dis()}>${esc(t('action.cancel'))}</button></td></tr>`;
        }
        const model = ['virtio', 'e1000', 'e1000e', 'rtl8139', 'vmxnet3'];
        return `<tr><td class="mono small">${esc(n.mac || '—')}</td>
          <td><select class="input input-sm" id="hw-nic-model-${i}" ${dis()}>${model
            .map((m) => `<option value="${m}" ${m === (n.model || 'virtio') ? 'selected' : ''}>${m}</option>`)
            .join('')}</select></td>
          <td><input class="input input-sm mono" id="hw-nic-bridge-${i}" list="hw-bridge-list" value="${esc(n.bridge || '')}" placeholder="vmbr0" ${dis()}></td>
          <td class="mute small">${esc(n.target || '—')}</td>
          <td class="actions"><button class="btn btn-sm btn-danger" data-act="hw-nic-remove" data-idx="${i}" ${dis()}>${esc(t('hw.remove'))}</button></td></tr>`;
      })
      .join('');
    const addNicRows = d.addNics
      .map((n, i) => `<tr class="hw-new"><td class="mute">+</td>
        <td class="small">${esc(n.model || 'virtio')}</td>
        <td class="mono small">${esc(n.bridge || '—')}</td>
        <td><span class="badge badge-running">${esc(t('hw.pending_add'))}</span></td>
        <td class="actions"><button class="btn btn-sm" data-act="hw-nic-cancel" data-idx="${i}" ${dis()}>${esc(t('hw.remove'))}</button></td></tr>`)
      .join('');

    const hostdevRows = d.hostdevs
      .map((h, i) => {
        const vid = [h.vendor_id, h.device_id].filter(Boolean).join(':');
        if (h.removed) {
          return `<tr class="hw-removed"><td class="mono small"><s>${esc(h.address || '—')}</s></td>
            <td class="small"><s>${esc(h.name || '—')}</s></td>
            <td class="mono small"><s>${esc(vid || '—')}</s></td>
            <td><span class="badge badge-error">${esc(t('hw.disk_pending_remove'))}</span></td>
            <td class="actions"><button class="btn btn-sm" data-act="hw-hostdev-undo" data-idx="${i}" ${dis()}>${esc(t('action.cancel'))}</button></td></tr>`;
        }
        return `<tr><td class="mono small">${esc(h.address || '—')}</td>
          <td class="small">${esc(h.name || '—')}</td>
          <td class="mono small">${esc(vid || '—')}</td>
          <td class="small mute">${esc(h.driver || '—')}</td>
          <td class="actions"><button class="btn btn-sm btn-danger" data-act="hw-hostdev-remove" data-idx="${i}" ${dis()}>${esc(t('hw.remove'))}</button></td></tr>`;
      })
      .join('');
    const addHostdevRows = d.addHostdevs
      .map((a, i) => `<tr class="hw-new"><td class="mono small">${esc(a)}</td>
        <td class="small mute">—</td><td class="small mute">—</td>
        <td><span class="badge badge-running">${esc(t('hw.pending_add'))}</span></td>
        <td class="actions"><button class="btn btn-sm" data-act="hw-hostdev-cancel" data-idx="${i}" ${dis()}>${esc(t('hw.remove'))}</button></td></tr>`)
      .join('');

    const infoRows = [
      [t('vms.ip'), `<span class="mono">${esc(vm.ip || '—')}</span>`],
      ['VNC', vm.vnc_port ? `<span class="mono">127.0.0.1:${vm.vnc_port}</span>` : '—'],
      ['UUID', `<span class="mono small">${esc(vm.uuid || '—')}</span>`],
      ...(vm.ext_id ? [[t('vms.ext_id'), `<span class="mono">${esc(vm.ext_id)}</span>`]] : []),
      [t('vms.platform'), platformBadge(node.hypervisor)],
      ['OS', esc(vm.os || '—')],
      [t('vms.autostart'), vm.autostart ? t('ui.yes') : t('ui.no')],
      [t('vms.node'), `<span class="mono">${esc(node.name || vm.node_name || '—')}</span>`],
      [t('vms.qga'), qgaBadge(vm.qga, vm.qga_running)],
    ];

    const dirty =
      d.dirty ||
      d.addDisks.length > 0 ||
      d.disks.some((r) => r.removed) ||
      d.addNics.length > 0 ||
      d.nics.some((n) => n.removed) ||
      d.addHostdevs.length > 0 ||
      d.hostdevs.some((h) => h.removed) ||
      String(vm.vcpus || '') !== String(d.vcpus || '') ||
      String(vm.memory_mb || '') !== String(d.memory_mb || '');

    return `
      <div class="pane">
        <div class="panel">
          <div class="panel-head">${esc(t('tab.hardware'))}
            ${running ? `<span class="badge badge-paused">${esc(t('hw.running_badge'))}</span>` : ''}
            ${tpl ? `<span class="badge badge-paused">${esc(t('vms.template'))}</span>` : ''}
            <div class="spacer"></div>
            <span class="badge badge-offline">${esc(t('vms.node'))} ${esc(node.name || vm.node_name || '—')}</span>
          </div>
          <div class="panel-head">${esc(t('hw.compute'))}</div>
          <div class="panel-body">
            <div class="hw-form">
              <label class="hw-field"><span>vCPU</span>
                <input class="input input-sm mono" id="hw-vcpus" type="number" min="1" max="256" value="${esc(vm.vcpus || '')}" ${dis()}></label>
              <label class="hw-field"><span>${esc(t('vms.memory'))}</span>
                <input class="input input-sm mono" id="hw-mem" type="number" min="128" step="128" value="${esc(vm.memory_mb || '')}" ${dis()}>
                <em class="mute small">MB</em></label>
            </div>
            <p class="hint mt8">${esc(canEdit ? t('vms.hw_hint') : t('vms.hw_need_off'))}</p>
          </div>

          <div class="panel-head">${esc(t('vms.disks'))}<span class="mute small">${d.disks.length + d.addDisks.length}</span></div>
          ${
            diskRows || addDiskRows
              ? `<div class="table-wrap"><table class="table hw-table">
                  <thead><tr><th style="width:52px">#</th><th>${esc(t('vms.disk_path'))}</th><th style="width:150px">${esc(t('hw.status'))}</th><th style="width:90px"></th></tr></thead>
                  <tbody>${diskRows}${addDiskRows}</tbody></table></div>`
              : `<div class="hw-empty">${esc(t('vms.no_disks'))}</div>`
          }
          ${
            canEdit
              ? `<div class="hw-addbar">
                  ${
                    isPVE
                      ? `<select class="input input-sm" id="hw-add-disk-storage" style="width:160px">
                           ${nodeAssets(vm.node_id)
                             .pools.map((p) => `<option value="${esc(p.name)}">${esc(p.name)}</option>`)
                             .join('') || `<option value="local-lvm">local-lvm</option>`}
                         </select>`
                      : `<input class="input input-sm mono" id="hw-add-disk-path" placeholder="/vms/xxx.qcow2" style="width:240px">`
                  }
                  <input class="input input-sm" id="hw-add-disk-size" type="number" min="1" placeholder="${esc(t('vms.disk_size'))} (GB)" style="width:130px">
                  <button class="btn btn-sm" data-act="hw-disk-add">+ ${esc(t('hw.disk_add'))}</button>
                  <span class="mute small">${esc(t('hw.disk_auto_hint'))}</span>
                </div>`
              : ''
          }

          <div class="panel-head">${esc(t('vms.nics'))}<span class="mute small">${d.nics.length + d.addNics.length}</span></div>
          ${
            nicRows || addNicRows
              ? `<div class="table-wrap"><table class="table hw-table">
                  <thead><tr><th>MAC</th><th style="width:130px">${esc(t('hw.model'))}</th><th>${esc(t('hw.bridge'))}</th><th style="width:110px">${esc(t('hw.hostif'))}</th><th style="width:90px"></th></tr></thead>
                  <tbody>${nicRows}${addNicRows}</tbody></table></div>`
              : `<div class="hw-empty">${esc(nicReported ? t('vmnet.none') : t('hw.nic_unknown'))}</div>`
          }
          ${
            canEdit
              ? `<div class="hw-addbar">
                  <input class="input input-sm mono" id="hw-add-nic-bridge" list="hw-bridge-list" placeholder="${esc(t('hw.bridge'))}" style="width:200px">
                  <select class="input input-sm" id="hw-add-nic-model" style="width:130px">
                    ${['virtio', 'e1000', 'e1000e', 'rtl8139', 'vmxnet3'].map((m) => `<option value="${m}">${m}</option>`).join('')}
                  </select>
                  <button class="btn btn-sm" data-act="hw-nic-add">+ ${esc(t('hw.nic_add'))}</button>
                  <datalist id="hw-bridge-list">${bridgeList}</datalist>
                </div>`
              : ''
          }

          <div class="panel-head">${esc(t('vms.hostdevs'))}<span class="mute small">${d.hostdevs.length + d.addHostdevs.length}</span></div>
          ${
            hostdevRows || addHostdevRows
              ? `<div class="table-wrap"><table class="table hw-table">
                  <thead><tr><th style="width:150px">${esc(t('vms.hostdev_addr'))}</th><th>${esc(t('vms.hostdev_name'))}</th><th style="width:120px">Vendor:Device</th><th style="width:110px">${esc(t('vms.hostdev_driver'))}</th><th style="width:90px"></th></tr></thead>
                  <tbody>${hostdevRows}${addHostdevRows}</tbody></table></div>`
              : `<div class="hw-empty">${esc(t('vms.hostdev_none'))}</div>`
          }
          ${
            canEdit
              ? `<div class="hw-addbar">
                  <input class="input input-sm mono" id="hw-add-hostdev" placeholder="0000:3b:00.0 / 10de:2684" style="width:240px">
                  <button class="btn btn-sm" data-act="hw-hostdev-add">+ ${esc(t('hw.hostdev_add'))}</button>
                  <span class="mute small">${esc(t('hw.hostdev_add_hint'))}</span>
                </div>`
              : ''
          }

          ${
            canEdit
              ? `<div class="panel-foot hw-foot">
                  <span class="mute small">${dirty ? esc(t('hw.dirty')) : ''}</span>
                  <button class="btn btn-sm" data-act="hw-reset" ${dirty ? '' : 'disabled'}>${esc(t('hw.reset'))}</button>
                  <button class="btn btn-sm btn-primary" data-act="vm-hardware-save" data-id="${esc(vm.id || id)}">${esc(t('vms.hw_save'))}</button>
                </div>`
              : ''
          }
        </div>
        <div class="panel"><div class="panel-head">${esc(t('hw.info'))}</div>
          <div class="proplist">${infoRows.map(([k, v]) => `<div class="prop"><div class="k">${esc(k)}</div><div class="v">${v}</div></div>`).join('')}</div>
        </div>
        <div class="panel"><div class="panel-head">${esc(t('ui.notes'))}</div>
          <div class="panel-body"><p class="hint">${esc(vm.notes || t('ui.no_notes'))}</p></div>
        </div>
      </div>`;
  }

  // 连接页：上方「连接方式」卡片（备注压成一行），下方「连接设置」表单（原「设置」页合并进来）
  if (state.tab === 'connections') {
    const row = (name, fields) => `
      <div class="conn-row">
        <div class="conn-name">${esc(name)}</div>
        <div class="conn-fields">${fields}</div>
      </div>`;
    const f = (label, fname, id, val, ph, type) =>
      `<label><span>${esc(label)}</span><input type="${type || 'text'}" name="${fname}" id="${id}" value="${esc(val || '')}" placeholder="${esc(ph || '')}" autocomplete="off" /></label>`;
    const addr = (fname, id, val) => f(t('conn.field_host'), fname, id, val, t('conn.host_ph'));
    const port = (fname, id, val, ph) => f(t('conn.field_port'), fname, id, val, ph, 'number');
    const user = (fname, id, val, ph) => f(t('conn.field_user'), fname, id, val, ph);
    const pass = (fname, id, val) =>
      `<label><span>${esc(t('conn.field_password'))}</span><input type="password" name="${fname}" id="${id}" value="${esc(val || '')}" placeholder="${esc(t('conn.pass_ph'))}" autocomplete="new-password" /></label>`;
    return `
      <div class="panel" style="margin-bottom:12px">
        <div class="panel-head">${esc(t('conn.title'))}</div>
        <div class="panel-body">
          <div class="proto-grid">${protocolCards(vm, protos)}</div>
        </div>
      </div>
      <div class="panel">
        <div class="panel-head">${esc(t('conn.settings_title'))}</div>
        <div class="panel-body">
          <div class="conn-rows">
            ${row('SSH',
              addr('ssh_host', 'conn-ssh-host', vm.ssh_host) +
                port('ssh_port', 'conn-ssh-port', vm.ssh_port || '', '22') +
                user('ssh_user', 'conn-ssh-user', vm.ssh_user, 'root') +
                pass('ssh_password', 'conn-ssh-pass', vm.ssh_password))}
            ${row('VNC',
              addr('vnc_host', 'conn-vnc-host', vm.vnc_host) +
                port('vnc_port', 'conn-vnc-port', vm.vnc_port || '', '5900') +
                user('vnc_user', 'conn-vnc-user', vm.vnc_user, '—') +
                pass('vnc_password', 'conn-vnc-pass', vm.vnc_password))}
            ${row('SPICE',
              addr('spice_host', 'conn-spice-host', vm.spice_host) +
                port('spice_port', 'conn-spice-port', vm.spice_port || '', '5930') +
                user('spice_user', 'conn-spice-user', vm.spice_user, '—') +
                pass('spice_password', 'conn-spice-pass', vm.spice_password))}
            ${row('RDP',
              addr('rdp_host', 'conn-rdp-host', vm.rdp_host) +
                port('rdp_port', 'conn-rdp-port', vm.rdp_port || '', '3389') +
                user('rdp_user', 'conn-rdp-user', vm.rdp_user, 'Administrator') +
                pass('rdp_password', 'conn-rdp-pass', vm.rdp_password))}
            ${row('RUSTDESK',
              addr('rustdesk_host', 'conn-rd-host', vm.rustdesk_host) +
                port('rustdesk_port', 'conn-rd-port', vm.rustdesk_port || '', '21118') +
                user('rustdesk_id', 'conn-rd-id', vm.rustdesk_id, '123456789') +
                pass('rustdesk_password', 'conn-rd-pass', vm.rustdesk_password))}
          </div>
          <div class="row tight" style="margin-top:14px;align-items:flex-end;gap:12px">
            <div class="field" style="width:200px;margin:0"><label>${esc(t('conn.field_ip'))}</label><input type="text" id="vm-ip" value="${esc(vm.ip || '')}" placeholder="192.168.122.10" /></div>
            <div class="field" style="width:220px;margin:0"><label>${esc(t('conn.field_os'))}</label><input type="text" id="vm-os" value="${esc(vm.os || '')}" placeholder="ubuntu 22.04" /></div>
            <button class="btn btn-primary btn-sm" data-act="vm-save-settings" data-id="${esc(vm.id)}" style="margin-left:auto">${esc(t('action.save'))}</button>
          </div>
        </div>
      </div>`;
  }

  if (state.tab === 'tasks') {
    const evs = state.events.filter((e) => e.vm_id === vm.id);
    return `<div class="panel"><div class="panel-head">${esc(t('tab.tasks'))}</div>
      <div class="table-wrap">${
        evs.length
          ? `<table class="table"><tbody>${evs
              .map(
                (e) => `<tr><td class="mono small mute nowrap" style="width:110px">${esc(fmtDate(e.ts))}</td>
                <td class="small">${esc(e.message)}</td></tr>`
              )
              .join('')}</tbody></table>`
          : `<div class="empty">${esc(t('events.empty'))}</div>`
      }</div></div>`;
  }

  const online = data.node_online !== false;
  const tpl = !!vm.template;
  // OS 行：qga 可用时提供「探测系统信息」，通过 guest-get-osinfo 取发行版与版本
  const osCell = vm.os
    ? `<span>${esc(vm.os)}</span>`
    : `<span class="mute small">${esc(t('vms.os_unknown'))}</span>`;
  const osDetect =
    vm.qga && online
      ? ` <button class="btn btn-primary btn-sm" data-act="vm-qga" data-id="${esc(vm.id)}" data-qga-action="osinfo" title="${esc(t('vms.os_detect_hint'))}" style="height:20px;padding:0 8px;font-size:11px">${esc(t('vms.os_detect'))}</button>`
      : '';

  const rows = [
    [t('vms.state'), vmStateBadge(vm.state)],
    ...(vm.template ? [[t('vms.template'), `<span class="badge badge-paused">${esc(t('vms.template'))}</span> <span class="mute small">${esc(t('vms.template_hint'))}</span>`]] : []),
    [t('vms.node'), `<span class="mono">${esc(node.name || vm.node_name || '—')}</span> ${data.node_online === false ? `<span class="badge badge-offline">${esc(t('status.offline'))}</span>` : ''}`],
    ...(vm.ext_id ? [[t('vms.ext_id'), `<span class="mono">${esc(vm.ext_id)}</span>`]] : []),
    [t('vms.platform'), platformBadge(node.hypervisor)],
    [t('vms.vcpus'), vm.vcpus || '—'],
    [t('vms.memory'), fmtMem(vm.memory_mb)],
    [t('vms.ip'), `<span class="mono">${esc(vm.ip || '—')}</span>`],
    ['OS', osCell + osDetect],
    ['UUID', `<span class="mono small">${esc(vm.uuid || '—')}</span>`],
    ['VNC', vm.vnc_port ? `<span class="mono">127.0.0.1:${vm.vnc_port}</span>` : '—'],
    [t('vms.autostart'), vm.autostart ? 'yes' : 'no'],
    [t('vms.qga'), qgaBadge(vm.qga, vm.qga_running)],
  ];
  return `
    <div class="pane">
      <div class="panel">
        <div class="panel-head">${esc(t('ui.overview'))}</div>
        <div class="proplist">${rows.map(([k, v]) => `<div class="prop"><div class="k">${esc(k)}</div><div class="v">${v}</div></div>`).join('')}</div>
        <div class="panel-head">${esc(t('ui.actions'))}</div>
        <div class="panel-body">
          <div class="row tight">
            <button class="btn btn-sm" data-act="vm-terminal" data-id="${esc(vm.id)}" ${!tpl && (vm.ip || vm.ssh_host) ? '' : 'disabled'}>${esc(t('vms.terminal'))}</button>
            <button class="btn btn-sm" data-act="tab-jump" data-tab="connections" ${tpl ? 'disabled' : ''}>${esc(t('vms.connect'))}</button>
            <button class="btn btn-sm" data-act="vm-action" data-id="${esc(vm.id)}" data-vm-action="start" ${tpl ? 'disabled' : ''}>${esc(t('vms.start'))}</button>
            <button class="btn btn-sm" data-act="vm-action" data-id="${esc(vm.id)}" data-vm-action="shutdown" ${tpl ? 'disabled' : ''}>${esc(t('vms.shutdown'))}</button>
            <button class="btn btn-sm" data-act="tab-jump" data-tab="connections">${esc(t('conn.settings_title'))}</button>
            <button class="btn btn-sm btn-danger" data-act="vm-delete" data-id="${esc(vm.id)}" data-name="${esc(vm.name || '')}" ${online && !tpl ? '' : 'disabled'}>${esc(t('vms.remove'))}</button>
          </div>
        </div>
      </div>
      <div class="panel">
        <div class="panel-head">${esc(t('qga.title'))}</div>
        <div class="panel-body">
          <div class="kv">
            <div class="k">${esc(t('qga.channel'))}</div><div class="v">${vm.qga ? `<span class="badge badge-running">${esc(t('qga.configured'))}</span>` : `<span class="badge badge-stopped">${esc(t('qga.not_configured'))}</span>`}</div>
            <div class="k">${esc(t('qga.guest'))}</div><div class="v">${vm.qga_running ? `<span class="badge badge-running">${esc(t('qga.running'))}</span>` : `<span class="badge badge-paused">${esc(t('qga.not_running'))}</span>`}</div>
          </div>
          <div class="row tight mt8">
            <button class="btn btn-sm" data-act="vm-qga" data-id="${esc(vm.id)}" data-qga-action="status" ${online ? '' : 'disabled'}>${esc(t('qga.check'))}</button>
            <button class="btn btn-sm ${vm.qga && vm.qga_running ? '' : 'btn-primary'}" data-act="vm-qga" data-id="${esc(vm.id)}" data-qga-action="install" data-os="${esc(vmQgaOS(vm))}" ${online ? '' : 'disabled'} title="${vm.qga && vm.qga_running ? esc(t('qga.installed_hint')) : ''}">${esc(t('qga.install'))}</button>
          </div>
          <p class="hint">${esc(t('qga.guest_hint'))}</p>
          <div class="row tight mt8">
            <button class="btn btn-sm" data-act="vm-qga" data-id="${esc(vm.id)}" data-qga-action="enable-rdp" ${online ? '' : 'disabled'}>${esc(t('qga.rdp'))}</button>
            <button class="btn btn-primary btn-sm" data-act="vm-qga" data-id="${esc(vm.id)}" data-qga-action="osinfo" ${online ? '' : 'disabled'}>${esc(t('vms.os_detect'))}</button>
          </div>
          <p class="hint">${esc(t('qga.rdp_hint'))}</p>
          <pre class="code hidden mt8" id="qga-out" style="max-height:200px;overflow:auto"></pre>
        </div>
        <div class="panel-head">${esc(t('ui.notes'))}</div>
        <div class="panel-body"><p class="hint">${esc(vm.notes || t('ui.no_notes'))}</p></div>
      </div>
    </div>`;
}

// qgaBadge 展示 qemu-guest-agent 状态：guest 内运行中 / 仅配置通道 / 未配置。
function qgaBadge(configured, running) {
  if (!configured) return `<span class="badge badge-stopped">${esc(t('qga.not_configured'))}</span>`;
  if (running) return `<span class="badge badge-running">${esc(t('qga.running'))}</span>`;
  return `<span class="badge badge-paused" title="${esc(t('qga.not_running_hint'))}">${esc(t('qga.configured'))}</span>`;
}

// vmQgaOS 依据虚机 OS 字段猜测 guest 类型（用于选择安装方式）。
function vmQgaOS(vm) {
  const s = String(vm.os || '').toLowerCase();
  if (s.indexOf('win') >= 0) return 'windows';
  return 'linux';
}

function protocolCards(vm, protos) {
  if (!protos.length) return `<div class="empty">${esc(t('conn.not_configured'))}</div>`;
  return protos
    .map((p) => {
      const val = p.enabled ? p.uri || p.command || '' : t('conn.hint_unconfigured');
      return `<div class="proto">
        <div class="proto-head"><span class="proto-name">${esc(p.name)}</span>
          ${p.enabled ? '<span class="badge badge-online">OK</span>' : `<span class="badge badge-offline">${esc(t('conn.not_configured'))}</span>`}
          ${p.password_set ? `<span class="badge badge-paused">${esc(t('conn.pass_set'))}</span>` : ''}
        </div>
        <div class="val">${esc(val)}</div>
        <div class="row tight">
          ${p.enabled ? `<button class="btn btn-sm" data-act="copy" data-copy="${esc(p.uri || p.command || '')}">${esc(t('action.copy'))}</button>` : ''}
          ${p.name === 'ssh' && p.enabled ? `<button class="btn btn-sm" data-act="vm-terminal" data-id="${esc(vm.id)}">${esc(t('conn.web_terminal'))}</button>` : ''}
          ${p.name === 'rdp' && p.enabled ? `<a class="btn btn-sm" href="/api/vms/${esc(vm.id)}/remote.rdp?full=1">${esc(t('conn.rdp_fullscreen'))}</a>` : ''}
          ${p.name === 'vnc' && p.enabled ? `<a class="btn btn-sm" href="${esc(p.link || '/api/vms/' + vm.id + '/remote.vnc')}">${esc(t('conn.vnc_file'))}</a>` : ''}
        </div>
        ${p.command && p.enabled ? `<div class="mute small mt8 mono ellipsis1" title="${esc(p.command)}">${esc(p.command)}</div>` : ''}
      </div>`;
    })
    .join('');
}

/* ---------------- 设置 ---------------- */

function settingsView() {
  const meta = state.meta || {};
  if (state.tab === 'security') {
    return `
      <div class="pane full">
        <div class="panel">
          <div class="panel-head">${esc(t('settings.password'))}</div>
          <div class="panel-body">
            <div class="grid-2">
              <div class="field"><label>${esc(t('settings.old_password'))}</label><input type="password" id="old-pass" autocomplete="off" /></div>
              <div class="field"><label>${esc(t('settings.new_password'))}</label><input type="password" id="new-pass" autocomplete="new-password" /></div>
            </div>
            <button class="btn btn-primary btn-sm" data-act="change-password">${esc(t('action.save'))}</button>
          </div>
        </div>
      </div>`;
  }
  return `
    <div class="pane">
      <div class="panel">
        <div class="panel-head">${esc(t('settings.title'))}</div>
        <div class="proplist">
          <div class="prop"><div class="k">${esc(t('settings.version'))}</div><div class="v">
            <button class="btn btn-sm mono" data-act="version-check" title="${esc(t('settings.version_check_title'))}">${esc(meta.version || '—')}</button>
          </div></div>
          <div class="prop"><div class="k">${esc(t('settings.data_dir'))}</div><div class="v mono small">${esc(meta.data_dir || '—')}</div></div>
          <div class="prop"><div class="k">${esc(t('settings.language'))}</div><div class="v">${LANG === 'zh' ? '中文' : 'English'}</div></div>
          <div class="prop"><div class="k">${esc(t('settings.mcp'))}</div><div class="v">${meta.mcp_enabled ? esc(t('settings.mcp_on')) : esc(t('settings.mcp_off'))}</div></div>
        </div>
      </div>
      ${updatePanel(meta)}
      <div class="panel">
        <div class="panel-head">${esc(t('ui.actions'))}</div>
        <div class="panel-body">
          <div class="row tight">
            <button class="btn btn-sm" data-act="tab-jump" data-tab="security">${esc(t('settings.password'))}</button>
            <button class="btn btn-sm" data-act="logout">${esc(t('action.logout'))}</button>
          </div>
        </div>
      </div>
    </div>`;
}

// updatePanel 渲染「版本更新」面板：当前 / 最新版本、检查周期、上次检查结果与立即检查按钮。
function updatePanel(meta) {
  const up = meta.update || {};
  const enabled = meta.update_enabled !== false;
  const updating = !!up.updating;
  const mode = up.mode || 'daily';
  const modes = ['daily', 'weekly', 'manual'];
  const opts = modes
    .map((m) => `<option value="${m}" ${mode === m ? 'selected' : ''} ${enabled ? '' : 'disabled'}>${esc(t('settings.update_mode_' + m))}</option>`)
    .join('');
  let result = t('settings.update_never');
  if (up.last_check_at) {
    result = fmtDate(up.last_check_at) + ' · ' + (up.last_ok ? t('settings.update_ok') : esc(up.last_error || t('settings.update_failed')));
  }
  let banner = '';
  if (!enabled) banner = `<div class="mute small mt8">${esc(t('settings.update_off'))}</div>`;
  else if (up.available) banner = `<div class="mt8" style="color:var(--amber)">${esc(t('settings.update_found').replace('{v}', up.latest || ''))}</div>`;
  return `
    <div class="panel">
      <div class="panel-head">${esc(t('settings.update'))}</div>
      <div class="proplist">
        <div class="prop"><div class="k">${esc(t('settings.update_current'))}</div><div class="v mono">${esc(up.current || meta.version || '—')}</div></div>
        <div class="prop"><div class="k">${esc(t('settings.update_latest'))}</div><div class="v mono">${esc(up.latest || '—')}</div></div>
        <div class="prop"><div class="k">${esc(t('settings.update_mode'))}</div><div class="v">
          <select id="update-mode" ${enabled ? '' : 'disabled'}>${opts}</select>
        </div></div>
        <div class="prop"><div class="k">${esc(t('settings.update_last_check'))}</div><div class="v small">${result}</div></div>
      </div>
      <div class="panel-body">
        ${banner}
        <div class="row tight mt8">
          <button class="btn btn-sm ${updating ? '' : 'btn-primary'}" data-act="update-check" ${enabled && !updating ? '' : 'disabled'}>
            ${esc(updating ? t('settings.update_checking') : t('settings.update_check'))}
          </button>
        </div>
      </div>
    </div>`;
}

/* ---------------- 底部任务 / 日志 ---------------- */

const TASK_KINDS = ['vm.', 'node.', 'prep'];

function isTask(e) {
  return TASK_KINDS.some((p) => String(e.kind || '').indexOf(p) === 0);
}

function renderDock() {
  const el = $('#dock');
  if (!el) return;
  const open = state.dockOpen;
  el.className = 'dock' + (open ? '' : ' collapsed');
  const rows = (state.dock === 'tasks' ? state.events.filter(isTask) : state.events).slice(0, 120);
  el.innerHTML = `
    <div class="dock-head">
      <div class="dock-tab ${state.dock === 'tasks' ? 'active' : ''}" data-act="dock-tab" data-dock="tasks">${esc(t('dock.tasks'))}</div>
      <div class="dock-tab ${state.dock === 'log' ? 'active' : ''}" data-act="dock-tab" data-dock="log">${esc(t('dock.log'))}</div>
      <div class="spacer"></div>
      <span class="small mute">${rows.length}</span>
      <button class="btn btn-ghost btn-sm" data-act="dock-toggle">${esc(open ? t('dock.collapse') : t('dock.expand'))}</button>
    </div>
    <div class="dock-body">
      ${
        rows.length
          ? `<table class="table"><thead><tr>
              <th style="width:104px">${esc(t('events.time'))}</th>
              <th style="width:120px">${esc(t('events.kind'))}</th>
              <th style="width:120px">${esc(t('vms.node'))}</th>
              <th>${esc(t('events.message'))}</th>
              <th style="width:70px">${esc(t('events.level'))}</th>
            </tr></thead><tbody>
            ${rows
              .map(
                (e) => `<tr class="${e.level === 'warn' ? 'err' : ''}">
                <td class="mono small mute nowrap">${esc(fmtDate(e.ts))}</td>
                <td class="small mono">${esc(e.kind)}</td>
                <td class="small">${esc(nodeNameOf(e.node_id) || '—')}</td>
                <td class="small">${esc(e.message)}</td>
                <td>${e.level === 'warn' ? '<span class="badge badge-paused">warn</span>' : '<span class="badge badge-offline">info</span>'}</td>
              </tr>`
              )
              .join('')}
            </tbody></table>`
          : `<div class="empty">${esc(t('events.empty'))}</div>`
      }
    </div>`;
}

function nodeNameOf(id) {
  const n = state.nodes.find((x) => x.id === id);
  return n ? n.name : '';
}

/* ---------------- 状态徽章 ---------------- */

function nodeStatusBadge(n) {
  if (n.online) return `<span class="badge badge-online">${esc(t('status.online'))}</span>`;
  if (n.status === 'pending') return `<span class="badge badge-pending">${esc(t('status.pending'))}</span>`;
  return `<span class="badge badge-offline">${esc(t('status.offline'))}</span>`;
}

// platformBadge 标记节点所属虚拟化平台：PVE / libvirt / 未检测到（或采集异常）。
function platformBadge(h) {
  const p = String(h || '').toLowerCase();
  if (p === 'pve') return `<span class="badge badge-paused" title="${esc(t('nodes.platform'))}">${esc(t('platform.pve'))}</span>`;
  if (p === 'libvirt') return `<span class="badge badge-running">${esc(t('platform.libvirt'))}</span>`;
  if (p === 'error') return `<span class="badge badge-error">${esc(t('platform.error'))}</span>`;
  return `<span class="badge badge-offline">${esc(t('platform.none'))}</span>`;
}

function vmStateBadge(s) {
  const st = String(s || '').toLowerCase();
  if (st === 'running') return `<span class="badge badge-running">${esc(t('state.running'))}</span>`;
  if (st === 'shut off' || st === 'stopped' || st === 'shutdown') return `<span class="badge badge-stopped">${esc(t('state.stopped'))}</span>`;
  if (st.indexOf('paus') === 0) return `<span class="badge badge-paused">${esc(t('state.paused'))}</span>`;
  if (st === 'crashed') return `<span class="badge badge-error">${esc(t('state.crashed'))}</span>`;
  return `<span class="badge badge-offline">${esc(s || t('state.other'))}</span>`;
}

/* ---------------- 导航 ---------------- */

function select(type, id, scope) {
  const scoped = type === 'storage' || type === 'network';
  state.sel = { type, id: id || '' };
  if (scoped) state.sel.scope = scope || 'dc';
  state.tab = 'summary';
  if (type === 'node') {
    state.expanded['nodes:group'] = true;
    state.expanded[id] = true;
  }
  if (type === 'vm') {
    const vm = state.vms.find((v) => v.id === id);
    if (vm) {
      state.expanded['nodes:group'] = true;
      state.expanded[vm.node_id] = true;
    }
  }
  if (type === 'settings') state.tab = 'general';
  if (type === 'backup') state.tab = 'backup';
  if (scoped) {
    state.tab = type;
    if (scope === 'node' && id) {
      state.expanded['nodes:group'] = true;
      state.expanded[id] = true;
    }
    if (scope === 'vm' && id) {
      const vm = state.vms.find((v) => v.id === id);
      if (vm) {
        state.expanded['nodes:group'] = true;
        state.expanded[vm.node_id] = true;
      }
    }
  }
  writeHash();
  render();
}

function setTab(tab) {
  if (!tab) return;
  state.tab = tab;
  writeHash();
  renderTabs();
  renderContent();
}

function toggleNode(id) {
  state.expanded[id] = !state.expanded[id];
  renderTree();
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
    if (foot)
      foot.innerHTML = `<button class="btn" data-act="close-modal">${esc(t('action.close'))}</button>
        <button class="btn btn-primary" data-act="goto-nodes">${esc(t('add.done'))}</button>`;
    await loadAll();
    renderTree();
  } catch (e) {
    toast(e.message, true);
  }
}

function nodeAssets(nodeId) {
  const a = state.assets.find((x) => x.node_id === nodeId) || {};
  return { pools: a.pools || [], bridges: a.bridges || [] };
}

// openCreateVM 打开创建虚拟机弹窗。
function openCreateVM(nodeId) {
  const nodes = state.nodes.filter((n) => n.online);
  if (!nodes.length) {
    toast(t('vms.create_no_node'), true);
    return;
  }
  const cur = nodeId && nodes.some((n) => n.id === nodeId) ? nodeId : nodes[0].id;
  openModal({
    title: t('vms.create'),
    wide: true,
    body: `
      <div class="grid-2">
        <div class="field"><label>${esc(t('vms.node'))}</label>
          <select id="cv-node">${nodes.map((n) => `<option value="${esc(n.id)}" ${n.id === cur ? 'selected' : ''}>${esc(n.name)}</option>`).join('')}</select>
        </div>
        <div class="field"><label>${esc(t('vms.name'))}</label><input id="cv-name" placeholder="u2204-01" /></div>
        <div class="field"><label>${esc(t('vms.vcpus'))}</label><input type="number" id="cv-vcpus" value="2" min="1" max="128" /></div>
        <div class="field"><label>${esc(t('vms.memory'))} (MB)</label><input type="number" id="cv-mem" value="2048" min="512" step="512" /></div>
        <div class="field"><label>${esc(t('vms.disk_size'))} (GB)</label><input type="number" id="cv-disk" value="20" min="1" /></div>
        <div class="field"><label>${esc(t('vms.storage'))}</label><select id="cv-pool"></select></div>
        <div class="field"><label>${esc(t('vms.network'))}</label><select id="cv-net"></select></div>
        <div class="field"><label>${esc(t('vms.iso'))}</label><input id="cv-iso" placeholder="/var/lib/libvirt/images/ubuntu-22.04-live.iso" /></div>
        <div class="field"><label>${esc(t('vms.os_variant'))}</label>
          <input id="cv-variant" placeholder="ubuntu22.04" list="cv-variant-list" />
          <datalist id="cv-variant-list">
            ${['ubuntu22.04', 'ubuntu24.04', 'debian12', 'centos-stream9', 'rocky9', 'win10', 'win11', 'win2k22']
              .map((v) => `<option value="${v}"></option>`)
              .join('')}
          </datalist>
        </div>
        <div class="field"><label>${esc(t('vms.autostart'))}</label>
          <label class="row" style="color:var(--text)"><input type="checkbox" id="cv-autostart" /> ${esc(t('vms.autostart'))}</label>
        </div>
      </div>
      <p class="hint">${esc(t('vms.create_hint'))}</p>
      <pre class="code hidden" id="cv-out" style="max-height:220px;overflow:auto"></pre>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="do-create-vm">${esc(t('vms.create'))}</button>`,
  });
  const fill = () => {
    const id = $('#cv-node').value;
    const a = nodeAssets(id);
    const poolSel = $('#cv-pool');
    poolSel.innerHTML = a.pools.length
      ? a.pools
          .map((p) => {
            const val = p.managed ? p.name : p.target || p.name;
            return `<option value="${esc(val)}">${esc(p.name)} · ${esc(p.type)}</option>`;
          })
          .join('')
      : `<option value="">/var/lib/libvirt/images (${esc(t('pool.default'))})</option>`;
    const netSel = $('#cv-net');
    const nets = a.bridges.filter((b) => b.active !== false);
    netSel.innerHTML = nets.length
      ? nets
          .map((b) => {
            const val = b.type === 'bridge' ? 'bridge:' + b.device : b.name;
            return `<option value="${esc(val)}">${esc(b.name)}${b.subnet ? ' · ' + esc(b.subnet) : ''}</option>`;
          })
          .join('')
      : `<option value="default">default</option>`;
  };
  $('#cv-node').addEventListener('change', fill);
  fill();
  const nameInput = $('#cv-name');
  nameInput.value = 'vm-' + new Date().toISOString().slice(5, 19).replace(/[-:T]/g, '');
  nameInput.focus();
  nameInput.select();
}

async function doCreateVM() {
  const nodeId = $('#cv-node').value;
  const body = {
    name: $('#cv-name').value.trim(),
    vcpus: parseInt($('#cv-vcpus').value, 10) || 2,
    memory_mb: parseInt($('#cv-mem').value, 10) || 2048,
    disk_size_gb: parseInt($('#cv-disk').value, 10) || 20,
    pool: $('#cv-pool').value,
    network: $('#cv-net').value,
    iso: $('#cv-iso').value.trim(),
    os_variant: $('#cv-variant').value.trim(),
    autostart: $('#cv-autostart').checked,
    start: true,
  };
  if (!body.name) {
    toast(t('vms.name'), true);
    return;
  }
  const out = $('#cv-out');
  out.classList.remove('hidden');
  out.textContent = t('vms.creating');
  try {
    const res = await api('/api/nodes/' + nodeId + '/vms', { method: 'POST', body });
    out.textContent = (res.output || '').trim() || t('vms.create_ok');
    if (res.exit_code !== 0) {
      toast(t('vms.create_fail'), true);
      return;
    }
    toast(t('vms.create_ok'));
    setTimeout(async () => {
      try {
        await loadAll();
      } catch (e) {}
      render();
    }, 1200);
  } catch (e) {
    out.textContent = e.message;
    toast(e.message, true);
  }
}

// openVMDelete 打开删除虚拟机弹窗（保留磁盘 / 彻底删除）。
function openVMDelete(id, name) {
  const diskinfo = (state.vms.find((v) => v.id === id) || {}).disks || [];
  openModal({
    title: t('vms.remove') + ' · ' + name,
    body: `
      <p class="hint">${esc(t('vms.remove_hint'))}</p>
      ${
        diskinfo.length
          ? `<div class="mt8"><div class="small mute">${esc(t('vms.disks'))}:</div>
             <pre class="code" style="max-height:120px;overflow:auto">${esc(diskinfo.join('\n'))}</pre></div>`
          : ''
      }
      <div class="row mt16">
        <button class="btn" data-act="do-vm-delete" data-id="${esc(id)}" data-name="${esc(name)}" data-wipe="0">${esc(t('vms.remove_keep_disks'))}</button>
        <button class="btn btn-danger" data-act="do-vm-delete" data-id="${esc(id)}" data-name="${esc(name)}" data-wipe="1">${esc(t('vms.wipe'))}</button>
      </div>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>`,
  });
}

async function removeVM(id, name, wipe) {
  const msg = wipe ? t('vms.wipe_confirm', { name }) : t('vms.remove_confirm', { name });
  if (!window.confirm(msg)) return;
  try {
    const res = await api('/api/vms/' + id, { method: 'DELETE', body: { remove_disks: !!wipe, force: true } });
    if (res.exit_code !== 0) {
      toast(((res.output || '').trim() || t('vms.remove_fail')).slice(0, 300), true);
      return;
    }
    toast(wipe ? t('vms.wiped') : t('vms.removed'));
    closeModal();
    state.sel = { type: 'dc', id: '' };
    state.tab = 'vms';
    await loadAll();
    writeHash();
    render();
  } catch (e) {
    toast(e.message, true);
  }
}

// vmQGA 检测 / 安装 qemu-guest-agent。
async function vmQGA(id, action, osType) {
  const box = $('#qga-out');
  if (box) {
    box.classList.remove('hidden');
    box.textContent = action === 'install' ? t('qga.installing') : action === 'enable-rdp' ? t('qga.rdp_working') : t('action.loading');
  }
  try {
    const res = await api('/api/vms/' + id + '/qga', { method: 'POST', body: { action, os_type: osType || 'linux' } });
    if (action === 'enable-rdp') {
      const lines = [];
      if (res.output) lines.push((res.output || '').trim());
      if (res.hint) lines.push('', res.hint);
      if (box) box.textContent = lines.join('\n');
      toast(res.rdp_enabled ? t('qga.rdp_ok') : res.hint || t('qga.rdp_fail'), !res.rdp_enabled);
      setTimeout(async () => {
        try {
          await loadAll();
        } catch (e) {}
        render();
      }, 800);
      return;
    }
    if (action === 'osinfo') {
      const lines = [];
      if (res.os_info) lines.push(res.os_info);
      if (res.os_family) lines.push('family: ' + res.os_family);
      if (res.hint) lines.push('', res.hint);
      if (box) box.textContent = lines.join('\n') || '—';
      toast(res.os_info ? t('vms.os_detected') + ': ' + res.os_info : res.hint || t('vms.os_detect_fail'), !res.os_info);
      if (res.os_info) {
        setTimeout(async () => {
          try {
            await loadAll();
          } catch (e) {}
          render();
        }, 600);
      }
      return;
    }
    const lines = [
      t('qga.channel') + ': ' + (res.configured ? 'OK' : '—'),
      t('qga.running') + ': ' + (res.running ? 'OK' : '—'),
    ];
    if (res.output) lines.push('', (res.output || '').trim());
    if (res.hint) lines.push('', res.hint);
    if (box) box.textContent = lines.join('\n');
    if (action === 'install') {
      // 安装结果与 guest 内操作指引要停久一点（1 分钟），并保留在下方输出里
      const lines = [];
      if (res.output) lines.push((res.output || '').trim());
      if (res.hint) lines.push('', res.hint);
      if (box) box.textContent = lines.join('\n') || t('qga.install_done');
      const ok = res.exit_code === 0;
      toast(ok ? t('qga.install_done') : res.hint || t('qga.install_fail'), !ok, 60000);
      if (ok) {
        setTimeout(async () => {
          try {
            await loadAll();
          } catch (e) {}
          render();
        }, 1500);
      }
    } else {
      toast(res.running ? t('qga.running') : t('qga.not_running'));
    }
  } catch (e) {
    if (box) box.textContent = e.message;
    toast(e.message, true);
  }
}

// refreshAssets 让所有在线节点重新采集网络与存储清单。
async function refreshAssets() {
  const online = state.nodes.filter((n) => n.online);
  await Promise.all(
    online.map((n) => api('/api/nodes/' + n.id + '/inventory', { method: 'POST' }).catch(() => {}))
  );
  toast(t('assets.probing'));
  setTimeout(async () => {
    try {
      await loadAll();
    } catch (e) {}
    render();
  }, 2500);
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
      <button class="btn btn-primary" data-act="run-exec" data-id="${esc(id)}">${esc(t('nodes.exec'))}</button>`,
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

function openVMActions(id, name) {
  const vm = state.vms.find((x) => x.id === id) || {};
  const tpl = !!vm.template;
  if (tpl) {
    openModal({
      title: name,
      body: `<p class="small mt16"><span class="badge badge-paused">${esc(t('vms.template'))}</span> ${esc(t('vms.template_hint'))}</p>`,
      footer: `<button class="btn" data-act="close-modal">${esc(t('action.close'))}</button>`,
    });
    return;
  }
  openModal({
    title: name,
    body: `
      <div class="row">
        <button class="btn" data-act="vm-action" data-id="${esc(id)}" data-vm-action="start">${esc(t('vms.start'))}</button>
        <button class="btn" data-act="vm-action" data-id="${esc(id)}" data-vm-action="shutdown">${esc(t('vms.shutdown'))}</button>
        <button class="btn" data-act="vm-action" data-id="${esc(id)}" data-vm-action="reboot">${esc(t('vms.reboot'))}</button>
        <button class="btn" data-act="vm-action" data-id="${esc(id)}" data-vm-action="suspend">${esc(t('state.paused'))}</button>
        <button class="btn btn-danger" data-act="vm-action" data-id="${esc(id)}" data-vm-action="destroy">${esc(t('vms.forceoff'))}</button>
        <button class="btn btn-danger" data-act="vm-delete" data-id="${esc(id)}" data-name="${esc(name)}">${esc(t('vms.remove'))}</button>
      </div>
      <p class="small mute mt16">${esc(t('vms.force_confirm', { name }))}</p>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.close'))}</button>`,
  });
}

async function vmAction(id, action) {
  try {
    const res = await api('/api/vms/' + id + '/action', { method: 'POST', body: { action } });
    if (res.exit_code !== 0) toast((res.output || '').trim() || 'exit ' + res.exit_code, true);
    else toast(t('vms.action_ok'));
    setTimeout(async () => {
      try {
        await loadAll();
      } catch (e) {}
      render();
    }, 900);
  } catch (e) {
    toast(e.message, true);
  }
}

async function saveVMSettings(id) {
  const val = (sel) => {
    const el = $(sel);
    return el ? el.value.trim() : '';
  };
  const num = (sel) => {
    const n = parseInt(val(sel), 10);
    return isNaN(n) ? 0 : n;
  };
  try {
    await api('/api/vms/' + id, {
      method: 'PATCH',
      body: {
        ip: val('#vm-ip'),
        os: val('#vm-os'),
        ssh_user: val('#conn-ssh-user'),
        ssh_host: val('#conn-ssh-host'),
        ssh_port: num('#conn-ssh-port'),
        ssh_password: val('#conn-ssh-pass'),
        vnc_user: val('#conn-vnc-user'),
        vnc_host: val('#conn-vnc-host'),
        vnc_port: num('#conn-vnc-port'),
        vnc_password: val('#conn-vnc-pass'),
        spice_user: val('#conn-spice-user'),
        spice_host: val('#conn-spice-host'),
        spice_port: num('#conn-spice-port'),
        spice_password: val('#conn-spice-pass'),
        rdp_host: val('#conn-rdp-host'),
        rdp_port: num('#conn-rdp-port'),
        rdp_user: val('#conn-rdp-user'),
        rdp_password: val('#conn-rdp-pass'),
        rustdesk_host: val('#conn-rd-host'),
        rustdesk_port: num('#conn-rd-port'),
        rustdesk_password: val('#conn-rd-pass'),
        rustdesk_id: val('#conn-rd-id'),
      },
    });
    toast(t('conn.saved'));
    await loadAll();
    render();
  } catch (e) {
    toast(e.message, true);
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
        <td class="nowrap">${prepBadge(it.status)}${it.fixable ? ` <span class="small mute">${esc(t('prep.auto'))}</span>` : ''}</td>
        <td class="small">${esc(it.detail || '')}${
        it.hint && it.status !== 'ok' && it.status !== 'skip' ? `<div class="mute">→ ${esc(it.hint)}</div>` : ''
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
    <div class="table-wrap" style="max-height:320px;overflow:auto">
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
    ${rep.needs_reboot ? `<div class="small" style="margin-top:10px;color:var(--amber)">${esc(t('prep.reboot_hint'))}</div>` : ''}`;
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

function openNodeTerminal(id) {
  if (document.querySelector('.term-overlay')) return;
  const node = state.nodes.find((n) => n.id === id);
  terminalSession({
    title: (node ? node.name : id) + ' · shell',
    path: '/api/nodes/' + id + '/terminal',
    query: { cols: 100, rows: 30 },
  });
}

// startVMSSH 优先使用「连接设置」里保存的 SSH 账号密码直接连接，缺配置时才弹登录框。
function startVMSSH(vm) {
  if (!vm) return;
  const user = (vm.ssh_user || '').trim();
  if (!user && !vm.ssh_password && !(vm.ssh_host || '').trim()) {
    openVMSSH(vm.id, vm.name);
    return;
  }
  terminalSession({
    title: 'ssh · ' + (user || (vm.ssh_host || 'saved')) + ' @ ' + (vm.name || ''),
    path: '/api/vms/' + vm.id + '/terminal',
    init: { cols: 100, rows: 30 },
  });
}

function openVMSSH(vmId, vmName) {
  openModal({
    title: t('conn.ssh_login') + ' · ' + (vmName || ''),
    body: `
      <div class="field"><label>${esc(t('conn.username'))}</label><input type="text" id="ssh-user" placeholder="root" value="" autocomplete="off" /></div>
      <div class="field"><label>${esc(t('conn.password'))}</label><input type="password" id="ssh-pass" autocomplete="new-password" /></div>
      <div class="field"><label>${esc(t('conn.private_key'))}</label><textarea id="ssh-key" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"></textarea></div>
      <p class="hint">SSH 流量经节点代理转发，无需服务端直连虚拟机网络。</p>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="ssh-connect" data-id="${esc(vmId)}">${esc(t('conn.connect'))}</button>`,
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
  const vm = state.vms.find((v) => v.id === id);
  closeModal();
  terminalSession({
    title: 'ssh · ' + username + ' @ ' + (vm ? vm.name : ''),
    path: '/api/vms/' + id + '/terminal',
    init: { username, password, private_key: key, cols: 100, rows: 30 },
  });
}

/* ---------------- 设置：修改密码 ---------------- */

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

/* ---------------- 设置：版本更新 ---------------- */

// checkUpdate 立即检查一次新版本（下载与替换在服务端后台完成，升级成功后会自动重启）。
async function checkUpdate() {
  try {
    const r = await api('/api/update/check', { method: 'POST' });
    state.meta.update = r.update || {};
    state.meta.update_enabled = r.enabled !== false;
    renderContent();
    pollUpdate(0);
  } catch (e) {
    toast(e.message, true);
  }
}

// pollUpdate 轮询检查结果；服务端重启期间请求会短暂失败，失败时继续重试。
function pollUpdate(n) {
  if (n > 120) return;
  setTimeout(async () => {
    try {
      const r = await api('/api/update');
      state.meta.update = r.update || {};
      state.meta.update_enabled = r.enabled !== false;
      if (state.sel.type === 'settings') renderContent();
      if (r.update && r.update.updating) pollUpdate(n + 1);
    } catch (e) {
      pollUpdate(n + 1);
    }
  }, 1200);
}

// setUpdateMode 保存检查周期。
async function setUpdateMode(mode) {
  try {
    const r = await api('/api/update', { method: 'PATCH', body: { mode } });
    state.meta.update = r.update || {};
    state.meta.update_enabled = r.enabled !== false;
    toast(t('settings.update_mode_saved'));
    renderContent();
  } catch (e) {
    toast(e.message, true);
  }
}

/* ---------------- 设置：版本号弹窗（随时手动检查更新） ---------------- */

const RELEASES_URL = 'https://github.com/zhbmath/vmworks/releases';

// openVersionCheck 打开版本弹窗，并立即向 GitHub Releases 查询最新 tag。
async function openVersionCheck() {
  state.verCheck = { busy: true, available: false, latest: '', err: '', upgrading: false };
  renderVersionModal();
  await runVersionCheck(false);
}

// runVersionCheck 查询最新版本；upgrade=true 时发现新版本会下载替换并重启。
async function runVersionCheck(upgrade) {
  const vc = state.verCheck || {};
  vc.busy = true;
  vc.err = '';
  vc.upgrading = !!upgrade;
  state.verCheck = vc;
  renderVersionModal();
  try {
    const r = await api('/api/update/check', { method: 'POST', body: { upgrade: !!upgrade } });
    state.meta.update = r.update || {};
    state.meta.update_enabled = r.enabled !== false;
    pollVersionCheck(0);
  } catch (e) {
    vc.err = e.message;
    vc.busy = false;
    renderVersionModal();
  }
}

// pollVersionCheck 轮询检查结果（升级重启期间请求会短暂失败，继续重试）。
function pollVersionCheck(n) {
  const vc = state.verCheck;
  if (!vc || n > 90) return;
  setTimeout(async () => {
    try {
      const r = await api('/api/update');
      const up = r.update || {};
      state.meta.update = up;
      state.meta.update_enabled = r.enabled !== false;
      vc.latest = up.latest || vc.latest;
      vc.available = !!up.available;
      vc.busy = !!up.updating;
      if (up.last_error) vc.err = up.last_error;
      renderVersionModal();
      if (up.updating) pollVersionCheck(n + 1);
    } catch (e) {
      pollVersionCheck(n + 1);
    }
  }, 1200);
}

// renderVersionModal 渲染版本弹窗内容。
function renderVersionModal() {
  const vc = state.verCheck || {};
  const up = state.meta.update || {};
  const current = state.meta.version || up.current || '—';
  const latest = vc.latest || up.latest || '';
  let status = '';
  if (vc.busy) status = `<span class="mute">${esc(vc.upgrading ? t('settings.update_checking') : t('settings.version_checking'))}</span>`;
  else if (vc.err) status = `<span style="color:var(--red)">${esc(t('settings.version_failed').replace('{e}', vc.err))}</span>`;
  else if (vc.available) status = `<span style="color:var(--amber)">${esc(t('settings.version_new').replace('{v}', latest))}</span>`;
  else status = `<span style="color:var(--green)">${esc(t('settings.version_up_to_date'))}</span>`;

  const body = `
    <div class="proplist">
      <div class="prop"><div class="k">${esc(t('settings.update_current'))}</div><div class="v mono">${esc(current)}</div></div>
      <div class="prop"><div class="k">${esc(t('settings.update_latest'))}</div><div class="v mono">${esc(latest || '—')}</div></div>
      <div class="prop"><div class="k">${esc(t('settings.update_last_check'))}</div><div class="v small">${up.last_check_at ? fmtDate(up.last_check_at) : esc(t('settings.update_never'))}</div></div>
    </div>
    <div class="mt8">${status}</div>
    <div class="hint mt8">${esc(t('settings.version_source'))}
      <a href="${RELEASES_URL}" target="_blank" rel="noopener">${esc(RELEASES_URL)}</a>
    </div>`;

  let footer = `<a class="btn btn-sm" href="${RELEASES_URL}" target="_blank" rel="noopener">${esc(t('settings.version_open'))}</a>
    <div class="spacer"></div>
    <button class="btn btn-sm" data-act="version-recheck" ${vc.busy ? 'disabled' : ''}>${esc(t('settings.version_recheck'))}</button>`;
  if (vc.available && !vc.busy) {
    footer += `<button class="btn btn-primary btn-sm" data-act="version-upgrade">${esc(t('settings.version_upgrade'))}</button>`;
  }
  footer += `<button class="btn btn-sm" data-act="close-modal">${esc(t('action.close'))}</button>`;

  openModal({ title: t('settings.version_check_title'), body, footer });
}

/* ---------------- 自动刷新 ---------------- */

function startAutoRefresh() {
  stopAutoRefresh();
  state.timer = setInterval(async () => {
    if (document.hidden) return;
    if ($('#modal-root .modal-mask')) return;
    const ae = document.activeElement;
    if (ae && /^(INPUT|TEXTAREA|SELECT)$/.test(ae.tagName)) return;
    try {
      await loadAll();
    } catch (e) {
      return;
    }
    renderTree();
    renderTabs();
    renderDock();
    if (['summary', 'vms', 'nodes', 'tasks', 'storage', 'network'].indexOf(state.tab) >= 0 && state.sel.type !== 'settings') {
      renderContent();
    }
  }, 15000);
}

function stopAutoRefresh() {
  if (state.timer) clearInterval(state.timer);
  state.timer = null;
}

/* ---------------- 交互绑定 ---------------- */

document.addEventListener('click', async (ev) => {
  const target = ev.target.closest('[data-act]');
  if (!target) return;
  // 表格行内的按钮不应触发行的选中
  if (target.tagName === 'BUTTON' || target.tagName === 'A') {
    const row = target.closest('tr[data-act]');
    if (row) ev.stopPropagation();
  }
  const act = target.dataset.act;
  const id = target.dataset.id;
  const vm = state.vms.find((v) => v.id === id);

  switch (act) {
    case 'sel-dc':
      select('dc', '');
      break;
    case 'sel-node':
      select('node', id);
      break;
    case 'toggle-nodes': {
      const open = state.expanded['nodes:group'] !== false;
      state.expanded['nodes:group'] = !open;
      renderTree();
      break;
    }
    case 'sel-vm':
      select('vm', id);
      break;
    case 'sel-settings':
      select('settings', '');
      break;
    case 'sel-storage':
      select('storage', target.dataset.id || '', target.dataset.scope || 'dc');
      break;
    case 'sel-network':
      select('network', target.dataset.id || '', target.dataset.scope || 'dc');
      break;
    case 'sel-backup':
      select('backup', '');
      break;
    case 'toggle-pool': {
      const key = target.dataset.key || '';
      state.poolOpen = state.poolOpen || {};
      state.poolOpen[key] = !state.poolOpen[key];
      renderContent();
      break;
    }
    case 'sel-vm-name': {
      const nodeId = target.dataset.node;
      const name = target.dataset.name;
      const found = state.vms.find((v) => v.node_id === nodeId && v.name === name);
      if (found) select('vm', found.id);
      else toast(t('vms.not_found'), true);
      break;
    }
    case 'refresh-assets':
      refreshAssets();
      break;
    case 'create-vm':
      openCreateVM(id);
      break;
    case 'do-create-vm':
      doCreateVM();
      break;
    case 'vm-delete':
      openVMDelete(id, target.dataset.name || '');
      break;
    case 'do-vm-delete':
      removeVM(id, target.dataset.name || '', target.dataset.wipe === '1');
      break;
    case 'vm-qga':
      vmQGA(id, target.dataset.qgaAction, target.dataset.os);
      break;
    case 'toggle-node':
      ev.stopPropagation();
      toggleNode(id);
      break;
    case 'tab':
      setTab(target.dataset.tab);
      break;
    case 'tab-jump':
      setTab(target.dataset.tab);
      break;
    case 'dock-tab':
      state.dock = target.dataset.dock;
      renderDock();
      break;
    case 'dock-toggle':
      state.dockOpen = !state.dockOpen;
      renderDock();
      break;
    case 'lang':
      setLang(target.dataset.lang);
      buildShell();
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
      try {
        await loadAll();
      } catch (e) {
        toast(e.message, true);
      }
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
      select('dc', '');
      setTab('nodes');
      break;
    case 'node-terminal':
      openNodeTerminal(id);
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
        state.sel = { type: 'dc', id: '' };
        state.tab = 'nodes';
        await loadAll();
        writeHash();
        render();
      } catch (e) {
        toast(e.message, true);
      }
      break;
    }
    case 'vm-connect':
      select('vm', id);
      setTab('connections');
      break;
    case 'vm-terminal':
      startVMSSH(vm);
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
    case 'hw-disk-add':
      hwAddDisk();
      break;
    case 'hw-disk-ask':
      hwRemoveDisk(parseInt(target.dataset.idx, 10));
      break;
    case 'hw-disk-remove': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.disks[idx]) return;
      hwDraft.disks[idx].removed = true;
      hwDraft.disks[idx].deleteFiles = target.dataset.files === '1';
      hwDraft.dirty = true;
      closeModal();
      render();
      break;
    }
    case 'hw-disk-undo': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.disks[idx]) return;
      hwDraft.disks[idx].removed = false;
      hwDraft.disks[idx].deleteFiles = false;
      render();
      break;
    }
    case 'hw-disk-cancel': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.addDisks[idx]) return;
      hwDraft.addDisks.splice(idx, 1);
      render();
      break;
    }
    case 'hw-nic-add':
      hwAddNic();
      break;
    case 'hw-nic-remove': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.nics[idx]) return;
      const left = hwDraft.nics.filter((n) => !n.removed).length + hwDraft.addNics.length;
      if (left <= 1) {
        toast(t('hw.err_last_nic'), true);
        return;
      }
      if (!window.confirm(t('hw.nic_remove_confirm'))) return;
      hwDraft.nics[idx].removed = true;
      hwDraft.nicDirty = true;
      hwDraft.dirty = true;
      render();
      break;
    }
    case 'hw-nic-cancel': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.addNics[idx]) return;
      hwDraft.addNics.splice(idx, 1);
      render();
      break;
    }
    case 'hw-nic-undo': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.nics[idx]) return;
      hwDraft.nics[idx].removed = false;
      render();
      break;
    }
    case 'hw-hostdev-add':
      hwAddHostdev();
      break;
    case 'hw-hostdev-remove': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.hostdevs[idx]) return;
      if (!window.confirm(t('hw.hostdev_remove_confirm'))) return;
      hwDraft.hostdevs[idx].removed = true;
      hwDraft.hostdevDirty = true;
      hwDraft.dirty = true;
      render();
      break;
    }
    case 'hw-hostdev-cancel': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.addHostdevs[idx]) return;
      hwDraft.addHostdevs.splice(idx, 1);
      render();
      break;
    }
    case 'hw-hostdev-undo': {
      const idx = parseInt(target.dataset.idx, 10);
      if (!hwDraft || !hwDraft.hostdevs[idx]) return;
      hwDraft.hostdevs[idx].removed = false;
      render();
      break;
    }
    case 'hw-reset':
      hwResetDraft();
      break;
    case 'vm-hardware-save':
      saveVMHardware(id);
      break;
    case 'vm-save-settings':
      saveVMSettings(id);
      break;
    case 'change-password':
      changePassword();
      break;
    case 'update-check':
      checkUpdate();
      break;
    case 'version-check':
      openVersionCheck();
      break;
    case 'version-recheck':
      runVersionCheck(false);
      break;
    case 'version-upgrade':
      runVersionCheck(true);
      break;
    default:
      break;
  }
});

// 版本更新：切换检查周期（每天 / 每周 / 手动）
document.addEventListener('change', (ev) => {
  if (ev.target && ev.target.id === 'update-mode') setUpdateMode(ev.target.value);
});

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && $('#modal-root .modal-mask') && !document.querySelector('.term-overlay')) {
    closeModal();
  }
});

window.addEventListener('hashchange', () => {
  const route = parseHash();
  if (route.sel.type !== state.sel.type || route.sel.id !== state.sel.id || route.sel.scope !== state.sel.scope || route.tab !== state.tab) {
    state.sel = route.sel;
    state.tab = route.tab;
    render();
  }
});

document.addEventListener('DOMContentLoaded', () => {
  setLang(LANG);
  boot(false);
});
