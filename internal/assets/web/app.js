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
  users: [],
  // sidebarW 是左侧树宽度（可拖动，最大半屏），持久化在 localStorage
  sidebarW: 264,
  // sort 是节点树的排序方式：name=按名称，added=按加入时间（持久化在 localStorage）
  sort: 'name',
  // tableSorts 保存各内容区 / 底部列表的表头排序，自动刷新后沿用
  tableSorts: {},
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
  eye: '<svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M1.6 8S4 3.9 8 3.9 14.4 8 14.4 8 12 12.1 8 12.1 1.6 8 1.6 8Z"/><circle cx="8" cy="8" r="1.7"/></svg>',
  help: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><circle cx="8" cy="8" r="6"/><path d="M6.3 6.2a1.8 1.8 0 0 1 3.4.7c0 1.2-1.7 1.5-1.7 2.6"/><circle cx="8" cy="11.6" r=".6" fill="currentColor" stroke="none"/></svg>',
  info: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><circle cx="8" cy="8" r="6"/><path d="M8 7.2v4"/><circle cx="8" cy="4.9" r=".65" fill="currentColor" stroke="none"/></svg>',
  logout: '<svg class="ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M6.4 2.6H3.4a1 1 0 0 0-1 1v8.8a1 1 0 0 0 1 1h3"/><path d="M10.2 5.2 13 8l-2.8 2.8"/><path d="M13 8H6.2"/></svg>',
};

/* ---------------- 基础工具 ---------------- */

function esc(s) {
  if (s === null || s === undefined) return '';
  return String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

// passWrap 给密码框套一层容器并加「小眼睛」按钮，点击可切换明文 / 掩码。
function passWrap(inputHTML) {
  return `<span class="pass-wrap">${inputHTML}<button type="button" class="pass-eye" data-act="toggle-pass" title="${esc(
    t('action.show_password')
  )}" aria-label="${esc(t('action.show_password'))}">${ICON.eye}</button></span>`;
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

/* ---------------- 表头排序 ---------------- */

// tableSortValue 提取单元格的排序值；容量与时长换算成统一单位，避免 1 TB 排在 900 GB 前。
function tableSortValue(row, col) {
  const cell = row.cells[col];
  const text = (cell ? cell.textContent : '').replace(/\s+/g, ' ').trim();
  if (!text || text === '—') return { empty: true, text: '', num: NaN };
  let num = NaN;
  let m = text.match(/^(-?\d+(?:\.\d+)?)\s*(B|KB|MB|GB|TB|PB)$/i);
  if (m) {
    const units = { B: 1, KB: 1024, MB: 1024 ** 2, GB: 1024 ** 3, TB: 1024 ** 4, PB: 1024 ** 5 };
    num = Number(m[1]) * units[m[2].toUpperCase()];
  } else {
    m = text.match(/^(-?\d+(?:\.\d+)?)(s|m|h|d)$/i);
    if (m) num = Number(m[1]) * { s: 1, m: 60, h: 3600, d: 86400 }[m[2].toLowerCase()];
    else if (/^-?\d+(?:\.\d+)?$/.test(text)) num = Number(text);
  }
  return { empty: false, text, num };
}

// tableRowGroups 把存储池的展开详情行并入前一个主行，排序时详情不会脱离所属条目。
function tableRowGroups(tbody) {
  const groups = [];
  Array.from(tbody.children).forEach((row) => {
    if (row.tagName !== 'TR') return;
    const detail = groups.length && row.cells.length === 1 && row.cells[0].colSpan > 1;
    if (detail) groups[groups.length - 1].rows.push(row);
    else groups.push({ main: row, rows: [row] });
  });
  groups.forEach((g, i) => {
    g.index = i;
  });
  return groups;
}

function sortTable(table, col, dir) {
  const tbody = table.tBodies[0];
  if (!tbody) return;
  const groups = tableRowGroups(tbody);
  groups.forEach((g) => {
    g.value = tableSortValue(g.main, col);
  });
  groups.sort((a, b) => {
    if (a.value.empty || b.value.empty) {
      if (a.value.empty && b.value.empty) return a.index - b.index;
      return a.value.empty ? 1 : -1;
    }
    let cmp;
    if (!Number.isNaN(a.value.num) && !Number.isNaN(b.value.num)) cmp = a.value.num - b.value.num;
    else cmp = a.value.text.localeCompare(b.value.text, LANG === 'zh' ? 'zh-Hans-CN' : undefined, { numeric: true, sensitivity: 'base' });
    if (!cmp) return a.index - b.index;
    return dir === 'desc' ? -cmp : cmp;
  });
  groups.forEach((g) => g.rows.forEach((row) => tbody.appendChild(row)));
}

function updateTableSortIndicators(table) {
  const conf = state.tableSorts[table.dataset.sortKey] || {};
  Array.from(table.tHead ? table.tHead.rows[0].cells : []).forEach((th, i) => {
    th.classList.toggle('sort-asc', conf.col === i && conf.dir === 'asc');
    th.classList.toggle('sort-desc', conf.col === i && conf.dir === 'desc');
  });
}

// applyTableSorts 给当前区域的全部列表加表头排序，并恢复自动刷新前的选择。
function applyTableSorts(root, scope) {
  if (!root) return;
  $$('table.table', root).forEach((table, index) => {
    if (!table.tHead || !table.tBodies.length) return;
    const key = (scope || 'content') + ':' + state.sel.type + ':' + (state.sel.scope || '') + ':' + state.sel.id + ':' + state.tab + ':' + index;
    table.dataset.sortKey = key;
    Array.from(table.tHead.rows[0].cells).forEach((th) => {
      const label = th.textContent.trim();
      if (!label || label === t('ui.actions') || th.colSpan > 1) return;
      th.classList.add('sortable');
      th.title = t('ui.sort');
    });
    const conf = state.tableSorts[key];
    if (conf) sortTable(table, conf.col, conf.dir);
    updateTableSortIndicators(table);
  });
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
          ${passWrap('<input type="password" name="password" autocomplete="new-password" />')}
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
        <a class="brand" href="${RELEASES_URL}" target="_blank" rel="noopener noreferrer" title="${esc(t('ui.releases'))}"><img class="brand-logo" src="/logo.png" alt="vmworks" />vmworks ${ver ? `<span class="ver">${esc(ver)}</span>` : ''}</a>
        <div class="top-search">
          ${ICON.search}
          <input id="global-search" type="text" placeholder="${esc(t('ui.search_ph'))}" value="${esc(state.q)}" />
        </div>
        <div class="topbar-right">
          <div class="lang-switch">
            <button data-act="lang" data-lang="zh" class="${LANG === 'zh' ? 'active' : ''}">中文</button>
            <button data-act="lang" data-lang="en" class="${LANG === 'en' ? 'active' : ''}">EN</button>
          </div>
          <div class="usermenu" id="usermenu">
            <button class="user-chip usermenu-trigger" data-act="user-menu" aria-haspopup="menu" aria-expanded="false" title="${esc(t('ui.account'))}">
              <span class="avatar">${esc(String(u.username || 'a').slice(0, 1).toUpperCase())}</span><span class="usermenu-name">${esc(u.username || '')}</span>${ICON.caret}
            </button>
            <div class="usermenu-list" role="menu">
              <button class="usermenu-item" role="menuitem" data-act="sel-settings">${ICON.gear}<span>${esc(t('tree.settings'))}</span></button>
              <a class="usermenu-item" role="menuitem" href="${HELP_URL}" target="_blank" rel="noopener noreferrer">${ICON.help}<span>${esc(t('ui.help'))}</span></a>
              <button class="usermenu-item" role="menuitem" data-act="about">${ICON.info}<span>${esc(t('ui.about'))}</span></button>
              <div class="usermenu-sep"></div>
              <button class="usermenu-item usermenu-danger" role="menuitem" data-act="logout">${ICON.logout}<span>${esc(t('action.logout'))}</span></button>
            </div>
          </div>
        </div>
      </header>
      <div class="workspace" id="workspace" style="--sidebar-w:${state.sidebarW}px">
        <aside class="sidebar">
          <div class="sidebar-resizer" id="sidebar-resizer" title="${esc(t('ui.resize_sidebar'))}"></div>
          <div class="sidebar-head">${esc(t('tree.title'))}
            <select id="tree-sort" class="tree-sort" title="${esc(t('tree.sort'))}">
              <option value="name" ${state.sort === 'name' ? 'selected' : ''}>${esc(t('tree.sort_name'))}</option>
              <option value="added" ${state.sort === 'added' ? 'selected' : ''}>${esc(t('tree.sort_added'))}</option>
            </select>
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
  initSidebarResize();
}

// initSidebarResize 让左侧树可以拖动调整宽度（最大半屏），宽度记在浏览器本地。
function initSidebarResize() {
  const bar = $('#sidebar-resizer');
  const ws = $('#workspace');
  if (!bar || !ws) return;
  const apply = (w) => {
    state.sidebarW = w;
    ws.style.setProperty('--sidebar-w', w + 'px');
  };
  bar.addEventListener('pointerdown', (ev) => {
    ev.preventDefault();
    const startX = ev.clientX;
    const startW = state.sidebarW;
    bar.classList.add('dragging');
    const move = (e) => {
      const max = Math.max(180, Math.floor(window.innerWidth / 2));
      apply(Math.min(max, Math.max(180, startW + e.clientX - startX)));
    };
    const up = () => {
      document.removeEventListener('pointermove', move);
      document.removeEventListener('pointerup', up);
      bar.classList.remove('dragging');
      try {
        localStorage.setItem('vmworks.sidebar', String(state.sidebarW));
      } catch (e) {}
    };
    document.addEventListener('pointermove', move);
    document.addEventListener('pointerup', up);
  });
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
  try {
    const saved = localStorage.getItem('vmworks.sort');
    if (saved === 'added' || saved === 'name') state.sort = saved;
    const sw = parseInt(localStorage.getItem('vmworks.sidebar') || '', 10);
    if (sw >= 180) state.sidebarW = sw;
  } catch (e) {}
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
  loadUsers();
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
  const sortAdded = state.sort === 'added';
  const cmpName = (a, b) => String(a || '').localeCompare(String(b || ''), 'zh-Hans-CN');
  nodes.sort((a, b) => (sortAdded ? (a.created_at || 0) - (b.created_at || 0) || cmpName(a.name, b.name) : cmpName(a.name, b.name)));
  const vmOf = (id) => {
    const list = state.vms.filter((v) => v.node_id === id && (hit(v.name) || hit(v.ip)));
    list.sort((a, b) => (sortAdded ? (a.created_at || 0) - (b.created_at || 0) || cmpName(a.name, b.name) : cmpName(a.name, b.name)));
    return list;
  };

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
        ${platformBadge(n.hypervisor, true)}
        ${(n.gpus || []).map((g) => `<span class="badge badge-gpu" style="height:14px;padding:0 5px;font-size:9px;margin-left:4px">${esc(g)}</span>`).join('')}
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
    const shared =
      t2 === 'storage' && (state.sel.scope || 'dc') === 'dc'
        ? `<button class="btn btn-primary btn-sm" data-act="storage-shared-add" ${state.nodes.some((n) => n.online) ? '' : `disabled title="${esc(t('pool.shared_no_nodes'))}"`}>+ ${esc(t('pool.shared_add'))}</button>`
        : '';
    return `<button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>
      <button class="btn btn-sm" data-act="refresh-assets">${esc(t('assets.probe'))}</button>${shared}`;
  }
  if (t2 === 'backup') {
    return `<button class="btn btn-sm" data-act="refresh">${esc(t('action.refresh'))}</button>`;
  }
  if (t2 === 'node') {
    const n = state.nodes.find((x) => x.id === id) || {};
    const on = !!n.online;
    const pve = String(n.hypervisor || '').toLowerCase() === 'pve';
    return `<button class="btn btn-sm" data-act="node-terminal" data-id="${esc(id)}" ${on ? '' : 'disabled'}>${esc(t('nodes.terminal'))}</button>
      <button class="btn btn-primary btn-sm" data-act="create-vm" data-id="${esc(id)}" ${on && !pve ? '' : 'disabled'} title="${pve ? esc(t('vms.create_pve_hint')) : ''}">+ ${esc(t('vms.create'))}</button>
      <button class="btn btn-sm btn-danger" data-act="node-destroy-vm" data-id="${esc(id)}" ${on ? '' : 'disabled'}>${esc(t('vms.destroy_vm'))}</button>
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
    applyTableSorts(el, 'content');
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
                <th>${esc(t('nodes.name'))}</th><th>${esc(t('nodes.status'))}</th><th>${esc(t('nodes.agent_version'))}</th><th>${esc(t('nodes.platform'))}</th><th>${esc(t('nodes.host'))}</th>
                <th>${esc(t('nodes.address'))}</th><th>${esc(t('nodes.cpu'))}</th><th>${esc(t('nodes.memory'))}</th>
                <th>${esc(t('nodes.disk'))}</th><th>${esc(t('nodes.vms'))}</th><th>${esc(t('nodes.last_seen'))}</th><th>${esc(t('ui.actions'))}</th>
              </tr></thead><tbody>
              ${state.nodes
                .map(
                  (n) => `<tr class="clickable" data-act="sel-node" data-id="${esc(n.id)}">
                  <td><strong>${esc(n.name)}</strong>${n.mode === 'listen' ? ` <span class="small mute">(${esc(t('nodes.mode_listen'))})</span>` : ''}</td>
                  <td>${nodeStatusBadge(n)}</td>
                  <td class="small mono nowrap">${nodeAgentVersionCell(n)}</td>
                  <td>${platformBadge(n.hypervisor)}</td>
                  <td class="mono small">${esc(n.hostname || '—')}</td>
                  <td class="mono small">${esc(n.address || '—')}</td>
                  <td class="small">${n.cpu || '—'}</td>
                  <td class="small">${fmtMem(n.mem_mb)}</td>
                  <td class="small">${fmtGB(n.disk_free_gb)}</td>
                  <td class="small">${n.vm_count || 0}${n.vms_running ? ` <span class="mute">(${n.vms_running} ${esc(t('state.running'))})</span>` : ''}</td>
                  <td class="small mute">${esc(n.last_seen ? fmtAgo(n.last_seen) : '—')}</td>
                  <td class="nowrap"><button class="btn btn-sm btn-danger" data-act="node-delete" data-id="${esc(n.id)}" data-name="${esc(n.name || '')}">${esc(t('action.delete'))}</button></td>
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
      <th>${esc(t('vms.os'))}</th><th>${esc(t('vms.owner'))}</th><th>${esc(t('vms.qga_version'))}</th>
      <th style="width:250px">${esc(t('vms.actions'))}</th>
    </tr></thead><tbody>
    ${list
      .map((v) => {
        const running = String(v.state || '').toLowerCase() === 'running';
        return `<tr class="clickable" data-act="sel-vm" data-id="${esc(v.id)}">
          <td><strong>${esc(v.name)}</strong>${v.template ? ` <span class="badge badge-paused">${esc(t('vms.template'))}</span>` : ''}${v.ext_id ? ` <span class="small mute mono">#${esc(v.ext_id)}</span>` : ''}</td>
          <td>${vmStateBadge(v.state)}</td>
          <td class="small"><span class="mono">${esc(v.node_name || '')}</span>${pveTag(v.node_id)}
            ${v.node_online ? '' : `<span class="small mute">(${esc(t('status.offline'))})</span>`}</td>
          <td class="small">${v.vcpus || '—'}</td>
          <td class="small">${fmtMem(v.memory_mb)}</td>
          <td class="mono small">${esc(v.ip || '—')}</td>
          <td class="small">${esc(v.os || '—')}</td>
          <td class="small">${
            v.owner
              ? `<span class="badge badge-running">${esc(t('vms.owner_assigned'))}</span> <span class="mono">${esc(v.owner)}</span>`
              : `<span class="mute">${esc(t('vms.owner_none'))}</span>`
          }</td>
          <td class="small mono">${esc(v.qga_version || '—')}</td>
          <td class="actions" data-stop="1">
            <button class="btn btn-sm" data-act="vm-connect" data-id="${esc(v.id)}" ${v.template ? 'disabled' : ''}>${esc(t('vms.connect'))}</button>
            <button class="btn btn-sm" data-act="vm-terminal" data-id="${esc(v.id)}" ${(v.ip || v.ssh_host) && !v.template ? '' : 'disabled'} title="${esc(t('vms.terminal_hint'))}">${esc(t('vms.terminal'))}</button>
            ${
              v.template
                ? `<button class="btn btn-sm" disabled title="${esc(t('vms.template_hint'))}">${esc(t('vms.template'))}</button>`
                : `<button class="btn btn-sm" data-act="vm-action" data-id="${esc(v.id)}" data-vm-action="start" ${running ? 'disabled' : ''}>${esc(t('vms.start'))}</button>
                   <button class="btn btn-sm" data-act="vm-action" data-id="${esc(v.id)}" data-vm-action="shutdown" ${running ? '' : 'disabled'}>${esc(t('vms.shutdown'))}</button>`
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
  lvm: 'pool.type_lvm',
  lvmthin: 'pool.type_lvm',
  netfs: 'pool.type_nfs',
  nfs: 'pool.type_nfs',
  fs: 'pool.type_fs',
  iscsi: 'pool.type_iscsi',
  scsi: 'pool.type_fc',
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

// openStorageModal 新建存储池（参考 virt-manager 的「创建存储池」：名称 / 类型 / 目标路径）。
function openStorageModal(nodeId) {
  openModal({
    title: t('pool.add'),
    body: `
      <div class="field"><label>${esc(t('pool.name'))}</label><input type="text" id="pool-name" placeholder="pool" autocomplete="off" /></div>
      <div class="field"><label>${esc(t('pool.type'))}</label>
        <select id="pool-type">
          <option value="dir">${esc(t('pool.type_dir'))}</option>
          <option value="logical">${esc(t('pool.type_logical'))}</option>
        </select>
      </div>
      <div class="field"><label>${esc(t('pool.target'))}</label><input type="text" id="pool-target" class="mono" placeholder="/var/lib/libvirt/images/pool" autocomplete="off" /></div>
      <p class="hint">${esc(t('pool.add_hint'))}</p>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="storage-save" data-id="${esc(nodeId)}">${esc(t('action.save'))}</button>`,
  });
  const el = $('#pool-name');
  if (el) el.focus();
}

// openSharedStorageModal 在数据中心为一个或多个节点配置同一种共享存储。
function openSharedStorageModal() {
  const nodes = state.nodes.filter((n) => n.online);
  if (!nodes.length) {
    toast(t('pool.shared_no_nodes'), true);
    return;
  }
  openModal({
    title: t('pool.shared_add'),
    wide: true,
    body: `
      <div class="field"><label>${esc(t('pool.name'))}</label><input type="text" id="shared-name" placeholder="shared01" autocomplete="off" /></div>
      <div class="field"><label>${esc(t('pool.type'))}</label>
        <select id="shared-type">
          <option value="nfs">NFS</option>
          <option value="iscsi">iSCSI</option>
          <option value="fc">${esc(t('pool.type_fc'))}</option>
        </select>
      </div>
      <div class="field"><label>${esc(t('pool.shared_nodes'))}</label>
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:7px">
          ${nodes
            .map(
              (n) => `<label style="display:flex;align-items:center;gap:6px;margin:0"><input type="checkbox" class="shared-node" value="${esc(
                n.id
              )}" data-platform="${esc(n.hypervisor || '')}" /><span>${esc(n.name)} · ${esc(n.hypervisor || '—')}</span></label>`
            )
            .join('')}
        </div>
      </div>
      <p class="hint" id="shared-type-hint"></p>
      <div id="shared-nfs-fields">
        <div class="field"><label>${esc(t('pool.shared_server'))}</label><input type="text" id="shared-nfs-host" class="mono" placeholder="10.0.0.8" autocomplete="off" /></div>
        <div class="field"><label>${esc(t('pool.shared_export'))}</label><input type="text" id="shared-nfs-path" class="mono" placeholder="/export/vms" autocomplete="off" /></div>
        <div class="field"><label>${esc(t('pool.shared_mount'))}</label><input type="text" id="shared-nfs-target" class="mono" value="/mnt/pve/shared01" autocomplete="off" /></div>
      </div>
      <div id="shared-iscsi-fields" class="hidden">
        <div class="field"><label>${esc(t('pool.shared_portal'))}</label><input type="text" id="shared-iscsi-host" class="mono" placeholder="10.0.0.9:3260" autocomplete="off" /></div>
        <div class="field"><label>${esc(t('pool.shared_iqn'))}</label><input type="text" id="shared-iscsi-iqn" class="mono" placeholder="iqn.2026-01.example:shared01" autocomplete="off" /></div>
        <div class="field"><label>${esc(t('pool.shared_device_path'))}</label><input type="text" id="shared-iscsi-target" class="mono" value="/dev/disk/by-path" autocomplete="off" /></div>
      </div>
      <div id="shared-fc-libvirt-fields" class="hidden">
        <div class="field"><label>${esc(t('pool.shared_wwnn'))}</label><input type="text" id="shared-fc-wwnn" class="mono" placeholder="20000024ff123456" autocomplete="off" /></div>
        <div class="field"><label>${esc(t('pool.shared_wwpn'))}</label><input type="text" id="shared-fc-wwpn" class="mono" placeholder="21000024ff123456" autocomplete="off" /></div>
        <div class="field"><label>${esc(t('pool.shared_device_path'))}</label><input type="text" id="shared-fc-target" class="mono" value="/dev/disk/by-path" autocomplete="off" /></div>
      </div>
      <div id="shared-fc-pve-fields" class="hidden">
        <div class="field"><label>${esc(t('pool.shared_vg'))}</label><input type="text" id="shared-fc-vg" class="mono" placeholder="vg_fc" autocomplete="off" /></div>
      </div>
      <pre id="shared-result" class="hidden" style="white-space:pre-wrap;max-height:180px;overflow:auto"></pre>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="storage-shared-save">${esc(t('action.save'))}</button>`,
  });
  updateSharedStorageFields();
  const el = $('#shared-name');
  if (el) el.focus();
}

// updateSharedStorageFields 只展示当前类型、当前所选平台需要的参数。
function updateSharedStorageFields() {
  const typeEl = $('#shared-type');
  if (!typeEl) return;
  const type = typeEl.value;
  const selected = $$('.shared-node:checked');
  const hasLibvirt = !selected.length || selected.some((el) => el.dataset.platform !== 'pve');
  const hasPVE = !selected.length || selected.some((el) => el.dataset.platform === 'pve');
  const show = (id, visible) => {
    const el = $('#' + id);
    if (el) el.classList.toggle('hidden', !visible);
  };
  show('shared-nfs-fields', type === 'nfs');
  show('shared-iscsi-fields', type === 'iscsi');
  show('shared-fc-libvirt-fields', type === 'fc' && hasLibvirt);
  show('shared-fc-pve-fields', type === 'fc' && hasPVE);
  const hint = $('#shared-type-hint');
  if (hint) hint.textContent = t('pool.shared_' + type + '_hint');
}

// saveSharedStorage 逐节点下发，部分失败时保留失败节点，避免重试重复创建成功项。
async function saveSharedStorage() {
  const val = (id) => {
    const el = $('#' + id);
    return el ? el.value.trim() : '';
  };
  const name = val('shared-name');
  const type = val('shared-type') || 'nfs';
  const selected = $$('.shared-node:checked');
  if (!name || !selected.length) {
    toast(t('pool.shared_required'), true);
    return;
  }
  const body = { name, type, target: '' };
  if (type === 'nfs') {
    body.source_host = val('shared-nfs-host');
    body.source_path = val('shared-nfs-path');
    body.target = val('shared-nfs-target') || '/mnt/pve/' + name;
    if (!body.source_host || !body.source_path) {
      toast(t('pool.shared_required'), true);
      return;
    }
  } else if (type === 'iscsi') {
    body.source_host = val('shared-iscsi-host');
    body.source_device = val('shared-iscsi-iqn');
    body.target = val('shared-iscsi-target') || '/dev/disk/by-path';
    if (!body.source_host || !body.source_device) {
      toast(t('pool.shared_required'), true);
      return;
    }
  } else {
    body.adapter_wwnn = val('shared-fc-wwnn');
    body.adapter_wwpn = val('shared-fc-wwpn');
    body.source_name = val('shared-fc-vg');
    body.target = val('shared-fc-target') || '/dev/disk/by-path';
    const needLibvirt = selected.some((el) => el.dataset.platform !== 'pve');
    const needPVE = selected.some((el) => el.dataset.platform === 'pve');
    if ((needLibvirt && (!body.adapter_wwnn || !body.adapter_wwpn)) || (needPVE && !body.source_name)) {
      toast(t('pool.shared_required'), true);
      return;
    }
  }
  const btn = $('[data-act="storage-shared-save"]');
  if (btn) btn.disabled = true;
  const failures = [];
  const succeeded = [];
  for (const el of selected) {
    const node = state.nodes.find((n) => n.id === el.value) || {};
    try {
      const r = await api('/api/nodes/' + el.value + '/storage', { method: 'POST', body });
      if (r.exit_code !== 0) failures.push((node.name || el.value) + ': ' + ((r.output || '').trim() || 'exit ' + r.exit_code));
      else succeeded.push(el.value);
    } catch (e) {
      failures.push((node.name || el.value) + ': ' + e.message);
    }
  }
  if (btn) btn.disabled = false;
  if (!failures.length) {
    closeModal();
    toast(t('pool.shared_added'));
  } else {
    $$('.shared-node').forEach((el) => {
      if (succeeded.includes(el.value)) {
        el.checked = false;
        el.disabled = true;
      }
    });
    updateSharedStorageFields();
    const result = $('#shared-result');
    if (result) {
      result.classList.remove('hidden');
      result.textContent = failures.join('\n');
    }
    toast(t('pool.shared_partial'), true, 8000);
  }
  setTimeout(async () => {
    try {
      await loadAll();
    } catch (e) {}
    render();
  }, 1200);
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
          ${scope === 'node' ? `<button class="btn btn-sm btn-primary" data-act="storage-add" data-id="${esc(g.node_id)}" ${g.online ? '' : `disabled title="${esc(t('pool.offline_hint'))}"`}>+ ${esc(t('pool.add'))}</button>` : ''}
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
    [t('nodes.gpu'), ((data.gpus || n.gpus || []).length ? (data.gpus || n.gpus || []).map((g) => esc(g)).join(' / ') : esc(t('nodes.gpu_none')))],
    [t('vms.title'), String(vms.length)],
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

// saveVMHardware 保存硬件页的 vCPU / 内存 / 磁盘路径；虚机需彻底关机，重新开机后生效。
async function saveVMHardware(id) {
  const val = (elId) => {
    const el = document.getElementById(elId);
    return el ? el.value.trim() : '';
  };
  const disks = [];
  document.querySelectorAll('[id^="hw-disk-"]').forEach((el) => disks.push(el.value.trim()));
  const body = {
    vcpus: parseInt(val('hw-vcpus'), 10) || 0,
    memory_mb: parseInt(val('hw-mem'), 10) || 0,
    disks,
  };
  try {
    const r = await api('/api/vms/' + id + '/hardware', { method: 'POST', body });
    if (r.exit_code !== 0) {
      toast((r.output || '').trim() || 'exit ' + r.exit_code, true);
      return;
    }
    toast(t('vms.hw_saved'));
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

// vmHostdevsOf 读取虚机最新的直通设备列表（取服务端详情，失败时回落到本地缓存）。
async function vmHostdevsOf(id) {
  try {
    const data = await api('/api/vms/' + id);
    return (data.vm && data.vm.hostdevs) || [];
  } catch (e) {
    const vm = state.vms.find((v) => v.id === id) || {};
    return vm.hostdevs || [];
  }
}

// saveVMHostdevs 用给定列表整体替换虚机的直通设备；空列表表示不再直通任何设备。
async function saveVMHostdevs(id, list) {
  const body = {
    hostdevs: (list || []).map((h) => ({
      type: h.type || 'pci',
      address: h.address || '',
      vendor_id: h.vendor_id || '',
      device_id: h.device_id || '',
    })),
  };
  try {
    const r = await api('/api/vms/' + id + '/hardware', { method: 'POST', body });
    if (r.exit_code !== 0) {
      toast((r.output || '').trim() || 'exit ' + r.exit_code, true);
      return;
    }
    toast((r.output || '').trim() || t('vms.hw_saved'));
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

// saveVMGraphics 切换虚机图形接口类型（VNC / SPICE），关机后保存，重新开机生效。
async function saveVMGraphics(id, type) {
  try {
    const r = await api('/api/vms/' + id + '/hardware', { method: 'POST', body: { graphics: { type } } });
    if (r.exit_code !== 0) {
      toast((r.output || '').trim() || 'exit ' + r.exit_code, true);
      return;
    }
    toast((r.output || '').trim() || t('vms.hw_saved'));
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

// hwUsedHostdevs 汇总全部虚机已占用的直通设备（PCI 地址或 vendor:device），用于过滤可用列表。
function hwUsedHostdevs() {
  const used = new Set();
  state.vms.forEach((v) => {
    (v.hostdevs || []).forEach((h) => {
      if (h.address) used.add(String(h.address).toLowerCase());
      if (h.vendor_id && h.device_id) used.add((h.vendor_id + ':' + h.device_id).toLowerCase());
    });
  });
  return used;
}

// hwSortDevices 把显示类设备（显卡）排在前面，其余按 PCI 地址排序。
function hwSortDevices(list) {
  const display = new Set(['0300', '0301', '0302', '0380']);
  return list.slice().sort((a, b) => {
    const da = display.has(String(a.class || '').toLowerCase()) ? 0 : 1;
    const db = display.has(String(b.class || '').toLowerCase()) ? 0 : 1;
    return da - db || String(a.address || '').localeCompare(String(b.address || ''));
  });
}

// openAddHardware 打开「添加硬件」弹窗：直通设备（PCI / 显卡）、USB 设备、图形接口。
function openAddHardware(id) {
  const vm = state.vms.find((v) => v.id === id) || {};
  const assets = nodeAssets(vm.node_id);
  const used = hwUsedHostdevs();
  const pciList = hwSortDevices(assets.pci).filter((d) => d.address && !used.has(String(d.address).toLowerCase()));
  const usbList = (assets.usb || []).filter(
    (d) => d.vendor_id && d.device_id && !used.has(((d.vendor_id || '') + ':' + (d.device_id || '')).toLowerCase())
  );
  const pciOpts = pciList
    .map((d) => {
      const vid = [d.vendor_id, d.device_id].filter(Boolean).join(':');
      const label = [d.address, d.name || d.class_name || '', vid].filter(Boolean).join(' · ');
      return `<option value="${esc(d.address)}">${esc(label)}</option>`;
    })
    .join('');
  const usbOpts = usbList
    .map((d) => {
      const vid = d.vendor_id + ':' + d.device_id;
      return `<option value="${esc(vid)}">${esc([vid, d.name || ''].filter(Boolean).join(' · '))}</option>`;
    })
    .join('');
  openModal({
    title: t('vms.add_hardware'),
    body: `
      <div class="field">
        <label>${esc(t('vms.hw_kind'))}</label>
        <select id="hw-kind">
          <option value="pci">${esc(t('vms.hw_kind_pci'))}</option>
          <option value="usb">${esc(t('vms.hw_kind_usb'))}</option>
          <option value="graphics">${esc(t('vms.hw_kind_graphics'))}</option>
        </select>
      </div>
      <div class="field" id="hw-kind-pci">
        <label>${esc(t('vms.hw_pci_dev'))}</label>
        ${pciOpts ? `<select id="hw-pci-dev">${pciOpts}</select>` : `<p class="hint">${esc(t('vms.hw_pci_empty'))}</p>`}
        <input type="text" id="hw-hostdev-addr" placeholder="${esc(t('vms.hw_pci_manual'))}" autocomplete="off" />
        <p class="hint">${esc(t('vms.hw_pci_hint'))}</p>
      </div>
      <div class="field hidden" id="hw-kind-usb">
        <label>${esc(t('vms.hw_usb_dev'))}</label>
        ${usbOpts ? `<select id="hw-usb-dev">${usbOpts}</select>` : `<p class="hint">${esc(t('vms.hw_usb_empty'))}</p>`}
      </div>
      <div class="field hidden" id="hw-kind-graphics">
        <label>${esc(t('vms.hw_graphics_type'))}</label>
        <select id="hw-graphics-type">
          <option value="vnc">VNC</option>
          <option value="spice">SPICE</option>
        </select>
      </div>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="vm-hw-add-ok" data-id="${esc(id)}">${esc(t('action.add'))}</button>`,
  });
  const kind = $('#hw-kind');
  if (kind) {
    kind.addEventListener('change', () => {
      ['pci', 'usb', 'graphics'].forEach((k) => {
        const el = $('#hw-kind-' + k);
        if (el) el.classList.toggle('hidden', k !== kind.value);
      });
    });
  }
}

// submitAddHardware 按弹窗里选中的类型提交：直通设备 / USB 直通 / 图形接口。
async function submitAddHardware(id) {
  const kindEl = $('#hw-kind');
  const kind = kindEl ? kindEl.value : 'pci';
  if (kind === 'graphics') {
    const typeEl = $('#hw-graphics-type');
    const type = typeEl ? typeEl.value : 'vnc';
    closeModal();
    await saveVMGraphics(id, type);
    return;
  }
  if (kind === 'usb') {
    const sel = $('#hw-usb-dev');
    const val = sel ? sel.value : '';
    if (!val) {
      toast(t('vms.hw_usb_empty'), true);
      return;
    }
    const parts = val.split(':');
    const list = await vmHostdevsOf(id);
    closeModal();
    await saveVMHostdevs(id, list.concat([{ type: 'usb', address: '', vendor_id: parts[0], device_id: parts[1] }]));
    return;
  }
  const addrEl = $('#hw-hostdev-addr');
  const typed = addrEl ? addrEl.value.trim() : '';
  const sel = $('#hw-pci-dev');
  const addr = typed || (sel ? sel.value : '');
  if (!addr) {
    toast(t('vms.hostdev_addr_required'), true);
    return;
  }
  const list = await vmHostdevsOf(id);
  closeModal();
  await saveVMHostdevs(id, list.concat([{ type: 'pci', address: addr, vendor_id: '', device_id: '' }]));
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
  // 只读角色（viewer）不显示可编辑控件
  const canWrite = !state.user || state.user.role !== 'viewer';

  if (state.tab === 'storage') return vmStorageView(vm.id || id);
  if (state.tab === 'network') return vmNetworkView(vm.id || id);

  if (state.tab === 'hardware') {
    const disks = vm.disks || [];
    const tpl = !!vm.template;
    const running = String(vm.state || '').toLowerCase() === 'running';
    const canEdit = !tpl && canWrite;
    const online = data.node_online !== false;
    const input = (id, val, unit, w) =>
      `<input class="input input-sm mono" id="${id}" type="number" min="1" style="width:${w || 110}px" value="${esc(String(val || ''))}" ${canEdit ? '' : 'disabled'}>${
        unit ? ` <span class="mute small">${unit}</span>` : ''
      }`;
    const rows = [
      [t('vms.vcpus'), canEdit ? input('hw-vcpus', vm.vcpus) : vm.vcpus || '—'],
      [t('vms.memory'), canEdit ? input('hw-mem', vm.memory_mb, 'MB', 130) : fmtMem(vm.memory_mb)],
      ['VNC', vm.vnc_port ? `<span class="mono">127.0.0.1:${vm.vnc_port}</span>` : '—'],
      ['UUID', `<span class="mono small">${esc(vm.uuid || '—')}</span>`],
      ...(vm.ext_id ? [[t('vms.ext_id'), `<span class="mono">${esc(vm.ext_id)}</span>`]] : []),
      [t('vms.platform'), platformBadge(node.hypervisor)],
      ['OS', esc(vm.os || '—')],
      [t('vms.autostart'), vm.autostart ? 'yes' : 'no'],
      [t('vms.node'), `<span class="mono">${esc(node.name || vm.node_name || '—')}</span>`],
      [t('vms.qga'), qgaBadge(vm.qga, vm.qga_running)],
    ];
    // 磁盘：每个磁盘单独一行「磁盘 N | 路径」，可编辑
    const diskRows = disks.length
      ? disks
          .map(
            (d, i) => `<div class="prop"><div class="k">${esc(t('vms.disk'))} ${i + 1}</div><div class="v">${
              canEdit
                ? `<input class="input input-sm mono" id="hw-disk-${i}" style="width:100%;max-width:520px" value="${esc(d)}">`
                : `<span class="mono small">${esc(d)}</span>`
            }</div></div>`
          )
          .join('')
      : `<div class="panel-body"><p class="hint">${esc(t('vms.no_disks'))}</p></div>`;
    // 直通显卡：每块设备一行「直通显卡 N | PCI · 型号 · vendor:device · 驱动」
    const hostdevs = vm.hostdevs || [];
    const hdRows = hostdevs.length
      ? hostdevs
          .map((h, i) => {
            const vid = [h.vendor_id, h.device_id].filter(Boolean).join(':');
            const parts = [
              h.address ? `<span class="mono small">${esc(h.address)}</span>` : '',
              h.name ? `<span>${esc(h.name)}</span>` : '',
              vid ? `<span class="mono small">${esc(vid)}</span>` : '',
              h.driver ? `<span class="mute small">${esc(h.driver)}</span>` : '',
            ].filter(Boolean);
            const text = [h.address, h.name, vid, h.driver].filter(Boolean).join(' · ');
            return `<div class="prop"><div class="k">${esc(t('vms.gpu'))} ${i + 1}</div>
              <div class="v hw-hd"><span class="hw-hd-text" title="${esc(text)}">${parts.join(' · ')}</span>${
                canEdit
                  ? `<button class="btn btn-sm btn-danger" data-act="vm-hostdev-del" data-id="${esc(vm.id || id)}" data-idx="${i}">${esc(t('action.delete'))}</button>`
                  : ''
              }</div></div>`;
          })
          .join('')
      : `<div class="panel-body"><p class="hint">${esc(t('vms.hostdev_none'))}</p></div>`;
    return `
      <div class="pane">
        <div class="panel"><div class="panel-head">${esc(t('tab.hardware'))}
          <div class="spacer"></div>
          ${
            canEdit
              ? `<button class="btn btn-sm btn-primary" data-act="vm-hostdev-add" data-id="${esc(vm.id || id)}">+ ${esc(t('vms.add_hardware'))}</button>`
              : ''
          }
        </div>
          <div class="proplist">${rows.map(([k, v]) => `<div class="prop"><div class="k">${esc(k)}</div><div class="v">${v}</div></div>`).join('')}</div>
          ${disks.length ? `<div class="proplist">${diskRows}</div>` : diskRows}
          ${hostdevs.length ? `<div class="proplist" style="border-top:1px solid var(--border)">${hdRows}</div>` : hdRows}
          ${
            canEdit
              ? `<div class="panel-body">
            <div class="row tight">
              <button class="btn btn-sm btn-primary" data-act="vm-hardware-save" data-id="${esc(vm.id || id)}" ${running ? 'disabled' : ''}>${esc(t('vms.hw_save'))}</button>
            </div>
            <p class="hint mt8">${esc(running ? t('vms.hw_need_off') : t('vms.hw_hint'))}</p>
          </div>`
              : ''
          }
        </div>
        <div class="panel"><div class="panel-head">${esc(t('qga.title'))}</div>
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
      `<label><span>${esc(t('conn.field_password'))}</span>${passWrap(
        `<input type="password" name="${fname}" id="${id}" value="${esc(val || '')}" placeholder="${esc(t('conn.pass_ph'))}" autocomplete="new-password" />`
      )}</label>`;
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
            ${row('RDP',
              addr('rdp_host', 'conn-rdp-host', vm.rdp_host) +
                port('rdp_port', 'conn-rdp-port', vm.rdp_port || '', '3389') +
                user('rdp_user', 'conn-rdp-user', vm.rdp_user, 'Administrator') +
                pass('rdp_password', 'conn-rdp-pass', vm.rdp_password))}
            ${row('SPICE',
              addr('spice_host', 'conn-spice-host', vm.spice_host) +
                port('spice_port', 'conn-spice-port', vm.spice_port || '', '5930') +
                user('spice_user', 'conn-spice-user', vm.spice_user, '—') +
                pass('spice_password', 'conn-spice-pass', vm.spice_password))}
            ${row('RUSTDESK',
              addr('rustdesk_host', 'conn-rd-host', vm.rustdesk_host) +
                port('rustdesk_port', 'conn-rd-port', vm.rustdesk_port || '', '21118') +
                user('rustdesk_id', 'conn-rd-id', vm.rustdesk_id, '123456789') +
                pass('rustdesk_password', 'conn-rd-pass', vm.rustdesk_password))}
          </div>
          <div class="row tight" style="margin-top:14px;align-items:flex-end;gap:12px">
            <div class="field" style="width:200px;margin:0"><label>${esc(t('conn.field_ip'))}</label><input type="text" id="vm-ip" value="${esc(vm.ip || '')}" placeholder="192.168.122.10" /></div>
            <div class="field" style="width:220px;margin:0"><label>${esc(t('conn.field_os'))}</label><input type="text" id="vm-os" value="${esc(vm.os || '')}" placeholder="ubuntu 22.04" /></div>
            <div class="field" style="width:180px;margin:0"><label>${esc(t('vms.owner'))}</label><input type="text" id="vm-owner" value="${esc(vm.owner || '')}" placeholder="${esc(t('vms.owner_ph'))}" /></div>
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
    [t('vms.name'), `<span class="mono">${esc((vm.name || '—') + '.' + (node.name || vm.node_name || '—'))}</span>`],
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
            <button class="btn btn-sm" data-act="vm-terminal" data-id="${esc(vm.id)}" ${!tpl && (vm.ip || vm.ssh_host) && canWrite ? '' : 'disabled'}>${esc(t('vms.terminal'))}</button>
            <button class="btn btn-sm" data-act="tab-jump" data-tab="connections" ${tpl ? 'disabled' : ''}>${esc(t('vms.connect'))}</button>
            <button class="btn btn-sm" data-act="vm-action" data-id="${esc(vm.id)}" data-vm-action="start" ${tpl || !canWrite ? 'disabled' : ''}>${esc(t('vms.start'))}</button>
            <button class="btn btn-sm" data-act="vm-action" data-id="${esc(vm.id)}" data-vm-action="shutdown" ${tpl || !canWrite ? 'disabled' : ''}>${esc(t('vms.shutdown'))}</button>
            <button class="btn btn-sm btn-danger" data-act="vm-delete" data-id="${esc(vm.id)}" data-name="${esc(vm.name || '')}" ${online && !tpl && canWrite ? '' : 'disabled'}>${esc(t('vms.remove'))}</button>
          </div>
        </div>
      </div>
      <div class="panel">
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
      // 未配置时若服务端给了 hint（例如 PVE 控制台的 SSH 隧道命令），直接显示该提示；
      // 卡片结构与已配置时完全一致，不新增控件。
      const val = p.enabled ? p.uri || p.command || '' : p.hint || t('conn.hint_unconfigured');
      // 复制 / 下载配置文件两个按钮始终显示，未配置时置灰不可点（避免卡片按钮忽隐忽现）
      const copyable = p.enabled || !!p.hint;
      const unconfiguredTitle = p.enabled ? '' : esc(t('conn.not_configured'));
      return `<div class="proto">
        <div class="proto-head"><span class="proto-name">${esc(p.name)}</span>
          ${p.enabled ? '<span class="badge badge-online">OK</span>' : `<span class="badge badge-offline">${esc(t('conn.not_configured'))}</span>`}
          ${p.password_set ? `<span class="badge badge-paused">${esc(t('conn.pass_set'))}</span>` : ''}
        </div>
        <div class="val">${esc(val)}</div>
        <div class="row tight">
          <button class="btn btn-sm" data-act="copy" data-copy="${esc(p.uri || p.command || p.hint || '')}" ${copyable ? '' : 'disabled'} title="${copyable ? '' : unconfiguredTitle}">${esc(t('action.copy'))}</button>
          ${p.name === 'ssh' && p.enabled ? `<button class="btn btn-sm" data-act="vm-terminal" data-id="${esc(vm.id)}">${esc(t('conn.web_terminal'))}</button>` : ''}
          ${p.name === 'rdp' && p.enabled ? `<a class="btn btn-sm" href="/api/vms/${esc(vm.id)}/remote.rdp?full=1">${esc(t('conn.rdp_fullscreen'))}</a>` : ''}
          ${
            p.name === 'vnc'
              ? `<a class="btn btn-sm ${p.enabled ? '' : 'is-disabled'}" ${p.enabled ? `href="${esc(p.link || '/api/vms/' + vm.id + '/remote.vnc')}"` : 'aria-disabled="true"'} title="${unconfiguredTitle}">${esc(t('conn.vnc_file'))}</a>`
              : ''
          }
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
              <div class="field"><label>${esc(t('settings.old_password'))}</label>${passWrap('<input type="password" id="old-pass" autocomplete="off" />')}</div>
              <div class="field"><label>${esc(t('settings.new_password'))}</label>${passWrap('<input type="password" id="new-pass" autocomplete="new-password" />')}</div>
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
      ${usersPanel()}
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

// loadUsers 读取用户列表（仅管理员有权限）。
async function loadUsers() {
  if (!state.user || state.user.role !== 'admin') {
    state.users = [];
    return;
  }
  try {
    const d = await api('/api/users');
    state.users = d.users || [];
  } catch (e) {
    state.users = [];
  }
}

// usersPanel 渲染「用户管理」面板：普通用户 + 角色 + 可访问节点（仅管理员可见）。
function usersPanel() {
  if (!state.user || state.user.role !== 'admin') return '';
  const roleName = (r) => t('settings.role_' + (r || 'operator'));
  const rows = state.users
    .map((u) => {
      const scope = (u.node_ids || '')
        .split(',')
        .filter(Boolean)
        .map((nid) => {
          const n = state.nodes.find((x) => x.id === nid);
          return n ? n.name : nid;
        })
        .join(', ');
      return `<div class="prop"><div class="k mono">${esc(u.username)}</div>
        <div class="v" style="display:flex;align-items:center;gap:10px;flex-wrap:wrap">
          <span class="badge">${esc(roleName(u.role))}</span>
          <span class="mute small">${esc(scope || t('settings.nodes_all'))}</span>
          <span style="margin-left:auto;display:flex;gap:6px">
            <button class="btn btn-sm" data-act="user-edit" data-id="${u.id}">${esc(t('action.edit'))}</button>
            ${
              state.user.id === u.id
                ? ''
                : `<button class="btn btn-sm btn-danger" data-act="user-delete" data-id="${u.id}" data-name="${esc(u.username)}">${esc(t('action.delete'))}</button>`
            }
          </span>
        </div></div>`;
    })
    .join('');
  return `
    <div class="panel">
      <div class="panel-head">${esc(t('settings.users'))}
        <div class="spacer"></div>
        <button class="btn btn-sm btn-primary" data-act="user-add">+ ${esc(t('settings.user_add'))}</button>
      </div>
      <div class="proplist">${rows || `<div class="prop"><div class="k">—</div><div class="v mute small">${esc(t('settings.users_empty'))}</div></div>`}</div>
    </div>`;
}

// openUserModal 新建 / 编辑用户：角色 + 可访问节点（不勾选表示全部节点）。
function openUserModal(u) {
  const isNew = !u;
  const picked = isNew ? {} : (u.node_ids || '').split(',').reduce((m, id) => (id ? ((m[id] = true), m) : m), {});
  const nodeOpts = state.nodes
    .map(
      (n) => `<label class="row tight" style="gap:6px;margin:0 12px 6px 0">
        <input type="checkbox" class="user-node" value="${esc(n.id)}" ${picked[n.id] ? 'checked' : ''} /> ${esc(n.name)}
      </label>`
    )
    .join('');
  const roles = ['admin', 'operator', 'viewer']
    .map(
      (r) =>
        `<option value="${r}" ${(isNew && r === 'operator') || (!isNew && u.role === r) ? 'selected' : ''}>${esc(t('settings.role_' + r))}</option>`
    )
    .join('');
  openModal({
    title: isNew ? t('settings.user_add') : t('settings.user_edit'),
    body: `
      ${
        isNew
          ? `<div class="field"><label>${esc(t('settings.username'))}</label><input type="text" id="user-name" autocomplete="off" /></div>`
          : ''
      }
      <div class="field"><label>${esc(isNew ? t('settings.user_password') : t('settings.user_password_reset'))}</label>${passWrap(
        `<input type="password" id="user-pass" autocomplete="new-password" placeholder="${esc(
          isNew ? '' : t('settings.user_password_keep')
        )}" />`
      )}</div>
      <div class="field"><label>${esc(t('settings.user_role'))}</label><select id="user-role">${roles}</select></div>
      <div class="field"><label>${esc(t('settings.user_nodes'))}</label>
        <div>${nodeOpts || `<span class="mute small">${esc(t('settings.nodes_all'))}</span>`}</div>
        <p class="hint">${esc(t('settings.user_nodes_hint'))}</p>
      </div>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-primary" data-act="user-save" data-id="${isNew ? '' : u.id}">${esc(t('action.save'))}</button>`,
  });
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
  applyTableSorts(el, 'dock:' + state.dock);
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

// nodeAgentVersionCell 渲染节点列表里的 agent 版本列；与服务端版本不一致时补一个提示徽标。
function nodeAgentVersionCell(n) {
  const ver = n.agent_version || '';
  if (!ver) return `<span class="mute">${esc(t('nodes.agent_unknown'))}</span>`;
  const server = (state.meta && state.meta.version) || '';
  const stale = server && server !== 'dev' && ver !== server;
  return `${esc(ver)}${stale ? ` <span class="badge badge-paused" title="${esc(t('nodes.agent_stale'))}">!</span>` : ''}`;
}

// platformBadge 标记节点所属虚拟化平台：PVE / libvirt / 未检测到（或采集异常）；small 用于树上的紧凑徽标。
function platformBadge(h, small) {
  const p = String(h || '').toLowerCase();
  const style = small ? ' style="height:14px;padding:0 5px;font-size:9px;margin-left:4px"' : '';
  if (p === 'pve') return `<span class="badge badge-paused"${style} title="${esc(t('nodes.platform'))}">${esc(t('platform.pve'))}</span>`;
  if (p === 'libvirt') return `<span class="badge badge-running"${style}>${esc(t('platform.libvirt'))}</span>`;
  if (p === 'error') return `<span class="badge badge-error"${style}>${esc(t('platform.error'))}</span>`;
  return `<span class="badge badge-offline"${style}>${esc(t('platform.none'))}</span>`;
}

// pveTag 在虚机列表的节点列标记 PVE 平台；libvirt 属默认平台，不加额外标签。
function pveTag(nodeID) {
  const n = state.nodes.find((x) => x.id === nodeID);
  if (!n || String(n.hypervisor || '').toLowerCase() !== 'pve') return '';
  return platformBadge('pve', true);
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
  // 同类型之间切换时保留当前标签页：节点→节点、虚机→虚机都不要再跳回「概要」
  // （例如在「虚拟机」页点另一个节点，应该继续看虚拟机列表）
  const keepTab = type === state.sel.type && (TABS[type] || []).indexOf(state.tab) >= 0;
  state.sel = { type, id: id || '' };
  if (scoped) state.sel.scope = scope || 'dc';
  state.tab = keepTab ? state.tab : 'summary';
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

// openAbout 打开「关于」对话框：展示当前版本、发布记录与中文说明入口。
function openAbout() {
  const ver = (state.meta && state.meta.version) || '';
  openModal({
    title: t('ui.about'),
    body: `
      <div class="about-box">
        <img class="about-logo" src="/logo.png" alt="vmworks" />
        <div class="about-name">vmworks</div>
        <div class="about-ver">${esc(ver)}</div>
        <div class="about-desc">${esc(t('about.desc'))}</div>
        <div class="about-links">
          <a href="${RELEASES_URL}" target="_blank" rel="noopener noreferrer">${esc(t('about.releases'))}</a>
          <a href="${HELP_URL}" target="_blank" rel="noopener noreferrer">${esc(t('about.docs'))}</a>
        </div>
      </div>`,
    footer: `<button class="btn btn-primary" data-act="close-modal">${esc(t('action.close'))}</button>`,
  });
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
  return {
    pools: a.pools || [],
    bridges: a.bridges || [],
    pci: a.pci_devices || [],
    usb: a.usb_devices || [],
  };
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

// openNodeVMDestroy 从节点销毁单台虚机：libvirt 执行 virsh undefine，磁盘保留。
function openNodeVMDestroy(nodeID) {
  const vms = state.vms.filter((v) => v.node_id === nodeID && !v.template);
  if (!vms.length) {
    toast(t('vms.destroy_none'), true);
    return;
  }
  openModal({
    title: t('vms.destroy_vm'),
    body: `
      <div class="field"><label>${esc(t('vms.name'))}</label>
        <select id="destroy-vm-id">${vms.map((v) => `<option value="${esc(v.id)}">${esc(v.name)} · ${esc(v.state || '—')}</option>`).join('')}</select>
      </div>
      <p class="hint">${esc(t('vms.destroy_node_hint'))}</p>`,
    footer: `<button class="btn" data-act="close-modal">${esc(t('action.cancel'))}</button>
      <button class="btn btn-danger" data-act="node-destroy-confirm">${esc(t('vms.destroy_vm'))}</button>`,
  });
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
        owner: val('#vm-owner'),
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
      <div class="field"><label>${esc(t('conn.password'))}</label>${passWrap('<input type="password" id="ssh-pass" autocomplete="new-password" />')}</div>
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
// HELP_URL 是顶栏「在线帮助」按钮打开的中文说明文档。
const HELP_URL = 'https://github.com/zhbmath/vmworks/blob/main/README.zh-CN.md';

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
  // 点击账号下拉菜单以外的区域时收起菜单
  const um = $('#usermenu');
  if (um && um.classList.contains('open') && !ev.target.closest('#usermenu')) um.classList.remove('open');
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
    case 'user-add':
      openUserModal(null);
      break;
    case 'user-edit': {
      const u = state.users.find((x) => String(x.id) === String(id));
      if (u) openUserModal(u);
      break;
    }
    case 'user-save': {
      const isNew = !id;
      const nameEl = $('#user-name');
      const passEl = $('#user-pass');
      const roleEl = $('#user-role');
      const nodeIDs = $$('.user-node')
        .filter((el) => el.checked)
        .map((el) => el.value);
      const body = { role: roleEl ? roleEl.value : 'operator', node_ids: nodeIDs };
      const pass = passEl ? passEl.value : '';
      if (pass) body.password = pass;
      if (isNew) {
        body.username = nameEl ? nameEl.value.trim() : '';
        if (!body.username) {
          toast(t('settings.user_name_required'), true);
          return;
        }
      }
      try {
        if (isNew) await api('/api/users', { method: 'POST', body });
        else await api('/api/users/' + id, { method: 'PATCH', body });
        closeModal();
        toast(t('settings.user_saved'));
        await loadUsers();
        render();
      } catch (e) {
        toast(e.message, true);
      }
      break;
    }
    case 'user-delete': {
      if (!window.confirm(t('settings.user_delete_confirm').replace('{u}', target.dataset.name || ''))) return;
      try {
        await api('/api/users/' + id, { method: 'DELETE' });
        toast(t('settings.user_saved'));
        await loadUsers();
        render();
      } catch (e) {
        toast(e.message, true);
      }
      break;
    }
    case 'storage-shared-add':
      openSharedStorageModal();
      break;
    case 'storage-shared-save':
      await saveSharedStorage();
      break;
    case 'storage-add':
      openStorageModal(id);
      break;
    case 'storage-save': {
      const nameEl = $('#pool-name');
      const typeEl = $('#pool-type');
      const targetEl = $('#pool-target');
      const name = nameEl ? nameEl.value.trim() : '';
      const target = targetEl ? targetEl.value.trim() : '';
      if (!name || !target) {
        toast(t('pool.add_required'), true);
        return;
      }
      try {
        const r = await api('/api/nodes/' + id + '/storage', {
          method: 'POST',
          body: { name, type: typeEl ? typeEl.value : 'dir', target },
        });
        if (r.exit_code !== 0) {
          toast((r.output || '').trim() || 'exit ' + r.exit_code, true, 8000);
          return;
        }
        closeModal();
        toast(t('pool.added'));
        setTimeout(async () => {
          try {
            await loadAll();
          } catch (e) {}
          render();
        }, 1200);
      } catch (e) {
        toast(e.message, true);
      }
      break;
    }
    case 'toggle-pass': {
      const wrap = target.closest('.pass-wrap');
      const input = wrap ? wrap.querySelector('input') : null;
      if (!input) break;
      const show = input.type === 'password';
      input.type = show ? 'text' : 'password';
      target.classList.toggle('on', show);
      target.title = show ? t('action.hide_password') : t('action.show_password');
      break;
    }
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
      if (um) um.classList.remove('open');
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
    case 'user-menu': {
      const menu = $('#usermenu');
      if (menu) {
        menu.classList.toggle('open');
        const trig = menu.querySelector('.usermenu-trigger');
        if (trig) trig.setAttribute('aria-expanded', menu.classList.contains('open') ? 'true' : 'false');
      }
      break;
    }
    case 'about':
      if (um) um.classList.remove('open');
      openAbout();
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
    case 'node-destroy-vm':
      openNodeVMDestroy(id);
      break;
    case 'node-destroy-confirm': {
      const vmID = $('#destroy-vm-id')?.value;
      const vm = state.vms.find((v) => v.id === vmID);
      if (vm) await removeVM(vm.id, vm.name, false);
      break;
    }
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
    case 'vm-hardware-save':
      saveVMHardware(id);
      break;
    case 'vm-hostdev-add':
      openAddHardware(id);
      break;
    case 'vm-hw-add-ok':
      submitAddHardware(id);
      break;
    case 'vm-hostdev-del': {
      if (!window.confirm(t('vms.hostdev_del_confirm'))) return;
      const idx = parseInt(target.dataset.idx, 10);
      const list = await vmHostdevsOf(id);
      await saveVMHostdevs(id, list.filter((_, i) => i !== idx));
      break;
    }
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

// 列表表头：第一次点击升序，再次点击降序；排序状态由 applyTableSorts 在刷新后恢复。
document.addEventListener('click', (ev) => {
  const th = ev.target.closest('table.table thead th.sortable');
  if (!th) return;
  const table = th.closest('table.table');
  const key = table && table.dataset.sortKey;
  if (!key) return;
  ev.preventDefault();
  const col = Array.from(th.parentElement.cells).indexOf(th);
  const prev = state.tableSorts[key];
  const dir = prev && prev.col === col && prev.dir === 'asc' ? 'desc' : 'asc';
  state.tableSorts[key] = { col, dir };
  sortTable(table, col, dir);
  updateTableSortIndicators(table);
});

// 版本更新：切换检查周期（每天 / 每周 / 手动）；节点树排序方式
document.addEventListener('change', (ev) => {
  if (ev.target && ev.target.id === 'update-mode') setUpdateMode(ev.target.value);
  if (ev.target && (ev.target.id === 'shared-type' || ev.target.classList.contains('shared-node'))) updateSharedStorageFields();
  if (ev.target && ev.target.id === 'tree-sort') {
    state.sort = ev.target.value === 'added' ? 'added' : 'name';
    try {
      localStorage.setItem('vmworks.sort', state.sort);
    } catch (e) {}
    renderTree();
  }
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
